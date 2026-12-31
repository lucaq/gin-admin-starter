package jobs

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func openTest(t *testing.T, dbname string) *gorm.DB {
	t.Helper()
	socket := os.Getenv("GIN_JOBS_TEST_SOCKET")
	if socket == "" {
		t.Skip("set GIN_JOBS_TEST_SOCKET to a disposable local MySQL socket")
	}
	info, err := os.Stat(socket)
	must(t, err)
	if info.Mode()&os.ModeSocket == 0 {
		t.Fatal("expected a local socket")
	}
	db, err := gorm.Open(mysql.Open("root@unix("+socket+")/"+dbname+"?parseTime=true&loc=UTC"), &gorm.Config{PrepareStmt: true, Logger: logger.Default.LogMode(logger.Silent)})
	must(t, err)
	pool, err := db.DB()
	must(t, err)
	t.Cleanup(func() { pool.Close() })
	return db
}

// Only ever drop the random schema this invocation successfully created.
func fresh(t *testing.T) (*gorm.DB, string) {
	t.Helper()
	return migrateTestDB(t, false)
}

func migrateTestDB(t *testing.T, upgrade bool) (*gorm.DB, string) {
	t.Helper()
	admin := openTest(t, "")
	name := newID("test_jobs_")
	must(t, admin.Exec("CREATE DATABASE "+name+" CHARACTER SET utf8mb4").Error)
	t.Cleanup(func() {
		if err := admin.Exec("DROP DATABASE " + name).Error; err != nil {
			t.Error(err)
		}
	})
	db := openTest(t, name)
	pool, err := db.DB()
	must(t, err)
	p, err := goose.NewProvider(goose.DialectMySQL, pool, os.DirFS("../../../migrations"))
	must(t, err)
	if upgrade {
		_, err = p.UpTo(t.Context(), 5)
		must(t, err)
		must(t, db.Exec("INSERT INTO app_members(username,password_hash) VALUES('sample','disabled')").Error)
		must(t, db.Exec("INSERT INTO admin_users(username,password_hash,nickname,primary_department_id,status) SELECT 'sample','disabled','sample',id,'DISABLED' FROM admin_departments LIMIT 1").Error)
	}
	_, err = p.Up(t.Context())
	must(t, err)
	if upgrade {
		eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM app_members WHERE username='sample'"), 1)
		eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM admin_users WHERE username='sample'"), 1)
		eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM admin_roles") > 0, true)
		applied, err := p.Up(t.Context())
		must(t, err)
		eq(t, len(applied), 0)
		// Exercise every empty-schema rollback, including the queue and scheduler.
		for range 5 {
			_, err = p.Down(t.Context())
			must(t, err)
		}
		_, err = p.Up(t.Context())
		must(t, err)
	}
	must(t, db.Exec("CREATE TABLE effects (name VARCHAR(191) PRIMARY KEY, n INT NOT NULL DEFAULT 1)").Error)
	return db, name
}

func scalar[T any](t *testing.T, db *gorm.DB, q string, args ...any) T {
	t.Helper()
	var v T
	must(t, scanOne(db.Raw(q, args...), &v))
	return v
}

func sample(k string) Request {
	return Request{Domain: "member", Subject: "123", Action: "check", Key: k, Target: k, Version: "v1", RequestID: "r1",
		Params: map[string]any{"purpose": "avatar", "items": []int{1, 2}}}
}

func submit(db *gorm.DB, r Request, task Task) (Operation, string, error) {
	var op Operation
	var id string
	err := db.Transaction(func(tx *gorm.DB) error {
		var created bool
		var err error
		op, created, err = Accept(tx, r)
		if err != nil || !created {
			return err
		}
		if task.Kind == "" {
			return Complete(tx, op.ID, r.Target)
		}
		if task.Target == "" {
			task.Target = r.Target
		}
		task.Version = r.Version
		id, err = Enqueue(tx, op.ID, task)
		return err
	})
	return op, id, err
}

func queue(t *testing.T, db *gorm.DB, k string) string {
	t.Helper()
	_, id, err := submit(db, sample(k), Task{Kind: "check"})
	must(t, err)
	if id == "" {
		t.Fatal("expected a new task")
	}
	return id
}

func worker(db *gorm.DB, h Handler) *Worker {
	w := NewWorker(db)
	w.Handle("check", 1, h)
	return w
}

func success(_ context.Context, j Work) Outcome {
	return Outcome{Status: Succeeded, Result: "result-" + j.Target, Apply: func(tx *gorm.DB) error {
		if err := tx.Exec("INSERT INTO effects(name) VALUES (?)", j.Target).Error; err != nil {
			return err
		}
		return Emit(tx, Event{OperationID: j.OperationID, Kind: "done", Target: j.Target, Revision: 1, Consumers: []string{"index", "notice"}})
	}}
}

