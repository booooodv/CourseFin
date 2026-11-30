# CourseFin v1.7.1 日常使用 4 项体验缺陷修复设计文档

- **Date:** 2026-11-30
- **Status:** Ready for user approval (builder check completed)
- **Repository:** `CourseFin`
- **Scope Size:** 中型修复批次（4 个独立且边界清晰的端到端缺陷，跨 Go 后端与 React/TypeScript 前端）

---

## 1. Intent & Why (Root Cause Investigation)

在 `v1.7.1` 日常使用中积累了 4 个直接影响转写、导入整理与观影体验的缺陷。经逐项排查源码，已定位全部根因：

1. **【Bug 1】取消批量转写后错误提示关掉再刷新又出现**
   - **刷新重现的是红色失败横幅 `BatchSummaryBanner`**（位于右侧目录顶部及「AI 总结」面板顶部），而非 Toast（Toast 仅在 `wasRunning && !nowRunning` 状态跃迁时弹出，刷新时不会重弹）。
   - **数据来源是后端内存态 `s.courseTranscribeBatches[courseID]` / `s.courseSummaryBatches[courseID]`**（`CourseBatchStatus`），而非 `computeCourseLessonsPipelineStatus`（该函数不携带任何错误信息）。
   - 前端 `CourseDetailPage.tsx` 点击横幅 `×` 关闭时仅修改了 React 本地 `useState`（`setTranscribeBatchResultDismissed(true)`），既未通知后端清除也未持久化；刷新页面后 `GET /api/v1/courses/{id}/summaries/status` 将后端内存中含 `failed > 0 / errors` 的已结束批次原样返回，红色横幅再次弹出。
   - **取消误计入失败缺陷**：在批量转写/批量总结执行期间，若通过单课取消（`cancelLessonJob`）中止当前课时，`batch.cancelRequested` 未被置位，导致 `executeTranscribeBatchItem` / `executeSummaryBatchItem`（`internal/summary/service.go`）将 `context.Canceled` 计入 `batch.status.Failed++` 并追加 `BatchLessonError{ErrorCode: "cancelled", Error: "任务已取消"}`，把手动取消误标为失败。

2. **【Bug 2】导入时识别不到内嵌字幕**
   - 扫描阶段 `ffprobe` 已将内嵌字幕流元数据完整写入 `media_files.streams_json`，且播放/课时总结管线已通过 `internal/media/subtitle.go`（`parseEmbeddedStreams` / `BuildStreamDescriptors` / `ExtractBestSubtitleVTT`）正确识别为 `embedded_subtitle`。
   - 但**导入全链路三处均未消费 `streams_json` 中的内嵌文本字幕**：
     1. 扫描报告（`internal/scanner/scanner.go` + `web/src/pages/StoragePage.tsx`）仅统计外部 `subtitle_files`，纯内嵌字幕目录扫描后显示 `字幕：0（已匹配 0）`；
     2. 导入预览（`internal/catalog/importer.go` 的 `PreviewDirectoryImport` + `web/src/components/ImportCourseModal.tsx`）未解析也未返回任何字幕信息，导入弹窗无法展示「找到内嵌字幕」；
     3. 导入前 AI 整理与课程编辑 AI 整理（`internal/api/handlers_ai.go` 的 `loadMediaAndSubtitlesByIDs` / `readSubtitleExcerpt`）仅查询外部 `subtitle_files` 表，完全忽略内嵌文本字幕轨，导致传给 AI 的 `SubtitleExcerpt` 为空。

3. **【Bug 3】导入页面的缺失课程清不掉**
   - 在「存储与导入」页面（`/storage`，`web/src/pages/StoragePage.tsx`），磁盘已移除的索引文件会保留为 `status = 'missing'`，并在「媒体文件」列表区展示 `{missingCount} 个文件缺失` 徽章以及每条记录的 `未入课 / 已入课` + `缺失` 徽章，但**没有任何一键清理或单条移除入口**。
   - 数据库 `lessons.media_file_id` 已定义 `REFERENCES media_files(id) ON DELETE RESTRICT`，`media_transcripts` 与 `media_transcript_chunks` 为 `ON DELETE CASCADE`，`subtitle_files.media_file_id` 为 `ON DELETE SET NULL`。因此清理「未入课且状态为 `missing`」的索引记录天然安全，绝不会影响任何已入课课程，也不会触碰磁盘文件。

