import { describe, expect, it } from "vitest";

import { hasPermission } from "@/utils/permission";

describe("hasPermission", () => {
  it("supports exact permissions and wildcards", () => {
    expect(hasPermission(["user:list"], "user:list")).toBe(true);
    expect(hasPermission(["user:*"], "user:edit")).toBe(true);
    expect(hasPermission(["*"], ["user:edit", "roles:list"])).toBe(true);
  });

  it("requires every requested permission", () => {
    expect(hasPermission(["user:list"], ["user:list", "user:edit"])).toBe(
      false,
    );
  });
});
