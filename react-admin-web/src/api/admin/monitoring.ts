import { apiRequest } from "@/utils/request";
import type { BackendPage } from "./common";

export interface OnlineSessionRecord {
  id: string;
  key: string;
  userId: number;
  username: string;
  nickname: string;
  department: string;
  department_code?: string;
  ipAddress: string;
  ip: string;
  address: string;
  browser: string;
  device: string;
  userAgent: string;
  loginAt: string;
  lastActiveAt: string;
  expiresAt: string;
  currentSession: boolean;
}

export interface OperationLogRecord {
  id: number;
  requestId: string;
  operatorId?: number;
  operatorName: string;
  action: string;
  resourceType: string;
  resourceId: string;
  method: string;
  route: string;
  ipAddress: string;
  result: "SUCCESS" | "FAILED";
  before?: unknown;
  after?: unknown;
  reason: string;
  createdAt: string;
}

export interface PageResult<T> {
  items: T[];
  total: number;
  page: number;
  pageSize: number;
}

export async function onlineSessions(params: {
  keyword?: string;
  page?: number;
  pageSize?: number;
}) {
  const data = await apiRequest<BackendPage<OnlineSessionRecord>>({
    method: "GET",
    url: "/sessions",
    params: {
      keyword: params.keyword,
      page: params.page,
      page_size: params.pageSize,
    },
  });
  return {
    items: data.items,
    total: data.total,
    page: data.page,
    pageSize: data.page_size ?? data.pageSize ?? 20,
  } satisfies PageResult<OnlineSessionRecord>;
}

export function forceLogout(id: string) {
  return apiRequest<void>({
    method: "DELETE",
    url: `/sessions/${encodeURIComponent(id)}`,
  });
}

export async function operationLogs(params: {
  keyword?: string;
  result?: string;
  from?: string;
  to?: string;
  page?: number;
  pageSize?: number;
}) {
  const data = await apiRequest<BackendPage<OperationLogRecord>>({
    method: "GET",
    url: "/operation-logs",
    params: { ...params, page_size: params.pageSize },
  });
  return {
    items: data.items,
    total: data.total,
    page: data.page,
    pageSize: data.page_size ?? data.pageSize ?? 20,
  } satisfies PageResult<OperationLogRecord>;
}
