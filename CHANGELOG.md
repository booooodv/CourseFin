# Changelog

## v1.9.1 (2026-12-12)

- **AI 智能整理**　在导入和编辑课程时，即使模型迟迟没有响应，也能通过关闭、取消或 Esc 立即退出预览。已填写的内容会保留，旧请求不会覆盖新结果。
- **继续学习**　每门课程只显示最近观看的未完成课时。点击「×」可忽略该课程，观看进度仍会保留，再次观看后会重新显示。
- **首页标签**　默认显示 6 个标签，支持展开和收起。收起时仍能看到已选标签。
- **播放倍速**　可直接在播放器底栏调整倍速，切换课时后沿用上次选择。窄屏下优先保留倍速、字幕和全屏按钮。

## v1.9.0 (2026-12-06)

新增通过独立 OpenList WebDAV 服务接入第三方网盘的能力，第一阶段覆盖百度网盘、阿里云盘、夸克网盘和 115 网盘：

- 新增通用 WebDAV 存储源，支持 Basic Auth、中文及特殊字符路径、远程目录递归扫描和只读文件读取。
- 新增远程媒体缓存，扫描时可在本地缓存上执行 ffprobe、缩略图生成和后续转码，并按文件元数据增量失效。
- 存储与导入页面新增 WebDAV / OpenList 配置、连接测试和远程目录选择器。
- 新增远程源配置脱敏、路径安全校验、缓存大小校验、扫描取消及目录遍历边界保护。
- OpenList 作为独立服务运行，CourseFin 不内嵌其网盘驱动；暂不支持远程上传、删除和移动。

## v1.8.0 (2026-12-01)

为 CourseFin 补齐轻量级跨端 PWA 支持（桌面与移动端可安装独立应用、静态资源加速与主题匹配断网兜底），保持单二进制轻量部署并完全兼容视频流与热重启自更新：

- **Web App Manifest 与全套高清图标**：
  - 新增 `web/public/manifest.webmanifest`（`id` / `start_url` / `scope` 均为 `/web/`，`display: "standalone"`），以及基于品牌标志生成的 `192×192`、`512×512`、`512×512`（`maskable` 安全区满铺）与 `180×180`（`apple-touch-icon.png`）图标资产；
  - 不新增应用内安装按钮或横幅，由浏览器地址栏与系统菜单原生提供「安装 / 添加到主屏幕」入口。
- **零依赖构建期 Service Worker 与断网提示页**：
  - 新增轻量 Vite 构建插件与 SW 模板（`web/src/pwa/`），在构建期注入确定性版本号产出 `/web/sw.js` 并预缓存入口静态资产，激活时自动清理旧缓存；
  - 页面导航采用 `NetworkFirst`（不缓存 `index.html`，确保服务端自更新重启后立即加载新版），断网或服务端不可达时回退至零外部依赖且匹配深浅主题的 `/web/offline.html`（支持「重新连接」与恢复联网自动刷新）；
  - 严格放行 `/api/v1/*`、`/Videos/*`、`/Items/*`、`/System/*`、`/emby/*`、`/health`、非同源、非 `GET` 及 `Range` 流媒体请求；非 HTTPS/`localhost` 环境静默跳过注册，不影响局域网纯 HTTP 访问。
- **动态主题栏颜色、安全区适配与 Go 服务端响应头**：
  - 随「浅色 / 深色 / 跟随系统」三态实时同步 `<meta name="theme-color">`（`#F4F6FB` / `#0F1117`），并为顶栏、抽屉、主内容区及登录页适配 `viewport-fit=cover` 与 `env(safe-area-inset-*)`；
  - Go 服务端为 `/web/sw.js`、`manifest.webmanifest`、`offline.html`、`assets/*` 与图标设置精确 MIME 与缓存头，并在根路径提供 `/apple-touch-icon.png` 与 `/apple-touch-icon-precomposed.png`。

## v1.7.2 (2026-11-30)

修复 v1.7.1 日常使用中暴露的 4 个体验缺陷，覆盖批量转写取消、内嵌字幕识别、缺失媒体清理与播放器字幕菜单：

