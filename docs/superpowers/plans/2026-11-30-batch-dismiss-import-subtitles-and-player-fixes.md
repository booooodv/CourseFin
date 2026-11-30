# CourseFin v1.7.1 UX Bug Fixes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix 4 daily-use UX bugs from v1.7.1—persistent batch failure banner dismissal & cancel accounting, full-pipeline embedded subtitle detection during import, unassigned missing media cleanup on the Storage & Import page, and Artplayer subtitle dropdown tooltip overlap—with full backend Go and frontend Vitest TDD coverage.

**Architecture:** All 4 fixes reuse CourseFin's existing layering without schema migrations or new third-party dependencies: `internal/media` becomes the single source of truth for embedded text subtitle stream parsing (consumed by `summary`, `scanner`, `catalog`, and `api`); `summary.Service` exposes idempotent batch-dismiss methods mirrored by REST endpoints; `catalog.Service` adds transaction-guarded deletion of unassigned missing `media_files`; and `VideoPlayer.tsx` + `web/src/index.css` eliminate Artplayer `.hint--` overlap on selector controls.

**Tech Stack:** Go (`chi`, SQLite via `database/sql`), React 19 + TypeScript + Tailwind CSS v4 + Artplayer `^5.4.0`, Vitest (`jsdom` + Testing Library), `go test -race`.

**Spec:** [docs/superpowers/specs/2026-11-30-batch-dismiss-import-subtitles-and-player-fixes-design.md](../specs/2026-11-30-batch-dismiss-import-subtitles-and-player-fixes-design.md)

## Global Constraints

- No new SQLite schema migrations; no new Go or npm dependencies; do NOT bump version, tag, or release.
- Never delete or modify user media files on disk; cached thumbnail cleanup is strictly confined to `filepath.Join(s.dataDir, "thumbs")`.
- Never delete any `media_files` row referenced by `lessons` (enforced via business check, SQL `NOT EXISTS`, and `ON DELETE RESTRICT`).
- Never dismiss a running (`running: true`) batch job; return `ErrBatchAlreadyRunning` / HTTP `409` (`code: "batch_already_running"`).
- Keep all existing API fields and `StoragePage` scan report copy (`字幕：X（已匹配 Y）`) backward-compatible.
- Use only semantic CSS tokens from `web/src/index.css`; zero classes matching `LEGACY_CLASS_REGEX`.
- Finish with `make sync-web && make test` (`tsc --noEmit && vite build`, `go test -race -count=1 ./...`, `pnpm --dir web test`).

## Review Focus

- **Uncommitted search draft vs applied search on bulk purge (Bug 3):** Typing in `StoragePage` filename search without submitting must NOT mismatch the rendered `unassignedMissingCount` or send the unsubmitted draft to `DELETE /api/v1/sources/{id}/missing-files` (must send `browseStateRef.current.fileSearch`). Pinned in Task 6.
- **Dismissing an actively running batch (Bug 1):** Calling `POST /api/v1/courses/{id}/transcripts/dismiss` or `/summaries/dismiss` while a batch is running must return `409 Conflict` (`batch_already_running`) and leave the active batch untouched. Pinned in Task 1.
- **Bitmap-only embedded subtitles and malformed `streams_json` (Bug 2):** Videos containing only `hdmv_pgs_subtitle` / `dvd_subtitle` or invalid JSON must report 0 embedded text subtitles across `CountEmbeddedTextSubtitles`, `ScanReport`, `PreviewDirectoryImport`, and `handlers_ai.go` without errors. Pinned in Tasks 3 and 4.
- **Assigned missing record protection (Bug 3):** Deleting an assigned missing file via single delete must return `409 Conflict`, deleting an active file must return `400 Bad Request`, and bulk purge must skip assigned missing files while reporting `skipped_assigned_count` accurately. Pinned in Task 5.
- **AI-reordered lessons badge mapping (Bug 2) & Settings-to-Control sync tooltip regression (Bug 4):** Reorganizing chapters in `ImportCourseModal` must preserve per-lesson `内嵌字幕` / `外挂字幕` badges via `media_file_id`; switching subtitles via Artplayer Settings (`applySubtitleSelection(..., 'setting')`) must not re-attach `tooltip: '切换字幕'` to `coursefin-subtitle`. Pinned in Tasks 4 and 7.

---

### Task 1: Bug 1 Backend — Manual Cancel Accounting & Persistent Batch Dismiss API

**Files:**
- Modify: `internal/summary/service.go:1770-1805`, `internal/summary/service.go:1910-1960`, `internal/summary/service.go:1215-1280`
- Modify: `internal/api/router.go:209-215`
- Modify: `internal/api/handlers_summary.go:240-290`
- Test: `internal/summary/service_test.go`, `internal/api/api_test.go`

**Interfaces:**
- Produces (Go service):
  - `(s *Service) DismissCourseTranscribeBatch(courseID string) error`
  - `(s *Service) DismissCourseSummaryBatch(courseID string) error`
- Produces (HTTP API):
  - `POST /api/v1/courses/{id}/summaries/dismiss` → `200 {"ok":true}` | `401` | `404` | `409 {"code":"batch_already_running",...}`
  - `POST /api/v1/courses/{id}/transcripts/dismiss` → `200 {"ok":true}` | `401` | `404` | `409 {"code":"batch_already_running",...}`

