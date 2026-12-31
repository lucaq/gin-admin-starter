import type { PermissionNode } from "@/types/rbac";
import { apiRequest } from "@/utils/request";
import type { ChangeResult } from "./common";

export function listPermissionNodes() {
  return apiRequest<PermissionNode[]>({
    method: "GET",
    url: "/permission-nodes",
    params: { includeDisabled: true },
  });
}

function permissionPayload(node: PermissionNode) {
  return {
    parentId: node.parentId,
    type: node.type,
    title: node.title,
    name: node.name ?? "",
    path: node.path ?? "",
    component: node.component ?? "",
    redirect: node.redirect ?? "",
    icon: node.icon ?? "",
    permission: node.permission ?? "",
    sort: node.sort,
    hidden: node.hidden,
    cache: node.cache,
    enabled: node.enabled,
  };
}

export async function createPermissionNode(node: PermissionNode) {
  const result = await apiRequest<ChangeResult<PermissionNode>>({
    method: "POST",
    url: "/permission-nodes",
    data: permissionPayload(node),
  });
  return result.value;
}

export async function updatePermissionNode(node: PermissionNode) {
  const result = await apiRequest<ChangeResult<PermissionNode>>({
    method: "PUT",
    url: `/permission-nodes/${node.id}`,
    data: permissionPayload(node),
  });
  return result.value;
}

export function deletePermissionNode(id: number) {
  return apiRequest<ChangeResult<Record<string, never>>>({
    method: "DELETE",
    url: `/permission-nodes/${id}`,
  });
}