- **批量转写/总结：取消不再误报失败，失败横幅关闭后刷新不再重现**：
  - 批量执行期间通过单课入口取消时不再计入批次 `失败` 统计、不追加「任务已取消」错误明细，改按 `跳过` 处理；
  - 新增 `POST /api/v1/courses/{id}/summaries/dismiss` 与 `POST /api/v1/courses/{id}/transcripts/dismiss`，用于清除已结束（含已取消）的批次快照；前端横幅点击 `×` 时调用对应接口，刷新页面后不再重新弹出。
- **内嵌字幕全链路识别（扫描 / 导入预览 / AI 整理）**：
  - 统一读取 `media_files.streams_json` 中的内嵌文本字幕（`embedded_subtitle`），与播放、转写管线使用同一套判定，纯内嵌字幕目录在扫描报告中不再显示「字幕：0」；
  - 导入预览返回课时字幕来源，导入弹窗为课时显示外挂/内嵌字幕徽章；导入前 AI 整理与课程编辑 AI 整理也能读到内嵌字幕文本作为 `SubtitleExcerpt`。
- **清理未入课的缺失媒体记录**：
  - 新增 `DELETE /api/v1/sources/{id}/missing-files`（按来源批量）与 `DELETE /api/v1/media-files/{id}`（单条），仅删除未关联课程的缺失索引，已入课记录受 `NOT EXISTS` 条件与外键双重保护；
  - 「存储与导入」页的缺失文件列表新增一键清理与单条删除入口。
- **播放器字幕下拉不再被提示遮挡**：移除字幕按钮的 Artplayer tooltip，并用 CSS 兜底屏蔽该控件的 hint 伪元素，展开的字幕选项不再被首项上方的提示条盖住。

## v1.7.1 (2026-11-27)

优化批量转写/总结运行中与取消时的进度反馈，缩短默认音频切片并放宽 ASR 超时以适配本地/CPU 自建语音转文字服务：

- **ASR 切片时长与单次请求超时调优及热配置**：
  - 将默认音频切片时长由 `1200s`（20 分钟）缩短为 `300s`（5 分钟，`DefaultAudioSegmentSeconds = 300`，支持 `60~1200` 秒），将默认单次 ASR HTTP 超时由 `300s` 放宽至 `900s`（15 分钟，`DefaultASRTimeoutSeconds = 900`，支持 `30~3600` 秒），避免自建慢速 Whisper 单片超时引发队列雪崩，并细化长视频分片断点续转粒度；
  - 在 `GET / PUT /api/v1/settings` 与系统设置页「语音转文字接口」开放 **ASR 单段切片时长（秒）** 与 **ASR 单次请求超时（秒）** 配置及快捷档位按钮，保存后对后续任务即时生效，无需重启服务。
- **批量进度拆显成功/失败、透传阶段文案与取消保留提示**：
  - 为 `CourseBatchStatus` 新增 `current_message` 字段，实时向前端透传音频提取、分片复用（`复用已转写分片（1/N）...`）及 `正在取消...` 等细粒度状态；
  - 升级 `BatchSummaryBanner` 运行中进度条，实时拆显 `成功 / 跳过 / 失败` 计数及最近一条失败原因，避免失败课时混在总进度中造成误判；
  - 手动取消批量转写或批量总结时不再静默消失：无失败取消弹出已保存节数/分片断点保留提示（`formatBatchCancelNotice`），存在失败时弹出汇总错误提示并保留错误明细面板。

## v1.7.0 (2026-11-26)

将「批量语音转文字（ASR）」与「批量生成 AI 总结（LLM）」彻底解耦，支持两步独立计算、独立进度展示、长视频分片级断点续转与按章节发起批量任务：

