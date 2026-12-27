# AI Context — Obrolan Suara di Dalam Grup (*Group Voice Room*)

> **Rencana Aktif:** Implementasi End-to-End Group Voice Room (Backend Go + Web Admin `/admin/voice` + Mobile Android)  
> **Target Eksekutor:** Model standar / lebih kecil (mis. Gemini Hydrogen Medium) pada sesi baru tanpa menebak-nebak kontrak.  
> **Branch Wajib:** `dev` (DILARANG bekerja atau commit di `main`).  
> **Rujukan Spesifikasi Final:** [`../../backlog/GROUP_VOICE_ROOM.md`](../../backlog/GROUP_VOICE_ROOM.md)

---

## 1. Batas Codebase & Arsitektur Modul

| Lapisan | Lokasi Utama | Peran |
|---|---|---|
| **Backend Go** | `backend/internal/voice/` *(baru)*, `backend/internal/store/voice_*.go` *(baru)*, `backend/internal/api/*voice*.go` *(baru)*, `backend/internal/worker/voice_lifecycle_worker.go` *(baru)*, `backend/internal/ws/voice_broadcast.go` *(baru)* | Domain mandiri (terpisah dari `internal/live/` agar Live Video tidak regresi), berbagi `live.LiveMediaProvider` (`LiveKitProvider`), `store.StarStore`, `store.EntitlementStore`, dan webhook `/api/webhooks/livekit`. |
| **Web Admin (Next.js)** | `frontend/lib/adminVoice.ts` *(baru)*, `frontend/app/admin/voice/page.tsx` *(baru)*, `frontend/app/admin/AdminShell.tsx` | Menu sidebar terpisah `/admin/voice` di bawah Live Streaming. **Web chat client tidak diimplementasikan di V1.** |
| **Mobile Android (Expo RN)** | `mobile/src/api/voice.ts`, `mobile/src/utils/voiceSession.ts`, `mobile/src/utils/activeMediaLock.ts`, `mobile/src/services/voiceMediaPermissions.ts`, `mobile/src/context/VoiceRoomContext.tsx`, `mobile/src/components/voice/*`, `mobile/src/screens/VoiceRoomScreen.tsx` | Audio-only LiveKit + Menu Kipas header + Sticky Banner + In-Chat Card + Dark Studio Dual-Mode Screen + Global Top Push-Down Mini-Bar + Android 11–16+ Permission Guardrail. |

---

## 2. Jebakan Kritis (*Gotchas & Traps*) yang Wajib Dipatuhi

1. **Test Harness Mobile (`mobile/scripts/test/_harness.js`):**
   - `_harness.js` hanya mem-mock `react-native` sebagai `{ Platform: { OS: 'android' } }`.
   - **WAJIB:** File pure util yang diuji unit (`mobile/src/utils/voiceSession.ts` dan `mobile/src/utils/activeMediaLock.ts`) **DILARANG mengimpor `react-native`** atau modul Expo native.
2. **Batas Kolom `messages.file_name` adalah `VARCHAR(255)`:**
   - Di `backend/internal/store/sql.go`, `messages.media_type` bertipe `VARCHAR(32)` dan `messages.file_name` bertipe `VARCHAR(255)`.
   - **WAJIB:** Kartu undangan di chat memakai `MediaType = "voice_room_card"` (15 karakter), `Content = "Podcast: <judul>"` atau `"Meeting: <judul>"` (kolom `TEXT`, aman untuk APK lama, Web, dan push notification), dan `FileName` berisi JSON super-ringkas **`<= 220` byte** (tanpa duplikasi judul!). Jangan pernah menyimpan judul panjang ke `file_name`.
3. **Android 14+ (API 34–36) `SecurityException` pada FGS `microphone`:**
   - Memanggil `startForeground(..., FOREGROUND_SERVICE_TYPE_MICROPHONE)` atau `setMicrophoneEnabled(true)` saat `RECORD_AUDIO` belum `granted` akan langsung membuat aplikasi **Force Close**.
   - **WAJIB:** Host wajib lolos `requireVoiceMicPermission()` *sebelum* `POST /api/groups/{groupId}/voice-rooms`. Peserta *listener* (Mode Podcast atau Mode Meeting default *muted*) **boleh masuk mendengarkan tanpa izin mikrofon**, dan aplikasi **DILARANG** menyalakan FGS `microphone` sampai `RECORD_AUDIO` benar-benar `granted` (saat user klik `Unmute` atau diberi izin bicara *Raise Hand*).
   - **0 Izin Kamera:** Voice Room **tidak pernah** memanggil `Camera.requestCameraPermissionsAsync()`.
