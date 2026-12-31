// Optional end-to-end suite. The parent supplies a disposable session via stdin.
import { chromium } from "playwright-core";
import assert from "node:assert/strict";
import http from "node:http";
import fs from "node:fs";
import path from "node:path";

const [bootstrap, alternate] = JSON.parse(fs.readFileSync(0, "utf8"));
const upstream = process.argv.slice(2);
assert.ok(
  upstream.length === 2 &&
    upstream.every((x) => /^http:\/\/127\.0\.0\.1:\d+$/.test(x)),
);
const policy = fs
  .readFileSync("../docs/admin-nginx.conf", "utf8")
  .match(/Content-Security-Policy "([^"]+)"/)[1];
let sequence = 0;
const browser = await chromium.launch({ channel: "chrome", headless: true });
try {
  for (const client of ["react", "vue"]) {
    const react = client === "react";
    const root = path.resolve("../" + client + "-admin-web/dist");
    assert.ok(fs.existsSync(root + "/index.html"));
    let enforcing = false;
    const server = http.createServer((req, res) => {
      const route = new URL(req.url, "http://localhost").pathname;
      if (route.startsWith("/api/")) {
        const dest = new URL(upstream[sequence++ % 2]);
        const proxy = http.request(
          {
            hostname: dest.hostname,
            port: dest.port,
            path: req.url,
            headers: req.headers,
            method: req.method,
          },
          (response) => {
            res.writeHead(response.statusCode, response.headers);
            response.pipe(res);
          },
        );
        proxy.on("error", () => res.destroy());
        req.pipe(proxy);
        return;
      }
      const file = path.resolve(root, "." + route);
      if (!file.startsWith(root + "/")) {
        res.writeHead(404).end();
        return;
      }
      const selected =
        fs.existsSync(file) && fs.statSync(file).isFile()
          ? file
          : root + "/index.html";
      res.setHeader(
        "Content-Security-Policy" + (enforcing ? "" : "-Report-Only"),
        policy,
      );
      res.setHeader(
        "Content-Type",
        {
          ".js": "text/javascript",
          ".css": "text/css",
          ".svg": "image/svg+xml",
          ".png": "image/png",
        }[path.extname(selected)] || "text/html",
      );
      fs.createReadStream(selected).pipe(res);
    });
    await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
    try {
      const url = "http://127.0.0.1:" + server.address().port;
      const pageFor = async (language) => {
        const page = await browser.newPage({
          viewport: { width: 1450, height: 970 },
        });
        page.setDefaultTimeout(10000);
        await page.addInitScript(
          ({ bootstrap, client, react, language }) => {
            const key = "gin-admin-" + client;
            sessionStorage.setItem(
              key + ":session:v" + (react ? 1 : 3),
              JSON.stringify(bootstrap),
            );
            localStorage.setItem(
              key + ":" + (react ? "language" : "locale") + ":v1",
              language,
            );
            window.violations = [];
            document.addEventListener("securitypolicyviolation", (e) =>
              window.violations.push(e.effectiveDirective),
            );
          },
          { bootstrap, client, react, language },
        );
        return page;
      };
      const preview = await pageFor("en");
      await preview.goto(url + "/tasks/overview");
      await preview.locator("section.tasks h2").first().waitFor();
      assert.deepEqual(await preview.evaluate(() => window.violations), []);
      await preview.close();
      enforcing = true;
      // Two tabs share a remembered login. A session replacement must evict
      // the old view, without clearing another identity's credentials.
      const shared = await browser.newContext();
      const stale = await shared.newPage(),
        other = await shared.newPage();
      const key = "gin-admin-" + client + ":session:v" + (react ? 1 : 3);
      await other.goto(url + "/login");
      await other.evaluate(
        ([key, s]) => localStorage.setItem(key, JSON.stringify(s)),
        [key, bootstrap],
      );
      await stale.goto(url + "/system/users");
      const staleRow = stale
        .locator("tbody tr")
        .filter({ hasText: "reader1" })
        .first();
      await staleRow
        .locator(react ? "button:has(.anticon-edit)" : "button")
        .first()
        .click();
      const draft = stale
        .locator(react ? "#nickname" : ".el-dialog input")
        .nth(react ? 0 : 1);
      await draft.fill("Detached");
      let writes = 0;
      stale.on("request", (r) => {
        if (r.method() === "PUT") writes++;
      });
      await other.evaluate(
        ([key, s]) => localStorage.setItem(key, JSON.stringify(s)),
        [key, alternate],
      );
      await draft.waitFor({ state: "hidden", timeout: 6000 });
      assert.equal(writes, 0);
      assert.equal(
        await other.evaluate(
          (key) => JSON.parse(localStorage.getItem(key)).user.id,
          key,
        ),
        alternate.user.id,
      );
      await shared.close();
      console.log("PASS", client, "identity switch detached stale editor");

      for (const lang of ["zh-CN", "en"]) {
        const edit = async () => {
          const p = await pageFor(lang);
          await p.goto(url + "/system/users");
          const row = p
            .locator("tbody tr")
            .filter({ hasText: "reader1" })
            .first();
          await row
            .locator(react ? "button:has(.anticon-edit)" : "button")
            .first()
            .click();
          const input = p
            .locator(react ? "#nickname" : ".el-dialog input")
            .nth(react ? 0 : 1);
          await input.waitFor();
          return {
            p,
            input,
            save: p
              .locator(
                react
                  ? ".ant-drawer .ant-btn-primary"
                  : ".el-dialog__footer .el-button--primary",
              )
              .last(),
          };
        };
        const old = await edit(),
          current = await edit();
        for (const [form, status] of [
          [current, 200],
          [old, 409],
        ]) {
          const draft =
            status === 200 ? "Reviewed" + sequence : "Draft" + sequence;
          await form.input.fill(draft);
          const response = form.p.waitForResponse(
            (r) =>
              r.request().method() === "PUT" && r.url().includes("/users/"),
          );
          await form.save.click();
          const result = await response;
          assert.equal(result.status(), status);
          assert.equal(
            typeof result.request().postDataJSON().expected_revision,
            "string",
          );
          if (status === 409)
            assert.equal(await form.input.inputValue(), draft);
          assert.deepEqual(await form.p.evaluate(() => window.violations), []);
          await form.p.close();
        }
        console.log("PASS", client, lang, "two editors, draft retained");
        await Promise.all(
          ["overview", "async", "schedules", "workers"].map(async (route) => {
            const page = await pageFor(lang);
            const res = route === "async" ? "jobs" : route;
            const samples = [];
            page.on("request", (r) => {
              if (
                new URL(r.url()).pathname.endsWith("/api/admin/v1/tasks/" + res)
              )
                samples.push(r.headers()["x-request-mode"] || "manual");
            });
            await page.goto(url + "/tasks/" + route);
            await page.locator("section.tasks h2").first().waitFor();
            await page.waitForResponse(
              (r) =>
                new URL(r.url()).pathname.endsWith(
                  "/api/admin/v1/tasks/" + res,
                ) &&
                r.request().headers()["x-request-mode"] === "background" &&
                r.status() === 200,
              { timeout: 22000 },
            );
            assert.deepEqual(samples, ["manual", "background"]);
            assert.deepEqual(await page.evaluate(() => window.violations), []);
            await page.close();
          }),
        );
        console.log(
          "PASS",
          client,
          lang,
          "CSP, four polling pages, round-robin proxy",
        );
      }
    } finally {
      server.close();
      server.closeAllConnections();
    }
  }
} finally {
  await browser.close();
}