4. **【Bug 4】字幕下拉第一项被「切换字幕」提示挡住**
   - Artplayer `5.4.0` 中，`.art-control-selector:hover .art-selector-list` 在悬停时即刻弹出菜单且**未设置 `z-index`**，而带 `tooltip` 属性的控件会被挂上 `hint--rounded hint--top` 类，其 `:before` / `:after` 伪元素以 `z-index: 1000001 / 1000000` 定位在按钮上方 `bottom: 100%`。
   - `web/src/components/VideoPlayer.tsx` 为 `coursefin-subtitle` 同时配置了 `tooltip: '切换字幕'` 与 `selector`，导致悬停/点击展开字幕列表时黑色提示气泡直接压在列表选项上。

---

## 2. Goals, Non-Goals, and Anti-Goals

### Goals
1. **Bug 1**：确保手动取消（含整批取消与批量运行中的单课取消）绝不被计为失败；若批次取消前已有真实失败（如 ASR 超时），仍保留明细供排查；用户点击红色失败横幅 `×` 时通过后端接口清除已完成/已取消批次的内存快照，刷新页面或多标签页不再重现。
2. **Bug 2**：在 `internal/media` 沉淀唯一的内嵌文本字幕解析真源，全链路接入「存储扫描报告 → 导入预览弹窗（汇总 + 课时行徽章，明确展示『找到内嵌字幕』）→ 导入与编辑 AI 智能整理（提取内嵌文本字幕摘录）」。
3. **Bug 3**：在「存储与导入」页（`/storage`）提供「清理未入课缺失记录」一键按钮与单条未入课缺失记录删除按钮，后端严格只删 `status = 'missing'` 且未被 `lessons` 引用的索引记录，完全不影响已入课课程与磁盘文件。
4. **Bug 4**：彻底消除 Artplayer 字幕下拉列表与「切换字幕」tooltip 的叠层遮挡，展开时首项及全部选项完整可见可点击。
5. 每个 bug 均按 TDD 补齐后端（`go test`）和前端（`vitest`）自动化测试，并在最终跑通全量测试与前端构建同步。

### Non-Goals
- **不新增数据库迁移（Schema Migration）**：现有 `media_files`、`subtitle_files`、`lessons` 表结构及外键约束已完全满足需求。
- **不引入新的第三方 Go 或 npm 依赖**。
- **不在「存储与导入」页直接删除已入课的缺失课时**（已入课缺失课时仍由课程编辑页管理）。
- **不对图形字幕（PGS / VOBSUB / DVB 等位图字幕）做 OCR 或文本提取**，沿用 `isBitmapSubtitleCodec` 过滤规则。
- **本次不发版、不改版本号、不打 Tag**。

### Anti-Goals
- **绝不删除或修改用户媒体磁盘上的任何文件**（保持 `:ro` 只读挂载安全；清理缩略图仅限应用自有 `data/thumbs/` 缓存目录）。
- **绝不删除仍被 `lessons` 引用的 `media_files` 记录**（业务校验 + SQL `NOT EXISTS` 条件 + 外键 `ON DELETE RESTRICT` 三重防线）。
- **绝不允许 dismiss 正在运行（`running: true`）的批量任务**。
- **绝不破坏现有 API 响应与测试契约**（全部字段增量兼容，保留 `StorageAssignment.test.tsx` 的既有扫描报告文案匹配）。
- **绝不在前端引入违反 `LEGACY_CLASS_REGEX` 的旧色板类名**（仅使用 `web/src/index.css` 语义化 Token）。

---

## 3. Constraints

- **Go 包依赖边界**：`internal/media` 仅依赖 `internal/storage`（不依赖 `catalog`、`scanner`、`summary`），因此 `internal/catalog`、`internal/scanner`、`internal/summary`、`internal/api` 均可安全导入 `internal/media`，无循环依赖。
- **双主题与样式约束**：新增 UI 严格使用 `web/src/index.css` 语义化颜色变量（`bg-status-success-soft`, `text-status-success-ink`, `bg-status-danger-soft`, `text-status-danger-ink`, `bg-accent-soft`, `text-accent-ink` 等）。
- **Artplayer 样式注入顺序**：Artplayer `5.4.0` 在运行时动态向 `<head>` 注入样式表，因此在 `web/src/index.css` 中覆盖 `.art-control-selector` tooltip 伪元素时需使用高优先级规则与 `!important` 确保生效。
- **静态资源同步**：前端变更完成后必须执行 `make sync-web` 同步至 `internal/server/webdist/`，再执行全量 `make test`。

