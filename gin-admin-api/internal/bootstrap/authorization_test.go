package bootstrap

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"errors"
	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/modules/system/service"
	"gin-admin-api/internal/platform/auth"
	"gin-admin-api/internal/platform/session"
)

func requireOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Start a complete API on a kernel-assigned port in a separate process.
// File descriptor 3 carries only the loopback address.
func TestAuthorizationNode(t *testing.T) {
	if os.Getenv("GIN_AUTHZ_NODE") == "" {
		t.Skip("subprocess only")
	}
	a, err := New()
	requireOK(t, err)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	requireOK(t, err)
	f := os.NewFile(3, "ready")
	fmt.Fprintln(f, l.Addr())
	f.Close()
	// No background monitor: the first request alone must catch up.
	requireOK(t, a.server.Serve(l))
}

type instance struct {
	base    string
	process *os.Process
}

func startNode(t *testing.T) instance {
	r, w, err := os.Pipe()
	requireOK(t, err)
	defer r.Close()
	cmd := exec.Command(os.Args[0], "-test.run=^TestAuthorizationNode$")
	cmd.Env = append(os.Environ(), "GIN_AUTHZ_NODE=1")
	cmd.ExtraFiles = []*os.File{w}
	cmd.Stderr = os.Stderr
	requireOK(t, cmd.Start())
	w.Close()
	t.Cleanup(func() {
		if err := cmd.Process.Kill(); err != nil {
			t.Error("API exited early", err)
		}
		_ = cmd.Wait()
	})
	requireOK(t, r.SetReadDeadline(time.Now().Add(12*time.Second)))
	buf := make([]byte, 100)
	n, err := r.Read(buf)
	requireOK(t, err)
	return instance{"http://" + strings.TrimSpace(string(buf[:n])), cmd.Process}
}

type payload map[string]any

func (node instance) call(t *testing.T, token, method, path string, body payload, want int, background ...bool) payload {
	t.Helper()
	data, err := json.Marshal(body)
	requireOK(t, err)
	if body == nil {
		data = nil
	}
	if !strings.HasPrefix(path, "/readyz") {
		path = "/api/admin/v1" + path
	}
	req, err := http.NewRequest(method, node.base+path, bytes.NewReader(data))
	requireOK(t, err)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if len(background) > 0 {
		req.Header.Set("X-Request-Mode", "background")
	}
	res, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	requireOK(t, err)
	defer res.Body.Close()
	var envelope struct {
		Code string
		Data json.RawMessage
	}
	_ = json.NewDecoder(res.Body).Decode(&envelope)
	if res.StatusCode != want {
		t.Fatalf("%s %s got %d (%s), want %d", method, path, res.StatusCode, envelope.Code, want)
	}
	var out payload
	_ = json.Unmarshal(envelope.Data, &out)
	return out
}

