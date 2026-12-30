# Implementation Plan — Offline & User-Friendly Error Handling Hardening

## Tujuan
Menjamin tidak ada lagi kode error, pesan jaringan mentah (`Network request failed`, `Failed to fetch`, `Load failed`), kode status HTTP (`status 502`), dokumen HTML proxy, jargon teknis (`WebSocket`, `SDP`, `WebRTC`, `ExoPlayer`, `E_SERVICE_ERROR`), atau error SQL/Go (`pq:`, `sql:`) yang tampil ke pengguna pada **Mobile**, **Web**, maupun **Backend** — serta memperbaiki UX halaman saat offline (khususnya Info Grup & Pengaturan Grup) agar selalu menampilkan pesan ramah dan tombol **Coba lagi**.

---

## Kontrak & Signature Inti

### 1. Mobile Error Normalizer (`mobile/src/utils/errorNormalizer.ts`)
```ts
export interface NormalizedError {
  kind: 'offline' | 'timeout' | 'cancelled' | 'rate_limit' | 'server' | 'auth' | 'forbidden' | 'not_found' | 'maintenance' | 'validation' | 'unknown';
  message: string;
}

export function isTechnicalErrorText(text: string): boolean;
export function isAbortedByCaller(err: unknown): boolean;
export function isNetworkOrServerError(err: unknown): boolean;
export function sanitizeUserMessage(raw: unknown): string | null;
export function getUserErrorMessage(err: unknown, fallback?: string): string;
export function normalizeError(err: unknown, fallback?: string): NormalizedError;
```
- **Aturan `isTechnicalErrorText(text)`** (mengembalikan `true` → DIBLOKIR agar tidak pernah tampil ke user):
  - HTML/XML: `/(<!doctype|<html|<head|<body|<\/[a-z]+>)/i`
  - JS/RN/Browser network & runtime: `/(network request failed|failed to fetch|load failed|networkerror|typeerror|syntaxerror|referenceerror|rangeerror|aborterror|timeouterror|signal timed out|json parse|unexpected token|cannot read propert|undefined is not|null is not)/i`
  - HTTP status / proxy boilerplate: `/(\bstatus\s*(code)?\s*[:=]?\s*(0|[45]\d\d)\b|\bhttp\s*[45]\d\d\b|unexpected status|bad gateway|gateway timeout|service unavailable|internal server error)/i`
  - Native / SDK / DB / Socket / URL leaks: `/(java\.|okhttp|unable to resolve host|econnrefused|etimedout|enotfound|econnreset|software caused connection abort|\bwebsocket\b|\brtcpeer|\bsdp\b|could not establish|signal connection|exoplayer|datasourceexception|source error|billing is unavailable|e_service_error|service_unavailable|pq:|pgx:|sql:|context deadline exceeded|err_internet_disconnected|https?:\/\/|x-amz-signature)/i`
  - Raw `UPPER_SNAKE_CASE` code: `/^[A-Z][A-Z0-9_]{2,}$/`
  - Raw single-phrase English HTTP errors: `/^(unauthorized|forbidden|not found|method not allowed|bad request|request error|request timeout|internal error|device busy)$/i`
- **Aturan `ApiError` (`mobile/src/api/types.ts`)**:
  ```ts
  export interface ApiError {
    status: number;
    title: string;
    detail: string;
    message?: string; // selalu diset sama dengan detail yang sudah disanitasi
    code?: string;
    data?: any;
    active_devices?: ActiveDeviceItem[];
  }
  ```

### 2. Web Error Normalizer (`frontend/lib/errorNormalizer.ts`)
```ts
export function isTechnicalErrorText(text: string): boolean;
export function sanitizeWebErrorMessage(raw: unknown): string | null;
export function getWebErrorMessage(err: unknown, fallback?: string): string;
export function mapHttpErrorMessage(status: number, body?: { error?: string; message?: string; detail?: string } | null, fallback?: string): string;
```
- Aturan `mapHttpErrorMessage`: prioritas cek `body.message` / `body.detail` dulu (jika bukan kode/teks teknis), baru `body.error` (jika bukan kode `UPPER_SNAKE_CASE`/teks teknis); untuk `status >= 500` selalu kembalikan pesan ramah server gangguan; untuk `status === 429` pesan ramah rate-limit; untuk `status === 401` pesan sesi berakhir.

