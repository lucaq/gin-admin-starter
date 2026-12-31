import {
  actions,
  buckets,
  color,
  columns,
  items,
  pairs,
  total,
  value,
  verb,
  type Row,
  type State,
  type TaskModel,
} from "./model";
import { label } from "./labels";
export function view(
  m: TaskModel,
  s: State,
  z: boolean,
  navigate: (res: string, filter: Record<string, string>) => void,
) {
  const { res, data, drawer: d, draft } = s;
  const t = (k: string) => label(k, z);
  const val = (r: Row, k: string) => value(r, k, z);
  const title = (k: string) => t(k === "executions" ? "history" : k);
  const ops = (r: Row) =>
    actions(r).map((op) => ({ op, text: t(verb(op, r)) }));
  const stats = (k: string) =>
    Object.entries(buckets(data, k)).map(([name, n]) => ({
      name,
      n: n ?? "—",
    }));
  const drill = (k: string, kind = "") => {
    const range = { from: String(data.from), to: String(data.as_of) };
    if (k === "events") navigate("events", { status: "needs_review" });
    else if (k === "conflicts") navigate("schedules", { conflicted: "1" });
    else if (k === "executions")
      navigate("executions", { kind, ...range, time: "execution" });
    else if (["failed", "succeeded", "expired", "cancelled"].includes(k))
      navigate("jobs", { kind, status: k, time: "finished", ...range });
    else if (["review", "backlog", "external_pending"].includes(k))
      navigate("jobs", {
        attention: k === "external_pending" ? "external" : k,
      });
    else if (k === "retrying") navigate("jobs", { status: k });
    else if (
      [
        "running",
        "reconciling",
        "ready",
        "delayed",
        "takeover",
        "overdue",
        "unknown_time",
      ].includes(k)
    )
      navigate("jobs", { attention: k });
  };
  const trends = items(data, "trend");
  const max = Math.max(...trends.map(total), 1);
  const trend = trends.map((r) => ({
    height: (total(r) * 100) / max,
    caption:
      val(r, "at") +
      " · " +
      total(r) +
      " · " +
      ["succeeded", "failed", "cancelled", "expired"]
        .map((k) => t(k) + " " + r[k])
        .join(" / "),
  }));
  const ranks = ["executions", "failures"]
    .filter((k) => Array.isArray(data[k]))
    .map((k) => ({
      k,
      rows: items(data, k),
      max: Number(items(data, k)[0]?.n || 1),
    }));
  const target = d?.tab === "operations" ? d.extra : d?.row || {};
  const section =
    d?.tab === "operations" || (d?.res === "operations" && d.tab === "details")
      ? "children"
      : d?.tab === "details" && d.res === "events"
        ? "deliveries"
        : d?.tab || "";
  const sub = ["children", "deliveries"].includes(section)
    ? items(target, section)
    : items(d?.extra || {});
  const cols = (k: string) => (columns[k] || "").split(" ").filter(Boolean);
  const links = (r: Row, k: string) => {
    const out: { text: string; run: () => void }[] = [];
    const add = (res: string, id: unknown) => {
      if (id)
        out.push({ text: t(res), run: () => void m.open(res, String(id)) });
    };
    if (k === "events") add("events", r.id);
    if (k === "actions") add("actions", r.id);
    if (m.can("detail")) {
      if (["executions", "children"].includes(k)) add("jobs", r.job_id || r.id);
      if (["events", "actions", "runs"].includes(k))
        add("operations", r.operation_id);
    }
    return out;
  };
  const main = (r: Row) =>
    res === "executions"
      ? links(r, res)
      : res === "jobs" && !m.can("detail")
        ? []
        : [{ text: t("details"), run: () => void m.open(res, String(r.id)) }];
  const fields = (r: Row) =>
    pairs(r).map((k) => ({
      key: k,
      title: t(k === "preview" && !r.enabled ? "simulation" : k),
      value: val(r, k),
    }));
  const extra =
    d?.tab === "operations" || d?.tab === "details" ? fields(target) : [];
  const focus = draft?.row || {};
  const preview = fields(focus).filter((x) =>
    [
      "id",
      "kind",
      "name",
      "scope",
      "paused",
      "concurrency",
      "status",
      "enabled",
      "impact",
      "consumer",
      "attempts",
      "external_pending",
    ].includes(x.key),
  );
  return {
    t,
    val,
    title,
    stats,
    ops,
    drill,
    trend,
    ranks,
    target,
    section,
    sub,
    cols,
    links,
    main,
    extra,
    preview,
    color,
    disabled: s.busy || !!s.pending || !!s.error,
    rate:
      data.success_rate == null
        ? "—"
        : Number(data.success_rate).toFixed(1) + "%",
    attention: [
      { name: "failed", n: buckets(data, "totals").failed },
      ...stats("queue").filter((x) =>
        ["review", "backlog", "external_pending"].includes(x.name),
      ),
      { name: "events", n: data.events },
      { name: "conflicts", n: buckets(data, "schedules").conflicts },
    ].filter((x) => x.n != null),
    entries: items(data),
  };
}
