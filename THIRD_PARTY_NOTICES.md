# Third-party notices

Gin Admin Starter uses independent open-source libraries and tools. Their
copyrights and license terms remain with their respective authors. The
repository's MIT license (Copyright 2026 lucaq) covers its own
licensed material and does not replace third-party terms or grant rights to
third-party trademarks.

## Design reference

The Vue admin interface acknowledges [eladmin-web](https://github.com/elunez/eladmin-web),
by Zheng Jie and contributors, published under the
[Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0).
The existing [Vue attribution](vue-admin-web/THIRD_PARTY_NOTICES.md)
describes the layout, navigation, login information structure and directory
organization as design references, and the Vue 3 implementation as a rewrite
rather than a copy of eladmin-web's Vue 2 pages or runtime source. See the
[upstream package metadata](https://github.com/elunez/eladmin-web/blob/master/package.json)
for author and license information.

## Direct dependencies

These are the resolved versions in the current dependency manifests and
lockfiles, with license identifiers based on installed package metadata or
license files from the matching Go module versions. Transitive dependencies
retain their own licenses.

### Go API

| Module | Version | License |
| --- | --- | --- |
| [Gin](https://github.com/gin-gonic/gin) | 1.12.0 | MIT |
| [Gin CORS](https://github.com/gin-contrib/cors) | 1.7.7 | MIT |
| [Casbin](https://github.com/casbin/casbin) | 3.8.1 | Apache-2.0 |
| [Casbin GORM adapter](https://github.com/casbin/gorm-adapter) | 3.41.0 | Apache-2.0 |
| [GORM](https://gorm.io/) | 1.31.2 | MIT |
| [GORM MySQL driver](https://github.com/go-gorm/mysql) | 1.6.0 | MIT |
| [glebarez/sqlite](https://github.com/glebarez/sqlite) | 1.11.0 | MIT |
| [Go MySQL Driver](https://github.com/go-sql-driver/mysql/tree/v1.9.3) | 1.9.3 | MPL-2.0 |
| [golang-jwt/jwt](https://github.com/golang-jwt/jwt) | 5.3.1 | MIT |
| [cron v3](https://github.com/robfig/cron/tree/v3.0.1) | 3.0.1 | MIT |
| [Goose](https://github.com/pressly/goose) | 3.27.1 | MIT |
| [go-redis](https://github.com/redis/go-redis) | 9.21.0 | BSD-2-Clause |
| [Go x/crypto](https://go.googlesource.com/crypto) | 0.60.0 | BSD-3-Clause |
| [Go x/term](https://go.googlesource.com/term) | 0.48.0 | BSD-3-Clause |

Exact direct and indirect module versions are recorded in
[`gin-admin-api/go.mod`](gin-admin-api/go.mod) and
[`gin-admin-api/go.sum`](gin-admin-api/go.sum).
The Go standard library also has its own [license](https://go.dev/LICENSE).

### React admin

| Package | Version | License |
| --- | --- | --- |
| react, react-dom | 19.2.8 | MIT |
| antd | 6.6.0 | MIT |
| @ant-design/icons | 6.3.2 | MIT |
| react-router-dom | 7.18.8 | MIT |
| zustand | 5.0.14 | MIT |
| axios | 1.22.0 | MIT |
| dayjs | 1.11.21 | MIT |

Direct development tooling includes Vite 7.3.8, Vitest 4.1.12, ESLint
9.39.5, Prettier 3.9.6 and TypeScript 5.9.3 (Apache-2.0; the preceding
four are MIT). See
[`react-admin-web/package.json`](react-admin-web/package.json) and
[`react-admin-web/pnpm-lock.yaml`](react-admin-web/pnpm-lock.yaml)
for the complete direct and resolved dependency records.

### Vue admin

| Package | Version | License |
| --- | --- | --- |
| vue | 3.5.47 | MIT |
| vue-router | 5.2.0 | MIT |
| pinia | 4.0.2 | MIT |
| element-plus | 2.14.4 | MIT |
| @element-plus/icons-vue | 2.3.2 | MIT |
| axios | 1.22.0 | MIT |
| dayjs | 1.11.21 | MIT |
| nprogress | 0.2.0 | MIT |

Direct development tooling includes Vite 8.4.4, Vitest 4.1.12, Prettier
3.9.6, jsdom 30.0.1 and TypeScript 6.0.3 (Apache-2.0; the preceding
four are MIT). See
[`vue-admin-web/package.json`](vue-admin-web/package.json) and
[`vue-admin-web/pnpm-lock.yaml`](vue-admin-web/pnpm-lock.yaml)
for the complete direct and resolved dependency records.

### Additional license considerations

- **MPL-2.0:** Go MySQL Driver 1.9.3 and Lightning CSS 1.33.0 (including
  its native packages in Vue's build toolchain). The MPL has file-level
  source-code obligations when covered code is redistributed in source or
  executable form. Refer to the [MPL text](https://www.mozilla.org/en-US/MPL/2.0/)
  and [Mozilla's FAQ](https://www.mozilla.org/en-US/MPL/2.0/FAQ/).
  The driver source for this version is available at
  [its upstream tag](https://github.com/go-sql-driver/mysql/tree/v1.9.3).
- **CC-BY-4.0:** caniuse-lite 1.0.30001809 in the React toolchain.
  Preserve attribution and other applicable terms if its data is redistributed.
- **Python-2.0:** argparse 2.0.1 in the React toolchain.
- **BlueOak-1.0.0:** lru-cache 11.5.2, minimatch 11.0.13 and
  @isaacs/nonrecursive-glob-match 1.1.0.
- Some Go modules carry additional third-party notices beyond their main
  license, including Sonic, modernc.org/libc and modernc.org/memory.
  Preserve the relevant notices if their covered materials are redistributed.

Other reviewed installed package licenses include MIT, MIT-0, Apache-2.0,
ISC, BSD-2-Clause, BSD-3-Clause and CC0-1.0. Version-specific license and
notice files are authoritative over this summary. Optional platform-specific
packages not installed on the review platform have not all been inspected.

## External services and container images

The Compose configuration references upstream images rather than including
copies of the database servers.

- [MySQL Community Server](https://dev.mysql.com/doc/refman/8.4/en/what-is-mysql.html),
  image `mysql:8.4.10`: separately licensed under the GNU GPL for the
  Community distribution; Oracle also offers commercial licensing.
- [Redis Open Source](https://redis.io/legal/licenses/), image
  `redis:8.2.4-alpine`: Redis 8 offers a choice of AGPLv3, RSALv2 or SSPLv1.
  This is distinct from the BSD-licensed Go client library.
- Node.js, the Go toolchain, Alpine Linux and Distroless Debian base images
  contain further independently licensed components. Consult the licenses and
  notices for the actual images when redistributing them.

## Source distribution and built artifacts

The initial release is intended as source code, not prebuilt artifacts.
The source repository records dependency names, versions and integrity
information; it does not commit the installed npm packages, Go module cache,
compiled frontend bundles, server executable or base container images.
Framework icons are obtained through their declared packages.

When distributing built web assets (including assets served to browsers),
compiled Go binaries, container images or vendored dependencies, review the
components actually included in the artifact. Preserve applicable copyright
notices and license texts, satisfy any required source-code availability or
attribution, and retain notices for bundled components and base images.
This summary is not a substitute for an artifact-specific third-party notice
bundle or for compliance with each applicable license.

This inventory describes the presently identifiable dependencies and design
reference; it does not certify ownership or legal clearance of all project
source, custom branding or contributions.
