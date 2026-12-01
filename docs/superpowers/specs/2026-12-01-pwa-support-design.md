# CourseFin PWA 支持设计文档

- **Date:** 2026-12-01
- **Status:** Implemented
- **Repository:** `CourseFin`
- **Scope Size:** 中小型跨端特性（前端 PWA 清单/图标/Service Worker/主题栏与安全区适配 + Go 静态资源响应头）

---

## 1. Intent & Why

CourseFin 作为私有课程库与学习中心，用户常需要在桌面端（Chrome / Edge / Safari）和移动端（Android / iOS Safari）以接近原生应用的独立窗口形态启动使用，并在弱网或服务重启间隙获得更快的静态资源加载与友好的断网提示。

现状仅在 [web/index.html](../../../web/index.html) 提供了 `favicon.svg` 与两条静态媒体查询 `theme-color`，缺少 Web App Manifest、全尺寸桌面/移动端图标、Service Worker、`viewport-fit=cover` 与安全区适配，且 Go 服务端尚未对 `manifest.webmanifest`、`sw.js`、根路径 Apple Touch Icon 等资源设置专用路由和缓存头。

同时，CourseFin 具备以下架构特征，PWA 设计必须顺应它们：
- **单二进制嵌入式部署与 `/web/` 子路径**：Vite SPA 以 `base: '/web/'` 构建，产物同步到 `internal/server/webdist/` 并由 Go `embed.FS` 提供服务；`/` 在浏览器请求 HTML 时 302 跳转至 `/web/`。
- **内置自更新热重启**：[UpdateContext.tsx](../../../web/src/components/UpdateContext.tsx) 在检测到新版本启动成功后自动执行页面刷新。
- **流媒体 / HLS 播放与 Jellyfin 兼容接口**：课程视频（`/Videos/*`）、封面（`/Items/*`）、REST API（`/api/v1/*`）、Jellyfin/Emby 兼容路由（`/System/*`, `/emby/*`）及健康检查（`/health`）均实时依赖服务端与 `Range` 请求。

---

## 2. Goals, Non-Goals, and Anti-Goals

### Goals
1. **跨端可安装独立应用**：支持桌面端（Chrome / Edge / Safari）及移动端（Android / iOS Safari）以 `standalone` 独立窗口安装与启动，配备 `any`（192×192、512×512）、`maskable`（512×512）及 Apple Touch Icon（180×180）高清图标。
2. **轻量静态资源缓存与断网兜底**：通过构建期注入版本号的 Service Worker 缓存 `/web/assets/*`、图标等静态资源以加速二次打开，并在离线或服务端不可达时回退至匹配当前深浅主题的 `/web/offline.html`。
3. **动态主题栏与安全区适配**：跟随「浅色 / 深色 / 跟随系统」三态切换实时同步 `<meta name="theme-color">`（浅色 `#F4F6FB`、深色 `#0F1117`），并适配移动端刘海与底部手势条安全区（`viewport-fit=cover` + `env(safe-area-inset-*)`）。
4. **服务端精准响应头与兼容性**：Go 服务端为 `manifest.webmanifest`、`sw.js`、`offline.html`、`assets/*` 与图标提供正确的 `Content-Type`、`Cache-Control`、`Service-Worker-Allowed` 与根路径 `/apple-touch-icon*.png` 支持。

### Non-Goals
- **不在应用内新增任何安装按钮、引导弹窗或横幅**：保持现有界面纯净，完全依赖浏览器地址栏或系统菜单自带的“安装 / 添加到主屏幕”。
- **不缓存业务 API 数据、课程目录或 AI 笔记**。
- **不实现视频离线下载或离线播放**。
- **不新增第三方 npm 或 Go 依赖**，不调整数据库结构，不改版本号或发版。

### Anti-Goals
- **绝不拦截流媒体、业务 API 与 Jellyfin 兼容请求**：SW 严格放行 `/api/v1/*`、`/Videos/*`、`/Items/*`、`/System/*`、`/emby/*`、`/health`、非同源请求、非 `GET` 请求及任何携带 `Range` 请求头的请求。
- **绝不把用户卡在旧版 `index.html`**：导航请求（`mode === 'navigate'`）始终走 `NetworkFirst` 且不写入 Cache，确保自更新热重启后立即加载新版本前端入口。
- **绝不破坏局域网纯 HTTP 访问**：仅在生产构建、`isSecureContext` 为真且浏览器支持 `navigator.serviceWorker` 时静默注册 SW；非安全上下文（如局域网 HTTP）下跳过注册且不报错，同时保留图标与安全区适配。
- **绝不引入违反 `LEGACY_CLASS_REGEX` 的旧色板类名**。

---

## 3. Constraints

- **TypeScript 构建约束**：`web/tsconfig.json` 包含 `["src", "vite.config.ts"]` 且未安装 `@types/node`，`web/vite.config.ts` 与 `web/src/**` 不得引入 `node:*` 模块；构建期哈希与插件需使用纯 TypeScript/JS 实现。
- **零新依赖与自包含构建**：4 张 PNG 图标基于 `web/public/favicon.svg` 预先生成并提交至 `web/public/icons/`，确保 `Dockerfile` 与 `pnpm --dir web build` 不依赖额外系统渲染工具。
- **静态资源同步**：前端构建完成后须执行 `make sync-web` 更新 `internal/server/webdist/` 并通过全量 `make test`。