---

## 4. Approaches Considered & Decisions

| Bug | 备选方案 | 权衡对比 | 决策 |
|---|---|---|---|
| **Bug 1 批量取消与关闭横幅持久化** | **A. 手动取消不计失败，保留取消前真实失败明细，点 `×` 调后端清除快照** vs. B. 只要手动取消即清空全部失败明细 vs. C. 仅前端 `localStorage` 记录关闭 | A 既修正误计、又诚实保留取消前真实超时原因供排查，后端清除后跨刷新/跨设备一致；B 会吞掉真实超时原因；C 换端会复现且后端残留旧态。 | **方案 A（用户已选）** |
| **Bug 2 导入内嵌字幕覆盖范围** | **A. 全链路统一（扫描报告 + 导入预览汇总与课时徽章 + 导入/编辑 AI 读取内嵌字幕）** vs. B. 仅导入弹窗 + AI 整理 vs. C. 仅导入顶部汇总 + AI 整理 | A 从扫描、导入预览到 AI 整理口径完全一致，纯内嵌字幕目录不再出现 `字幕：0` 误导；B/C 会留下扫描或单节识别盲区。 | **方案 A（用户已选）** |
| **Bug 3 缺失项清理入口位置** | **A. 「存储与导入」页（`/storage`）媒体文件列表一键清理 + 单条删除** vs. B. 导入弹窗移除待导入课时 vs. C. 两处都补 | A 精准命中当前唯一展示「未入课 + 缺失」且无删除入口的界面，且受外键保护不影响已入课课程。 | **方案 A（用户已选）** |
| **Bug 4 字幕下拉遮挡修法** | **A. 隐藏带下拉菜单控件的 tooltip（移除 `coursefin-subtitle` 的 `tooltip` + CSS 兜底屏蔽 `.art-control-selector` 的 hint 伪元素）** vs. B. 保留 tooltip 仅抬高 `.art-selector-list` 的 `z-index` | A 最彻底，无任何残影或短选项列表两侧露边问题，且按钮已有「字幕」/轨道名文字与悬停即弹菜单；B 在列表窄于 tooltip 时仍有露边风险。 | **方案 A（用户已选）** |

---

## 5. Detailed Design

### 5.1 Bug 1：批量取消语义修正与失败横幅后端持久化关闭

#### 1. 后端批量服务（`internal/summary/service.go`）
- **修正单课取消误计入批量失败**：
  - 在 `executeTranscribeBatchItem` 与 `executeSummaryBatchItem` 中，调用 `finalizeLessonJobLocked` 之前先捕获：
    ```go
    lessonCancelled := errors.Is(err, context.Canceled) || jobCtx.Err() != nil
    if e, exists := s.lessonJobs[item.lessonID]; exists {
        if e.cancelRequested {
            lessonCancelled = true
        }
        ...
    }
    ```
  - 当 `!batch.cancelRequested && s.lifecycleCtx.Err() == nil` 且 `err != nil` 时：
    - 若 `lessonCancelled` 为真，仅递增 `batch.status.Skipped++`，**绝不递增 `batch.status.Failed`，也绝不向 `batch.status.Errors` 追加记录**；
    - 仅当非取消类错误时才递增 `batch.status.Failed++` 并追加 `BatchLessonError`。
  - 当 `batch.cancelRequested == true`（用户点击整批取消）时，维持现有逻辑：当前被中止课时不计入 `Failed`/`Errors`，直接 `finishBatchLocked(batch, StageCancelled)`；此前已完成的课时与此前已发生的真实失败明细均保留。
- **新增后端清除接口方法**：
  - 新增 `DismissCourseTranscribeBatch(courseID string) error`、`DismissCourseSummaryBatch(courseID string) error` 及内部公共实现 `dismissCourseBatch(courseID string, kind BatchKind) error`：
    1. `courseID = normalizeOrRaw(courseID)`，为空返回 `ErrInvalidInput`。
    2. 加锁 `s.mu`：在对应 map（`s.courseTranscribeBatches` / `s.courseSummaryBatches`）查找 `courseID`。
    3. 不存在则幂等返回 `nil`。
    4. 若 `batch.status.Running == true`，返回 `ErrBatchAlreadyRunning`（禁止清除运行中的任务）。
    5. 否则 `delete(batches, courseID)` 并返回 `nil`。

