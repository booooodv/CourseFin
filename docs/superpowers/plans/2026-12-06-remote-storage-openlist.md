# OpenList WebDAV 远程存储接入实施计划

> 分支：`feat/remote-storage-openlist`
> 目标：通过标准 WebDAV 接入独立部署的 OpenList，第一批覆盖百度网盘、阿里云盘、夸克网盘和 115；保留未来原生连接器扩展空间。

## 已确认设计

- CourseFin 只实现通用 `webdav` StorageProvider，不直接编译 OpenList 或实现四家网盘协议。
- OpenList 作为独立服务运行，用户在 OpenList 内完成网盘挂载与授权。
- WebDAV 远程文件通过临时缓存完成 ffprobe、缩略图和需要本地文件的处理。
- 播放通过 WebDAV `Open` 代理并保留 Range；未来有稳定直链时再扩展 `DirectURL`。
- 第一版只读：不实现上传、删除、移动。

## 文件范围

### 新增

- `internal/storage/webdav.go`：WebDAV Provider，负责配置解析、路径规范化、PROPFIND、GET/Range、认证与超时。
- `internal/storage/webdav_test.go`：基于本地 httptest WebDAV 伪服务的 Provider 测试。
- `internal/storage/remote_cache.go`：远程媒体临时缓存的键、目录、下载与清理逻辑；只保存可重新生成的数据。
- `internal/storage/remote_cache_test.go`：缓存命中、元数据失效、并发/取消和失败清理测试。
- `internal/api/handlers_storage_test.go`：远程源 API 测试（若现有测试文件不适合则按仓库现有命名新增）。
- `docs/superpowers/plans/2026-12-06-remote-storage-openlist.md`：本计划。
- 视现有前端结构新增 `web/src/components/` 下的 WebDAV/OpenList 表单组件与测试。

### 修改

- `internal/storage/provider.go`：补充远程能力所需的错误/可选能力边界，但不破坏现有接口；必要时增加带上下文的缓存/下载辅助接口。
- `internal/storage/registry.go`（如注册表实现位于该文件）：注册 `webdav` 驱动。
- `internal/catalog/service.go`：创建/更新存储源时接收和校验 `config_json`，远程源使用 `root_path` 作为远程根目录。
- `internal/scanner/scanner.go` 及探测相关文件：识别 `LocalPathResolver` 与远程 Provider；远程视频下载到缓存后复用现有 ffprobe/抽帧逻辑。
- `internal/media/streamer.go`：确保远程 Provider 的 `Open` 支持 Range 代理；转码路径在需要本地路径时使用缓存文件。
- `internal/api/handlers_storage.go`、`internal/api/router.go`：扩展远程配置、测试连接接口和安全的错误返回。
- 数据库迁移/模型文件（按现有 schema 组织）：确认 `config_json` 可保存 WebDAV 配置，密码不出现在普通响应/日志中；如需加密按现有凭据约定处理。
- `web/src/` 存储页及类型/API 文件：新增 WebDAV/OpenList 表单、测试连接、连接状态/错误展示，并保持本地源行为不变。
- `README.md`、`docker-compose.yml` 或部署文档：补充 OpenList 独立部署、WebDAV 配置、四家网盘挂载说明和安全边界。

## 实施任务

### 1. 先锁定现有数据与接口契约

- 阅读存储源 model、迁移、API request/response、前端类型和存储页。
- 明确 `config_json` 是否已能被安全地保存/回显；密码字段只允许写入，读取时脱敏或省略。
- 记录当前扫描如何调用 Stat/Open、ffprobe、缩略图和 media file URL，避免远程改动绕过已有去重逻辑。
- 为每个后续任务写失败测试或契约测试，不先写实现。

### 2. 实现 WebDAV Provider（TDD）

- 先测试：认证 PROPFIND、目录递归、中文/空格/特殊字符 URL 编码、文件 size/mtime、404、认证失败、上下文取消、路径逃逸。
- `Walk` 从配置 URL 与 `root_path` 合成远程根，按深度优先/队列递归列目录；忽略集合本身，返回统一 slash 的相对路径。
- `Stat` 获取单文件元数据。
- `Open` 返回带关闭语义的远程读取器；对可 seek 要求明确处理，不伪造 seek，必要时以远程重新 GET/Range 实现有限 seek。
- 设计 `Range` 读取能力供媒体服务使用；所有请求设置有限连接/响应超时。
- `DirectURL` 第一版返回不可用，绝不返回含 Basic Auth 的 URL。
- 配置校验：URL 必须是 http/https；TLS 跳过校验默认 false；账号密码不写日志。
- 注册到 Registry，并保证未知 driver 仍返回现有错误。

