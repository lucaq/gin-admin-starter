// Package taskcenter is the administrative read model and command boundary.
// No handlers, callbacks or elections run in the HTTP process.
package taskcenter

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"gin-admin-api/internal/modules/jobs"
	"gin-admin-api/internal/modules/system/model"
	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/modules/system/service"
	"gin-admin-api/internal/platform/authz"
	"gin-admin-api/internal/platform/scheduler"
	"gin-admin-api/internal/transport/http/middleware"
	"gin-admin-api/internal/transport/http/response"
	"gorm.io/gorm/clause"
)

type Key struct {
	Kind   string
	Format int
}

// Scope is an explicit business mapping from an administrator to whole
// operations. A nil resolver denies access to unscoped business data.
type Scope struct{ Domain, Subject string }
type Work struct {
	ID, Operation, Kind, Target, Version, Capability, Status, ExternalID string
	Format                                                               int
}
type Policy struct {
	NameZH, NameEN          string
	Advance, Cancel, Lookup bool
	// Validate must check current business authority/version in the same transaction.
	Validate       func(*gorm.DB, uint64, Work, string) error
	Rebuild        func(*gorm.DB, Work) (jobs.Request, jobs.Task, error)
	CloseExhausted bool
	// Build a dedicated query-only job. Never call the provider in this transaction.
	Verification func(*gorm.DB, Work) (jobs.Request, jobs.Task, error)
	Reference    func(Work) string
}
type Consumer struct {
	Key
	Name string
}
type PlanKey struct{ Name, Scope string }
type Center struct {
	SessionActive      func(model.Session, time.Time) bool
	DB                 *gorm.DB
	Auth               *authz.Enforcer
	Audit              *service.AuditService
	Writes, Scheduling bool
	Plans              *scheduler.Registry
	Policies           map[Key]Policy
	Consumers          map[Consumer]bool
	Manual             map[PlanKey]bool
	Scopes             func(*gorm.DB, uint64) ([]Scope, error)
}

const clockSQL = "CAST(UNIX_TIMESTAMP(CURRENT_TIMESTAMP(6))*1000000 AS SIGNED)"

var (
	errInvalid  = errors.New("invalid input")
	errDenied   = errors.New("access denied")
	errMissing  = errors.New("not found")
	errConflict = errors.New("state changed")
)

type session struct {
	*Center
	db          *gorm.DB
	uid         uint64
	sessionID   string
	authVersion uint64
	guard       bool
	super       bool
	permissions map[string]bool
	global      map[string]bool
	scopes      []Scope
	now         int64
}

func (s *session) can(code string) bool    { return s.super || s.permissions["task:"+code] }
func (s *session) system(code string) bool { return s.super || s.global["task:"+code] }

func (s *session) scope() (string, []any) {
	if s.super {
		return "1", nil
	}
	parts := []string{"0"}
	args := []any{}
	for _, v := range s.scopes {
		parts = append(parts, "(o.domain=? AND o.subject=?)")
		args = append(args, v.Domain, v.Subject)
	}
	return "(" + strings.Join(parts, " OR ") + ")", args
}