func TestAuthorizationCluster(t *testing.T) {
	dir := os.Getenv("GIN_AUTHZ_DIR")
	if dir == "" {
		t.Skip("use make test-authz")
	}
	if !strings.HasPrefix(dir, "/tmp/gin-jobs.") || os.Getenv("DB_DSN") != "root@unix("+dir+"/m.sock)/authz?parseTime=true" || os.Getenv("REDIS_ADDR") != dir+"/r.sock" {
		t.Fatal("expected isolated services")
	}
	app, err := New()
	requireOK(t, err)
	db := app.db
	dbExec := func(sql string) {
		t.Helper()
		requireOK(t, func() error {
			pool, e := db.DB()
			if e != nil {
				return e
			}
			_, e = pool.Exec(sql)
			return e
		}())
	}
	value := func(sql string) string { t.Helper(); var v string; requireOK(t, db.Raw(sql).Scan(&v).Error); return v }
	expect := func(sql, v string) {
		t.Helper()
		if got := value(sql); got != v {
			t.Fatalf("%s got %s want %s", sql, got, v)
		}
	}
	rev := "SELECT revision FROM admin_authz_revision"
	expect(rev, "1")
	rejectAudit := "CREATE TRIGGER fail_audit BEFORE INSERT ON admin_operation_logs FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='test failure'"
	pass := "A1" + rand.Text()
	bootstrap := func(name string) error {
		cmd := exec.Command(filepath.Join(dir, "admin"), "bootstrap", "--username", name)
		cmd.Stdin = strings.NewReader(pass + "\n")
		return cmd.Run()
	}
	dbExec(rejectAudit)
	if bootstrap("first") == nil {
		t.Fatal("accepted without audit")
	}
	expect("SELECT count(*) FROM admin_users", "0")
	dbExec("DROP TRIGGER fail_audit")
	var wg sync.WaitGroup
	var wins atomic.Int32
	start := make(chan struct{})
	for _, name := range []string{"first", "second"} {
		wg.Go(func() {
			<-start
			if bootstrap(name) == nil {
				wins.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("expected one bootstrap", wins.Load())
	}
	expect("SELECT COUNT(*) FROM admin_operation_logs WHERE action='user:bootstrap' AND result='SUCCESS'", "1")
	expect(rev, "2")
	username := value("SELECT username FROM admin_users")
	t.Log("M04 audit rollback, concurrent CLI bootstrap")
	cfg := app.config
	svc := service.NewAdminAuthService(repository.New(db, cfg.Admin.Auth), auth.NewTokenManager(cfg.Admin.JWT), cfg.Admin.Auth, session.NewStore(app.redis, cfg.Redis.KeyPrefix+"admin:"))
	login := func(user, pw string) service.Bootstrap {
		t.Helper()
		b, err := svc.Login(t.Context(), user, pw, service.ClientInfo{})
		requireOK(t, err)
		return b
	}
	var a, b, c instance
	for _, node := range []*instance{&a, &b, &c} {
		wg.Go(func() { *node = startNode(t) })
	}
	wg.Wait()
	expect(rev, "2")
	var checked model.User
	requireOK(t, db.First(&checked).Error)
	// Exercise the real login path and the row-locked failure counter.
	for range cfg.Admin.Auth.MaxLoginAttempts - 1 {
		wg.Go(func() {
			if _, e := svc.Login(t.Context(), username, "wrong", service.ClientInfo{}); e != service.ErrInvalidCredentials {
				t.Error("unexpected login failure class")
			}
		})
	}
	wg.Wait()
	expect("SELECT failed_login_count FROM admin_users", fmt.Sprint(cfg.Admin.Auth.MaxLoginAttempts-1))
	_, _ = svc.Login(t.Context(), username, "wrong", service.ClientInfo{})
	if _, e := svc.Login(t.Context(), username, pass, service.ClientInfo{}); e != service.ErrAccountUnavailable {
		t.Fatal("lockout not enforced")
	}
	if e := repository.New(db).CompleteLogin(t.Context(), checked, &model.Session{}, time.Now); !errors.Is(e, repository.ErrActorExpired) {
		t.Fatal("stale password check reset lockout")
	}
	dbExec("UPDATE admin_users SET locked_until=UTC_TIMESTAMP()-INTERVAL 1 SECOND")
	first := login(username, pass)
	expect("SELECT COUNT(*) FROM admin_users WHERE failed_login_count=0 AND locked_until IS NULL AND last_login_at IS NOT NULL", "1")
	t.Log("H09 concurrent failures, threshold, expiry and reset")
	newPass := pass + "b"
	pw := payload{"current_password": pass, "new_password": newPass}
	a.call(t, first.Token, "GET", "/users", nil, 403, true)
	dbExec(rejectAudit)
	a.call(t, first.Token, "PUT", "/auth/password", pw, 500)
	dbExec("DROP TRIGGER fail_audit")
	a.call(t, first.Token, "PUT", "/auth/password", pw, 204)
	token := login(username, newPass).Token
	seen := "SELECT last_seen_at FROM admin_sessions WHERE revoked_at IS NULL"
	before := value(seen)
	for _, node := range []instance{a, b, c} {
		node.call(t, token, "GET", "/users", nil, 200, true)
	}
	expect(seen, before)
	a.call(t, token, "GET", "/users", nil, 200)
	if value(seen) == before {
		t.Fatal("manual request did not renew")
	}
	grant := value("SELECT id FROM admin_permission_nodes WHERE permission_code='user:list'")
	var nodeID int
	_, err = fmt.Sscan(grant, &nodeID)
	requireOK(t, err)
	makeRole := func(code string) {
		a.call(t, token, "POST", "/roles", payload{"code": code, "name": code, "level": 20, "enabled": true, "dataScope": "ALL"}, 201)
	}
	makeRole("reader")
	makeRole("observer")
	roleSQL := "SELECT id FROM admin_roles WHERE code="
	role := value(roleSQL + "'reader'")
	path := "/roles/" + role + "/permissions"
	set := func(ids ...int) {
		a.call(t, token, "PUT", path, payload{"permissionIds": append([]int{}, ids...)}, 200)
	}
	set(nodeID)
	roleID := func(code string) int {
		var id int
		_, err := fmt.Sscan(value(roleSQL+"'"+code+"'"), &id)
		requireOK(t, err)
		return id
	}
	form := payload{"username": "reader1", "nickname": "Reader", "password": pass, "primary_department_id": 1, "role_ids": []int{roleID("reader")}, "job_ids": []int{1}}
	a.call(t, token, "POST", "/users", form, 201)
	user := "/users/" + value("SELECT id FROM admin_users WHERE username='reader1'")
	member := login("reader1", pass)
	b.call(t, member.Token, "PUT", "/auth/password", pw, 204)
	member = login("reader1", newPass)
	for _, node := range []instance{b, c} {
		node.call(t, member.Token, "GET", "/users", nil, 200)
	}
	requireOK(t, c.process.Signal(syscall.SIGSTOP))
	set()
	b.call(t, member.Token, "GET", "/users", nil, 401)
	set(nodeID)
	d := startNode(t)
	set()
	requireOK(t, c.process.Signal(syscall.SIGCONT))
	member = login("reader1", newPass)
	for _, node := range []instance{a, b, c, d} {
		node.call(t, member.Token, "GET", "/users", nil, 403)
	}
	t.Log("R01 R02 four API processes, paused replica, old session and fresh login denied")
	set(nodeID)
	delete(form, "password")
	form["expected_revision"] = "2"
	old := value(rev)
	dbExec(rejectAudit)
	form["role_ids"] = []int{roleID("observer")}
	a.call(t, token, "PUT", user, form, 500)
	expect(rev, old)
	dbExec("DROP TRIGGER fail_audit")
	updated := a.call(t, token, "PUT", user, form, 200)
	if updated["edit_revision"] != "3" {
		t.Fatal("wrong revision")
	}
	form["role_ids"] = []int{roleID("reader")}
	b.call(t, token, "PUT", user, form, 409)
	expect("SELECT count(*) FROM casbin_rule WHERE ptype='g' AND v1='role:reader'", "0")
	expect("SELECT count(*) FROM admin_operation_logs WHERE action='user:update' AND result='SUCCESS'", "1")
	dbExec("UPDATE admin_users SET edit_revision=9007199254740993 WHERE username='reader1'")
	form["expected_revision"] = "9007199254740993"
	form["role_ids"] = []int{roleID("observer")}
	old = value(rev)
	if d.call(t, token, "PUT", user, form, 200)["edit_revision"] != "9007199254740994" {
		t.Fatal("precision lost")
	}
	expect(rev, old)
	for _, bad := range []any{nil, 0, "0", "-1", "01", 42} {
		form["expected_revision"] = bad
		b.call(t, token, "PUT", user, form, 400)
	}
	// Hold the publication barrier until the other HTTP transaction is
	// observably waiting. Then commit a newer authorization decision.
	tx := db.Begin()
	defer tx.Rollback()
	requireOK(t, tx.Exec("UPDATE admin_authz_revision SET revision=revision+1 WHERE id=1").Error)
	form["expected_revision"] = "9007199254740994"
	wg.Go(func() { b.call(t, token, "PUT", user, form, 409) })
	deadline := time.Now().Add(5 * time.Second)
	for value("SELECT COUNT(*) FROM performance_schema.data_lock_waits") == "0" {
		if time.Now().After(deadline) {
			t.Fatal("no observed revision lock wait")
		}
		time.Sleep(10 * time.Millisecond)
	}
	requireOK(t, tx.Commit().Error)
	wg.Wait()
	expect("SELECT edit_revision FROM admin_users WHERE username='reader1'", "9007199254740994")
	t.Log("R05 lock observed, revision committed, stale command rejected")
	dbExec("RENAME TABLE admin_authz_revision TO hidden_revision")
	c.call(t, token, "GET", "/users", nil, 503)
	c.call(t, "", "GET", "/readyz/admin", nil, 503)
	c.call(t, "", "GET", "/readyz", nil, 200)
	dbExec("RENAME TABLE hidden_revision TO admin_authz_revision")
	c.call(t, token, "GET", "/users", nil, 200)
	// PUT and PATCH must agree even if the directory has grandchildren.
	createNode := func(data payload) int {
		out := a.call(t, token, "POST", "/permission-nodes", data, 201)
		return int(out["value"].(map[string]any)["id"].(float64))
	}
	parent := payload{"type": "DIRECTORY", "title": "Reports", "name": "ReportGroup", "path": "/reports"}
	parentID := createNode(parent)
	menuID := createNode(payload{"parentId": parentID, "type": "MENU", "title": "Records", "name": "RecordView", "path": "records", "component": "UserView"})
	actionID := createNode(payload{"parentId": menuID, "type": "ACTION", "title": "Read records", "permission": "records:list"})
	set(actionID)
	policy := "SELECT COUNT(*) FROM casbin_rule WHERE ptype='p' AND v0='role:reader' AND v1='records:list'"
	expect(policy, "1")
	parent["enabled"] = false
	parentPath := fmt.Sprintf("/permission-nodes/%d", parentID)
	dbExec(rejectAudit)
	a.call(t, token, "PUT", parentPath, parent, 500)
	expect(policy, "1")
	dbExec("DROP TRIGGER fail_audit")
	a.call(t, token, "PUT", parentPath, parent, 200)
	b.call(t, token, "GET", "/auth/menus", nil, 200)
	expect(policy, "0")
	expect(fmt.Sprintf("SELECT COUNT(*) FROM admin_permission_nodes WHERE id IN (%d,%d,%d) AND status='DISABLED'", parentID, menuID, actionID), "3")
	b.call(t, token, "POST", "/permission-nodes", payload{"parentId": menuID, "type": "ACTION", "title": "Edit", "permission": "records:edit"}, 400)
	t.Log("PUT cascaded, old grant gone, reactivation blocked and menu audit rollback confirmed")
	// Check after a real session row wait using an injected clock.
	var active model.Session
	requireOK(t, db.Where("user_id=? AND revoked_at IS NULL", checked.ID).First(&active).Error)
	for _, op := range []string{"touch", "poll", "rotate"} {
		lock := db.Begin()
		requireOK(t, lock.Exec("UPDATE admin_sessions SET last_seen_at=last_seen_at WHERE id=?", active.ID).Error)
		result := make(chan error, 1)
		var expired atomic.Bool
		clock := func() time.Time {
			if expired.Load() {
				return active.LastSeenAt.Add(cfg.Admin.Auth.SessionIdleTTL)
			}
			return active.LastSeenAt
		}
		go func() {
			repo := repository.New(db, cfg.Admin.Auth)
			if op == "rotate" {
				result <- repo.RotateSession(t.Context(), active.ID, active.RefreshTokenHash, rand.Text(), clock)
			} else {
				result <- repo.TouchSession(t.Context(), active.ID, clock, op == "poll")
			}
		}()
		deadline = time.Now().Add(5 * time.Second)
		for value("SELECT COUNT(*) FROM performance_schema.data_lock_waits") == "0" {
			if time.Now().After(deadline) {
				lock.Rollback()
				t.Fatal("session lock not observed")
			}
			time.Sleep(10 * time.Millisecond)
		}
		expired.Store(true)
		requireOK(t, lock.Commit().Error)
		if !errors.Is(<-result, repository.ErrNotFound) {
			t.Fatal("expired session accepted", op)
		}
	}
	t.Log("I02 session row waits crossed idle deadline for manual, poll and rotate")
	if os.Getenv("GIN_AUTHZ_BROWSER") == "1" {
		sessionData, err := json.Marshal([]service.Bootstrap{login(username, newPass), login("reader1", newPass)})
		requireOK(t, err)
		browser := exec.Command("node", "../scripts/authz-browser.mjs", a.base, b.base)
		browser.Stdin = bytes.NewReader(sessionData)
		browser.Stderr = os.Stderr
		browser.Stdout = os.Stdout
		requireOK(t, browser.Run())
	}
	t.Log("C01 C03 C05 R06 A02 I01 conflict, precision, rollback, recovery and passive reads")
}
