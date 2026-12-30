# AI Context — Offline & User-Friendly Error Handling Hardening (Mobile + Web + Backend)

## Target Repository & Branch
- **Workspace**: `/home/bms-del112/BMS/personal-project/wuzz-chat`
- **Active Branch**: `dev` (STRICT: dilarang menyentuh `main`)
- **Scope**: `mobile/` (Expo 57 / React Native 0.86), `frontend/` (Next.js 16), `backend/` (Go REST API)

## Problem Statement
Saat perangkat offline, server lambat/timeout, proxy membalas 502/503/504 HTML, atau SDK native (LiveKit, WebRTC, ExoPlayer, `expo-iap`, `expo-audio`, `WebView`, `FileSystem`) gagal, aplikasi menampilkan pesan error teknis / kode internal ke pengguna (contoh di `GroupInfoScreen`: `"Network request failed"` di atas tampilan placeholder rusak `"Grup · 0 anggota"` tanpa tombol coba lagi).

## Hard Architectural Constraints & Legacy Guards
1. **Mobile `api-cancellation.test.js` Legacy Guard**:
   - `mobile/scripts/test/api-cancellation.test.js` me-load `api/client.ts` lewat `_harness.js` dengan mock terbatas (`./config`, `../utils/appVersion`, `../utils/linkFrozen`, `../utils/accountSuspended`, `../services/secureStorage`, `../services/appConfigStore`).
   - `api/client.ts` dan modul yang diimpornya (`../utils/errorNormalizer`) **WAJIB** aman di-load di Node.js tanpa RN native crash dan tetap menolak (`reject`) saat `AbortController.abort()` dipanggil (pending maupun pre-aborted), serta membersihkan `removeEventListener`.
2. **Mobile `i18n` Parity Guard**:
   - `mobile/src/i18n/locales/en/common.ts` bertipe `Record<keyof typeof idCommon, string>`. Setiap key baru di `id/common.ts` **WAJIB** ditambahkan di `en/common.ts` pada task yang sama.
3. **Mobile Stability & Fabric Safety (`wuzz-chat-mobile-stability`)**:
   - Dilarang menambah `Animated.Value` kondisional, mutasi `FlatList` `numColumns`, atau memindahkan header ke dalam `KeyboardAvoidingView`.
   - Wajib lulus `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`.
4. **Backend API Contract Preservation**:
   - Dilarang mengubah HTTP status code, JSON key (`error`, `code`, `message`), atau sentinel error behavior yang sudah diuji oleh `go test ./...` (misalnya `KEY_ALREADY_REGISTERED`, `DEVICE_LIMIT_REACHED`, `FOLLOW_*`).
   - Fokus backend hanya menyanitasi catch-all `err.Error()` (agar raw SQL `pq:`/`sql:`/`context deadline exceeded` tidak pernah bocor ke respons HTTP) sambil tetap me-log error asli di server.
5. **Do-Not-Touch Boundaries**:
   - `docs/plans/active/FOLLOW_*.md` dan `docs/plans/active/README.md` (biarkan utuh hingga fase arsip).
   - `mobile/android/` (tidak ada perubahan native Kotlin/Manifest).
   - Skema database / migrasi SQL (0 perubahan skema).
   - `AppErrorBoundary.tsx`, `mediaDownloadFeedback.ts`, `FollowFeedback.tsx` (sudah bersih).
