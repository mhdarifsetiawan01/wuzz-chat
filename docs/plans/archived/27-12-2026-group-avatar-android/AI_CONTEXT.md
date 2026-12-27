# AI_CONTEXT.md — Ganti & Hapus Foto Grup di Android

> **Status:** Rencana siap dieksekusi (belum ada perubahan kode). Menunggu persetujuan pengguna untuk mulai Task 1.
> **Target Pelaksana:** Dirancang agar dapat dieksekusi deterministik oleh model standar / lebih kecil (mis. Gemini Hydrogen Medium / Flash) di sesi baru tanpa menebak-nebak kontrak.

---

## 1. Batasan Repositori & Branch Kerja
- **Workspace Root:** `/home/bms-del112/BMS/personal-project/wuzz-chat`
- **Branch Kerja WAJIB:** `dev` (atau feature branch dari `dev`). **DILARANG KERAS** mengedit atau commit di `main`.
- **Komponen yang Disentuh:**
  - `backend/` — Go 1.26+ (Modular Monolith DDD: `internal/api`, `internal/app`, `internal/group`, `internal/store`, `internal/ws`).
  - `mobile/` — React Native Expo + TypeScript (`src/api`, `src/services`, `src/components`, `src/screens`, `src/context`, `src/i18n`, `scripts/test`).
  - `docs/` — Sinkronisasi domain, OpenAPI (2 salinan identik!), progress, dan backlog.
- **Komponen yang TIDAK Disentuh (Do-Not-Touch Global):**
  - `frontend/` (web chat & admin dashboard tidak diubah; cukup jalankan `npm run build` di akhir sebagai sanity check jika perlu, dan pastikan kompatibilitas `POST/PATCH /api/groups` tetap utuh).
  - Skema tabel DB (`migrations` / `ALTER TABLE`): **0 migrasi DB baru** dibutuhkan. Kolom `conversations.avatar_url` dan tabel `upload_tickets` (`public_url`, `tenant_id`, `user_id`, `purpose`, `file_size`, `created_at`) sudah ada.
  - Berkas aktif lain di `docs/plans/active/FOLLOW_*`: **JANGAN disentuh atau dihapus**.
  - `mobile/android/app/src/main/AndroidManifest.xml`, `app.json`, `package.json`: **0 dependency native baru** (`expo-image-picker`, `expo-image`, `react-native-compressor`, `expo-file-system` sudah terpasang).

---

## 2. Invarian Kompatibilitas & Keamanan Wajib
1. **100% Backward-Compatible dengan APK Produksi (`1.53.1 (88)` & `1.54.0 (89)`):**
   - Mengirim `PATCH /api/groups/{id}` dengan `avatar_url: ""` atau tanpa field `avatar_url` dan tanpa `remove_avatar: true` **WAJIB mempertahankan avatar lama** (dijaga `TestUpdateGroupInfoKeepsAvatarWhenOmitted`).
   - Menghapus foto grup **WAJIB** menggunakan field eksplisit `"remove_avatar": true` (dan `avatar_url` kosong).
   - APK lama yang tidak mengenali WS event `group_info_updated` aman mengabaikannya, sementara pesan sistem `TypeSystem` tetap tampil dengan teks bahasa Indonesia dari server.
