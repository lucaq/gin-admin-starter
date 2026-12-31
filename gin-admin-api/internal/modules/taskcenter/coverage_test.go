package taskcenter

import (
	"crypto/rand"
	"errors"
	"fmt"
	"gin-admin-api/internal/modules/jobs"
	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/modules/system/service"
	"gin-admin-api/internal/platform/authz"
	"gorm.io/gorm"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLiveGrantsAndConcurrentBoot(t *testing.T) {
	b := testCenter(t)
	db := b.DB
	must(t, db.Exec("UPDATE admin_users SET is_super_admin=0 WHERE id=2").Error)
	must(t, db.Exec("INSERT INTO admin_user_roles SELECT 2,id FROM admin_roles WHERE code='super_admin'").Error)
	must(t, db.Exec("INSERT INTO casbin_rule(ptype,v0,v1) VALUES('g','user:2','role:super_admin')").Error)
	start := make(chan struct{})
	errs := make(chan error, 4)
	var wg sync.WaitGroup
	for range 4 {
		e, err := authz.NewMemory()
		must(t, err)
		b.Auth = e
		wg.Go(func() { <-start; errs <- service.NewAuthorizationService(repository.New(db), e).Rebuild(t.Context()) })
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		must(t, err)
	}
	id, _ := task(t, b)
	scoped := actor(b, 2)
	must(t, scoped.authorize())
	check(t, scoped.can("list"), "missing role")
	page, err := scoped.list("jobs", nil)
	must(t, err)
	check(t, page.num("total") == 0, page)
	_, err = scoped.detail("jobs", id, false)
	check(t, errors.Is(err, errMissing), err)
	scoped.scopes = []Scope{{Domain: "test", Subject: "a"}}
	page, err = scoped.list("jobs", nil)
	must(t, err)
	check(t, page.num("total") == 1, page)
	must(t, db.Exec("UPDATE admin_roles SET data_scope='SELF' WHERE code='super_admin'").Error)
	nodes, e := repository.New(db).PermissionNodesForUser(t.Context(), 2, false)
	must(t, e)
	for _, code := range service.Permissions(nodes, false) {
		check(t, code != "task:schedule:list" && code != "task:worker:list" && code != "task:limit:list", code)
	}
	must(t, db.Exec("DELETE FROM admin_user_roles WHERE user_id=2").Error)
	must(t, scoped.authorize())
	check(t, !scoped.can("list"), "stale grants")
}
func TestOverviewBoundaries(t *testing.T) {
	b := testCenter(t)
	s := actor(b, 1)
	for _, x := range []struct {
		state   string
		seconds int64
	}{{"queued", -40}, {"queued", 20}, {"running", -10}, {"running", 60}, {"retrying", -20}, {"retrying", 1}, {"reconciling", -5}, {"reconciling", 0}} {
		id, _ := task(t, b)
		must(t, b.DB.Exec("UPDATE jobs SET status=?,ready_at=NULLIF(?,?) WHERE id=?", x.state, s.now+x.seconds*1000000, s.now, id).Error)
	}
	for i, status := range []string{"succeeded", "succeeded", "succeeded", "failed", "cancelled", "cancelled", "expired", "failed", "failed"} {
		id, _ := task(t, b)
		now := s.now - 1
		switch i {
		case 0:
			now = s.now - (24 * time.Hour).Microseconds()
		case 7:
			now = s.now
		case 8:
			now = s.now - (24 * time.Hour).Microseconds() - 1
		}
		must(t, b.DB.Exec("UPDATE jobs SET status=?,finished_at=?,ready_at=NULL WHERE id=?", status, now, id).Error)
	}
	for _, key := range []string{"running", "reconciling", "takeover", "delayed", "review", "ready"} {
		page, e := s.list("jobs", url.Values{"attention": {key}})
		must(t, e)
		check(t, page.num("total") == 1, key, page)
	}
	data, err := s.overview(nil)
	must(t, err)
	q := data["queue"].(row)
	check(t, q.num("backlog") == 4 && q.num("oldest_seconds") == 40 && q.num("review") == 1, q)
	check(t, data["success_rate"] == float64(75) && data["totals"].(row).num("cancelled") == 2, data["totals"])
	for k, n := range map[string]int{"1h": 60, "24h": 24, "7d": 28, "30d": 30} {
		data, err = s.overview(url.Values{"window": {k}})
		must(t, err)
		check(t, len(data["trend"].([]row)) == n, k)
	}
	page, err := s.list("jobs", url.Values{"attention": {"backlog"}})
	must(t, err)
	check(t, page.num("total") == 4, page)
}
func TestAtomicAuditRollback(t *testing.T) {
	b := testCenter(t)
	id, _ := task(t, b)
	must(t, b.DB.Exec("UPDATE jobs SET status='reconciling',executions=3,ready_at=NULL WHERE id=?", id).Error)
	cmd := row{"reason": "preflight", "revision": detail(t, b, "jobs", id)["revision"], "mode": "relaunch"}
	pool, err := b.DB.DB()
	must(t, err)
	_, err = pool.Exec("CREATE TRIGGER fail_audit BEFORE UPDATE ON task_management_actions FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='fault'")
	must(t, err)
	key := rand.Text()
	_, e := issue(b, 1, "jobs", id, "advance", key, cmd)
	check(t, e != nil, "expected rollback")
	r := detail(t, b, "jobs", id)
	check(t, r["status"] == "reconciling" && r.num("executions") == 3, r)
	for _, res := range []string{"actions", "jobs"} {
		page, e := actor(b, 1).list(res, nil)
		must(t, e)
		check(t, page.num("total") == map[string]int64{"actions": 0, "jobs": 1}[res], page)
	}
	_, err = pool.Exec("DROP TRIGGER fail_audit")
	must(t, err)
	_, e = issue(b, 1, "jobs", id, "advance", key, cmd)
	must(t, e)
	check(t, detail(t, b, "jobs", id)["status"] == "failed", "source not closed")
	b.Writes = false
	_, e = actor(b, 1).lookup(key)
	must(t, e)
}
func TestReviewAndReconcileOnly(t *testing.T) {
	b := testCenter(t)
	id, op := task(t, b)
	must(t, b.DB.Exec("UPDATE jobs SET external_id='external',status='cancelled',ready_at=NULL WHERE id=?", id).Error)
	p := b.Policies[Key{"report", 1}]
	r := detail(t, b, "jobs", id)
	check(t, len(r["available_actions"].([]string)) == 0, r)
	p.Verification = func(tx *gorm.DB, w Work) (jobs.Request, jobs.Task, error) {
		return jobs.Request{Target: w.ID}, jobs.Task{Kind: "verify", Target: w.ID, Format: 1}, nil
	}
	b.Policies[Key{"report", 1}] = p
	cmd := row{"revision": detail(t, b, "jobs", id)["revision"], "reason": "lookup"}
	_, e := issue(b, 1, "jobs", id, "reconcile", rand.Text(), cmd)
	must(t, e)
	_, e = issue(b, 2, "jobs", id, "reconcile", rand.Text(), cmd)
	check(t, errors.Is(e, errConflict), e)
	var n int64
	must(t, b.DB.Raw("SELECT COUNT(*) FROM jobs WHERE (kind='verify' AND external_id IS NULL) OR (operation_id=? AND external_id='external' AND status='cancelled')", op).Scan(&n).Error)
	check(t, n == 2, n)
}
func TestLimitsAndPermissions(t *testing.T) {
	b := testCenter(t)
	_, e := actor(b, 1).list("jobs", url.Values{"page_size": {"101"}})
	check(t, errors.Is(e, errInvalid), e)
	for _, body := range []row{{"mode": "advance"}, {"mode": "advance", "reason": "token=fixture", "revision": digest(1)}, {"mode": "advance", "revision": digest(1), "reason": "test", "script": "noop"}} {
		_, e = issue(b, 1, "jobs", "id", "advance", rand.Text(), body)
		check(t, errors.Is(e, errInvalid), e)
	}
	global := detail(t, b, "limits", fmt.Sprintf("%x", hash("")))
	_, e = issue(b, 1, "limits", global.str("id"), "limit", rand.Text(), row{"reason": "test", "revision": global["revision"], "concurrency": 4, "paused": true})
	check(t, errors.Is(e, jobs.ErrInvalid), e)
}

func TestCancelRechecksExternalAndRevocation(t *testing.T) {
	b := testCenter(t)
	id, op := task(t, b)
	cmd := row{"revision": detail(t, b, "operations", op)["revision"], "reason": "cancel"}
	tx := b.DB.Begin()
	must(t, tx.Error)
	defer tx.Rollback()
	var connection int64
	must(t, tx.Raw("SELECT CONNECTION_ID()").Scan(&connection).Error)
	must(t, tx.Exec("UPDATE job_operations SET status=status WHERE id=?", op).Error)
	enforcer, e := authz.NewMemory()
	must(t, e)
	must(t, enforcer.MarkReady())
	b.Auth = enforcer
	done := make(chan error, 1)
	go func() { _, e := issue(b, 2, "operations", op, "cancel", rand.Text(), cmd); done <- e }()
	// Observe the exact blocker before revoking the actor in another transaction.
	until := time.Now().Add(5 * time.Second)
	for {
		var waiting bool
		must(t, b.DB.Raw("SELECT EXISTS(SELECT 1 FROM performance_schema.data_lock_waits w JOIN performance_schema.threads x ON x.thread_id=w.blocking_thread_id WHERE x.processlist_id=?)", connection).Scan(&waiting).Error)
		if waiting {
			break
		}
		if time.Now().After(until) {
			t.Fatal("command never waited on operation")
		}
		time.Sleep(10 * time.Millisecond)
	}
	must(t, b.DB.Exec("UPDATE admin_users SET is_super_admin=0 WHERE id=2").Error)
	must(t, tx.Commit().Error)
	check(t, errors.Is(<-done, errDenied), "revoked during wait")
	must(t, b.DB.Exec("UPDATE jobs SET external_id='provider-marker' WHERE id=?", id).Error)
	p := b.Policies[Key{"report", 1}]
	p.Validate = func(_ *gorm.DB, _ uint64, w Work, _ string) error {
		if w.ExternalID != "" {
			return errDenied
		}
		return nil
	}
	b.Policies[Key{"report", 1}] = p
	r := detail(t, b, "operations", op)
	check(t, !strings.Contains(fmt.Sprint(r), "provider-marker"), "leaked reference")
	cmd["revision"] = r["revision"]
	_, e = issue(b, 1, "operations", op, "cancel", rand.Text(), cmd)
	check(t, errors.Is(e, errDenied), e)
	check(t, detail(t, b, "jobs", id)["status"] == "queued", "wrongly cancelled")
}
func TestDeadlineAtRebuild(t *testing.T) {
	b := testCenter(t)
	id, op := task(t, b)
	must(t, b.DB.Exec("UPDATE jobs SET status='reconciling',executions=3,ready_at=NULL WHERE id=?", id).Error)
	p := b.Policies[Key{"report", 1}]
	rebuild := p.Rebuild
	p.Rebuild = func(tx *gorm.DB, w Work) (jobs.Request, jobs.Task, error) {
		if err := tx.Exec("UPDATE job_operations SET deadline="+clockSQL+"-1 WHERE id=?", op).Error; err != nil {
			return jobs.Request{}, jobs.Task{}, err
		}
		return rebuild(tx, w)
	}
	b.Policies[Key{"report", 1}] = p
	cmd := row{"revision": detail(t, b, "jobs", id)["revision"], "reason": "check", "mode": "relaunch"}
	_, e := issue(b, 1, "jobs", id, "advance", rand.Text(), cmd)
	check(t, errors.Is(e, jobs.ErrInvalid), e)
	check(t, detail(t, b, "jobs", id)["status"] == "reconciling", "deadline ignored")
}