#### 2. 后端 HTTP API（`internal/api/router.go`, `internal/api/handlers_summary.go`）
- 注册与现有 `/cancel` 完全对称的两条鉴权路由：
  - `POST /api/v1/courses/{id}/summaries/dismiss` → `handleDismissCourseSummaries`
  - `POST /api/v1/courses/{id}/transcripts/dismiss` → `handleDismissCourseTranscripts`
- 复用公共处理函数 `handleDismissCourseBatch(w, r, kind)`：
  - 校验 `courseID` 非空及课程在 `courses` 表中存在（不存在返回 `404`）；
  - 调用 `DismissCourseSummaryBatch` / `DismissCourseTranscribeBatch`；
  - 若运行中返回 `409 Conflict`（`code: "batch_already_running"`）；成功返回 `200 OK` `{ "ok": true }`。

#### 3. 前端调用与状态联动（`web/src/api/client.ts`, `web/src/pages/CourseDetailPage.tsx`, `web/src/components/LessonSummaryPanel.tsx`）
- `api` 新增：
  - `dismissCourseSummaries(courseId: string): Promise<{ ok: boolean }>`
  - `dismissCourseTranscripts(courseId: string): Promise<{ ok: boolean }>`
- `BatchSummaryBannerProps` 新增可选属性 `dismissing?: boolean`，在请求进行中禁用关闭按钮防止连点。
- `CourseDetailPage.tsx` 新增 `handleDismissBatch` 与 `handleDismissTranscribeBatch`：
  - 仅在 `!job?.running` 且非重复提交时调用对应 dismiss API；
  - 请求成功后将 `batchJob`（或 `transcribeBatchJob`）置为 `null`，并将对应 `*ResultDismissed` 置为 `true`（由于此时 `prev*RunningRef.current` 已为 `false`，不会触发任何完成/取消 Toast）；
  - 请求失败时弹出 `toast.error(...)` 并保留横幅以便用户重试；
  - 同步将 `handleDismissBatch` / `handleDismissTranscribeBatch` 与 `dismissing` 状态透传给右侧目录与 `LessonSummaryPanel` 内的 `BatchSummaryBanner`。
- `LessonSummaryPanel.tsx` 在未传入 `onDismissBatch` / `onDismissTranscribeBatch` 时保留本地 state 回退，确保组件独立单测向后兼容。

---

### 5.2 Bug 2：导入全链路识别并展示内嵌字幕

#### 1. 统一内嵌文本字幕解析真源（`internal/media/subtitle.go`, `internal/summary/checkpoints.go`）
- 在 `internal/media/subtitle.go` 导出两个复用 `parseEmbeddedStreams` 与 `isBitmapSubtitleCodec` 的纯函数：
  - `CountEmbeddedTextSubtitles(streamsJSON string) int`：统计 `codec_type == "subtitle"`（大小写无关）且 `!isBitmapSubtitleCodec(codec_name)` 的内嵌文本字幕轨数量；非法/空 JSON 返回 `0`。
  - `HasEmbeddedTextSubtitle(streamsJSON string) bool`：`return CountEmbeddedTextSubtitles(streamsJSON) > 0`。
- 将 `internal/summary/checkpoints.go` 的 `hasEmbeddedTextSubtitleJSON` 改为直接委托 `media.HasEmbeddedTextSubtitle`，消除重复的位图编码清单。

#### 2. 存储源扫描报告补充内嵌字幕统计（`internal/scanner/scanner.go`, `web/src/types/coursefin.ts`, `web/src/pages/StoragePage.tsx`）
- `scanner.ScanReport` 增量新增字段：
  - `EmbeddedSubtitles int`（`json:"embedded_subtitles"`）：该存储源下所有 `active` 视频的内嵌文本字幕轨总数；
  - `EmbeddedSubtitleVideos int`（`json:"embedded_subtitle_videos"`）：该存储源下包含至少 1 条内嵌文本字幕轨的 `active` 视频数。
