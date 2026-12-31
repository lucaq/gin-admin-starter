package taskcenter

import (
	"fmt"
	"net/url"
	"time"
)

func backlog(now int64) string {
	return fmt.Sprintf("j.status IN ('queued','retrying','running','reconciling') AND j.ready_at<=%d AND (o.deadline IS NULL OR o.deadline>%d)", now, now)
}

func (s *session) overview(v url.Values) (row, error) {
	window := v.Get("window")
	if window == "" {
		window = "24h"
	}
	interval, ok := map[string][2]time.Duration{"1h": {time.Hour, time.Minute}, "24h": {24 * time.Hour, time.Hour}, "7d": {7 * 24 * time.Hour, 6 * time.Hour}, "30d": {30 * 24 * time.Hour, 24 * time.Hour}}[window]
	if !ok {
		return nil, errInvalid
	}
	start, step := s.now-interval[0].Microseconds(), interval[1].Microseconds()
	out := row{"as_of": instant(s.now), "from": instant(start), "window": window}
	scope, args := s.scope()
	if s.can("list") {
		from := " FROM jobs j JOIN job_operations o ON o.id=j.operation_id WHERE " + scope
		stats, err := s.one(fmt.Sprintf(`SELECT
 COUNT(IF(j.status='queued' AND j.ready_at<=%[1]d AND (o.deadline IS NULL OR o.deadline>%[1]d),1,NULL)) ready,
 COUNT(IF(j.status='queued' AND j.ready_at>%[1]d AND (o.deadline IS NULL OR o.deadline>%[1]d),1,NULL)) 'delayed',
 COUNT(IF(j.status='running' AND j.ready_at>%[1]d,1,NULL)) running,
 COUNT(IF(j.status='running' AND j.ready_at<=%[1]d,1,NULL)) takeover,
 COUNT(IF(j.status='retrying',1,NULL)) retrying,
 COUNT(IF(j.status='reconciling' AND j.ready_at IS NOT NULL,1,NULL)) reconciling,
 COUNT(IF(j.status='reconciling' AND j.ready_at IS NULL,1,NULL)) review,
 COUNT(IF(j.status IN ('cancelled','expired') AND j.external_id IS NOT NULL,1,NULL)) external_pending,
 COUNT(IF(o.finished_at IS NULL AND o.deadline<=%[1]d AND j.status IN ('queued','running','retrying','reconciling'),1,NULL)) overdue,
 COUNT(IF(%[2]s,1,NULL)) backlog,
 (%[1]d-MIN(IF(%[2]s,j.ready_at,NULL))) DIV 1000000 oldest_seconds,
 COUNT(IF(j.status IN ('failed','succeeded','expired','cancelled') AND j.finished_at IS NULL,1,NULL)) unknown_time`, s.now, backlog(s.now))+from+" AND (j.finished_at IS NULL OR j.status IN ('cancelled','expired'))", args...)
		if err != nil {
			return nil, err
		}
		out["queue"] = stats
		results, err := s.rows(`SELECT (j.finished_at-?) DIV ? bucket,j.status,COUNT(*) n`+from+" AND j.finished_at>=? AND j.finished_at<? GROUP BY bucket,j.status", append(append([]any{start, step}, args...), start, s.now)...)
		if err != nil {
			return nil, err
		}
		trend := []row{}
		totals := row{"succeeded": 0, "failed": 0, "cancelled": 0, "expired": 0}
		for t := start; t < s.now; t += step {
			trend = append(trend, row{"at": instant(t), "succeeded": 0, "failed": 0, "cancelled": 0, "expired": 0})
		}
		for _, r := range results {
			k := r.str("status")
			trend[r.num("bucket")][k] = r.num("n")
			totals[k] = totals.num(k) + r.num("n")
		}
		out["trend"], out["totals"] = trend, totals
		if n := totals.num("succeeded") + totals.num("failed"); n > 0 {
			out["success_rate"] = float64(totals.num("succeeded")) * 100 / float64(n)
		}
		out["failures"], err = s.rows("SELECT j.kind,COUNT(*) n"+from+" AND j.status='failed' AND j.finished_at>=? AND j.finished_at<? GROUP BY j.kind ORDER BY n DESC,j.kind LIMIT 10", append(args, start, s.now)...)
		if err != nil {
			return nil, err
		}
	}
	var err error
	if s.can("execution:list") {
		out["executions"], err = s.rows("SELECT j.kind,COUNT(*) n FROM job_attempts a JOIN jobs j ON j.id=a.job_id JOIN job_operations o ON o.id=j.operation_id WHERE "+scope+" AND a.execution_at>=? AND a.execution_at<? GROUP BY j.kind ORDER BY n DESC,j.kind LIMIT 10", append(args, start, s.now)...)
		if err != nil {
			return nil, err
		}
	}
	if s.can("event:list") {
		var count int64
		if err = s.db.Raw("SELECT COUNT(DISTINCT e.id) FROM outbox_events e JOIN job_operations o ON o.id=e.operation_id JOIN event_deliveries d ON d.event_id=e.id LEFT JOIN event_receipts r ON r.event_id=d.event_id AND r.consumer=d.consumer WHERE "+scope+" AND d.reason='needs_review' AND r.event_id IS NULL", args...).Scan(&count).Error; err != nil {
			return nil, err
		}
		out["events"] = count
	}
	if s.system("worker:list") {
		out["workers"], err = s.one(`SELECT COUNT(IF(stopped_at IS NULL AND stale_at>?,1,NULL)) online,COUNT(IF(stopped_at IS NULL AND stale_at<=?,1,NULL)) stale,COUNT(IF(stopped_at IS NULL AND stale_at>? AND scheduler_role='leader',1,NULL)) leaders,COUNT(IF(stopped_at IS NULL AND stale_at>? AND scheduler_role LIKE '%degraded%',1,NULL)) degraded FROM worker_instances`, s.now, s.now, s.now, s.now)
		if err != nil {
			return nil, err
		}
	}
	if s.system("schedule:list") {
		out["schedules"], err = s.one("SELECT COUNT(*) total,COUNT(IF(conflicted,1,NULL)) conflicts,COUNT(IF(enabled AND NOT conflicted,1,NULL)) enabled FROM scheduled_tasks")
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