### 3. Backend Error Sanitizer (`backend/internal/api/error_sanitize.go`)
```go
func isInternalErrorLeak(msg string) bool
func safePublicError(err error, fallback string) string
```
- Memeriksa apakah `err.Error()` mengandung pola internal (`pq:`, `pgx:`, `sql:`, `dial tcp`, `connection refused`, `context deadline exceeded`, `context canceled`, `EOF`, `gagal query`, `gagal scan`, `gagal insert`, `gagal update`, `gagal delete`, `bcrypt:`, `no rows in result set`).
- Jika ya → `log.Printf(...)` di server dan kembalikan `fallback` (pesan ramah bahasa Indonesia).

---

## Rincian Milestones & Atomic Tasks

### Milestone 1: Foundation — Mobile i18n, Error Normalizer & `apiClient` Hardening

#### Task 1.1 — Mobile i18n Error Keys & `errorNormalizer.ts` + Unit Test
- **Files (4)**:
  - `mobile/src/i18n/locales/id/common.ts`
  - `mobile/src/i18n/locales/en/common.ts`
  - `mobile/src/utils/errorNormalizer.ts` *(new)*
  - `mobile/scripts/test/error-normalizer.test.js` *(new)*
- **Acceptance Criteria**:
  - 15 key `common.error.*` baru hadir identik di `id/common.ts` dan `en/common.ts`.
  - `getUserErrorMessage` memetakan offline (`status: 0`, `TypeError('Network request failed')`), timeout (`408`), rate-limit (`429`), 5xx/HTML, raw SDK errors (`ExoPlayer`, `LiveKit`, `Play Billing`, `WebSocket`, `SDP`, `pq:`), dan `UPPER_SNAKE_CASE` ke pesan ramah terlokalisasi, sementara tetap meneruskan pesan validasi bisnis backend yang ramah (mis. `"Username sudah digunakan"`).
  - Unit test `error-normalizer.test.js` lulus 100%.
- **Verification**: `cd mobile && node scripts/test/error-normalizer.test.js && npx tsc --noEmit`

#### Task 1.2 — Mobile `apiClient` & `ApiError` Hardening + Unit Test
- **Files (3)**:
  - `mobile/src/api/types.ts`
  - `mobile/src/api/client.ts`
  - `mobile/scripts/test/api-client-error-sanitization.test.js` *(new)*
- **Acceptance Criteria**:
  - `client.ts` tidak lagi memasukkan `responseText` non-JSON (HTML 502/503/504) ke `data.message`.
  - `client.ts` membedakan `timedOut` (`status: 408`) vs `callerAborted` (`status: 0, code: 'REQUEST_ABORTED'`).
  - `status: 0` offline TIDAK pernah menyalin `err.message` (`"Network request failed"`).
  - `!response.ok` TIDAK pernah menghasilkan `"Server merespons dengan status XXX"` atau `"Request Error"`; semua `ApiError` mengisi `detail` dan `message` yang sudah disanitasi.
  - Legacy guard: `api-cancellation.test.js` tetap PASS tanpa regresi.
- **Verification**: `cd mobile && node scripts/test/api-cancellation.test.js && node scripts/test/api-client-error-sanitization.test.js && npx tsc --noEmit`

---

### Milestone 2: Mobile Non-`apiClient` Transports, SDKs & Helper Utils

#### Task 2.1 — Media Upload (`media.ts`) & Video Prep (`videoPrep.ts`) Hardening
- **Files (3)**:
  - `mobile/src/api/media.ts`
  - `mobile/src/services/videoPrep.ts`
  - `mobile/scripts/test/media-upload-error.test.js` *(new)*
