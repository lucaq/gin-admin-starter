import type { DepartmentRecord } from "@/types/rbac";

export type DepartmentFilterNode = {
  id: number;
  code: string;
  name: string;
  children: DepartmentFilterNode[];
};
type DepartmentRow = Pick<
  DepartmentRecord,
  "id" | "parentId" | "code" | "name"
>;

export function departmentFilterTree(
  items: DepartmentRow[],
): DepartmentFilterNode[] {
  const byId = new Map(items.map((item) => [item.id, item]));
  const visited = new Set<number>();
  const make = (row: DepartmentRow): DepartmentFilterNode => {
    visited.add(row.id);
    const children = items
      .filter((item) => item.parentId === row.id && !visited.has(item.id))
      .map(make);
    return { id: row.id, code: row.code, name: row.name, children };
  };
  const roots = items
    .filter((item) => !byId.has(item.parentId) || item.parentId === 0)
    .filter((item) => !visited.has(item.id))
    .map(make);
  // Retain accessible orphan/cycle records defensively; never infer unloaded departments.
  for (const row of items) if (!visited.has(row.id)) roots.push(make(row));
  return roots;
}

export function allowedDepartmentIds(
  items: DepartmentRow[],
  selected: number | null,
): Set<number> | null {
  if (selected === null) return null;
  const allowed = new Set<number>();
  if (!items.some((item) => item.id === selected)) return allowed;
  const queue = [selected];
  while (queue.length) {
    const id = queue.pop()!;
    if (allowed.has(id)) continue;
    allowed.add(id);
    for (const row of items)
      if (row.parentId === id && !allowed.has(row.id)) queue.push(row.id);
  }
  return allowed;
}

export function readDepartmentFilter(query: string | null): number | null {
  if (query === null || query === "") return null;
  if (!/^[1-9]\d*$/.test(query)) return 0;
  const value = Number(query);
  return Number.isSafeInteger(value) ? value : 0;
}
