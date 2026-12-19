#!/usr/bin/env node

import { copyFile, mkdir, readFile, writeFile, stat } from "node:fs/promises";
import { extname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(fileURLToPath(new URL("..", import.meta.url)));
const args = process.argv.slice(2);

function option(name) {
  const index = args.indexOf(`--${name}`);
  if (index < 0) return undefined;
  const value = args[index + 1];
  if (!value || value.startsWith("--")) throw new Error(`--${name} 缺少参数值`);
  return value.trim();
}

function showHelp() {
  console.log(`
初始化 React 后台模板品牌

用法：
  pnpm init:project -- --name "项目管理后台" --package-name "project-react-admin" [选项]

必填：
  --name           页面显示的完整名称
  --package-name   package.json 使用的小写 npm 包名

可选：
  --short-name     侧栏和登录页短名称，默认与 name 相同
  --mark           Logo 不可用时的 1-4 字符简称
  --description    HTML 描述和登录页说明
  --storage-prefix 本地存储前缀，默认使用 package-name
  --service-name   前端服务名，默认使用 package-name
  --copyright      登录页和侧栏底部文案
  --logo           SVG、PNG 或 WebP Logo 文件路径
  --favicon        SVG、PNG 或 ICO 浏览器图标路径
  --help           查看帮助

仅更新品牌字段；保留已有 .env 中的 API 地址、密码策略等配置。
`);
}

function assertPackageName(value) {
  if (
    !/^(?:@[a-z0-9][a-z0-9._-]*\/[a-z0-9][a-z0-9._-]*|[a-z0-9][a-z0-9._-]*)$/.test(
      value,
    )
  ) {
    throw new Error(
      "package-name 只能使用 npm 支持的小写字母、数字、点、下划线和连字符",
    );
  }
}

// dotenv-expand expands dollar expressions in every quote style. Escape them and
// choose a quoting style that preserves punctuation without adding backslashes.
function encodeEnv(value) {
  if (/[\x00-\x1f\x7f\\]/.test(value)) {
    throw new Error("品牌配置不支持控制字符或反斜杠");
  }
  const quote = ["'", '"', "`"].find((candidate) => !value.includes(candidate));
  if (!quote) throw new Error("品牌配置不能同时包含三种引号");
  return quote + value.replace(/\$/g, "\\$") + quote;
}

// Match complete dotenv assignments (including multiline quoted values) so
// unrelated custom settings, comments, and continuation lines remain untouched.
function updateBrand(content, values) {
  const seen = new Set();
  const assignment =
    /^[ \t]*(?:export[ \t]+)?([A-Za-z_][A-Za-z0-9_]*)[ \t]*=[ \t]*(?:'(?:\\'|[^'])*'|"(?:\\"|[^"])*"|`(?:\\`|[^`])*`|[^#\r\n]*)[ \t]*(?:#[^\r\n]*)?\r?$/gm;
  const newline = content.includes("\r\n") ? "\r\n" : "\n";
  let result = content.replace(assignment, (line, key) => {
    if (!Object.prototype.hasOwnProperty.call(values, key)) return line;
    seen.add(key);
    return (
      key + "=" + encodeEnv(values[key]) + (line.endsWith("\r") ? "\r" : "")
    );
  });
  const missing = Object.entries(values).filter(([key]) => !seen.has(key));
  if (missing.length) {
    if (result && !result.endsWith("\n")) result += newline;
    result +=
      missing
        .map(([key, value]) => key + "=" + encodeEnv(value))
        .join(newline) + newline;
  }
  return result;
}

async function planBrandAsset(source, basename, allowedExtensions) {
  if (!source) return undefined;
  const sourcePath = resolve(process.cwd(), source);
  const extension = extname(sourcePath).toLowerCase();
  if (!allowedExtensions.includes(extension)) {
    throw new Error(`${basename} 不支持 ${extension || "无扩展名"} 文件`);
  }
  if (!(await stat(sourcePath)).isFile())
    throw new Error(`${basename} 必须是文件`);
  const directory = resolve(root, "public", "brand");
  const target = resolve(directory, `${basename}${extension}`);
  return {
    sourcePath,
    directory,
    target,
    url: `/brand/${basename}${extension}`,
  };
}

async function commitBrandAsset(asset) {
  if (!asset) return;
  await mkdir(asset.directory, { recursive: true });
  if (asset.sourcePath !== asset.target)
    await copyFile(asset.sourcePath, asset.target);
}

async function readOptionalFile(path) {
  try {
    return await readFile(path, "utf8");
  } catch (error) {
    if (error.code !== "ENOENT") throw error;
    return undefined;
  }
}

async function main() {
  if (args.includes("--help") || args.length === 0) {
    showHelp();
    return;
  }

  const name = option("name");
  const packageName = option("package-name");
  if (!name || !packageName)
    throw new Error("--name 和 --package-name 为必填项");
  assertPackageName(packageName);

  const shortName = option("short-name") || name;
  const mark =
    option("mark") ||
    Array.from(shortName.replace(/\s/g, "")).slice(0, 2).join("");
  const description = option("description") || `Welcome to ${name}`;
  const storagePrefix =
    option("storage-prefix") || packageName.replace(/^@/, "").replace("/", "-");
  const serviceName = option("service-name") || packageName;
  const copyright = option("copyright") || `${name} · React 19`;
  if (!/^[a-zA-Z0-9._-]+$/.test(storagePrefix)) {
    throw new Error("storage-prefix 只能使用字母、数字、点、下划线和连字符");
  }
  if (Array.from(mark).length > 4) throw new Error("mark 最多 4 个字符");

  const logo = await planBrandAsset(option("logo"), "logo", [
    ".svg",
    ".png",
    ".webp",
  ]);
  const favicon = await planBrandAsset(option("favicon"), "favicon", [
    ".svg",
    ".png",
    ".ico",
  ]);
  const values = {
    VITE_APP_NAME: name,
    VITE_APP_SHORT_NAME: shortName,
    VITE_APP_MARK: mark,
    VITE_APP_DESCRIPTION: description,
    VITE_APP_SERVICE_NAME: serviceName,
    VITE_APP_STORAGE_PREFIX: storagePrefix,
    VITE_APP_COPYRIGHT: copyright,
    ...(logo ? { VITE_APP_LOGO: logo.url } : {}),
    ...(favicon ? { VITE_APP_FAVICON: favicon.url } : {}),
  };

  // Compute and validate everything before the first write. The local env is
  // never copied into the public example, and only brand keys are touched.
  Object.values(values).forEach(encodeEnv);
  const examplePath = resolve(root, ".env.example");
  const envPath = resolve(root, ".env");
  const packagePath = resolve(root, "package.json");
  const readmePath = resolve(root, "README.md");
  const example = updateBrand(await readFile(examplePath, "utf8"), values);
  const local = await readOptionalFile(envPath);
  const localResult =
    local === undefined ? example : updateBrand(local, values);
  const packageJson = JSON.parse(await readFile(packagePath, "utf8"));
  packageJson.name = packageName;
  const readme = await readFile(readmePath, "utf8");
  const updatedReadme = readme.replace(/^# .+$/m, () => "# " + name);

  await commitBrandAsset(logo);
  await commitBrandAsset(favicon);
  await writeFile(examplePath, example);
  await writeFile(envPath, localResult, { mode: 0o600 });
  await writeFile(packagePath, JSON.stringify(packageJson, null, 2) + "\n");
  await writeFile(readmePath, updatedReadme);

  console.log(`已完成 React 品牌初始化：${name}（${packageName}）`);
  console.log("下一步运行：pnpm install --frozen-lockfile && pnpm dev");
}

main().catch((error) => {
  console.error(
    `初始化失败：${error instanceof Error ? error.message : String(error)}`,
  );
  process.exitCode = 1;
});
