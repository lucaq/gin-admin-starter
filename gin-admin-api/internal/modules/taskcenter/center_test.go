package taskcenter

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gin-admin-api/internal/modules/jobs"
	"gin-admin-api/internal/platform/scheduler"
	"github.com/gin-gonic/gin"
	"github.com/pressly/goose/v3"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"net/http/httptest"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"
)

func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func check(t *testing.T, ok bool, v ...any) {
	t.Helper()
	if !ok {
		t.Fatal(v...)
	}
}
func fresh(t *testing.T) *gorm.DB {
	sock := os.Getenv("GIN_JOBS_TEST_SOCKET")
	if sock == "" {
		t.Skip("requires isolated MySQL")
	}
	info, e := os.Stat(sock)
	must(t, e)
	check(t, info.Mode()&os.ModeSocket != 0, "not socket")
	open := func(name string) *gorm.DB {
		db, e := gorm.Open(mysql.Open("root@unix("+sock+")/"+name+"?parseTime=true"), &gorm.Config{PrepareStmt: true, Logger: logger.Default.LogMode(logger.Silent)})
		must(t, e)
		pool, e := db.DB()
		must(t, e)
		t.Cleanup(func() { pool.Close() })
		return db
	}
	root := open("")
	schema := "tc_" + rand.Text()
	must(t, root.Exec("CREATE DATABASE "+schema+" CHARACTER SET utf8mb4").Error)
	t.Cleanup(func() {
		if err := root.Exec("DROP DATABASE " + schema).Error; err != nil {
			t.Error(err)
		}
	})
	db := open(schema)
	pool, e := db.DB()
	must(t, e)
	p, e := goose.NewProvider(goose.DialectMySQL, pool, os.DirFS("../../../migrations"))
	must(t, e)
	_, e = p.UpTo(t.Context(), 7)
	must(t, e)
	must(t, db.Exec("INSERT INTO admin_users(username,nickname,password_hash,primary_department_id,status,is_super_admin,must_change_password) SELECT 'actor','actor','disabled',id,'ACTIVE',1,0 FROM admin_departments LIMIT 1").Error)
	must(t, db.Exec("INSERT INTO admin_users(username,nickname,password_hash,primary_department_id,status,is_super_admin,must_change_password) SELECT 'other','other','disabled',id,'ACTIVE',1,0 FROM admin_departments LIMIT 1").Error)
	must(t, db.Exec("INSERT INTO job_limits(kind,concurrency,paused) VALUES ('legacy',3,1)").Error)
	_, e = p.Up(t.Context())
	must(t, e)
	applied, e := p.Up(t.Context())
	must(t, e)
	check(t, len(applied) == 0, "not idempotent")
	return db
}
func testCenter(t *testing.T) *Center {
	db := fresh(t)
	return &Center{DB: db, Writes: true, Scheduling: true, Policies: map[Key]Policy{{"report", 1}: {
		Advance: true, Cancel: true, Lookup: true, CloseExhausted: true,
		Validate: func(*gorm.DB, uint64, Work, string) error { return nil },
		Rebuild: func(_ *gorm.DB, w Work) (jobs.Request, jobs.Task, error) {
			return jobs.Request{Domain: "test", Subject: "a", Action: "again", Target: w.Target}, jobs.Task{Kind: w.Kind, Format: 1, Target: w.Target}, nil
		},
	}}, Consumers: map[Consumer]bool{{Key{"fact", 1}, "b"}: true}}
}
func actor(b *Center, id uint64) *session {
	return &session{Center: b, db: b.DB, uid: id, super: true, now: time.Now().UnixMicro()}
}
func detail(t *testing.T, b *Center, res, id string) row {
	t.Helper()
	r, e := actor(b, 1).detail(res, id, false)
	must(t, e)
	return r
}
func issue(b *Center, user uint64, res, id, op, key string, body row) (row, error) {
	data, _ := json.Marshal(body)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/", bytes.NewReader(data))
	c.Request.Header.Set("Idempotency-Key", key)
	return actor(b, user).command(c, res, id, op)
}
func task(t *testing.T, b *Center) (string, string) {
	op, _, err := jobs.NewQueue(b.DB, true).Submit(t.Context(), jobs.Request{Domain: "test", Subject: "a", Action: "first", Key: rand.Text(), Target: "example"}, jobs.Task{Kind: "report"})
	must(t, err)
	var id string
	must(t, b.DB.Raw("SELECT id FROM jobs WHERE operation_id=?", op.ID).Scan(&id).Error)
	return id, op.ID
}
func TestCenterCommands(t *testing.T) {
	gin.SetMode(gin.TestMode)
	b := testCenter(t)
	db := b.DB
	id, _ := task(t, b)
	must(t, db.Exec("UPDATE jobs SET status='retrying',ready_at="+clockSQL+"+60000000 WHERE id=?", id).Error)
	cmd := row{"reason": "test", "revision": detail(t, b, "jobs", id)["revision"], "mode": "advance"}
	key := rand.Text()
	var wg sync.WaitGroup
	out := [2]row{}
	errs := [2]error{}
	for i := range 2 {
		wg.Go(func() { out[i], errs[i] = issue(b, 1, "jobs", id, "advance", key, cmd) })
	}
	wg.Wait()
	for _, e := range errs {
		must(t, e)
	}
	check(t, out[0]["id"] == out[1]["id"], out)
	got, e := actor(b, 1).lookup(key)
	must(t, e)
	check(t, got["id"] == out[0]["id"], got)
	_, e = actor(b, 2).lookup(key)
	check(t, errors.Is(e, errMissing), e)
	cmd["reason"] = "different"
	_, e = issue(b, 1, "jobs", id, "advance", key, cmd)
	check(t, errors.Is(e, errConflict), e)
	must(t, db.Exec("UPDATE jobs SET status='failed',ready_at=NULL WHERE id=?", id).Error)
	cmd = row{"reason": "test", "revision": detail(t, b, "jobs", id)["revision"], "mode": "relaunch"}
	for i := range 2 {
		wg.Go(func() { out[i], errs[i] = issue(b, uint64(i+1), "jobs", id, "advance", rand.Text(), cmd) })
	}
	wg.Wait()
	check(t, (errs[0] == nil && errors.Is(errs[1], errConflict)) || (errs[1] == nil && errors.Is(errs[0], errConflict)), errs)
	var count int64
	must(t, db.Raw("SELECT COUNT(*) FROM task_management_actions WHERE source_job=?", id).Scan(&count).Error)
	check(t, count == 1, count)
	_, op := task(t, b)
	before := detail(t, b, "operations", op)
	must(t, db.Exec("UPDATE jobs SET generation=generation+1 WHERE operation_id=?", op).Error)
	cmd = row{"reason": "test", "revision": before["revision"]}
	_, e = issue(b, 1, "operations", op, "cancel", rand.Text(), cmd)
	check(t, errors.Is(e, errConflict), e)
	cmd["revision"] = detail(t, b, "operations", op)["revision"]
	_, e = issue(b, 1, "operations", op, "cancel", rand.Text(), cmd)
	must(t, e)
	check(t, detail(t, b, "operations", op)["status"] == "cancelled", "not cancelled")
	id, _ = task(t, b)
	must(t, db.Exec("UPDATE jobs SET status='reconciling',ready_at=NULL,external_id='private-marker' WHERE id=?", id).Error)
	job := detail(t, b, "jobs", id)
	check(t, !bytes.Contains([]byte(fmt.Sprint(job)), []byte("private-marker")), job)
	_, e = issue(b, 1, "jobs", id, "reconcile", rand.Text(), row{"reason": "verify", "revision": job["revision"]})
	must(t, e)
	for _, res := range []string{"jobs", "events", "actions", "executions", "workers", "schedules", "limits"} {
		_, e := actor(b, 1).list(res, url.Values{})
		must(t, e)
	}
	_, e = actor(b, 1).overview(url.Values{})
	must(t, e)
}
func TestEventAndLimit(t *testing.T) {
	b := testCenter(t)
	db := b.DB
	_, op := task(t, b)
	must(t, db.Transaction(func(tx *gorm.DB) error {
		return jobs.Emit(tx, jobs.Event{OperationID: op, Kind: "fact", Target: "t", Revision: 1, Consumers: []string{"a", "b"}})
	}))
	must(t, db.Exec("UPDATE event_deliveries SET attempts=5,reason='needs_review',ready_at=NULL").Error)
	must(t, db.Exec("INSERT INTO event_receipts SELECT event_id,consumer,"+clockSQL+" FROM event_deliveries WHERE consumer='a'").Error)
	var event string
	must(t, db.Raw("SELECT id FROM outbox_events").Scan(&event).Error)
	d := detail(t, b, "events", event)["deliveries"].([]row)
	check(t, d[0]["status"] == "received" && d[1]["status"] == "needs_review", d)
	body := row{"reason": "test", "revision": d[1]["revision"], "consumer": "b"}
	_, err := issue(b, 1, "events", event, "redeliver", rand.Text(), body)
	must(t, err)
	_, err = issue(b, 2, "events", event, "redeliver", rand.Text(), body)
	check(t, errors.Is(err, errConflict), err)
	w := jobs.NewWorker(db)
	poison := errors.New("synthetic consumer failure")
	w.Consume("b", "fact", 1, func(tx *gorm.DB, e jobs.Event) error { return poison })
	_, err = w.RunOnce(t.Context())
	check(t, errors.Is(err, poison), err)
	d = detail(t, b, "events", event)["deliveries"].([]row)
	check(t, d[1].num("attempts") == 6 && d[1]["status"] == "needs_review" && d[1]["ready_at"] == nil, d)
	ran, err := w.RunOnce(t.Context())
	must(t, err)
	check(t, !ran, "manual retry reset automatic budget")
	limit := hex.EncodeToString(hash("report"))
	for _, paused := range []bool{true, false} {
		body = row{"revision": detail(t, b, "limits", limit)["revision"], "reason": "test", "paused": paused, "inherit": true}
		_, err = issue(b, 1, "limits", limit, "limit", rand.Text(), body)
		must(t, err)
		got := detail(t, b, "limits", limit)
		check(t, got.yes("paused") == paused && got["concurrency"] == nil, got)
	}
}
func TestManualPlan(t *testing.T) {
	b := testCenter(t)
	def := scheduler.Task{Name: "minute", Mode: scheduler.Singleton, Schedule: scheduler.Cron("* * * * *"), Misfire: scheduler.FireOnce, JobKind: "report", Format: 1}
	var err error
	b.Plans, err = scheduler.Catalog(time.UTC, []scheduler.Task{def})
	must(t, err)
	b.Manual = map[PlanKey]bool{{"minute", "global"}: true}
	bts, _ := json.Marshal([]any{def, "UTC", false})
	must(t, b.DB.Exec("INSERT INTO scheduled_tasks(name,scope_key,definition_hash,schedule_spec,timezone,misfire,next_at) VALUES('minute','global',?,'* * * * *','UTC','once',"+clockSQL+"+60000000)", hash(string(bts))).Error)
	plans, err := actor(b, 1).list("schedules", nil)
	must(t, err)
	id := plans["items"].([]row)[0].str("id")
	must(t, b.DB.Exec("INSERT INTO scheduled_tasks(name,scope_key,definition_hash,schedule_spec,timezone,misfire,next_at,job_kind) SELECT name,'local:other',definition_hash,schedule_spec,timezone,misfire,next_at,'' FROM scheduled_tasks").Error)
	for _, test := range []struct {
		delivery, matched string
		count             int64
	}{{"reliable", "1", 1}, {"callback", "0", 1}, {"unknown", "0", 0}, {"callback", "1", 0}} {
		filtered, e := actor(b, 1).list("schedules", url.Values{"delivery": {test.delivery}, "registered": {test.matched}, "page_size": {"1"}})
		must(t, e)
		check(t, filtered.num("total") == test.count, test, filtered)
	}
	must(t, b.DB.Exec("INSERT INTO worker_instances(id,version,capabilities,scheduler_role,concurrency,active_slots,wake_mode,started_at,heartbeat_at,heartbeat_interval,runtime_info) VALUES('matching','test',JSON_ARRAY(),'follower',2,0,'stream',1,"+clockSQL+",15000000,JSON_OBJECT('formats',JSON_ARRAY('report@1')))").Error)
	info := detail(t, b, "schedules", id)
	check(t, info.num("matching_workers") == 1 && info["delivery"] == "reliable", info)
	legacy, e := actor(b, 1).list("schedules", url.Values{"mode": {"singleton"}, "kind": {"report"}, "registered": {"1"}})
	must(t, e)
	check(t, legacy.num("total") == 1, "catalog metadata not yet backfilled")
	viewer := actor(b, 2)
	viewer.super = false
	viewer.global = map[string]bool{"task:schedule:list": true}
	hidden, e := viewer.detail("schedules", id, false)
	must(t, e)
	_, leaked := hidden["matching_workers"]
	check(t, !leaked, "worker count without permission")
	must(t, b.DB.Exec("UPDATE scheduled_tasks SET next_at=123 WHERE scope_key='global'").Error)
	info = detail(t, b, "schedules", id)
	check(t, info["pending_from"] == instant(123) && info["pending_until"] != nil, info)
	must(t, b.DB.Exec("UPDATE scheduled_tasks SET next_at="+clockSQL+"+60000000 WHERE scope_key='global'").Error)
	delete(b.Manual, PlanKey{"minute", "global"})
	b.Manual[PlanKey{"minute", "other"}] = true
	check(t, len(detail(t, b, "schedules", id)["available_actions"].([]string)) == 1, "unexpected manual permission")
	b.Manual[PlanKey{"minute", "global"}] = true
	policy := b.Policies[Key{"report", 1}]
	delete(b.Policies, Key{"report", 1})
	b.Policies[Key{"report", 2}] = policy
	check(t, len(detail(t, b, "schedules", id)["available_actions"].([]string)) == 0, "wrong format")
	b.Policies[Key{"report", 1}] = policy
	plan := detail(t, b, "schedules", id)
	cmd := row{"reason": "test", "revision": plan["revision"]}
	_, err = issue(b, 1, "schedules", id, "trigger", rand.Text(), cmd)
	must(t, err)
	_, err = issue(b, 2, "schedules", id, "trigger", rand.Text(), cmd)
	check(t, errors.Is(err, errConflict), err)
	current := detail(t, b, "schedules", id)
	check(t, plan["next_at"] == current["next_at"], current)
	runs, err := actor(b, 1).runs(id, nil)
	must(t, err)
	check(t, runs.num("total") == 1, runs)
	for _, enabled := range []bool{false, true} {
		cmd = row{"revision": current["revision"], "reason": "test", "enabled": enabled}
		_, err = issue(b, 1, "schedules", id, "status", rand.Text(), cmd)
		must(t, err)
		current = detail(t, b, "schedules", id)
		check(t, current.yes("enabled") == enabled && (current["next_at"] != nil) == enabled, current)
	}
}