- **长视频分片级断点续转（SQLite 持久化）**：
  - 新增数据库迁移 `005_transcript_checkpoints.sql`（创建 `media_transcript_chunks` 表并外键级联绑定 `media_files`）及 `internal/summary/checkpoints.go`；
  - 每个 20 分钟音频分片转写完成（含纯静音分片）后立即落库，并基于磁盘 `os.Stat` 文件大小、修改时间指纹及切片参数校验有效性；任务取消、异常中断或服务重启后再转时自动跳过已完成分片，全部分片完成后单事务合并写入 `media_transcripts` 并清理临时分片记录，避免重复消耗 ASR 额度。
- **双独立串行 Worker 与零死锁跨队列碰撞保护**：
  - 重构 `internal/summary/service.go`，将原单并发队列拆分为独立的 **ASR Worker**（`transcribeWorker`）与 **LLM Worker**（`summaryWorker`），双方独立排队、互不阻塞——正在批量转写后续课时时，已转写或已有字幕的课时可同时并行生成 AI 总结；
  - 新增基于 `sync.Cond` 的同 `lesson_id` 跨队列碰撞等待门控，确保单课不会同时被两路 Worker 修改，并在取消或停机时立即唤醒退出；单课「重新转写并总结」（`force_retranscribe`）采用两阶段无缝接力（ASR 完成后交棒 LLM，并在存在物理字幕时优先消费刚产出的最新 ASR 转写稿）；同一课时重复触发同类任务返回 HTTP `409`（`lesson_job_conflict`）。
- **两步分离状态统计与按章节批量 API**：
  - 新增受鉴权接口 `POST /api/v1/lessons/{id}/transcript/generate`、`POST /api/v1/lessons/{id}/transcript/cancel`、`POST /api/v1/courses/{id}/transcripts/generate`（支持 `scope: "missing_only" | "all"` 与可选 `chapter_id`）及 `POST /api/v1/courses/{id}/transcripts/cancel`；
  - 升级 `POST /api/v1/courses/{id}/summaries/generate` 支持可选 `chapter_id` 且严格仅对已有文字来源（外挂字幕 / 内嵌字幕 / AI 转写稿）的课时执行总结，绝不隐式触发 ASR；
  - 升级 `GET /api/v1/courses/{id}/summaries/status` 返回纯 SQL 计算的课程/课时级两步状态（`lessons`、`counts`、`transcript_lesson_ids`、`ai_subtitle_updated_at`、`transcribe_batch`、`summary_batch`），并保留旧顶层字段向后兼容。
- **Web 端两步分离面板、目录双微标与章节微触发器**：
  - 播放页「课程目录」顶部新增「批量转写」与「批量总结」两路独立状态统计、独立续跑/补齐按钮与双进度横幅（已部分完成的课程自动显示「继续转写」/「继续总结」），无可用文字来源时禁用批量总结并提示先执行语音转文字；各章节标题行新增「转写本章」「总结本章」快捷按钮，课时行分别展示「转写」与「总结」独立状态微标（含分片续转进度提示）；
  - 播放页「AI 总结」Tab 新增「仅语音转文字」与「仅重新转写」操作，支持未配置 LLM 但已配置 ASR 的纯转写场景，转写完成后自动原地刷新播放器 AI 字幕轨而不中断播放。

## v1.6.1 (2026-11-26)

进一步修复多模态生图模型将课程封面 Prompt 误判为“参考图编辑”导致 HTTP 400 的问题：

- **单段式纯自然画面 Prompt 重构**：将 `internal/cover/styles.go` 中全部 6 套风格模板改写为紧凑的单段自然英文画面描述，移除分段设计规范清单头、项目符号以及原始课程简介/章节标题转储，避免 `gpt-image-2.6` 等多模态模型误判为参考图修改单；同步简化 `TestConnection` 测试提示词。
- **参考图拒答自动极简兜底重试**：在 `internal/cover/service.go` 为单课生成与批量生成抽取共享 `generateCourseImage` 路径，遇到 `reference image`、`/images/edits`、`可供编辑` 等参考图拒答 400 时自动剥离课程主题词/标签/补充词并以 `BuildMinimalPrompt` 重试 1 次，并记录实际生效的 Prompt。

## v1.6.0 (2026-11-26)

