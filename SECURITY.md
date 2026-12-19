# Security policy

[简体中文](#简体中文)

## Supported versions

Security fixes target the latest published release and the default development branch. Earlier versions may not receive backports; users should upgrade to the latest release. This starter is a development foundation, not a guarantee of production security.

## Report a vulnerability privately

On GitHub, open the repository's **Security → Advisories → Report a vulnerability** when private vulnerability reporting is enabled. If the button is unavailable, open an issue asking for a private security contact without disclosing vulnerability details. Do not publish credentials, personal data, proof-of-concept exploits, or affected production-system information in public issues, discussions, or pull requests.

A useful private report includes:

- Affected release or commit, component and environment.
- Impact, required privileges and minimal reproduction steps.
- Redacted logs or a minimal test case using disposable credentials and data.
- Suggested mitigation or fix, if known.

Test only systems you own or are authorized to test. Allow time for triage and remediation before coordinated disclosure. We appreciate good-faith reports; no response deadline or bounty is promised.

See GitHub's [private vulnerability reporting instructions](https://docs.github.com/en/code-security/how-tos/report-and-fix-vulnerabilities/report-privately).

## Deployment safety

The bundled Compose setup is for local development. For production, use unique secrets, restricted network access, HTTPS, least-privilege database credentials, backups and an explicit upgrade plan. Never expose development services or use real-user data for testing. See the [getting-started guide](docs/getting-started.md).

## 简体中文

安全修复面向最新发布版本和默认开发分支，建议及时升级。安全漏洞请使用 GitHub 仓库 Security → Advisories 中的私密漏洞报告入口。若入口未启用，可在 Issue 中仅询问私密联系渠道，不披露漏洞细节。报告请包含受影响版本、组件、影响与最小复现步骤，并脱敏所有数据。请仅测试获授权的系统，并在修复前协调披露。生产部署安全要求见[中文使用指南](docs/getting-started.zh-CN.md)。
