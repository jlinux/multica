# Multica v0.13.0 local integration and PostgreSQL rehearsal

Branch `upgrade/upstream-v0.13.0` merges deployed fork `9f116efc14ac49ce3161381d716e3f85d6f59b7b` with upstream `35b54a3742bb51bdf5ffa688655367ec98044862`. The merge base is `7ab92d7622ecd81d179a8d83ae2dea74835a5069`. All work, synthetic records, builds and verification were local. The release decision remains open.

## Integration decisions

The tree comparison found 75 paths changed on both sides. Git reported 29 textual or modify/delete conflicts. A promisor fetch reset while reading the upstream pack. The fallback verified each archive blob's Git object identity against the pinned tree before hydrating the shared object store. The merge itself then ran with lazy fetching disabled.

- Retained Goals and milestones in the redesigned Work panel, search, issue detail, routes, CLI and platform skill. The new canonical issue route adapter handles UUID and identifier links. Registered translations for the eight supported locale bundles. The workspace guest shell omits Goals.
- Ported the accountless WeCom policy summary/editor into workspace Channels, alongside upstream QR installation. Human owner/admin controls, version/generation checks, sender-specific sessions and revoked-grant behavior remain enforced. The sponsor must own the active agent and hold an eligible workspace membership. A restricted workspace guest cannot sponsor accountless channel users.
- Upstream private projects restrict even workspace admins. Goals reads, writes, aggregates, parent transitions, issue links, release/proposal provenance and project references now enforce viewer access. Deleting a private parent preserves descendant restrictions. Realtime clients receive anonymous invalidations and reload authorized data, clearing prior cache values when project access changes.
- Revalidated guest identity on first transition to running for old and claim-aware daemons. Skipped newly ambient workspace plugins on guest claims and rejected direct calls to workspace plugin hook and credential endpoints. Existing agent-specific runtime tools and explicitly bound MCP servers remain available. Guest ancestry is checked before personal overlays can be assembled for delegated issue/Docs work and wakeups. Operators can continue allowing a configured tool to record an issue. A downstream agent task acting as its sponsor needs separate authorization.
- Combined WeCom policy and Feishu receipt exclusions from connection fingerprints. Preserved both signup and WeCom configuration on top of the upstream self-host manifest. Existing deployments must validate the new rate-limit trusted-proxy setting independently from the existing trusted proxy setting.
- Preserved full migration identities, exact legacy aliases and all historical SQL. All 1,232 deployed migration files are byte-identical to the deployed branch. Upstream adds 181 up/down pairs. Static review verified all 362 new blob hashes, with no new explicit foreign keys or nonconcurrent/multi-statement explicit index builds.

For the full file inventory, run `git diff --name-status 35b54a3742bb51bdf5ffa688655367ec98044862 HEAD` on the integrated branch. The original conflicts were:

- AGENTS.md
- apps/desktop/src/renderer/src/routes.tsx
- docker-compose.selfhost.yml
- packages/core/package.json
- packages/core/paths/route-icons.ts
- packages/core/realtime/use-realtime-sync-ws-instance.test.tsx
- packages/core/types/index.ts
- packages/core/types/wecom.ts
- packages/views/issues/components/issue-detail.tsx
- packages/views/layout/app-sidebar.test.tsx
- packages/views/layout/app-sidebar.tsx
- packages/views/layout/route-icon-components.tsx
- packages/views/locales/en/layout.json
- packages/views/locales/fr/layout.json
- packages/views/locales/index.ts
- packages/views/locales/zh-Hans/layout.json
- packages/views/projects/components/project-resources-section.tsx
- packages/views/search/search-command.test.tsx
- packages/views/search/search-command.tsx
- packages/views/settings/components/wecom-tab.test.tsx
- packages/views/settings/components/wecom-tab.tsx
- server/cmd/multica/main.go
- server/cmd/server/router.go
- server/internal/handler/config.go
- server/internal/handler/wecom_web.go
- server/internal/integrations/lark/feishu_channel.go
- server/internal/service/builtin_skills/multica-platform/SKILL.md
- server/internal/service/builtin_skills_test.go
- server/pkg/db/generated/channel.sql.go