新增「每门课程多关联封面与历史画廊」功能，并修复 AI 封面生图 Prompt 误判与超时重试问题：

- **课程多关联封面与历史画廊**：
  - 新增数据库迁移 `004_course_covers.sql`（创建 `course_covers` 表并将既有的 `courses.cover_path` 自动回填为 `legacy` 记录）与 `internal/catalog/covers.go`，AI 单课生成、AI 批量生成、本地上传、课时帧选取与目录导入均以唯一文件 `{courseID}_cover_{coverID}{ext}` 追加保存并自动设为当前封面（同步更新 `courses.cover_path` 与 `updated_at`，保持首页、详情页与 Jellyfin `ImageTags` 完全兼容）；删课及强制删库自动级联清理全部关联封面文件，删除当前封面自动回退至次新历史封面（删空后回退首节视频缩略图）；
  - 新增受鉴权接口 `GET /api/v1/courses/{id}/covers`、`GET /api/v1/courses/{id}/covers/{coverId}/image`（复用 `internal/media.ServeCoverFile` 缩放缓存与 ETag）、`POST /api/v1/courses/{id}/covers/{coverId}/activate` 与 `DELETE /api/v1/courses/{id}/covers/{coverId}`；`POST /api/v1/courses/{id}/cover/generate` 改为直接落盘入库并设为当前封面，返回 `{ cover, course }`，移除临时预览缓存与 `/cover/previews/{previewId}`、`/courses/{id}/cover/apply` 接口；
  - 前端新增通用组件 `CourseCoverGallery`，在课程编辑页封面区与 `AICoverModal` 同步展示全部关联封面，支持点击一键切回、AI Prompt 展开查看及内联二次确认删除，同时所有封面变更保留未保存的课程元数据草稿；`BatchCoverModal` 同步更新为非覆盖保留说明。
- **AI 封面生图误判修复与超时重试优化**：
  - 重构 `internal/cover/styles.go` 的模板字段拆解与 `BuildPrompt` 动态拼装逻辑，消除 `preserve`、`omit`、`on the image` 等编辑/参考图触发词，仅在存在角标或副标题时输出对应样式说明与文案条目，避免多模态生图上游误判为图像编辑任务返回 HTTP 400；
  - 在 `internal/ai/image.go` 新增 `isLikelySizeError`，仅对尺寸/分辨率相关的 HTTP 400/422 执行候选尺寸回退（参考图或内容拒答错误立即透传）；统一 `TestConnection` 与正式生图的默认尺寸策略；将 `defaultImageHTTPTimeout` 与 `defaultCoverHTTP` 统一提升至 `240s`，并在请求异常中附带耗时、`model` 与 `size` 诊断上下文。

## v1.5.0 (2026-11-26)

新增 AI 课程封面生成功能，内置统一风格模板与样图预览，支持单课预览应用与首页批量补齐：

- **多协议 AI 生图客户端与安全配置**：
  - 新增 `internal/ai/image.go`（`HTTPImageGenerator`），支持 **OpenAI 标准生图**（`/images/generations`，兼容 `b64_json` 与安全限流 `url` 下载及尺寸自动回退）、**OpenAI 对话出图**（`/chat/completions`，兼容 `message.images`、`image_url` 与 Markdown/DataURI）及 **Google Gemini 原生接口**（`:generateContent`，通过 `x-goog-api-key` 请求头鉴权与参数自动降级），并强制执行 MIME 魔数与 `image.DecodeConfig` 完整性校验（上限 20 MiB）；
  - 系统设置页新增「AI 封面生图接口」配置区块（生图协议、模型、Base URL、脱敏 API Key 与清除开关、默认尺寸快捷预设、全局默认风格及不写盘「测试生图接口」按钮），严格执行跨域名与 Gemini 密钥防泄露规则（仅在 OpenAI 兼容协议且留空独立地址时复用主 `ai_api_key`）。
