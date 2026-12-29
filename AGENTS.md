# AGENTS.md — Personal `filebrowser` Fork Maintenance Guide & Reconstruction Log

> **Living Document & Consistency Rules:**
> - Keep this `AGENTS.md` updated automatically whenever patches, toggles, dependencies, CI workflows, or verification tests change. It serves both as agent orientation and as a complete regeneration blueprint if the repository ever needs to be recreated from scratch.
> - **Full-Repo Consistency Check:** Whenever renaming options, changing default toggles, or bumping package versions, search the entire repository (`README.md`, `CHANGELOG.md`, `AGENTS.md`, `compose.yaml`, `CONTRIBUTING.md`, `docs/`) and update every stale reference before committing.
> - **Mandatory Pre-Push Docker Test Rule:** Before pushing any code, dependency, or Docker/CI change to `master`, **always build the Docker image locally (`Dockerfile.ghcr`) and run a local container instance** as `1000:1000` (with temporary `/srv`, `/config`, `/database` volumes), verifying `/healthcheck.sh`, `HTTP 200` on `/`, `filebrowser.db` initialization, and clean container logs. Clean up the temporary container, volumes, and test image afterwards.
> - **GHCR Multi-Arch Prune Rule:** In a multi-arch OCI index on GHCR, only the top-level index carries tags (e.g., `latest`), while per-architecture child manifests (`linux/arm64`, `linux/arm/v7`) are untagged. Never prune GHCR versions by deleting all untagged versions; always resolve `.manifests[]?.digest` via `docker buildx imagetools inspect --raw` for every retained tag, abort safely if any digest list is empty, preserve both tagged indexes and all referenced child digests, and verify every tag + child `@sha256:...` digest post-prune.

---

## 1. Project Identity & Remotes

- **Repository (`origin`):** `https://github.com/mehulboricha/filebrowser.git` (default branch: `master`, detached standalone repo — `isFork: false`)
- **Upstream (`upstream`, archived 2026-09-01):** `https://github.com/filebrowser/filebrowser.git` (base commit: `833d9088`, release `v2.63.23`)
- **Reference Fork (`hostinger`):** `https://github.com/hostinger/filebrowser.git` (reference only for security dependency bumps and surgical bug fixes — **never blind-merge**)
- **Container Registry:** `ghcr.io/mehulboricha/filebrowser:latest`

---

## 2. Deployment Context & Hard Constraints

- **Target Hardware & Architectures:**
  - **Raspberry Pi 4:** `linux/arm64` (`GOOS=linux GOARCH=arm64 CGO_ENABLED=0`)
  - **Raspberry Pi 2:** `linux/arm/v7` (`GOOS=linux GOARCH=arm GOARM=7 CGO_ENABLED=0`)
- **Runtime:** Docker (`busybox:1.37.0-musl` + `tini` + `ca-certificates`), running as **non-root UID/GID `1000:1000`** (`USER user`), started on demand.
- **Backward Compatibility:**
  - Must remain 100% compatible with existing BoltDB (`filebrowser.db`) schemas, existing CLI flags, `FB_*` environment variables, and bind-mounted host directories (`/srv`, `/config`, `/database`, writable by `1000:1000`).
- **Philosophy:**
  - Keep it lightweight, fast, and minimal.
  - **Do not** add new features, UI redesigns, telemetry, or heavy dependencies.
  - Only apply surgical bug fixes, build/CI fixes, and security dependency patches.

---

## 3. Architecture & Build Files