### 3. 实现远程扫描缓存与探测适配

- 先测试缓存键稳定性：`source_id + relative_path + size + mod_time`，元数据变化必须失效。
- 远程文件下载采用临时文件 + 原子 rename，取消/错误删除半成品。
- 缓存目录置于 data 目录下的明确子目录；禁止把远程凭据或响应头写入缓存。
- 扫描时本地源继续走原路径；远程源在需要 ffprobe/抽帧时获取缓存路径并复用当前探测函数。
- 明确大文件策略：第一版完整下载，单文件和总缓存上限来自配置/常量，超限返回可读错误。
- 扫描完成不删除仍被媒体记录引用的缓存；提供后台/启动清理过期缓存，但不影响数据库记录。

### 4. 调整播放与转码

- 先增加远程 Provider 的 Range/取消测试，再改 `streamer.go`。
- DirectPlay：读取请求 Range，向 Provider 发起对应范围读取，正确转发 Content-Length/Content-Range/Accept-Ranges/Content-Type。
- 转码/HLS：将远程源 materialize 到缓存后传给 ffmpeg；确保路径带空格、中文时安全。
- 远程网络错误、过期 WebDAV 会话和客户端断开必须释放响应体与缓存临时句柄。
- 本地播放所有现有测试不变并继续通过。

### 5. 扩展后端 API

- 请求结构支持 `driver=webdav`、`root_path` 和 WebDAV 配置；本地创建接口保持兼容。
- 增加管理员认证保护的 `POST /api/v1/sources/test`（具体路径按现有路由风格确定），只做连接、认证和根目录列举，不写数据库。
- 创建/编辑前校验配置，保存后响应中的 password 必须脱敏/省略。
- 错误信息区分配置错误、认证失败、远程不可达、目录不可访问，但不泄漏凭据。
- 测试创建、编辑、测试连接、扫描和删除远程源；覆盖错误 JSON 和未知 driver。

### 6. 扩展前端存储页

- 先补组件测试：切换本地/WebDAV 时字段显示、必填校验、密码不回显、测试连接 loading/成功/失败、保存后刷新。
- WebDAV/OpenList 表单字段：显示名称、WebDAV URL、远程根目录、用户名、密码、TLS 校验开关。
- 说明 OpenList 地址通常为独立服务的 WebDAV endpoint；不在 CourseFin 页面收集四家网盘 OAuth。
- 卡片显示远程类型、连接/最近扫描错误；保留现有课程归属、扫描、导入流程。
- UI 错误文案避免直接显示服务端带认证信息的 URL。

### 7. 文档与部署样例

- 补充 OpenList 独立 Docker Compose 示例（与 CourseFin 分服务），WebDAV endpoint、账号、只读建议和网络连通性说明。
- 说明 OpenList 内挂载百度/阿里/夸克/115 的授权由 OpenList 管理，CourseFin 只连接 WebDAV。
- 说明首次远程扫描会完整下载媒体到临时缓存，涉及磁盘、时间和网盘流量；推荐只读账号/路径。
- 记录 OpenList AGPL 边界：独立服务通信，不把其代码合入 CourseFin。

### 8. 全量验证与交付

- `go test ./...`
- `pnpm --dir web test --run`（按项目实际脚本确认）
- `pnpm --dir web build`
- `make sync-web` 后再次运行后端测试/构建。
- Docker 构建或至少执行项目已有 compose/build 校验。
- 检查 `git diff`、敏感字段日志、未跟踪文件和分支状态。
- 完成后只汇报当前分支、测试证据和待用户确认的合并选项，不自行合并。

## 提交节奏

建议按以下小提交推进，每个提交都保持可测试：

1. WebDAV Provider + 单元测试。
2. 远程缓存与扫描探测适配 + 测试。
3. 播放/转码远程 Range 支持 + 测试。
4. 后端 API 与安全脱敏 + 测试。
5. 前端表单与交互测试。
6. 文档、compose 示例与最终验证。
