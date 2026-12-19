import { describe, expect, it } from "vitest";

import { flattenMenus, joinMenuPath } from "@/router/menu";
import type { MenuItem } from "@/types/menu";

describe("server menu helpers", () => {
  it("joins absolute and relative routes", () => {
    expect(joinMenuPath("/system", "users")).toBe("/system/users");
    expect(joinMenuPath("/system", "/dashboard")).toBe("/dashboard");
  });

  it("flattens nested menu paths", () => {
    const menus: MenuItem[] = [
      {
        path: "/system",
        name: "System",
        component: "ParentView",
        meta: { title: "系统" },
        children: [
          {
            path: "users",
            name: "Users",
            component: "UserView",
            meta: { title: "用户" },
          },
        ],
      },
    ];
    expect(flattenMenus(menus).map((item) => item.fullPath)).toEqual([
      "/system",
      "/system/users",
    ]);
  });
});
