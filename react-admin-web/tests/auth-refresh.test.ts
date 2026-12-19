import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AxiosResponse, InternalAxiosRequestConfig } from "axios";
import type { LoginResult, TokenPair } from "@/types/menu";

const state = vi.hoisted(() => ({
  saved: null as LoginResult | null,
  refreshCalls: 0,
  refreshStatus: 200,
  passwordGate: false,
  ordinaryForbidden: false,
  dispatch: vi.fn(),
}));
const tokens = (n: number): TokenPair => ({
  access_token: "access-" + n,
  refresh_token: "session." + n,
  token_type: "Bearer",
  expires_at: "2030-01-01T00:00:00Z",
  expires_in: 900,
});
vi.mock("@/utils/storage", () => ({
  readSession: () => state.saved,
  updateSavedSession: (s: LoginResult) => {
    state.saved = s;
  },
  clearSession: () => {
    state.saved = null;
  },
}));
vi.mock("axios", async (importOriginal) => {
  const actual = await importOriginal<typeof import("axios")>();
  const factory = actual.default.create.bind(actual.default);
  const adapter = async (
    config: InternalAxiosRequestConfig,
  ): Promise<AxiosResponse> => {
    const failure = (status: number): never => {
      const response = {
        status,
        statusText: "error",
        data: { code: state.passwordGate ? "MUST_CHANGE_PASSWORD" : "TEST", message: "test failure" },
        config,
        headers: {},
      };
      throw new actual.AxiosError(
        "request failed",
        "ERR_BAD_REQUEST",
        config,
        undefined,
        response,
      );
    };
    if (config.url === "/auth/refresh") {
      state.refreshCalls++;
      await new Promise((resolve) => setTimeout(resolve, 5));
      if (state.refreshStatus !== 200) failure(state.refreshStatus);
      return {
        status: 200,
        statusText: "OK",
        data: { data: tokens(2) },
        config,
        headers: {},
      };
    }
    if (state.passwordGate || state.ordinaryForbidden) failure(403);
    if (String(config.headers.Authorization) !== "Bearer access-2")
      failure(401);
    return {
      status: 200,
      statusText: "OK",
      data: { data: "ok" },
      config,
      headers: {},
    };
  };
  return {
    ...actual,
    default: {
      ...actual.default,
      create: (cfg: object) => factory({ ...cfg, adapter }),
    },
  };
});
import { apiRequest } from "@/utils/request";

describe("authentication refresh", () => {
  beforeEach(() => {
    state.saved = { token: "access-1", tokens: tokens(1), user: { id: 1, mustChangePassword: false } } as LoginResult;
    state.refreshCalls = 0;
    state.refreshStatus = 200;
    state.passwordGate = false;
    state.ordinaryForbidden = false;
    state.dispatch.mockClear();
    vi.stubGlobal("window", { dispatchEvent: state.dispatch });
  });
  it("coalesces concurrent 401s and retries with the new access token", async () => {
    expect(
      await Promise.all([apiRequest({ url: "/a" }), apiRequest({ url: "/b" })]),
    ).toEqual(["ok", "ok"]);
    expect(state.refreshCalls).toBe(1);
    expect(state.saved?.tokens.refresh_token).toBe("session.2");
  });
  it("keeps local session on 503 and propagates that status", async () => {
    state.refreshStatus = 503;
    await expect(apiRequest({ url: "/a" })).rejects.toMatchObject({
      status: 503,
    });
    expect(state.saved?.tokens.refresh_token).toBe("session.1");
    expect(state.dispatch).not.toHaveBeenCalled();
  });
  it("clears only the invalid session on refresh 401", async () => {
    state.refreshStatus = 401;
    await expect(apiRequest({ url: "/a" })).rejects.toMatchObject({
      status: 401,
    });
    expect(state.saved).toBeNull();
    expect(state.dispatch).toHaveBeenCalledTimes(1);
  });
  it("preserves tokens and marks only the active session on forced password change", async () => {
    state.passwordGate = true;
    await expect(apiRequest({ url: "/a" })).rejects.toMatchObject({status:403, code:"MUST_CHANGE_PASSWORD"});
    expect(state.saved?.tokens.refresh_token).toBe("session.1");
    expect(state.saved?.user.mustChangePassword).toBe(true);
    expect(state.refreshCalls).toBe(0);
    expect(state.dispatch).toHaveBeenCalledTimes(1);
  });
  it("does not treat other forbidden responses as forced password change", async () => {
    state.ordinaryForbidden = true;
    await expect(apiRequest({ url:"/a" })).rejects.toMatchObject({status:403,code:"TEST"});
    expect(state.saved?.user.mustChangePassword).toBe(false);
    expect(state.dispatch).not.toHaveBeenCalled();
  });
});
