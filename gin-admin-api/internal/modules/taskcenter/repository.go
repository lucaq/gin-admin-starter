package taskcenter

import (
	"encoding/json"
	"fmt"
	"gin-admin-api/internal/modules/jobs"
	"net/url"
	"sort"
	"strings"
	"time"
)

const scheduleID = "SHA2(CONCAT(HEX(t.name),':',HEX(t.scope_key)),256)"
const limitID = "SHA2(l.kind,256)"
const source = `CASE WHEN EXISTS(SELECT 1 FROM task_management_actions m WHERE m.operation_id=o.id AND m.action IN ('trigger','relaunch','reconcile')) THEN 'manual'
 WHEN EXISTS(SELECT 1 FROM scheduled_task_runs f WHERE f.operation_id=o.id) THEN 'schedule'
 WHEN o.domain='example' THEN 'example' ELSE 'unknown' END`
const jobFields = `j.id,j.operation_id,j.kind,j.format,j.status,j.executions,j.generation,j.holder,j.capability,j.durable,j.ready_at,j.changed_at,j.finished_at,
 j.target _target,j.version _version,j.reason _reason,j.external_id IS NOT NULL external_pending,o.accepted_at,o.deadline,o.request_id,` + source + ` source`
const eventFields = `e.id,e.operation_id,e.kind,e.format,CAST(e.revision AS CHAR) business_version,e.occurred_at,
 (SELECT COUNT(*) FROM event_deliveries d WHERE d.event_id=e.id) consumers,
 (SELECT COUNT(*) FROM event_receipts r WHERE r.event_id=e.id) receipts,
 (SELECT COUNT(*) FROM event_deliveries d LEFT JOIN event_receipts r USING(event_id,consumer) WHERE d.event_id=e.id AND r.event_id IS NULL AND d.reason='needs_review') pending_review`
const scheduleFields = scheduleID + ` id,t.name,t.scope_key scope,t.schedule_spec rule,t.timezone,t.misfire,t.enabled,t.conflicted,t.last_at,t.next_at,t.mode,t.job_kind kind,t.capability,HEX(t.definition_hash) _hash,t.management_version _version`
const actionFields = `m.id,CAST(m.operator_id AS CHAR) operator_id,m.action,m.resource,m.target_id,m.operation_id,m.request_id,m.reason,m.before_state,m.after_state,m.committed_at`
const workerFields = `w.id,w.version,w.capabilities,w.scheduler_role,w.concurrency,w.active_slots,w.wake_mode,w.started_at,w.heartbeat_at,w.stopped_at,w.stale_at,w.runtime_info`

type query struct {
	fields, from, order, where string
	args                       []any
}

