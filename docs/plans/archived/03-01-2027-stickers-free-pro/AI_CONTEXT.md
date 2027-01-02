# AI Context — Fitur Stiker Chat (Gratis & PRO) v1

> **Target Eksekusi:** Dirancang agar dapat dieksekusi secara deterministik oleh model standar / lebih kecil (Medium / Flash) di sesi baru tanpa menebak arsitektur, path file, tipe data, maupun konvensi repo.

---

## 1. Boundary Repositori & Cabang Kerja

- **Workspace Root:** `<workspace-root>` (`wuzz-chat` monorepo)
- **Branch Wajib:** `dev` (atau feature branch dari `dev`). **DILARANG KERAS** bekerja atau commit di `main`.
- **Sub-sistem Terdampak (v1):**
  1. `backend/` — Go `1.26.0` (SQLite `modernc.org/sqlite` + PostgreSQL `lib/pq`, `golang.org/x/image` sudah terpasang untuk validasi dimensi WebP/PNG tanpa dependency baru).
  2. `frontend/` — Next.js App Router **HANYA untuk Admin Dashboard** (`/admin/stickers` + `frontend/app/admin/AdminShell.tsx` + `frontend/lib/adminStickers.ts`). **Web Chat client (`/chat`) OUT OF SCOPE v1.**
  3. `mobile/` — Expo `~57` / React Native `0.86` (New Architecture / Fabric). Sudah terpasang: `expo-image`, `expo-file-system`, `react-native-svg`, `expo-sqlite`. **TIDAK terpasang:** `@react-native-async-storage/async-storage`, `expo-linear-gradient`.

---

## 2. Referensi Mockup Visual (Wajib Sama Persis)

Desain implementasi **wajib** mengikuti 2 mockup yang telah disetujui pengguna:
1. **Mobile Android (3 Layar — Light & Dark *Tinted Glass & Soft Depth*):**
   - `mockup/stiker-mobile-alur-android.png`
   - Panel 1: Chat DM/Grup dengan stiker **tanpa background bubble** + pil timestamp tipis di pojok bawah; Sticker Picker menempel rapat di bawah (*flush bottom*) dengan tab `Emoji | Stiker`, bar pack berurutan `🕘 Terbaru → ⭐ Favorit → Pack Gratis → Pack PRO (badge ⭐/PRO) → tombol +`, grid 4 kolom, header section `Nama Pack · Gratis` & `Nama Pack [PRO ⭐]` dengan ikon gembok tipis untuk user non-PRO.
   - Panel 2: Bottom sheet *flush bottom* **Katalog Stiker** (dibuka lewat tombol `+` atau aksi `"Lihat Pack"`), filter pill `Semua | Gratis | PRO ⭐`, kartu pack Gratis dengan preview 4 stiker + `Tersedia ✓`, kartu pack PRO berlatar tint violet-amber dengan ikon gembok + tombol gradasi SVG `Buka dengan Paket PRO`.
   - Panel 3: Mode Gelap — tekan lama stiker membuka `MessageActionSheet` dengan aksi `⭐ Tambah ke Favorit` (atau `Hapus dari Favorit`), `↩️ Balas Pesan`, `📦 Lihat Pack (<Nama Pack> · PRO)`, `↗️ Teruskan`; serta banner feedback `Stiker Khusus Paket PRO` + tombol `Upgrade PRO` saat user non-PRO mengetuk stiker PRO terkunci.
2. **Admin Dashboard Web (Dark/Light `--adm-*` token):**
   - `mockup/stiker-admin-web.png`
   - Menu baru **`Stiker Pack`** di bawah **`Pengumuman Resmi`** pada grup `Layanan & Monetisasi` (`frontend/app/admin/AdminShell.tsx`).
   - Layout 2 kolom (~60% Form Buat/Edit Pack + multi-upload WebP/PNG grid 4 kolom berlatar papan catur transparan + tag emoji + reorder/hapus; ~40% Pratinjau Picker Mobile real-time + Daftar Stiker Pack dengan filter `Semua / Gratis / PRO / Draft`).

---

## 3. Invarian Kritis & Jebakan yang Wajib Dihindari (CRITICAL TRAPS)

1. **TRAP 1 — R2 Media Purge Protection (FATAL jika lupa!):**
   - `backend/internal/store/media_release.go` (`stillReferenced`, `IsReferencedElsewhere`) dan `backend/internal/store/account_eraser.go` otomatis memasukkan `messages.media_url` ke `media_purge_queue` saat pesan atau akun dihapus.
   - **WAJIB:** Kecualikan `media_type = 'sticker'` di `account_eraser.go` DAN tambahkan pengecekan `EXISTS (SELECT 1 FROM stickers WHERE image_url = ?) OR EXISTS (SELECT 1 FROM sticker_packs WHERE cover_url = ?)` di `media_release.go` & `account_eraser.go`. Jika tidak, 1 user menghapus pesan stiker atau menghapus akun akan **menghapus file stiker resmi dari R2 untuk seluruh pengguna!**
