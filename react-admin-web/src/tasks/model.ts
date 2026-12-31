import { apiRequest, ApiError } from "@/utils/request";
import { readSession, onSessionChange } from "@/utils/storage";
import { label } from "./labels";

export type Row = Record<string, unknown>;
export const resources: Record<string, string> = {
  overview: "overview",
  async: "jobs",
  executions: "executions",
  events: "events",
  workers: "workers",
  settings: "limits",
  schedules: "schedules",
};
export const columns: Record<string, string> = {
  jobs: "kind status display executions source accepted_at changed_at ready_at external_pending id",
  schedules:
    "name scope mode delivery rule timezone enabled conflicted registered next_at",
  executions:
    "job_id generation holder claim_reason outcome reason started_at duration_ms",
  events: "kind status consumers receipts pending_review occurred_at id",
  workers:
    "id status scheduler_role active_slots concurrency wake_mode capabilities version heartbeat_at",
  limits: "kind concurrency paused",
  actions: "action operator_id reason committed_at operation_id id",
  deliveries: "consumer status attempts reason ready_at processed_at",
  runs: "triggered_at source planned_at range_start trigger_reason worker_id operator_id status execution_status operation_id",
  operations: "id status accepted_at finished_at",
  children: "kind id status generation external_pending",
};
export const filters: Record<string, string> = {
  jobs: "kind status source id operation_id holder request_id reference time from to attention",
  executions: "job_id kind holder outcome operation_id time from to",
  events: "kind status consumer id operation_id format from to",
  workers: "id role mode",
  schedules: "name mode delivery scope enabled conflicted registered kind",
};
export function options(res: string, k: string, z: boolean) {
  const sets: Record<string, string> = {
    "jobs.status":
      "queued running retrying reconciling succeeded failed cancelled expired",
    "jobs.source": "example schedule manual unknown",
    "jobs.attention":
      "backlog ready delayed running takeover review reconciling external overdue unknown_time",
    "jobs.time": "accepted finished",
    "executions.time": "started_at execution",
    "events.status": "received pending needs_review",
    "schedules.mode": "singleton instance capability",
    "schedules.enabled": "1 0",
    "schedules.registered": "1 0",
    "schedules.delivery": "reliable callback unknown",
    "schedules.conflicted": "1 0",
    "workers.role": "leader follower degraded disabled",
    "workers.mode": "stream poll",
  };
  return (sets[res + "." + k] || "")
    .split(" ")
    .filter(Boolean)
    .map((code) => ({
      value: code,
      label: label(
        code === "1"
          ? "yes"
          : code === "0"
            ? "no"
            : code === "external"
              ? "external_pending"
              : code,
        z,
      ),
    }));
}
export const period = ["1h", "24h", "7d", "30d"];
export const intervals: Record<string, number> = {
  overview: 10,
  jobs: 10,
  schedules: 15,
  workers: 15,
};
export function items(r: Row, k = "items"): Row[] {
  return Array.isArray(r[k]) ? (r[k] as Row[]) : [];
}
export function pairs(r: Row) {
  return Object.keys(r).filter(
    (k) =>
      ![
        "revision",
        "available_actions",
        "children",
        "deliveries",
        "name_zh",
        "name_en",
      ].includes(k),
  );
}
export function actions(r: Row) {
  return (r.available_actions || []) as string[];
}
export function verb(op: string, r: Row) {
  return op === "status" ? (r.enabled ? "disable" : "enable") : op;
}
export function value(r: Row, k: string, z: boolean): string {
  const x = r[k];
  if (k === "kind" && x === "") return label("global", z);
  if (k === "concurrency" && x === null) return label("inherit", z);
  if (k === "kind" && r[z ? "name_zh" : "name_en"])
    return String(r[z ? "name_zh" : "name_en"]) + " · " + x;
  if (x === null || x === undefined || x === "") return "—";
  if (typeof x === "boolean") return label(x ? "yes" : "no", z);
  if (Array.isArray(x)) {
    const v = x.map((i) => String(i)).join(" · ") || "—";
    return k === "preview" && !r.enabled
      ? label("simulation", z) + " · " + v
      : v;
  }
  if (typeof x === "object")
    return pairs(x as Row)
      .map((a) => label(a, z) + " " + value(x as Row, a, z))
      .join(" · ");

  if (k === "status" && x === "started" && !r.finished_at)
    return label("unknown_result", z);
  if (typeof x === "string" && /^\d{4}-\d\d-\d\dT/.test(x))
    return x.replace("T", " ").replace("Z", " UTC");
  if (k === "reason" && r.operator_id) return String(x);
  return [
    "status",
    "outcome",
    "source",
    "mode",
    "delivery",
    "reason",
    "display",
    "action",
    "misfire",
    "scheduler_role",
    "wake_mode",
    "execution_status",
    "claim_reason",
    "trigger_reason",
    "resource",
  ].includes(k)
    ? label(String(x), z)
    : String(x);
}
export function buckets(r: Row, k: string) {
  return (r[k] || {}) as Row;
}
export function total(r: Row) {
  return ["succeeded", "failed", "expired", "cancelled"].reduce(
    (a, k) => a + Number(r[k] || 0),
    0,
  );
}
export function color(s: unknown) {
  return [
    "failed",
    "needs_review",
    "stale",
    "expired",
    "lost",
    "takeover",
  ].includes(String(s))
    ? "bad"
    : ["online", "received", "succeeded"].includes(String(s))
      ? "good"
      : "normal";
}
type Pending = { key: string; path: string; method: string; data: Row };
type Drawer = {
  res: string;
  id: string;
  row: Row;
  tab: string;
  extra: Row;
  page: number;
};
export type Draft = {
  op: string;
  row: Row;
  reason: string;
  paused: boolean;
  capacity: number;
  inherit: boolean;
  confirm: boolean;
};
export type State = {
  res: string;
  filters: Record<string, string>;
  page: number;
  data: Row;
  loading: boolean;
  error: string;
  auto: boolean;
  drawer?: Drawer;
  draft?: Draft;
  busy: boolean;
  notice: string;
  pending?: Pending;
  unresolved: boolean;
};
function identity() {
  const x = readSession();
  return x ? x.user.id + "-" + x.tokens.refresh_token.split(".")[0] : "";
}
const pendingKey = "task-center:pending:v1";
function pending(): Pending | undefined {
  try {
    const p = JSON.parse(sessionStorage.getItem(pendingKey) || "null");
    if (
      p &&
      p.owner === identity() &&
      p.until > Date.now() &&
      /^\/tasks\/(jobs|operations|schedules|events|limits)\/[a-zA-Z0-9_-]+(\/(retry|reconcile|cancel|trigger|status|redeliver))?$/.test(
        p.intent.path,
      )
    )
      return p.intent;
  } catch {
    return;
  }
}
function forget() {
  sessionStorage.removeItem(pendingKey);
}
onSessionChange((s) => {
  if (!s || !pending()) forget();
});
const remembered = new Map<
  string,
  { filters: Record<string, string>; page: number }