func (q *query) add(expr string, args ...any) {
	q.where += " AND (" + expr + ")"
	q.args = append(q.args, args...)
}
func (s *session) query(res string) query {
	q := query{where: "1"}
	switch res {
	case "jobs":
		q.fields, q.from, q.order = jobFields, "jobs j JOIN job_operations o ON o.id=j.operation_id", "o.accepted_at DESC,o.id DESC,j.id DESC"
	case "executions":
		q.fields, q.from, q.order = `a.job_id,a.generation,a.holder,a.started_at,a.execution_at,a.intent_at,a.finished_at,a.outcome,a.claim_reason,a.reason _reason,j.kind,j.operation_id`, "job_attempts a JOIN jobs j ON j.id=a.job_id JOIN job_operations o ON o.id=j.operation_id", "a.started_at DESC,a.job_id DESC,a.generation DESC"
	case "events":
		q.fields, q.from, q.order = eventFields, "outbox_events e JOIN job_operations o ON o.id=e.operation_id", "e.occurred_at DESC,e.id DESC"
	case "operations":
		q.fields, q.from = "o.id,o.status,o.accepted_at,o.finished_at,o.deadline,o.request_id", "job_operations o"
	case "schedules":
		q.fields, q.from, q.order = scheduleFields, "scheduled_tasks t", "t.name,t.scope_key"
	case "workers":
		q.fields, q.from, q.order = workerFields, "worker_instances w", "w.heartbeat_at DESC,w.id DESC"
	case "actions":
		q.fields, q.from, q.order = actionFields, "task_management_actions m", "m.committed_at DESC,m.id DESC"
		if !s.super {
			// Management reasons and global commands are visible only within the
			// corresponding resource grants. Scoped users see their own commands.
			q.add("m.operator_id=?", s.uid)
			parts := []string{"0"}
			for _, resource := range []string{"jobs", "operations", "events", "schedules", "limits"} {
				if resource == "jobs" && !s.can("detail") || resource != "jobs" && !s.allowed(resource, "") {
					continue
				}
				clause := "m.resource=?"
				q.args = append(q.args, resource)
				if resource == "jobs" || resource == "events" || resource == "operations" {
					scope, args := s.scope()
					link := "o.id=m.target_id"
					if resource == "jobs" {
						link = "o.id=(SELECT j.operation_id FROM jobs j WHERE j.id=m.target_id)"
					}
					if resource == "events" {
						link = "o.id=(SELECT e.operation_id FROM outbox_events e WHERE e.id=m.target_id)"
					}
					clause += " AND EXISTS (SELECT 1 FROM job_operations o WHERE " + link + " AND " + scope + ")"
					q.args = append(q.args, args...)
				}
				parts = append(parts, "("+clause+")")
			}
			q.where += " AND (" + strings.Join(parts, " OR ") + ")"
		}
	}
	if res == "jobs" || res == "executions" || res == "operations" || res == "events" {
		where, args := s.scope()
		q.add(where, args...)
	}
	return q
}
func (s *session) paginate(q query, params url.Values) (row, error) {
	p, err := pagination(params)
	if err != nil {
		return nil, err
	}
	from := " FROM " + q.from + " WHERE " + q.where
	countFrom := from
	// Bound the sort to the latest N nonempty operations. Each contributes at
	// least one job. Operation ID breaks timestamp ties before the child ID.
	if s.super && q.where == "1 AND (1)" {
		switch {
		case q.fields == jobFields:
			countFrom = " FROM jobs"
			from = fmt.Sprintf(" FROM (SELECT id,domain,accepted_at,deadline,request_id FROM job_operations o FORCE INDEX(ix_accept_time) WHERE EXISTS(SELECT 1 FROM jobs j WHERE j.operation_id=o.id) ORDER BY accepted_at DESC,id DESC LIMIT %d) o JOIN jobs j ON j.operation_id=o.id", p.Page*p.Size)
		case strings.HasPrefix(q.from, "job_attempts "):
			countFrom = " FROM job_attempts"
			from = " FROM job_attempts a FORCE INDEX(ix_attempt_start) STRAIGHT_JOIN jobs j ON j.id=a.job_id"
		}
	}
	var total int64
	if err = s.db.Raw("SELECT COUNT(*)"+countFrom, q.args...).Scan(&total).Error; err != nil {
		return nil, err
	}
	data, err := s.rows("SELECT "+q.fields+from+" ORDER BY "+q.order+" LIMIT ? OFFSET ?", append(q.args, p.Size, (p.Page-1)*p.Size)...)
	if err != nil {
		return nil, err
	}
	return row{"items": data, "total": total, "page": p.Page, "page_size": p.Size, "as_of": instant(s.now)}, nil
}
func (s *session) list(res string, v url.Values) (row, error) {
	if res == "limits" {
		return s.limits()
	}
	q := s.query(res)
	filters := map[string]map[string]string{
		"jobs":       {"id": "j.id", "operation_id": "o.id", "kind": "j.kind", "request_id": "o.request_id", "source": source, "reference": "j.target"},
		"executions": {"job_id": "a.job_id", "holder": "a.holder", "kind": "j.kind", "outcome": "a.outcome", "operation_id": "o.id"},
		"events":     {"id": "e.id", "operation_id": "o.id", "kind": "e.kind", "format": "e.format"},
		"schedules":  {"name": "t.name", "scope": "t.scope_key", "enabled": "t.enabled", "conflicted": "t.conflicted"},
		"workers":    {"id": "w.id", "role": "w.scheduler_role", "mode": "w.wake_mode"},
		"actions":    {"resource": "m.resource", "target_id": "m.target_id", "operation_id": "m.operation_id", "action": "m.action"},
	}
	for key, col := range filters[res] {
		if val := v.Get(key); val != "" {
			if key == "reference" && !s.super {
				return nil, errDenied
			}
			q.add(col+"=?", val)
		}
	}
	if res == "schedules" {
		// Apply catalog filters before counting and paging. A legacy row without
		// metadata remains unknown unless the full definition matches.
		registered, delivery := v.Get("registered"), v.Get("delivery")
		kind, mode := v.Get("kind"), v.Get("mode")
		if registered != "" || delivery != "" || kind != "" || mode != "" {
			var keys, selected [][]any
			for _, def := range s.Plans.Definitions() {
				key := []any{def.Name, def.Scope, def.Hash[:]}
				keys = append(keys, key)
				if (kind == "" || kind == def.Kind) && (mode == "" || mode == string(def.Mode)) {
					selected = append(selected, key)
				}
			}
			expr := "FALSE"
			var args []any
			if len(keys) > 0 {
				expr = "(t.name,t.scope_key,t.definition_hash) IN ?"
				args = []any{keys}
			}
			if mode != "" || kind != "" {
				// Use the same metadata as Preview even before a new Worker has
				// populated the nullable columns on a matching legacy definition.
				stored := "NOT (" + expr + ")"
				params := append([]any(nil), args...)
				if mode != "" {
					stored += " AND t.mode=?"
					params = append(params, mode)
				}
				if kind != "" {
					stored += " AND t.job_kind=?"
					params = append(params, kind)
				}
				if len(selected) > 0 {
					stored += " OR " + expr
					params = append(params, selected)
				}
				q.add(stored, params...)
			}
			switch registered {
			case "1":
				q.add(expr, args...)
			case "0":
				q.add("NOT ("+expr+")", args...)
			case "":
			default:
				return nil, errInvalid
			}
			switch delivery {
			case "reliable":
				q.add("t.job_kind<>'' OR "+expr, args...)
			case "callback":
				q.add("t.job_kind='' AND NOT ("+expr+")", args...)
			case "unknown":
				q.add("t.job_kind IS NULL AND NOT ("+expr+")", args...)
			case "":
			default:
				return nil, errInvalid
			}
		}
	}
	if res == "jobs" {
		if val := v.Get("holder"); val != "" {
			q.add("EXISTS (SELECT 1 FROM job_attempts a WHERE a.job_id=j.id AND a.holder=?)", val)
		}
		if val := v.Get("status"); val != "" {
			q.add("j.status IN ?", strings.Split(val, ","))
		}
		switch v.Get("attention") {
		case "running":
			q.add("j.status='running' AND j.ready_at>?", s.now)
		case "reconciling":
			q.add("j.status='reconciling' AND j.ready_at IS NOT NULL")
		case "ready":
			q.add("j.status='queued' AND j.ready_at<=? AND (o.deadline IS NULL OR o.deadline>?)", s.now, s.now)
		case "delayed":
			q.add("j.status='queued' AND j.ready_at>? AND (o.deadline IS NULL OR o.deadline>?)", s.now, s.now)
		case "takeover":
			q.add("j.status='running' AND j.ready_at<=?", s.now)
		case "overdue":
			q.add("o.finished_at IS NULL AND o.deadline<=? AND j.status IN ('queued','running','retrying','reconciling')", s.now)
		case "unknown_time":
			q.add("j.status IN ('cancelled','expired','failed','succeeded') AND j.finished_at IS NULL")
		case "backlog":
			q.add(backlog(s.now))
		case "external":
			q.add("j.external_id IS NOT NULL AND j.status IN ('cancelled','expired')")
		case "review":
			q.add("j.status='reconciling' AND j.ready_at IS NULL")
		}
	}
	if res == "events" && (v.Get("consumer") != "" || v.Get("status") != "") {
		test := "d.event_id=e.id"
		var args []any
		if c := v.Get("consumer"); c != "" {
			test += " AND d.consumer=?"
			args = append(args, c)
		}
		switch v.Get("status") {
		case "received":
			test += " AND r.event_id IS NOT NULL"
		case "needs_review":
			test += " AND r.event_id IS NULL AND d.reason='needs_review'"
		case "pending":
			test += " AND r.event_id IS NULL AND d.ready_at IS NOT NULL"
		case "":
		default:
			return nil, errInvalid
		}
		q.add("EXISTS (SELECT 1 FROM event_deliveries d LEFT JOIN event_receipts r USING(event_id,consumer) WHERE "+test+")", args...)
	}
	col := map[string]string{"jobs": "o.accepted_at", "executions": "a.started_at", "events": "e.occurred_at", "actions": "m.committed_at", "workers": "w.heartbeat_at"}[res]
	if res == "jobs" && v.Get("time") == "finished" {
		col = "j.finished_at"
	}
	if res == "executions" && v.Get("time") == "execution" {
		col = "a.execution_at"
	}
	if col != "" {
		lo, hi := int64(0), s.now+1
		for _, k := range []string{"from", "to"} {
			if str := v.Get(k); str != "" {
				at, err := time.Parse(time.RFC3339Nano, str)
				if err != nil {
					return nil, errInvalid
				}
				if k == "from" {
					lo = at.UnixMicro()
					q.add(col+">=?", lo)
				} else {
					hi = at.UnixMicro()
					q.add(col+"<?", hi)
				}
			}
		}
		if lo != 0 && (lo >= hi || hi-lo > 31*86400_000000) {
			return nil, errInvalid
		}
	}
	page, err := s.paginate(q, v)
	if err != nil {
		return nil, err
	}
	for _, r := range page["items"].([]row) {
		s.present(res, r)
	}
	return page, nil
}

