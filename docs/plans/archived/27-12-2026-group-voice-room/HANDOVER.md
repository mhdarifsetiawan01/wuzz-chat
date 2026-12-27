# Handover — Obrolan Suara di Dalam Grup (*Group Voice Room*)

> **Status Handover:** `SIAP EKSEKUSI DARI TASK 1` (Rencana & desain sudah 100% dikunci 27 Desember 2026)  
> **Target Model Sesi Baru:** Gemini Hydrogen Medium (atau model setara/lebih tinggi)  
> **Branch Wajib:** `dev` (verifikasi `git branch --show-current` sebelum menyentuh file apa pun!)

---

## 1. Prompt Siap Pakai untuk Sesi Baru (Copy-Paste)

Salin prompt berikut untuk memulai sesi baru bersama Gemini Hydrogen Medium:

```text
Baca dokumen rencana aktif di docs/plans/active/ (AI_CONTEXT.md, IMPLEMENTATION_SUMMARY.md, IMPLEMENTATION_PLAN.md, IMPLEMENTATION_PROGRESS.md, DECISION_LOG.md, HANDOVER.md) serta spesifikasi di docs/plans/backlog/GROUP_VOICE_ROOM.md.

Pastikan branch aktif adalah `dev` (jangan pernah bekerja di `main`).
Kerjakan fitur Obrolan Suara di Dalam Grup (Group Voice Room) secara berurutan mulai dari Task 1 sampai Task 12 mengikuti kontrak, batas file, dan Do-Not-Touch List yang tertulis di IMPLEMENTATION_PLAN.md.

Aturan wajib selama eksekusi:
1. Perbarui status checklist di docs/plans/active/IMPLEMENTATION_PROGRESS.md setiap menyelesaikan satu task.
2. Jalankan verifikasi otomatis di setiap task dan setiap Checkpoint (Backend `go vet && go test ./...`, Web Admin `npx tsc --noEmit && npm run build`, Mobile `npx tsc --noEmit && npm run test:unit`, serta `security-scan.sh`).
3. Perhatikan khusus guardrail izin Android 11–16+ (`voiceMediaPermissions.ts`): 0 izin kamera, preflight wajib Host sebelum buat sesi, graceful listen-only untuk peserta (DILARANG memanggil FGS microphone / setMicrophoneEnabled sebelum RECORD_AUDIO granted agar tidak force close di Android 14+).
4. JANGAN lakukan `git commit`, `git push`, merge ke `main`, atau deploy VPS sebelum saya meninjau dan menyatakan "selesai".
5. Setelah semua 12 task & seluruh test suite lulus 100%, laporkan ringkasan perubahan, bukti hasil test, dan peringatan deploy VPS kepada saya.
```

---

## 2. Urutan Eksekusi Ringkas

1. **Verifikasi awal:** `git branch --show-current` (wajib `dev`) & baca `AI_CONTEXT.md` + `IMPLEMENTATION_PLAN.md`.
2. **Fase 1 (Backend Foundation & Domain):** Task 1 ➔ Task 2 ➔ Task 3 ➔ **Checkpoint 1**.
3. **Fase 2 (Backend API, WS & Wiring):** Task 4 ➔ Task 5 ➔ **Checkpoint 2** (`go vet && go test ./...`).
4. **Fase 3 (Web Admin `/admin/voice`):** Task 6 ➔ **Checkpoint 3** (`frontend tsc && npm run build`).
5. **Fase 4 (Mobile Android):** Task 7 ➔ Task 8 ➔ Task 9 ➔ Task 10 ➔ Task 11 ➔ Task 12 ➔ **Checkpoint 4** (Full test suite + `security-scan.sh`).
6. **Berhenti & Lapor ke Pengguna:** Tampilkan ringkasan perubahan, bukti lulus seluruh test, peringatan deploy backend VPS, dan tanyakan konfirmasi `"selesai"`.

---

## 3. Daftar Periksa Kritis (*Zero-Bug Traps*)

- [ ] `messages.file_name` berbatas `VARCHAR(255)` ➔ JSON In-Chat Voice Card wajib `<= 220` byte (judul di kolom `content`).
- [ ] `mobile/src/utils/voiceSession.ts` & `activeMediaLock.ts` wajib **0 import `react-native`** agar lulus `npm run test:unit` (`_harness.js`).
- [ ] SQLite tidak mendukung `SELECT ... FOR UPDATE` ➔ tambahkan `FOR UPDATE` hanya untuk driver Postgres (`pgx`/`postgres`).
- [ ] Perpanjangan durasi (`voice_duration_extend`) wajib **0 baris `creator_earnings`** (100% platform) & validasi `base + extended + step <= voice_max_total_duration_minutes`.
- [ ] `VoiceRoomScreen` tombol Back Android (`onRequestClose`) wajib memanggil `minimizeRoom()` (bukan memutus audio!).
- [ ] `CreateVoiceRoomModal`, `VoiceTicketSheet`, `VoiceRaiseHandSheet` wajib *flush-bottom* (`statusBarTranslucent`, KAV `behavior="height"` Android, `paddingBottom: Math.max(insets.bottom, spacing.lg)`).
- [ ] Jangan sentuh `LiveRoomScreen.tsx`, `backend/internal/live/service.go`, `AndroidManifest.xml`, `app.json`, atau `mobile/package.json`.

---

## 4. Bukti Verifikasi (Diisi oleh Eksekutor & Hasil Audit Remediation)

- **Branch:** `dev` (terverifikasi via `git branch --show-current`)
- **Backend Go (`cd backend && go vet ./... && go test -count=1 ./...`):** PASS 100% seluruh paket termasuk `internal/live`, `internal/store`, `internal/voice`, `internal/worker`, `internal/api`, `internal/app`, `internal/ws` + seluruh tes regresi pasca-audit (Twirp `MICROPHONE` uppercase, `RaiseHand` authz/kick/rate-limit, `SwitchMode` demote ke listener, `BuyTicket` anti-kick, 2-way mutual exclusion `LiveStore`, partial PATCH admin, `LEFT JOIN users` display_name, UTF-8 rune truncate).
- **Web Admin (`cd frontend && node scripts/test/admin-voice.cjs && npx tsc --noEmit && npm run build`):** PASS 0 error TS; 32/32 rute termasuk `/admin/voice` ter-build sukses + proteksi double-click force-end.
- **Mobile Android (`cd mobile && npx tsc --noEmit && npm run test:unit`):** PASS 0 error TS; `76/76` berkas uji lulus + fix `VoiceRoomScreen` nama peserta asli, `activeByGroup` live WS sync, `RoomEvent.Disconnected` cleanup, extend strip `00:00` guard, dan optimasi re-render `ChatScreen`.
- **Security Baseline (`bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`):** `PASS=10 WARN=1 FAIL=0`.
