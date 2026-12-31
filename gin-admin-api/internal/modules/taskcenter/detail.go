package taskcenter

import (
	"encoding/hex"
	"gin-admin-api/internal/platform/scheduler"
	"net/url"
	"time"
)

func (s *session) schedule(r row) scheduler.Task {
	digest, _ := hex.DecodeString(r.str("_hash"))
	var next time.Time
	if r["next_at"] != nil {
		next = time.UnixMicro(r.num("next_at"))
	}
	plan, times, ok := s.Plans.Preview(r.str("name"), r.str("scope"), digest, time.UnixMicro(s.now), next)
	r["registered"], r["preview"] = ok, times
	r["delivery"] = "unknown"
	if ok || r.str("kind") != "" {
		r["delivery"] = "reliable"
	} else if r["kind"] != nil {
		r["delivery"] = "callback"
	}
	if r.yes("enabled") && next.UnixMicro() > 0 && next.UnixMicro() <= s.now && !r.yes("conflicted") {
		r["pending_from"] = instant(next.UnixMicro())
		r["pending_until"] = instant(s.now)
	}
	if ok {
		r["format"] = plan.Format
		r["kind"], r["mode"], r["capability"] = plan.JobKind, string(plan.Mode), plan.Capability
	}
	return plan
}

func (s *session) detail(res, id string, lock bool) (row, error) {
	if res == "limits" {
		if lock {
			if _, err := s.one("SELECT kind FROM job_limits WHERE kind='' FOR UPDATE"); err != nil {
				return nil, err
			}
		}
		all, err := s.limits()
		if err != nil {
			return nil, err
		}
		for _, r := range all["items"].([]row) {
			if r.str("id") == id {
				return r, nil
			}
		}
		return nil, errMissing
	}
	q := s.query(res)
	expr := map[string]string{"jobs": "j.id", "operations": "o.id", "schedules": scheduleID, "workers": "w.id", "events": "e.id", "actions": "m.id"}[res]
	if expr == "" {
		return nil, errInvalid
	}
	q.add(expr+"=?", id)
	suffix := ""
	if lock {
		if res == "jobs" {
			if _, err := s.one("SELECT id FROM job_operations WHERE id=(SELECT operation_id FROM jobs WHERE id=?) FOR UPDATE", id); err != nil {
				return nil, err
			}
		}
		suffix = " FOR UPDATE"
	}
	if res == "jobs" {
		q.fields += ",j.external_id _external,(SELECT COUNT(*) FROM task_management_actions m WHERE m.source_job=j.id) _successor"
	}
	r, err := s.one("SELECT "+q.fields+" FROM "+q.from+" WHERE "+q.where+suffix, q.args...)
	if err != nil {
		return nil, err
	}
	if lock {
		if err = s.time(); err != nil {
			return nil, err
		}
	}
	actions := []string{}
	allow := func(action string, ok bool) {
		if s.Writes && ok && s.allowed(res, action) {
			actions = append(actions, action)
		}
	}
	switch res {
	case "jobs":
		p := s.Policies[Key{r.str("kind"), int(r.num("format"))}]
		open := r["deadline"] == nil || r.num("deadline") > s.now
		safe := !r.yes("external_pending") && p.Validate != nil
		status := r.str("status")
		allow("advance", safe && p.Advance && open && status == "retrying" && r.num("ready_at") > s.now && (r.num("executions") < 3 || r.yes("durable")))
		allow("relaunch", safe && !r.yes("durable") && p.Rebuild != nil && r.num("_successor") == 0 && (status == "failed" || (status == "reconciling" && open && p.CloseExhausted && r.num("executions") >= 3 && r["ready_at"] == nil)))
		allow("reconcile", r.yes("external_pending") && p.Validate != nil && ((status == "reconciling" && p.Lookup && open && (r["ready_at"] == nil || r.num("ready_at") > s.now)) || ((status == "cancelled" || status == "expired") && p.Verification != nil)))
		r["revision"] = digest(r)
		if !lock {
			if err = s.matchingWorkers(r); err != nil {
				return nil, err
			}
		}
	case "operations":
		children, e := s.rows("SELECT "+jobFields+",j.external_id _external FROM jobs j JOIN job_operations o ON o.id=j.operation_id WHERE o.id=? ORDER BY j.id"+suffix, id)
		if e != nil {
			return nil, e
		}
		impact := row{"total": len(children), "affected": 0, "external": 0, "completed": 0}
		ok := r["finished_at"] == nil && (r["deadline"] == nil || r.num("deadline") > s.now)
		versions := []any{}
		for _, child := range children {
			status := child.str("status")
			impact[status] = impact.num(status) + 1
			versions = append(versions, []any{child["id"], status, child["generation"], child["_external"], child["kind"], child["format"], child["_target"], child["_version"]})
			switch status {
			case "queued", "retrying", "running", "reconciling":
				impact["affected"] = impact.num("affected") + 1
				if child.yes("external_pending") {
					impact["external"] = impact.num("external") + 1
				}
				p := s.Policies[Key{child.str("kind"), int(child.num("format"))}]
				ok = ok && p.Cancel && p.Validate != nil && !child.yes("durable")
			default:
				impact["completed"] = impact.num("completed") + 1
			}
			if !lock {
				s.present("jobs", child)
			}
		}
		r["impact"], r["children"] = impact, children
		r["revision"] = digest([]any{r["status"], versions, impact})
		allow("cancel", ok && impact.num("affected") > 0)
	case "schedules":
		r["revision"] = digest(r)
		plan := s.schedule(r)
		if !lock && r.yes("registered") {
			if err = s.matchingWorkers(r); err != nil {
				return nil, err
			}
		}
		_, compatible := s.Policies[Key{plan.JobKind, plan.Format}]
		on := compatible && s.Scheduling && r.yes("registered") && !r.yes("conflicted")
		allow("status", on)
		allow("trigger", on && r.yes("enabled") && s.Manual[PlanKey{plan.Name, r.str("scope")}])
	case "events":
		deliveries, e := s.rows(`SELECT d.consumer,d.attempts,d.ready_at,d.reason _reason,r.processed_at FROM event_deliveries d LEFT JOIN event_receipts r USING(event_id,consumer) WHERE d.event_id=? ORDER BY d.consumer`+suffix, id)
		if e != nil {
			return nil, e
		}
		for _, d := range deliveries {
			d["revision"] = digest([]any{id, d})
			d["status"] = "pending"
			switch {
			case d["processed_at"] != nil:
				d["status"] = "received"
			case d.str("_reason") == "needs_review" && d["ready_at"] == nil:
				d["status"] = "needs_review"
				if s.Writes && s.allowed("events", "redeliver") && s.Consumers[Consumer{Key{r.str("kind"), int(r.num("format"))}, d.str("consumer")}] {
					d["available_actions"] = []string{"redeliver"}
				}
			case d["ready_at"] == nil:
				d["status"] = "unknown"
			case d.num("attempts") > 0:
				d["status"] = "retrying"
			}
			if !lock {
				s.present("delivery", d)
			}
		}
		r["deliveries"] = deliveries
	}
	if r["revision"] == nil {
		r["revision"] = digest(r)
	}
	r["available_actions"] = actions
	if !lock {
		s.present(res, r)
	}
	return r, nil
}

