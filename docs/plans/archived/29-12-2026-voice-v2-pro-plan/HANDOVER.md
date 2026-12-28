# Turnkey Handover — Voice Room V2 & Paket PRO Self-Service

> **Status:** `READY_FOR_EXECUTION_AFTER_APPROVAL`
> Dokumen ini dirancang agar model standar/menengah (Medium/Flash) dapat langsung mengeksekusi dari **Task 1 → Task 13** di sesi baru tanpa menebak-nebak.

## 1. Perintah Wajib Sebelum Memulai Task 1
```bash
git branch --show-current   # WAJIB 'dev' (JANGAN di 'main')
git status -s
```
Baca singkat `IMPLEMENTATION_PLAN.md` & `IMPLEMENTATION_PROGRESS.md` sebelum mengeksekusi tiap task, lalu update `[ ]` → `[/]` → `[x]` di `IMPLEMENTATION_PROGRESS.md` seiring progres.

## 2. Urutan Eksekusi Copy-Pasteable (Sequential by Dependency)
1. **Phase 1 (Backend Hybrid + Voice V2):** Task 1 → Task 2 → Task 3 → Task 4 → **Checkpoint 1**:
   ```bash
   cd backend && go vet ./... && go test -count=1 ./internal/voice/... ./internal/store/... ./internal/api/... ./internal/live/...
   ```
2. **Phase 2 (Backend Paket PRO Dual-Payment + Mid-Session Upgrade):** Task 5 → Task 6 → Task 7 → **Checkpoint 2**:
   ```bash
   cd backend && go vet ./... && go test -count=1 ./...
   ```
3. **Phase 3 (Web Admin `/admin/voice` & `/admin/plans`):** Task 8 → Task 9 → **Checkpoint 3**:
   ```bash
   cd frontend && node scripts/test/admin-voice.cjs && npx tsc --noEmit && npm run build
   ```
4. **Phase 4 (Mobile Standby/Opus DTX/Anti-Zombie + Member Voice Permission + PRO Checkout):** Task 10 → Task 11 → Task 12 → Task 13 → **Checkpoint 4**:
   ```bash
   cd mobile && npx tsc --noEmit && npm run test:unit
   bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
   ```

## 3. Jebakan & Gotchas Penting (Sudah Diverifikasi Saat Planning)
1. **Web Admin TIDAK Pakai Tailwind!** Jangan pernah pakai kelas `bg-*`, `flex`, `p-4`, `rounded-*` di `frontend/app/admin/*`. Selalu gunakan kelas `.adm-*` & variabel `--adm-*` dari `frontend/app/admin/admin.css`. Voice admin lib ada di `frontend/lib/adminVoice.ts` dan test di `frontend/scripts/test/admin-voice.cjs`.
2. **`STAR_PRODUCT_PREFIX = 'star_'` di `mobile/src/services/starBilling.ts`:** SKU Google Play Paket PRO **WAJIB** diawali `star_` (bawaan: `star_pro_30d`) agar listener & recovery `expo-iap` tidak mengabaikannya.
3. **Unicast Token via `hub.NotifyUser` (Bukan `BroadcastRoom`!):** Di `backend/internal/ws/voice_broadcast.go`, event `voice_media_wake` berisi token LiveKit personal — WAJIB kirim via `hub.NotifyUser(ev.TargetUserID, msg)` agar tetap sampai meski Host sedang meminimalkan room di layar lain DAN tidak pernah bocor ke anggota grup lain.
4. **Jangan Panggil `liveForegroundService` / FGS `microphone` Saat Mode Standby:** Android 14–16 akan melempar `SecurityException` atau boros baterai bila FGS mic menyala saat LiveKit belum terhubung. FGS mic hanya boleh aktif saat `media_state === 'live'` dan izin `RECORD_AUDIO` granted.
5. **Webhook Signature Conflict:** `backend/internal/api/live_handler.go` sebelumnya memverifikasi `voiceVerifier` di dalam `/api/webhooks/livekit`. Wajib dipisah ke `/api/webhooks/livekit-voice` ketika `VOICE_LIVEKIT_*` berbeda dari `LIVEKIT_*` agar webhook Live Video Cloud tidak pernah gagal verifikasi.
6. **`decodeMemberPerms` Default Inheritance (`StartVoiceRoom: true`):** Di `backend/internal/store/group_permissions.go`, `DefaultMemberPermissions()` dipanggil sebelum `json.Unmarshal`. Jadi menambahkan `StartVoiceRoom: true` (`json:"start_voice_room"`) otomatis mengaktifkan **Meeting & Podcast gratis** untuk semua grup lama tanpa `ALTER TABLE` — pastikan `is_paid: true` tetap ditolak `403` untuk role `member`!
7. **`GroupHeaderFanMenu.tsx` Tidak Perlu Ubah Props:** `GroupHeaderFanMenuProps` sudah memakai `canStartLive` (Live only) dan `canStartVoice` (Meeting & Podcast). Cukup hitung `canStartGroupVoice` di `ChatScreen.tsx` mencakup `memberPerms.start_voice_room`, dan kirim `canCreatePaidVoice` (hanya Owner/Admin) ke `CreateVoiceRoomModal.tsx`.
8. **Port `3478` di VPS Sudah Dipakai `wuzz-coturn`:** Di `backend/ops/livekit-voice/livekit.yaml.example`, set `turn.enabled: false` (jangan bind port `3478`), gunakan UDP mux `7882` + TCP `7881` + Nginx TLS `443 → 127.0.0.1:7880`.
9. **`ChatScreen.tsx` Berukuran >3.000 Baris:** Baca hanya range sekitar `GroupHeaderFanMenu` (sekitar baris `2955–2985`) dan bagian kalkulasi `canStartGroupVoice`; jangan baca seluruh berkas.
10. **Test Harness Patterns:**
    - Backend Go: memakai SQLite in-memory (`store.NewSQLMessageStore("sqlite://:memory:")` + `mock_provider.go`), pastikan semua query kompatibel SQLite & PostgreSQL (`s.q(...)` placeholder rewriter).
    - Frontend: pure Node `.cjs` test script (`node scripts/test/admin-voice.cjs`).
    - Mobile: `npm run test:unit` (unit tests di `mobile/src/utils/__tests__/`).

## 4. Prompt Copy-Paste Siap Pakai untuk Sesi Baru (Gemini Hydrogen Medium)
Salin prompt ini langsung di sesi baru:
> *"Eksekusi rencana aktif di `docs/plans/active/IMPLEMENTATION_PLAN.md` dan `docs/plans/active/HANDOVER.md` pada branch `dev` mulai dari Task 1 sampai Task 13 secara berurutan. Pastikan setiap Checkpoint (1–4) lulus 100%, update `docs/plans/active/IMPLEMENTATION_PROGRESS.md` setiap selesai task, dan JANGAN commit/push/deploy sebelum seluruh verifikasi lulus dan saya mengonfirmasi 'selesai'."*