---

## 4. Approaches Considered & Decisions

| 备选方案 | 权衡对比 | 决策 |
|---|---|---|
| **方案 A：零依赖定制 SW + Vite 构建期版本注入 + 独立离线页** | 不引入任何 npm 依赖、嵌入二进制几乎零增量、缓存/放行策略完全透明可控，导航 `NetworkFirst` 天然兼容自更新刷新；后续若需复杂离线数据队列再按需演进 | **方案 A（用户已选）** |
| **方案 B：引入 `vite-plugin-pwa` (Workbox `generateSW`)** | 生态成熟、扩展离线缓存策略方便；但引入数十个传递 dev 依赖并向 `webdist` 增加 `workbox-*.js`，且默认 `navigateFallback` 预缓存策略需额外覆写才能避免与热更新重启冲突 | 放弃 |

**默认设计约定与平台说明：**
- **HTTPS / `localhost` 说明**：浏览器的 Service Worker 激活与 Chromium 一键安装均要求 HTTPS 或 `localhost`；局域网纯 HTTP 访问时，页面会静默跳过 SW 注册，iOS「添加到主屏幕」、图标及安全区适配仍正常生效。
- **Manifest 默认启动色**：`background_color` 与 `theme_color` 默认设为浅色画布 `#F4F6FB`，在独立窗口首屏内联脚本与 `ThemeContext` 生效后立即同步深浅色（深色为 `#0F1117`）。
- **iOS 状态栏模式**：使用 `apple-mobile-web-app-status-bar-style="default"` 搭配动态 `<meta name="theme-color">`，确保浅色和深色模式下系统状态栏文字均清晰可读。
- **离线重连与 SW 更新检查**：`offline.html` 同时提供手动「重新连接」按钮并监听 `online` 事件自动刷新；客户端在 `visibilitychange` 回到前台时按 5 分钟节流触发 `registration.update()`。

---

## 5. Detailed Design

### 5.1 Web App Manifest 与图标资产
- **新增 `web/public/manifest.webmanifest`**：
  - `id`: `"/web/"`、`start_url`: `"/web/"`、`scope`: `"/web/"`
  - `name` / `short_name`: `"CourseFin"`、`description`: `"私有课程库与学习中心"`、`lang`: `"zh-CN"`
  - `display`: `"standalone"`、`orientation`: `"any"`、`background_color`: `"#F4F6FB"`、`theme_color`: `"#F4F6FB"`
  - `icons`:
    - `/web/icons/icon-192.png` (`192x192`, `image/png`, `purpose: "any"`)
    - `/web/icons/icon-512.png` (`512x512`, `image/png`, `purpose: "any"`)
    - `/web/icons/icon-maskable-512.png` (`512x512`, `image/png`, `purpose: "maskable"`)
- **新增 `web/public/icons/*.png`**：
  - `icon-192.png`、`icon-512.png`：基于 `web/public/favicon.svg` 圆角瓷砖渲染（保留透明圆角）。
  - `icon-maskable-512.png`：满铺渐变背景（`rx="0"` 无描边），内部标志按 `0.60` 比例居中置于安全区内，防止平台遮罩裁切。
  - `apple-touch-icon.png`（180×180）：满铺不透明渐变背景（`rx="0"` 无描边），配合 iOS 自动圆角裁切。

### 5.2 HTML 元信息、动态 `theme-color` 与安全区适配
- **`web/index.html`**：
  - `viewport` 增加 `viewport-fit=cover`。
  - 声明 `<link rel="manifest" href="/web/manifest.webmanifest" />`、`<link rel="apple-touch-icon" sizes="180x180" href="/web/icons/apple-touch-icon.png" />`、`mobile-web-app-capable`、`apple-mobile-web-app-capable`、`apple-mobile-web-app-status-bar-style="default"`、`apple-mobile-web-app-title="CourseFin"`。
  - 将原有的两条静态媒体查询 `theme-color` 合并为单条 `<meta name="theme-color" content="#F4F6FB" />`，并在首屏防闪烁脚本中同步更新为对应主题色。
- **`web/src/contexts/ThemeContext.tsx`**：
  - 导出 `THEME_COLOR_LIGHT = '#F4F6FB'` 与 `THEME_COLOR_DARK = '#0F1117'`。
  - 在 `ThemeProvider` 的 `useEffect([resolvedTheme])` 中调用 `syncThemeColorMeta(resolvedTheme)`，查找或创建 `meta[name="theme-color"]`、移除冗余条目与 `media` 属性，确保手动切换「浅色 / 深色 / 跟随系统」时独立窗口标题栏与移动状态栏颜色实时同步。
