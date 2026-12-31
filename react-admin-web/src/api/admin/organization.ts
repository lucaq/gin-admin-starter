import type { DepartmentRecord, JobRecord } from "@/types/rbac";
import { apiRequest } from "@/utils/request";
import { loadEveryPage } from "./common";

interface BackendDepartment extends DepartmentRecord {
  children?: BackendDepartment[];
}

function flattenDepartments(items: BackendDepartment[]): DepartmentRecord[] {
  return items.flatMap((item) => {
    const { children = [], ...record } = item;
    return [record, ...flattenDepartments(children)];
  });
}

export async function listDepartments() {
  return flattenDepartments(
    await apiRequest<BackendDepartment[]>({
      method: "GET",
      url: "/departments",
    }),
  );
}

function departmentPayload(department: DepartmentRecord) {
  return {
    parentId: department.parentId,
    code: department.code,
    name: department.name,
    sort: department.sort,
    enabled: department.enabled,
  };
}

export function createDepartment(department: DepartmentRecord) {
  return apiRequest<DepartmentRecord>({
    method: "POST",
    url: "/departments",
    data: departmentPayload(department),
  });
}

export function updateDepartment(department: DepartmentRecord) {
  return apiRequest<DepartmentRecord>({
    method: "PUT",
    url: `/departments/${department.id}`,
    data: departmentPayload(department),
  });
}

export function deleteDepartment(id: number) {
  return apiRequest<void>({ method: "DELETE", url: `/departments/${id}` });
}

export function listJobs() {
  return loadEveryPage<JobRecord>("/jobs");
}

function jobPayload(job: JobRecord) {
  return {
    code: job.code,
    name: job.name,
    sort: job.sort,
    enabled: job.enabled,
    description: job.description,
  };
}

export function createJob(job: JobRecord) {
  return apiRequest<JobRecord>({
    method: "POST",
    url: "/jobs",
    data: jobPayload(job),
  });
}

export function updateJob(job: JobRecord) {
  return apiRequest<JobRecord>({
    method: "PUT",
    url: `/jobs/${job.id}`,
    data: jobPayload(job),
  });
}

export function setJobStatus(id: number, enabled: boolean) {
  return apiRequest<void>({
    method: "PATCH",
    url: `/jobs/${id}/status`,
    data: { enabled },
  });
}

export function deleteJob(id: number) {
  return apiRequest<void>({ method: "DELETE", url: `/jobs/${id}` });
}