- 在 `ScanSource` 完成 `persistScanResults` 后，查询该 `source_id` 下所有 `status = 'active'` 视频的 `COALESCE(streams_json, '[]')` 聚合计算上述两项（**同时覆盖首次全量扫描与跳过未变更文件的增量扫描**）。
- `StoragePage.tsx` 扫描结果条保留既有 `字幕：${total_subtitles}（已匹配 ${matched_subtitles}）` 不变（保证兼容现有单测），当 `(st.last_report.embedded_subtitle_videos ?? 0) > 0` 时追加一个独立标签：
  - `内嵌字幕：${st.last_report.embedded_subtitle_videos} 个视频`（使用 `font-medium text-status-success-ink` 语义色）。

#### 3. 导入预览返回字幕信息并在弹窗显式展示（`internal/catalog/importer.go`, `web/src/types/coursefin.ts`, `web/src/components/ImportCourseModal.tsx`）
- `catalog.PreviewLesson` 增量新增字段：
  - `HasExternalSubtitle bool`（`json:"has_external_subtitle"`）
  - `HasEmbeddedSubtitle bool`（`json:"has_embedded_subtitle"`）
  - `EmbeddedSubtitleCount int`（`json:"embedded_subtitle_count,omitempty"`）
  - `SubtitleSource string`（`json:"subtitle_source,omitempty"`）：主来源标识，按与 `checkpoints.go` / `ExtractBestSubtitleVTT` 一致的优先级取值 `"external_subtitle"` > `"embedded_subtitle"` > `""`。
- `catalog.ImportPreview` 增量新增汇总字段：
  - `SubtitleLessons int`（`json:"subtitle_lessons"`）：存在外挂或内嵌文本字幕的去重课时数；
  - `ExternalSubtitleLessons int`（`json:"external_subtitle_lessons"`）：`HasExternalSubtitle == true` 的课时数；
  - `EmbeddedSubtitleLessons int`（`json:"embedded_subtitle_lessons"`）：`HasEmbeddedSubtitle == true` 的课时数。
  - *(Our call — 双字幕统计口径)* 采用**独立存在性统计（Presence-based）**：若同一视频同时拥有外挂字幕与内嵌字幕，`HasExternalSubtitle` 与 `HasEmbeddedSubtitle` 均为 `true`（`ExternalSubtitleLessons` 与 `EmbeddedSubtitleLessons` 各自 +1，`SubtitleLessons` 去重 +1，`SubtitleSource` 仍按优先级为 `"external_subtitle"`），确保导入阶段绝不掩盖任何内嵌字幕的存在。
- `PreviewDirectoryImport` 实现：
  - 对本次匹配到的所有 `active` `media_file_id` 批量查询（按 500 分块）：
    1. `media_files` 的 `id, COALESCE(streams_json, '[]')`，经 `media.CountEmbeddedTextSubtitles` 得到内嵌文本字幕数；
    2. `subtitle_files` 的 `DISTINCT media_file_id`（`WHERE media_file_id IN (...) AND status = 'active'`），得到外挂字幕存在标记。
  - 回填每个 `PreviewLesson` 及 `ImportPreview` 汇总计数（纯 JSON 解析 + 两次 SQL，零 FFmpeg 进程开销，预览响应极快）。
- `ImportCourseModal.tsx` 展示：
  - 在章节列表顶部汇总栏（`识别到的章节与课时（共 X 个视频）`旁）：
    - 当 `(preview.embedded_subtitle_lessons ?? 0) > 0` 时，显示语义成功徽章：`找到内嵌字幕（${preview.embedded_subtitle_lessons} 节）`；
    - 当 `(preview.external_subtitle_lessons ?? 0) > 0` 时，显示语义徽章：`找到外挂字幕（${preview.external_subtitle_lessons} 节）`。
  - 在每个课时行内（通过既有 `previewLessonMap.get(lesson.media_file_id)` 查找，AI 整理重组章节后依然准确）：
    - `orig?.has_external_subtitle` 为真时显示紧凑徽章 `外挂字幕`；
    - `orig?.has_embedded_subtitle` 为真时显示紧凑徽章 `内嵌字幕`。