- **Acceptance Criteria**:
  - Hapus seluruh string `(status ${...})` dan kebocoran `Network request failed` / Java OkHttp exception di `uploadMedia` & `uploadVideo`.
  - Perbaiki bug `streamErr` catch di `media.ts`: error dari `apiClient` (`status` defined) atau kegagalan jaringan langsung dilempar ulang sebagai pesan ramah tanpa membaca file penuh ke RAM atau mengulang request tiket.
  - `videoPrep.ts` membungkus `FileSystem.getInfoAsync` & `VideoThumbnails.getThumbnailAsync` dalam `try/catch` → `VideoPrepError`.
- **Verification**: `cd mobile && node scripts/test/media-upload-error.test.js && npx tsc --noEmit`

#### Task 2.2 — Native SDKs: VideoPlayer, LiveKit, WebRTC, Play Billing, WebView, Audio, Notifications
- **Files (6 — dipisah menjadi 2 sub-batch 4+4 bila perlu agar tetap rapi)**:
  - Batch 2.2a (Media/Live/Voice): `mobile/src/components/VideoPlayerModal.tsx`, `mobile/src/components/live/LiveMediaViewport.tsx`, `mobile/src/hooks/useLiveBroadcast.ts`, `mobile/src/context/VoiceRoomContext.tsx`, `mobile/src/components/feed/OfficialMediaPlayer.tsx`
  - Batch 2.2b (Call/Billing/Input/Notif): `mobile/src/context/CallContext.tsx`, `mobile/src/services/webrtcService.ts`, `mobile/src/services/starBilling.ts`, `mobile/src/components/ChatInputBar.tsx`, `mobile/src/components/NotificationSettingsModal.tsx`
- **Acceptance Criteria**:
  - `VideoPlayerModal` tidak pernah menginterpolasi `error.message` ExoPlayer/AVPlayer.
  - `LiveMediaViewport`, `useLiveBroadcast`, `VoiceRoomContext` menyanitasi error LiveKit/FGS.
  - `OfficialMediaPlayer` memiliki `renderError` ramah + tombol "Coba lagi" (tidak menampilkan halaman Chromium `net::ERR_INTERNET_DISCONNECTED`).
  - `CallContext` & `webrtcService` tidak menyebut `WebSocket`/`SDP`/`WebRTC`; `prepareCall` membedakan error offline vs `follow.restricted`.
  - `starBilling.ts` menangkap error `expo-iap` di `ensureBilling`, `loadStarPrices`, `buyStars` → user cancel diam / offline & unavailable ramah.
  - `ChatInputBar` & `NotificationSettingsModal` tidak membocorkan raw `err.message`.
- **Verification**: `cd mobile && npx tsc --noEmit && npm run test:unit`

#### Task 2.3 — Error Helper Utils & Root Deep Link (`App.tsx`)
- **Files (5)**:
  - `mobile/src/utils/googleErrors.ts`
  - `mobile/src/utils/verificationUi.ts`
  - `mobile/src/utils/groupOwnership.ts`
  - `mobile/src/services/linkedDevices.ts`
  - `mobile/App.tsx`
- **Acceptance Criteria**:
  - `googleErrors.ts` menangani `408`, `>=500`, dan memakai `getUserErrorMessage` pada fallback.
  - `verificationUi.ts`, `groupOwnership.ts`, `linkedDevices.ts` memakai `getUserErrorMessage`.
  - `App.tsx` deep link profil & `/g/...` menampilkan judul jaringan ramah saat `isNetworkOrServerError(err)` (bukan *"Profil/Tautan Tidak Ditemukan"*).
- **Verification**: `cd mobile && npx tsc --noEmit && npm run test:unit`

---

### Milestone 3: Mobile Offline UX & Screen Error Cleanup

#### Task 3.1 — `GroupInfoScreen.tsx` (1 file >1000 baris — dedicated task)
- **Files (1)**:
  - `mobile/src/screens/GroupInfoScreen.tsx`
- **Acceptance Criteria**:
  - Semua `catch` (`loadGroupData`, avatar, invite share, member actions) memakai `getUserErrorMessage`.
  - Ketika gagal muat awal (`!group && errorMessage`), tampilkan **empty/error state offline yang rapi dengan tombol "Coba lagi"** (bukan placeholder rusak `"Grup · 0 anggota"` + banner merah teknis).
  - Ketika `group` sudah ada dan refresh gagal, tampilkan banner ramah + tombol "Coba lagi".