2. **Keamanan URL, Upload & RBAC (WuzzChat Security Guardrails):**
   - **Pre-Upload Gate (`purpose=avatar`):** hanya terima ekstensi gambar statis (`.jpg`, `.jpeg`, `.png`, `.webp`, `.heic`, `.heif` — **NO `.svg`, NO `.gif`, NO `.apk`, NO `.html`**), MIME `image/*` allowlist, batas ukuran ketat **maks 5 MB** (`min(5MB, maxFileSizeMB)`), magic-bytes validation pada multipart upload, serta tetap menghormati kuota upload harian per user secara atomik (`lockUserQuota`).
   - **Post-Upload R2 Verification (`R2GroupAvatarVerifier`):** saat R2 aktif dan `avatar_url` baru bukan `emoji:`, server **WAJIB**:
     1. Menolak URL eksternal non-R2 (`!r2.OwnsURL(avatarURL)` → tutup celah IP tracking pixel, SSRF, mixed content `http://`, phishing).
     2. Memeriksa kepemilikan tiket di `upload_tickets` (`GetTicketOwner`): jika tiket ditemukan dan `user_id != actorUserID` atau `tenant_id != actorTenantID` atau `purpose` bukan `""`/`"avatar"` → **TOLAK** (tutup celah pencurian URL media DM/feed privat milik user lain untuk dipajang di grup publik!).
     3. Membaca 512 byte pertama objek R2 via `r2.ReadObjectHead(verCtx, avatarURL, 512)` (timeout 5 detik) dan memvalidasi magic bytes gambar statis (`ValidateAvatarImageMagicBytes`).
   - **URL & Emoji Hygiene (`isSafeGroupAvatarURL`):** tolak karakter kontrol (`\r`, `\n`, `\x00`), spasi liar, `url.Parse` invalid, kredensial userinfo (`user:pass@`), `emoji:` kosong, dan URL >2048 byte.
   - **HTTP Body Cap & Rate Limiting:** bungkus `r.Body` dengan `http.MaxBytesReader(w, r.Body, 256<<10)` di `CreateGroup` dan `handleUpdateGroup`; tambah per-user rate limit di `router.go` (`PATCH /api/groups/{id}`: 30/10m, `POST /api/groups`: 15/10m).
   - **RBAC Fail-Closed (`edit_info`) & Ruang Lingkup:** khusus grup induk (`grp_`); tolak mutasi avatar pada forum (`sub_`) dengan `400`; Creator selalu boleh; Admin boleh **hanya** jika izin efektif `edit_info == true` (`EffectiveAdminPermissions`); member/non-member ditolak `403`; grup `pending_deletion` ditolak `409`; isolasi tenant dicek terhadap `tenant.FromContext(ctx)`.
   - **Zero Orphan R2 Files:** saat `remove_avatar: true` atau ganti `avatar_url`, selalu ambil `oldAvatar` sebelum `UPDATE` lalu panggil `s.releaser.Release(ctx, oldAvatar)` setelah sukses.
3. **Kinerja (Performance Guardrails):**
   - **Kompresi & Hapus EXIF/GPS di Klien:** gunakan `prepareImageForUpload(..., { profile: 'avatar' })` (`640×640` JPEG q=0.82 → ~40–100 KB, EXIF/GPS terhapus, file temp dibersihkan di `finally`).
   - **Deferred Upload di Form (`NewGroupScreen`, `EditGroupInfoModal`):** pemilihan foto hanya menyimpan URI lokal sementara; unggah R2 baru berjalan saat tombol **Buat Grup** / **Simpan** ditekan (0 file yatim & 0 buang kuota jika batal).
   - **Zero Thundering Herd Real-Time Sync:** WS event `group_info_updated` menyertakan payload `{ group_id, title, avatar_url }` agar `ChatScreen` dan `ConversationContext` di ratusan perangkat anggota melakukan patch in-memory **0ms tanpa memicu lonjakan request HTTP** `GET /api/groups/{id}` secara massal.
   - **Fast-Path Verifier:** lewati R2 Range GET jika `avatar_url` sama dengan `prev.AvatarURL`, atau `emoji:`, atau `remove_avatar: true`.

---

## 3. Aturan Kerja Operasional (Dari `PROMPT.md` & `.agents/AGENTS.md`)
- Jangan menjalankan server lalu membiarkannya hidup (bila menjalankan proses listen port, wajib `fuser -k <port>/tcp`).
- Jangan `git commit`, jangan `git push`, jangan arsipkan rencana, dan jangan deploy VPS tanpa konfirmasi eksplisit pengguna ("selesai").
- Seluruh perubahan mobile wajib mematuhi `mobile/DESIGN.md` (Bagian 9 Telegram Modern: 0 raw hex, 0 raw emoji untuk ikon UI, flush-bottom sheet `statusBarTranslucent={true}`, kontras WCAG AA di tema terang & gelap, keyboard avoidance `height` di Android modal).
- Di akhir implementasi, wajib tampilkan peringatan deploy backend VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) dan daftar dokumen yang diperbarui.
