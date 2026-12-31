package taskcenter

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"gin-admin-api/internal/modules/jobs"
	"gin-admin-api/internal/modules/system/repository"
	"gin-admin-api/internal/transport/http/response"
)

type command struct {
	Revision    string `json:"revision"`
	Reason      string `json:"reason"`
	Mode        string `json:"mode,omitempty"`
	Enabled     *bool  `json:"enabled,omitempty"`
	Consumer    string `json:"consumer,omitempty"`
	Concurrency *int64 `json:"concurrency,omitempty"`
	Paused      *bool  `json:"paused,omitempty"`
	Inherit     bool   `json:"inherit,omitempty"`
}

func hash(k string) []byte { v := sha256.Sum256([]byte(k)); return v[:] }

var keyPattern = regexp.MustCompile("^[A-Za-z0-9_-]{16,128}$")
var secretPattern = regexp.MustCompile("(?i)(bearer |password|authorization|secret|token[ =:]|://|密码|密钥|令牌)")

func parseCommand(c *gin.Context, op string) (command, string, error) {
	var cmd command
	d := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	d.DisallowUnknownFields()
	if d.Decode(&cmd) != nil || d.Decode(new(any)) != io.EOF {
		return cmd, op, errInvalid
	}
	cmd.Reason = strings.TrimSpace(cmd.Reason)
	if cmd.Reason == "" || utf8.RuneCountInString(cmd.Reason) > 200 || strings.IndexFunc(cmd.Reason, unicode.IsControl) >= 0 || secretPattern.MatchString(cmd.Reason) || len(cmd.Revision) != 64 {
		return cmd, op, errInvalid
	}
	if op == "advance" {
		if cmd.Mode != "advance" && cmd.Mode != "relaunch" {
			return cmd, op, errInvalid
		}
		op = cmd.Mode
	} else if cmd.Mode != "" {
		return cmd, op, errInvalid
	}
	if (op == "status") != (cmd.Enabled != nil) || (op == "redeliver") != (cmd.Consumer != "") || len(cmd.Consumer) > 64 {
		return cmd, op, errInvalid
	}
	if op == "limit" {
		if cmd.Paused == nil || cmd.Inherit == (cmd.Concurrency != nil) || cmd.Concurrency != nil && (*cmd.Concurrency < 1 || *cmd.Concurrency > 10000) {
			return cmd, op, errInvalid
		}
	} else if cmd.Paused != nil || cmd.Concurrency != nil || cmd.Inherit {
		return cmd, op, errInvalid
	}
	return cmd, op, nil
}

const receiptSQL = `SELECT id,action,resource,target_id,operation_id,committed_at,HEX(fingerprint) _fp FROM task_management_actions WHERE operator_id=? AND key_hash=?`