// Check the live role grants as well as the Casbin projection. This prevents
// a stale replica from retaining access after revocation on another API.
func (s *session) authorize() error {
	var u struct{ IsSuperAdmin bool }
	s.scopes = nil
	if s.Auth != nil && !s.Auth.Ready() {
		return repository.ErrAuthorizationUnavailable
	}
	sqlText := "SELECT u.is_super_admin FROM admin_users u JOIN admin_departments d ON d.id=u.primary_department_id WHERE d.status='ENABLED' AND u.id=? AND u.status='ACTIVE' AND u.deleted_at IS NULL AND NOT u.must_change_password"
	args := []any{s.uid}
	suffix := ""
	if s.guard {
		suffix = " FOR SHARE"
	}
	if s.sessionID != "" {
		sqlText += " AND u.auth_version=? AND EXISTS(SELECT 1 FROM admin_sessions a WHERE a.id=? AND a.user_id=u.id AND a.auth_version=u.auth_version AND a.revoked_at IS NULL AND a.expires_at>UTC_TIMESTAMP(6)" + suffix + ")"
		args = append(args, s.authVersion, s.sessionID)
	}
	r := s.db.Raw(sqlText+suffix, args...).Scan(&u)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		if s.sessionID != "" {
			return repository.ErrActorExpired
		}
		return errDenied
	}
	if s.guard && s.sessionID != "" {
		var active model.Session
		if err := s.db.Clauses(clause.Locking{Strength: "SHARE"}).Where("id=?", s.sessionID).First(&active).Error; err != nil {
			return err
		}
		if s.SessionActive == nil || !s.SessionActive(active, time.Now().UTC()) {
			return repository.ErrActorExpired
		}
	}
	s.super = u.IsSuperAdmin
	if s.super {
		return nil
	}
	var grants []struct{ Code, Scope string }
	if err := s.db.Raw(`SELECT p.permission_code code,r.data_scope scope FROM admin_user_roles u JOIN admin_roles r ON r.id=u.role_id
 JOIN admin_role_permissions a ON a.role_id=r.id JOIN admin_permission_nodes p ON p.id=a.permission_node_id
 WHERE u.user_id=? AND r.status='ENABLED' AND p.status='ENABLED' AND p.permission_code LIKE 'task:%'`+suffix, s.uid).Scan(&grants).Error; err != nil {
		return err
	}
	s.permissions = map[string]bool{}
	s.global = map[string]bool{}
	for _, g := range grants {
		ok, err := s.Auth.Enforce(s.db.Statement.Context, fmt.Sprintf("user:%d", s.uid), g.Code)
		if err != nil {
			return err
		}
		if ok {
			s.permissions[g.Code] = true
			if g.Scope == "ALL" {
				s.global[g.Code] = true
			}
		}
	}
	if s.Scopes != nil {
		var err error
		s.scopes, err = s.Scopes(s.db, s.uid)
		return err
	}
	return nil
}

var reads = map[string]string{"jobs": "list", "operations": "detail", "executions": "execution:list", "events": "event:list", "schedules": "schedule:list", "limits": "limit:list", "workers": "worker:list", "actions": "action:list", "overview": "overview"}
var writes = map[string]string{"advance": "retry", "relaunch": "retry", "cancel": "cancel", "reconcile": "reconcile", "status": "schedule:status", "trigger": "schedule:trigger", "redeliver": "event:redeliver", "limit": "limit:edit"}

func (s *session) allowed(resource, action string) bool {
	read := reads[resource]
	if resource == "jobs" && action != "" {
		read = "detail"
	}
	switch resource {
	case "schedules", "limits", "workers":
		return s.system(read) && (action == "" || s.system(writes[action]))
	}
	return s.can(read) && (action == "" || s.can(writes[action]))
}

func (b *Center) Register(group *gin.RouterGroup) {
	g := group.Group("/tasks")
	for res, perm := range reads {
		if res != "operations" {
			g.GET("/"+res, middleware.RequirePermission(b.Auth, "task:"+perm), b.handle(res, ""))
		}
		switch res {
		case "jobs":
			perm = "detail"
		case "overview", "executions":
			continue
		}
		g.GET("/"+res+"/:id", middleware.RequirePermission(b.Auth, "task:"+perm), b.handle(res, ""))
	}
	g.GET("/schedules/:id/runs", middleware.RequirePermission(b.Auth, "task:schedule:list"), b.handle("schedules", "runs"))
	g.GET("/actions/lookup", b.handle("actions", "lookup"))
	for _, r := range []struct{ method, path, res, op string }{
		{"POST", "/jobs/:id/retry", "jobs", "advance"}, {"POST", "/jobs/:id/reconcile", "jobs", "reconcile"}, {"POST", "/operations/:id/cancel", "operations", "cancel"},
		{"PATCH", "/schedules/:id/status", "schedules", "status"}, {"POST", "/schedules/:id/trigger", "schedules", "trigger"},
		{"POST", "/events/:id/redeliver", "events", "redeliver"}, {"PATCH", "/limits/:id", "limits", "limit"},
	} {
		auditAction := r.op
		if auditAction == "advance" {
			auditAction = "retry"
		} // The command ledger distinguishes advance and relaunch.
		g.Handle(r.method, r.path, middleware.Audit(b.Audit, "task:"+auditAction, "task"), middleware.RequirePermission(b.Auth, "task:"+writes[r.op]), b.handle(r.res, r.op))
	}
}

