import { describe, expect, it } from "vitest";
import {
  allowedDepartmentIds,
  departmentFilterTree,
  readDepartmentFilter,
} from "@/utils/departmentFilter";
const rows = [
  { id: 1, parentId: 0, code: "root", name: "Root" },
  { id: 2, parentId: 1, code: "eng", name: "Engineering" },
  { id: 3, parentId: 2, code: "dev", name: "Development" },
  { id: 4, parentId: 1, code: "sales", name: "Sales" },
  { id: 5, parentId: 99, code: "orphan", name: "Visible orphan" },
];
describe("authorized department filter", () => {
  it("uses only loaded departments and includes their descendants", () => {
    expect([...allowedDepartmentIds(rows, 2)!].sort()).toEqual([2, 3]);
    expect(allowedDepartmentIds(rows, null)).toBeNull();
    expect([...allowedDepartmentIds(rows, 99)!]).toEqual([]);
    expect(departmentFilterTree(rows).map((node) => node.id)).toEqual([1, 5]);
  });
  it("keeps malformed or inaccessible query selection from broadening the filtered result", () => {
    expect(readDepartmentFilter(null)).toBeNull();
    expect(readDepartmentFilter("2")).toBe(2);
    expect(readDepartmentFilter("-1")).toBe(0);
    expect(readDepartmentFilter("1e8")).toBe(0);
    expect([
      ...allowedDepartmentIds(rows, readDepartmentFilter("bad"))!,
    ]).toEqual([]);
  });
});
