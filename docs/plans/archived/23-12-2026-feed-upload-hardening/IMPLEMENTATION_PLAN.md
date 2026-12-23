# Implementation Plan

> **Topik:** Backlog 1.4 — Feed Reader, Upload Hardening & Optimasi Gambar (Fase 1–4)
> **Branch:** `dev`
> **Diperbarui:** 23 Des 2026

## Fase 1 — Mobile: Kompresi Gambar, Strip EXIF & Normalisasi Nama File (`A1`, `A4`, `C7`, `C8`)
- Task 1.1: `mobile/src/utils/imagePrepUtils.ts` (fungsi murni) + `mobile/src/services/imagePrep.ts` (`prepareImageForUpload`, `cleanupTempImageUri`) + update `mobile/src/api/media.ts`.
- Task 1.2: Integrasi ke `CreatePostModal.tsx`, `ChatScreen.tsx`, `EditProfileModal.tsx` (+ `exif: false` eksplisit).
- Task 1.3: Unit test `mobile/scripts/test/image-prep.test.js`.

## Fase 2 — Backend + Web Admin: Verifikasi Magic-Bytes R2, Blok `.apk`, & Kuota Harian Dinamis (`B1`, `B2`, `B4`)
- Task 2.1: Tabel `upload_settings` & kolom `file_size` pada `upload_tickets` + `UploadSettingsStore` + method `RecordSized`/`GetUserUsageSince`/`GetGlobalUsageSince`.
- Task 2.2: Penegakan blok `.apk` dinamis (1A) & kuota harian dinamis (2A) di `MediaHandler` (`upload_security.go`, `media_handler.go`).
- Task 2.3: Verifikasi magic-bytes R2 (`ReadObjectHead` presigned GET Range `0-511`) pada `POST /api/feed` (`r2_storage.go`, `feed/service.go`, `feed/entity.go`, `feed_handler.go`).
- Task 2.4: Admin API `/api/admin/upload-settings`, wiring di `wire.go` & `router.go`, serta sinkronisasi 2 salinan `openapi.yaml`.
- Task 2.5: Halaman Web Admin `/admin/uploads` + client API `frontend/lib/admin-api.ts` + nav `AdminShell.tsx`.
- Task 2.6: Unit & integration test backend (`upload_settings_test.go`, `upload_settings_handler_test.go`, `media_upload_policy_test.go`, `feed/service_test.go`, `storage/r2_storage_test.go`).

## Fase 3 — Mobile: Guard IDN/Homograph, Penyatuan Link `MessageBubble`, & Galeri Swipe Feed (`B6`, `C1`, `C2`, `C8`)
- Task 3.1: `isSuspiciousIdnUrl` & konfirmasi di `safeOpenUrl` (`linkUtils.ts`), penyatuan `MessageBubble.tsx` ke `tokenizeLinks`, dan `link-utils.test.js`.
- Task 3.2: Galeri swipe multi-gambar di `MediaViewerModal.tsx`, hubungkan `PostMedia.tsx`, `FeedScreen.tsx`, `PostReaderScreen.tsx`.

## Fase 4 — Verifikasi Menyeluruh, Audit & Sinkronisasi Dokumen
- Jalankan `go vet` + `go test`, `frontend` `tsc` + `npm run build`, `mobile` `tsc` + `npm run test:unit`.
- Sinkronisasi dokumen: `COMMUNITY_FEED.md`, `MEDIA_LIFECYCLE.md`, `OPERATIONS.md`, `BACKEND_API.md`, kedua `openapi.yaml`, `progress/{BACKEND,FRONTEND,MOBILE}.md`, `PROGRESS.md`, `FEED_UPLOAD_HARDENING.md`, `backlog/README.md`.
