# Contributing to Gin Admin Starter

[简体中文](#简体中文)

Thank you for helping improve the starter. Its purpose is a reusable Go API and two interchangeable admin clients, not a particular application's business logic.

## Start with an issue

- For a bug, describe the expected and actual behavior, the affected component (API, React, Vue, or deployment), environment, version or commit, and minimum reproduction steps.
- For a feature or compatibility change, discuss the proposed behavior before making a large change. Keep business-specific features in downstream projects unless they are useful as generic template capabilities.
- Report security vulnerabilities privately using [SECURITY.md](SECURITY.md). Never put credentials, personal data, or exploitable security details in an issue.

## Local development

Follow the [getting-started guide](docs/getting-started.md). Use Go 1.26.12 or newer, a supported Node version, and each frontend's declared pnpm version. Install with frozen lockfiles and use an isolated development database and Redis. Never commit your real environment files.

```sh
cd react-admin-web && pnpm install --frozen-lockfile
cd ../vue-admin-web && pnpm install --frozen-lockfile
cd ..
make test-env
make check WEB=both
```

For API changes, keep the relevant [admin](gin-admin-api/api/openapi/admin.yaml) or [application](gin-admin-api/api/openapi/app.yaml) OpenAPI contract and tests synchronized. Preserve separate admin/member authentication and fail-closed authorization. Add migrations instead of modifying migrations that have already been released. Regenerate the schema review after a migration change with `make -C gin-admin-api schema-review`.

For UI changes, maintain equivalent functionality in React and Vue, respecting their component libraries. Keep English and Simplified Chinese up to date. Change shared catalogs under `docs/` first, then use `make i18n-sync` or `make theme-sync` as appropriate.

## Pull requests

Use focused branches and small, reviewable commits. Include the reason for the change, test results, any migration or configuration impact, and screenshots for visible UI changes. Explain omissions if a change applies to only one frontend. Keep dependencies and lockfiles consistent, run the relevant checks, and do not commit build output, dependencies, credentials, production data, or private notes.

Submit only code, documentation and assets that you have the right to contribute. Preserve third-party notices and license terms. Your contributions to original project code are under the project's [MIT license](LICENSE).

## Releases

Use regular commits and CI for documentation, minor UI changes and routine maintenance. Reserve tags and GitHub Releases for reusable feature milestones, significant fixes, security updates and breaking changes. When a release is requested, verify CI on the main commit, tag that commit and verify tag CI before publishing. Summarize the changes and any migration, configuration or compatibility steps. Source archives are sufficient.

## 简体中文

- Bug：说明版本、环境、影响范围、复现步骤、预期及实际结果；大型功能或兼容性改动先开 Issue 讨论。
- 安全漏洞走[私密报告](SECURITY.md)，不要在公开 Issue 中提交漏洞利用细节、密钥或真实用户数据。
- 按[中文使用指南](docs/getting-started.zh-CN.md)准备本机环境，锁定依赖，使用隔离测试库。
- 提交前执行 `make test-env` 和 `make check WEB=both`；保持后端、OpenAPI、两套前端和测试同步。已发布的迁移不修改，新增迁移后重新生成结构总览。
- 两套前端保持功能一致，延续各自组件库；维护简体中文和英文，共享词表与配色通过根目录同步命令维护。
- PR 聚焦一个问题，说明测试和配置影响，界面改动附截图。保留第三方版权声明，仅提交有权贡献的内容。
- 文档、小幅界面调整和日常维护走常规提交与 CI。通用功能里程碑、重要修复、安全更新或不兼容变更再考虑发版。获准发布后，先确认主分支 CI 通过，给同一提交打标签，标签 CI 通过后再发布 GitHub Release。说明主要变化、迁移、配置和兼容性要求，提供源码包即可。
