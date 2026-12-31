package scheduler

import (
	"bytes"
	"time"
)

// Catalog compiles definitions without election resources or a running loop.
func Catalog(location *time.Location, definitions []Task) (*Registry, error) {
	r := &Registry{cfg: Config{Location: location}, plans: map[string]*plan{}}
	for _, t := range definitions {
		if t.Run != nil || location == nil {
			return nil, ErrPlan
		}
		r.cfg.Capabilities = append(r.cfg.Capabilities, t.Capability)
		if err := r.Register(t); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func (r *Registry) Preview(name, scope string, digest []byte, now, next time.Time) (Task, []time.Time, bool) {
	if r == nil {
		return Task{}, nil, false
	}
	p := r.plans[name+"\x00"+scope]
	if p == nil || !bytes.Equal(digest, p.hash[:]) {
		return Task{}, nil, false
	}
	if next.IsZero() {
		next = p.next(now)
	} else if !next.After(now) {
		if d := p.Schedule.Interval; d > 0 {
			next = now.Add(d - now.Sub(next)%d)
		} else {
			next = p.next(now)
		}
	}
	times := make([]time.Time, 0, 5)
	for range 5 {
		if next.IsZero() {
			break
		}
		times = append(times, next.UTC())
		next = p.next(next)
	}
	return p.Task, times, true
}

// Definition identifies an exact reliable plan, including its resource scope.
type Definition struct {
	Name, Scope, Kind string
	Mode              Mode
	Hash              [32]byte
}

// Definitions returns copies so readers cannot change the registered plans.
func (r *Registry) Definitions() []Definition {
	if r == nil {
		return nil
	}
	defs := make([]Definition, 0, len(r.plans))
	for _, p := range r.plans {
		if p.Run == nil {
			defs = append(defs, Definition{Name: p.Name, Scope: p.scope, Kind: p.JobKind, Mode: p.Mode, Hash: p.hash})
		}
	}
	return defs
}