4. **Kompatibilitas Ganda SQLite & PostgreSQL (`backend/internal/store/`):**
   - Semua query SQL wajib lewat helper `rebind` (`?` ➔ `$1, $2` pada driver `postgres` / `pgx`), menggunakan `FOR UPDATE` hanya saat `s.driver == "postgres"` / `pgx` (SQLite tidak mendukung `SELECT ... FOR UPDATE`), dan DDL `CREATE TABLE IF NOT EXISTS` wajib kompatibel di kedua driver (lihat pola `live_sessions` di `backend/internal/store/sql.go:845`).
5. **Kompatibilitas Mundur `live.LiveMediaProvider`:**
   - Menambah field opsional `CanPublishSources []string` pada `live.TokenRequest` (diabaikan bila kosong) dan menambah metode opsional atau overload tanpa mengubah signature lama yang dipakai `backend/internal/live/*_test.go`.
6. **Aturan UI Mobile (`AGENTS.md`):**
   - Modal bottom sheet (`CreateVoiceRoomModal`, `VoiceTicketSheet`, `VoiceRaiseHandSheet`) wajib **flush-bottom** (`statusBarTranslucent={true}`, KAV `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}`, `paddingBottom: Math.max(insets.bottom, spacing.lg)`).
   - Header layar (`VoiceRoomScreen`, `ChatScreen`) wajib di luar `KeyboardAvoidingView`.
   - Kontras tombol terang (`variant="secondary"` / putih) wajib teks gelap (`colors.textPrimary`).
   - Animasi memakai `useNativeDriver: true`; dilarang memakai `LayoutAnimation`.
7. **Keamanan & Finansial (`wuzz-chat-security`):**
   - Eksklusif tenant `'default'` (`claims.TenantID == "" || claims.TenantID == "default"`).
   - Seluruh sakelar di `voice_room_settings` **fail-closed (`false`) secara default**.
   - Audio-only wajib dipaksa di server lewat JWT LiveKit `canPublishSources: ["microphone"]`.
   - Pembelian tiket & perpanjangan durasi wajib atomik dalam transaksi DB + `Idempotency-Key` (`1..100` char) + cek `star_debts == 0` (`ensureNoDebtTx`).
   - Perpanjangan durasi masuk **100% pendapatan platform** (**0 baris `creator_earnings`**); pembelian tiket masuk `creator_earnings` ke `creator_id` pemilik grup.

---

## 3. Daftar File Terlarang Diubah (*Global Do-Not-Touch*)

- `backend/internal/live/service.go`, `backend/internal/live/stage_service.go`, `backend/internal/live/monetization_service.go`, `backend/internal/store/live_store.go`, `backend/internal/store/live_monetization.go` (jangan ubah logika Live Video yang sudah stabil di produksi!).
- `mobile/src/screens/LiveRoomScreen.tsx`, `mobile/src/components/live/*` (Live Video harus tetap 100% utuh).
- `mobile/android/app/src/main/AndroidManifest.xml`, `mobile/app.json`, `mobile/package.json` (**0 dependensi native baru & 0 izin Android/Play Console baru!**).
- `frontend/app/chat/*` (Web client join di luar cakupan V1).

---

## 4. Perintah Verifikasi Standar

- **Backend Go:**
  ```bash
  cd backend && go vet ./... && go test -v ./internal/voice/... ./internal/store/... ./internal/live/... ./internal/api/... ./internal/worker/...
  cd backend && go test ./...
  ```
- **Web Admin (Next.js):**
  ```bash
  cd frontend && npx tsc --noEmit && npm run build
  ```
- **Mobile Android (TypeScript + Unit Tests):**
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  ```
- **Baseline Security Scan:**
  ```bash
  bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
  ```
