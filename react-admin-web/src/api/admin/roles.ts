import type { RoleRecord } from "@/types/rbac";
import { apiRequest } from "@/utils/request";
import type { ChangeResult } from "./common";
import { loadEveryPage } from "./common";

export function listRoles() {
  return loadEveryPage<RoleRecord>("/roles");
}

function rolePayload(role: RoleRecord) {
  return {
    name: role.name,
    code: role.code,
    level: role.level,
    dataScope: role.dataScope,
    deptIds: role.deptIds,
    enabled: role.enabled,
    description: role.description,
  };
}

export async function createRole(role: RoleRecord) {
  const result = await apiRequest<ChangeResult<RoleRecord>>({
    method: "POST",
    url: "/roles",
    data: rolePayload(role),
  });
  return result.value;
}

export async function updateRole(role: RoleRecord) {
  const result = await apiRequest<ChangeResult<RoleRecord>>({
    method: "PUT",
    url: `/roles/${role.id}`,
    data: rolePayload(role),
  });
  return result.value;
}

export async function replaceRolePermissions(
  id: number,
  permissionIds: number[],
) {
  const result = await apiRequest<ChangeResult<RoleRecord>>({
    method: "PUT",
    url: `/roles/${id}/permissions`,
    data: { permissionIds },
  });
  return result.value;
}

export function deleteRole(id: number) {
  return apiRequest<ChangeResult<Record<string, never>>>({
    method: "DELETE",
    url: `/roles/${id}`,
  });
}