func (s *session) runs(id string, v url.Values) (row, error) {
	plan, err := s.detail("schedules", id, false)
	if err != nil {
		return nil, err
	}
	q := query{fields: "h.*,o.status execution_status", from: `(
 SELECT 'automatic' source,CAST(planned_at AS CHAR) id,planned_at,range_start,triggered_at,trigger_reason,worker_id,NULL operator_id,status,operation_id,finished_at FROM scheduled_task_runs WHERE name=? AND scope_key=?
 UNION ALL SELECT 'manual',id,NULL,NULL,committed_at,'manual',NULL,CAST(operator_id AS CHAR),'queued',operation_id,NULL FROM task_management_actions WHERE resource='schedules' AND target_id=? AND action='trigger'
 ) h LEFT JOIN job_operations o ON o.id=h.operation_id`, args: []any{plan["name"], plan["scope"], id}, where: "1", order: "triggered_at DESC,source,id DESC"}
	page, err := s.paginate(q, v)
	if err != nil {
		return nil, err
	}
	for _, r := range page["items"].([]row) {
		if !s.super {
			delete(r, "operation_id")
			delete(r, "execution_status")
		}
		s.present("runs", r)
	}
	return page, nil
}

func (s *session) matchingWorkers(r row) error {
	if !s.system("worker:list") {
		return nil
	}
	var n int64
	err := s.db.Raw(`SELECT COUNT(*) FROM worker_instances WHERE stopped_at IS NULL AND stale_at>? AND JSON_CONTAINS(runtime_info,JSON_QUOTE(?),'$.formats') AND (?='' OR JSON_CONTAINS(capabilities,JSON_QUOTE(?)))`, s.now, r.str("kind")+"@"+r.str("format"), r["capability"], r["capability"]).Scan(&n).Error
	if err != nil {
		return err
	}
	r["matching_workers"] = n
	return nil
}
