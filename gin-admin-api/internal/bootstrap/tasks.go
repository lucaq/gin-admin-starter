package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"gin-admin-api/internal/modules/taskcenter"
	"regexp"
	"time"

	"gorm.io/gorm"

	"gin-admin-api/internal/config"
	"gin-admin-api/internal/modules/jobs"
	"gin-admin-api/internal/platform/scheduler"
)

// Register project handlers here before any runner starts. Capability names
// must correspond to an initialized adapter, never trust an env label alone.
func registerTasks(c config.WorkerConfig, w *jobs.Worker, s *scheduler.Registry) error {
	for _, cap := range c.Capabilities {
		if !c.Examples || cap != "example:reports" {
			return errors.New("worker capability has no registered adapter")
		}
	}
	if c.Examples {
		return registerExamples(w, s, len(c.Capabilities) > 0)
	}
	return nil
}

func dispatch(tx *gorm.DB, t scheduler.Trigger) (string, error) {
	key := t.Key()
	r := jobs.Request{Domain: "scheduler", Subject: t.Scope, Action: "trigger", Key: key, Target: t.Name + "/" + key, Version: t.At.UTC().Format("2006-01-02T15:04:05.000000Z")}
	job := jobs.Task{Kind: t.JobKind, Format: t.Format, Target: r.Target, Version: r.Version, Capability: t.Capability}
	op, created, err := jobs.Accept(tx, jobs.SingleRequest(r, job))
	if err == nil && created {
		_, err = jobs.Enqueue(tx, op.ID, job)
	}
	return op.ID, err
}

const reportKind = "example.report"

func registerExamples(w *jobs.Worker, s *scheduler.Registry, capable bool) error {
	w.Handle(reportKind, 1, func(ctx context.Context, j jobs.Work) jobs.Outcome {
		return jobs.Outcome{Status: jobs.Succeeded, Result: "report/" + j.ID, Apply: func(tx *gorm.DB) error {
			return jobs.Emit(tx, jobs.Event{OperationID: j.OperationID, Kind: "example.completed", Target: j.ID, Revision: 1, Consumers: []string{"example.index", "example.archive"}})
		}}
	})
	for _, name := range []string{"example.index", "example.archive"} {
		w.Consume(name, "example.completed", 1, func(tx *gorm.DB, e jobs.Event) error { return nil })
	}
	if s == nil {
		return nil
	}
	for _, plan := range examplePlans(capable) {
		if err := s.Register(plan); err != nil {
			return err
		}
	}
	return nil
}

func examplePlans(capable bool) []scheduler.Task {
	plan := scheduler.Task{Name: "example.minute", Mode: scheduler.Singleton, Schedule: scheduler.Cron("* * * * *"), Misfire: scheduler.FireOnce, JobKind: reportKind}
	out := []scheduler.Task{plan}
	if capable {
		plan.Name, plan.Mode, plan.Capability = "example.scoped", scheduler.Capability, "example:reports"
		out = append(out, plan)
	}
	return out
}

func exampleCommand(ctx context.Context, q jobs.Queue, args []string) error {
	if len(args) != 2 || !regexp.MustCompile("^[a-zA-Z0-9_-]{1,48}$").MatchString(args[1]) {
		return errors.New("usage: worker submit|status SAMPLE_KEY")
	}
	req := jobs.Request{Domain: "example", Subject: "local", Action: reportKind, Key: args[1], Target: "sample-report"}
	task := jobs.Task{Kind: reportKind}
	var op jobs.Operation
	var err error
	switch args[0] {
	case "submit":
		op, _, err = q.Submit(ctx, req, task)
	case "status":
		op, err = q.Lookup(ctx, req, task)
	default:
		return errors.New("expected submit or status")
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errors.New("sample not found")
	}
	if err != nil {
		return errors.New("sample operation failed; check status with the same key")
	}
	fmt.Printf("operation=%s status=%s result=%s\n", op.ID, op.Status, op.Result)
	return nil
}

func configureCenter(b *taskcenter.Center, c config.Config) error {
	if !c.TaskExamples {
		return nil
	}
	location, err := time.LoadLocation(c.TaskZone)
	if err != nil || c.TaskZone == "Local" || c.TaskZone == "" {
		return scheduler.ErrPlan
	}
	b.Plans, err = scheduler.Catalog(location, examplePlans(true))
	if err != nil {
		return err
	}
	b.Manual = map[taskcenter.PlanKey]bool{{Name: "example.minute", Scope: "global"}: true, {Name: "example.scoped", Scope: "cap:example:reports"}: true}
	b.Policies = map[taskcenter.Key]taskcenter.Policy{
		{Kind: reportKind, Format: 1}: {
			NameZH: "示例报告", NameEN: "Example report", Advance: true, Cancel: true, CloseExhausted: true,
			Validate: func(tx *gorm.DB, actor uint64, w taskcenter.Work, op string) error {
				// This example uses immutable report inputs with no external effects.
				if w.Kind != reportKind || w.Format != 1 || w.Target == "" {
					return jobs.ErrInvalid
				}
				return nil
			},
			Rebuild: func(tx *gorm.DB, w taskcenter.Work) (jobs.Request, jobs.Task, error) {
				var source struct{ Domain, Subject string }
				if err := tx.Raw("SELECT domain,subject FROM job_operations WHERE id=?", w.Operation).Scan(&source).Error; err != nil {
					return jobs.Request{}, jobs.Task{}, err
				}
				return jobs.Request{Domain: source.Domain, Subject: source.Subject, Action: "relaunch", Target: w.Target, Version: w.Version}, jobs.Task{Kind: w.Kind, Target: w.Target, Version: w.Version, Format: w.Format, Capability: w.Capability}, nil
			},
		},
	}
	b.Consumers = map[taskcenter.Consumer]bool{}
	for _, name := range []string{"example.index", "example.archive"} {
		b.Consumers[taskcenter.Consumer{Key: taskcenter.Key{Kind: "example.completed", Format: 1}, Name: name}] = true
	}
	return nil
}