- **安全区适配（`web/src/components/Layout.tsx`、`web/src/pages/SetupLoginPage.tsx`）**：
  - `Layout.tsx`：移动端顶栏、滑出抽屉与 `<main>` 底部增加 `env(safe-area-inset-top/left/right/bottom)` 留白；
  - `SetupLoginPage.tsx`：外层容器与右上角主题切换按钮适配四向安全区留白。

### 5.3 Service Worker、构建插件与离线兜底页
- **`web/src/pwa/swTemplate.ts`**：
  - 定义 `SW_CACHE_PREFIX = 'coursefin-pwa-'`、`SW_REVISION = '1'` 与 `STATIC_PRECACHE_URLS`。
  - 实现纯 JS 确定性哈希 `computeBuildHash(inputs)`（不依赖 `node:crypto`）与脚本生成器 `buildServiceWorkerScript({ cacheName, precacheUrls })`。
  - SW 运行时规则：
    - `install`：预缓存 `precacheUrls` 并 `skipWaiting()`；
    - `activate`：删除前缀为 `coursefin-pwa-` 且不等于当前 `CACHE_NAME` 的旧缓存并 `clients.claim()`；
    - `fetch`：
      - 跳过非 `GET`、含 `Range` 请求头、跨域、路径非 `/web/` 开头、以及 `/web/sw.js` 与 `/web/manifest.webmanifest`；
      - 导航请求（`request.mode === 'navigate'`）：`NetworkFirst`（不写缓存），失败时从缓存返回 `/web/offline.html`，若缓存也缺失则返回兜底 `503` HTML `Response`；
      - `/web/` 下其他同源 `GET` 静态资源：`CacheFirst`，未命中时请求网络并将 `ok` 且同源响应写入 `CACHE_NAME`。
- **`web/src/pwa/vitePwaPlugin.ts` & `web/vite.config.ts`**：
  - 实现 `coursefinPwaPlugin()`（`apply: 'build'`）：在 `generateBundle` 收集 `assets/*.js` / `assets/*.css`（排除 `.map` 与 `index.html`）生成预缓存列表与确定性构建哈希，产出 `/web/sw.js`。
- **`web/public/offline.html`**：
  - 零外部请求的单文件断网提示页，读取 `coursefin_theme` 与系统深浅色以匹配 CourseFin 视觉风格，展示「无法连接到 CourseFin 服务器」与「重新连接」按钮，并在恢复 `online` 时自动刷新。
- **`web/src/pwa/registerSW.ts` & `web/src/main.tsx`**：
  - 仅在生产模式、支持 `navigator.serviceWorker` 且 `window.isSecureContext !== false` 时，在页面 `load` 后注册 `/web/sw.js`（`scope: '/web/'`），错误静默降级；在 `visibilitychange` 切回可见时按 5 分钟节流调用 `registration.update()`。

### 5.4 Go 服务端响应头与根路径图标（`internal/server/server.go`）
- 根路径 `/apple-touch-icon.png` 与 `/apple-touch-icon-precomposed.png`（`GET` / `HEAD`）直接返回嵌入的 `icons/apple-touch-icon.png`（`image/png`，`public, max-age=86400`）。
- `/web/` 静态文件分支补充响应头：
  - `sw.js`：`Content-Type: application/javascript; charset=utf-8`、`Cache-Control: no-cache`、`Service-Worker-Allowed: /web/`；
  - `manifest.webmanifest`：`Content-Type: application/manifest+json; charset=utf-8`、`Cache-Control: no-cache`；
  - `offline.html`：`Cache-Control: no-cache`；
  - `assets/*`：`Cache-Control: public, max-age=31536000, immutable`；
  - `icons/*`：`Cache-Control: public, max-age=86400`。
- `isMissingStaticAsset` 补充 `.webmanifest` 扩展名，保证缺失的 manifest 路径返回 `404` 而非回退 `index.html`。

---

## 6. Verification Plan

1. **前端单元测试（Vitest）**：
   - `web/src/__tests__/PWA.test.tsx`：校验构建哈希、Vite 插件产物清单、在模拟 SW 环境执行生成的 `sw.js` 验证安装/清理旧缓存/放行规则/导航离线回退/静态资产缓存，以及 `registerServiceWorker` 在非生产/非安全上下文/节流更新下的行为。
   - `web/src/__tests__/ThemeAndShell.test.tsx`：校验 `ThemeContext` 在 `system`、`light`、`dark` 切换时动态同步 `<meta name="theme-color">` 并清除 `media` 属性。
2. **后端集成测试（`go test -race`）**：
   - `internal/server/server_test.go`：校验 `/web/` HTML 标签、`/web/manifest.webmanifest` 字段与头信息、`/web/sw.js` 头与内容、`/web/offline.html`、4 张图标及根路径 `/apple-touch-icon*.png` 的 PNG 尺寸解码（`192×192` / `512×512` / `180×180`）、`/web/assets/*` 的 `immutable` 头以及 `/web/nonexistent.webmanifest` 返回 `404`。
3. **全量构建与测试**：执行 `make sync-web && make test`，确保 TypeScript 类型检查、Vite 生产构建、全量 Go 测试（`-race`）与全量 Vitest 测试全部通过。
