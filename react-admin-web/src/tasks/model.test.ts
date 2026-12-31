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
  it("keeps unknowns distinct from zero", () => {
    expect(value({ concurrency: null }, "concurrency", true)).toBe(
      "无额外上限",
    );
    expect(value({ executions: 0 }, "executions", false)).toBe("0");
    expect(value({ finished_at: null }, "finished_at", true)).toBe("—");
  });
});