- [ ] **Step 1: Write failing service & API tests for single-lesson cancel in batch and batch dismissal**

In `internal/summary/service_test.go`, add:
- `TestBatchSingleLessonCancelCountsAsSkippedNotFailed`: start a 2-lesson transcribe batch where lesson 1 blocks in ASR; call `svc.CancelLessonTranscribe(lesson1ID)` (NOT batch cancel); wait for batch to finish; assert `status.Failed == 0`, `len(status.Errors) == 0`, `status.Skipped == 1`, `status.Completed == 1`. Repeat equivalent check for summary batch with `CancelLessonSummary`.
- `TestDismissCourseBatchLifecycle`:
  1. While a transcribe batch is running, `DismissCourseTranscribeBatch(courseID)` returns `ErrBatchAlreadyRunning` and `GetCourseSummaryStatus` still shows `TranscribeBatchJob.Running == true`.
  2. After a batch finishes with a failed lesson (`Failed == 1`, `len(Errors) == 1`), `DismissCourseTranscribeBatch(courseID)` returns `nil`, and subsequent `GetCourseSummaryStatus(ctx, courseID)` returns `TranscribeBatchJob == nil`.
  3. Calling `DismissCourseTranscribeBatch(courseID)` a second time is idempotent and returns `nil`.
  4. Calling `DismissCourseSummaryBatch("")` returns `ErrInvalidInput`.

In `internal/api/api_test.go`:
- Extend `unauthEndpoints` (expect `401`) and `notFoundEndpoints` (expect `404`) around lines `2698-2735` with `POST /api/v1/courses/{id}/summaries/dismiss` and `POST /api/v1/courses/{id}/transcripts/dismiss`.
- Add `TestCourseBatchDismissEndpoints`: verify `200 {"ok":true}` when no batch exists (idempotent), `409` with `code == "batch_already_running"` while running, and `200 {"ok":true}` after a failed/cancelled batch completes, followed by `GET /api/v1/courses/{id}/summaries/status` returning `transcribe_batch_job == null` (and likewise for `summaries/dismiss`).

- [ ] **Step 2: Run targeted Go tests to verify RED**

Run: `go test -race -count=1 ./internal/summary -run 'TestBatchSingleLessonCancelCountsAsSkippedNotFailed|TestDismissCourseBatchLifecycle'` and `go test -race -count=1 ./internal/api -run 'TestSummaryAndTranscriptEndpointsAuthAndErrors|TestCourseBatchDismissEndpoints'`
Expected: FAIL (compile error: `DismissCourseTranscribeBatch` / `DismissCourseSummaryBatch` undefined).

- [ ] **Step 3: Implement cancel accounting fix and dismiss service/handlers**

1. In `internal/summary/service.go`:
   - In `executeTranscribeBatchItem` and `executeSummaryBatchItem`: before clearing `e.cancel`, compute `lessonCancelled := errors.Is(err, context.Canceled) || jobCtx.Err() != nil` and set `lessonCancelled = true` if `e, exists := s.lessonJobs[item.lessonID]; exists && e.cancelRequested`. In the `else` branch (when `!batch.cancelRequested && s.lifecycleCtx.Err() == nil && err != nil`), if `lessonCancelled`, increment `batch.status.Skipped++` instead of `batch.status.Failed++` and do not append to `batch.status.Errors`.
   - Implement `DismissCourseTranscribeBatch(courseID string) error`, `DismissCourseSummaryBatch(courseID string) error`, and private `dismissCourseBatch(courseID string, kind BatchKind) error` per Spec §5.1.
2. In `internal/api/router.go`: register `pr.Post("/courses/{id}/summaries/dismiss", h.handleDismissCourseSummaries)` and `pr.Post("/courses/{id}/transcripts/dismiss", h.handleDismissCourseTranscripts)`.
3. In `internal/api/handlers_summary.go`: implement `handleDismissCourseSummaries`, `handleDismissCourseTranscripts`, and shared `handleDismissCourseBatch(w, r, kind)` checking `courses` existence (`404`), calling service dismiss, mapping errors via `writeSummaryError`, and returning `200 {"ok":true}`.

- [ ] **Step 4: Run Go tests to verify GREEN**

Run: `go test -race -count=1 ./internal/summary ./internal/api`
Expected: PASS (0 failures, 0 races).

- [ ] **Step 5: Commit**

```bash
git add internal/summary/service.go internal/summary/service_test.go internal/api/router.go internal/api/handlers_summary.go internal/api/api_test.go
git commit -m "fix(summary): avoid counting manual cancels as failures and persist batch dismiss"
```

---

### Task 2: Bug 1 Frontend — Wire Banner Dismiss to Backend API & Verify Refresh Persistence

**Files:**
- Modify: `web/src/api/client.ts:704-736`
- Modify: `web/src/components/LessonSummaryPanel.tsx:169-210`, `web/src/components/LessonSummaryPanel.tsx:306-345`, `web/src/components/LessonSummaryPanel.tsx:666-690`
- Modify: `web/src/pages/CourseDetailPage.tsx:730-755`, `web/src/pages/CourseDetailPage.tsx:1261-1282`, `web/src/pages/CourseDetailPage.tsx:1511-1535`
- Test: `web/src/__tests__/LessonSummary.test.tsx`

