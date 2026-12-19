import { readFileSync } from "node:fs";

import { describe, expect, it } from "vitest";

const layoutSource = readFileSync(
  new URL("../src/layout/AdminLayout.tsx", import.meta.url),
  "utf8",
);
const styles = readFileSync(
  new URL("../src/styles/index.css", import.meta.url),
  "utf8",
);

describe("admin sidebar layout", () => {
  it("keeps long menus inside an independently scrollable region", () => {
    expect(layoutSource).toContain('className="admin-menu-scroll"');
    expect(styles).toMatch(
      /\.admin-sider \.ant-layout-sider-children\s*\{[^}]*display:\s*flex;[^}]*flex-direction:\s*column;/s,
    );
    expect(styles).toMatch(
      /\.admin-menu-scroll\s*\{[^}]*min-height:\s*0;[^}]*flex:\s*1 1 auto;[^}]*overflow-y:\s*auto;/s,
    );
    expect(styles).toMatch(/\.brand\s*\{[^}]*flex:\s*0 0 56px;/s);
    expect(styles).toMatch(
      /\.sider-foot\s*\{[^}]*flex:\s*0 0 auto;[^}]*margin:/s,
    );
  });
});