func run(t *testing.T, w *Worker, expected bool) {
	t.Helper()
	ran, err := w.RunOnce(t.Context())
	must(t, err)
	eq(t, ran, expected)
}

func TestUpgrade(t *testing.T) {
	db, _ := migrateTestDB(t, true)
	queue(t, db, "first")
	run(t, worker(db, success), true)
	run(t, worker(db, success), false)
	op, err := Lookup(db, sample("first"))
	must(t, err)
	eq(t, op.Status, Succeeded)
	eq(t, op.Result, "result-first")
}

func TestFingerprint(t *testing.T) {
	r := sample("a")
	key, fp, err := r.hashes()
	must(t, err)
	r.Params = map[string]any{"items": []int{1, 2}, "purpose": "avatar"}
	r.RequestID = "r2"
	now := time.Now()
	r.Deadline = &now
	key2, fp2, err := r.hashes()
	must(t, err)
	eq(t, string(key), string(key2))
	eq(t, string(fp), string(fp2))
	r.Params = map[string]any{"items": []int{2, 1}, "purpose": "avatar"}
	_, fp2, err = r.hashes()
	must(t, err)
	if string(fp) == string(fp2) {
		t.Fatal("ordered items collapsed")
	}
}

func TestAcceptRollbackReplayAndVisibility(t *testing.T) {
	db, name := fresh(t)
	second := openTest(t, name)
	r := sample("fixed")
	_, _, err := Accept(db, r)
	eq(t, err, ErrTransaction)
	aborted := errors.New("before commit")
	for cut := range 4 {
		err = db.Transaction(func(tx *gorm.DB) error {
			op, _, e := Accept(tx, r)
			if e != nil {
				return e
			}
			if cut == 0 {
				return aborted
			}
			if e = tx.Exec("INSERT INTO effects(name) VALUES ('object')").Error; e != nil {
				return e
			}
			if cut == 1 {
				return aborted
			}
			if _, e = Enqueue(tx, op.ID, Task{Kind: "check", Target: r.Target}); e != nil {
				return e
			}
			if cut == 2 {
				return aborted
			}
			if e = Emit(tx, Event{OperationID: op.ID, Kind: "accepted", Target: r.Target, Consumers: []string{"one"}}); e != nil {
				return e
			}
			return aborted
		})
		eq(t, err, aborted)
		for _, table := range []string{"job_operations", "effects", "jobs", "outbox_events", "event_deliveries"} {
			eq(t, scalar[int](t, second, "SELECT COUNT(*) FROM "+table), 0)
		}
	}
	first, _, err := submit(db, r, Task{})
	must(t, err)
	r.RequestID = "changed"
	op, id, err := submit(second, r, Task{Kind: "check"})
	must(t, err)
	eq(t, id, "")
	eq(t, op.ID, first.ID)
	eq(t, op.Status, Succeeded)
	eq(t, op.Result, r.Target)
	eq(t, scalar[int](t, db, "SELECT COUNT(*) FROM jobs"), 0)
	for _, update := range []func(*Request){
		func(x *Request) { x.Target = "other" }, func(x *Request) { x.Version = "v2" },
		func(x *Request) { x.Params = map[string]any{"purpose": "cover", "items": []int{1, 2}} },
		func(x *Request) { x.Params = map[string]any{"purpose": "avatar", "items": []int{2, 1}} },
	} {
		changed := r
		update(&changed)
		_, _, err = submit(second, changed, Task{})
		eq(t, err, ErrConflict)
	}
	for _, actor := range [][2]string{{"member", "456"}, {"staff", "123"}, {"", ""}} {
		_, err = Status(second, actor[0], actor[1], op.ID)
		eq(t, err, gorm.ErrRecordNotFound)
	}
	_, err = Status(second, r.Domain, r.Subject, op.ID)
	must(t, err)
	pool, err := second.DB()
	must(t, err)
	must(t, pool.Close())
	if _, err = Lookup(second, r); err == nil || errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal("unknown commit misreported")
	}
	if _, _, err = submit(second, sample("never"), Task{}); err == nil {
		t.Fatal("accepted on disconnected pool")
	}
	_, err = Lookup(db, sample("never"))
	eq(t, err, gorm.ErrRecordNotFound)
}

func waitUntil(t *testing.T, ok func() bool) {
	t.Helper()
	end := time.Now().Add(12 * time.Second)
	for !ok() {
		if time.Now().After(end) {
			t.Fatal("timed out waiting for condition")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