Additional integration files include `server/internal/handler/goal_access.go`, Goals/milestone queries and generated Go, `server/cmd/server/private_project_routes_test.go`, `server/cmd/server/listeners.go`, `server/internal/service/{wecom_guest,doc_task,chat_wakeup,chat_wakeup_dispatch,issue_wakeup,task}.go`, `server/internal/handler/{daemon,plugin_agent_hook,plugin_mcp}.go`, the associated security tests, `packages/core/{realtime,projects}`, the Work panel, search root model, Channels settings, locale bundles, and operator documentation in `docs/wecom-guest-access.md`.

## Local database rehearsal

The dedicated `multica-v013-pg17-rehearsal` container bound only to loopback port 18517. Its pgvector image digest was `sha256:b513c48566e4777cd3370451400000c78eda6a08131d68f4c31d4a76f27bd8fd`. The server reported PostgreSQL 17.12. The assessed deployment used 17.11. A preparatory PG16 run was excluded from acceptance.

1. Built the original migrator and applied it from the deployed checkout's server directory. The database contained 616 current migration names. Seeded the 14-table synthetic fixture from `scripts/verify-upstream-v062.py::seed_sql` and all 18 exact historical aliases, copying each canonical row's timestamp. Fixture contents include four Goals, three milestones, linked issues, two release rows, two proposals, a date change and two WeCom installations.
2. Dumped `v013_pre` with `pg_dump -Fc`. Dump SHA-256 was `8d6bad19946ebabdf2d7b7c40aa95603e29304664bc43b667256c4d847958afd`. Restored separate `v013_upgrade` and `v013_rollback` databases with `pg_restore --exit-on-error`. Both matched all old fixture projections and all 634 ledger entries including timestamps.
3. Built the candidate migrator and ran `migrate up` twice against the upgrade clone. Both runs ended at 815 ledger entries, preserving all 634 historical versions and timestamps. All 14 table projections remained identical to the pre-upgrade snapshot. No invalid or unready indexes remained.
4. A separate empty `v013_fresh` database migrated to 797 current identities. The rollback clone passed the deployed migrator rerun and retained 634 identities, all fixture rows and valid indexes. This exercises restoration to the pre-upgrade schema without running down migrations.
5. Local reproduction materials are under `/tmp/multica-v013-*`, including `pg17-baseline.sh`, `seed.sql`, `aliases.sql`, `check-db.py`, `pg17-pre.dump` and upgrade/rerun logs. Migration discovery uses the working directory. Run the applicable binary from its matching checkout's `server/` directory.

## Verification

- Before merging, `cd server && go test ./internal/channelaccess` passed.
- The deployed and candidate migrators built. Native server and CLI built. Linux amd64 server, CLI and migrator were cross-compiled locally with `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath`.
- On the isolated PG17 database, `go test -count=1 ./cmd/migrate ./internal/migrations ./internal/channelaccess ./internal/integrations/wecom ./internal/integrations/channel/engine` passed. The repository's CLI guard was enabled to prevent accidental execution of installed providers.
- `go test -count=1 ./cmd/server ./internal/handler ./internal/service -run 'Guest|Goal|Milestone|PrivateProject|Wecom|LegacyDaemonToken|RuntimeOwner|DaemonWS|LegacySkill|WorkspaceDelete'` passed. Independent probes covered 19 Goals/related handler cases, every project-scoped route, 68 selected attribution/wakeup cases, and direct guest plugin endpoint denials. Fixture tests use synthetic tasks only.
- `pnpm install --offline --frozen-lockfile` succeeded after prefetching the lockfile and both patch files. `pnpm typecheck` passed all 14 tasks. The realtime suite passed 65 tests, including clearing stale Goals data on membership and project updates. Five locale suites passed 464 checks. Five formerly failing desktop suites passed 57 tests after adapting desktop title handling to the new shell.
- The initial broad TypeScript test run passed 9,888 views tests and failed 38. Fixes covered missing locale keys/registrations, the obsolete desktop title hook, route reference mocks and dialog safe-area bounds. Timing-sensitive tests were repeated with lower worker concurrency.
- Self-host Compose configuration validated with synthetic JWT data. Existing containers and production settings were outside the rehearsal.

