# 💻 Frontend Progress Log — Wuzz Chat

## Perbaikan audit lanjutan Feed Fase 1 · 1 Januari 2027 · tes saja

Build 33 halaman lulus setelah patch Next.js dan penambahan riwayat R2 privat serta penghitung pengiriman gambar di panel penyimpanan. Versi CMS yang tayang dan sampel panel dengan sesi Admin Utama masih perlu dikonfirmasi. [QA R2](../plans/active/SOCIAL_NETWORK_R2_QA.md#perbaikan-audit-lanjutan-fase-1).

## Perbaikan audit Fase 1 · 31 Desember 2026 · tes saja

Detail laporan menampilkan keterangan lampiran dan menyaring referensi internal. Fungsi penyaring URL, uji Follow, TypeScript dan build 33 halaman lulus. Tampilan belum diuji di browser. [QA R2](../plans/active/SOCIAL_NETWORK_R2_QA.md#audit-akhir-fase-1).

## Hapus Pengikut · 31 Desember 2026 · tes saja

Konfirmasi pada daftar pemilik dan metode API tersedia di balik sakelar Follow web yang tetap nonaktif. Uji follow-contact, follow-clear, TypeScript dan build lulus. Dialog belum diuji di browser.

## CMS Resmi · 31 Desember 2026 · tes saja

`lib/adminAnnouncements.ts` meminta tiket gambar dengan `purpose=official` untuk memisahkan dari foto Feed privat. Typecheck dan build lulus. Belum diuji pada CMS produksi. [QA R2](../plans/active/SOCIAL_NETWORK_R2_QA.md).

## Panel Penyimpanan Admin Utama

Halaman `/admin/storage` menampilkan komponen Docker, riwayat R2 dan status
purge. Build produksi lulus dan halaman serta bundle terverifikasi di Vercel.
Penggunaan dengan sesi admin produksi belum diverifikasi.

## Dashboard Maintenance — 26 Desember 2026

Panel produksi `/admin/maintenance` mendukung Normal, Maintenance Fitur dan
Maintenance Penuh. Operator bisa mencari dan menambahkan akun serta menghapusnya
dari whitelist. Kunci operator tetap diperlukan untuk mengakses panel saat
backend chat berhenti. Gate Follow di chat web umum masih tertutup.
[Runbook Maintenance](../OPERATIONS.md#dashboard-maintenance).

### Profil Follow ringkas — 25 Desember 2026

- Profil kontak menampilkan jumlah follower, status relasi, dan aksi kontak
  dalam satu baris. Profil sendiri menampilkan kedua jumlah dengan tautan
  ke daftar serta tombol Privasi dan Permintaan. QR dan aksi profil ada
  di header. [Spesifikasi desain](../plans/active/FOLLOW_PROFILE_DESIGN.md).
- Build web dan delapan pemeriksaan Chrome dengan akun uji lokal lulus,
  mencakup viewport 390 px/desktop, keyboard, pembatasan DM versus telepon,
  follow privat, perubahan privasi, dan persetujuan permintaan.

### Follow dan privasi kontak P6 — 25 Desember 2026 (`dev`, lulus lokal)

- `lib/follows.ts`, `followSnapshot.ts`, `useContactResource.ts` dan kontrol/modal
  follow terpasang pada profil/sidebar/header/pesan/member list serta `/u/…`.
  Angka follower pengunjung, daftar hanya pemilik, review/cancel/mutual, PATCH
  privacy independen, rollback, revoke/clear serta call prepare dipisahkan dari DM.
- Scope sesi/revisi, invalidasi/fokus/reconnect dan fresh check menjaga grant.
  `MessageInput` menunggu validasi dan mempertahankan draft saat gagal. History DM
  aktif hanya baris visible server; watermark clear per akun/tenant tahan reload.
- `npx tsc --noEmit`, `npm run build` standar (26 halaman), 7 berkas unit,
  9 skenario cache dan 18 skenario browser dua akun fixture PASS. Compiler API
  resmi menggantikan checker CLI existing yang gagal --showConfig, tanpa skip tipe.
- Bukti browser mencakup viewport desktop/mobile, privasi rollback, owner-only
  daftar/pagination, E2EE/clear/revoke dan reject setelah prepare. Belum Safari/
  Firefox, browser HP fisik, push/audio/background nyata, staging atau cutover.
  Gate P6 false; backend/mobile checkout juga mati. P7 berikutnya terpisah.
  [Manifest, perintah, screenshot dan batas](../plans/active/FOLLOW_P6_HANDOVER.md).

### Editor label English di `/admin/roles` (24 Des 2026, `dev`)

- Editor menampilkan label utama dan label English opsional, dengan pratinjau badge terang dan gelap untuk keduanya. Klien admin mengirim `display_label_en` dan mempertahankan metadata role saat menyimpan edit.
- TypeScript dan build frontend lokal lulus. Build memakai API TypeScript Next.js dengan opsi sementara `experimental.useTypeScriptCli: false` karena jalur CLI gagal membaca keluaran `--showConfig`; opsi sementara sudah dikembalikan. Pengguna telah menyimpan label Inggris di dashboard produksi. `/api/config` mengembalikan `Owner`, `Admin`, dan `Member`.

Dokumen ini mencatat seluruh riwayat pengerjaan, status kapabilitas, dan rencana pengembangan pada layer **Web Frontend (Next.js 16)**.

---

### Security Hardening Wave 3 (P2) — `MED-20`, `MED-21` parsial, `LOW-13` parsial, `INFO-05`, `INFO-06` (23 Des 2026, di `main` `7833b8a`)

- `next.config.ts`: menambahkan `Strict-Transport-Security` dan `Content-Security-Policy` kompatibel Next.js/Google OAuth/R2/WS serta menghapus header usang `X-XSS-Protection`.
- `lib/crypto/keyStore.ts` & `lib/auth-context.tsx`: ekspor & panggil `clearIdentityCacheStorage()` saat `logout()` untuk membersihkan `/__e2ee_identity`; ganti fallback `Math.random()` pada `getOrCreateDeviceId()` dengan `crypto.getRandomValues`.
- `lib/crypto/keyTransfer.ts`: verifikasi kecocokan pasangan kunci publik/privat P-256 (`kty`, `crv`, `d`, `x`, `y`) pasca dekripsi QR transfer.
- **Bukti (*tes saja*, belum dideploy Vercel):** `npx tsc --noEmit && npm run build` (**22/22 rute Next.js**), `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**.

### Security Hardening Wave 2 (P1) — `MED-19` & `MED-23` (23 Des 2026, di `main` `1ac77e1`)

- `lib/safeRedirect.ts` (baru), `app/login/page.tsx`, `app/register/page.tsx`: validasi parameter redirect pasca-login/register dengan `getSafeRedirect` (hanya path relatif aman, mencegah open redirect `//` atau skema eksternal).
- `public/sw.js`: validasi exact origin pada event `notificationclick` sebelum `clients.openWindow`/`focus`.
- **Bukti (*tes saja*, belum dideploy Vercel):** `npx tsc --noEmit && npm run build` (**22/22 rute Next.js**), `node --check public/sw.js`, dan `security-scan.sh` (**`PASS=8 WARN=3 FAIL=0`**) PASS.

### Security Hardening Wave 1 (P0) — `HIGH-10`, `HIGH-11` & `MED-22` (23 Des 2026, di `main` `9e2674b`)

- `app/chat/MessageBubble.tsx`: mengganti cek `startsWith` lemah dengan `new URL(raw, window.location.origin)` (exact origin + `http:`/`https:` + `/uploads/`) sebelum menyertakan header `Authorization: Bearer`, dan allowlist skema `http:`/`https:`/`blob:` pada fallback & `<a href>`.
- `server.js`: menghapus pencetakan `req.url` (mencegah kebocoran JWT `?token=` ke stdout), menormalisasi `pathname` + menolak `..`/`%2e%2e` (`400`), dan menambahkan guard `!res.headersSent && !res.writableEnded` pada `proxy.on('error')`.
- **Bukti (*tes saja*, belum dideploy Vercel):** `npx tsc --noEmit && npm run build` (**22/22 rute Next.js**), `node --check server.js`, dan `security-scan.sh` (**`PASS=7 WARN=4 FAIL=0`**) PASS.

### Web Admin `/admin/uploads` — Kuota Upload Harian & Blokir `.apk` Dinamis (23 Des 2026, di `dev`, *tes saja*, belum dideploy)

- `app/admin/uploads/page.tsx` (baru), `app/admin/AdminShell.tsx`, `app/admin/components/AdminIcons.tsx`, `lib/admin-api.ts`: halaman khusus `wuzz_admin` menampilkan ringkasan penggunaan upload 24 jam terakhir (`total_files`, `total_bytes`, `active_users`), sakelar & input kuota harian (`0` / off = tanpa batas + tombol cepat *Nonaktifkan / Tanpa Batas*), pengecualian admin, sakelar blokir `.apk` di chat, dan tombol reset bawaan (`100` file / `250` MB). Menggunakan token `admin.css` (Light/Dark & responsif).
- **Bukti (*tes saja*, belum dideploy Vercel):** `cd frontend && npx tsc --noEmit && npm run build` (**22/22 rute Next.js**, termasuk `/admin/uploads`) PASS.

### Web Admin `/admin/roles` & Server-Driven UI Config Store (21 Des 2026, di `dev`, *tes saja*, belum dideploy)

- `app/admin/roles/page.tsx` (baru), `app/admin/AdminShell.tsx`, `lib/admin-api.ts`: halaman khusus `wuzz_admin` bertab ekstensibel (*Label Role & Kustomisasi UI*, siap ditambah tab Tema Chat / Tema Grup) untuk mengedit label/warna WCAG AA/visibilitas role inti maupun menambah & menghapus role kustom lengkap dengan pratinjau langsung Mode Terang & Gelap dan `AdminConfirmDialog`.
- `lib/appConfigStore.ts` (baru), `lib/groupBubble.ts`, `app/chat/ChatWindow.tsx`, `app/chat/MessageBubble.tsx`, `app/globals.css`: store konfigurasi server-driven (`localStorage` cache + throttle 5 menit `GET /api/config`), default `creator` = `"Creator"`, dan 7 kelas warna badge WCAG AA (`amber|blue|purple|emerald|rose|slate|none`).
- **Bukti (*tes saja*, belum dideploy Vercel):** `cd frontend && npx tsc --noEmit` (0 error) & `npm run build` (**21/21 rute Next.js**, termasuk `/admin/roles`) PASS.

### Redesign Tampilan Percakapan Grup Ala WhatsApp + Sentuhan WuzzChat (20 Des 2026, di `dev`, *tes saja*, belum dideploy)

- `lib/groupBubble.ts` (baru), `lib/types.ts`, `app/chat/ChatWindow.tsx`, `app/chat/MessageBubble.tsx`, `app/globals.css`: menyelaraskan tampilan grup/sub-grup dengan Mobile — foto profil asli di kiri-atas dengan ring aksen peran, header pengirim di dalam bubble (`nama` + `VerifiedBadge` + pil role dinamis `Pembuat`/`Admin`/role kustom masa depan), grouping pesan beruntun `≤ 5 menit` dengan spacer sejajar & sudut bubble berklaster, serta klik foto/nama membuka `ContactProfileModal` (responsif desktop & mobile web; 1-on-1 DM tidak diubah).
- **Bukti (*tes saja*, belum dideploy Vercel):** `cd frontend && npx tsc --noEmit` (0 error) & `npm run build` (**20/20 rute Next.js** lulus).

### Hardening E2EE DM & Zero-Knowledge Key Transfer — Fase 2 Batch M3 (20 Des 2026, di `dev`, belum dideploy)

- **Zero-Knowledge Key Transfer Split (`lib/crypto/keyTransfer.ts`, `app/chat/DeviceTransferModal.tsx`, `app/transfer/page.tsx`)**: memisahkan `sessionToken` (lookup server) dari `wrappingKey` (client-only di URL fragment `#k=<wrappingKey>` / kode manual `<token>.<k>`, dipertahankan di `sessionStorage` melintasi redirect `/login`; 100% kompatibel mundur dengan token tunggal 64-hex legacy & mobile).
- **Enkripsi Edit & Reply DM + Anti-Leak Link Preview (`app/chat/page.tsx`, `app/chat/MessageBubble.tsx`)**: `handleSaveEdit` kini mengenkripsi pesan DM secara *fail-closed* sebelum `PUT /api/messages/edit` sambil merender/caching plaintext lokal; listener WS `message_edited` mendekripsi payload `e2ee:v1:...`; `handleSend` mengenkripsi `reply_to.content` di wire untuk DM; `<LinkPreviewCard>` dinonaktifkan pada percakapan DM/E2EE agar URL privat tidak bocor ke `/api/link-preview`.
- **Bukti (*tes saja*)**: `cd frontend && npx tsc --noEmit` (0 error) & `npm run build` (**20/20 rute Next.js** berhasil di-build). **Belum:** deploy ke Vercel & verifikasi langsung di browser produksi.

### `/admin/stars`: Sakelar Grup Berbayar Terbuka, KYC/Blokir Darurat Kreator, Moderasi Sengketa & Escrow Dompet (12–13 Des 2026, di `dev`, belum dideploy)

- **Pengaturan Dinamis**: 6 kontrol baru di `/admin/stars` (`open_creators_enabled`, `public_paid_groups_enabled`, `non_kyc_price_max`, `creator_min_account_age_days`, `escrow_expiry_days`, `auto_kick_on_void`) lengkap dengan validasi dan dialog ringkasan perubahan sebelum simpan.
- **Manajemen Kreator**: badge & aksi **KYC Verified**, **Blokir Darurat** (mematikan grup berbayar + auto-refund escrow tertahan), serta **Override** per kreator (`custom_price_max`, `custom_platform_pct`).
- **Moderasi Sengketa (`Disputed Earnings`)**: daftar `creator_earnings` berstatus `disputed` akibat voided Play pembeli dengan tombol **Lepas (Release)** atau **Batalkan (Reverse)** + catatan wajib.
- **Dompet Pengguna**: menampilkan `held_stars` (Star tertahan di escrow) dan daftar escrow aktif.
- Berkas: `app/admin/stars/page.tsx`, `lib/adminStars.ts`, `lib/admin-api.ts`, tes `scripts/test/admin-stars.cjs`.
- **Bukti (*tes saja*)**: `npm run build` (19/19 route, 0 error TypeScript) & `node scripts/test/admin-stars.cjs` → **PASS**.

### `/admin/stars`: Pendaftar Creator, Pembelian Star (Google Play) dan utang; `/privacy` (15 Nov 2026, di `dev`, belum dideploy)

- Kartu **Pendaftar Creator** (tampil bila grup berbayar menyala): filter Menunggu/Semua, pesan pemohon, Setujui (= jadikan mitra kreator) / Tolak dengan catatan yang terlihat pemohon. Kartu **Pembelian Star (Google Play)**: 200 terbaru semua pengguna, filter status dan "sertakan pembelian uji", ringkasan, nomor pesanan GPA untuk dicocokkan dengan Play Console, klik username membuka dompetnya; daftar **Utang Star**. Badge sakelar menambah "Pembelian Play"; dompet menampilkan utang dan pembelian Play. Teks pembuka tidak lagi menyebut "belum boleh dibuka".
- `/privacy` bagian Star: data permohonan Creator disimpan dan dihapus saat akun dihapus.
- Berkas: `app/admin/stars/page.tsx`, `lib/adminStars.ts`, `lib/admin-api.ts`, `app/privacy/page.tsx`, tes `scripts/test/admin-stars.cjs`.
- **Bukti:** `node scripts/test/admin-stars.cjs`, `npm run build` lolos. **Dideploy pengguna 15 Nov 2026.** Cabut mitra dan setujui pendaftar dipakai pengguna dari peramban (log: `POST /api/admin/stars/creators 200`, `GET …/creator-applications 200`, `POST …/decide 200`). **Belum dilihat AI:** tampilan kartu Pembelian Star dan Utang Star.

### Halaman `/admin/stars` (V2 Tahap 2a, 14 Nov 2026, di `dev`, belum dideploy)

- Halaman khusus `wuzz_admin` (tautan nav "Star"): status sakelar server (peringatan merah bila kredit uji aktif), pengaturan angka dengan contoh rumus bagian kreator dan dialog daftar perubahan, mitra kreator (jadikan/cabut, peringatan bahwa grup berbayarnya ikut nonaktif), dompet pengguna (saldo, riwayat dengan nama grup, refund per pembayaran dengan alasan wajib, kredit uji dengan kunci idempoten per dialog bila `STARS_TEST_GRANTS` menyala). Sakelar `STARS_ENABLED` mati = pesan "Star dimatikan di server". Istilah netral.
- Berkas: `app/admin/stars/page.tsx`, `lib/adminStars.ts` (helper murni: rumus sama dengan backend, validasi pengaturan sama dengan backend, format), fungsi di `lib/admin-api.ts`, gaya `.adm-stars-grid` di `app/admin/admin.css`, nav di `app/admin/AdminShell.tsx`. Tes: `scripts/test/admin-stars.cjs`.
- Bukti: *tes saja + uji ujung-ke-ujung lokal*: `npm run build` lolos; `node scripts/test/admin-stars.cjs` lolos; skenario 15 langkah di Chrome headless (profil sementara, viewport HP) terhadap backend lokal SQLite terisolasi dengan semua sakelar Star menyala: jadikan mitra, kreator mengaktifkan grup berbayar, kredit uji (alasan wajib), tamu membayar, refund (saldo kembali, Star diterima kreator dibatalkan, tombol Refund hilang), validasi dan simpan pengaturan, cabut mitra (grup berbayar nonaktif). **Belum:** deploy, dilihat terhadap backend produksi (sakelar di sana mati, halaman akan menampilkan "Star dimatikan").
- Catatan uji: pesan sukses tampil di atas halaman, sedangkan tindakan dompet ada di bawah (admin perlu menggulir untuk melihatnya); tidak diubah.


### Landing tautan undangan grup privat `/join/<token>` (14 Nov 2026, di `main`, DIDEPLOY 14 Nov 2026)

- Halaman `app/join/[token]/page.tsx` (V2 Tahap 1): "Anda diundang ke grup privat", tombol "Buka di Aplikasi WuzzChat" (`wuzzchat://join/<token>`), unduh dari Play, dan saran memperbarui aplikasi (APK lama tidak mengenali `/join`). Token berbentuk salah: "Tautan undangan tidak valid". Tanpa pratinjau dan tanpa memanggil backend (sesuai keputusan D2). Metadata `robots: noindex, nofollow` dan `referrer: no-referrer`. `/join` ditambahkan ke `WEB_PAUSED_EXEMPT_PREFIXES` (`lib/app-download.ts`).
- Bukti: *tes saja*: `npm run build` lolos; HTML hasil `next start` lokal diperiksa (judul, tombol `wuzzchat://join/...`, meta robots dan referrer, halaman token salah). **Dideploy** pengguna 14 Nov 2026; *terbukti* dari luar: `https://chat.wuzzhub.id/join/<token>` menjawab 200 dengan judul, tombol `wuzzchat://join/...`, meta `noindex` dan `no-referrer`; token salah menampilkan "Tautan undangan tidak valid". *Terbukti* di Chrome HP (14 Nov 2026 02:40): halaman tampil utuh, gate web dijeda tidak menutupinya. **Belum:** perilaku tombol di HP tanpa aplikasi atau dengan APK lama.

### Perbaikan pola kode tautan pendek di landing (14 Nov 2026, di `dev`, belum dideploy)

- `SHORT_CODE_PATTERN` di `app/OpenInAppLanding.tsx` dulu menolak huruf `i` (sama dengan backend dan mobile), sehingga kode pendek ber-`i` tidak diterjemahkan di landing. Pola kini `^[2-9a-km-np-zA-HJ-NP-Z]{8}$`. Bukti: *tes saja* (`npm run build` lolos). **Belum:** deploy frontend, dilihat di browser. Landing `/join/<token>` untuk tautan undangan grup privat belum dibuat (`docs/plans/backlog/PRIVATE_GROUP_INVITES.md` bagian 5).


## 📊 Status Ringkasan
- **Framework**: Next.js 16 (App Router) + React 19 + TypeScript (Turbopack PASS 100% ✅)
- **Design System**: Vanilla CSS Token-First (`frontend/DESIGN.md` & `globals.css` SELESAI ✅)
- **Arsitektur Layout**: Dual-Platform Engine (Desktop 2-Kolom Split & Mobile WhatsApp Single-Screen SELESAI ✅)
- **Kriptografi Client**: Web Crypto API E2EE (ECDH NIST P-256 + AES-256-GCM) & QR Key Migration SELESAI ✅
- **Penyimpanan Offline**: IndexedDB Cache-First Message Cache (`wuzzchat_msg_db` SELESAI ✅)
- **Status Rilis**: Live di Vercel (`https://chat.wuzzhub.id` & `https://wuzz-chat.vercel.app`)

---

## 🏆 Riwayat Fitur & Milestone yang Telah Selesai

### 1. Arsitektur Dual-Platform & Mobile Web Hardening
- [x] **WhatsApp Single-Screen Flow**: Transisi layar penuh di mobile antara Daftar Chat (Home) ⇄ Ruang Obrolan aktif, dengan tombol `← Back` dan dynamic viewport height `100dvh`.
- [x] **Anti-Stale Navigation Guards**:
  - `lastHandledMsgIdRef` di `Sidebar.tsx`: Mencegah pesan lama diproses ulang sebagai unread saat menekan tombol `← Back`.
  - `useModalBackHandler`: Intersepsi event `popstate` browser mobile untuk menutup modal/lightbox tanpa keluar dari ruang obrolan.
  - History stack hardening: Mengganti duplikasi manual history dengan `router.push` tunggal dan `router.replace('/chat')` saat navigasi keluar.
- [x] **Viewport & Keyboard Resilience**:
  - `interactiveWidget: 'resizes-content'` pada viewport metadata untuk mencegah header terdorong keluar layar saat virtual keyboard muncul di Android.

### 2. Standarisasi Design System (Design Debt Batches #3–#7)
- [x] **Token-First Standard**: Penambahan +53 token di `:root` `globals.css` (palet `--wa-*`, aksen tint, error tint, status tint). Eliminasi total raw hex dan literal rgba.
- [x] **Unified Modal Primitives**: Menggantikan 26 kelas modal lama dengan primitive terpadu (`.modal-overlay`, `.modal-card-unified`, `.modal-header-unified`, `.modal-body-unified`, `.modal-footer-unified`).
- [x] **Root-Level React Portals & Z-Index Scale**: Membungkus seluruh modal dengan `createPortal(..., document.body)` dari `react-dom` untuk membebaskan modal dari stacking context jebakan backdrop blur, dan standardisasi skala z-index (`var(--z-modal)` 1000, `var(--z-modal-top)` 1100).
- [x] **Single Source of Truth**: Dokumentasi lengkap di [`frontend/DESIGN.md`](../../frontend/DESIGN.md).

### 3. Kriptografi E2EE, Cache & Session Resilience
- [x] **Zero-Knowledge Background Push**: Service Worker (`sw.js`) mendekripsi pesan E2EE secara lokal di background saat web push tiba menggunakan Web Crypto API + IndexedDB.
- [x] **Cache-First Local Message Store**: Pesan tampil instan 0ms saat room dibuka, write-through cache di 6 titik mutasi, kontinuitas pembacaan pesan lama meski lawan bicara me-reset kunci.
- [x] **Zero-Knowledge QR Key Migration UI**: Modal `DeviceTransferModal.tsx` dengan scanner kamera in-app (`html5-qrcode`), pre-warm permission strategy, native camera intent fallback, dan deep link `/transfer?token=...`.
- [x] **Anti-Infinite Reset Loop & History URL Sanitizer**: Local-first token purge saat logout, batas waktu 30 detik (`AbortController`), loading state UI, dan pembersihan otomatis parameter `?logout=1` via `window.history.replaceState`.

### 4. Group & Forum Topics UI
- [x] **Rebranding Forum & Topik Diskusi**: Breadcrumb interaktif `↖ [Grup Induk] • Forum • X anggota`, tombol cepat `🏛️ Forum`, dan Collapsible Action Menu (`⋮`) di mobile.
- [x] **Multi-User Mention Popover**: Autocomplete `@username` dengan navigasi keyboard dan tap-friendly mobile.
- [x] **Shared Media Hub Group**: Media grup bertahan selama TTL 7 hari tanpa terhapus dini oleh ACK download salah satu anggota.

### 5. WebRTC Voice Calling Resilience
- [x] **Anti-Stale Closure Signaling Handlers (`page.tsx`)**: Mengganti pembacaan state `activeCall` dengan `activeCallRef.current` pada handler WebSocket `call_answer` dan `call_reject`, serta mengisi `activeCallRef.current` secara sinkron saat inisiasi panggilan untuk memastikan transisi layar panggilan keluar dari "Memanggil..." ke layar aktif ("00:01", "00:02"...) terpicu seketika saat penerima mengangkat di mobile.

---

## 🎯 Fokus Berikutnya (What's Next)
- [ ] Penambahan fitur katalog avatar premium di modal Profil Studio.

### Kirim Video di Chat, Tahap 4 web (16 Oktober 2026) — kode selesai di `dev`, belum diuji di browser, backend belum dideploy
- Rencana: `docs/plans/backlog/VIDEO_MESSAGE_R2.md`. Input unggah menerima `video/mp4`, `video/quicktime`, `video/webm` (juga lewat drag-and-drop / `stagedExternalFile`). `lib/videoPrep.ts` memeriksa ukuran (bawaan 25 MB) dan durasi (60 dtk) dari `/api/config` (`max_video_size_mb`, `max_video_duration_seconds`), lalu membuat thumbnail JPEG lewat canvas (≤ 512 KB). Video yang melanggar batas ditandai `invalid` dan tidak bisa dikirim.
- `uploadVideo` (`lib/api.ts`): tiket `?purpose=video`, thumbnail diunggah dulu, video lewat XHR dengan progres (%), langsung ke R2. **Fallback upload lewat VPS dihapus** dari `uploadMedia` (semua jenis media): gagal = galat di bar pratinjau, lampiran tetap ada untuk dicoba lagi.
- `MessageBubble`: `<video controls>` dengan poster dari URL thumbnail turunan (`<kunci>.thumb.jpg`); video tidak diunduh otomatis (`preload="none"`), ACK dikirim saat pertama diputar; pengirim memakai blob IndexedDB. Teks pesan tersemat "Video".
- **Wajib saat memakai R2:** CORS bucket harus mengizinkan origin web untuk `PUT`/`GET`/`HEAD` (header `Content-Type`, `Range`); tanpa itu unggah dari browser gagal.
- Tidak ada kompresi video di web (batas 25 MB ditolak apa adanya). Opsi kelak: ffmpeg.wasm.
- Verifikasi: `npm run build` lulus (0 galat). Belum diuji di browser dengan bucket nyata.

### Monetisasi forum, Fase 4 web (20 Oktober 2026) — kode selesai di `dev`, belum diuji di browser, frontend belum dideploy
- `CreateSubGroupModal` dan `SubGroupListDrawer` mengikuti perilaku mobile: info jatah forum aktif, opsi 1 Bulan dikunci untuk paket Gratis, kuota ringkasan AI, dan pesan akhiri topik sesuai hasil server. Logika dibagi lewat `lib/entitlement.ts` (salinan identik dengan mobile, ubah bersamaan).
- Tes: `npm run build` lulus (0 error), `node scripts/test/entitlement-ui.cjs` lulus. Belum diuji interaktif di browser.
- Belum ada halaman admin web untuk memberi paket; sementara lewat `POST /api/admin/entitlements`.
- (21 Okt 2026) Daftar forum di drawer menampilkan **"Ringkasan tidak dibuat (kuota habis)"** untuk `memory_state: quota_exceeded` (`lib/forumLifecycle.ts`). `npm run build` dan `source-message.cjs` lulus. Belum diuji di browser.

### Halaman admin "Paket" (`/admin/plans`) — 21 Oktober 2026 — kode selesai di `dev`, belum diuji interaktif di browser, frontend belum dideploy
- Khusus `wuzz_admin` (tautan "Paket" di navigasi hanya tampil untuk admin; backend tetap penentu). Cari akun → lihat paket yang berlaku beserta alasannya (belum pernah diberi / dicabut / Pro berakhir), forum aktif, kuota AI bulan ini, dan apakah batas ditegakkan server; **Beri Pro** (hari, 0 = tanpa batas waktu), **Cabut paket** (forum dan memori tidak dihapus).
- Bagian **Pro sementara untuk pengguna lama**: pratinjau dulu (jumlah + contoh username), lalu Terapkan dengan dialog konfirmasi; mengirim `expected_eligible` dan menangani 409 (daftar berubah) dengan meminta pratinjau ulang.
- Logika murni di `lib/adminPlans.ts`, klien di `lib/admin-api.ts`. Tes: `node scripts/test/admin-plans.cjs`, `npx tsc --noEmit`, `npm run build` (0 error; rute `/admin/plans` terdaftar). Belum dijalankan di browser terhadap backend sungguhan.
- (21 Okt 2026) **Uji interaktif `/admin/plans` di Chrome HP (RMX3506) terhadap backend lokal sungguhan** (SQLite sementara, sakelar menyala, AI `mock`; tab diatur lewat remote debugging, tanpa menyentuh data produksi): login admin, cari akun, Beri Pro (dialog, catatan, hasil cocok dengan server), Cabut paket, pratinjau grandfather, Terapkan, jalur 409 (daftar berubah antara pratinjau dan terapkan: pesan tampil, dialog tertutup, tidak ada yang tertulis), sesi bertahan setelah muat ulang. Temuan kosmetik: tombol aksi menempel ke teks (diperbaiki dengan `.adm-actions-top`); kartu `modal-card-unified` agak transparan sehingga teks latar tembus (gaya bersama, tidak diubah); chip navigasi keempat "Paket" terpotong di layar 720 px (dapat digulir). Server dev saat itu memakai `npx next dev -p 3047` karena `npm run dev` (`server.js` kustom) dua kali berturut-turut menjawab 500 `ENOENT .next/dev/required-server-files.json`. **Diselidiki 21 Okt 2026: tidak dapat direproduksi.** `server.js` sesuai pola di dokumentasi Next 16.3.5 (`node_modules/next/dist/docs/01-app/02-guides/custom-server.md`) dan di lima skenario berikut `/admin` dan `/login` menjawab 200 tanpa ENOENT: `.next` bersih; `npm run build` lalu `npm run dev` (dengan dan tanpa folder `.next/dev`); port 3047 dan 3099; `node server.js` dan `npm run dev`; restart setelah `kill -9` tanpa membersihkan `.next`. Tidak ada perubahan kode. Penyebab kejadian awal tidak teridentifikasi; bila terulang, simpan log, dan jalan keluar yang terbukti berhasil saat itu adalah `npx next dev -p 3047` (proxy `/api` lewat `rewrites`; tanpa proxy WebSocket).

### Kosmetik halaman admin (21 Oktober 2026) — kode selesai di `dev`, frontend belum dideploy
- **Navigasi admin:** `.adm-nav` kini `flex-wrap: wrap`; di layar sempit chip keempat ("Paket") turun ke baris kedua dan tidak terpotong (diukur di Chrome HP: lebar 360 px, tanpa overflow horizontal; di 1100 px tetap satu baris).
- **Kartu dialog:** `.modal-card-unified` memakai `--bg-card` (95%, token "Opaque modal/card/banner surface" di DESIGN.md) menggantikan `--bg-surface` (72%) yang membuat teks halaman tembus. Terverifikasi di Chrome HP (dialog "Beri paket Pro?": warna terhitung `rgba(30, 41, 59, 0.95)`; masih ada bayangan teks sangat tipis karena token memang 0,95, bukan 1,0). Berlaku untuk semua pengguna kelas ini: 4 halaman admin dan `DeviceLimitModal` di login (dialog login belum dilihat langsung). `DESIGN.md` diperbarui.
- Tes: `tsc`, `npm run build`, dan tes web lulus.

- [x] **Perpanjang masa aktif topik (24 Okt 2026, di `main`, belum dideploy; web masih dijeda)**: `SubGroupListDrawer.tsx` menampilkan tombol "Perpanjang" untuk pembuat forum pada topik aktif, dengan pilihan +1 sampai +3 hari (`extendChoices` di `lib/entitlement.ts`, salinan identik dengan mobile). `npm run build` lulus; belum diuji di browser karena gate web ditutup.