- **Verification**: `cd mobile && npx tsc --noEmit && npm run test:unit`

#### Task 3.2 — `GroupSettingsScreen.tsx` & Layar Offline UX Bermasalah
- **Files (5)**:
  - `mobile/src/screens/GroupSettingsScreen.tsx`
  - `mobile/src/screens/NewChatScreen.tsx`
  - `mobile/src/components/PostCommentsModal.tsx`
  - `mobile/src/screens/LiveManagementScreen.tsx`
  - `mobile/src/components/DeviceTransferModal.tsx`
- **Acceptance Criteria**:
  - `GroupSettingsScreen`: gagal memuat `getGroupDetails` menampilkan error state ramah + tombol "Coba lagi" (tidak menelan error dan merender form setengah mati); semua aksi simpan/toggle memakai `getUserErrorMessage`.
  - `NewChatScreen`: jika semua pencarian ditolak karena offline/server, tampilkan pesan koneksi + tombol coba lagi (bukan "tidak ditemukan").
  - `PostCommentsModal`: tambah state `loadError` + tombol "Coba lagi" saat gagal muat komentar offline (bukan "Belum ada komentar").
  - `LiveManagementScreen`: tambah inline `loadError` + tombol "Coba lagi" (tidak hanya popup + tab kosong 0).
  - `DeviceTransferModal`: hapus duplikasi error (`setErrorMsg` + `showAlert` bersamaan) & pakai `getUserErrorMessage`.
- **Verification**: `cd mobile && npx tsc --noEmit && npm run test:unit`

#### Task 3.3 — Audit & Sanitasi Sisa Layar/Modal Mobile (3 sub-batch ≤6 file)
- **Batch 3.3a (Chat & Auth — 6 files)**:
  - `mobile/src/screens/ChatScreen.tsx` *(hanya catch error handling, bedah terarah)*
  - `mobile/src/screens/LoginScreen.tsx`
  - `mobile/src/screens/RegisterScreen.tsx`
  - `mobile/src/screens/UserProfileScreen.tsx`
  - `mobile/src/components/KeyConflictModal.tsx`
  - `mobile/src/screens/InviteScreen.tsx`
- **Batch 3.3b (Group Modals & Memory — 6 files)**:
  - `mobile/src/screens/NewGroupScreen.tsx`
  - `mobile/src/components/EditGroupInfoModal.tsx`
  - `mobile/src/components/GroupPreviewModal.tsx`
  - `mobile/src/components/SubGroupListModal.tsx`
  - `mobile/src/components/memory/memoryDraftTarget.ts`
  - `mobile/src/components/memory/MemoryArchiveModal.tsx` (+ `MemoryDetailView.tsx`, `MemoryReviewView.tsx`)
- **Batch 3.3c (Feed, Profile, Stars, Pro, Verification, Game — 6 files)**:
  - `mobile/src/components/EditProfileModal.tsx`
  - `mobile/src/components/CreatePostModal.tsx`
  - `mobile/src/components/ReportModal.tsx`
  - `mobile/src/screens/StarsScreen.tsx`
  - `mobile/src/components/pro/ProPlanModal.tsx`
  - `mobile/src/hooks/useGameToday.ts` (+ `GameLeaderboard.tsx`, `VerificationApplyModal.tsx`, `InviteLinkSection.tsx`, `PaidGroupSection.tsx`)
- **Acceptance Criteria**: Seluruh ekspresi UI error memakai `getUserErrorMessage(...)` sehingga tidak ada lagi `err?.detail || err?.message` mentah yang bisa meloloskan error teknis.
- **Verification**: `cd mobile && npx tsc --noEmit && npm run test:unit`

---

### Milestone 4: Frontend Web (`frontend/`) Error Normalization

#### Task 4.1 — Web Error Normalizer & Core API Clients
- **Files (6)**:
  - `frontend/lib/errorNormalizer.ts` *(new)*
  - `frontend/lib/api.ts`
  - `frontend/lib/follows.ts`
  - `frontend/lib/admin-api.ts`
  - `frontend/lib/adminAnnouncements.ts`
  - `frontend/lib/pushNotification.ts`
