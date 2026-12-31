import { useMemo, useEffect, useSyncExternalStore } from "react";
import { Button, Drawer, Modal, Switch, Spin, Select } from "antd";
import { useLocation, useNavigate } from "react-router-dom";
import { useAuthStore } from "@/stores/auth";
import { useLanguage } from "@/i18n";
import {
  TaskModel,
  configure,
  filters,
  options,
  intervals,
  period,
  resources,
  verb,
  type Row,
} from "./model";
import { risk } from "./labels";
import { view } from "./view";
import "./style.css";

export default function TaskCenter() {
  const path = useLocation().pathname.split("/").pop() || "overview";
  const res = resources[path] || "overview";
  const nav = useNavigate(),
    zh = useLanguage() === "zh-CN";
  const permissions = useAuthStore((x) => x.permissions);
  const m = useMemo(
    () =>
      new TaskModel(
        res,
        (k) =>
          permissions.includes("*:*:*") || permissions.includes("task:" + k),
      ),
    [res, permissions],
  );
  const s = useSyncExternalStore(m.subscribe, m.snapshot);
  useEffect(() => m.start(), [m]);
  const v = view(m, s, zh, (r, q) => {
    configure(r, q);
    nav("/tasks/" + (r === "jobs" ? "async" : r));
  });
  const { t, val } = v;
  const { data, drawer: d, draft: f } = s;
  const notice = s.notice.startsWith("act_")
    ? t("notice") + " · " + s.notice
    : t(s.notice);
  const status = (
    <>
      {s.error && (
        <p role="alert" className="warn">
          {t(s.error)}
        </p>
      )}
      {notice && <p className="note">{notice}</p>}
    </>
  );
  const controls = (r: Row) =>
    v.ops(r).map((x) => (
      <Button
        key={x.op}
        size="small"
        disabled={v.disabled}
        danger={x.op === "cancel"}
        onClick={() => m.prepare(x.op, r)}
      >
        {x.text}
      </Button>
    ));
  const table = (section: string, rows: Row[], main = false) => (
    <div className="scroll">
      <table>
        <thead>
          <tr>
            {v.cols(section).map((k) => (
              <th key={k}>{t(k)}</th>
            ))}
            <th>{t("open")}</th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={i}>
              {v.cols(section).map((k) => (
                <td key={k} title={val(r, k)}>
                  <span
                    className={
                      ["status", "outcome", "display"].includes(k)
                        ? "tag " + v.color(r[k])
                        : ""
                    }
                  >
                    {val(r, k)}
                  </span>
                </td>
              ))}
              <td>
                {(main ? v.main(r) : v.links(r, section)).map((x) => (
                  <button key={x.text} className="link" onClick={x.run}>
                    {x.text}
                  </button>
                ))}
                {!main && controls(r)}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {!rows.length && <p>{t(s.loading ? "loading" : "none")}</p>}
    </div>
  );
  const pager = (p: number, count: unknown, go: (n: number) => void) => (
    <div className="pager">
      {t("total")} {Number(count || 0)}
      <Button size="small" disabled={p <= 1} onClick={() => go(p - 1)}>
        {t("previous")}
      </Button>
      {p}
      <Button
        size="small"
        disabled={p * 20 >= Number(count || 0)}
        onClick={() => go(p + 1)}
      >
        {t("next")}
      </Button>
    </div>
  );
  return (
    <section
      className="tasks"
      style={
        {
          "--tc-bg": "var(--ant-color-bg-container, Canvas)",
        } as React.CSSProperties
      }
    >
      <header className="bar">
        <h2>{v.title(res)}</h2>
        <div className="tools">
          <span className="hint">{val(data, "as_of")}</span>
          {res === "overview" && (
            <select
              aria-label={t("window")}
              value={s.filters.window}
              onChange={(e) => m.load(1, { window: e.target.value })}
            >
              {period.map((x) => (
                <option key={x}>{x}</option>
              ))}
            </select>
          )}
          {intervals[res] && (
            <>
              <Switch
                checked={s.auto}
                onChange={(auto) => m.update({ auto })}
              />
              {t("auto")} · {intervals[res]}s
            </>
          )}
          <Button onClick={() => m.load()} loading={s.loading}>
            {t("refresh")}
          </Button>
        </div>
      </header>
      {status}
      {s.pending && (
        <div className="note">
          {t("uncertain")}{" "}
          <Button disabled={s.busy} onClick={() => m.send(true)}>
            {t("recover")}
          </Button>
          {s.unresolved && (
            <Button onClick={() => m.send(false)}>{t("resend")}</Button>
          )}
        </div>
      )}
      {res === "overview" ? (
        <>
          {!data.as_of && s.loading && <Spin />}
          {data.queue != null && (
            <>
              <h3>{t("queue")}</h3>
              <div className="tiles">
                {v.stats("queue").map((x) => (
                  <button
                    className="tile"
                    key={x.name}
                    onClick={() => v.drill(x.name)}
                  >
                    {t(x.name)}
                    <strong>{String(x.n)}</strong>
                  </button>
                ))}
              </div>
              <div className="block">
                <div className="bar">
                  <h3>{t("trend")}</h3>
                  {t("success_rate")} · {v.rate}
                </div>
                <div className="chart">
                  {v.trend.map((x, i) => (
                    <i
                      key={i}
                      title={x.caption}
                      style={{ height: x.height + "%" }}
                    />
                  ))}
                </div>
                <div className="bar hint">
                  <span>{val(data, "from")}</span>
                  <span>{val(data, "as_of")}</span>
                </div>
                <div className="tools">
                  {v.stats("totals").map((x) => (
                    <button
                      key={x.name}
                      className={"link " + v.color(x.name)}
                      onClick={() => v.drill(x.name)}
                    >
                      {t(x.name)} · {String(x.n)}
                    </button>
                  ))}
                </div>
              </div>
            </>
          )}
          <div className="duo">
            {v.ranks.map((x) => (
              <div className="block" key={x.k}>
                <h3>{t(x.k === "executions" ? "volume" : "failures")}</h3>
                {!x.rows.length && t("none")}
                {x.rows.map((r) => (
                  <button
                    key={String(r.kind)}
                    className="link rank"
                    onClick={() =>
                      v.drill(
                        x.k === "executions" ? x.k : "failed",
                        String(r.kind),
                      )
                    }
                  >
                    {String(r.kind)}
                    <progress max={x.max} value={Number(r.n)} />
                    {String(r.n)}
                  </button>
                ))}
              </div>
            ))}
          </div>
          <div className="duo">
            <div className="block">
              <h3>{t("attention")}</h3>
              {v.attention.map((x) => (
                <button
                  className="link rank"
                  key={x.name}
                  onClick={() => v.drill(x.name)}
                >
                  {t(x.name)}
                  <b>{String(x.n)}</b>
                </button>
              ))}
            </div>
            <div className="block">
              <h3>{t("health")}</h3>
              {["workers", "schedules"]
                .filter((k) => data[k])
                .map((k) => (
                  <p key={k}>
                    {t(k)} · {val(data, k)}
                  </p>
                ))}
            </div>
          </div>
        </>
      ) : (
        <div className="block">
          {filters[res] && (
            <form
              className="filters"
              onSubmit={(e) => {
                e.preventDefault();
                void m.load(1);
              }}
            >
              {filters[res].split(" ").map((k) => (
                <label key={k}>
                  {t(k)}
                  {options(res, k, zh).length ? (
                    <Select
                      aria-label={t(k)}
                      allowClear
                      placeholder={t("all")}
                      style={{ width: 165 }}
                      mode={
                        res === "jobs" && k === "status"
                          ? "multiple"
                          : undefined
                      }
                      maxTagCount={1}
                      options={options(res, k, zh)}
                      value={
                        res === "jobs" && k === "status"
                          ? s.filters[k]?.split(",").filter(Boolean) || []
                          : s.filters[k] || undefined
                      }
                      onChange={(x) =>
                        m.set(k, Array.isArray(x) ? x.join(",") : x || "")
                      }
                    />
                  ) : (
                    <input
                      value={s.filters[k] || ""}
                      placeholder={
                        ["from", "to"].includes(k) ? "ISO 8601" : t(k)
                      }
                      onChange={(e) => m.set(k, e.target.value)}
                    />
                  )}
                </label>
              ))}
              <Button type="primary" htmlType="submit">
                {t("search")}
              </Button>
              <Button onClick={() => m.load(1, {})}>{t("clear")}</Button>
            </form>
          )}
          {table(res, v.entries, true)}
          {res !== "limits" && pager(s.page, data.total, (n) => m.load(n))}
        </div>
      )}
      <Drawer
        width="min(800px, 100vw)"
        open={!!d}
        title={d && v.title(d.res)}
        onClose={() => m.close()}
      >
        {d && (
          <section className="tasks">
            {status}
            <div className="tabs">
              {m.tabs(d).map((k) => (
                <button
                  key={k}
                  className="link"
                  aria-selected={d.tab === k}
                  onClick={() => m.open(d.res, d.id, k)}
                >
                  {v.title(k)}
                </button>
              ))}
            </div>
            {v.target.matching_workers === 0 && (
              <p className="warn">{t("no_match")}</p>
            )}
            <dl>
              {v.extra.flatMap((x) => [
                <dt key={x.key}>{x.title}</dt>,
                <dd key={x.key + "-v"}>{x.value}</dd>,
              ])}
            </dl>
            {v.extra.length > 0 && (
              <div className="tools">{controls(v.target)}</div>
            )}
            {v.section !== "details" && table(v.section, v.sub)}
            {d.extra.total != null &&
              pager(d.page, d.extra.total, (n) =>
                m.open(d.res, d.id, d.tab, n),
              )}
            {s.pending && (
              <Button onClick={() => m.send(true)}>{t("recover")}</Button>
            )}
          </section>
        )}
      </Drawer>
      <Modal
        open={!!f}
        title={f && t(verb(f.op, f.row))}
        onCancel={() => m.update({ draft: undefined })}
        onOk={() => m.submit()}
        confirmLoading={s.busy}
        okButtonProps={{ disabled: v.disabled || !f?.reason.trim() }}
        okText={t(f?.confirm ? "confirm" : "apply")}
        cancelText={t("close")}
      >
        {f && (
          <section className="tasks">
            {status}
            <p className="warn">{risk(f.op, zh)}</p>
            <dl>
              {v.preview.flatMap((x) => [
                <dt key={x.key}>{x.title}</dt>,
                <dd key={x.key + "-v"}>{x.value}</dd>,
              ])}
            </dl>
            {f.op === "limit" && (
              <div className="tools">
                {f.row.kind !== "" && (
                  <>
                    <label>
                      <input
                        type="checkbox"
                        disabled={f.confirm}
                        checked={f.paused}
                        onChange={(e) => m.edit({ paused: e.target.checked })}
                      />
                      {t("paused")}
                    </label>
                    <label>
                      <input
                        type="checkbox"
                        disabled={f.confirm}
                        checked={f.inherit}
                        onChange={(e) => m.edit({ inherit: e.target.checked })}
                      />
                      {t("inherit")}
                    </label>
                  </>
                )}
                {!f.inherit && (
                  <label>
                    {t("new_value")}{" "}
                    <input
                      type="number"
                      min="1"
                      max="10000"
                      disabled={f.confirm}
                      value={f.capacity}
                      onChange={(e) =>
                        m.edit({ capacity: Number(e.target.value) })
                      }
                    />
                  </label>
                )}
              </div>
            )}
            <label>
              {t("required")}
              <textarea
                maxLength={200}
                rows={3}
                readOnly={f.confirm}
                value={f.reason}
                onChange={(e) => m.edit({ reason: e.target.value })}
              />
            </label>
            {f.confirm && (
              <p>
                {t("approval")}{" "}
                <button
                  className="link"
                  onClick={() => m.edit({ confirm: false })}
                >
                  {t("back")}
                </button>
              </p>
            )}
          </section>
        )}
      </Modal>
    </section>
  );
}