**Interfaces:**
- Consumes: `POST /api/v1/courses/{id}/summaries/dismiss`, `POST /api/v1/courses/{id}/transcripts/dismiss` (Task 1).
- Produces:
  - `api.dismissCourseSummaries(courseId: string): Promise<{ ok: boolean }>`
  - `api.dismissCourseTranscripts(courseId: string): Promise<{ ok: boolean }>`
  - `BatchSummaryBannerProps.dismissing?: boolean`

- [ ] **Step 1: Write failing Vitest tests for persistent dismiss across refresh and error handling**

In `web/src/__tests__/LessonSummary.test.tsx`:
- Update the existing test `'surfaces batch completion toast and dismissible error breakdown on failures, and clears dismissed state on new batch'` so its mock `fetch` tracks `batchDismissed` on `POST /api/v1/courses/c1/summaries/dismiss` (asserting the dismiss endpoint was called when clicking `关闭批量错误提示`).
- Add test `'persists dismissed transcribe batch error banner across page refresh and surfaces toast on dismiss failure'`:
  1. Render `CourseDetailPage` with `GET /api/v1/courses/c1/summaries/status` returning a stopped cancelled `transcribe_batch_job` containing `failed: 1` and error `ai: asr request failed: context deadline exceeded`.
  2. First click `关闭批量转写错误提示` when `POST /api/v1/courses/c1/transcripts/dismiss` fails (`500`): assert error toast appears and the banner remains visible.
  3. Next click `关闭批量转写错误提示` when `POST /api/v1/courses/c1/transcripts/dismiss` returns `200 {"ok":true}` (server mock clears `transcribe_batch_job = null`): assert banner disappears and NO completion/error toast is emitted.
  4. Unmount and remount `CourseDetailPage` (simulating browser refresh): assert `GET /api/v1/courses/c1/summaries/status` is fetched and the red failure banner does NOT reappear.

- [ ] **Step 2: Run targeted Vitest to verify RED**

Run: `pnpm --dir web test -- src/__tests__/LessonSummary.test.tsx`
Expected: FAIL (`POST /api/v1/courses/c1/transcripts/dismiss` not called / banner reappears on remount).

- [ ] **Step 3: Implement frontend API methods and persistent dismiss handlers**

1. In `web/src/api/client.ts`: add `dismissCourseSummaries(courseId)` and `dismissCourseTranscripts(courseId)`.
2. In `web/src/components/LessonSummaryPanel.tsx`:
   - Add `dismissing?: boolean` to `BatchSummaryBannerProps` (disable close button while `dismissing` is true) and `dismissingBatch?: boolean` / `dismissingTranscribeBatch?: boolean` to `LessonSummaryPanelProps`.
   - When `onDismissBatch` / `onDismissTranscribeBatch` prop is provided, delegate directly to it without prematurely hiding on failure; when omitted (standalone component usage), preserve `setLocal*Dismissed(true)` fallback.
3. In `web/src/pages/CourseDetailPage.tsx`:
   - Add `dismissingBatch` / `dismissingTranscribeBatch` state and `handleDismissBatch` / `handleDismissTranscribeBatch` callbacks calling `api.dismissCourseSummaries(courseId)` / `api.dismissCourseTranscripts(courseId)`, clearing the corresponding job state to `null` + `*ResultDismissed = true` on success, and surfacing `toast.error` on failure.
   - Pass callbacks & `dismissing` props to both sidebar `BatchSummaryBanner` and `LessonSummaryPanel`.

- [ ] **Step 4: Run Vitest to verify GREEN**

Run: `pnpm --dir web test -- src/__tests__/LessonSummary.test.tsx`
Expected: PASS (all tests in `LessonSummary.test.tsx` green).

- [ ] **Step 5: Commit**

```bash
git add web/src/api/client.ts web/src/components/LessonSummaryPanel.tsx web/src/pages/CourseDetailPage.tsx web/src/__tests__/LessonSummary.test.tsx
git commit -m "fix(web): call backend batch dismiss endpoint so closed failure banners stay hidden after refresh"
```

---

### Task 3: Bug 2 Backend Core — Unified Embedded Subtitle Parser, ScanReport, and ImportPreview

**Files:**
- Modify: `internal/media/subtitle.go:93-105`, `internal/media/subtitle.go:773-781`
- Modify: `internal/summary/checkpoints.go:1-40`, `internal/summary/checkpoints.go:283-302`
- Modify: `internal/scanner/scanner.go:1-45`, `internal/scanner/scanner.go:395-407`
- Modify: `internal/catalog/importer.go:1-45`, `internal/catalog/importer.go:150-269`
- Test: `internal/media/media_test.go`, `internal/scanner/scanner_test.go`, `internal/catalog/catalog_test.go`

**Interfaces:**
- Produces (`internal/media`):
  - `CountEmbeddedTextSubtitles(streamsJSON string) int`
  - `HasEmbeddedTextSubtitle(streamsJSON string) bool`
- Produces (`internal/scanner.ScanReport` JSON):
  - `embedded_subtitles` (`int`), `embedded_subtitle_videos` (`int`)
