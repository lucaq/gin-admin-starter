// Package scheduler coordinates persistent plans on a single MySQL writer.
package scheduler

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"github.com/redis/go-redis/v9"
	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
)

type Mode string
type Misfire string

const (
	Singleton   Mode    = "singleton"
	PerInstance Mode    = "instance"
	Capability  Mode    = "capability"
	Skip        Misfire = "skip"
	FireOnce    Misfire = "once"
	CatchUp     Misfire = "catch_up"
)

type Schedule struct {
	Spec     string
	Interval time.Duration
}

func Every(d time.Duration) Schedule { return Schedule{Interval: d} }

func Cron(expr string) Schedule { return Schedule{Spec: expr} }

type Task struct {
	Name       string
	Schedule   Schedule
	Mode       Mode
	Capability string // exact resource scope, e.g. storage:archive
	Misfire    Misfire
	JobKind    string
	Format     int
	Run        func(context.Context) error `json:"-"`
}
type Trigger struct {
	Name, Scope, JobKind, Capability string
	Format                           int
	At                               time.Time
}
type Store struct {
	Transaction func(context.Context, func(*gorm.DB) error) error
	Dispatch    func(*gorm.DB, Trigger) (string, error)
}
type Config struct {
	ID, DSN, Prefix string
	Capabilities    []string
	Location        *time.Location
	TTL, Renew      time.Duration
	Role            func(string)
}
type Registry struct {
	cfg      Config
	election scheduler
	store    Store
	plans    map[string]*plan
}
type plan struct {
	Task
	scope, spec string
	hash        [32]byte
	location    *time.Location
	cron        cron.Schedule
}

var ErrPlan = errors.New("scheduler: invalid or conflicting plan")

func New(cfg Config, client *redis.Client, log *slog.Logger, store Store) (*Registry, error) {
	if cfg.ID == "" || cfg.DSN == "" || cfg.Prefix == "" || cfg.Location == nil || client == nil || log == nil || store.Transaction == nil || store.Dispatch == nil || cfg.TTL <= localTerm+2*checkTimeout || cfg.Renew < 100*time.Millisecond || cfg.Renew >= localTerm-2*checkTimeout {
		return nil, ErrPlan
	}
	return &Registry{cfg: cfg, store: store, plans: make(map[string]*plan), election: scheduler{client, cfg.Prefix + "worker:scheduler", cfg.DSN, log, cfg.TTL, cfg.Renew, cfg.Role}}, nil
}

// Register runs before Run. Only install handlers for capabilities actually
// present on this process. The stable plan identity survives restarts.
func (r *Registry) Register(t Task) error {
	if t.Name == "" || len(t.Name) > 96 || len(t.Capability) > 128 || len(t.JobKind) > 64 || t.Format < 0 || (t.JobKind == "") == (t.Run == nil) {
		return ErrPlan
	}
	if t.Format == 0 {
		t.Format = 1
	}
	if t.Misfire != Skip && t.Misfire != FireOnce && t.Misfire != CatchUp {
		return ErrPlan
	}
	if t.Run != nil && t.Misfire == CatchUp {
		return ErrPlan
	}
	if (t.Mode == Capability) != (t.Capability != "") {
		return ErrPlan
	}
	p := &plan{Task: t, location: r.cfg.Location}
	switch t.Mode {
	case Singleton:
		p.scope = "global"
	case PerInstance:
		if t.Run == nil {
			return ErrPlan
		}
		p.scope = "local:" + r.cfg.ID
	case Capability:
		if !slices.Contains(r.cfg.Capabilities, t.Capability) {
			return ErrPlan
		}
		p.scope = "cap:" + t.Capability
		if t.Run != nil {
			p.scope = "local-cap:" + r.cfg.ID + ":" + t.Capability
		}
	default:
		return ErrPlan
	}
	if t.Schedule.Interval >= time.Second && t.Schedule.Interval%time.Microsecond == 0 && t.Schedule.Spec == "" {
		p.spec = "@every " + t.Schedule.Interval.String()
	} else {
		if t.Schedule.Interval != 0 || len(strings.Fields(t.Schedule.Spec)) != 5 || len(t.Schedule.Spec) > 128 || strings.ContainsAny(t.Schedule.Spec, "@=") {
			return ErrPlan
		}
		expr, err := cron.ParseStandard(t.Schedule.Spec)
		if err != nil {
			return ErrPlan
		}
		p.cron = expr
		p.spec = t.Schedule.Spec
		if p.next(time.Now()).IsZero() {
			return ErrPlan
		}
	}
	definition, err := json.Marshal([]any{t, p.location.String(), t.Run != nil})
	if err != nil {
		return err
	}
	p.hash = sha256.Sum256(definition)
	key := t.Name + "\x00" + p.scope
	if r.plans[key] != nil {
		return ErrPlan
	}
	r.plans[key] = p
	return nil
}

func (p *plan) next(t time.Time) time.Time {
	if p.cron == nil {
		return t.Add(p.Schedule.Interval)
	}
	return p.cron.Next(t.In(p.location)).UTC()
}

func (r *Registry) Run(ctx context.Context) {
	var wg sync.WaitGroup
	launch := func(c context.Context, p *plan, g *sync.WaitGroup) {
		g.Go(func() {
			for c.Err() == nil {
				delay, err := r.step(c, p)
				if err != nil {
					if c.Err() != nil {
						return
					}
					r.election.log.Warn("schedule suspended; will recheck", "plan", p.Name, "definition_conflict", errors.Is(err, ErrPlan))
					delay = 5 * time.Second
				}
				select {
				case <-c.Done():
					return
				case <-time.After(max(10*time.Millisecond, delay)):
				}
			}
		})
	}
	var globals []*plan
	for _, p := range r.plans {
		if p.Mode == Singleton {
			globals = append(globals, p)
			// Check incompatible rolling deployments even when this node stays a follower.
			wg.Go(func() {
				for ctx.Err() == nil {
					err := r.store.Transaction(ctx, func(tx *gorm.DB) error {
						now, err := writerNow(tx)
						if err != nil {
							return err
						}
						return p.reconcile(tx, now)
					})
					if err == nil {
						return
					}
					r.election.log.Warn("plan registration failed", "plan", p.Name)
					select {
					case <-ctx.Done():
						return
					case <-time.After(5 * time.Second):
					}
				}
			})
		} else {
			launch(ctx, p, &wg)
		}
	}
	if len(globals) > 0 {
		wg.Go(func() {
			r.election.run(ctx, func(c context.Context) {
				var scans sync.WaitGroup
				for _, p := range globals {
					launch(c, p, &scans)
				}
				scans.Wait()
			})
		})
	}
	wg.Wait()
}

func (t Trigger) Key() string {
	b, _ := json.Marshal([]any{t.Name, t.Scope, t.At.UnixMicro()})
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