func (s *session) present(res string, r row) {
	switch res {
	case "workers":
		r["status"] = "online"
		if r["stopped_at"] != nil {
			r["status"] = "stopped"
		} else if r.num("stale_at") <= s.now {
			r["status"] = "stale"
		}
	case "jobs":
		w := workOf(r)
		p := s.Policies[Key{w.Kind, w.Format}]
		r["name_zh"], r["name_en"] = p.NameZH, p.NameEN
		if p.Reference != nil {
			r["reference"] = p.Reference(w)
		}
		if w.Status == "queued" && r.num("ready_at") > s.now {
			r["display"] = "delayed"
		}
		if w.Status == "running" && r.num("ready_at") <= s.now {
			r["display"] = "takeover"
		}
		if w.Status == "reconciling" && r["ready_at"] == nil {
			r["display"] = "needs_review"
		}
		if w.Status == "succeeded" || w.Status == "failed" {
			r["external_pending"] = false
		}
	case "events":
		switch {
		case r.num("consumers") == 0:
			r["status"] = "unconfigured"
		case r.num("pending_review") > 0:
			r["status"] = "needs_review"
		case r.num("receipts") == r.num("consumers"):
			r["status"] = "received"
		default:
			r["status"] = "pending"
		}
	case "executions":
		if r["execution_at"] != nil && r["finished_at"] != nil {
			r["duration_ms"] = (r.num("finished_at") - r.num("execution_at")) / 1000
		}
	case "schedules":
		s.schedule(r)
	}
	if reason := r.str("_reason"); reason != "" {
		switch reason {
		case "execution_timeout", "handler_panic", "budget_exhausted", "consumer_failed", "needs_review":
			r["reason"] = reason
		default:
			r["reason"] = "business_error"
		}
	}
	for k, val := range r {
		if strings.HasPrefix(k, "_") {
			delete(r, k)
			continue
		}
		if val != nil && (strings.HasSuffix(k, "_at") || k == "deadline" || k == "range_start") {
			r[k] = instant(r.num(k))
		}
		switch k {
		case "capabilities", "runtime_info", "before_state", "after_state":
			var data any
			if val != nil {
				_ = json.Unmarshal([]byte(r.str(k)), &data)
			}
			r[k] = data
		case "external_pending", "paused", "enabled", "conflicted", "durable":
			r[k] = r.yes(k)
		}
	}
}
func workOf(r row) Work {
	return Work{ID: r.str("id"), Operation: r.str("operation_id"), Kind: r.str("kind"), Format: int(r.num("format")), Target: r.str("_target"), Version: r.str("_version"), Status: r.str("status"), Capability: r.str("capability"), ExternalID: r.str("_external")}
}