- **6 套统一视觉风格模板与悬停/触摸样图预览**：
  - 新增 `internal/cover`（`styles.go`、`config.go`、`service.go`），内置 **现代书封**（`editorial_modern`，默认）、**暗夜科技**（`dark_tech`）、**柔和 3D 黏土**（`clay_3d`）、**温暖扁平插画**（`warm_illustration`）、**极简蓝图**（`blueprint_grid`）、**质感影院**（`cinematic_studio`）6 套锁定双栏构图与配色的模板，并将对应 3:2 参考样图打包至 `web/public/cover-styles/` 与内嵌 `webdist`；
  - 新增共享风格选择器组件 `CoverStylePicker`，支持鼠标悬停、键盘聚焦及触屏/点击预览图标弹出 Portal 高清样图浮层与适用课程说明。
- **单课生成预览确认与首页批量补齐封面**：
  - 课程编辑页封面面板新增 **「AI 生成封面」** 弹窗（`AICoverModal`），支持自定义封面主标题、副标题/讲师、节数角标开关与画面补充词；生成结果先缓存于 `{dataDir}/cache/cover_previews/`（30 分钟/50 条上限自动清理）并与原封面双栏对比，确认应用后原子写入 `{dataDir}/covers/` 并即时同步 Web 与 Jellyfin 客户端（绝不写入只读 `/media` 目录）；
  - 首页新增 **「AI 批量封面」** 弹窗（`BatchCoverModal`）与受鉴权 REST 接口（`/api/v1/settings/ai/image/test`、`/api/v1/cover/styles`、`/api/v1/cover/previews/{previewId}`、`/api/v1/courses/{id}/cover/{generate,apply}`、`/api/v1/courses/covers/batch/{status,generate,cancel}`），支持按「全部课程」或「当前媒体库」执行「仅补齐缺失封面」或「覆盖全部课程」，后台单并发队列实时轮询并逐张刷新卡片，支持单课失败容错与随时取消。

## v1.4.0 (2026-11-25)

新增每课 AI 总结、无字幕语音转文字（ASR）与 AI 转写字幕托管、以及整门课批量总结队列：

- **每课结构化 AI 总结与一键导入笔记**：
  - 新增数据库迁移 `003_lesson_ai_summary.sql`（`media_transcripts`、`lesson_summaries`，支持级联删除）及 `{dataDir}/cache/asr` 临时切片目录；
  - 每节课 AI 总结分为 **AI 总结视频大纲**（核心一句话概览 + 结构化大纲要点与跳转时间）和 **AI 总结视频内容（按时间顺序）**（带起止时间戳区间、段落概括与核心知识点列表），常规课时单次生成，超长课程（> 24,000 字）自动按时间分块 Map-Reduce 提炼并汇总，避免截断丢失后半段内容；
  - 支持一键复制单课干净的 Markdown（含课程/章节元信息、视频大纲与 `[MM:SS - MM:SS]` 时间线要点），直接粘贴至 Obsidian / Notion 等笔记工具，并支持无时间戳文稿的整洁降级排版。
- **无字幕视频全链路闭环（OpenAI 兼容 ASR + AI 字幕复用）**：
  - 文本获取按优先级自动流转：外挂字幕 → 内嵌文本字幕 → 已缓存转写稿 → FFmpeg 抽取 16kHz 单声道 MP3 自动分片（20 分钟/片）调用 OpenAI 兼容 `/audio/transcriptions` 接口（自动兼容 `verbose_json → srt → json` 格式降级与精确偏移合并）；未配置 ASR 时支持直接在播放页手动粘贴文稿/字幕生成总结；
  - ASR 转写出的标准 WebVTT 持久化于 SQLite `media_transcripts`（绝不写入只读挂载的 `/media` 目录，也不受定时扫描影响），通过 `media.Service` 自动暴露为 **「AI 转写字幕」** 轨道——Web 端 Artplayer 与 Infuse / VidHub / SenPlayer 等 Jellyfin 客户端均可直接开启，且重新生成总结时直接复用、免重复转写；
  - 系统设置页新增独立的语音转文字（ASR）配置区块（模型、Base URL、API Key、语言提示与 0.5s 静音 WAV 连通性测试），严格隔离跨域名密钥（填写独立 ASR 地址且留空 Key 时绝不透传主 AI API Key，兼顾云端服务与免密本地 Whisper 容器）。