func (s *session) receipt(key string, lock bool) (row, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	return s.one(receiptSQL+suffix, s.uid, hash(key))
}
func (s *session) lookup(key string) (row, error) {
	if !keyPattern.MatchString(key) {
		return nil, errInvalid
	}
	r, err := s.receipt(key, false)
	if err != nil {
		return nil, err
	}
	return s.replay(r)
}
func (s *session) replay(r row) (row, error) {
	res := r.str("resource")
	if !s.allowed(res, r.str("action")) {
		return nil, errDenied
	}
	if _, err := s.detail(res, r.str("target_id"), false); err != nil {
		return nil, err
	}
	s.present("receipt", r)
	return r, nil
}
func (s *session) command(c *gin.Context, res, id, op string) (row, error) {
	key := c.GetHeader("Idempotency-Key")
	if !keyPattern.MatchString(key) {
		return nil, errInvalid
	}
	cmd, op, err := parseCommand(c, op)
	if err != nil {
		return nil, err
	}
	uid := "act_" + rand.Text()
	fp := digest([]any{1, res, id, op, cmd})
	req := response.RequestID(c)
	var result row
	err = jobs.Transaction(s.db, func(tx *gorm.DB) error {
		if err := repository.LockRevision(c.Request.Context(), tx, false); err != nil {
			return err
		}
		s.db = tx
		if err := s.authorize(); err != nil {
			return err
		}
		if !s.allowed(res, op) {
			return errDenied
		}
		if err := s.time(); err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO task_management_actions(id,operator_id,key_hash,fingerprint,request_id,action,resource,target_id,reason)
 VALUES(?,?,?,UNHEX(?),?,?,?,?,?) ON DUPLICATE KEY UPDATE id=id`, uid, s.uid, hash(key), fp, req, op, res, id, cmd.Reason).Error; err != nil {
			return err
		}
		record, err := s.receipt(key, true)
		if err != nil {
			return err
		}
		if !strings.EqualFold(record.str("_fp"), fp) {
			return errConflict
		}
		if record.str("id") != uid {
			s.guard = true
			if err := s.authorize(); err != nil {
				return err
			}
			result, err = s.replay(record)
			return err
		}
		if !s.Writes {
			return errDenied
		}
		// A command may have waited behind an earlier intent or a Worker.
		// Lock the target first, then pin live grants and re-read its current scope.
		if _, err := s.detail(res, id, true); err != nil {
			return err
		}
		s.guard = true
		if err := s.authorize(); err != nil {
			return err
		}
		if !s.allowed(res, op) {
			return errDenied
		}
		target, err := s.detail(res, id, true)
		if err != nil {
			return err
		}
		if op == "redeliver" {
			var selected row
			for _, d := range target["deliveries"].([]row) {
				if d.str("consumer") == cmd.Consumer {
					selected = d
					break
				}
			}
			if selected == nil {
				return errMissing
			}
			target = selected
		}
		actions, _ := target["available_actions"].([]string)
		if target.str("revision") != cmd.Revision || !slices.Contains(actions, op) {
			return errConflict
		}
		before, _ := json.Marshal(snapshot(target))
		linked, err := s.apply(op, id, uid, target, cmd)
		if err != nil {
			return err
		}
		after, err := s.detail(res, id, true)
		if err != nil {
			return err
		}
		if op == "redeliver" {
			for _, d := range after["deliveries"].([]row) {
				if d.str("consumer") == cmd.Consumer {
					after = d
				}
			}
		}
		state, _ := json.Marshal(snapshot(after))
		var source any
		if op == "relaunch" {
			source = id
		}
		if err := tx.Exec("UPDATE task_management_actions SET before_state=?,after_state=?,source_job=?,operation_id=NULLIF(?,''),committed_at="+clockSQL+" WHERE id=?", string(before), string(state), source, linked, uid).Error; err != nil {
			return err
		}
		result, err = s.receipt(key, false)
		if err != nil {
			return err
		}
		s.present("receipt", result)
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	return result, err
}
func snapshot(r row) row {
	out := row{}
	for _, k := range []string{"status", "impact", "generation", "executions", "enabled", "paused", "concurrency", "consumer", "attempts", "external_pending", "revision", "ready_at", "next_at"} {
		if v, ok := r[k]; ok {
			if v != nil && strings.HasSuffix(k, "_at") {
				v = instant(r.num(k))
			}
			out[k] = v
		}
	}
	return out
}
func (s *session) validate(r row, op string) error {
	w := workOf(r)
	p := s.Policies[Key{w.Kind, w.Format}]
	if p.Validate == nil {
		return errDenied
	}
	if err := p.Validate(s.db, s.uid, w, op); err != nil {
		return err
	}
	return nil
}
func (s *session) apply(op, id, key string, r row, c command) (string, error) {
	tx := s.db
	switch op {
	case "cancel":
		for _, child := range r["children"].([]row) {
			switch child.str("status") {
			case "queued", "running", "retrying", "reconciling":
				if err := s.validate(child, op); err != nil {
					return "", err
				}
			}
		}
		return id, jobs.Cancel(tx, id)
	case "redeliver":
		return "", jobs.Redeliver(tx, id, c.Consumer)
	case "limit":
		n := int64(jobs.Inherit)
		if c.Concurrency != nil {
			n = *c.Concurrency
		}
		return "", jobs.ChangeLimit(tx, r.str("kind"), n, *c.Paused)
	case "status", "trigger":
		name, scope := r.str("name"), r.str("scope")
		if op == "status" {
			if r.yes("enabled") == *c.Enabled {
				return "", errConflict
			}
			if err := s.Plans.SetEnabledTx(tx, name, scope, *c.Enabled); err != nil {
				return "", err
			}
		}
		if err := tx.Exec("UPDATE scheduled_tasks SET management_version=management_version+1 WHERE name=? AND scope_key=?", name, scope).Error; err != nil {
			return "", err
		}
		if op == "status" {
			return "", nil
		}
		plan := s.schedule(r)
		req := jobs.Request{Domain: "scheduler", Subject: scope, Action: "manual", Target: name + "/" + key, Version: instant(s.now)}
		task := jobs.Task{Kind: plan.JobKind, Format: plan.Format, Capability: plan.Capability, Target: req.Target, Version: req.Version}
		return enqueue(tx, key, req, task)
	}
	if err := s.validate(r, op); err != nil {
		return "", err
	}
	w := workOf(r)
	p := s.Policies[Key{w.Kind, w.Format}]
	switch op {
	case "advance":
		return "", jobs.Advance(tx, id, false)
	case "relaunch":
		req, t, err := p.Rebuild(tx, w)
		if err != nil {
			return "", err
		}
		if t.Kind != w.Kind || t.Format != w.Format || t.Durable || t.Capability != w.Capability {
			return "", errConflict
		}
		if w.Status == "reconciling" {
			if err = jobs.CloseExhausted(tx, id, w.Operation); err != nil {
				return "", err
			}
		}
		return enqueue(tx, key, req, t)
	case "reconcile":
		if w.Status == "reconciling" {
			return "", jobs.Advance(tx, id, true)
		}
		req, t, err := p.Verification(tx, w)
		if err != nil {
			return "", err
		}
		if t.Kind == w.Kind || t.Durable || w.ExternalID == "" {
			return "", errConflict
		}
		// A single stable follow-up per external object, including sibling commands.
		req.Domain = "task.verification"
		req.Subject = w.Kind
		req.Action = "lookup"
		stable := hex.EncodeToString(hash(w.ExternalID))
		return enqueue(tx, stable, req, t)
	}
	return "", errInvalid
}
func enqueue(tx *gorm.DB, key string, req jobs.Request, t jobs.Task) (string, error) {
	req.Key = key
	accepted, created, err := jobs.Accept(tx, jobs.SingleRequest(req, t))
	if err != nil {
		return "", err
	}
	if !created {
		return "", errConflict
	}
	if _, err = jobs.Enqueue(tx, accepted.ID, t); err != nil {
		return "", err
	}
	return accepted.ID, nil
}
