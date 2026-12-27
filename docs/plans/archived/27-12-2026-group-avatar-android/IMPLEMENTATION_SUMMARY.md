# IMPLEMENTATION_SUMMARY.md — Ganti & Hapus Foto Grup di Android

- **Tanggal Rencana:** 27 Desember 2026
- **Branch Target:** `dev`
- **Status Saat Ini:** `PLANNED` (Menunggu persetujuan pengguna untuk mulai Task 1)
- **Progress Keseluruhan:** `0 / 12` tugas selesai

---

## Ringkasan Tujuan
Menghadirkan kemampuan penuh untuk **mengunggah, mengganti, melihat fullscreen, dan menghapus foto grup induk (`grp_`) di Android** secara aman, hemat bandwidth/R2, dan sinkron real-time ke seluruh anggota tanpa memutus kompatibilitas APK produksi (`1.53.1 (88)` & `1.54.0 (89)`).

## Ringkasan Keputusan Utama
1. **3 Titik Masuk UI Android:**
   - `GroupInfoScreen`: ketuk avatar hero grup (dengan badge kamera untuk Creator/Admin berizin `edit_info`) → bottom sheet langsung proses/simpan; member biasa mengetuk foto grup → buka `MediaViewerModal` fullscreen.
   - `EditGroupInfoModal`: pratinjau + ubah/hapus foto di atas form dengan *deferred upload* saat menekan **Simpan**.
   - `NewGroupScreen`: pemilih foto opsional di samping nama grup dengan *deferred upload* saat menekan **Buat Grup**.
2. **Kompatibilitas Emoji & Media:** Android fokus pada Kamera, Galeri (crop 1:1, `exif: false`), dan Hapus Foto (kembali ke avatar inisial bawaan), sambil 100% mempertahankan tampilan & penghapusan avatar `emoji:` dari Web.
3. **Kontrak Backend (`PATCH /api/groups/{id}`):** tambah `remove_avatar?: boolean`, dukung avatar-only partial PATCH (anti race-condition menimpa judul/deskripsi admin lain), lepas foto R2 lama via `MediaReleaser`, tegakkan izin `edit_info` (`403`), tolak `sub_` (`400`), dan kirim pesan sistem spesifik (`mengubah foto grup` / `menghapus foto grup`) + WS event `group_info_updated`.
4. **Hardening Keamanan & Performa:** `purpose=avatar` (maks 5 MB, gambar statis saja), `R2GroupAvatarVerifier` (cek `OwnsURL` + kepemilikan `upload_tickets` + magic bytes 512B Range GET), `http.MaxBytesReader` (256 KB), rate limit per-user, serta perbaikan bug *ghost avatar* di `ChatScreen.tsx` dengan patch WS in-memory (0 HTTP storm).

## Daftar Fase & Milestone
| Fase | Cakupan | Tugas | Status |
| :--- | :--- | :--- | :--- |
| **Fase 1** | Backend Security Gate, Store, Service, Handler, Wiring & Tests | Task 1 – Task 4 | `[ ] Pending` |
| **Fase 2** | Mobile API, Shared Upload Helper, i18n & `GroupAvatarPickerSheet` | Task 5 – Task 7 | `[ ] Pending` |
| **Fase 3** | Integrasi Layar Android (`NewGroup`, `EditGroupInfo`, `GroupInfo`, `ChatScreen`, `ConversationContext`) | Task 8 – Task 11 | `[ ] Pending` |
| **Fase 4** | Sinkronisasi OpenAPI/Docs & Full Security/Build Gate | Task 12 | `[ ] Pending` |