2. **TRAP 2 — Tidak Ada `AsyncStorage` atau `expo-linear-gradient` di `mobile/`:**
   - Gunakan `expo-file-system/legacy` untuk cache JSON lokal (ikuti pola `mobile/src/services/appConfigStore.ts`), `expo-image` (`cachePolicy="disk"`) untuk cache gambar stiker, dan `react-native-svg` (`LinearGradient`) untuk tombol gradasi PRO. **Jangan install package npm/native baru.**
3. **TRAP 3 — `ProPlanModal` di `ChatScreen.tsx` Saat Ini Terkunci di `{isParentGroup && ...}`:**
   - Di `mobile/src/screens/ChatScreen.tsx` sekitar baris 3666, `<ProPlanModal>` hanya dirender untuk grup induk (`isParentGroup`). Stiker berjalan di **DM maupun Grup**, sehingga `<ProPlanModal>` wajib dirender untuk semua room (DM & Grup) dengan conditional mount `{showProPlanModal ? <ProPlanModal ... /> : null}`.
4. **TRAP 4 — Backward Compatibility APK Lama (`<= 1.61.x`):**
   - Di `mobile/src/components/MessageBubble.tsx` baris 390, `isImage` mendeteksi ekstensi `.webp`/`.png` pada `media_url`.
   - Pada wire WS, pesan stiker memakai `media_type: "sticker"`, `file_name: "<sticker_id>"`, `media_url: "<canonical R2 .webp/.png>"`, `content: "[Stiker]"` (plaintext, **JANGAN** dienkripsi E2EE).
   - Hasilnya: APK lama otomatis merender gambar stiker tanpa crash; APK baru wajib mengecek `isSticker` **SEBELUM** `isImage` (`!isSticker`) agar merender tampilan bubble-less dan menyembunyikan teks fallback `[Stiker]`.
5. **TRAP 5 — Server-Side PRO Gating & Anti-Spoofing (Security):**
   - Klien tidak boleh dipercaya saat mengirim `media_type: "sticker"`. Server (`backend/internal/ws/sticker_gate.go`) wajib lookup `sticker_id` dari `msg.FileName`, memverifikasi pack & stiker aktif, mengecek `entitlementStore.GetEntitlement` bila `access_tier == "pro"` (**fail-closed** dengan kode `STICKER_PRO_REQUIRED`), dan **menimpa** `msg.MediaURL`, `msg.FileSize`, serta `msg.Content = "[Stiker]"` dari data kanonik DB.
   - Karena forwarding di mobile mengirim lewat `websocketClient.sendMessage`, gate ini otomatis mencegah user non-PRO meneruskan stiker PRO.
6. **TRAP 6 — Mobile Stability / Fabric Anti-Force-Close:**
   - `FlatList` `numColumns={4}` harus statis (jangan pernah ubah dinamis).
   - Semua `<Modal>` baru wajib `statusBarTranslucent={true}` dan mounted secara kondisional (`{visible ? <Modal ...> : null}`).
   - Jangan gunakan `Animated.interpolate` inline atau toggle `Animated.Value` vs primitive.
   - Header `ChatScreen` tetap di luar `KeyboardAvoidingView`; `StickerPickerPanel` menggantikan `EmojiPicker` pada slot yang sama agar perilaku keyboard/KAV di Android 11–16 tidak berubah.
7. **TRAP 7 — Do-Not-Touch Boundaries (v1):**
   - **JANGAN** ubah Web Chat client (`frontend/app/chat/`, `frontend/components/`).
   - **JANGAN** ubah skema tabel `messages` (kolom `media_url`, `media_type`, `file_name`, `file_size` sudah cukup; menghindari risiko mematahkan 15+ kueri `SELECT` di `sql.go`).
   - **JANGAN** tambahkan fitur stiker animasi/audio, upload stiker oleh user biasa, pembayaran stiker satuan via Stars, atau stiker di Komentar Feed (semua di luar scope v1).
   - **JANGAN** jalankan `git commit`, `git push`, atau deploy VPS sebelum ada izin eksplisit pengguna.

---

## 4. Perintah Verifikasi Standar

- **Backend:**
  ```bash
  cd backend && go vet ./... && go test -count=1 ./... && go test -race -count=1 ./internal/ws/... ./internal/api/... ./internal/store/...
  ```
- **Admin Web (`frontend/`):**
  ```bash
  cd frontend && npx tsc --noEmit && npm run build
  ```
- **Mobile (`mobile/`):**
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  ```
- **Project Audit Scanners (dari repo root):**
  ```bash
  bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh
  bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
  ```