- **单课异步任务、整门课批量队列与播放页双 Tab 交互**：
  - 新增独立后台服务 `internal/summary` 及受鉴权 REST 接口（`/api/v1/settings/ai/asr/test`、`/api/v1/lessons/{id}/summary*`、`/api/v1/courses/{id}/summaries/*`），串行单并发 worker 支持单课插队优先、阶段级进度轮询、随时取消、单课失败容错隔离、重生成失败保留旧总结与优雅停机；
  - `VideoPlayer` 暴露 `seekTo` 句柄（兼容 `loadedmetadata` 前提前跳转不被自动续播覆盖）并支持不中断播放、不重建 Artplayer 的原地字幕轨刷新；
  - 课程播放页右侧栏升级为 **「课程目录 / AI 总结」** 双 Tab：目录展示已总结微标与整门课批量生成/失败明细横幅，AI 总结栏支持点击时间戳精准跳转播放、随当前播放进度实时高亮对应段落，切回目录或收起侧栏不中断进行中的 ASR 轮询与字幕注入。

## v1.3.0 (2026-11-25)

播放器体验、字幕系统、导入 AI 整理与课程管理交互全面升级：

- **Artplayer 嵌入式 Web 播放器与三层按需转码播放**：
  - 嵌入 `Artplayer` + `hls.js` 替换原生 `<video>` 控件，提供中文界面、网页全屏、画中画、截图、倍速记忆、字幕偏移/字号调节与迷你进度条，并采用 XSS 安全的字幕渲染避免编程课程尖括号泛型被误解析；
  - 后端播放协商升级为四档决策（浏览器直放含保守 HEVC 探测 → H.264 零转码 HLS → 按需 FFmpeg `libx264` / `yuv420p` 偶数分辨率补齐 HLS 转码 → 无 FFmpeg 时的原生客户端推荐），彻底解决 HEVC MKV、10-bit/4:4:4 录屏、奇数分辨率及老编码视频无法在浏览器直接播放的问题，并在直放解码失败时自动单次降级至兼容转码模式。
- **字幕自动匹配、多编码转码、存量重匹配与手动绑定**：
  - 新增数据库迁移 `002_subtitle_manual_bind.sql`，升级字幕匹配器支持 Unicode NFC 规范化（兼容 macOS NFD 路径）、字幕子目录与唯一兄弟目录匹配、宽松分隔符、清晰度标签剥离以及严格 ISO 639 语言白名单；服务启动自动重匹配历史未关联字幕；
  - 新增 UTF-8 BOM / UTF-16 LE/BE / GB18030(GBK) 字幕编码自动解码（兼顾截断边界防乱码），统一覆盖 WebVTT 播放与 AI 字幕摘录；
  - 播放器自动选择首选字幕轨道并持久化偏好（`coursefin_subtitle_pref`）；新增 `GET /api/v1/sources/{id}/subtitles` 与 `PUT /api/v1/subtitles/{id}/bind`，支持在课程编辑页随时查看、搜索并手动绑定或解绑课时字幕（扫描不会覆盖手动决策）。
- **导入弹窗 AI 智能整理**：新增 `POST /api/v1/import/ai/organize` 预览接口，在「导入为课程」弹窗内即可一键调用 AI 整理标题、简介、标签与章节课时结构，支持分项勾选对比应用与「恢复初始识别」，且按 `media_file_id` 准确保留重组后的课时时长。
- **存储与导入页课程归属标识**：后端聚合去重的已入课/未入课计数与关联课程引用，前端存储源卡片展示「全部已入课 / 未入课 N 个」及扫描字幕匹配统计，子目录与文件列表展示所属课程快捷链接、支持「全部 / 未入课 / 已入课」筛选并在导入后自动刷新。
- **课程目录环形进度条与品牌视觉升级**：播放页右侧课程目录改用 18×18 SVG 顺时针环形进度条（随播放实时推进，当前课时环内带 `▶`，已完成显示绿色 `✓`）；同步上线全新的 CourseFin 品牌 Logo 组件（`CourseFinLogo`）及 `/favicon.svg` / `/favicon.ico` 图标服务。