- Produces (`internal/catalog.PreviewLesson` & `ImportPreview` JSON):
  - `PreviewLesson`: `has_external_subtitle` (`bool`), `has_embedded_subtitle` (`bool`), `embedded_subtitle_count` (`int,omitempty`), `subtitle_source` (`string,omitempty`: `"external_subtitle"` | `"embedded_subtitle"` | `""`)
  - `ImportPreview`: `subtitle_lessons` (`int`), `external_subtitle_lessons` (`int`), `embedded_subtitle_lessons` (`int`)

- [ ] **Step 1: Write failing Go unit tests across `media`, `scanner`, and `catalog`**

1. `internal/media/media_test.go` — `TestCountAndHasEmbeddedTextSubtitles`:
   - Empty / `"[]"` / malformed JSON → `0`, `false`.
   - Video + audio only → `0`, `false`.
   - Bitmap-only (`hdmv_pgs_subtitle`, `dvd_subtitle`, `dvb_subtitle`, `pgssub`, `dvdsub`, `xsub`) → `0`, `false`.
   - Text streams (`subrip`, `ass`, `webvtt`, `mov_text`, mixed case `Subtitle`) + 1 bitmap stream → counts only text streams (`4`, `true`).
2. `internal/scanner/scanner_test.go` — `TestScanReportCountsEmbeddedSubtitlesOnInitialAndIncrementalScans`:
   - Fake prober returns 2 embedded text subtitle streams (`subrip`, `ass`) for `v1.mkv`, 1 bitmap stream (`hdmv_pgs_subtitle`) for `v2.mkv`, no subtitles for `v3.mp4`.
   - First scan: assert `rep.EmbeddedSubtitles == 2`, `rep.EmbeddedSubtitleVideos == 1`, `rep.TotalSubtitles == 0`.
   - Second scan (all unchanged/skipped probing): assert `rep2.SkippedVideos == 3`, `rep2.EmbeddedSubtitles == 2`, `rep2.EmbeddedSubtitleVideos == 1`.
3. `internal/catalog/catalog_test.go` — `TestPreviewDirectoryImportDetectsExternalEmbeddedAndDualSubtitles`:
   - Seed 4 active files in a directory:
     - `01_emb.mkv`: 2 embedded text subtitle tracks, no sidecar → `HasEmbeddedSubtitle=true, HasExternalSubtitle=false, EmbeddedSubtitleCount=2, SubtitleSource="embedded_subtitle"`.
     - `02_ext.mp4`: active sidecar `.srt`, no embedded → `HasExternalSubtitle=true, HasEmbeddedSubtitle=false, SubtitleSource="external_subtitle"`.
     - `03_both.mkv`: active sidecar `.srt` AND 1 embedded text track → `HasExternalSubtitle=true, HasEmbeddedSubtitle=true, EmbeddedSubtitleCount=1, SubtitleSource="external_subtitle"`.
     - `04_bitmap.mkv`: 1 bitmap `hdmv_pgs_subtitle` track only → both `false`, `SubtitleSource=""`.
   - Assert `preview.SubtitleLessons == 3`, `preview.ExternalSubtitleLessons == 2`, `preview.EmbeddedSubtitleLessons == 2`.

- [ ] **Step 2: Run targeted Go tests to verify RED**

Run: `go test -race -count=1 ./internal/media -run TestCountAndHasEmbeddedTextSubtitles && go test -race -count=1 ./internal/scanner -run TestScanReportCountsEmbeddedSubtitles && go test -race -count=1 ./internal/catalog -run TestPreviewDirectoryImportDetectsExternalEmbeddedAndDualSubtitles`
Expected: FAIL (compile error: undefined symbols/fields).

- [ ] **Step 3: Implement shared parser, scanner aggregation, and import preview detection**

1. In `internal/media/subtitle.go`: export `CountEmbeddedTextSubtitles(streamsJSON string) int` and `HasEmbeddedTextSubtitle(streamsJSON string) bool` delegating to `parseEmbeddedStreams` and `isBitmapSubtitleCodec`.
2. In `internal/summary/checkpoints.go`: replace `hasEmbeddedTextSubtitleJSON` body with `return media.HasEmbeddedTextSubtitle(streamsJSON)` (remove now-unused `embeddedStreamEntry` if unused).
3. In `internal/scanner/scanner.go`: add `EmbeddedSubtitles` and `EmbeddedSubtitleVideos` to `ScanReport`; after `persistScanResults` in `ScanSource`, query `SELECT COALESCE(streams_json, '[]') FROM media_files WHERE source_id = ? AND status = 'active'` and aggregate via `media.CountEmbeddedTextSubtitles`.
4. In `internal/catalog/importer.go`: add subtitle fields to `PreviewLesson` and `ImportPreview`; in `PreviewDirectoryImport`, batch-query `media_files.streams_json` and active `subtitle_files` for all matched `media_file_id`s and populate lesson fields + presence-based summary counts per Spec §5.2.

- [ ] **Step 4: Run Go tests to verify GREEN**

Run: `go test -race -count=1 ./internal/media ./internal/summary ./internal/scanner ./internal/catalog`
Expected: PASS (0 failures, 0 races).

- [ ] **Step 5: Commit**

```bash
git add internal/media/subtitle.go internal/media/media_test.go internal/summary/checkpoints.go internal/scanner/scanner.go internal/scanner/scanner_test.go internal/catalog/importer.go internal/catalog/catalog_test.go
git commit -m "fix(import): unify embedded text subtitle detection across scanner and import preview"
```

---