#### 4. 导入前与编辑页 AI 智能整理支持提取内嵌字幕摘录（`internal/api/handlers_ai.go`）
- `lessonMediaSubtitleMeta` 增补字段：`mediaFileID string`、`hasEmbeddedSub bool`。
- `loadMediaAndSubtitlesByIDs` 在查询 `media_files` 时一并读取 `COALESCE(streams_json, '[]')`；当 `includeSubtitles == true` 时设置 `m.hasEmbeddedSub = media.HasEmbeddedTextSubtitle(streamsJSON)`。
- `handleAIOrganize` 与 `handleImportAIOrganize` 中，触发摘录读取条件由 `remainingBudget > 0 && meta.hasSub` 扩展为 `remainingBudget > 0 && (meta.hasSub || meta.hasEmbeddedSub)`。
- 抽离公共纯文本摘录清洗与截断函数 `extractSubtitlePlainExcerpt(rawText string, maxRunes int) string`（去除 `WEBVTT` 头、时间轴行、纯数字序号行并按 rune 截断）。
- `readSubtitleExcerpt` 逻辑：
  1. 若 `meta.hasSub`（有外挂字幕）：沿用现有 8 KiB 前缀读取 + `media.DecodeSubtitleToUTF8` + `extractSubtitlePlainExcerpt`；
  2. 否则若 `meta.hasEmbeddedSub && h.media != nil`：调用 `h.media.ExtractBestSubtitleVTT(ctx, meta.mediaFileID)`（复用 `BuildStreamDescriptors` / `parseEmbeddedStreams` / `extractEmbeddedSubtitleAsVTT` 同一管线）；成功且 `found == true` 时经 `extractSubtitlePlainExcerpt(vttText, maxRunes)` 返回摘录；若 FFmpeg 不可用或单文件提取失败则静默返回 `""`，绝不阻断整体 AI 整理请求。

---

### 5.3 Bug 3：「存储与导入」页清理未入课缺失记录

#### 1. 后端目录服务（`internal/catalog/service.go`）
- 新增结果结构体：
  ```go
  type PurgeMissingResult struct {
      DeletedCount         int `json:"deleted_count"`
      SkippedAssignedCount int `json:"skipped_assigned_count"`
  }
  ```
- 新增 `PurgeUnassignedMissingMediaFiles(ctx context.Context, sourceID, dirPrefix, search string) (*PurgeMissingResult, error)`：
  - *(Our call — 搜索态一键清理口径)* 增加可选 `search` 参数（与 `ListMediaFilesWithAssigned` 保持完全一致的 `strings.Contains(strings.ToLower(relative_path), searchLower)` 过滤逻辑），确保用户在搜索过滤后点击 `清理未入课缺失记录 (N)` 时，后端精准只删当前筛选可见范围内的那 `N` 条记录，避免误删搜索框之外的缺失记录。
  - 执行步骤：
    1. 校验 `sourceID` 存在（`GetSource`，不存在返回 `ErrNotFound`）；规范化 `cleanPrefix := cleanRelPrefix(dirPrefix)` 与 `searchLower := strings.ToLower(strings.TrimSpace(search))`。
    2. 开启 SQLite 事务：查询 `media_files` 中 `source_id = ? AND status = 'missing'` 的 `id, relative_path, thumbnail_path`，按 `cleanPrefix` 与 `searchLower` 过滤候选集。
    3. 批量查询这些候选 ID 在 `lessons` 中是否被引用；被引用的计入 `SkippedAssignedCount` 并跳过。
    4. 对每个未入课候选 ID：
       - 删除归属该视频且同为缺失状态的字幕记录：`DELETE FROM subtitle_files WHERE media_file_id = ? AND status = 'missing'`；
       - 执行带竞态保护的删除：`DELETE FROM media_files WHERE id = ? AND status = 'missing' AND NOT EXISTS (SELECT 1 FROM lessons WHERE media_file_id = media_files.id)`，按实际 `RowsAffected()` 累加 `DeletedCount`（并收集可清理的 `thumbnail_path`）。
    5. 提交事务后，尽力清理收集到的本地缓存缩略图（严格校验绝对路径位于 `filepath.Join(s.dataDir, "thumbs")` 目录内，绝不触碰媒体源目录）。
- 新增 `DeleteUnassignedMissingMediaFile(ctx context.Context, mediaFileID string) error`：
  1. 规范化 `mediaFileID`，查询 `status, thumbnail_path`；不存在返回 `ErrNotFound`。
  2. 若 `status != "missing"` 返回 `fmt.Errorf("%w: only missing media files can be deleted", ErrInvalidInput)`。
  3. 开启事务：检查 `SELECT 1 FROM lessons WHERE media_file_id = ? LIMIT 1`，若存在返回 `fmt.Errorf("%w: media file is referenced by a course", ErrConflict)`；删除归属的 `status = 'missing'` `subtitle_files`；执行 `DELETE FROM media_files WHERE id = ? AND status = 'missing'`（若触发外键冲突映射为 `ErrConflict`）。
  4. 提交事务后，同样仅在 `dataDir/thumbs/` 范围内尽力移除缓存缩略图。

