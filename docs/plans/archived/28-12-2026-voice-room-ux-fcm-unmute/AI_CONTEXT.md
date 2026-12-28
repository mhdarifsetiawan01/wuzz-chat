# AI Context — Voice Room UI/UX Polish & FCM Notification Fix

- **Repository**: `wuzz-chat` (monorepo: `backend/` Go, `mobile/` Expo React Native)
- **Active Branch**: `dev` (STRICT: dilarang bekerja/commit di `main`)
- **Scope**:
  1. **Mobile Chat List (`RecentChatsScreen` + `ChatListItem`)**: Adopsi gaya WhatsApp untuk status aktif Meeting & Podcast di daftar chat, hilangkan pill `AUDIO`, perbaiki badge `Group` terpotong, dan hilangkan prefix `System:` pada preview `voice_room_card`.
  2. **Mobile Global Mini Bar (`GlobalVoiceMiniBar` + `App.tsx`)**: Hilangkan double safe-area top gap saat Meeting/Podcast di-minimize menggunakan pola `SafeAreaInsetsContext.Provider`, lokalisasi teks i18n, perjelas countdown timer, dan tambah affordance tap-to-return.
  3. **Backend & Mobile FCM Push Notifications (`push.go`, `wire.go`, `notificationBackgroundTask.ts`)**: Perbaiki bug FCM untuk Meeting & Podcast yang sebelumnya mengirim title `"Sistem"` dan body `"📎 Mengirim lampiran"`, menjadi title = nama grup (mis. `"Ruang Kreator Demo"`) dan body = `"🎙️ Meeting dimulai: <judul>"` / `"🎧 Podcast dimulai: <judul>"` yang kompatibel untuk APK baru maupun APK lama.
  4. **Backend & Mobile Unmute All + Meeting Raise-Hand Banner (`voice_store.go`, `moderation.go`, `voice_handler.go`, `voice.ts`, `VoiceRoomContext.tsx`, `VoiceRoomScreen.tsx`)**: Tambah aksi `POST /api/voice-rooms/{id}/unmute-all`, toggle tombol `Mute All` ⇄ `Unmute All` di dock Host, serta tampilkan banner antrean angkat tangan di mode Meeting saat ada peserta yang angkat tangan.
- **Out-of-Scope / Do Not Touch**:
  - Skema database SQL / migrasi (tidak ada perubahan tabel/kolom; hanya query `UPDATE` kolom eksisting `is_muted_by_host` & `hand_raised`).
  - Protokol kuota durasi, billing Star, dan admin web (`/admin/voice`).
  - File `docs/plans/active/FOLLOW_*`.
- **Constraints**:
  - Backend berubah ➔ setelah selesai wajib ingatkan user tentang deploy VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`), JANGAN jalankan deploy tanpa izin tertulis.
  - Testing wajib: `go test ./...` di `backend/`, `npx tsc --noEmit` & `npm run test:unit` di `mobile/`.