The production web build completed with `NEXT_TELEMETRY_DISABLED=1 pnpm --filter @multica/web build` and rendered 65 static pages. CSS optimization warned about the upstream highlight pseudo-elements. After the first broad frontend pass, the desktop rerun passed all 57 previously affected suite tests. Nine of ten selected views suites passed together (319 tests). Their sole remaining failure identified a viewport-height bound in the guest policy editor. After adjusting it to its safe-area container, the safe-area and guest dialog suites passed; the Work panel passed all 43 cases on one worker with the ordinary timeout. All initial failing views suites were covered between these reruns and the 464 locale checks. The broad suite was not rerun in a single green invocation.

The complete non-provider Go suite used `GOMAXPROCS=3 GOFLAGS=-p=2 bash scripts/test-go.sh --only regular` with a dedicated migrated PG17 database. The initial run exposed three failing packages. The built-in skill description exceeded its 300-character limit and the daemon brief omitted its new Goals domain. The prior Feishu test expected raw whitespace hashing after upstream introduced canonical receipt-independent fingerprints. The implementation now retains both domains and the distinct Feishu/WeCom rules. All three **complete** packages passed on rerun: `internal/integrations/lark` (21.067 s), `internal/daemon/execenv` (103.872 s), and `internal/service` (70.925 s). No installed provider CLI, real model or external channel was invoked.

## Local HTTP and attachment smoke

The candidate Linux amd64 server binary ran in a temporary container on an internal-only Docker network with no published ports. It used a separate fresh database and local upload volume. The container had no configured email, channel or provider credentials. Background scheduling started on the empty smoke database; no production schedules or registrations were present. Internal HTTP GET requests returned 200 for `/health`, `/readyz` and `/api/config`. The config returned `goals_supported=true`. The dev cross-build reported the commit label as `unknown`; release images must embed the intended revision.

A synthetic workspace member authenticated and attached a 14,000-byte text file to a synthetic issue with `POST /api/upload-file`. Fetching `GET /api/attachments/{id}/download` returned exactly the original bytes. SHA-256 was `9387022c98a3aa5672d747e314300c0e23dbc9fa1cce7f39c7d8815ee4a94b07`. Application request timings on this machine were about 49 ms for upload and 8 ms for download; these are smoke checks, not fleet or comparative performance measurements.

## Future release gates and scope

- Source review found no blanket daemon minimum version. The server retains legacy registration and skill capability fallbacks. Runtime ownership now must match the credential user during registration, websocket access and task access; inventory cross-owner shared credentials before rollout. Legacy unbound MCP task tokens require a unique matching task token. Docs discussion behavior needs a capable daemon. Versions on actual machines and live old/new daemon interoperability remain unverified.
- Restore a fresh server-private production backup and uploads into an isolated environment before a deployment decision. Compare production-sized migration times, disk/index behavior and provider/attachment data integrity, and measure task/Inbox payloads and latency. Local results use synthetic data and PostgreSQL 17.12, not the deployed 17.11 image and dataset.
- Build, identify and test immutable deployment images and a canary separately. The tested artifacts here were Linux binaries and a web application build; no release image, tag, push, deployment or fleet change occurred. No real WeCom delivery, SSO, SMTP, external model invocation or production backup was tested. Review EE licensing/entitlements before enabling optional features. Verify both trusted-proxy settings and existing secrets, volumes, feature flags and signup policy.
- The safe rollback demonstrated here is restoration of the pre-upgrade database with the matching old binary. Reconcile writes separately if production is ever reopened before rollback. Running an old backend against a database already containing upstream workspace guest roles can expose data.

Frontend verification used component/integration tests and a production web build. A live browser walkthrough and a side-by-side old/new performance benchmark were outside this run. Local containers, their synthetic data volumes, and the dump in `/tmp` were retained for reproduction. The smoke container and both dedicated Postgres containers are stopped after verification.

The staged delta relative to pinned upstream passed `git diff --cached --check 35b54a3742bb51bdf5ffa688655367ec98044862`. Checking the full imported patch against the old deployed parent also reports existing upstream whitespace, including patch-file context. Those upstream bytes are preserved.

The complete guarded provider-adapter suite (`bash scripts/test-go.sh --only agent`) passed in 505.307 seconds using test fixtures. Together with the regular suite and its three corrected-package reruns, all Go packages were exercised.