- **Acceptance Criteria**:
  - `apiRequest`, `fetchUploadTicket`, `uploadMedia`, `uploadVideo` tidak pernah mengembalikan `"Failed to fetch"`, `"Load failed"`, `"NetworkError"`, `"status XXX"`, atau kode `UPPER_SNAKE_CASE`.
  - `follows.ts` (`contactErrorText`), `admin-api.ts`, `adminAnnouncements.ts`, `pushNotification.ts` semua melewati `getWebErrorMessage` / `mapHttpErrorMessage`.
- **Verification**: `cd frontend && npm run build`

#### Task 4.2 — Web Chat, VoiceRecorder, Transfer & Modals Cleanup
- **Files (6)**:
  - `frontend/app/chat/page.tsx` *(targeted error catch edits)*
  - `frontend/app/chat/VoiceRecorder.tsx`
  - `frontend/app/chat/DeviceTransferModal.tsx`
  - `frontend/app/chat/DeviceConflictModal.tsx`
  - `frontend/app/chat/MessageInput.tsx`
  - `frontend/app/chat/GroupInfoDrawer.tsx` (+ `frontend/app/transfer/page.tsx`, `frontend/app/chat/ProfileModal.tsx`)
- **Acceptance Criteria**:
  - `handleSaveEdit`, `handleAcceptCall`, `handlePinMessage` (dengan `AbortController` 15s), `VoiceRecorder`, `DeviceTransferModal` (hapus raw `Device busy`/ZXing), `DeviceConflictModal`, `MessageInput`, `transfer/page.tsx`, `ProfileModal` semuanya melalui `getWebErrorMessage`.
  - `GroupInfoDrawer` menampilkan pesan ramah + tombol "Coba lagi" saat gagal muat grup.
- **Verification**: `cd frontend && npm run build`

---

### Milestone 5: Backend Go (`backend/internal/api/`) Catch-All Sanitizing

#### Task 5.1 — Backend `error_sanitize.go` & Catch-All Handler Hardening + Unit Test
- **Files (6)**:
  - `backend/internal/api/error_sanitize.go` *(new)*
  - `backend/internal/api/error_sanitize_test.go` *(new)*
  - `backend/internal/api/memory_handler.go`
  - `backend/internal/api/connection_handler.go`
  - `backend/internal/api/chat_handler.go`
  - `backend/internal/api/group_handler.go` (+ `backend/internal/api/auth_handler.go`)
- **Acceptance Criteria**:
  - Seluruh catch-all `err.Error()` yang berisiko membocorkan error SQL (`pq:`, `pgx:`, `sql:`, `gagal query/scan/insert`, `context deadline exceeded`) dibungkus `safePublicError(err, fallback)` (detail asli di-`log.Printf` di server).
  - Semua sentinel error & kontrak status HTTP yang ada tetap 100% kompatibel dengan unit test backend.
  - `go vet ./... && go test -count=1 ./...` lulus 100%.
- **Verification**: `cd backend && go vet ./... && go test -count=1 ./...`

---

### Milestone 6: Regression Guard, Full Verification & Self-Review

#### Task 6.1 — Regression Guard Test & Full Multi-Repo Gate
- **Files (1)**:
  - `mobile/scripts/test/error-leak-guard.test.js` *(new)*
- **Acceptance Criteria**:
  - Static regression test memverifikasi tidak ada pola kebocoran (`err.message` di `client.ts` catch offline, `responseText` mentah di `client.ts`, `${error.message}` di `VideoPlayerModal.tsx`, `status ${...}` di `media.ts`, `WebSocket` di `CallContext.tsx`, `renderError` hadir di `OfficialMediaPlayer.tsx`).
  - Seluruh gate lulus:
    1. `cd mobile && npx tsc --noEmit && npm run test:unit`
    2. `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh`
    3. `cd frontend && npm run build`
    4. `cd backend && go vet ./... && go test -count=1 ./...`
  - Self-review multi-axis + laporan akhir + peringatan deploy VPS (karena ada perubahan `backend/`).
