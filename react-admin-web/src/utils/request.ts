import { t, apiErrorLabel } from "@/i18n";
import axios, {
  type AxiosError,
  type AxiosRequestConfig,
  type InternalAxiosRequestConfig,
} from "axios";

import { appConfig } from "@/config/app";
import type { TokenPair } from "@/types/menu";
import { clearSession, readSession, updateSavedSession } from "@/utils/storage";

interface ApiEnvelope<T> {
  code: string;
  message: string;
  data?: T;
  request_id?: string;
}

interface RetryConfig extends InternalAxiosRequestConfig {
  _retried?: boolean;
  _sessionId?: string;
}

export class ApiError extends Error {
  constructor(
    message: string,
    readonly code = "REQUEST_FAILED",
    readonly status = 0,
    readonly requestId = "",
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export const request = axios.create({
  baseURL: appConfig.apiBaseUrl,
  timeout: appConfig.requestTimeout,
});
const refreshClient = axios.create({
  baseURL: appConfig.apiBaseUrl,
  timeout: appConfig.requestTimeout,
});
let refreshing: { id: string; promise: Promise<TokenPair> } | null = null;

function sessionId(tokens?: TokenPair) {
  return tokens?.refresh_token.split(".")[0] ?? "";
}

function toApiError(unknownError: unknown): ApiError {
  if (unknownError instanceof ApiError) return unknownError;
  const error = unknownError as AxiosError<ApiEnvelope<unknown>>;
  const envelope = error.response?.data;
  return new ApiError(
    envelope?.message || error.message || t("请求失败"),
    envelope?.code,
    error.response?.status,
    envelope?.request_id,
  );
}

request.interceptors.request.use((config: RetryConfig) => {
  const session = readSession();
  if (!session && !["/auth/login", "/auth/captcha"].includes(config.url ?? ""))
    throw new ApiError(t("登录状态已变更"), "SESSION_CHANGED", 409);
  if (config._sessionId && config._sessionId !== sessionId(session?.tokens))
    throw new ApiError(t("登录状态已变更"), "SESSION_CHANGED", 409);
  if (session?.tokens.access_token) {
    config._sessionId = sessionId(session.tokens);
    config.headers.Authorization = `Bearer ${session.tokens.access_token}`;
  }
  return config;
});

async function refreshTokens(expectedId: string, rejectedAccess: string) {
  if (!expectedId)
    throw new ApiError(t("登录状态已失效"), "SESSION_INVALID", 401);
  if (refreshing?.id === expectedId) return refreshing.promise;

  async function rotate() {
    const session = readSession();
    if (!session || sessionId(session.tokens) !== expectedId)
      throw new ApiError(t("登录状态已变更"), "SESSION_CHANGED", 409);
    // A concurrent request or browser tab may have already refreshed.
    if (session.tokens.access_token !== rejectedAccess) return session.tokens;
    const response = await refreshClient.post<ApiEnvelope<TokenPair>>(
      "/auth/refresh",
      {
        refresh_token: session.tokens.refresh_token,
      },
    );
    const tokens = response.data.data;
    if (!tokens || sessionId(tokens) !== expectedId)
      throw new ApiError(t("刷新会话返回了无效数据"), "INVALID_RESPONSE");
    const latest = readSession();
    if (!latest || latest.tokens.refresh_token !== session.tokens.refresh_token)
      throw new ApiError(t("登录状态已变更"), "SESSION_CHANGED", 409);
    updateSavedSession({ ...latest, token: tokens.access_token, tokens });
    return tokens;
  }

  // Web Locks coordinate tabs sharing a remembered session; in-tab
  // single-flight remains available in browsers without Web Locks.
  const promise: Promise<TokenPair> = (async () =>
    typeof navigator !== "undefined" && navigator.locks
      ? await navigator.locks.request("admin-refresh:" + expectedId, rotate)
      : await rotate())();
  refreshing = { id: expectedId, promise };
  try {
    return await promise;
  } finally {
    if (refreshing?.promise === promise) refreshing = null;
  }
}

request.interceptors.response.use(
  (response) => {
    const id = (response.config as RetryConfig)._sessionId;
    if (id && id !== sessionId(readSession()?.tokens))
      throw new ApiError(t("登录状态已变更"), "SESSION_CHANGED", 409);
    return response;
  },
  async (unknownError: unknown) => {
    const error = unknownError as AxiosError<ApiEnvelope<unknown>>;
    const config = error.config as RetryConfig | undefined;
    const isRefresh = config?.url?.includes("/auth/refresh");
    const isLogin = config?.url?.includes("/auth/login");

    if (
      error.response?.status === 403 &&
      error.response.data?.code === "MUST_CHANGE_PASSWORD"
    ) {
      const current = readSession();
      if (
        current?.user &&
        config?._sessionId &&
        config._sessionId === sessionId(current.tokens)
      ) {
        if (!current.user.mustChangePassword) {
          updateSavedSession({
            ...current,
            user: { ...current.user, mustChangePassword: true },
          });
        }
        window.dispatchEvent(new Event("admin-password-change-required"));
      }
      throw toApiError(unknownError);
    }

    if (
      error.response?.status === 401 &&
      config &&
      !config._retried &&
      !isRefresh &&
      !isLogin &&
      config._sessionId
    ) {
      config._retried = true;
      const id = config._sessionId;
      const rejectedAccess = String(config.headers.Authorization ?? "").replace(
        /^Bearer /i,
        "",
      );
      try {
        const tokens = await refreshTokens(id, rejectedAccess);
        config.headers.Authorization = `Bearer ${tokens.access_token}`;
        return request(config);
      } catch (cause) {
        const failure = toApiError(cause);
        // A temporary dependency outage or network error is not a logout.
        if (failure.status === 401 && sessionId(readSession()?.tokens) === id) {
          clearSession();
          window.dispatchEvent(new Event("admin-session-expired"));
        }
        throw failure;
      }
    }
    throw toApiError(unknownError);
  },
);

export async function apiRequest<T>(config: AxiosRequestConfig): Promise<T> {
  const response = await request.request<ApiEnvelope<T>>(config);
  if (response.status === 204) return undefined as T;
  if (!response.data || !("data" in response.data)) {
    throw new ApiError(
      t("服务端返回了无效数据"),
      "INVALID_RESPONSE",
      response.status,
    );
  }
  return response.data.data as T;
}

export function apiMessage(
  error: unknown,
  fallback = t("请求失败，请稍后重试"),
) {
  return error instanceof ApiError
    ? apiErrorLabel(error.code, error.message) +
        (error.requestId && error.status >= 500 ? " · " + error.requestId : "")
    : error instanceof Error
      ? error.message
      : fallback;
}