### Task 4: Bug 2 AI Organize Embedded Extraction (Backend) & Embedded Subtitle Display (Frontend)

**Files:**
- Modify: `internal/api/handlers_ai.go:599-755`
- Modify: `web/src/types/coursefin.ts:312-330`, `web/src/types/coursefin.ts:392-415`
- Modify: `web/src/pages/StoragePage.tsx:632-657`
- Modify: `web/src/components/ImportCourseModal.tsx:571-629`
- Test: `internal/api/api_test.go`, `web/src/__tests__/StorageAssignment.test.tsx`, `web/src/__tests__/EditorAndAI.test.tsx`

**Interfaces:**
- Consumes: `media.HasEmbeddedTextSubtitle` (Task 3), `media.Service.ExtractBestSubtitleVTT`, `ScanReport` & `ImportPreview` fields (Task 3).
- Produces:
  - `POST /api/v1/import/ai/organize` & `POST /api/v1/courses/{id}/ai/organize` populate `SubtitleExcerpt` from embedded text subtitles when no external sidecar exists.
  - `ImportCourseModal` renders header text `找到内嵌字幕（N 节）` / `找到外挂字幕（M 节）` and per-lesson badges `内嵌字幕` / `外挂字幕` via `previewLessonMap`.
  - `StoragePage` renders `内嵌字幕：N 个视频` sibling badge alongside existing `字幕：X（已匹配 Y）`.

- [ ] **Step 1: Write failing backend AI organize test and frontend Vitest tests**

1. `internal/api/api_test.go` — `TestImportAndCourseAIOrganizeExtractsEmbeddedSubtitles`:
   - Create a local video file with `streams_json` containing an embedded `subrip` track (no external `subtitle_files`) AND a second video with only a bitmap `hdmv_pgs_subtitle` track; configure `media.Service` with a tiny fake executable `ffmpeg` shell script in `t.TempDir()` that prints valid WebVTT (`WEBVTT\n\n00:00:01.000 --> 00:00:03.000\n内嵌字幕课程核心知识点`) to stdout.
   - Capture the prompt sent to the mock OpenAI server on `POST /api/v1/import/ai/organize`: assert the embedded-subtitle lesson's `subtitle_excerpt` contains `内嵌字幕课程核心知识点`, while the bitmap-only lesson's `subtitle_excerpt` is empty (and does not fail the request).
   - Commit the course and call `POST /api/v1/courses/{id}/ai/organize`: assert the same embedded subtitle excerpt is included in the AI prompt.
2. `web/src/__tests__/StorageAssignment.test.tsx`:
   - Add test verifying that when `ScanReport` includes `total_subtitles: 0, matched_subtitles: 0, embedded_subtitles: 3, embedded_subtitle_videos: 2`, `StoragePage` still renders `字幕：0（已匹配 0）` AND also renders `内嵌字幕：2 个视频` (zero `LEGACY_CLASS_REGEX` violations).
3. `web/src/__tests__/EditorAndAI.test.tsx`:
   - Add test `'ImportCourseModal displays embedded and external subtitle badges and preserves them after AI reorganization'`:
     - Preview returns 2 lessons: `mf-10` (embedded only) and `mf-11` (both external and embedded), `embedded_subtitle_lessons: 2`, `external_subtitle_lessons: 1`, `subtitle_lessons: 2`.
     - Assert modal header shows `找到内嵌字幕（2 节）` and `找到外挂字幕（1 节）`, and lesson rows display `内嵌字幕` / `外挂字幕` badges (zero `LEGACY_CLASS_REGEX` violations).
     - Run AI 智能整理 returning swapped chapter/lesson order (`mf-11` first, `mf-10` second), apply proposal, and verify each lesson row still carries its own accurate subtitle badge via `previewLessonMap`.

- [ ] **Step 2: Run targeted Go & Vitest tests to verify RED**

Run: `go test -race -count=1 ./internal/api -run TestImportAndCourseAIOrganizeExtractsEmbeddedSubtitles` and `pnpm --dir web test -- src/__tests__/StorageAssignment.test.tsx src/__tests__/EditorAndAI.test.tsx`
Expected: FAIL (embedded excerpt empty; UI text `找到内嵌字幕` / `内嵌字幕：2 个视频` not rendered).

- [ ] **Step 3: Implement backend embedded excerpt extraction and frontend UI badges**

1. In `internal/api/handlers_ai.go`:
   - Add `mediaFileID string` and `hasEmbeddedSub bool` to `lessonMediaSubtitleMeta`.
   - In `loadMediaAndSubtitlesByIDs`: select `id, source_id, file_name, relative_path, COALESCE(streams_json, '[]')`; when `includeSubtitles`, set `hasEmbeddedSub = media.HasEmbeddedTextSubtitle(streamsJSON)`.
   - Extract `extractSubtitlePlainExcerpt(text string, maxRunes int) string` and update `readSubtitleExcerpt` to fall back to `h.media.ExtractBestSubtitleVTT(ctx, meta.mediaFileID)` when `!meta.hasSub && meta.hasEmbeddedSub && h.media != nil` (returning `""` gracefully on any error).
   - Update both `handleAIOrganize` and `handleImportAIOrganize` guard to `remainingBudget > 0 && (meta.hasSub || meta.hasEmbeddedSub)`.