- **[Dockerfile](file:///Users/mehul/projects/filebrowser/Dockerfile):** Upstream runtime Dockerfile (`alpine:3.23` fetcher + `busybox:1.37.0-musl`, `USER 1000:1000`, `ENTRYPOINT ["tini", "--", "/init.sh"]`). Expects a pre-built `./filebrowser` binary in the build context (used by GoReleaser or manual `docker buildx build`).
- **[Dockerfile.ghcr](file:///Users/mehul/projects/filebrowser/Dockerfile.ghcr):** Self-contained multi-stage Dockerfile for multi-arch GHCR builds:
  1. `frontend` (`--platform=$BUILDPLATFORM node:24-alpine`): installs via `pnpm install --frozen-lockfile` and runs `pnpm run build` (outputs `frontend/dist/`).
  2. `backend` (`--platform=$BUILDPLATFORM golang:1.26-alpine`): copies `frontend/dist` for `//go:embed dist/*` ([frontend/assets.go](file:///Users/mehul/projects/filebrowser/frontend/assets.go)), cross-compiles statically (`CGO_ENABLED=0`, `GOARM=${TARGETVARIANT#v}` for `linux/arm/v7`, `-trimpath -ldflags="-s -w ..."`).
  3. `fetcher` (`alpine:3.23`): fetches `ca-certificates`, `mailcap`, `tini-static`, `JSON.sh`.
  4. Final stage (`busybox:1.37.0-musl`): sets up `user` (`1000:1000`), copies binary and `docker/common/` + `docker/alpine/` scripts, configures `HEALTHCHECK` (`/healthcheck.sh`), exposes `80`.
- **[.github/workflows/ci.yaml](file:///Users/mehul/projects/filebrowser/.github/workflows/ci.yaml):** Runs `Lint Frontend`, `Test Frontend`, `Lint Backend`, `Test`, `Build`, and `Dependency Audit` (`govulncheck ./...` + `pnpm audit --prod`) on `master` pushes/PRs (ignoring docs/markdown), weekly Monday cron (`0 3 * * 1`), and `workflow_dispatch`.
- **[.github/workflows/docker-ghcr.yml](file:///Users/mehul/projects/filebrowser/.github/workflows/docker-ghcr.yml):** Multi-arch verification + GHCR publish pipeline (`master` pushes/PRs ignoring docs, weekly Monday cron, `workflow_dispatch`). Runs `verify` matrix (`linux/arm64` + `linux/arm/v7` with per-arch `type=gha` caches, live container boot smoke test as `1000:1000`, and informational `trivy-action` scan), then `publish-ghcr` (on non-PR runs, reusing `verify` caches with `provenance: false`, `sbom: false`), prunes older GHCR versions safely, and verifies all retained indexes and child manifests.
- **[.github/dependabot.yml](file:///Users/mehul/projects/filebrowser/.github/dependabot.yml):** Weekly automated updates for `github-actions`.
- *Note on native/wheel builds:* Because [Dockerfile.ghcr](file:///Users/mehul/projects/filebrowser/Dockerfile.ghcr) cross-compiles Go (`CGO_ENABLED=0`) and builds static Vue assets natively on `$BUILDPLATFORM`, there are no QEMU-emulated C/Rust/Python wheel builds and no separate `wheel-builder/` stage is needed.

---

## 4. What Was Adopted vs. Skipped from `hostinger/filebrowser`

`hostinger/filebrowser` forked around `v2.54.0` (`4f5c0f52`), whereas `upstream/master` reached `v2.63.23` (`833d9088`). Upstream already includes newer security and upload fixes (`e6d70cf2` path canonicalization, `72faf6dd` recursive rule enforcement, `0b925cbc` stalled upload fix).

- **Adopted:**
  - Go security dependency updates (`hostinger` `#117`, `#118`, `#120`, `#127`)
  - Frontend security dependency updates and `pnpm.overrides` (`hostinger` `#117`, `#118`, `#120`, `#123`, `#127`)
- **Skipped (Hostinger-specific / unnecessary):**
  - `hostinger/` package, `Quota.vue`, `Archive.vue`, `skip_trash` (`6c0a2267`), `hostinger.Archive`/`Unarchive` (`3c5cb224`), `// Hostinger specific` proxy auth logout (`ecd32f70`, `bcbd73b3`), Phrase In-Context Editor (`4f2a7136`), reduced `common-passwords.txt`, disabled disk usage, and altered default file permissions/password length (`4cf12177`, `35afad6d`).

---

## 5. Changelog of Work Done to Date

### 2026-12-27 — Initial Security Hardening & Multi-Arch GHCR Pipeline
1. **`d50fa22a` — `chore(deps): update vulnerable Go dependencies`**
   - Updated [go.mod](file:///Users/mehul/projects/filebrowser/go.mod) / [go.sum](file:///Users/mehul/projects/filebrowser/go.sum):
     - `github.com/andybalholm/brotli` `v1.2.2` → `v1.2.8` (fixes `GO-2026-6888`)
     - `github.com/klauspost/compress` `v1.19.1` → `v1.20.3` (fixes `GO-2026-6865`)
     - `golang.org/x/crypto` `v0.54.0` → `v0.60.0`, `golang.org/x/net` `v0.57.0` → `v0.64.0`, `golang.org/x/text` `v0.40.0` → `v0.44.0`, `golang.org/x/sys` `v0.47.0` → `v0.50.0`, `golang.org/x/sync` `v0.22.0` → `v0.25.0`, `golang.org/x/image` `v0.44.0` → `v0.45.0`, `github.com/gorilla/websocket` `v1.5.3` → `v1.5.4-0.20240701034025-d67f41855da4`, `go 1.25.0` → `go 1.26.0`.
   - Verified with `govulncheck ./...` (`No vulnerabilities found`), `go vet ./...`, and `go test ./...` (all packages passing).
2. **`e4c1d01b` — `chore(deps): update vulnerable frontend dependencies`**
   - Updated [frontend/package.json](file:///Users/mehul/projects/filebrowser/frontend/package.json) / [frontend/pnpm-lock.yaml](file:///Users/mehul/projects/filebrowser/frontend/pnpm-lock.yaml):
     - Direct bumps: `dompurify` `^3.5.1`, `vue-i18n` `^11.4.26`, `vue` `^3.5.44`, `lodash-es` `^4.18.1`.
     - Added `pnpm.overrides` for `@xmldom/xmldom@<0.8.15`, `lodash@<=4.17.23`, `nanoid@<3.3.18`, `postcss@<=8.5.22`, `source-map-js@>=1.0.0 <1.2.2`, `brace-expansion@>=4.0.0 <5.0.12`, `minimatch@>=7.0.0 <11.0.8`.
   - Reduced `pnpm audit --prod` advisories from **60** (41 high, 12 moderate, 7 low) to **2** (`csv-parse <7.0.2` moderate — kept on `6.x` to avoid major-version breaking changes; `katex <0.18.2` low).
   - Verified with `pnpm run build` (`vue-tsc` + `vite build`) and `pnpm run test` (29/29 Vitest tests passing).
   - Verified `linux/arm64` Docker smoke test as `--user 1000:1000` (`/healthcheck.sh` OK, `HTTP 200`, `filebrowser.db` initialized).
3. **`6a9404ec` — `ci: add multi-arch GHCR workflow for Pi 2 (arm/v7) and Pi 4 (arm64)`**
   - Added [Dockerfile.ghcr](file:///Users/mehul/projects/filebrowser/Dockerfile.ghcr) and [.github/workflows/docker-ghcr.yml](file:///Users/mehul/projects/filebrowser/.github/workflows/docker-ghcr.yml).
   - GitHub Actions run `52131593203` succeeded and published `ghcr.io/mehulboricha/filebrowser:latest` (`sha256:70a0ac747570e13c97407e955d1fe062e5d29538dc739aa3c767d111f9e3e170`) with `linux/arm64` and `linux/arm/v7` manifests.
4. **Repo Cleanup, Docs & Community Setup**
   - Removed unused upstream files: `.claude/`, `.github/CODEOWNERS`, `.github/workflows/lint-pr.yaml`, `transifex.yml`, `.versionrc`, `.goreleaser.yml`, `Dockerfile.s6`, `docker/s6/`.
   - Removed the broken DockerHub/GoReleaser `release` job from [.github/workflows/ci.yaml](file:///Users/mehul/projects/filebrowser/.github/workflows/ci.yaml).
   - Updated [README.md](file:///Users/mehul/projects/filebrowser/README.md), [docs/README.md](file:///Users/mehul/projects/filebrowser/docs/README.md), [CONTRIBUTING.md](file:///Users/mehul/projects/filebrowser/CONTRIBUTING.md), [SECURITY.md](file:///Users/mehul/projects/filebrowser/SECURITY.md), [compose.yaml](file:///Users/mehul/projects/filebrowser/compose.yaml), and `.github/` issue/PR templates (removed upstream archive notices, enabled blank issues, added bug/feature templates and Pi platform selector).
   - Enabled GitHub Issues, updated repo description, and added topics (`filebrowser`, `raspberry-pi`, `docker`, `arm64`, `armv7`, `golang`, `vue`, `self-hosted`).
5. **Removed Upstream Sunset/Archive Banners**
   - Removed the admin-only `"File Browser is being archived"` card from [frontend/src/views/Settings.vue](file:///Users/mehul/projects/filebrowser/frontend/src/views/Settings.vue) and the startup `"NOTICE: File Browser is being wound down"` log lines from [cmd/root.go](file:///Users/mehul/projects/filebrowser/cmd/root.go).
6. **Living Document & Full-Repo Consistency Check**
   - Added Living Document & Consistency Rules to `AGENTS.md`.
   - Updated [docs/installation.md](file:///Users/mehul/projects/filebrowser/docs/installation.md) to reference `ghcr.io/mehulboricha/filebrowser:latest` and removed the stale `s6` Docker section.
7. **Branch Protection, Dependabot PRs & Security Hardening**
   - Enabled `master` branch protection (disallowing force pushes and deletions; requiring CI status checks `Lint Frontend`, `Test Frontend`, `Lint Backend`, `Test`, `Build` on PRs) and enabled `delete_branch_on_merge` / `allow_update_branch`.
   - Fixed 32-bit integer truncation in [cmd/users.go](file:///Users/mehul/projects/filebrowser/cmd/users.go) (`strconv.ParseUint(arg, 10, strconv.IntSize)` for Raspberry Pi 2 `arm/v7`, resolving CodeQL `go/incorrect-integer-conversion`).
   - Added `permissions: contents: read` to [.github/workflows/ci.yaml](file:///Users/mehul/projects/filebrowser/.github/workflows/ci.yaml) (resolving 5 `actions/missing-workflow-permissions` alerts) and removed `username` from the invalid home-dir log line in [settings/dir.go](file:///Users/mehul/projects/filebrowser/settings/dir.go).
   - Replaced `github.com/disintegration/imaging` in [img/service.go](file:///Users/mehul/projects/filebrowser/img/service.go) with Go stdlib `image`, `golang.org/x/image`, and `go-exif` (eliminating `CVE-2023-36308` / Dependabot alert `#34`).
   - Updated [frontend/package.json](file:///Users/mehul/projects/filebrowser/frontend/package.json) (`csv-parse` `^7.0.2`, `katex` `0.18.10`, `marked-katex-extension` `^5.1.13`, `@intlify/unplugin-vue-i18n` `^11.2.8`, `vite` `^8.3.7`, `terser` `^5.51.4`, `vitest` `^4.1.12`, plus `pnpm.overrides` for `@babel/core`, `cross-spawn`, `esbuild`, `rollup`, `semver`, `browserslist`, `baseline-browser-mapping`, `postcss-selector-parser`), bringing `pnpm audit --prod` to **0** vulnerabilities and superseding Dependabot PRs `#1`–`#4`.

---

## 6. Local Verification Commands

```bash
# Go vet, test, and vulnerability scan (via Docker Go 1.26)
docker run --rm -v "$PWD":/src -w /src golang:1.26-alpine sh -c "go vet ./... && go test ./..."
docker run --rm -v "$PWD":/src -w /src golang:1.26-alpine go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# Frontend build, test, and production audit
cd frontend && pnpm install --frozen-lockfile && pnpm run build && pnpm run test && pnpm audit --prod

# Local multi-stage Docker build + container smoke test (mandatory before pushing to master)
docker buildx build -f Dockerfile.ghcr --platform linux/arm64 -t filebrowser-ghcr-test:arm64 --load .
docker volume create fb_test_srv && docker volume create fb_test_cfg && docker volume create fb_test_db
docker run --rm --platform linux/arm64 -v fb_test_srv:/srv -v fb_test_cfg:/config -v fb_test_db:/database busybox:1.37.0-musl chown -R 1000:1000 /srv /config /database
CID=$(docker run -d --platform linux/arm64 --user 1000:1000 -v fb_test_srv:/srv -v fb_test_cfg:/config -v fb_test_db:/database -p 18080:80 filebrowser-ghcr-test:arm64)
sleep 2 && docker exec "$CID" /healthcheck.sh && curl -sS -o /dev/null -w "HTTP:%{http_code}\n" http://127.0.0.1:18080/ && docker logs "$CID"
docker rm -f "$CID" && docker volume rm fb_test_srv fb_test_cfg fb_test_db && docker rmi filebrowser-ghcr-test:arm64
```

---

## 7. Project Recreation Prompt (Disaster Recovery)

If the fork or local setup is ever lost, give an agent the following prompt to recreate it from upstream:

> Recreate my personal `filebrowser` fork (`mehulboricha/filebrowser`) from archived upstream `https://github.com/filebrowser/filebrowser.git` (`v2.63.23`, commit `833d9088`) using `https://github.com/hostinger/filebrowser.git` strictly as a reference for security dependency patches (do NOT merge Hostinger-specific features such as `hostinger/`, `Quota.vue`, `Archive.vue`, `skip_trash`, proxy logout hooks, or altered defaults).
>
> Requirements:
> 1. Target Raspberry Pi 4 (`linux/arm64`) and Raspberry Pi 2 (`linux/arm/v7`) running Docker as non-root `1000:1000`, 100% backward-compatible with `filebrowser.db` (BoltDB), CLI flags, and `FB_*` env vars.
> 2. Update vulnerable Go modules (`brotli`, `klauspost/compress`, `golang.org/x/*`, `gorilla/websocket`) and verify with `govulncheck ./...`, `go vet ./...`, and `go test ./...`.
> 3. Update vulnerable frontend dependencies (`dompurify`, `vue-i18n`, `vue`, `lodash-es`) and add `pnpm.overrides` for `@xmldom/xmldom`, `lodash`, `nanoid`, `postcss`, `source-map-js`, `brace-expansion`, `minimatch`; verify with `pnpm run build`, `pnpm run test`, and `pnpm audit --prod`.
> 4. Create `Dockerfile.ghcr` (multi-stage `node:24-alpine` + `golang:1.26-alpine` cross-compile with `GOARM=${TARGETVARIANT#v}` + `busybox:1.37.0-musl` non-root `1000:1000`) and `.github/workflows/docker-ghcr.yml` to publish `ghcr.io/mehulboricha/filebrowser:latest` for `linux/arm64,linux/arm/v7`.
> 5. Document everything in `AGENTS.md` and keep it updated on every change.