## v1.2.0 (2026-11-24)

Web 端全站 UI 大改版（左侧栏主架构与明/暗双主题）：

- **明/暗双主题设计系统与零闪烁引擎**：基于 Tailwind v4 `@theme inline` 与语义化 CSS 变量建立完整的浅色（Citonema 风格冰灰白画布 + 纯白大圆角悬浮卡片 + 清透天蓝强调色）与深色（哑光炭灰画布 + 抬升石墨卡片）双主题体系，支持「浅色 / 深色 / 跟随系统」三态切换与本地持久化，并在 `web/index.html` 内联首屏防闪烁脚本；全站统一 WCAG AA 可读对比度与可组合阴影/高亮环体系。
- **单层可折叠左侧栏主骨架与跨页媒体库同步**：重构 `Layout` 为桌面可展开（`260px`）/ 可折叠（`76px` 图标条）左侧主导航栏与移动端顶部栏 + 侧滑抽屉，通过持久化嵌套路由与 `LibraryContext` 将「我的媒体库」（含课程计数、新建、重命名、删除）接入全站左侧栏并同步 URL `/?library=<id>`；进入 `/courses/:courseId` 播放页时左侧栏临时剧场折叠以保障笔记本观影宽度；完整融入 v1.1.0 自更新提醒胶囊与移动端红点。
- **全站 6 大页面、自更新模块与弹窗全面焕新**：
  - 首页升级为时间问候顶栏 + Citonema 风格「继续学习」大焦点卡（支持多节进行中课时无截断快速切换）+ 单媒体库作用域隔离的标签与客户端排序 + 内嵌圆角海报网格；
  - 播放详情页重构为剧场优先布局（首屏突出 16:9 播放器与右侧吸顶目录，课程概览下沉至播放器下方），同步适配双主题播放控制条与编码回退提示卡；
  - 课程编辑页新增吸顶工作台顶栏与双区卡片编排；存储与导入页、系统设置页（含 `SystemUpdateSection` 与确认弹窗）、登录/初始化页（支持登录前切换明暗主题）以及全部弹窗、Tooltip（新增右侧定位与点击收起）与 Toast 均完成双主题统一改造。

## v1.1.0 (2026-11-24)

内置自更新模块与自动化多架构发版：

- **自动版本检测与安全自更新**：新增零外部依赖的 `internal/updater` 模块，支持启动延迟检查与定时检查 GitHub Releases（默认每 6 小时，支持 `ETag` 节流、忽略预发布版本及可选下载加速代理前缀并严格隔离 `COURSEFIN_GITHUB_TOKEN`）；下载阶段强制执行 `checksums.txt` `SHA-256` 常量时间校验、安全 `tar.gz` 解包与目标目录 `--version` 预检，通过 `.bak` 原子备份与 Unix `syscall.Exec` 原地热重启完成升级。
- **Docker 持久更新与防变砖回滚**：新增版本感知启动脚本 `scripts/docker-entrypoint.sh`，在镜像内 `/usr/local/bin/coursefin` 与持久卷 `/data/updates/bin/coursefin` 间按语义版本号择新以 PID 1 运行（无需挂载 `docker.sock`），并配合 `.pending_update` 启动确认标记在启动崩溃时自动回滚至 `.bak` 或镜像内置版本；`Dockerfile` 与 `docker-compose.yml` 同步注入构建版本号。
- **管理 API、健康元数据与 Web 更新中心**：新增管理员鉴权接口 `GET /api/v1/system/update`、`PUT /api/v1/system/update/config`、`POST /api/v1/system/update/check`、`POST /api/v1/system/update/apply`，扩展 `GET /health` 返回 `version` 与 `boot_id`；Web 端顶栏新增非侵入式新版本提示胶囊与移动端红点，设置页新增「系统版本与更新」卡片（纯文本安全渲染 Release Notes、二次确认弹窗、实时进度条、断连后 `/health` 轮询等待重载、自动回滚识别及更新偏好配置）。
- **自动化多架构发布流水线**：新增 `.github/workflows/release.yml`，推送 `v*` 标签即可自动构建内嵌前端并交叉编译 `linux/amd64`、`linux/arm64`、`darwin/amd64`、`darwin/arm64` 压缩包与 `checksums.txt` 发布至 GitHub Releases（自动为预发布标签设置 `prerelease: true`）。

