# CourseFin PWA Support Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** Add installable standalone PWA support to CourseFin—complete icon set, Web App Manifest, zero-dependency build-versioned Service Worker with strict static-asset caching and theme-aware offline fallback page, dynamic `theme-color` sync, mobile safe-area insets, and Go server PWA headers/root Apple touch icon—without adding new npm/Go dependencies or extra in-app install UI.

**Architecture:** CourseFin serves its React 19 + Vite 6 SPA under `/web/` embedded in a single Go binary (`internal/server/webdist`). A lightweight Vite `generateBundle` plugin (`web/src/pwa/vitePwaPlugin.ts`) hashes the built bundle with a pure-JS deterministic hash (no `node:*` imports) and emits `/web/sw.js` from `web/src/pwa/swTemplate.ts`. The SW strictly restricts interception to same-origin `GET` requests under `/web/` without `Range` headers (bypassing `/api/v1/*`, `/Videos/*`, `/Items/*`, `/System/*`, `/emby/*`, `/health`, `/web/sw.js`, and `/web/manifest.webmanifest`), serving navigations `NetworkFirst` with `/web/offline.html` fallback (preserving `UpdateContext` self-update reloads) and hashed/static `/web/` assets `CacheFirst`. `internal/server/server.go` sets exact MIME and `Cache-Control` headers for PWA assets and serves `/apple-touch-icon.png` from root.

**Tech Stack:** Go (`net/http`, `embed`, `image/png`), React 19 + TypeScript + Vite 6 + Tailwind CSS v4, Vitest (`jsdom` + Testing Library), `go test -race`.

**Spec:** [docs/superpowers/specs/2026-12-01-pwa-support-design.md](../specs/2026-12-01-pwa-support-design.md)

## Global Constraints

- **Zero new dependencies:** Do NOT add any npm packages (no `vite-plugin-pwa`, no `@types/node`, no `workbox-*`) and do NOT add any Go dependencies.
- **No `node:*` imports in `web/vite.config.ts` or `web/src/**`:** `web/tsconfig.json` includes `["src", "vite.config.ts"]` without `@types/node`; any `node:*` import breaks `pnpm --dir web build` (`tsc --noEmit`).
- **No in-app install UI:** Do NOT add install buttons, modals, or banners to `Layout.tsx`, `SettingsPage.tsx`, or any other page.
- **No DB migrations, no version bump, no release tags, no `Dockerfile`/`Makefile` changes.**
- **Strict semantic CSS tokens:** Never introduce Tailwind legacy color classes matching `/\b(?:bg|text|border|ring|from|to|via)-(?:slate|indigo|rose|emerald|sky)-/`.
- **Explicit `git add` only:** The workspace has a pre-existing untracked `.pnpm-store/` directory—NEVER run `git add -A` or `git add .`. Always stage explicit file paths.

## Review Focus

1. **Self-update & media stream bypass:** SW must NOT intercept `/api/v1/*`, `/health`, `/Videos/*`, `/Items/*`, `/System/*`, `/emby/*`, non-GET, cross-origin, `Range`, `/web/sw.js`, or `/web/manifest.webmanifest`, and must NOT cache `index.html` on navigation so `UpdateContext` reload always gets the new server build immediately. (Pinned in Task 2)
2. **Cache-evicted offline fallback:** If navigation fails offline AND `caches.match('/web/offline.html')` is `undefined`, SW still returns a clean `503` HTML `Response` rather than rejecting. (Pinned in Task 2)
3. **Plain LAN HTTP / non-prod safety:** `registerServiceWorker` safely no-ops when `!isProd`, `isSecureContext === false`, or `navigator.serviceWorker` is missing, and catches registration errors without throwing. (Pinned in Task 2)
4. **Manual theme override for `theme-color`:** Switching manually to `dark` on a light OS (or `light` on a dark OS) updates `<meta name="theme-color">` to `#0F1117` / `#F4F6FB` with no stale `media` attribute blocking manual overrides. (Pinned in Task 3)
5. **Exact PNG icon dimensions & Go PWA headers:** Embedded icons decode via Go `image/png` to exact dimensions (`192x192`, `512x512`, `512x512`, `180x180`); Go serves `/web/manifest.webmanifest` (`application/manifest+json`, `no-cache`), `/web/sw.js` (`application/javascript`, `no-cache`), `/web/offline.html` (`no-cache`), `/web/assets/*` (`immutable`), root `/apple-touch-icon.png` + `/apple-touch-icon-precomposed.png` (GET & HEAD, `image/png`), and missing `/web/nonexistent.webmanifest` (`404`, not HTML). (Pinned in Task 4)

---

### Task 1: Generate PWA Icons, Web App Manifest, and Offline Fallback Page