2. In `web/src/types/coursefin.ts`: add optional `embedded_subtitles?: number`, `embedded_subtitle_videos?: number` to `ScanReport`; add optional `has_external_subtitle?: boolean`, `has_embedded_subtitle?: boolean`, `embedded_subtitle_count?: number`, `subtitle_source?: string` to `PreviewLesson`; add optional `subtitle_lessons?: number`, `external_subtitle_lessons?: number`, `embedded_subtitle_lessons?: number` to `ImportPreview`.
3. In `web/src/pages/StoragePage.tsx`: keep existing `字幕：...` span intact; append sibling span `内嵌字幕：${st.last_report.embedded_subtitle_videos} 个视频` with `font-medium text-status-success-ink` when `(st.last_report.embedded_subtitle_videos ?? 0) > 0`.
4. In `web/src/components/ImportCourseModal.tsx`: render header badges `找到内嵌字幕（${preview.embedded_subtitle_lessons} 节）` and `找到外挂字幕（${preview.external_subtitle_lessons} 节）` when `> 0`, and render compact semantic badges `外挂字幕` / `内嵌字幕` inside each lesson row using `orig = previewLessonMap.get(lesson.media_file_id)`.

- [ ] **Step 4: Run Go & Vitest tests to verify GREEN**

Run: `go test -race -count=1 ./internal/api` and `pnpm --dir web test -- src/__tests__/StorageAssignment.test.tsx src/__tests__/EditorAndAI.test.tsx`
Expected: PASS (0 failures).

- [ ] **Step 5: Commit**

```bash
git add internal/api/handlers_ai.go internal/api/api_test.go web/src/types/coursefin.ts web/src/pages/StoragePage.tsx web/src/components/ImportCourseModal.tsx web/src/__tests__/StorageAssignment.test.tsx web/src/__tests__/EditorAndAI.test.tsx
git commit -m "feat(import): extract embedded subtitles for AI organize and display embedded subtitle badges"
```

---

### Task 5: Bug 3 Backend — Unassigned Missing Media File Purge & Single-Delete API

**Files:**
- Modify: `internal/catalog/service.go` (add `PurgeMissingResult`, `PurgeUnassignedMissingMediaFiles`, `DeleteUnassignedMissingMediaFile`, and safe thumbnail cleanup helper)
- Modify: `internal/api/router.go:135-148`
- Modify: `internal/api/handlers_storage.go`
- Test: `internal/catalog/catalog_test.go`, `internal/api/api_test.go`

**Interfaces:**
- Produces (`internal/catalog`):
  - ``type PurgeMissingResult struct { DeletedCount int `json:"deleted_count"`; SkippedAssignedCount int `json:"skipped_assigned_count"` }``
  - `(s *Service) PurgeUnassignedMissingMediaFiles(ctx context.Context, sourceID, dirPrefix, search string) (*PurgeMissingResult, error)`
  - `(s *Service) DeleteUnassignedMissingMediaFile(ctx context.Context, mediaFileID string) error`
- Produces (HTTP API):
  - `DELETE /api/v1/sources/{id}/missing-files?prefix=...&search=...` → `200 PurgeMissingResult` | `401` | `404`
  - `DELETE /api/v1/media-files/{id}` → `200 {"ok":true}` | `401` | `400` | `404` | `409`

- [ ] **Step 1: Write failing Go unit & API tests for missing media cleanup**

1. `internal/catalog/catalog_test.go` — `TestPurgeAndDeleteUnassignedMissingMediaFiles`:
   - Seed a source with 5 media files:
     - `mfActive` (`dirA/01_keep.mp4`, `status='active'`, unassigned)
     - `mfMissingUnassignedA` (`dirA/02_gone.mp4`, `status='missing'`, unassigned, with a `status='missing'` sidecar subtitle + cached thumb inside `dataDir/thumbs/t1.jpg`)
     - `mfMissingUnassignedB` (`dirB/03_other.mp4`, `status='missing'`, unassigned)
     - `mfMissingAssignedA` (`dirA/04_in_course.mp4`, `status='missing'`, referenced by a lesson in a course)
     - `mfMissingSearch` (`dirA/05_special.mp4`, `status='missing'`, unassigned)
   - `DeleteUnassignedMissingMediaFile(ctx, mfActive)` → `ErrInvalidInput`.
   - `DeleteUnassignedMissingMediaFile(ctx, mfMissingAssignedA)` → `ErrConflict` (lesson & media row intact).
   - `DeleteUnassignedMissingMediaFile(ctx, "nonexistent")` → `ErrNotFound`.
   - `DeleteUnassignedMissingMediaFile(ctx, mfMissingUnassignedA)` → `nil`; media row & its missing subtitle row deleted, `dataDir/thumbs/t1.jpg` removed.
   - `PurgeUnassignedMissingMediaFiles(ctx, sourceID, "dirA", "special")` → `DeletedCount == 1`, `SkippedAssignedCount == 0`; `mfMissingSearch` deleted, `mfMissingUnassignedB` (outside prefix) & `mfMissingAssignedA` (assigned) & `mfActive` untouched.
   - `PurgeUnassignedMissingMediaFiles(ctx, sourceID, "", "")` → `DeletedCount == 1` (`mfMissingUnassignedB`), `SkippedAssignedCount == 1` (`mfMissingAssignedA`); `mfMissingAssignedA` and `mfActive` remain intact.
