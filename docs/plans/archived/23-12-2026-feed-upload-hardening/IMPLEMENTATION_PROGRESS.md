# Implementation Progress

> **Diperbarui:** 23 Des 2026
> **Legenda:** `[ ]` Belum | `[/]` Sedang | `[x]` Selesai & terverifikasi

## Fase 1 — Mobile: Kompresi Gambar, Strip EXIF & Normalisasi Nama File
- [x] **1.1** Helper `imagePrepUtils.ts`, `imagePrep.ts` & normalisasi nama file di `mobile/src/api/media.ts`
- [x] **1.2** Integrasi ke `CreatePostModal.tsx`, `ChatScreen.tsx`, `EditProfileModal.tsx` (`exif: false`)
- [x] **1.3** Unit test `mobile/scripts/test/image-prep.test.js`

## Fase 2 — Backend + Web Admin: Verifikasi Magic-Bytes R2, Blok `.apk` & Kuota Harian Dinamis
- [x] **2.1** Skema DB `upload_settings`, kolom `upload_tickets.file_size`, `UploadSettingsStore` & method kuota
- [x] **2.2** Penegakan blok `.apk` dinamis (1A) & kuota harian dinamis (2A) di `MediaHandler`
- [x] **2.3** Verifikasi magic-bytes R2 (`ReadObjectHead` presigned GET Range 0–511) pada `POST /api/feed`
- [x] **2.4** API `/api/admin/upload-settings`, wiring `wire.go`/`router.go`, & sinkronisasi 2 `openapi.yaml`
- [x] **2.5** Web Admin `/admin/uploads` (`admin-api.ts`, `AdminIcons.tsx`, `AdminShell.tsx`, `uploads/page.tsx`)
- [x] **2.6** Unit & integration test backend + build frontend (22/22 routes)

## Fase 3 — Mobile: Guard IDN, Penyatuan Link & Galeri Swipe Feed
- [x] **3.1** Guard IDN/punycode (`linkUtils.ts`), `MessageBubble.tsx` → `tokenizeLinks`, & `link-utils.test.js`
- [x] **3.2** Galeri swipe multi-gambar `MediaViewerModal.tsx` + integrasi `PostMedia`, `FeedScreen`, `PostReaderScreen`

## Fase 4 — Verifikasi Menyeluruh & Sinkronisasi Dokumen
- [x] **4.1** Backend `go vet`/`go build`/`go test`, Frontend `tsc`/`npm run build` (22/22), Mobile `tsc`/`npm run test:unit` (58/58)
- [x] **4.2** Sinkronisasi dokumen domain, progress, operasional, & backlog