func (b *Center) handle(resource, op string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		p, ok := middleware.AdminPrincipal(c)
		if !ok {
			reject(c, errDenied)
			return
		}
		s := session{Center: b, uid: p.User.ID, sessionID: p.SessionID, authVersion: p.User.AuthVersion, db: b.DB.WithContext(c.Request.Context())}
		id := c.Param("id")
		if len(id) > 96 {
			reject(c, errInvalid)
			return
		}
		var out any
		var err error
		if op != "" && op != "runs" && op != "lookup" {
			out, err = s.command(c, resource, id, op)
		} else {
			err = s.db.Transaction(func(tx *gorm.DB) error {
				s.db = tx
				if e := s.authorize(); e != nil {
					return e
				}
				if e := s.time(); e != nil {
					return e
				}
				if op == "lookup" {
					out, err = s.lookup(c.GetHeader("Idempotency-Key"))
					return err
				}
				if id != "" && resource == "jobs" {
					if !s.can("detail") {
						return errDenied
					}
				} else if !s.allowed(resource, "") {
					return errDenied
				}
				q := c.Request.URL.Query()
				if _, e := pagination(q); e != nil {
					return e
				}
				switch {
				case resource == "overview":
					out, err = s.overview(q)
				case op == "runs":
					out, err = s.runs(id, q)
				case id != "":
					out, err = s.detail(resource, id, false)
				default:
					out, err = s.list(resource, q)
				}
				return err
			}, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
		}
		if err != nil {
			reject(c, err)
			return
		}
		response.OK(c, out)
	}
}
func reject(c *gin.Context, err error) {
	status, code := 503, "TASK_UNAVAILABLE"
	switch {
	case errors.Is(err, repository.ErrActorExpired):
		status, code = 401, "SESSION_INVALID"
	case errors.Is(err, repository.ErrAuthorizationChanged):
		status, code = 409, "AUTHORIZATION_CHANGED"
	case errors.Is(err, repository.ErrAuthorizationUnavailable):
		status, code = 503, "AUTHORIZATION_UNAVAILABLE"
	case errors.Is(err, errInvalid):
		status, code = 400, "TASK_INVALID"
	case errors.Is(err, errDenied):
		status, code = 403, "FORBIDDEN"
	case errors.Is(err, errMissing):
		status, code = 404, "TASK_NOT_FOUND"
	case errors.Is(err, jobs.ErrPaused):
		status, code = 409, "TASK_PAUSED"
	case errors.Is(err, errConflict), errors.Is(err, jobs.ErrConflict), errors.Is(err, jobs.ErrInvalid), errors.Is(err, scheduler.ErrPlan):
		status, code = 409, "TASK_CONFLICT"
	}
	response.Error(c, status, code, code)
}
func (s *session) time() error { return s.db.Raw("SELECT " + clockSQL).Scan(&s.now).Error }

type row map[string]any

func (r row) str(k string) string {
	if r[k] == nil {
		return ""
	}
	return fmt.Sprint(r[k])
}
func (r row) num(k string) int64 { n, _ := strconv.ParseInt(r.str(k), 10, 64); return n }
func (r row) yes(k string) bool  { return r.num(k) != 0 || r.str(k) == "true" }
func digest(v any) string        { data, _ := json.Marshal(v); return fmt.Sprintf("%x", sha256.Sum256(data)) }
func instant(n int64) string     { return time.UnixMicro(n).UTC().Format(time.RFC3339Nano) }

type page struct{ Page, Size int }

func pagination(q url.Values) (page, error) {
	p := page{1, 20}
	for k, v := range q {
		if len(v) != 1 || len(v[0]) > 256 {
			return p, errInvalid
		}
		if k == "page" || k == "page_size" {
			n, e := strconv.Atoi(v[0])
			if e != nil || n < 1 || n > 1000000 {
				return p, errInvalid
			}
			if k == "page" {
				p.Page = n
			} else {
				p.Size = n
			}
		}
	}
	if p.Size > 100 {
		return p, errInvalid
	}
	return p, nil
}
func (s *session) rows(query string, args ...any) ([]row, error) {
	rs, err := s.db.Raw(query, args...).Rows()
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	cols, err := rs.Columns()
	if err != nil {
		return nil, err
	}
	out := []row{}
	for rs.Next() {
		dst := make([]any, len(cols))
		for i := range dst {
			dst[i] = new(any)
		}
		if err := rs.Scan(dst...); err != nil {
			return nil, err
		}
		r := row{}
		for i, k := range cols {
			v := *(dst[i].(*any))
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			r[k] = v
		}
		out = append(out, r)
	}
	return out, rs.Err()
}
func (s *session) one(query string, args ...any) (row, error) {
	rows, err := s.rows(query, args...)
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, errMissing
	}
	return rows[0], nil
}