2. `internal/api/api_test.go` — `TestMissingMediaFileCleanupEndpoints`:
   - Verify `401` without auth on both endpoints.
   - Verify `DELETE /api/v1/media-files/{id}` returns `400` on active, `409` on assigned missing, `404` on unknown, `200 {"ok":true}` on unassigned missing.
   - Verify `DELETE /api/v1/sources/{id}/missing-files?prefix=...&search=...` returns `404` on unknown source, `200` with exact `deleted_count` and `skipped_assigned_count`, leaving assigned courses and disk files untouched.

- [ ] **Step 2: Run targeted Go tests to verify RED**

Run: `go test -race -count=1 ./internal/catalog -run TestPurgeAndDeleteUnassignedMissingMediaFiles && go test -race -count=1 ./internal/api -run TestMissingMediaFileCleanupEndpoints`
Expected: FAIL (compile error: undefined methods).

- [ ] **Step 3: Implement catalog methods and HTTP handlers**

1. In `internal/catalog/service.go`: implement `PurgeMissingResult`, `PurgeUnassignedMissingMediaFiles(ctx, sourceID, dirPrefix, search)`, `DeleteUnassignedMissingMediaFile(ctx, mediaFileID)`, and helper `removeCachedThumbBestEffort(thumbPath string)` that validates the cleaned path lies strictly inside `filepath.Join(s.dataDir, "thumbs")` before `os.Remove`.
2. In `internal/api/router.go`: register `pr.Delete("/sources/{id}/missing-files", h.handlePurgeSourceMissingFiles)` and `pr.Delete("/media-files/{id}", h.handleDeleteMissingMediaFile)`.
3. In `internal/api/handlers_storage.go`: implement `handlePurgeSourceMissingFiles` (reading `prefix` and `search` query params) and `handleDeleteMissingMediaFile`.

- [ ] **Step 4: Run Go tests to verify GREEN**

Run: `go test -race -count=1 ./internal/catalog ./internal/api`
Expected: PASS (0 failures, 0 races).

- [ ] **Step 5: Commit**

```bash
git add internal/catalog/service.go internal/catalog/catalog_test.go internal/api/router.go internal/api/handlers_storage.go internal/api/api_test.go
git commit -m "feat(catalog): add API to purge and delete unassigned missing media records"
```

---

### Task 6: Bug 3 Frontend — Storage & Import Page Unassigned Missing Records Cleanup UI

**Files:**
- Modify: `web/src/types/coursefin.ts` (add `PurgeMissingFilesResult`)
- Modify: `web/src/api/client.ts` (add `purgeMissingMediaFiles` & `deleteMissingMediaFile`)
- Modify: `web/src/pages/StoragePage.tsx:75-100`, `web/src/pages/StoragePage.tsx:380-405`, `web/src/pages/StoragePage.tsx:844-992`
- Test: `web/src/__tests__/StorageAssignment.test.tsx`

**Interfaces:**
- Consumes: `DELETE /api/v1/sources/{id}/missing-files?prefix=...&search=...`, `DELETE /api/v1/media-files/{id}` (Task 5).
- Produces:
  - `api.purgeMissingMediaFiles(sourceId: string, prefix?: string, search?: string): Promise<PurgeMissingFilesResult>`
  - `api.deleteMissingMediaFile(mediaFileId: string): Promise<{ ok: boolean }>`

- [ ] **Step 1: Write failing Vitest tests for bulk & single missing record cleanup on `StoragePage`**

In `web/src/__tests__/StorageAssignment.test.tsx`, add test `'StoragePage allows deleting individual and bulk unassigned missing records while protecting assigned missing files'`:
1. Render `StoragePage` with 4 files:
   - `mf-active`: `status: 'active', assigned: false`
   - `mf-miss-1`: `status: 'missing', assigned: false` (`unassigned_1.mp4`)
   - `mf-miss-2`: `status: 'missing', assigned: false` (`unassigned_2.mp4`)
   - `mf-miss-assigned`: `status: 'missing', assigned: true, courses: [{ id: 'c1', title: 'Go 实战' }]` (`assigned_gone.mp4`)
2. Assert header shows `3 个文件缺失` and bulk button `清理未入课缺失记录 (2)`.
3. Assert single-row delete buttons exist ONLY for `移除缺失记录 unassigned_1.mp4` and `移除缺失记录 unassigned_2.mp4`, and NOT for `assigned_gone.mp4` or `mf-active`.
4. Click `移除缺失记录 unassigned_1.mp4` → verify `DELETE /api/v1/media-files/mf-miss-1` is called, list refreshes (`清理未入课缺失记录 (1)`), and toast confirms removal.
5. Type `"draft-not-submitted"` into the search input WITHOUT submitting, then click `清理未入课缺失记录 (1)` → verify `DELETE /api/v1/sources/src-1/missing-files` is called WITHOUT `search=draft-not-submitted` (uses applied `browseStateRef.current.fileSearch`), then list refreshes to leave only `mf-active` and `mf-miss-assigned` (bulk button disappears) and toast reports skipped assigned count.
6. Verify zero `LEGACY_CLASS_REGEX` violations.

- [ ] **Step 2: Run targeted Vitest to verify RED**