#### 2. 后端 HTTP API（`internal/api/router.go`, `internal/api/handlers_storage.go`）
- 注册两条鉴权路由：
  - `DELETE /api/v1/sources/{id}/missing-files`（支持可选查询参数 `?prefix=...&search=...`）→ `handlePurgeSourceMissingFiles`，返回 `200 OK` + `PurgeMissingResult`；
  - `DELETE /api/v1/media-files/{id}` → `handleDeleteMissingMediaFile`，返回 `200 OK` `{ "ok": true }`（`ErrNotFound` → `404`，`ErrInvalidInput` → `400`，`ErrConflict` → `409`）。

#### 3. 前端展示与交互（`web/src/types/coursefin.ts`, `web/src/api/client.ts`, `web/src/pages/StoragePage.tsx`）
- 新增类型 `PurgeMissingFilesResult` 与 API 方法：
  - `api.purgeMissingMediaFiles(sourceId: string, prefix?: string, search?: string): Promise<PurgeMissingFilesResult>`
  - `api.deleteMissingMediaFile(mediaFileId: string): Promise<{ ok: boolean }>`
- `StoragePage.tsx` 媒体文件区交互：
  - 计算 `unassignedMissingCount = files.filter((f) => f.status === 'missing' && !f.assigned).length`。
  - 当 `unassignedMissingCount > 0` 时，在 `{missingCount} 个文件缺失` 徽章旁展示一键按钮：
    - 文案：`清理未入课缺失记录 (${unassignedMissingCount})`（含 `Trash2` 图标与加载中禁用态 `purgingMissing`）；
    - Tooltip：`仅从索引中移除当前范围内未入课的缺失记录，不影响已入课课程与磁盘文件`；
    - 调用时传入 `selectedSource.id`、`currentPrefix` 及当前列表实际生效的已提交搜索词 `browseStateRef.current.fileSearch`（而非尚未回车提交的输入框草稿），避免计数与实际清理范围错位。
  - 每条媒体文件行中：
    - 当 `file.status === 'missing' && !file.assigned` 时，在右侧 `缺失` 徽章旁增加单条移除图标按钮（`aria-label={`移除缺失记录 ${file.file_name}`}`，独立 loading 态，Tooltip `"从索引中移除此未入课缺失记录（不影响磁盘文件）"`）；
    - 当 `file.status === 'missing' && file.assigned` 时，不展示删除按钮（保留 `已入课 · 课程名` 跳转链接与 `缺失` 徽章，保护已入课课程）。
  - 每次单条或批量清理成功后，刷新 `api.listSources()` 与当前路径 `loadBrowseData(...)`，并给出精准 Toast 反馈（如 `已清理 N 条未入课缺失记录`，若有跳过的已入课记录则附带 `（保留 M 条已入课缺失记录）`）。

---

### 5.4 Bug 4：消除播放器字幕下拉列表与「切换字幕」Tooltip 遮挡

#### 1. 移除字幕下拉控件的冲突 Tooltip（`web/src/components/VideoPlayer.tsx`）
- 在 `buildSubtitleMenuOptions`（创建 `coursefin-subtitle` 控件配置）与 `applySubtitleSelection`（从设置面板反向 `art.controls.update` 更新 `coursefin-subtitle` 时）两处，**移除 `tooltip: '切换字幕'`**。
- 保留设置面板内的 `coursefin-subtitle-setting`（`html: '字幕轨道'`，`tooltip` 显示当前选中轨道名）与 `coursefin-subtitle-size`（`html: '字幕字号'`），二者位于 `.art-setting-item` 右侧文案位，并非 `.hint--` 悬停气泡，不受影响。

#### 2. 全局 CSS 兜底屏蔽 selector 控件的 hint 伪元素（`web/src/index.css`）
- 在 `web/src/index.css` 新增规则：
  ```css
  /* Prevent Artplayer hint tooltips from covering hover-opened selector dropdowns */
  .art-video-player .art-control-selector[class*='hint--']::before,
  .art-video-player .art-control-selector[class*='hint--']::after {
    display: none !important;
  }
  ```