>();
onSessionChange(() => remembered.clear());
export function configure(res: string, query: Record<string, string>) {
  remembered.set(identity() + res, { filters: query, page: 1 });
}
export class TaskModel {
  state: State;
  private owner = identity();
  private listeners = new Set<() => void>();
  private controller?: AbortController;
  private details?: AbortController;
  private stopped = false;
  constructor(
    public res: string,
    public can: (key: string) => boolean,
  ) {
    const saved = remembered.get(this.owner + res);
    this.state = {
      res,
      filters: saved?.filters ?? (res === "overview" ? { window: "24h" } : {}),
      page: saved?.page ?? 1,
      data: {},
      loading: false,
      error: "",
      auto: !!intervals[res],
      busy: false,
      notice: "",
      pending: pending(),
      unresolved: false,
    };
  }
  subscribe = (fn: () => void) => {
    this.listeners.add(fn);
    return () => {
      this.listeners.delete(fn);
    };
  };
  snapshot = () => this.state;
  update = (patch: Partial<State>) => {
    if (!this.stopped) {
      this.state = { ...this.state, ...patch };
      this.listeners.forEach((f) => f());
    }
  };
  start = () => {
    this.stopped = false;
    const refresh = () => {
      if (
        this.state.auto &&
        !this.state.loading &&
        !this.state.draft &&
        !this.state.busy &&
        !document.hidden &&
        navigator.onLine
      )
        void this.load(undefined, undefined, true);
    };
    const timer = intervals[this.res]
      ? window.setInterval(refresh, intervals[this.res] * 1000)
      : 0;
    document.addEventListener("visibilitychange", refresh);
    window.addEventListener("online", refresh);
    void this.load();
    return () => {
      this.stopped = true;
      this.controller?.abort();
      this.details?.abort();
      clearInterval(timer);
      document.removeEventListener("visibilitychange", refresh);
      window.removeEventListener("online", refresh);
    };
  };
  fail(e: unknown, command = false) {
    if (e instanceof ApiError && [401, 403].includes(e.status)) {
      this.controller?.abort();
      this.details?.abort();
      const clear = command || e.status === 401;
      if (
        clear &&
        identity() === this.owner &&
        pending()?.key === this.state.pending?.key
      )
        forget();
      remembered.delete(this.owner + this.res);
      this.update({
        error: "denied",
        data: {},
        drawer: undefined,
        draft: undefined,
        pending: clear ? undefined : this.state.pending,
        loading: false,
      });
      return;
    }
    this.update({
      error:
        e instanceof ApiError && e.status === 400 ? "invalid" : "unavailable",
    });
  }
  set(k: string, v: string) {
    this.update({ filters: { ...this.state.filters, [k]: v }, auto: false });
  }
  async load(
    page = this.state.page,
    filters = this.state.filters,
    background = false,
  ) {
    this.controller?.abort();
    const c = new AbortController();
    this.controller = c;
    const params: Record<string, string | number> = { page, page_size: 20 };
    for (const [k, v] of Object.entries(filters)) {
      if (v) params[k] = v;
    }
    this.update({ loading: true, page, filters });
    remembered.set(this.owner + this.res, { filters, page });
    try {
      const data = await apiRequest<Row>({
        url: "/tasks/" + this.res,
        params,
        headers: background ? { "X-Request-Mode": "background" } : undefined,
        signal: c.signal,
      });
      if (!c.signal.aborted && identity() === this.owner)
        this.update({ data, error: "" });
    } catch (e) {
      if (!c.signal.aborted) this.fail(e);
    } finally {
      if (!c.signal.aborted) this.update({ loading: false });
    }
  }
  tabs(d: Drawer) {
    const k = d.res;
    const out = ["details"];
    if (k === "jobs" && this.can("execution:list")) out.push("executions");
    if (k === "jobs" && this.can("detail")) out.push("operations");
    if ((k === "jobs" || k === "operations") && this.can("event:list"))
      out.push("events");
    if (k === "workers" && this.can("execution:list")) out.push("executions");
    if (k === "schedules") out.push("runs");
    if (this.can("action:list") && k !== "workers" && k !== "actions")
      out.push("actions");
    return out;
  }
  async open(res: string, id: string, tab = "details", page = 1) {
    this.details?.abort();
    const c = new AbortController();
    this.details = c;
    try {
      const path = "/tasks/" + res + "/" + encodeURIComponent(id);
      const row = await apiRequest<Row>({ url: path, signal: c.signal });
      const operation = res === "operations" ? id : row.operation_id;
      if (
        (tab === "events" || tab === "operations") &&
        (!operation || typeof operation !== "string")
      )
        throw new Error("Missing operation ID");
      let extra: Row = {};
      if (tab !== "details") {
        const [url, params] =
          tab === "runs"
            ? [path + "/runs", {}]
            : tab === "operations"
              ? ["/tasks/operations/" + row.operation_id, {}]
              : tab === "actions"
                ? ["/tasks/actions", { resource: res, target_id: id }]
                : tab === "events"
                  ? ["/tasks/events", { operation_id: operation }]
                  : [
                      "/tasks/executions",
                      res === "workers" ? { holder: id } : { job_id: id },
                    ];
        extra = await apiRequest<Row>({
          url,
          params: { ...params, page, page_size: 20 },
          signal: c.signal,
        });
      }
      if (!c.signal.aborted && identity() === this.owner)
        this.update({ drawer: { res, id, row, tab, extra, page }, error: "" });
    } catch (e) {
      if (!c.signal.aborted) {
        this.update({ drawer: undefined });
        this.fail(e);
      }
    }
  }
  close() {
    this.details?.abort();
    this.update({ drawer: undefined, draft: undefined });
  }
  edit(p: Partial<Draft>) {
    const d = this.state.draft;
    if (d) this.update({ draft: { ...d, ...p } });
  }
  prepare(op: string, row: Row, reason = "") {
    this.details?.abort();
    this.update({
      draft: {
        op,
        row,
        reason,
        paused: !!row.paused,
        inherit: row.concurrency === null,
        capacity: Number(row.concurrency || 1),
        confirm: false,
      },
      notice: "",
    });
  }
  async submit() {
    const d = this.state.draft;
    const view = this.state.drawer;
    if (
      !d ||
      !view ||
      this.state.pending ||
      identity() !== this.owner ||
      this.state.busy ||
      this.state.error ||
      !d.reason.trim()
    )
      return;
    if (!d.confirm) {
      this.edit({ confirm: true });
      return;
    }
    const { op, row } = d;
    const data: Row = { revision: row.revision, reason: d.reason.trim() };
    if (op === "relaunch" || op === "advance") data.mode = op;
    if (op === "status") data.enabled = !row.enabled;
    if (op === "redeliver") data.consumer = row.consumer;
    if (op === "limit") {
      data.paused = d.paused;
      if (d.inherit) data.inherit = true;
      else data.concurrency = d.capacity;
    }
    const resource = op === "cancel" ? "operations" : view.res;
    const target = op === "cancel" ? row.id : view.id;
    const path =
      "/tasks/" +
      resource +
      "/" +
      target +
      (op === "limit" ? "" : "/" + (data.mode ? "retry" : op));
    const intent = {
      path,
      data,
      method: op === "status" || op === "limit" ? "PATCH" : "POST",
      key: crypto.randomUUID(),
    };
    sessionStorage.setItem(
      pendingKey,
      JSON.stringify({
        intent,
        owner: this.owner,
        until: Date.now() + 3600000,
      }),
    );
    this.update({ pending: intent });
    await this.send(false);
  }
  async send(lookup: boolean) {
    const p = this.state.pending;
    if (!p || this.state.busy || identity() !== this.owner) return;
    this.update({ busy: true, unresolved: false });
    try {
      const result = await apiRequest<Row>({
        ...(lookup
          ? { url: "/tasks/actions/lookup" }
          : { url: p.path, data: p.data, method: p.method }),
        headers: { "Idempotency-Key": p.key },
      });
      if (identity() !== this.owner || this.stopped) return;
      if (pending()?.key === p.key) forget();
      this.update({
        pending: undefined,
        draft: undefined,
        notice: String(result.id),
        error: "",
      });
      const d = this.state.drawer;
      await this.load();
      if (d && this.state.drawer === d && !this.stopped)
        await this.open(d.res, d.id, d.tab);
    } catch (e) {
      if (identity() !== this.owner || this.stopped || pending()?.key !== p.key)
        return;
      if (e instanceof ApiError && [401, 403].includes(e.status)) {
        this.fail(e, true);
        return;
      }
      if (lookup || !(e instanceof ApiError) || !e.status || e.status >= 500) {
        this.update({
          draft: undefined,
          unresolved: lookup && e instanceof ApiError && e.status === 404,
        });
        return;
      }
      if (pending()?.key === p.key) forget();
      const draft = this.state.draft,
        view = this.state.drawer;
      this.update({ pending: undefined, draft: undefined });
      if (view && draft) {
        await this.open(view.res, view.id, view.tab);
        const updated = this.state.drawer;
        if (
          updated &&
          updated.res === view.res &&
          updated.id === view.id &&
          updated.tab === view.tab
        ) {
          const r =
            draft.op === "cancel" && view.res === "jobs"
              ? updated.extra
              : draft.op === "redeliver"
                ? items(updated.row, "deliveries").find(
                    (x) => x.consumer === draft.row.consumer,
                  )
                : updated.row;
          if (
            r &&
            actions(r).includes(draft.op) &&
            (draft.op !== "status" || r.enabled === draft.row.enabled)
          ) {
            this.prepare(draft.op, r, draft.reason);
            if (draft.op === "limit")
              this.edit({
                paused: draft.paused,
                capacity: draft.capacity,
                inherit: draft.inherit,
              });
          }
        }
      }
      this.update({
        notice:
          e.code === "TASK_PAUSED"
            ? "paused_error"
            : e.status === 409
              ? "conflict"
              : "invalid",
      });
    } finally {
      this.update({ busy: false });
    }
  }
}