**Files:**
- Create: `web/public/icons/icon-192.png`
- Create: `web/public/icons/icon-512.png`
- Create: `web/public/icons/icon-maskable-512.png`
- Create: `web/public/icons/apple-touch-icon.png`
- Create: `web/public/manifest.webmanifest`
- Create: `web/public/offline.html`

- [x] **Step 1: Generate 4 PNG icons from `web/public/favicon.svg` and verify exact dimensions & alpha**
- [x] **Step 2: Create `web/public/manifest.webmanifest` and validate JSON**
- [x] **Step 3: Create theme-aware self-contained `web/public/offline.html`**
- [x] **Step 4: Commit manifest, icons, and offline page**

---

### Task 2: Service Worker Template, Vite Build Plugin & Registration (TDD)

**Files:**
- Create: `web/src/pwa/swTemplate.ts`
- Create: `web/src/pwa/vitePwaPlugin.ts`
- Create: `web/src/pwa/registerSW.ts`
- Modify: `web/vite.config.ts`
- Modify: `web/src/main.tsx`
- Test: `web/src/__tests__/PWA.test.tsx`

**Interfaces:**
- Produces:
  - `SW_CACHE_PREFIX`, `SW_REVISION`, `STATIC_PRECACHE_URLS`, `computeBuildHash`, `buildServiceWorkerScript` (`web/src/pwa/swTemplate.ts`)
  - `collectPrecacheUrlsFromBundle`, `coursefinPwaPlugin` (`web/src/pwa/vitePwaPlugin.ts`)
  - `SW_URL`, `SW_SCOPE`, `SW_UPDATE_THROTTLE_MS`, `RegisterSWOptions`, `registerServiceWorker` (`web/src/pwa/registerSW.ts`)

- [x] **Step 1: Write failing tests in `web/src/__tests__/PWA.test.tsx`**
- [x] **Step 2: Run `pnpm --dir web test -- src/__tests__/PWA.test.tsx` to verify RED**
- [x] **Step 3: Implement `swTemplate.ts`, `vitePwaPlugin.ts`, `registerSW.ts` and wire `vite.config.ts` + `main.tsx`**
- [x] **Step 4: Run `pnpm --dir web test -- src/__tests__/PWA.test.tsx` and `pnpm --dir web build` to verify GREEN**
- [x] **Step 5: Commit Service Worker modules, plugin, and tests**

---

### Task 3: HTML Meta Tags, Dynamic `theme-color` Sync & Safe-Area Insets (TDD)

**Files:**
- Modify: `web/index.html`
- Modify: `web/src/contexts/ThemeContext.tsx`
- Modify: `web/src/components/Layout.tsx`
- Modify: `web/src/pages/SetupLoginPage.tsx`
- Test: `web/src/__tests__/ThemeAndShell.test.tsx`

**Interfaces:**
- Produces:
  - `THEME_COLOR_LIGHT = '#F4F6FB'`, `THEME_COLOR_DARK = '#0F1117'` (`web/src/contexts/ThemeContext.tsx`)

- [x] **Step 1: Write failing dynamic `theme-color` test in `web/src/__tests__/ThemeAndShell.test.tsx`**
- [x] **Step 2: Run `pnpm --dir web test -- src/__tests__/ThemeAndShell.test.tsx` to verify RED**
- [x] **Step 3: Update `ThemeContext.tsx`, `web/index.html`, `Layout.tsx`, and `SetupLoginPage.tsx`**
- [x] **Step 4: Run `pnpm --dir web test` to verify GREEN**
- [x] **Step 5: Commit meta tags, theme-color sync, safe-area insets, and tests**

---

### Task 4: Go Server PWA Headers, Root Apple Touch Icon & `sync-web` (TDD)

**Files:**
- Modify: `internal/server/server.go`
- Test: `internal/server/server_test.go`
- Sync: `internal/server/webdist/*`

- [x] **Step 1: Write failing `TestServerServesPWAAssetsAndHeaders` in `internal/server/server_test.go`**
- [x] **Step 2: Run `go test -race -count=1 ./internal/server -run TestServerServesPWAAssetsAndHeaders` to verify RED**
- [x] **Step 3: Implement root apple-touch-icon route, PWA asset headers, and `.webmanifest` 404 in `internal/server/server.go`, then run `make sync-web`**
- [x] **Step 4: Run `go test -race -count=1 ./internal/server` to verify GREEN**
- [x] **Step 5: Commit server changes, tests, and synced `webdist`**

---

### Task 5: Final Full Verification & Mark Docs Implemented

**Files:**
- Modify: `docs/superpowers/specs/2026-12-01-pwa-support-design.md`
- Modify: `docs/superpowers/plans/2026-12-01-pwa-support.md`

- [x] **Step 1: Run `make sync-web && make test` and verify clean `git status --short`**
- [x] **Step 2: Mark spec `Status: Implemented` and check off all tasks in the plan, then commit**