Run: `pnpm --dir web test -- src/__tests__/StorageAssignment.test.tsx`
Expected: FAIL (missing button `清理未入课缺失记录` and per-row remove buttons).

- [ ] **Step 3: Implement frontend API client methods and `StoragePage` cleanup UI**

1. In `web/src/types/coursefin.ts`: add `export interface PurgeMissingFilesResult { deleted_count: number; skipped_assigned_count: number; }`.
2. In `web/src/api/client.ts`: add `purgeMissingMediaFiles(sourceId, prefix?, search?)` and `deleteMissingMediaFile(mediaFileId)`.
3. In `web/src/pages/StoragePage.tsx`:
   - Add `purgingMissing` and `deletingFileIds` states, `unassignedMissingCount = files.filter((f) => f.status === 'missing' && !f.assigned).length`.
   - Add `handlePurgeUnassignedMissing` (passing `selectedSource.id`, `currentPrefix`, `browseStateRef.current.fileSearch`) and `handleDeleteMissingFile(file: MediaFile)`.
   - Render `清理未入课缺失记录 (${unassignedMissingCount})` next to `{missingCount} 个文件缺失` when `unassignedMissingCount > 0`, and render single-row `Trash2` button (`aria-label={`移除缺失记录 ${file.file_name}`}`) only when `file.status === 'missing' && !file.assigned`.
   - Refresh `api.listSources()` and `loadBrowseData(...)` after deletion and show descriptive toasts.

- [ ] **Step 4: Run Vitest to verify GREEN**

Run: `pnpm --dir web test -- src/__tests__/StorageAssignment.test.tsx`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add web/src/types/coursefin.ts web/src/api/client.ts web/src/pages/StoragePage.tsx web/src/__tests__/StorageAssignment.test.tsx
git commit -m "feat(web): add bulk and single cleanup actions for unassigned missing records on StoragePage"
```

---

### Task 7: Bug 4 Frontend — Remove Conflicting Subtitle Selector Tooltip + CSS Guard & Full Verification

**Files:**
- Modify: `web/src/components/VideoPlayer.tsx:459-493`
- Modify: `web/src/index.css`
- Test: `web/src/__tests__/VideoPlayer.test.tsx`
- Sync: `internal/server/webdist/` (via `make sync-web`)

**Interfaces:**
- Produces:
  - `coursefin-subtitle` control option omits `tooltip` both on initial creation (`buildSubtitleMenuOptions`) and on reverse sync (`applySubtitleSelection(..., 'setting')`).
  - `web/src/index.css` includes `.art-video-player .art-control-selector[class*='hint--']::before, .art-video-player .art-control-selector[class*='hint--']::after { display: none !important; }`.

- [ ] **Step 1: Write failing Vitest tests for Bug 4**

In `web/src/__tests__/VideoPlayer.test.tsx`:
- Add test `'omits conflicting hover tooltip on coursefin-subtitle selector control and hides selector hint pseudo-elements in CSS'`:
  1. Render `<VideoPlayer playback={makePlayback()} />`; locate `coursefin-subtitle` in `art.option.controls` and assert `subtitleControl.tooltip` is `undefined` (while `coursefin-subtitle-setting` inside `art.option.settings` still keeps its `tooltip` label).
  2. Invoke `subtitleSetting.onSelect.call(art, offItem)` (reverse settings-to-control sync) and inspect the `art.controls.update` payload for `coursefin-subtitle`: assert `tooltip` is `undefined`.
  3. Read `web/src/index.css` via `fs.readFileSync` (using `path.resolve(__dirname, '../index.css')`) and assert it contains `.art-control-selector[class*='hint--']::before`, `.art-control-selector[class*='hint--']::after`, and `display: none !important`.

- [ ] **Step 2: Run targeted Vitest to verify RED**

Run: `pnpm --dir web test -- src/__tests__/VideoPlayer.test.tsx`
Expected: FAIL (`subtitleControl.tooltip` is `'切换字幕'`, CSS rule missing).

- [ ] **Step 3: Remove `tooltip: '切换字幕'` and add CSS rule**

1. In `web/src/components/VideoPlayer.tsx`: delete `tooltip: '切换字幕',` from both `applySubtitleSelection` (`source === 'setting'` branch around line 464) and `buildSubtitleMenuOptions` (around line 487).
2. In `web/src/index.css`: append the `.art-video-player .art-control-selector[class*='hint--']::before, .art-video-player .art-control-selector[class*='hint--']::after { display: none !important; }` rule.

- [ ] **Step 4: Run targeted Vitest to verify GREEN**

Run: `pnpm --dir web test -- src/__tests__/VideoPlayer.test.tsx`
Expected: PASS.

- [ ] **Step 5: Sync web dist & run full verification suite (`verification-before-completion`)**

Run: `make sync-web && make test`
Expected:
- `pnpm --dir web build` (`tsc --noEmit && vite build`) exits 0 and syncs `internal/server/webdist/`.
- `go test -race -count=1 ./...` passes across all Go packages with 0 failures and 0 races.
- `pnpm --dir web test` passes across all Vitest suites with 0 failures.

- [ ] **Step 6: Commit**

```bash
git add web/src/components/VideoPlayer.tsx web/src/index.css web/src/__tests__/VideoPlayer.test.tsx internal/server/webdist
git commit -m "fix(player): remove overlapping tooltip on subtitle selector control and sync webdist"
```
