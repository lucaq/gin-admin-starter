package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"gin-admin-api/internal/modules/jobs"
)

func TestCalendar(t *testing.T) {
	for _, v := range []struct{ zone, expr, start, want string }{
		{"Asia/Shanghai", "0 2 * * *", "2024-01-31T16:00Z", "2024-01-31T18:00Z"},
		{"UTC", "0 9 * * 1-5", "2024-03-01T12:00Z", "2024-03-04T09:00Z"},
		{"UTC", "0 0 1 * *", "2024-02-29T23:00Z", "2024-03-01T00:00Z"},
		{"UTC", "*/5 * * * *", "2024-02-28T23:59Z", "2024-02-29T00:00Z"},
		{"America/New_York", "30 2 * * *", "2024-03-10T06:00Z", "2024-03-11T06:30Z"},
		{"America/New_York", "30 1 * * *", "2024-11-03T05:30Z", "2024-11-03T06:30Z"},
	} {
		loc, err := time.LoadLocation(v.zone)
		if err != nil {
			t.Fatal(err)
		}
		r := Registry{cfg: Config{Location: loc}, plans: map[string]*plan{}}
		task := Task{Name: "report", Mode: Singleton, Schedule: Cron(v.expr), Misfire: FireOnce, JobKind: "run"}
		if err = r.Register(task); err != nil {
			t.Fatal(err)
		}
		if r.Register(task) == nil {
			t.Fatal("duplicate accepted")
		}
		start, err := time.Parse("2006-01-02T15:04Z", v.start)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range r.plans {
			next := p.next(start)
			_, preview, valid := r.Preview(task.Name, p.scope, p.hash[:], start, time.Time{})
			if !valid || len(preview) != 5 || !preview[0].Equal(next) {
				t.Fatal("preview", v, preview)
			}
			if next.Format("2006-01-02T15:04Z") != v.want {
				t.Error(v, next)
			}
			got, _, err := p.due(next.Add(-time.Hour*24*60), next.Add(5*time.Second))
			if err != nil || !got.Equal(next) {
				t.Error("coalesce", v, got, err)
			}
		}
	}
	for _, value := range []Schedule{Every(0), Cron("0 0 0 * * *"), Cron("no"), Cron("0 0 31 2 *")} {
		r := Registry{cfg: Config{Location: time.UTC}, plans: map[string]*plan{}}
		if r.Register(Task{Name: "bad", Mode: Singleton, Schedule: value, Misfire: Skip, JobKind: "bad"}) == nil {
			t.Fatal("invalid schedule accepted")
		}
	}
}