## v1.0.1 (2026-11-24)

Web 管理端易用性与交互优化：

- **本地目录可视化选择**：新增受管理员认证保护的服务端目录浏览接口 `GET /api/v1/fs/dirs`，在「存储与导入」页面增加「浏览目录」弹窗，支持快捷入口（`/media` / 主目录 / 根目录）、逐级浏览、面包屑导航、显示隐藏目录、关键词筛选、无效路径自动回退以及存储源名称自动填充。
- **全站按钮提示引导与操作反馈**：新增 Portal 定位悬停提示（Tooltip，支持自动防边缘裁切与自适应换行）及全局浮动 Toast 气泡反馈，覆盖首页、存储导入、课程播放/编辑与设置页核心操作按钮；修复非 HTTPS 局域网环境下复制失败无提示的问题，新增 HTTP 降级复制方案与 Jellyfin 用户名一键复制按钮。
- **媒体库删除与重命名**：扩展 `DELETE /api/v1/libraries/{id}` 支持 `?move_to_library_id=` 事务迁移课程及 `?force=true` 连带清理课程目录记录（仅删数据库与受管封面，绝不改动本地媒体文件）；首页媒体库标签栏新增内联重命名与删除确认弹窗。

## v1.0.0 (2026-11-24)

首个正式发布版本：

- **基础与认证**：单管理员极简账号体系、SQLite（WAL + 外键）嵌入式迁移、32 位无连字符标准 Jellyfin UUID、多设备会话管理及 4 种 Jellyfin 鉴权方式兼容。
- **存储与扫描**：可插拔 `StorageProvider` 抽象（预留 302 `DirectURL` 钩子）、防路径穿越与软链逃逸的 `LocalFS` 驱动、增量 `ffprobe` 元数据探测、自动缩略图提取、外挂字幕语言匹配、断挂载无损 `missing`/`active` 恢复。
- **课程目录与导入**：物理文件与逻辑课程完全解耦，支持媒体库 / 课程 / 章节 / 课时 / 标签自由编排、中英文及小数自然排序、目录一键预览导入、幂等增量检查新文件、统一 Jellyfin Tick 观看进度与自动完播。
- **流媒体引擎**：DirectPlay HTTP Range（`206` / `HEAD` / `ETag`）与 302 钩子、按需 `-ss` 秒级跳转 VOD HLS 转封装（`-c:v copy` 与音频按需转 AAC）、外挂/内嵌字幕提取与 `.srt`→`WEBVTT` 转换、SHA-256 缓存图片缩放。
- **Jellyfin 兼容层**：根路径 `/` 与 `/emby` 大小写无关兼容、`CollectionFolder → Series → Season → Episode` 映射、`Tags`/`Genres`/`GenreIds`/`TagIds` 筛选、`DeviceProfile` 协商、`/socket` WebSocket KeepAlive、`/DisplayPreferences`、`/Items/Counts`、`Resume`、`NextUp`、`Latest` 及播放进度双向同步。
- **AI 课程元数据整理**：OpenAI 兼容 `/chat/completions` 客户端与连接测试、严格 `lesson_id` 一一对应校验、字幕预算可控（支持设 `0` 完全关闭字幕发送）、前端勾选预览确认后事务性应用。
- **Web 端与 Docker 部署**：React 19 + TypeScript + Tailwind 内嵌 SPA（首页、内置 HTML5/`hls.js` 播放器、拖拽式课程编辑器、存储导入页、设置页）、多阶段 `Dockerfile`、`docker-compose.yml` 与端到端联调测试。