- 双重保障：即使 Artplayer 内置或未来新增其他带 `selector` 的控制栏按钮，也不会再出现 tooltip 遮挡下拉项的问题。

---

## 6. Testing & Verification Strategy

- **Bug 1**：
  - Go（`internal/summary/service_test.go`, `internal/api/api_test.go`）：① 批量任务运行中触发单课取消不计入 `Failed`/`Errors`（改计 `Skipped`）；② `DismissCourseTranscribeBatch` / `DismissCourseSummaryBatch` 对已完成/已取消批次清除后 `GetCourseSummaryStatus` 返回 `nil`、对运行中批次返回 `ErrBatchAlreadyRunning`（HTTP 409）、重复调用幂等（HTTP 200）、不存在课程返回 404。
  - Vitest（`web/src/__tests__/LessonSummary.test.tsx`）：点击关闭红色失败横幅后调用 dismiss API，重新挂载/刷新后横幅不再出现；dismiss 失败时弹出错误 Toast 且不丢失横幅。
- **Bug 2**：
  - Go（`internal/media/media_test.go`, `internal/scanner/scanner_test.go`, `internal/catalog/catalog_test.go`, `internal/api/api_test.go`）：① `CountEmbeddedTextSubtitles` / `HasEmbeddedTextSubtitle` 正确区分文本内嵌字幕（`subrip`/`ass`/`webvtt`/`mov_text`）与位图字幕（`hdmv_pgs_subtitle`/`dvd_subtitle`）及非法 JSON；② 扫描报告在全量与增量扫描下均准确统计 `embedded_subtitles` 与 `embedded_subtitle_videos`；③ `PreviewDirectoryImport` 正确识别纯内嵌、纯外挂、双字幕与无字幕课时；④ `POST /api/v1/import/ai/organize` 与 `POST /api/v1/courses/{id}/ai/organize` 对仅有内嵌字幕的视频能提取并向 AI 传入字幕摘录。
  - Vitest（`web/src/__tests__/StorageAssignment.test.tsx`, `web/src/__tests__/EditorAndAI.test.tsx`）：扫描报告保留 `字幕：X（已匹配 Y）` 并展示 `内嵌字幕：N 个视频`；`ImportCourseModal` 展示顶部「找到内嵌字幕（N 节）」与课时行「内嵌字幕 / 外挂字幕」徽章，且 AI 整理重排章节后徽章仍与原文件精准对应。
- **Bug 3**：
  - Go（`internal/catalog/catalog_test.go`, `internal/api/api_test.go`）：① `PurgeUnassignedMissingMediaFiles` 仅删 `prefix` + `search` 范围内未入课的 `missing` 记录及对应缺失字幕，完整保留已入课的 `missing` 记录与全部 `active` 记录；② `DeleteUnassignedMissingMediaFile` 成功删除未入课缺失项、拒绝删除 `active` 文件（400）与已入课缺失文件（409）、不存在返回 404；确认本地磁盘文件未被触碰。
  - Vitest（`web/src/__tests__/StorageAssignment.test.tsx`）：渲染含「未入课缺失 + 已入课缺失 + 正常」文件列表，验证一键清理按钮计数、仅未入课缺失行显示单条删除按钮、搜索过滤后清理透传生效搜索词、清理后刷新列表并提示正确 Toast，且不引入 `LEGACY_CLASS_REGEX` 类名。
- **Bug 4**：
  - Vitest（`web/src/__tests__/VideoPlayer.test.tsx`）：验证初始化与从设置面板反向同步更新 `coursefin-subtitle` 控件时均不再传入 `tooltip` 属性，并校验 `web/src/index.css` 包含屏蔽 `.art-control-selector` hint 伪元素的样式规则。
- **全量验证命令**：`make sync-web && make test`（`go test -race -count=1 ./...` + `pnpm --dir web test` + `tsc --noEmit && vite build`）。

---

## 7. Left to the Builder

- `ImportCourseModal` 内嵌/外挂字幕徽章的具体图标（如 `Captions`）与间距排版细节。
- `internal/api/handlers_ai.go` 中内嵌字幕摘录测试所用的 fake ffmpeg / 测试 stub 构造方式。
- `catalog/service.go` 中缩略图安全删除辅助函数的具体命名与日志/静默处理细节。
- 将新增 Vitest 测试用例追加到现有测试文件或拆分独立测试文件的组织方式。
