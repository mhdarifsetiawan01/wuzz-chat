# 👤 Domain: User Profile & Identity (`PROFILE_IDENTITY`)

## Metadata profil pada PostgreSQL

Database baru membuat `users.metadata` sebagai JSONB. Query baca profil dan
pengguna mengubah nilai kolom menjadi teks sebelum mengisi default `{}`, jadi
PostgreSQL lama dengan kolom TEXT juga kompatibel. Tidak ada konversi kolom
existing saat startup. Tes regresi mencakup login, lookup, pencarian, dan
penyimpanan metadata pada kedua tipe.

## Profil Follow setelah cutover P7

Pengunjung melihat jumlah follower. Pemilik melihat jumlah follower dan
mengikuti serta dapat membuka kedua daftarnya dan meninjau permintaan.
Akun privat tetap dapat ditemukan dan follow baru menunggu persetujuan.
Payload metadata lama menjaga pengaturan kontak tetap utuh. Recovery
menahan perubahan privasi kontak tanpa menahan pembaruan field profil lain.
[Bukti cutover dan rilis](../plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).


**Web P6 (25 Desember 2026, lulus lokal, gate false):** profil sendiri pada
sidebar mempunyai dua jumlah, empat daftar pemilik dan tiga kontrol privasi
independen. Pengunjung hanya mendapat angka follower. Profil kontak dari
pencarian/header/pesan/member list dan `/u/…` memakai target aktual, snapshot
sesi terpisah dan pembatalan hasil lama. Aksi Pesan/Telepon memakai grant server
terpisah; telepon dapat memakai prepare tanpa membuka DM. Mutasi privacy hanya
mengirim field yang diubah, sehingga form nama/bio/avatar tidak menimpanya.
Label web mengikuti Indonesia existing. Bukti Chrome desktop/mobile viewport,
perintah dan batas ada di [serah terima P6](../plans/active/FOLLOW_P6_HANDOVER.md).

**Mobile P5 (lulus lokal otomatis + HP/CLI, gate false):** profil menampilkan jumlah follower;
pemilik juga mendapat jumlah following dan tautan ke kedua daftar serta
permintaan masuk/keluar. Tiga kontrol privasi memakai editor layar penuh dan
GET/PATCH contact-privacy parsial. Simpan profil biasa dalam mode baru menghapus
field boolean privat dan dua field izin metadata legacy dari payload, sambil
mempertahankan metadata lain. Respons profil lama dibatasi identitas sesi/target.
Profil pemilik/pengunjung dan editor diuji APK QA RMX3506 + CLI, fixture lokal,
ID/EN dan tema terang/gelap. Belum staging; [bukti P5](../plans/active/FOLLOW_P5_HANDOVER.md).

Dokumen ini adalah spesifikasi definitif untuk domain **Identitas Pengguna, Profil Publik, Avatar Studio, dan Sistem Akun Terverifikasi** pada Wuzz Chat.