func TestPersistentPlans(t *testing.T) {
	dir := os.Getenv("GIN_WORKER_TEST_DIR")
	if dir == "" {
		t.Skip("use make test-worker")
	}
	dsn := "root@unix(" + dir + "/m.sock)/"
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	admin, _ := db.DB()
	defer admin.Close()
	if err = db.Exec("CREATE DATABASE schedule_test").Error; err != nil {
		t.Fatal(err)
	}
	defer admin.Exec("DROP DATABASE schedule_test")
	db, err = gorm.Open(mysql.Open(dsn+"schedule_test"), &gorm.Config{PrepareStmt: true})
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	defer pool.Close()
	g, err := goose.NewProvider(goose.DialectMySQL, pool, os.DirFS("../../../migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	client := redis.NewClient(&redis.Options{Addr: dir + "/r.sock"})
	defer client.Close()
	q := jobs.NewQueue(db, true)
	inject := false
	r, err := New(Config{ID: "worker", DSN: dsn + "schedule_test", Prefix: "s:", Capabilities: []string{"store:a"}, Location: time.UTC, TTL: schedulerTTL, Renew: renewEvery}, client, slog.Default(), Store{Transaction: q.ScheduleTransaction, Dispatch: func(tx *gorm.DB, tr Trigger) (string, error) {
		op, _, err := jobs.Accept(tx, jobs.Request{Domain: "schedule", Subject: tr.Scope, Action: "run", Key: tr.Key(), Target: tr.Key()})
		if err == nil {
			_, err = jobs.Enqueue(tx, op.ID, jobs.Task{Target: tr.Key(), Kind: tr.JobKind, Capability: tr.Capability})
		}
		if inject {
			return "", ErrPlan
		}
		return op.ID, err
	}})
	if err != nil {
		t.Fatal(err)
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	count := func(query string, want int) {
		t.Helper()
		var n int
		check(db.Raw(query).Scan(&n).Error)
		if n != want {
			t.Fatal(query, n, want)
		}
	}
	ctx := t.Context()
	for _, id := range []string{"one", "two", "three"} {
		r.cfg.ID = id
		check(r.Register(Task{Name: "local", Mode: PerInstance, Schedule: Every(time.Minute), Misfire: FireOnce, Run: func(context.Context) error { return nil }}))
		p := r.plans["local\x00local:"+id]
		_, err = r.step(ctx, p)
		check(err)
		check(db.Exec("UPDATE scheduled_tasks SET next_at="+dbClock+"-10000000 WHERE scope_key=?", p.scope).Error)
		_, err = r.step(ctx, p)
		check(err)
	}
	count("SELECT COUNT(*) FROM scheduled_task_runs WHERE name='local' AND status='succeeded'", 3)
	check(db.Exec("UPDATE scheduled_tasks SET mode=NULL,job_kind=NULL,capability=NULL,enabled=0,next_at=NULL WHERE scope_key='local:one'").Error)
	check(r.plans["local\x00local:one"].reconcile(db, time.Now()))
	count("SELECT COUNT(*) FROM scheduled_tasks WHERE scope_key='local:one' AND mode='instance' AND job_kind='' AND capability='' AND NOT enabled AND next_at IS NULL", 1)
	if err := r.Register(Task{Name: "unknown", Mode: Capability, Capability: "store:b", Schedule: Every(time.Minute), Misfire: CatchUp, JobKind: "unknown"}); err == nil {
		t.Fatal("registered with missing capability")
	}

	for mode, n := range map[Misfire]int{Skip: 0, FireOnce: 1, CatchUp: 3} {
		name := string(mode)
		check(r.Register(Task{Name: name, Schedule: Every(time.Hour), Misfire: mode, Mode: Capability, Capability: "store:a", JobKind: name}))
		p := r.plans[name+"\x00cap:store:a"]
		_, err = r.step(ctx, p)
		check(err)
		check(db.Exec("UPDATE scheduled_tasks SET next_at="+dbClock+"-9000000000 WHERE name=?", name).Error)
		inject = true
		if mode != Skip {
			_, err = r.step(ctx, p)
			if !errors.Is(err, ErrPlan) {
				t.Fatal(err)
			}
		}
		inject = false
		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() {
				if _, e := r.step(ctx, p); e != nil {
					t.Error(e)
				}
			})
		}
		wg.Wait()
		count("SELECT COUNT(*) FROM jobs WHERE kind='"+name+"'", n)
		check(db.Exec("UPDATE scheduled_tasks SET next_at=1 WHERE name=?", name).Error)
		check(r.SetEnabled(ctx, name, p.scope, false))
		check(r.SetEnabled(ctx, name, p.scope, true))
		_, err = r.step(ctx, p)
		check(err)
		count("SELECT COUNT(*) FROM jobs WHERE kind='"+name+"'", n)
		check(r.SetEnabled(ctx, name, p.scope, false))
		_, err = r.step(ctx, p)
		check(err)
		check(r.SetEnabled(ctx, name, p.scope, true))
		_, err = r.step(ctx, p)
		check(err)
		count("SELECT COUNT(*) FROM jobs WHERE kind='"+name+"'", n)
		if mode == CatchUp {
			check(db.Exec("UPDATE scheduled_tasks SET next_at="+dbClock+"-210600000000 WHERE name=?", name).Error)
			_, err = r.step(ctx, p)
			check(err)
			count("SELECT COUNT(*) FROM jobs WHERE kind='catch_up'", 53)
			_, err = r.step(ctx, p)
			check(err)
			count("SELECT COUNT(*) FROM jobs WHERE kind='catch_up'", 62)
		}
		deployed := *p
		p.hash[0] ^= 1
		_, err = r.step(ctx, p)
		if !errors.Is(err, ErrPlan) {
			t.Fatal(err)
		}
		_, err = r.step(ctx, &deployed)
		if !errors.Is(err, ErrPlan) {
			t.Fatal("old definition not suspended")
		}
	}
	count("SELECT COUNT(*) FROM scheduled_task_runs WHERE operation_id IS NOT NULL", 63)

	t.Run("enable_while_running", func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		loop, err := New(r.cfg, client, slog.Default(), r.store)
		if err != nil {
			t.Fatal(err)
		}
		task := Task{Name: "resume", Schedule: Every(time.Second), Misfire: Skip, Mode: Capability, Capability: "store:a", JobKind: "resume"}
		if err := loop.Register(task); err != nil {
			t.Fatal(err)
		}
		p := loop.plans["resume\x00cap:store:a"]
		if _, err := loop.step(ctx, p); err != nil {
			t.Fatal(err)
		}
		if err := loop.SetEnabled(ctx, p.Name, p.scope, false); err != nil {
			t.Fatal(err)
		}
		observed, done := make(chan struct{}), make(chan struct{})
		var once sync.Once
		loop.store.Transaction = func(c context.Context, fn func(*gorm.DB) error) error {
			err := r.store.Transaction(c, fn)
			once.Do(func() { close(observed) })
			return err
		}
		go func() { defer close(done); loop.Run(ctx) }()
		defer func() { stop(); <-done }()
		select {
		case <-observed:
		case <-time.After(2 * time.Second):
			t.Fatal("disabled plan never checked")
		}
		if err := r.Register(task); err != nil {
			t.Fatal(err)
		}
		if err := r.SetEnabled(ctx, p.Name, p.scope, true); err != nil {
			t.Fatal(err)
		}
		var first int64
		if err := db.Raw("SELECT next_at FROM scheduled_tasks WHERE name='resume'").Scan(&first).Error; err != nil {
			t.Fatal(err)
		}
		for until := time.Now().Add(3 * time.Second); time.Now().Before(until); time.Sleep(50 * time.Millisecond) {
			var n int
			if err := db.Raw("SELECT COUNT(*) FROM scheduled_task_runs WHERE name='resume' AND planned_at=? AND status='queued'", first).Scan(&n).Error; err != nil {
				t.Fatal(err)
			}
			if n == 1 {
				return
			}
		}
		t.Fatal("first due occurrence after re-enable was missed")
	})
}