func (s *session) limits() (row, error) {
	data, err := s.rows("SELECT " + limitID + " id,l.kind,l.concurrency,l.paused,l.management_version _version FROM job_limits l ORDER BY l.kind")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, r := range data {
		seen[r.str("kind")] = true
	}
	for k := range s.Policies {
		if !seen[k.Kind] {
			data = append(data, row{"id": fmt.Sprintf("%x", hash(k.Kind)), "kind": k.Kind, "concurrency": int64(jobs.Inherit), "paused": false, "_version": 0})
			seen[k.Kind] = true
		}
	}
	sort.Slice(data, func(i, j int) bool { return data[i].str("kind") < data[j].str("kind") })
	for _, r := range data {
		r["revision"] = digest(r)
		if r.num("concurrency") == jobs.Inherit {
			r["concurrency"] = nil
		}
		r["available_actions"] = []string{}
		if s.Writes && s.allowed("limits", "limit") && (r.str("kind") == "" || s.known(r.str("kind"))) {
			r["available_actions"] = []string{"limit"}
		}
		s.present("limits", r)
	}
	return row{"items": data, "total": len(data), "as_of": instant(s.now)}, nil
}
func (s *session) known(kind string) bool {
	for k := range s.Policies {
		if k.Kind == kind {
			return true
		}
	}
	return false
}