**Follow P2 (tes lokal, belum aktif):** profil pengunjung akan memperoleh
`follower_count`; hanya profil milik sesi dan `/api/auth/me` memperoleh
`following_count`. Daftar tidak menerima ID pemilik dari pengunjung. Preferensi
DM/call disimpan sebagai enum independen, melalui GET/PATCH contact-privacy;
metadata profil legacy tidak menimpanya. Publik/privat hanya menentukan approval
follow baru. Counter dan endpoint baru masih digerbangkan sampai readiness/cutover P7.
Lihat [kontrak domain koneksi](USER_CONNECTIONS.md#kontrak-follow-p2--24-desember-2026-tes-lokal).

---

## 📋 1. Aturan Bisnis & Invarian (*Business Invariants*)

1. **UUID-First Identity Rule**:
   - `users.id` (UUIDv4) adalah satu-satunya identifier primer yang kekal (*immutable*).
   - Seluruh relasi kepemilikan pesan, keanggotaan room, reaksi, dan tanda terima **WAJIB** merujuk ke UUID ini.
   - Perubahan `username` atau `display_name` tidak boleh merusak riwayat pesan atau integritas hak akses.
2. **Keunikan & Format Username**:
   - `username`: Huruf kecil alfanumerik (3–32 karakter), unik di database.
   - `display_name`: Nama tampilan publik bebas (maksimal 64 karakter).
3. **Akun Terverifikasi (Verified Badge)**:
   - Kolom `is_verified` (boolean): Menandakan akun resmi / terverifikasi.
   - Komponen `VerifiedBadge` centang biru ditampilkan di sebelah nama pengguna di Sidebar, StatusBar, MessageBubble, ContactModal, dan ProfileModal.
4. **Proteksi Anti-Stale History Overwrite**:
   - Nama dan avatar kontak yang diambil dari query kontak terkini tidak boleh ditimpa oleh rekaman nama usang yang tersimpan dalam riwayat pesan masa lalu.

---

## 🏛️ 2. Avatar Studio & Generator Avatar Modular

Aplikasi mendukung 3 jalur pembuatan avatar pengguna:
1. **Foto Kustom Asli**:
   - Diunggah melalui file picker atau kamera.
   - Dikompresi di sisi klien via `imageCompressor.ts` (format WebP, resolusi maks 1600px, quality 0.82) sebelum dikirim ke Supabase Storage.
2. **Preset 3D Emoji Avatar**:
   - Koleksi emoji 3D beresolusi tinggi yang dapat dipilih langsung tanpa perlu mengunggah foto.
3. **Generator Inisial Deterministik (`avatarColor.ts`)**:
   - Jika pengguna tidak memiliki foto avatar, sistem menghasilkan avatar inisial 2 huruf dengan latar warna palet deterministik berbasis hashing string `username`.

---

## 🗄️ 3. Skema Basis Data (`users`)

```sql
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username VARCHAR(64) UNIQUE NOT NULL,
    display_name VARCHAR(64) NOT NULL,
    avatar_url TEXT DEFAULT '',
    is_verified BOOLEAN DEFAULT FALSE,
    public_key TEXT DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_users_username ON users(username);
```

---

## 🔌 4. Kontrak REST API

| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `GET` | `/api/users/profile` | Terproteksi | Mengambil data profil pengguna yang sedang login |
| `PUT` | `/api/users/profile` | Terproteksi | Memperbarui display name atau URL avatar |
| `GET` | `/api/users/search?q={query}` | Terproteksi | Mencari pengguna lain berdasarkan username / display name |
| `GET` | `/api/users/{id}` | Terproteksi | Mengambil data profil publik pengguna tertentu |
| `PUT` | `/api/users/public-key` | Terproteksi | Mendaftarkan/memperbarui public key E2EE perangkat |

---

## 💻📱 5. Komponen Antarmuka (Web & Mobile)
- **Komponen Avatar Terpadu**: `UserAvatar.tsx` (Web) / `Avatar.tsx` (Mobile) — merender foto asli, inisial deterministik, dan indikator status online/offline.
- **Lencana Verifikasi**: `VerifiedBadge.tsx` (icon SVG centang biru standar Twitter/Telegram).
- **Web**: `ProfileModal.tsx` dan `ContactProfileModal.tsx` (Avatar Studio tab, setting media cache, tombol logout terkelola).
- **Mobile (Pola Telegram Modern — 13 Des 2026)**:
  - `SettingsScreen.tsx`: Hero profil atmosfer (`ProfileHeroBackdrop`) yang dapat diketuk ke Profil Saya, tombol QR/Bagikan & Edit di top bar, serta seluruh baris menu memakai `GroupedSection`/`GroupedRow` berikon squircle vektor (0 emoji mentah, tanpa menu dobel).
  - `UserProfileScreen.tsx`: Hero atmosfer dengan avatar 96dp, `QuickActionBar` (Diri Sendiri: `Edit Profil`, `Bagikan`, `Privasi`; Kontak: `Pesan`, `Telepon`, `Teman`, `Bagikan`), kartu info bersih (`@username` ketuk salin, Bio, Lokasi, Website), chip tautan sosial ringkas, serta kartu verifikasi E2EE.
  - `EditProfileModal.tsx`: Editor layar penuh bertingkat (`initialSection?: 'main' | 'extra' | 'privacy'`) — layar utama fokus pada Foto, Nama Tampilan, Bio (*inline borderless*), dan Username; field opsional dikelompokkan ke sub-halaman **Info & Tautan Sosial** dan **Privasi Interaksi** (didukung helper murni `utils/profileDraft.ts` tanpa mengubah kontrak `PUT /api/users/profile`).

---

## 🔗 6. Universal Contact Sharing & Deep Linking Engine (M-Mobile-14)
- **Tautan Kontak Universal**: Menggunakan format `https://chat.wuzzhub.id/u/{username}` dan skema custom `wuzzchat://u/{username}`.
- **Konfigurasi Domain Terpusat**: Dikelola melalui `APP_LINK_CONFIG` di `mobile/src/api/config.ts` untuk memudahkan pergantian domain secara terpusat (*zero code refactoring*).
- **Logika Navigasi Cerdas & Privasi**:
  1. **Akun Publik / Sudah Berteman**: Sistem langsung membuka jendela obrolan (Chat DM) secara instan.
  2. **Akun Privat & Belum Berteman**: Sistem membuka halaman profil pengguna (`UserProfileScreen`) dan memicu dialog proteksi privat (`PrivateAccountNoticeModal`) untuk mengirim permohonan pertemanan.
  3. **Akun Diri Sendiri**: Membuka halaman profil pribadi.
- **Rencana Mendatang (Web Fallback Landing Page)**:
  - Rute: `frontend/app/u/[username]/page.tsx`.
  - Fungsi: Menampilkan kartu profil ringkas (avatar, display name, username, verified badge) beserta tombol *"Buka di Aplikasi WuzzChat"* (`intent/custom scheme`) dan tombol fallback *"Lanjutkan di Web"*.

---

## 7. Sistem Verifikasi Akun (`is_verified` — 26 Des 2026)

- **Jalur Berbayar (Star Escrow + Google Play SKU)**:
  - Pengguna mengajukan verifikasi via `/api/me/verification/apply` (menahan Star di `star_escrows` dengan `item_type = 'verified_badge'`) dan dapat membatalkan sebelum ditinjau (`DELETE /api/me/verification/applications/{id}`).
  - SKU Google Play khusus `star_verified_30d` (bawaan 150 Star / 30 hari) didukung di `PlayProductStarsWithExtras` dan dicabut otomatis pada `VoidPlayPurchaseDetailed` (Lapis 1 & 4).
  - Perpanjangan instan (`POST /api/me/verification/renew`) menambah durasi di atas `verified_until` yang tersisa jika nama tampilan & username tidak berubah.
- **Profile Lock (Opsi A)**:
  - Jika pengguna terverifikasi mengubah `display_name` (`PUT /api/users/profile`), `users.is_verified` dijeda sementara (`status = 'pending_rereview'`), masa aktif (`verified_until`) tetap aman, dan dibuat tiket `profile_rereview` untuk ditinjau ulang. Foto profil & bio tetap bebas diubah.
- **Dashboard Admin & Delegasi (`/admin/verifications`)**:
  - `wuzz_admin` dapat menyetujui/menolak pengajuan (dengan preset alasan & refund escrow), mengatur sakelar & harga/SKU, mendelegasikan peninjau (`verification_reviewers`), mencabut lencana, serta memberikan lencana manual (*bypass* by `@username`) dengan **step-up password admin** + rate limit ketat (`10 req / 15 menit`).
  - Akun existing dengan `users.is_verified = true` tanpa baris `account_verifications` tetap terbaca aktif permanen (`source = 'free_manual'`).
- **Mobile (`mobile/`)**:
  - `VerificationScreen.tsx` (Telegram Modern `ProfileHeroBackdrop`, 6 state lengkap), `VerificationApplyModal.tsx` (modal layar penuh dengan header di luar `KeyboardAvoidingView`, Form A, 2-path Star/Play SKU), pintu masuk dinamis server-driven di `SettingsScreen.tsx` dan `UserProfileScreen.tsx` (khusus `isSelf`), serta dialog konfirmasi *Profile Lock* di `EditProfileModal.tsx` (i18n ID & EN).
