import { beforeEach, describe, expect, it, vi } from "vitest";
const { request } = vi.hoisted(() => ({ request: vi.fn() }));
vi.mock("@/utils/request", () => ({
  apiRequest: request,
  ApiError: class extends Error {
    status = 0;
  },
}));
vi.mock("@/utils/storage", () => ({
  readSession: () => ({
    tokens: { refresh_token: "fixture.session" },
    user: { id: 1 },
  }),
  onSessionChange: vi.fn(),
}));
import { ApiError } from "@/utils/request";
import { TaskModel, value } from "./model";
describe("Task center", () => {
  beforeEach(() => {
    const data = new Map<string, string>();
    vi.stubGlobal("sessionStorage", {
      getItem: (k: string) => data.get(k),
      setItem: (k: string, v: string) => data.set(k, v),
      removeItem: (k: string) => data.delete(k),
    });
    request.mockReset();
  });
  it("marks timers and reconnects as passive and removes listeners", async () => {
    vi.useFakeTimers();
    const win = Object.assign(new EventTarget(), { setInterval });
    const doc = Object.assign(new EventTarget(), { hidden: false });
    const net = { onLine: true };
    vi.stubGlobal("window", win);
    vi.stubGlobal("document", doc);
    vi.stubGlobal("navigator", net);
    request.mockResolvedValue({});
    const model = new TaskModel("jobs", () => true);
    const stop = model.start();
    try {
      await vi.advanceTimersByTimeAsync(10000);
      expect(
        request.mock.calls.map(([x]) => x.headers?.["X-Request-Mode"]),
      ).toEqual([undefined, "background"]);
      doc.hidden = true;
      await vi.advanceTimersByTimeAsync(10000);
      net.onLine = false;
      doc.hidden = false;
      doc.dispatchEvent(new Event("visibilitychange"));
      expect(request).toHaveBeenCalledTimes(2);
      net.onLine = true;
      win.dispatchEvent(new Event("online"));
      await vi.advanceTimersByTimeAsync(0);
      expect(request.mock.calls[2][0].headers["X-Request-Mode"]).toBe(
        "background",
      );
      model.update({ auto: false });
      await vi.advanceTimersByTimeAsync(10000);
      expect(request).toHaveBeenCalledTimes(3);
      model.update({ auto: true });
      stop();
      win.dispatchEvent(new Event("online"));
      await vi.advanceTimersByTimeAsync(10000);
      expect(request).toHaveBeenCalledTimes(3);
    } finally {
      stop();
      vi.useRealTimers();
      vi.unstubAllGlobals();
    }
  });
  it("discards an older response and gates linked views", async () => {
    const m = new TaskModel("jobs", (k) => k === "detail");
    let finish: (data: unknown) => void = () => {};
    request
      .mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            finish = resolve;
          }),
      )
      .mockResolvedValueOnce({ total: 2 });
    const a = m.load(1);
    await m.load(2);
    finish({ total: 1 });
    await a;
    expect(m.state.data.total).toBe(2);
    expect(
      m.tabs({
        res: "jobs",
        row: {},
        page: 1,
        id: "job",
        extra: {},
        tab: "details",
      }),
    ).toEqual(["details", "operations"]);
  });
  it("recovers an uncertain command by original key after remount", async () => {
    const m = new TaskModel("jobs", () => true);
    const row = { id: "j", revision: "v", available_actions: ["advance"] };
    m.update({
      drawer: { res: "jobs", id: "j", row, tab: "details", page: 1, extra: {} },
    });
    m.prepare("advance", row, "local QA");
    await m.submit();
    expect(request).not.toHaveBeenCalled();
    request.mockRejectedValueOnce(new Error("lost response"));
    await Promise.all([m.submit(), m.submit()]);
    expect(request).toHaveBeenCalledTimes(1);
    const again = new TaskModel("jobs", () => true);
    request
      .mockResolvedValueOnce({ id: "act_done" })
      .mockResolvedValueOnce({ items: [] });
    await again.send(true);
    expect(request.mock.calls[1][0].headers).toEqual(
      request.mock.calls[0][0].headers,
    );
    expect(request.mock.calls[1][0].url).toBe("/tasks/actions/lookup");
    expect(again.state.pending).toBeUndefined();
  });
  it("keeps event queries within the selected operation", async () => {
    const m = new TaskModel("schedules", () => true);
    for (const id of ["op_A", "op_B"]) {
      request
        .mockResolvedValueOnce({ id })
        .mockResolvedValueOnce({ items: [] });
      await m.open("operations", id, "events");
      expect(request.mock.calls.at(-1)?.[0].params.operation_id).toBe(id);
    }
    request.mockResolvedValueOnce({ id: "bad" });
    await m.open("jobs", "bad", "events");
    expect(request).toHaveBeenCalledTimes(5);
  });
  it("retains uncertain commands on unrelated read denials", async () => {
    const m = new TaskModel("schedules", () => true);
    const row = { id: "plan", revision: "v" };
    m.update({
      drawer: {
        res: "schedules",
        id: "plan",
        row,
        tab: "details",
        page: 1,
        extra: {},
      },
    });
    m.prepare("trigger", row, "QA");
    await m.submit();
    request.mockRejectedValueOnce(new Error("connection lost"));
    await m.submit();
    const key = m.state.pending?.key;
    expect(key).toBeTruthy();
    m.fail(Object.assign(new ApiError("denied"), { status: 403 }));
    expect(new TaskModel("jobs", () => true).state.pending?.key).toBe(key);
  });
  it("retains intended settings and resets confirmation after a conflict", async () => {
    const m = new TaskModel("limits", () => true);
    const row = { id: "type", revision: "v", concurrency: 8 };
    m.update({
      drawer: {
        res: "limits",
        id: "type",
        row,
        tab: "details",
        page: 1,
        extra: {},
      },
    });
    m.prepare("limit", row, "QA");
    m.edit({ paused: true, capacity: 3 });
    await m.submit();
    request
      .mockRejectedValueOnce(
        Object.assign(new ApiError("conflict"), { status: 409 }),
      )
      .mockResolvedValueOnce({
        ...row,
        revision: "v2",
        concurrency: 5,
        available_actions: ["limit"],
      });
    await m.submit();
    expect(m.state.draft).toMatchObject({
      reason: "QA",
      capacity: 3,
      paused: true,
      confirm: false,
      row: { revision: "v2", concurrency: 5 },
    });
  });
  it("does not erase a newer key on a delayed denial", async () => {
    const m = new TaskModel("jobs", () => true);
    const row = { id: "j", revision: "v" };
    m.update({
      drawer: { res: "jobs", id: "j", row, tab: "details", page: 1, extra: {} },
    });
    m.prepare("advance", row, "QA");
    await m.submit();
    let fail: (e: unknown) => void = () => {};
    request.mockImplementationOnce(
      () =>
        new Promise((_, reject) => {
          fail = reject;
        }),
    );
    const waiting = m.submit();
    const key = "task-center:pending:v1";
    const saved = JSON.parse(sessionStorage.getItem(key)!);
    saved.intent.key = "next-key";
    sessionStorage.setItem(key, JSON.stringify(saved));
    fail(Object.assign(new ApiError("denied"), { status: 403 }));
    await waiting;
    expect(new TaskModel("jobs", () => true).state.pending?.key).toBe(
      "next-key",
    );
  });
  it("keeps unknowns distinct from zero", () => {
    expect(value({ concurrency: null }, "concurrency", true)).toBe(
      "无额外上限",
    );
    expect(value({ executions: 0 }, "executions", false)).toBe("0");
    expect(value({ finished_at: null }, "finished_at", true)).toBe("—");
  });
});
