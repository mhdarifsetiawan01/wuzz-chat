# Laporan Status & Dokumentasi Proyek — Wuzz Chat

## Fitur Stiker Chat (Gratis & PRO) v1 · live VPS `6b1ae059`, QA fisik RMX3506 & perbaikan FCM (3 Januari 2027)

- **QA Fisik RMX3506 & Polish UX/UI Mobile (8/8 terverifikasi langsung di HP):**
  - Penutupan picker stiker: tombol `✕` pada [`StickerPickerPanel.tsx`](../mobile/src/components/stickers/StickerPickerPanel.tsx), intercept tombol Back hardware Android (`BackHandler`) di [`ChatInputBar.tsx`](../mobile/src/components/ChatInputBar.tsx), dan auto-close saat daftar pesan digulir (`onScrollBeginDrag` di [`ChatScreen.tsx`](../mobile/src/screens/ChatScreen.tsx)).
  - Safe-area bawah picker (`useSafeAreaInsets`), umpan balik inline toast + badge `★` emas saat favorit stiker, memori mode tray terakhir (`Emoji` vs `Stiker`), preview balasan stiker `🎭 Stiker` / `🎭 Sticker` di [`quotePreview.ts`](../mobile/src/utils/quotePreview.ts), pemetaan snippet bahasa di [`ChatListItem.tsx`](../mobile/src/components/ChatListItem.tsx), ikon vector seragam (`📦` → `folder`) di [`IconText.tsx`](../mobile/src/components/IconText.tsx), serta centang baca vector kontras di [`StickerMessageContent.tsx`](../mobile/src/components/stickers/StickerMessageContent.tsx).
- **Perbaikan Notifikasi / FCM Stiker & Guardrail Permanen:**
  - [`notificationBackgroundTask.ts`](../mobile/src/services/notificationBackgroundTask.ts) menambahkan `case 'sticker': return tStatic('stickers.pushSent')` (`🎭 Mengirim stiker` / `🎭 Sent a sticker`) agar push DM/background tidak lagi jatuh ke fallback `📎 Mengirim lampiran`; [`frontend/public/sw.js`](../frontend/public/sw.js) diselaraskan dengan `case 'sticker'`.
  - Regression guard dikunci di [`sticker-ui-safety.test.js`](../mobile/scripts/test/sticker-ui-safety.test.js); aturan permanen **Mandatory Push Notification / FCM & Cross-Surface Feature Audit Rule** ditambahkan ke [`.agents/AGENTS.md`](../.agents/AGENTS.md).
  - **Backend VPS (`6b1ae059`):** sudah live & sehat di VPS (`wuzz-backend healthy`, migrasi DB & R2 OK, 0 perubahan backend tambahan pada batch polish/FCM ini).
- **Verifikasi Otomatis:** Mobile `tsc` + `110/110` unit test PASS; `stability-scan.sh` `PASS=6 WARN=1 FAIL=0`; `node --check frontend/public/sw.js` + Frontend `tsc` + `next build` (34/34 rute) PASS.

### Rincian Implementasi Awal & Audit 3-Pass (`6b1ae059`, 3 Januari 2027)

Implementasi **Fitur Stiker Chat (Gratis & PRO) v1** untuk **Mobile (Android/iOS)** + **Admin Web CMS (`/admin/stickers`)** + **Backend Go** selesai dan lulus **Audit 3-Pass** (16 temuan remedi terkunci uji regresi, 0 temuan tersisa di Pass 3):
- **Mockup Visual Disetujui:** [`mockup/stiker-mobile-alur-android.png`](../mockup/stiker-mobile-alur-android.png) & [`mockup/stiker-admin-web.png`](../mockup/stiker-admin-web.png).
- **Backend (`store`, `api`, `ws`, `storage`, `orphanreport`, `push`):**
  - 3 tabel aditif (`sticker_packs`, `stickers`, `user_favorite_stickers`, 0 `ALTER TABLE messages`), proteksi 3 lapis R2 purge/orphan (`media_release.go`, `account_eraser.go`, `orphanreport/report.go`), `R2Storage.PutImmutablePublicObject` (`Cache-Control: public, max-age=31536000, immutable`).
  - REST `/api/stickers/{catalog,favorites}` (in-memory cache 60 dtk + SHA-256 `ETag`/`304 Not Modified`, invalidasi otomatis saat mutasi admin) & `/api/admin/stickers/packs/*` (validasi ketat `.webp`/`.png` `<= 512×512px`, `<= 512 KB`, dukungan `VP8X` alpha statis & tolak WebP animasi).
  - Server-side `ws.StickerGate` fail-closed (`STICKER_PRO_REQUIRED` + anti-spoof URL/content) pada **WebSocket** maupun **REST `POST /api/messages/forward`**, pencegahan bypass blokir media grup, snippet daftar chat `'🎭 Stiker'`, push grup `'🎭 Mengirim stiker'`, 100% backward-compatible dengan APK Play Store lama (`<= 1.61.0`).
- **Admin Web (`frontend/app/admin/stickers/` & `AdminShell.tsx`):** Menu **`Stiker Pack`** di grup *Layanan & Monetisasi*, editor pack + multi-upload grid papan catur transparan + auto-save reorder/emoji tag + pratinjau picker mobile real-time + daftar pack berfilter.
- **Mobile (`mobile/src/components/stickers/`, `services/stickerStore.ts`, `utils/stickerHelpers.ts`, `i18n` ID/EN):** Sticker Picker `Emoji | Stiker` (`Terbaru → Favorit → Pack Gratis → Pack PRO ⭐ → +`), bottom sheet *flush bottom* `Katalog Stiker`, stiker chat tanpa bubble (`StickerMessageContent`), `MessageActionSheet` (*Favorit* & *Lihat Pack*, `statusBarTranslucent`), `StickerProGateBanner` + `ProPlanModal` terbuka di DM & Grup, isolasi `userPlan` per-user + `clearForLogout()` di `AuthContext`, pengecualian galeri media & `mediaCache`, serta retry stiker gagal di DM non-E2EE.
- **Verifikasi Otomatis:** Backend `go vet`, `go test -race` (`orphanreport`, `store`, `api`, `ws`, `storage`), & full `go test -count=1 ./...` 100% PASS; Frontend `tsc` + `next build` (34/34 rute) PASS; Mobile `tsc` + `110/110` unit test PASS; `stability-scan.sh` `PASS=6 WARN=1 FAIL=0`; `security-scan.sh` `PASS=10 WARN=1 FAIL=0`. Arsip rencana: [`docs/plans/archived/03-01-2027-stickers-free-pro/HANDOVER.md`](plans/archived/03-01-2027-stickers-free-pro/HANDOVER.md).

## Paket R3 — Fase 3 (Empat Tab Feed & Rekomendasi Awal) · terbukti live di VPS `5bcfff9b` & teruji fisik 2 akun di RMX3506 (2 Januari 2027)

Implementasi & hardening **Paket R3 — Fase 3** (`5bcfff9b`) sudah live di VPS produksi (`healthy`, `restarts=0`, `oom=false`, `/health` 200, `/api/feed` anonim 401 `no-store`) dan **terbukti di HP fisik RMX3506** (APK `1.61.0 (97)` tanpa bump, SHA-256 `1a06a91ef28b08b7614bdbcaf78db548e371cfa5178485d7b9b752eff7adaa74`):
- **Backend (`feed`, `feed/infra`, `api`)**:
  - `GET /api/feed` mempertahankan 100% kompatibilitas mundur `tab=latest`, tanpa `tab`, dan header `X-Feed-Privacy: 1` (teramati live klien `1.58.0`/`1.58.1` tetap `HTTP 200`).
  - Tab `for_you` mendukung `sort=recommended` (default, CTE kandidat terindeks `LIMIT 500` + 1x `LEFT JOIN user_follows`, skor V1 pure SQL dual-dialect SQLite & PostgreSQL memakai `nowUTC` dari Go + anchor `AT TIME ZONE 'UTC'`, cap engagement `likes<=50` / `comments<=30`, follow boost, dan `seed` + `offset<=500`) dan `sort=latest` (keyset cursor `v1|...`).
  - Tab `following` hanya menampilkan akun yang diikuti (`user_follows.status='accepted'`, tanpa postingan sendiri), fail-closed `[]` bila `!followActive`, urut terbaru dengan cursor `v1|...`.
  - Tab `explore` menambahkan filter wajib `u.is_private_account=FALSE` agar postingan akun privat tidak pernah muncul di Jelajah.
  - Tab `official` tetap 100% identik (CMS, masking, unread dot, offline cache khusus Resmi).
  - Rate limit `90/menit` per `(tenant_id, user_id)` (`429`) dan validasi ketat `400` untuk `tab`, `sort`, serta `offset > 500`.
- **Mobile (`feedSession.ts`, `feedApi.ts`, `FeedContext.tsx`, `FeedScreen.tsx`, `i18n`)**:
  - `FeedTabKey` diperbarui ke `'for_you' | 'following' | 'explore' | 'official'`, ditambah `forYouSort` & `setForYouSort`, *lazy load* saat Feed fokus (`0` kueri `/api/feed` saat cold start di tab Chats), target `createPost` personal selalu `for_you`, serta cakupan `invalidate()`, `checkAccess()`, dan `denyPost()` pada ketiga tab personal (`for_you`, `following`, `explore`).
  - `FeedScreen.tsx` memakai 4 tab horizontal scrollable tanpa emoji mentah (`Untuk Anda` | `Mengikuti` | `Jelajah` | `Resmi`), toggle `Rekomendasi | Terbaru` di tab `Untuk Anda` (kontras WCAG AA `colorInfoText` + reset gulir `FlatList`), empty state khusus `Mengikuti` dengan tombol `Buka Jelajah`, serta mempertahankan 4 `FlatList` terisolasi ala Fase 0.
- **Bukti Pengujian Otomatis & Perangkat Fisik (RMX3506)**:
  - **Otomatis:** `go vet` & full `go test -count=1 ./...` 100% PASS; `-race` pada SQLite & PostgreSQL 16 (`timezone=Asia/Jakarta`) untuk `TestFeedTimelineStableCursor`, `TestFeedPrivacyLifecycle`, `TestFeedFourTabsR3`, & `TestOpenAPISpecCopiesInSync` 100% PASS; `mobile npx tsc --noEmit` & `107/107` unit test PASS; `frontend next build` (33/33) PASS; `security-scan.sh` `PASS=10 WARN=1 FAIL=0`, `stability-scan.sh` `PASS=6 WARN=1 FAIL=0`.
  - **Fisik RMX3506 (2 profil Android: Profil 0 `@mhdarifsetiawan` akun privat vs Profil 10 `@mastwofficial` 0-following):** cold start lazy load (`NO_FEED_QUERY_ON_COLD_START` di log VPS), 4 tab & toggle `Rekomendasi`/`Terbaru` + reset gulir, Mode Gelap EN & Mode Terang ID (4 tab muat penuh di 720px, kontras chip tajam), empty state `Following` + tombol `Open Explore`, stres pull-to-refresh `Official` → 3 tab personal (`official_leak=0`), buat postingan uji privat dari `Explore` (`P0_EXPLORE_MATCH=0`, `P0_FOLLOWING_MATCH=0`, `P0_FOR_YOU_LATEST_MATCH=1`, dan `private_leak=0` di seluruh 4 tab Profil 10) lalu hapus bersih (`DELETE 200`, `AFTER_DELETE_MATCH=0`), serta `WUZZCHAT_CRASH_ZERO`.
- **Dokumentasi & Kontrak**: `docs/openapi.yaml` & `backend/internal/api/openapi.yaml` (identik), `docs/domains/COMMUNITY_FEED.md`, `docs/BACKEND_API.md`, `docs/plans/active/SOCIAL_NETWORK_MASTER_PLAN.md`, `docs/plans/active/README.md`, `docs/PROJECT_STATE.md`, `docs/PROGRESS.md`, dan `PROMPT.md` disinkronkan.

## Profil sosial Fase 2 · selesai 2 Januari 2027

Backend `0531ad8d` aktif di VPS. APK QA `1.60.0 (96)` lulus perpindahan Grid, Daftar, Info dan kembali dari detail di RMX3506. Grid dan Daftar memuat cuplikan dan thumbnail privat. Gambar asli baru diminta ketika detail foto dibuka pada smoke test. Kompilasi Go, `go vet`, smoke test SQLite dan PostgreSQL 16, build web dan 107 berkas uji mobile lulus. [Bukti QA R2](plans/active/SOCIAL_NETWORK_R2_QA.md#qa-profil-fase-2).

Verifikasi sebelum deploy mencakup 37 paket Go. Setelah memperbaiki placeholder SQL pada dua fixture Pro dan Voice, seluruh paket `internal/store` lulus ulang di PostgreSQL 16 dan kedua tes terkait lulus di SQLite. Tiga tes inventaris dan migrasi Feed lulus pada PostgreSQL terisolasi. Dua tes integrasi Groq dilewati karena kunci tidak tersedia.

Revisi UI profil menempatkan header solid di luar area gulir dan membuat baris tab menempel saat Info digulir. Pekerjaan atau Headline pindah ke Info. Saldo Star dan Paket Pro tampil khusus pemilik. AAB R2 `1.61.0 (97)` dari `9665f8bb` sudah disetujui di Play Console, dan env VPS telah diperbarui serta terverifikasi live pada `LATEST_MOBILE_VERSION=1.61.0`, `LATEST_MOBILE_BUILD=97` (`MIN_MOBILE_BUILD=93`). [Status rilis dan verifikasi tersisa](plans/active/SOCIAL_NETWORK_R2_QA.md#status-pengajuan-r2).

## Perbaikan audit lanjutan Feed Fase 1 · backend aktif 1 Januari 2027

Pratinjau personal berbentuk teks, pagination memakai batas stabil, dan Feed mencoba pulih setelah timeout dengan konten lama tetap dibuang. Dashboard mendapat pengukuran bucket privat dan pengiriman gambar. Toolchain Go, Next.js dan dependensi transitif diperbarui. Backend `2e2a3445` sehat di VPS dan smoke test publik lulus. QA dua akun, versi web/CMS yang tayang dan sampel dashboard masih terbuka. [Bukti deployment](plans/active/SOCIAL_NETWORK_R2_QA.md#deploy-backend-perbaikan--1-januari-2027).

## Feed Fase 1 kembali Normal · 1 Januari 2027

**Dilaporkan operator.** Apply dan verify lulus untuk lima gambar dengan total 5.758.532 byte dan URL publik lama telah dicabut. Aplikasi kembali bekerja dalam mode Normal. **Terbukti melalui probe publik.** Health dan konfigurasi 200, Follow aktif, Feed anonim 401 dengan `no-store`. [Audit lanjutan dan batas bukti](plans/active/SOCIAL_NETWORK_R2_QA.md#audit-lanjutan-setelah-kembali-normal) mencatat pagination terlewat, risiko pratinjau eksternal, pemulihan jaringan, advisori dan pemantauan biaya. Gerbang QA dua perangkat masih terbuka.

## Maintenance Penuh Fase 1 · 1 Januari 2027

Operator mengaktifkan Penuh pukul 00.58.05 WIB. Backend lama berhenti normal pukul 00.59.36 WIB. Panel tetap aktif. Setelah jeda tiket 10 menit, backend tetap berhenti dan API publik mengembalikan 503. [Backup final dan uji restore](plans/active/SOCIAL_NETWORK_R2_QA.md#kesiapan-vps-dan-migrasi) dilaporkan lulus oleh operator. Lima postingan berlampiran dan lima gambar cocok, total 5.758.532 byte. Backend `3b0170cd` lulus pemeriksaan health, readiness dan LIST dua bucket dengan konfigurasi runtime. Container dihentikan kembali pukul 01.22.17 WIB. Penuh tetap aktif. Operator mengonfirmasi Follow aktif, indeks blokir siap, kedua bucket dapat diakses dan lima gambar sumber cocok setelah deployment. Operator melaporkan rencana lokal berisi lima postingan dan lima gambar berjumlah 5.758.532 byte. Operator melaporkan apply lulus dengan jumlah dan ukuran yang sama. Pemeriksaan ulang VPS mengonfirmasi Penuh, API 503 dan backend berhenti. Verifikasi terpisah dan pencabutan URL lama belum dilakukan.

## Persiapan VPS Fase 1 · 1 Januari 2027

**Terbukti.** [Pemeriksaan VPS](plans/active/SOCIAL_NETWORK_R2_QA.md#kesiapan-vps-dan-migrasi) memperbarui catatan sebelumnya. Kedua penguji tersimpan setelah panel dimuat ulang. Daftar pada VPS dan container backend cocok. Nama bucket privat ditambahkan ke env, validasi Compose lulus dan backend tetap sehat tanpa restart. Mode Normal. Setelah pemasangan pasangan S3 v2, LIST kedua bucket lulus dari laptop dan konfigurasi Compose VPS. Container berjalan masih memakai kunci lama. Preflight operator lulus, 5 gambar berjumlah 5.758.532 byte sesuai inventaris awal. Lima commit sudah di-push sesuai instruksi pengguna. GitHub `main` cocok dengan `main` lokal di `3b0170cd`. VPS tetap di `a18c72cf` dengan health dan readiness 200. Publikasi frontend otomatis belum terkonfirmasi. Belum ada deployment backend, perubahan DB atau migrasi.

## APK QA Fase 1 · 1 Januari 2027

**Terbukti.** [APK ARM64 Fase 1](plans/active/SOCIAL_NETWORK_R2_QA.md#apk-fase-1-di-rmx3506) terpasang melalui profil utama RMX3506 tanpa bump. SHA-256 cocok di kedua profil. Uji buka dan pengujian dua HP masih tertunda. Belum ada aktivasi produksi.

## Privasi Feed dan paket R2 · 31 Desember 2026

**Serah terima.** Commit Fase 1 `3b0170c` sudah digabungkan ke `main` lokal dari `dev` tanpa push. Pengguna mengonfirmasi dua akun sudah masuk whitelist Maintenance Fitur. Nama akun ada di `docs/local/FEED_QA_ACCOUNTS.md` pada mesin operator. Build APK uji Fase 1 tanpa bump versi dan langkah produksi ditunda.

**Perbaikan audit Fase 1 · tes saja.** Pemeriksaan sesi, tiket privat, hasil mutasi, pratinjau personal, moderasi dan SQLite diuji ulang. Go 879 lulus dan 3 dilewati, 19 tes dengan `-race` lulus, mobile 106/106, TypeScript dan build web lulus. [Bukti dan batas pengujian](plans/active/SOCIAL_NETWORK_R2_QA.md#audit-akhir-fase-1).

**Terbukti Fase 0.** Semua uji lulus, commit dan merge lokal `b9a02a4`. R1 terpisah dilewati. Pertahankan `1.59.0 (95)` sampai instruksi rilis. Play setelah Fase 1 dan 2 lulus. Pembaruan wajib direncanakan saat rilis gabungan setelah build baru tersedia. Pengguna menerima opsi melepas lampiran lama jika biaya migrasi terlalu mahal. Biaya belum diukur dan belum ada penghapusan.

**Tes saja Fase 1.** Hapus Pengikut tanpa notifikasi, filter SQL Follow dan blokir, akses gambar privat, invalidasi Android, share referensi dan push generik diuji lokal. Simulasi salin dan pemulihan lima gambar sintetis lulus.

**Terbukti oleh operator.** Kelima gambar asli terbaca, 5.758.532 byte sesuai inventaris. Sumber Supabase masih publik. Worker Production yang terlihat hanya menyajikan aset statis tanpa binding R2. Bypass cache terlihat hanya untuk media lama. Record A API berstatus DNS only. Transformations zona `wuzzhub.id` nonaktif. Cache origin masih perlu diuji. [QA R2](plans/active/SOCIAL_NETWORK_R2_QA.md) memuat bukti dan batas. **Belum** ada migrasi objek produksi, pengujian fisik Fase 1 atau pekerjaan Fase 2.

**Backup Feed.** [Preflight operator](OPERATIONS.md#backup-lokal-feed-sebelum-migrasi) lulus untuk PostgreSQL 17 dan Docker lokal. Simulasi arsip terenkripsi dan restore lulus dengan data sintetis. Operator sudah membuat arsip awal terenkripsi. Dump terbaca dan lima gambar sesuai inventaris. Operator berhasil memulihkan arsip asli secara lokal dan mencocokkan lima postingan berlampiran dengan lima gambar. Backup dan pemulihan perlu diulang setelah penulisan berhenti saat maintenance.

**Audit baca-saja.** Tidak ditemukan peringatan kolektor pada sampel log VPS. [Hasil produksi operator](plans/active/SOCIAL_NETWORK_R2_QA.md#inventaris-media-lama--31-desember-2026) mencatat 4 lampiran R2 sebesar 4,28 MB. Satu lampiran Supabase berukuran 1,47 MB. Total lima lampiran 5,76 MB. Migrasi dan penghapusan belum dilakukan.

**Simulasi migrasi Fase 1.** [Alat baca-saja](OPERATIONS.md#simulasi-migrasi-lampiran-feed) lulus dengan data sintetis. Operator mengonfirmasi 4 kandidat R2 dan 1 postingan tertahan dengan pola Supabase. [Pemeriksaan metadata](OPERATIONS.md#pemeriksaan-metadata-supabase-lama) mengonfirmasi satu objek di katalog bucket publik. Akses anonim dan isi berkas produksi belum diuji.

**Alat migrasi Fase 1.** Subperintah [migrate](OPERATIONS.md#migrasi-feed-ke-r2-privat) terpisah mendukung rencana, penyalinan terverifikasi dari R2 dan Supabase, verifikasi tujuan serta rollback database sebelum aktivasi. Uji PostgreSQL sementara dan objek tiruan lulus. Belum digunakan di produksi. Akses publik lama belum dicabut.

**R2 privat.** Bucket privat terlihat di dashboard dan operator mengonfirmasi pembuatan token baru. [Pemeriksaan akses lokal](OPERATIONS.md#uji-token-dua-bucket-feed) lulus uji tiruan. Operator mengonfirmasi izin LIST di kedua bucket R2 nyata. PUT privat, GET bertanda tangan dan penghapusan objek uji lulus. Uji ulang operator mengonfirmasi GET anonim S3 ditolak dengan HTTP 400 dan XML `InvalidArgument/Authorization`. Seluruh pemeriksaan objek sintetis lulus. Pengguna menerima sementara risiko akses admin R2 lintas proyek dan [menunda peninjauan token Semantic Academy](plans/backlog/README.md#tinjauan-token-r2-semantic-academy). Izin tetap sama. Tidak ada perubahan VPS.

## Rencana Feed dan profil sosial (31 Des 2026)

**Terbukti di perangkat pada baseline.** RMX3506 dengan APK `1.58.1 (94)` menampilkan pengumuman Resmi di Terbaru dan Jelajah setelah refresh Resmi. **Perbaikan yang diuji otomatis.** Perbaikan Fase 0 di `dev` memisahkan snapshot tab dan akun, membatalkan permintaan lama, serta memvalidasi cache dan respons per tab. **Perangkat:** APK uji pertama `1.59.0 (95)` lulus pemeriksaan kartu antar-tab dalam rekaman, tetapi posisi gulir Jelajah bergeser. APK terbaru dengan daftar native per tab lulus uji pemulihan posisi gulir dan transisi di tiga tab. **Terbukti saat memutar MP4:** video dan track audio berhenti saat pindah dari Resmi ke Terbaru atau Jelajah. Pengumuman QA dihapus dan hilang setelah refresh. **Latensi terkontrol lulus:** tambahan sekitar 650 ms pulang-pergi di RMX3506. **Pagination perangkat lulus** pada APK QA dengan ukuran halaman 5. API produksi mengembalikan 5 + 3 kartu unik di masing-masing Terbaru dan Jelajah. Pembatalan, percobaan ulang, dan pemulihan posisi gulir lulus. APK normal dengan ukuran halaman 20 dipasang kembali. [Rencana pengembangan](plans/active/SOCIAL_NETWORK_MASTER_PLAN.md) · [Catatan QA R1](plans/active/SOCIAL_NETWORK_R1_QA.md).

## Perbaikan Lifecycle Reset Kunci E2EE Mobile, Kebijakan Step-Up HIGH-04 & Single-Flight Cold Start (30 Des 2026 — di branch `dev`)

Menyelesaikan bug di mana pengguna akun hybrid (password + Google) yang mereset kunci E2EE di HP seolah-olah berhasil masuk ke Home padahal server menolak HTTP 401 (`E2EE: error`), sehingga diminta reset kunci berulang kali setiap kali aplikasi di-kill dan dibuka ulang — **`mobile/` only, 0 perubahan backend/web/skema DB, lulus audit 5-sumbu & remedi `DEC-04`, terverifikasi langsung di perangkat fisik `RMX3506`**. Arsip rencana: [`docs/plans/archived/30-12-2026-mobile-e2ee-reset-lifecycle/HANDOVER.md`](plans/archived/30-12-2026-mobile-e2ee-reset-lifecycle/HANDOVER.md).
- **State Machine E2EE Murni (`mobile/src/services/e2eeLifecyclePolicy.ts`, `mobile/src/context/AuthContext.tsx`):** mengekstrak `createE2EEResetRunner` (menjaga `e2eeStatus` tetap `'conflict'` selama proses reset maupun saat gagal agar `KeyConflictModal` tidak unmount dan pesan error selalu tampil; baru beralih ke `'ready'` setelah `resetPublicKey` + `SecureStore` sukses; membersihkan kunci yatim bila sesi berubah mid-write), `createE2EEInitController` (single-flight deduplication saat cold start untuk menghilangkan duplikasi paralel `PUT /api/users/public-key` & mencegah false-positive `409` pada akun baru, plus isolasi generasi anti-stale), serta `resolveOwnershipProofPolicy` (selaras backend HIGH-04 `verifyOwnership`: akun ber-password wajib memakai password, akun Google-only `has_password=false` tetap memakai pemilih akun Google).
- **Hardening Modal & Pemulihan Error (`mobile/src/components/KeyConflictModal.tsx`, `DeleteAccountModal.tsx`, `E2EEKeyModal.tsx`, `mobile/src/screens/SettingsScreen.tsx`):** menghilangkan tombol *dead-end* `"Lupa kata sandi? Gunakan Google"` pada akun ber-password di kedua modal (prop `googleLinked` dipertahankan opsional untuk kompatibilitas), memperbaiki pelanggaran *Rules of Hooks* & menambah `statusBarTranslucent` pada `KeyConflictModal`, menambahkan tombol **Sinkronkan Ulang Kunci** (`onRetryInit={initE2EEKeys}`) + auto-close anti *Modal stacking* pada `E2EEKeyModal`, serta menyesuaikan judul/deskripsi khusus akun Google-only.
- **Bukti Verifikasi:** `mobile` (`npx tsc --noEmit` 0 error, `94/94` berkas uji lulus termasuk `e2ee-lifecycle-policy.test.js`), `stability-scan.sh` (`PASS=6 WARN=1 FAIL=0`), `security-scan.sh` (`PASS=10 WARN=1 FAIL=0`), `backend` (`TestGoogleSecurity*` & `TestGoogleHTTP_ResetPublicKeyWithGoogleReauth` 3/3 PASS), serta uji live APK QA `1.58.1 (94)` (`-PskipSmartBump`) di `RMX3506` (cold start 1x `AuthContext`, password salah 401 menahan modal + menampilkan error inline, reset dengan password benar → `am force-stop` → buka ulang langsung masuk Home dengan **`E2EE Active`** dan 0 error logcat).

## Konfirmasi Keluarkan Peserta Podcast & Meeting — Sementara vs Permanen (30 Des 2026 — di branch `dev`)

Menambahkan dialog bottom sheet konfirmasi 2 opsi saat Host/Moderator mengeluarkan peserta dari Podcast atau Meeting (**Sementara** — bisa join lagi, vs **Permanen** — tidak bisa join lagi di sesi ini, plus **Batal**) untuk mencegah insiden salah pencet dan mendukung moderasi fleksibel — **`backend/` + `mobile/`, 0 perubahan skema/migrasi DB, 100% kompatibel APK lama, lulus audit 5-sumbu & remedi `DEC-03`**. Arsip rencana: [`docs/plans/archived/30-12-2026-voice-kick-confirmation/HANDOVER.md`](plans/archived/30-12-2026-voice-kick-confirmation/HANDOVER.md).
- **Backend `allow_rejoin` & Unicast WS (`backend/internal/store/voice_store.go`, `voice/moderation.go`, `voice/service.go`, `api/voice_handler.go`, `ws/voice_broadcast.go`):** memperluas `KickParticipant(..., allowRejoin ...bool)` dan `POST /api/voice-rooms/{id}/participants/{uid}/kick` (`{ allow_rejoin?: boolean }`, default `false` untuk APK lama); mode **Sementara** menyetel `is_kicked = FALSE, role = 'listener', can_speak = FALSE, is_connected = FALSE` (mempertahankan tiket berbayar; saat rejoin **Podcast** kembali sebagai listener, saat rejoin **Meeting** otomatis dipulihkan ke `speaker` + `can_speak = true` dengan tetap menjaga `is_muted_by_host`); `EventVoiceKicked` kini dikirim unicast melalui `hub.NotifyUser` membawa `allow_rejoin` agar target menerima alert meski sedang minimize di chat lain.
- **Mobile Bottom Sheet & Alert (`mobile/src/components/voice/VoiceKickConfirmModal.tsx`, `VoiceRoomScreen.tsx`, `VoiceRoomContext.tsx`, `api/voice.ts`, `i18n/locales/{id,en}/voice.ts`):** mengganti kick langsung tanpa konfirmasi dengan bottom sheet *flush-bottom* (`statusBarTranslucent`, `ScrollView flexShrink: 1`, conditional render, Light & Dark WCAG AA, anti double-tap spinner), menampilkan avatar peserta, kartu opsi **Sementara** (ikon `exit` amber + sub-teks kecil `Bisa join lagi`), kartu **Permanen** (ikon `ban` merah + sub-teks kecil `Tidak bisa join lagi di sesi ini`), tombol **Batal**, serta membedakan alert korban (`voice.room.kickedTemp` vs `voice.room.kickedPerm`).
- **Bukti Verifikasi:** `backend` (`go vet ./...` 0 error, `go test -count=1 ./...` 100% PASS termasuk test baru `TestVoiceService_KickTemporaryAllowsRejoinAndPermanentBlocks` Podcast+Meeting & `TestVoiceAPI_KickTemporaryAndPermanent`), `mobile` (`npx tsc --noEmit` 0 error, `93/93` berkas uji lulus termasuk `voice-kick-confirm.test.js`), `stability-scan.sh` (`PASS=6 WARN=1 FAIL=0`), `security-scan.sh` (`PASS=10 WARN=1 FAIL=0`).

## Hardening Audio Podcast & Voice Room (Hybrid AEC, Background Playback FGS, Listener Mute Audio & Real-Time Mic UI) (30 Des 2026 — di branch `dev`)

Menyelesaikan kebocoran mikrofon satu arah (`Host` → `Promoted Speaker`) pada Podcast & Meeting, hilangnya audio saat layar mati atau aplikasi di-minimize/pindah app, tombol `Speaker` non-fungsional pada Listener Podcast, indikator mic self-mute yang menyesatkan, serta badge angkat tangan (✋) usang pada pembicara aktif — **`mobile/` + `backend/` (`moderation.go` only), 0 perubahan skema/migrasi DB, lulus audit independen 4-sumbu & remedi `DEC-07`**. Arsip rencana: [`docs/plans/archived/30-12-2026-podcast-voice-audio-hardening/HANDOVER.md`](plans/archived/30-12-2026-podcast-voice-audio-hardening/HANDOVER.md).
- **Opsi B Hybrid Audio & Hardware AEC (`mobile/src/utils/voiceAudioProfile.ts`, `mobile/src/context/VoiceRoomContext.tsx`):** seluruh peserta **Meeting** dan Host/Speaker **Podcast** terhubung pada `MODE_IN_COMMUNICATION` + `USAGE_VOICE_COMMUNICATION` sejak sebelum `lkRoom.connect()` agar Hardware AEC Android aktif penuh; pendengar murni Podcast tetap menikmati `USAGE_MEDIA` Hi-Fi + TWS A2DP, dan saat dipromosikan menjadi speaker otomatis melakukan upgrade singkat dengan **JWT LiveKit baru (`voiceApi.joinRoom`, `canPublish: true`)** sebelum reconnect, mempertahankan mode komunikasi *sticky* saat Mute/Unmute, serta dilengkapi guard anti-race `!upgradingAudioRoleRef.current`, pembersihan listener `rm.removeAllListeners()`, dan *shallow equality* `syncLiveMicStates`.
- **Background & Screen-Off Playback (`mobile/plugins/android-voice-service/*`, `withAndroidVoicePlaybackService.js`, `withAndroidPermissionCleanup.js`, `app.json`, `voicePlaybackService.ts`):** menambahkan Android Foreground Service terpisah `VoicePlaybackService` (`foregroundServiceType="mediaPlayback"`, `PARTIAL_WAKE_LOCK`, tanpa `RECORD_AUDIO`, tanpa mengubah `AudioManager`), handoff 1-notifikasi tanpa celah dengan `OngoingCallService` saat Mute ↔ Unmute + chronometer stabil (`sessionJoinedAtRef`), serta mengaktifkan iOS `UIBackgroundModes: ["audio"]` (*catatan Play Console*: rilis APK/AAB berikutnya mendeklarasikan FGS `Media playback`).
- **Listener Mute Audio, Live Mic Icon & Guard Raise Hand (`VoiceRoomScreen.tsx`, `VoiceParticipantTile.tsx`, `registry.ts`, `id/en/voice.ts`, `backend/internal/voice/moderation.go`):** mengganti tombol kiri Listener Podcast menjadi **Suara / Dibisukan** (`RemoteParticipant.setVolume(0 / 0.85)`, termasuk peserta/track baru), menyinkronkan ikon mic merah/hijau secara real-time dari LiveKit `TrackMuted`/`TrackUnmuted`, menyembunyikan badge ✋ pada speaker aktif, dan menambah guard no-op idempoten `RaiseHand` di backend Go.
- **Bukti Verifikasi:** `backend` (`go vet ./...` 0 error, `go test -count=1 ./...` 100% PASS), `mobile` (`npx tsc --noEmit` 0 error, `92/92` berkas uji lulus termasuk `voice-fgs-plugin.test.js`, `voice-playback-service.test.js`, `voice-hybrid-audio.test.js`), `stability-scan.sh` (`PASS=6 WARN=1 FAIL=0`), `security-scan.sh` (`PASS=10 WARN=1 FAIL=0`).

## Sanitasi Error Offline & Anti-Kebocoran Pesan Teknis di Mobile, Web & Backend (30 Des 2026 — di branch `dev`)

Menutup seluruh kebocoran pesan teknis, error jaringan mentah (`Network request failed`, `Failed to fetch`, `Load failed`), kode status HTTP (`status 502`), HTML proxy 5xx, jargon protokol (`WebSocket`, `SDP`, `WebRTC`, `ExoPlayer`, `LiveKit`, `expo-iap`), dan error SQL/Go (`pq:`, `sql:`, `sqlite`) ke pengguna, sekaligus memperbaiki UX offline di Info Grup, Pengaturan Grup, dan layar kritis lainnya — **`mobile/` + `frontend/` + `backend/`, 0 perubahan skema/migrasi DB, lulus audit independen 5-sumbu (22/22 temuan tuntas)**. Arsip rencana: [`docs/plans/archived/30-12-2026-offline-friendly-error-handling/HANDOVER.md`](plans/archived/30-12-2026-offline-friendly-error-handling/HANDOVER.md).
- **Mobile Centralized Error Normalizer, `apiClient` & Native SDK Allowlist (`mobile/src/utils/errorNormalizer.ts`, `mobile/src/api/{client,media,types}.ts`, `mobile/src/i18n/locales/{id,en}/common.ts`):** menambahkan 15 key i18n `common.error.*` (ID/EN), memblokir HTML 5xx & raw `err.message` pada `apiClient` (termasuk pre-abort short-circuit & race guard HTTP-vs-timeout), memisahkan `callerAborted` (`REQUEST_ABORTED`) vs `408 Timeout`, memperbaiki bug double-upload R2 saat offline di `media.ts`, serta menerapkan `getNativeSdkErrorMessage` pada LiveKit (`LiveMediaViewport`, `VoiceRoomContext`), Play Billing (`starBilling`), `VideoPlayerModal`, `CallContext`/`webrtcService`, `ChatInputBar`, `NotificationSettingsModal`, dan `renderError`+`onRenderProcessGone` pada `OfficialMediaPlayer` WebView.
- **Mobile Offline UX & Abort Safety (`GroupInfoScreen.tsx`, `GroupSettingsScreen.tsx`, `NewChatScreen.tsx`, `PostCommentsModal.tsx`, `LiveManagementScreen.tsx`, `GroupPreviewModal.tsx`, `App.tsx`, dll.):** menambahkan state offline bersih + tombol **Coba lagi** di Info Grup & Pengaturan Grup (tidak lagi menampilkan placeholder `"Grup · 0 anggota"` atau form setengah mati), mencegah `"Tidak Ditemukan"` / `"Belum ada komentar"` palsu saat offline, menghapus duplikasi popup di `DeviceTransferModal`, dan menyelaraskan guard abort di modal Star/Sub-grup/Verifikasi.
- **Frontend Web Hardening (`frontend/lib/errorNormalizer.ts`, `api.ts`, `follows.ts`, `admin-api.ts`, `adminAnnouncements.ts`, `pushNotification.ts`, `chat/page.tsx`, `GroupInfoDrawer.tsx`, dll.):** menormalisasi seluruh respons REST/upload/push/kamera/WebRTC, mempertahankan `ContactError` 429/503 & `options.signal` 15s timeout, mengganti `AbortSignal.timeout(15000)` & raw `fetch` pin/unpin dengan `apiRequest`, serta menambah parallel fetch + `AbortController` + tombol **Coba lagi** di `GroupInfoDrawer`.
- **Backend Go Catch-All Sanitizing (`backend/internal/api/error_sanitize.go`, `memory_handler.go`, `connection_handler.go`, `chat_handler.go`, `group_handler.go`, `auth_handler.go`):** menerapkan `logAndFallback500` (0% refleksi `err.Error()` pada HTTP 500), `safePublicError`/`safePublicErrorNoLog` dengan daftar marker SQLite/Postgres/Go lengkap, dan `sanitizeLogLine` (strip CRLF + batas 512 byte anti log forging/bloat disk VPS).
- **Bukti Verifikasi:** `mobile` (`npx tsc --noEmit` 0 error, `89/89` unit test PASS termasuk 4 test baru & cold-cache `star-billing.test.js`, `stability-scan.sh` `PASS=6 WARN=1 FAIL=0`), `frontend` (`follow-contact.cjs` PASS, `next build` 33/33 rute), `backend` (`go vet ./...` 0 error, `go test -count=1 ./...` 100% PASS), `security-scan.sh` `PASS=10 WARN=1 FAIL=0`.

## Optimasi Latensi Pengiriman Pesan WebSocket Backend & DM Contact Policy (30 Des 2026 — di branch `dev`)

Memangkas waktu tunggu *pending* pengiriman pesan DM (🕒 ➔ ✓) pada arsitektur PostgreSQL remote (Supabase Seoul) + Upstash Redis — **`backend/` only, 0 perubahan skema/migrasi DB, 0 perubahan mobile/web, 100% mempertahankan invariant keamanan & lock-order P0–P7**. Arsip rencana: [`docs/plans/archived/30-12-2026-ws-send-latency-opt/HANDOVER.md`](plans/archived/30-12-2026-ws-send-latency-opt/HANDOVER.md).
- **Eliminasi Head-of-Line Blocking `onTyping` (`store/dm_contact_policy.go`, `ws/client.go`, `ws/contact_policy.go`):** mengompres `CanSendContactTyping` dari 12 SQL round-trip + transaksi `FOR UPDATE` menjadi **1 query read-only** (*fresh fail-closed*, O(1) di grup besar), memindahkan dispatch `TypeTyping` di `ReadPump` ke *non-blocking coalesced goroutine* (`typingInFlight atomic.Bool`, maks 1/koneksi, snapshot `RoomID` & `GetProfile()`), dan melewati `isAuthorizedForRoom` ganda untuk DM saat `dmContactPolicy` aktif.
- **Kompresi SQL `saveContactMessages` & Pre-Save Gates (`store/contact_lock.go`, `store/dm_contact_policy.go`, `ws/client.go`):** batching `LockContactUsers` & `lockAndValidateContactUsers` (`ORDER BY id FOR UPDATE`, 5 RT ➔ 1 RT), 1-query `readContactRoom` (`FOR UPDATE OF c` aman untuk PostgreSQL `LEFT JOIN`), *fast-path* single-message `saveSingleContactMessage` yang melipat cek duplikat (`ErrMessageScope`/retry) + block ke dalam 1 query terkunci, short-circuit `openContactDM` (0 SQL pada chat DM harian `allowed` + `EXISTS` menggantikan `COUNT(*)`), serta melewati `IsConversationExpired` & `isAuthorizedForRoom` ganda pada `onMessage` DM — memangkas **17 SQL ➔ 6 SQL** per pesan DM.
- **ACK Instan & Bounded Async Redis Publish (`ws/client.go`, `ws/hub.go`, `app/wire.go`):** mengirim `SafeSend(TypeReceipt)` + `sendAck` segera setelah DB commit sebelum `BroadcastRoom`, dan mengaktifkan `Hub.SetAsyncBrokerPublish(true)` (4 worker, buffer 1024) di `wire.go` agar jitter Upstash tidak memblokir `ReadPump`.
- **Bukti Verifikasi:** `cd backend && go vet ./...` **PASS (0 error)**, `go test -count=1 ./...` **PASS 100% seluruh 28 paket**, `go test -race -count=1 ./internal/ws/...` **PASS (0 data race)**, plus test baru `dm_contact_policy_perf_test.go`, `typing_nonblocking_test.go`, dan `hub_cluster_perf_test.go`.

## Perbedaan Warna Centang Dibaca (`read`) vs Terkirim (`delivered`) di Bubble Chat Mobile (30 Des 2026 — di branch `dev`)

Memperjelas perbedaan visual indikator status pesan di atas bubble biru `#126ee3` (Light & Dark Mode) agar status **Sudah Dibaca (`read`)** langsung terbaca sekilas — **`mobile/` only, 0 perubahan backend/web**. Arsip rencana: [`docs/plans/archived/30-12-2026-read-receipt-color/HANDOVER.md`](plans/archived/30-12-2026-read-receipt-color/HANDOVER.md).
- **Warna & Ketebalan Ikon (`mobile/src/components/MessageStatusIcon.tsx`):** mengubah centang 2 `read` dari `#ffffff` menjadi **Hijau Mint Terang (`#6ee7b7`)** dengan `active={status === 'read'}` (`strokeWidth: 2.1`), serta `sending`/`sent`/`delivered` dari `#bae6fd` menjadi **Putih Redup (`rgba(255, 255, 255, 0.68)`)** (`strokeWidth: 1.75`).
- **Regression Guard & Bukti Verifikasi:** menambah `mobile/scripts/test/message-status-icon.test.js` (memverifikasi pemetaan ikon, warna, `active` stroke, dan kontras WCAG 2.1 AA non-text `>= 3.0:1` di atas bubble Light/Dark/Highlight); `cd mobile && npx tsc --noEmit` **PASS (0 error)**, `cd mobile && npm run test:unit` **PASS (`85/85` berkas uji lulus)**, `stability-scan.sh` **`PASS=6 WARN=1 FAIL=0`**.

## Perbaikan Keyboard Terminimize & Gelembung Kosong di Chat DM 1-on-1 (30 Des 2026 — di branch `dev`)

Menyelesaikan dua bug yang saling terkait pada layar DM 1-on-1 Mobile (keyboard Android tiba-tiba terminimize saat pesan masuk/`ack`/reconnect singkat, serta munculnya gelembung kosong sekilas di atas `ChatInputBar` saat membuka DM atau saat status kontak dimuat ulang) — **`mobile/` only, 0 perubahan backend/web, 100% mempertahankan invariant fail-closed Follow/Contact Privacy**. Arsip rencana: [`docs/plans/archived/30-12-2026-dm-keyboard-banner-fix/HANDOVER.md`](plans/archived/30-12-2026-dm-keyboard-banner-fix/HANDOVER.md).
- **Non-Destructive Revalidate (`mobile/src/utils/followState.ts`, `mobile/src/hooks/useFollowResource.ts`):** menambahkan `FollowSnapshot.revalidate()` yang tetap mempertahankan `data` terakhir selama request HTTP *in-flight*, tetap meng-abort request lama & membuang respons *stale* via `revision`, serta tetap **fail-closed (`data = null; error = err`)** saat gagal atau `cancel()`. `useContactStatus` memakai `revalidate()` untuk event rutin `ack`/`message`, dan tetap memakai hard `refresh()` / `cancel()` (fail-closed instan) untuk `error`, `contact_policy_changed`, WS `disconnected`, `AppState` background, serta perpindahan akun/room/tenant.
- **Isolasi Kunci Keyboard vs Blokir Kirim & Gating Banner (`mobile/src/components/ChatInputBar.tsx`, `mobile/src/screens/ChatScreen.tsx`):** menambahkan prop opsional `sendDisabled?: boolean` pada `ChatInputBar` (memblokir kirim teks, audio, lampiran, dan emisi `typing` tanpa mengubah `<TextInput editable={false} />`, serta mempertahankan tombol Kirim redup saat `hasDraft` agar tidak berkedip ke ikon Mic), memisahkan `dmConfirmedRestricted` (`can_send_dm === false` ➔ `disabled`) dari `dmRestricted` (`sendDisabled` + `dmRestrictedRef.current`), serta hanya merender `<View style={styles.dmRestrictedBanner}>` saat `showDmRestrictedBanner` (`can_send_dm === false || Boolean(contact.error)`).
- **Regression Guards & Bukti Verifikasi:** memperluas `follow-state.test.js` & `follow-lifecycle.test.js`, menambah `dm-keyboard-banner-safety.test.js`; `cd mobile && npx tsc --noEmit` **PASS (0 error)**, `cd mobile && npm run test:unit` **PASS (`84/84` berkas uji lulus)**, `stability-scan.sh` **`PASS=6 WARN=1 FAIL=0`**, `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**.

## Redesign Halaman Depan (*Home Screen Mockup Fidelity Light & Dark Mode*) (30 Des 2026 — di branch `dev`)

Menyelaraskan tampilan halaman depan (`Obrolan`) di perangkat fisik (`RMX3506`) dengan mockup resmi Light Mode (*Cool Daylight*) & Dark Mode (OLED Deep Navy) — **`mobile/` only, 0 perubahan backend/web, 0 dependensi baru, 0 tambahan biaya API/polling**. Arsip rencana: [`docs/plans/archived/30-12-2026-mobile-home-redesign/HANDOVER.md`](plans/archived/30-12-2026-mobile-home-redesign/HANDOVER.md).
- **Utilitas Tray Aktif & Favorit (`mobile/src/utils/homeTray.ts`, `mobile/scripts/test/home-tray.test.js`):** `buildHomeTrayItems()` menggabungkan grup dengan sesi Voice Room aktif (Podcast ring ungu / Meeting ring hijau) diikuti kontak favorit tanpa duplikasi (maks 12, fallback `grp_`/`sub_`, label Unicode/emoji-safe via `Array.from`), serta mengembalikan `[]` saat kosong agar blok tray auto-hide total (0 ruang mati).
- **Floating Bottom Bar Frosted & Scrim (`mobile/src/navigation/MainTabNavigator.tsx`):** menaikkan opasitas kapsul ke `0.96` agar teks chat tidak tembus, menambahkan SVG bottom fade scrim (`pointerEvents="none"` + `useId()`) agar daftar chat menghilang halus di belakang bar navigasi sistem Android.
- **Tombol Forum Header (`mobile/src/components/forum/ForumBubble.tsx`):** menambah prop opsional `placement?: 'fab' | 'header'` (`36×36dp` + `hitSlop` `6dp` + titik indikator biru `#126ee3`/`#38bdf8` saat `reviewCount > 0`), menghilangkan tumpukan 2 FAB di kanan bawah.
- **Baris Chat & Layar Utama (`mobile/src/components/ChatListItem.tsx`, `mobile/src/screens/RecentChatsScreen.tsx`):** badge unread pindah ke kanan bawah (`#126ee3` Light WCAG AA `4.81:1`), pembatas garis tipis terindentasi (`left: 86`), hapus tag `[Grup]` berulang, mini pill sesi voice aktif (`🎧/🎙️ N`), pendar atas `<ProfileHeroBackdrop variant="subtle" />`, search bar full-pill, filter chips pill (Dark badge `#38bdf8` `7.24:1`), dan 1 FAB Compose utama (`<Icon name="edit" />`).
- **Bukti Verifikasi & Audit 5-Axis:** `cd mobile && npx tsc --noEmit` **PASS (0 error)**, `cd mobile && npm run test:unit` **PASS (`83/83` berkas uji lulus)**, `stability-scan.sh` **`PASS=6 WARN=1 FAIL=0`**, `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**, 6 temuan audit diperbaiki, dan terverifikasi langsung pada perangkat fisik `RMX3506` (`1.56.0 (91)` tanpa bump).

## Mobile Brand Polish (*Mockup Fidelity Pass*), Kalibrasi *Cool Daylight* Light/Dark & Floating Bottom Bar (30 Des 2026 — di branch `dev`)

Menyelaraskan tampilan nyata di perangkat fisik (`RMX3506`) dengan 4 mockup resmi WuzzChat (*Group Info, Profil Diri, Profil Visitor, Ruang Chat*), mengkalibrasi tema Light & Dark agar lebih adem/berdimensi, mengubah bottom tab bar menjadi kapsul melayang transparan gaya Telegram, serta menyiapkan pondasi arsitektur siap masa depan (**Custom Hero Banner** & **Custom Bubble Free vs PRO**) — **`mobile/` only, 0 perubahan backend/web, 0 dependensi baru**. Arsip rencana: [`docs/plans/archived/30-12-2026-mobile-mockup-fidelity/HANDOVER.md`](plans/archived/30-12-2026-mobile-mockup-fidelity/HANDOVER.md).
- **Brand Tokens & Extensible Bubble Presets (`mobile/src/theme/{colors,darkColors,bubblePalette,bubblePresets,index}.ts`):** menambah 12 token simetris Light/Dark (`heroGlassBtnBg/Border`, gradien Bento Amber/Violet/Azure, `chatCanvasBg`, `cardBorderSoft`), kalibrasi Light Mode *Cool Daylight* (`bgBase: '#eaeff6'`, `chatCanvasBg: '#dfe9f4'`, `bgInput: '#e4ebf3'`) & Dark Mode (`chatCanvasBg: '#09101d'`), upgrade bubble kirim default ke `#126ee3` (WCAG AA `4.81:1`) + reply kaca terang `rgba(255,255,255,0.20)`, dan modul `bubblePresets.ts` (`resolveBubblePreset`) siap diferensiasi PRO vs Free.
- **Primitif UI (`ProfileHeroBackdrop.tsx`, `BentoHighlightCard.tsx`, `GroupedList.tsx`, `ChatCanvasBackdrop.tsx`):** Hero Banner potongan horizontal tegas (hapus fade kabut 42%) + kontrak `bannerSource?: HeroBannerSource`, Bento gradien diagonal SVG sejati + `compactRow`, kartu bersih tanpa shadow abu-abu kusam (`elevation: 0`), `QuickActionTile` `shape="pill"`, dan doodle kanvas chat halus.
- **Profil, Info Grup & Chat (`FollowProfileActions.tsx`, `UserProfileScreen.tsx`, `GroupInfoScreen.tsx`, `MessageBubble.tsx`, `DateSeparator.tsx`, `ChatScreen.tsx`, `ChatInputBar.tsx`):** topBar kaca terang adaptif scroll (`scrollY >= 92`), pill pengikut 1 baris kompak, Bento di atas 3 tombol pill Profil Diri, SVG gradien bubble kirim (`60fps`), pill reaksi putih melayang, serta Date/System pill *cool-slate* non-putih.
- **Floating Bottom Bar Transparan (`MainTabNavigator.tsx`, `theme/fab.ts`, `RecentChatsScreen.tsx`, `FeedScreen.tsx`, `CallsHistoryScreen.tsx`, `SettingsScreen.tsx`):** `tabBarOuter` absolut transparan (`pointerEvents="box-none"`) terangkat `+12dp` di atas safe-area dengan penyesuaian `getFabBottom` & `paddingBottom` di keempat tab.
- **Bukti Verifikasi:** `cd mobile && npx tsc --noEmit` **PASS (0 error)**, `cd mobile && npm run test:unit` **PASS (`82/82` berkas uji lulus)**, `stability-scan.sh` **`PASS=6 WARN=1 FAIL=0`**, `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**, serta terverifikasi langsung di perangkat fisik `RMX3506` (`1.56.0 (91)` tanpa bump).

## Optimasi Kualitas Audio Voice Room (Meeting/Podcast), Isolasi FGS & Mode Suara Lembut (29 Des 2026 — di branch `dev`)

Menyelesaikan keluhan audio speaker Meeting & Podcast ("terlalu berisik, tidak soft, kurang smooth") pada arsitektur Hybrid Self-Hosted LiveKit (`mobile/` only, 0 perubahan backend/web, 0 dependensi baru). Arsip rencana: [`docs/plans/archived/29-12-2026-voice-audio-quality/HANDOVER.md`](plans/archived/29-12-2026-voice-audio-quality/HANDOVER.md).
- **Opus Preset & Headroom (`mobile/src/utils/{voiceAudioProfile,voiceIdleGuard}.ts`):** memisahkan preset Opus Meeting (`36 kbps`, `dtx: false`, `red: true`) dan Podcast (`56 kbps`, `dtx: false`, `red: true`), menambah headroom volume remote (`0.85`), serta profil capture `balanced` vs `soft` (mematikan AGC adaptif & `voiceIsolation` untuk menghilangkan *pumping*).
- **Dynamic AudioSession Listener ↔ Speaker (`mobile/src/services/voiceAudioSession.ts`):** pendengar (mic mati) menggunakan profil Media (`MODE_NORMAL`/`STREAM_MUSIC` di Android agar EQ lembut & TWS tetap A2DP Hi-Fi; `playback`/`spokenAudio` di iOS), sedangkan pembicara aktif berpindah aman via *promise mutex* ke `MODE_IN_COMMUNICATION` / `playAndRecord`/`voiceChat`, plus sinkronisasi `toggleSpeaker` ke `AudioSession.selectAudioOutput(...)`.
- **Isolasi Routing FGS Android (`mobile/plugins/android-call-service/{OngoingCallService,CallForegroundModule}.kt` & sync identik ke `mobile/android/.../call/`):** menambah `EXTRA_MANAGE_AUDIO_ROUTING` + `startCallServiceWithOptions` (default `true` untuk 1-on-1 call; `false` untuk Voice Room LiveKit) agar `OngoingCallService` tidak merebut `AudioFocus` atau mereset `MODE_NORMAL` saat mute.
- **Integrasi & UI (`mobile/src/context/VoiceRoomContext.tsx`, `mobile/src/screens/VoiceRoomScreen.tsx`, `mobile/src/i18n/locales/{id,en}/voice.ts`):** pill toggle **Suara Standar / Suara Lembut** berkontras WCAG AA untuk pembicara (`dockMode !== 'listener'`).
- **Bukti Verifikasi:** `cd mobile && npx tsc --noEmit` **PASS (0 error)**, `cd mobile && npm run test:unit` **PASS (`81/81` berkas uji lulus)**, `stability-scan.sh` **`PASS=6 WARN=1 FAIL=0`**, `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**.

## Perbaikan Force Close Android `connectAnimatedNodes` saat Join Meeting/Podcast (29 Des 2026 — di branch `dev`)

Menyelesaikan crash produksi Crashlytics `JSApplicationIllegalArgumentException: connectAnimatedNodes: Animated node with tag (child) [N] does not exist` di React Native 0.86 Fabric Android (terlaporkan pada perangkat Vivo di versi Play Store `1.55.0 (90)` saat peserta grup bergabung ke Meeting/Podcast):
- **Root Cause (`mobile/src/components/voice/VoiceParticipantTile.tsx`):** `transform: [{ scale: isSpeaking ? pulse : 1 }]` menukar `Animated.Value` (`useNativeDriver: true`) secara kondisional dengan angka primitif setiap kali `ActiveSpeakersChanged` mengubah `isSpeaking`, memicu race `dropAnimatedNode`/`connectAnimatedNodes` di `NativeAnimatedModule$ConcurrentOperationQueue`. Diperbaiki dengan mengikat `transform: [{ scale: pulse }]` secara permanen, mengganti ke `useNativeDriver: false`, dan membersihkan animasi via `stopAnimation` + reset `1`.
- **Preventive Hardening Pola Serupa (`mobile/src/`):** menstabilkan seluruh `.interpolate(...)` / `Animated.multiply(...)` dengan `useRef`/`useMemo` agar tidak membuat node native baru di tiap render pada `GroupHeaderFanMenu.tsx` (plus conditional mount `<Modal>` saat `open`), `MessageBubble.tsx`, `MainTabNavigator.tsx`, dan `CameraQRScannerModal.tsx`.
- **Regression Guard & Bukti Verifikasi:** menambah `mobile/scripts/test/animated-fabric-safety.test.js` (RED → GREEN); `cd mobile && npx tsc --noEmit` **PASS (0 error)**, `cd mobile && npm run test:unit` **PASS (79/79 berkas uji lulus)**.
- **Skill Permanen Anti-Force-Close (`.agents/skills/wuzz-chat-mobile-stability/`):** menambahkan `SKILL.md` (6 domain guardrail RN 0.86 Fabric, `Animated`, `FlatList`, `Modal`, FGS Android 14–16, LiveKit/WebRTC, & Crashlytics) beserta scanner read-only `scripts/stability-scan.sh` (**`PASS=6 WARN=1 FAIL=0`**).

## Redesain Mobile UI/UX *Tinted Glass & Soft Depth* Tahap 1–4 (29 Des 2026 — di branch `dev`)

Migrasi bertahap layar inti Mobile Android/iOS ke standar desain baru [`mobile/DESIGN.md`](../mobile/DESIGN.md) Bagian 10 (**Tinted Glass & Soft Depth** berbasis `#30AFFF`, dukungan penuh **Light & Dark Mode**, **0 dependensi native baru**, **0 perubahan backend/web**, **0 fitur hilang**). Arsip rencana: [`docs/plans/archived/29-12-2026-mobile-tinted-glass-redesign/HANDOVER.md`](plans/archived/29-12-2026-mobile-tinted-glass-redesign/HANDOVER.md).
- **Tema & Primitif UI (`mobile/src/theme/{colors,darkColors}.ts`, `mobile/scripts/test/theme-palettes.test.js`, `mobile/src/components/ui/{ProfileHeroBackdrop,BentoHighlightCard,ChatCanvasBackdrop,GroupedList}.tsx`, `DateSeparator.tsx`):**
  - Menambah 15 token simetris Kaca, *Azure Mesh Hero*, dan *Bento* (Amber/Violet/Azure) di `lightColors` & `darkColors` dengan verifikasi kontras WCAG AA (`>= 7:1` teks primer, `>= 4.5:1` teks sekunder, aksen bento, dan `textOnAccent` di atas `glassOverlayBtnBg` baik di atas hero maupun kanvas saat di-scroll).
  - Menambah `ProfileHeroBackdrop` `variant="azureMesh"`, `BentoHighlightCard` (Amber/Violet/Azure), dan `ChatCanvasBackdrop` (`React.memo`, pure `react-native-svg`, 0 `BlurView` di `FlatList`).
- **Ruang Chat Grup & DM (`ChatScreen.tsx`, `MessageBubble.tsx`, `ChatInputBar.tsx`, `VoiceBanner.tsx`, `VoiceCardBubble.tsx`, `GroupHeaderFanMenu.tsx`, `LiveBanner.tsx`):**
  - Kanvas berpola halus + floating frosted-glass header (**tetap di luar `KeyboardAvoidingView`**), floating glass composer, perbaikan Attachment Modal (`statusBarTranslucent` + *flush-bottom* KAV), gelembung grup organik + frosted reaction pills, serta penyeragaman `VoiceBanner`, `VoiceCardBubble`, `GroupHeaderFanMenu`, dan `LiveBanner`.
- **Profil & Info Grup (`AppNavigator.tsx`, `FollowProfileActions.tsx`, `UserProfileScreen.tsx`, `GroupInfoScreen.tsx`):**
  - *Azure Mesh Hero* yang ikut tergulung di dalam `<ScrollView>` + `topBar` melayang kontras tinggi (`>= 4.62:1` Light / `>= 14.78:1` Dark).
  - `UserProfileScreen`: perbaikan bug laten `navigation.navigate('Verification')` via `onOpenVerification`, Bento 2-kolom **Saldo Star** & **Paket PRO** *fail-soft* dengan refresh pada *pull-to-refresh* / kembali fokus (cooldown 15 dtk), serta Bio + chip horizontal Lokasi (`globe`) & Tautan (`link`).
  - `GroupInfoScreen`: **hapus duplikasi tile `Media` di baris *Quick Action* atas** (maks 4 tile lega: `Forum`, `Bagikan`, `Tambah`, `Memori`), Bento **Grup Berbayar** & **Permohonan** + baris Pengaturan & Tautan Undangan, segmented glass tab bar, dan `errorBanner` kaca kontras tinggi.
- **Bukti Verifikasi:** `cd mobile && npx tsc --noEmit && npm run test:unit` **PASS (0 error, 78/78 berkas uji lulus)**, `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**.

## Backlog Baru (Sticker, AI Bot Grup, Redesain UI) & Standar Desain *Tinted Glass & Soft Depth* (29 Des 2026 — di branch `dev`)

Pencatatan 3 item backlog baru dan penetapan standar desain resmi generasi berikutnya untuk migrasi UI/UX WuzzChat secara bertahap:
- **Backlog Fitur (`docs/plans/backlog/`):**
  - [`STICKERS_FREE_PREMIUM.md`](plans/backlog/STICKERS_FREE_PREMIUM.md) — rencana fitur Sticker Chat (Gratis & Premium).
  - [`GROUP_AI_BOT.md`](plans/backlog/GROUP_AI_BOT.md) — rencana AI Bot di dalam grup (kuis, teka-teki, chat otomatis berkala sesuai instruksi).
  - [`UI_UX_REDESIGN.md`](plans/backlog/UI_UX_REDESIGN.md) & [`README.md`](plans/backlog/README.md) — peta jalan migrasi bertahap redesain UI/UX WuzzChat.
- **Standar Desain Resmi (`mobile/DESIGN.md` Bagian 10):**
  - Menetapkan gaya **Tinted Glass & Soft Depth** berbasis `#30AFFF` (*Wuzz Azure*) + `#1677FF` (*Deep Cobalt*), `#f59e0b` (*Warm Star Amber*), `#7c3aed` (*Royal Violet*), dan `#10b981` (*Emerald*) dengan dukungan penuh **Light & Dark Mode** (`useTheme()` / `ColorTokens`, kontras >= 4.5:1) sebagai acuan desain ke depan.
  - Aturan UX Info Grup: hapus duplikasi tile `Media` di baris *Quick Action* atas (4 tile lega: `Forum`, `Bagikan`, `Tambah`, `Memori`) karena tab `Media` sudah sejajar di bilah tab bawah.
  - 5 mockup referensi lokal lengkap disimpan di `mockup/redesign-wuzzchat-{chat-group,chat-dm,group-info,profile-self,profile-visitor}-opt.jpg` (tidak di-track Git sesuai `.git/info/exclude`).

## Penegakan 1 User Maksimal 1 Obrolan Suara Aktif (29 Des 2026 — di branch `dev`)

Mencegah 1 akun membuka/terhubung ke >1 obrolan suara aktif lintas grup secara bersamaan (mengatasi risiko audio/mikrofon background saat transisi live→standby, zombie host state, dan pengakalan kuota harian Free):
- **Backend (`backend/internal/{store/sql.go,store/voice_store.go,voice/service.go,api/voice_handler.go,voice/service_test.go}`):**
  - Menambah index `idx_voice_participants_user_conn(user_id, is_connected)` serta error `ErrVoiceUserBusy` (HTTP `409 Conflict` / `voice_user_busy`).
  - Memvalidasi di transaksi `CreateRoom` dan di `JoinRoom` (`!alreadyConnected`) bahwa user tidak sedang `is_connected = TRUE` di room aktif grup lain, sambil tetap mengizinkan *re-join* pada room yang sama.
  - Menambah `TestVoiceService_SingleActiveRoomPerUser` (7 skenario).
- **Mobile (`mobile/src/context/VoiceRoomContext.tsx`, `mobile/src/screens/ChatScreen.tsx`):**
  - Menambah dialog konfirmasi *"Pindah Obrolan Suara?"* dan memanggil `await leaveVoiceRoom()` bersih (LiveKit + `AudioSession` + Foreground Service + server `leaveRoom`) sebelum `startVoiceRoom` atau `joinVoiceRoom` ke room baru.
- **Bukti Verifikasi:** `cd backend && go vet ./... && go test -v ./internal/voice -run TestVoiceService_SingleActiveRoomPerUser && go test ./...` **PASS 100%**, `cd mobile && npx tsc --noEmit && npm run test:unit` **PASS (78/78 berkas uji)**.

## Default Izin Mulai Obrolan Suara Admin & Member Dinamis dari Dashboard Admin (29 Des 2026 — di branch `dev`)

Perbaikan ketidaksinkronan default izin `start_voice_room` untuk Admin grup baru (sebelumnya `false` di `DefaultAdminPermissions` sementara Member `true`) sekaligus penambahan sakelar dinamis di Dashboard Admin `/admin/voice`:
- **Backend (`backend/internal/store/{voice_store.go,group_permissions.go,group_permissions_test.go}`):**
  - Menambahkan `voice_default_member_start_voice_room` dan `voice_default_admin_start_voice_room` (default `true`) ke `VoiceSettings` & `voice_room_settings`.
  - Mengubah `DefaultAdminPermissions().StartVoiceRoom` menjadi `true` dan memperbarui `GroupPermissionStore.Get` agar membaca sakelar dinamis `voice_room_settings` untuk grup baru tanpa menimpa grup yang sudah memiliki pengaturan eksplisit.
- **Web Admin (`frontend/app/admin/voice/page.tsx`, `frontend/lib/adminVoice.ts`, `frontend/scripts/test/admin-voice.cjs`):**
  - Menambahkan 2 kartu sakelar *Default Grup Baru: Member / Admin Mulai Obrolan Suara* di Bagian 1 `/admin/voice`.
- **Mobile (`mobile/src/utils/groupModeration.ts`, `mobile/src/api/voice.ts`):**
  - Menambahkan `start_voice_room: true` di `DEFAULT_ADMIN_PERMISSIONS` dan tipe opsional kedua sakelar baru pada `VoicePublicConfig`.
- **Bukti Verifikasi:** `cd backend && go test -v ./internal/store -run TestGroupPermissions && go test ./...` **PASS**, `cd frontend && node scripts/test/admin-voice.cjs && npm run build` **PASS**, `cd mobile && npx tsc --noEmit && npm run test:unit` **PASS (78/78 berkas uji)**.

## Voice Room V2 (Hybrid Self-Host LiveKit, Standby/Anti-Zombie, Free 1h vs PRO 24h) & Paket PRO Dual-Payment (29 Des 2026 — di branch `dev`, lulus audit 12 temuan + guard APK lama, belum deploy VPS/Vercel)

Transformasi Obrolan Suara grup ke arsitektur **Hybrid LiveKit** (Voice Room siap Self-Host di VPS Jakarta via `VOICE_LIVEKIT_*`, Live Video tetap di LiveKit Cloud), mekanisme hemat **Standby Mode + Anti-Zombie + Opus Speech DTX**, kuota terikat akun pembuat (**Free 60 menit/hari WIB vs PRO 24 jam**), izin bawaan anggota memulai Meeting & Podcast gratis, serta pembelian mandiri **Paket PRO 30 hari (300 Star / Rp 30.000, SKU Play `star_pro_30d`)** dengan upgrade sesi aktif tanpa putus. Arsip rencana: [`docs/plans/archived/29-12-2026-voice-v2-pro-plan/HANDOVER.md`](plans/archived/29-12-2026-voice-v2-pro-plan/HANDOVER.md).
- **Backend (`backend/internal/{voice,store,api,ws,playbilling,app,shared/config}`, `backend/ops/livekit-voice/`):**
  - Split `VOICE_LIVEKIT_URL/API_KEY/API_SECRET` + webhook terpisah `POST /api/webhooks/livekit-voice` + template VPS hardened (`v1.8.4`, `127.0.0.1:7880`, `1 vCPU / 512 MiB`, `cap_drop: ALL`, log rotation, `turn.enabled: false`).
  - `MemberPermissions.StartVoiceRoom = true` (default ON untuk Meeting & Podcast gratis tanpa `ALTER TABLE`; Live Streaming & sesi berbayar Star tetap khusus Owner/Admin); kuota terikat `host_user_id` (Free 60m/hari WIB + sakelar admin batas Free per grup default OFF; PRO 24 jam persistent 0–1 orang; Meeting 8/25, Podcast 15/50 & speaker 3/8); 2 index aditif `idx_voice_rooms_{host,group}_started`.
  - Standby Mode (`SetMediaLive` atomic CAS, unicast `hub.NotifyUser` `voice_media_wake`, `voice_media_sleep` sebelum `DeleteRoom`, `room_finished` aman bagi Standby/PRO), Anti-Zombie server-side force-sleep (75 dtk pasca-warning + map pruning), serta backward-compatibility `supports_standby` untuk APK existing `<= 1.55.0`.
  - Paket PRO Commerce (`pro_plan_settings`, `pro_purchases`, `GET /api/me/pro/offer`, `POST /api/me/pro/purchase`, `/api/admin/pro/*`, cek `star_debts == 0`, stacking `+30d`, upgrade live mid-session `voice_room_upgraded_pro`, pencabutan atomik di `VoidPlayPurchaseDetailed` + `EndActiveProRoomsForHost` + push notif).
- **Web Admin (`frontend/app/admin/{voice,plans}/page.tsx`, `voice/voice.css`, `admin.css`, `lib/{adminVoice,adminPlans,admin-api}.ts`, `scripts/test/admin-voice.cjs`):**
  - Pengaturan Voice V2 lengkap + status provider Hybrid di `/admin/voice`, pengaturan harga/SKU Paket PRO & tabel audit pembelian di `/admin/plans`, serta penambahan kelas utilitas `.adm-*` yang hilang di `admin.css`.
  - **Polish UX `/admin/voice` (29 Des 2026):** perbaikan auto-sync field legacy `voice_max_total_duration_minutes` saat menyimpan durasi PRO `1440`, desain ulang perbandingan berdampingan **Free vs PRO**, strip ringkasan live + tombol preset 1-klik **Isi Rekomendasi V2 (1j / 24j)**, konversi satuan jam/menit otomatis, chip pilih cepat durasi, panel lipat Pengaturan Lanjutan, dan sticky save bar dengan indikator perubahan belum disimpan.
- **Mobile (`mobile/src/{api/pro.ts,api/voice.ts,components/pro/ProPlanModal.tsx,components/voice/*,context/VoiceRoomContext.tsx,screens/{ChatScreen,GroupSettingsScreen,SettingsScreen,VoiceRoomScreen}.tsx,utils/voiceIdleGuard.ts}`):**
  - Standby/Wake/Sleep LiveKit + auto-recovery saat missed WS/`AppState` active + anti-kick pada race `RoomEvent.Disconnected`, Opus speech (`24 kbps`, `dtx`, `red`), FGS mic guard, Anti-Zombie modal 60 dtk, switch *"Mulai Obrolan Suara"* di Pengaturan Grup, banner 5 menit Upgrade PRO, dan `ProPlanModal` dual-payment (Star + Google Play `star_pro_30d`, tangani `pending`, sibling modal tanpa nested `<Modal>`, kontras WCAG AA).
- **Bukti Verifikasi:** Backend `go vet && go test -count=1 ./...` **PASS 100%** (termasuk regression test `room_finished`, `participant_left` saat Standby Sleep, Anti-Zombie server force-sleep, `star_debts`, dan kompatibilitas silang APK Lama ↔ Baru), Frontend `admin-voice.cjs && tsc && next build` **PASS (33/33 rute)**, Mobile `tsc --noEmit && test:unit` **PASS (78/78 berkas uji)**, `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**. **Terbukti live di VPS Jakarta (`wss://rtc.wuzzhub.id`, 0.73% CPU / 52.5 MiB RAM saat 2 HP aktif) & perangkat fisik `RMX3506` (29 Des 2026).**

## Tab Pengumuman Resmi WuzzChat (`Resmi`) & Web Admin CMS (`/admin/announcements`) (28 Des 2026 — di branch `dev`, lulus audit & tes penuh, belum deploy VPS/Vercel)

Pemisahan linimasa Feed menjadi **3 tab** (`Terbaru`, `Jelajah`, `Resmi`) dengan pengelolaan penuh dari Web Admin Dashboard, persona brand `"WuzzChat Official"`, dukungan teks kaya ringan + 4 preset template, serta media dinamis (**Gambar / Upload MP4 R2 / Embed YouTube inline Android**). Arsip rencana: [`docs/plans/archived/28-12-2026-official-feed-announcements/HANDOVER.md`](plans/archived/28-12-2026-official-feed-announcements/HANDOVER.md); referensi mockup: `mockup/feed-resmi-*.png`.
- **Backend (`backend/internal/feed/`, `api/`, `push/`, `store/`, `app/`):**
  - Zero `ALTER TABLE` (`feed_posts.metadata <= 16 KB` + index aditif `idx_feed_posts_tenant_type_created` & `idx_feed_posts_tenant_type_latest`); pemisahan `tab=latest|explore` (`post_type != 'announcement'`) vs `tab=official` (`post_type = 'announcement'`) + sentinel cursor `"unpinned"` & `latest_official_at` di halaman 1 (0 ekstra request).
  - `MaskOfficialAuthor` menyamarkan identitas publik menjadi `"WuzzChat Official"` (`@wuzzchat`, `wuzz_official`) dan membersihkan field audit internal (`edited_by`, `edited_by_username`, `push_sent_at`) dari payload publik; RBAC ketat `wuzz_admin` (blokir `wuzz_moderator` hapus `announcement` & `DeleteOfficialPost` menolak post reguler `404`), `comments_enabled` ditegakkan server-side (`403`), validasi CTA `https://`, YouTube 11-char ID, & `VerifyFeedVideo` magic bytes MP4/MOV/WebM.
  - REST Admin `/api/admin/announcements*` (GET cursor, POST, PATCH/PUT + release media lama, POST `/pin`, DELETE) serta `BroadcastOfficialAnnouncement` dengan keyset cursor (`ListPushSubscriberUserIDsAfter`, batch 200 × 16 worker, wajib `s.allowedRecipients`, `ClaimOfficialPushSend` anti-TOCTOU 1x/post, rate limit 5x/jam).
- **Web Admin (`frontend/app/admin/announcements/`, `frontend/lib/{adminAnnouncements,officialMarkdown}.ts`, `AdminShell.tsx`):**
  - Halaman sidebar baru `Pengumuman Resmi` (`adminOnly: true`) berisi Editor 4 preset template (*Release*, *Event*, *Maintenance*, *Bebas*), toolbar Markdown ringan (0 raw HTML), direct-to-R2 upload gambar & video MP4 + auto-thumbnail `<canvas>` (lolos batas 4.5 MB Vercel & sinkron `/api/config`), Embed YouTube, CTA, toggle Pin/Komentar/Push FCM, Live Preview real-time, serta daftar terpaginasi (*Muat Lebih Banyak*) dengan Edit/Pin/Hapus & audit internal.
- **Mobile Android (`mobile/src/components/feed/`, `utils/officialAnnouncement.ts`, `FeedContext.tsx`, `FeedScreen.tsx`, `PostCommentsModal.tsx`, `PostReaderScreen.tsx`, `SharedPostCard.tsx`, `sqliteStorage.ts`, `notificationTarget.ts`, `App.tsx`, i18n ID/EN):**
  - 3 tab (`Terbaru`, `Jelajah`, `Resmi` + titik unread lokal via `sqliteStorage.ts` `local_meta`), guard anti-race ganti tab & batas 150 post di memori, `OfficialPostCard` non-clickable author header + CTA `safeOpenUrl`, `RichAnnouncementText` AST murni, `OfficialMediaPlayer` (lazy thumbnail facade MP4 `expo-video` & hardened YouTube `react-native-webview` incognito + `originWhitelist` + `Referer`/`origin` + zero `onMessage` bridge), auto-pause via `onViewableItemsChanged`, dan routing tap notifikasi `feed_official`.
- **Bukti Verifikasi (Pasca-Audit 9 Temuan):** `cd backend && go vet ./... && go test -count=1 ./...` **PASS 100%**, `cd frontend && node scripts/test/admin-announcements.cjs && npx tsc --noEmit && npm run build` **PASS (33/33 rute)**, `cd mobile && npx tsc --noEmit && npm run test:unit` **PASS (77/77 berkas uji)**, `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**.
- **Hotfix Pasca-Uji Produksi & Perangkat (`RMX3506` & Vercel Admin, 28 Des 2026):**
  - **Web Admin (`/admin/announcements`):** mengganti seluruh kelas Tailwind yang tidak aktif di `/admin` menjadi sistem desain `admin.css` (`.adm-*` + `announcements.css` bertoken `--adm-*`), lulus `admin-announcements.cjs`, `tsc --noEmit`, dan `npm run build` (33/33 rute).
  - **Mobile (`VoiceRoomContext.tsx`):** membersihkan `activeByGroup[rm.group_id]` secara optimistik (`0ms`) saat `endVoiceRoom` agar ring & status aktif grup di daftar chat langsung hilang tanpa menunggu respons API; `tsc --noEmit` & `77/77` unit test PASS.

## Polish UI/UX Group Voice Room (Meeting & Podcast), Fix FCM Push & Host `Unmute All` (28 Des 2026 — di branch `dev`, belum deploy VPS)

Perbaikan UI/UX lintas daftar chat & mini bar global, perbaikan bug notifikasi FCM, serta penambahan fitur `Unmute All` Host untuk **Meeting & Podcast** (arsip: [`docs/plans/archived/28-12-2026-voice-room-ux-fcm-unmute/HANDOVER.md`](plans/archived/28-12-2026-voice-room-ux-fcm-unmute/HANDOVER.md)):
- **Backend (`push.go`, `wire.go`, `voice_store.go`, `moderation.go`, `voice_handler.go`):**
  - **Fix FCM & Web Push `voice_room_card`:** menambah `SetGroupTitleResolver` (wired ke `groupStore.GetGroupSummary`) sehingga judul notifikasi menampilkan nama grup (bukan `"Sistem"`), body terformat `"🎙️ Meeting dimulai: <judul>"` / `"🎧 Podcast dimulai: <judul>"` (bukan `"📎 Mengirim lampiran"`), serta *backward-compatible* untuk APK lama (`event_type: "voice_room_started"`, `voice_mode`, `media_type: ""`).
  - **Host `Unmute All`:** menambah `POST /api/voice-rooms/{id}/unmute-all` (`UnmuteAllParticipants` & `Service.UnmuteAll`, tanpa perubahan skema SQL) yang melepas `is_muted_by_host` dan memulihkan izin `canPublish` LiveKit sesuai mode (Meeting: semua speaker non-host; Podcast: hanya speaker berizin).
- **Mobile (`GlobalVoiceMiniBar.tsx`, `App.tsx`, `ChatListItem.tsx`, `RecentChatsScreen.tsx`, `VoiceRoomScreen.tsx`, `VoiceRoomContext.tsx`, `api/voice.ts`, `notificationBackgroundTask.ts`, `voiceSession.ts`, i18n ID/EN):**
  - **Anti Double Safe-Area Gap:** `GlobalVoiceMiniBarLayout` memakai `SafeAreaInsetsContext.Provider` (`top: 0` saat mini bar aktif) sehingga celah kosong gelap di bawah mini bar hilang sepenuhnya; teks memakai i18n (`joined`/`bergabung`, `left`/`tersisa`), ikon mode, dan chevron tap-to-return.
  - **Chat List Gaya WhatsApp:** menghapus pill `AUDIO`, mengunci `flexShrink: 0` pada tag `Group`, menampilkan baris status aksen (`Meeting · N joined` emerald / `Podcast · N joined` ungu) + ring avatar sesuai mode saat aktif, dan menghilangkan prefix `System:` pada preview kartu arsip.
  - **Host `Unmute All` & Meeting Queue Banner:** tombol dock Host otomatis beralih `Mute All` ⇄ `Unmute All` (privasi peserta terjaga: mic kembali aktif tanpa *hot-mic* otomatis), serta menampilkan banner antrean raise hand di mode Meeting saat `raisedCount > 0`.
  - **Defense-in-Depth FCM:** `notificationBackgroundTask.ts` menangani `voice_room_card` / `voice_room_started` secara eksplisit.
- **Bukti Verifikasi:** `cd backend && go test ./...` **PASS 100%** (termasuk `voice_push_test.go` & `TestVoiceService_MuteAllAndUnmuteAll_Meeting`), `cd mobile && npx tsc --noEmit` **0 error**, `cd mobile && npm run test:unit` **76/76 berkas uji lulus**.

## Obrolan Suara di Dalam Grup (*Group Voice Room* V1) & Rilis Produksi `1.55.0 (90)` — Backend, Web Admin & Mobile Android (27 Des 2026 — LIVE di VPS `d1333e5`, Vercel & Google Play Production)

Implementasi fitur **Obrolan Suara di Dalam Grup (*audio-only*, mode terpisah Meeting gaya Zoom & Podcast dengan Angkat Tangan)** lintas Backend Go, Web Admin `/admin/voice`, dan Mobile Android tanpa dependensi native atau izin Play Console baru (arsip: [`docs/plans/archived/27-12-2026-group-voice-room/HANDOVER.md`](plans/archived/27-12-2026-group-voice-room/HANDOVER.md)):
- **Backend (`backend/`):** modul terpisah `internal/voice/` (`types.go`, `service.go`, `moderation.go`), 5 tabel aditif SQLite/PostgreSQL (`voice_room_settings`, `voice_rooms` + `idx_voice_rooms_one_active_per_group`, `voice_room_participants`, `voice_room_tickets`, `voice_room_extensions`), ekstensi audio-only `LiveKitProvider` (`canPublishSources: ["microphone"]` JWT & `"MICROPHONE"` uppercase Twirp), `AdminPermissions.StartVoiceRoom`, mutual exclusion 2 arah (`live_sessions` ↔ `voice_rooms`) + guard `pending_deletion`/hapus/transfer grup, transaksi Star atomik (`voice_ticket` ke `creator_id` & `voice_duration_extend` 100% platform/0 `creator_earnings` dengan hard cap + idempotency + anti-debt + anti-kicked), kuota Free vs Pro dari `user_entitlements`, `VoiceLifecycleWorker`, routing webhook `voice_` pada `/api/webhooks/livekit`, serta *In-Chat Voice Card* (`media_type='voice_room_card'`, `file_name <= 220` byte, `SkipPersist: true`, auto-arsip saat berakhir). Mode terkunci sejak sesi dimulai (**DEC-V13**, tanpa live switch).
- **Hotfix Pasca-Uji Perangkat (`d1333e5`, 27 Des 2026):**
  - **Backend (`voice_store.go`, `moderation.go`, `service_test.go`):** memperbaiki bug *auto-close* 120 detik saat Host aktif bicara akibat LiveKit Cloud mengosongkan `room.numParticipants` (`0`) di webhook `participant_joined` — kini `MarkParticipantConnected` menandai peserta terhubung (`is_connected=TRUE`), menghitung ulang jumlah peserta minimal `>= 1`, dan membersihkan `empty_since=NULL`, serta `participant_left` hanya memakai `ev.NumParticipants > 0` (dikunci tes regresi `TestVoiceService_WebhookParticipantJoinedZeroNumParticipantsDoesNotAutoClose`).
  - **Mobile (`VoiceRoomScreen.tsx`, `GlobalVoiceMiniBar.tsx`, `VoiceParticipantTile.tsx`):** menyeragamkan tombol bottom dock menjadi kolom vertikal dengan `numberOfLines={1} adjustsFontSizeToFit` (memperbaiki pemotongan label `Mikrofon` di dock Host Podcast 5 tombol), menyelaraskan ikon `mute`/`mic`, dan menampilkan foto profil asli peserta via komponen `<Avatar />`.
- **Web Admin (`frontend/`):** halaman sidebar terpisah `/admin/voice` (`frontend/app/admin/voice/page.tsx`, `frontend/lib/adminVoice.ts`, `AdminShell.tsx`) untuk sakelar *fail-closed*, kuota durasi & peserta Free/Pro, tarif +durasi Star, grace period ruang kosong, serta monitoring & *force-end* sesi aktif (**live di Vercel**).
- **Mobile Android (`mobile/`):** `api/voice.ts`, pure utils `utils/voiceSession.ts` & `utils/activeMediaLock.ts`, guardrail izin Android 11–16+ `services/voiceMediaPermissions.ts` (0 kamera, preflight wajib Host sebelum buat sesi, *graceful listen-only* tanpa crash FGS `SecurityException` Android 14+, `Linking.openSettings()`, `AppState` mid-session revocation), `VoiceRoomContext.tsx`, **Menu Kipas 3 Ikon (`Live`, `Meeting`, `Podcast`)** di header grup (`GroupHeaderFanMenu.tsx`, ikon `broadcast` & `headphones`), `VoiceBanner.tsx`, `VoiceCardBubble.tsx`, flush-bottom `CreateVoiceRoomModal.tsx` (mode terkunci dari Menu Kipas) & `VoiceTicketSheet.tsx`, layar Dark Studio `VoiceRoomScreen.tsx` + `VoiceParticipantTile.tsx` + `VoiceRaiseHandSheet.tsx`, **Global Top Push-Down Mini-Bar** (`GlobalVoiceMiniBar.tsx`) lintas seluruh layar untuk Host & Peserta, badge `AUDIO` di `RecentChatsScreen.tsx`/`ChatListItem.tsx`, sakelar `start_voice_room` di `GroupSettingsScreen.tsx`, serta i18n ID/EN.
- **Audit & Bukti Verifikasi (*tes otomatis lulus 100%*):** seluruh 11 temuan audit pass #1 + 5 edge case pass #2 + hotfix QA telah dikunci tes regresi; `cd backend && go vet ./... && go test -count=1 ./...` **PASS 100%**, `cd frontend && node scripts/test/admin-voice.cjs && npx tsc --noEmit && npm run build` **PASS (32/32 rute)**, `cd mobile && npx tsc --noEmit && npm run test:unit` **PASS (76/76 berkas uji)**, `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**.
- **Status Produksi (27 Des 2026 — TERBUKTI LIVE):** backend VPS live di `d1333e5` (`wuzz-backend` `healthy`, `GET /health 200`); AAB **`1.55.0 (90)`** (membawa Obrolan Suara Grup V1, Foto Grup, dan Animasi Gelembung Chat) **LIVE di Google Play Production** disertai poster baru `04-obrolan-suara.png` / `04-group-voice.png` (`1080×1920`); env VPS dikunci ke `MIN_MOBILE_BUILD=90`, `LATEST_MOBILE_BUILD=90`, `LATEST_MOBILE_VERSION=1.55.0` (terverifikasi probe Android build `89` → `426 APP_UPDATE_REQUIRED`, build `90` → `200`).

## Polish UI/UX Gelembung Chat di Android + Rencana Backlog Obrolan Suara Grup (27 Des 2026 — terbukti di HP fisik `RMX3506`)

Implementasi perbaikan kehalusan animasi keluarnya gelembung chat khusus **Mobile Android** (`mobile/`, 0 perubahan backend/web/dependensi native — arsip: [`docs/plans/archived/27-12-2026-chat-bubble-animation/HANDOVER.md`](plans/archived/27-12-2026-chat-bubble-animation/HANDOVER.md)):
- **Stable Key Anti-Kedip (`client_key`):** menambahkan `client_key?: string` non-persisten di `mobile/src/api/types.ts` serta helper murni `getStableMessageKey` & `resolveReconciledClientKey` di `mobile/src/utils/chatBubbleAnimation.ts`; dipertahankan pada seluruh jalur `mergeOptimisticWithServer`, `applyAckToMessages`, `applyReceiptToMessages`, dan `MessageContext.reconcileHistory` agar `MessageBubble` tidak unmount/remount saat `id` optimistik berganti `server_id`.
- **Animasi Native Driver & Aksesibilitas:** entrance `Animated.View` terluar (`translateY: 18→0`, `scale: 0.94→1`, `opacity: 0→1`, `useNativeDriver: true`, terpisah dari `panX` *swipe-to-reply*) di `MessageBubble.tsx`, tracker pesan baru berbatas FIFO (`maxEntries=120`) dengan lazy-init di `ChatScreen.tsx` (hanya untuk pesan terkirim & pesan masuk real-time di dasar chat; 0 re-animasi saat buka riwayat/scroll), singleton `useReduceMotion.ts` (1 listener global `AccessibilityInfo`), `MessageStatusIcon.tsx` (micro-pop 160ms saat status berubah), serta *press feedback* & reveal tombol kirim di `ChatInputBar.tsx` (dengan `sendCombinedScale` termemoisasi & auto-reset saat `!isSendActive`).
- **Bukti Verifikasi & Perangkat (`RMX3506`, APK QA `1.54.0 (89)`):** `npx tsc --noEmit` 0 error, `npm run test:unit` **74/74 lulus** (termasuk `chat-bubble-animation.test.js` 6/6, `optimistic-merge.test.js` 5/5, `message-status.test.js` 7/7), `security-scan.sh` `PASS=10 WARN=1 FAIL=0`; uji langsung di grup `Test Share Group` (kirim 2 pesan beruntun, scroll cepat naik-turun, *swipe-to-reply* + kirim balasan, balas lintas HP APK lama) **0 error / 0 warning native driver** di `logcat`.
- **Backlog Baru:** menyepakati & mencatat spesifikasi awal **Obrolan Suara Grup (*Audio-Only Voice Room*, gaya Zoom/Podcast)** di [`docs/plans/backlog/GROUP_VOICE_ROOM.md`](plans/backlog/GROUP_VOICE_ROOM.md) (belum dieksekusi).

## Ganti & Hapus Foto Grup di Android — Backend & Mobile (27 Des 2026 — terbukti live di VPS `2994ec0` & HP fisik `RMX3506`)

Implementasi fitur ganti, lihat, dan hapus foto grup pada `main` (`2994ec0`, **terbukti live di VPS & HP fisik `RMX3506`** — arsip: [`docs/plans/archived/27-12-2026-group-avatar-android/HANDOVER.md`](plans/archived/27-12-2026-group-avatar-android/HANDOVER.md)):
- **Backend (`backend/`):** gerbang `purpose=avatar` (gambar statis maks 5 MB + `avatarImageMIMEs` + magic bytes), `GetTicketOwner` + `R2GroupAvatarVerifier` (tolak URL non-R2, query/fragment/double-slash bypass, cross-user/tenant, dan payload samaran), `UpdateGroupInfoEx` (`remove_avatar: true` + mode avatar-only tanpa memutus kompatibilitas APK lama `avatar_url: ""`), penegakan `edit_info` RBAC & `grp_`-only, pelepasan `MediaReleaser`, `MaxBytesReader` 256 KB + rate limit `PATCH /api/groups/{id}`, serta event WS `group_info_updated`.
- **Mobile (`mobile/`):** `uploadGroupAvatarImage` (`profile: 'avatar'` 640×640 + cleanup temp), `GroupAvatarPickerSheet` flush-bottom (`inlineOverlay` anti nested-Modal), *deferred upload* di `NewGroupScreen` & `EditGroupInfoModal`, Hero Avatar interaktif + `MediaViewerModal` di `GroupInfoScreen`, sakelar UI *Izinkan Admin Ubah Info & Foto Grup* (`edit_info`) di `GroupSettingsScreen.tsx`, perbaikan *ghost avatar* di `ChatScreen`, serta patch real-time in-memory `group_info_updated` di `ChatScreen` & `ConversationContext` + i18n ID/EN.
- **Bukti Perangkat (`RMX3506`, APK QA `1.54.0 (89)`):** uji 2 profil Android (`User 0` Pembuat & `User 10` Member/Admin) pada grup `Tes PP Grup` — buat grup berfoto, ganti/lihat/hapus foto, anti *ghost-avatar* di Info Grup/Header Chat/Daftar Chat, Member Biasa hanya bisa lihat foto fullscreen, Admin (`edit_info=true`) dapat ubah/hapus foto + lokalisasi pesan sistem ID/EN, dan mematikan sakelar `edit_info` dari `GroupSettingsScreen` langsung menyembunyikan tombol Edit & badge kamera pada Admin `@mastwofficial`, 0 error `logcat`.
- **Dokumentasi:** sinkronisasi `docs/openapi.yaml` & `backend/internal/api/openapi.yaml` (identik), `docs/domains/GROUP_FORUM.md`, `docs/domains/MEDIA_LIFECYCLE.md`, `docs/BACKEND_API.md`, `docs/progress/{BACKEND,MOBILE}.md`, `docs/plans/backlog/README.md`, dan `PROMPT.md`.

## Sistem Verifikasi Akun (`is_verified`) — Backend, Web Admin & Mobile (26–27 Des 2026)

Implementasi penuh fitur Verifikasi Akun (`is_verified`) pada rilis `a8d46c0` + perbaikan performa Web Admin `6c60453` (**terbukti live di VPS, Vercel, Play Console, dan HP fisik `RMX3506`**; menunggu build & publish AAB rilis baru `1.54.0 (89)` oleh pengguna). Arsip rencana: [`docs/plans/archived/26-12-2026-account-verification/HANDOVER.md`](plans/archived/26-12-2026-account-verification/HANDOVER.md).
- **Backend (`backend/`):** 5 tabel baru (`verification_settings`, `account_verifications`, `verification_applications`, `verification_reviewers`, `verification_audit_logs`), integrasi Star Escrow (`item_type = 'verified_badge'`), SKU Play khusus via `PlayProductStarsWithExtras`, anti-fraud `VoidPlayPurchaseDetailed` Lapis 1 & 4, Profile Lock Opsi A di `UpdateProfile`, `VerificationWorker` (kedaluwarsa lencana/escrow + pengingat H-3), endpoint `/api/me/verification*`, `/api/admin/verifications/*` (delegasi peninjau DB-backed + bypass manual step-up bcrypt & rate limit 10/15m), cache `/api/config` 30 dtk, serta sinkronisasi `openapi.yaml` & `BACKEND_API.md`.
- **Web Admin (`frontend/`):** `adminVerifications.ts`, dukungan akses delegasi non-staff terisolasi di `AdminShell.tsx`, dan halaman `/admin/verifications` dengan 4 tab modular (`QueueTab`, `ActiveTab` + pratinjau bypass 2-langkah, `AuditTab`, `SettingsTab`). Perbaikan pasca-uji produksi Tahap 1 (`6c60453`): debounce pencarian 350ms + `AbortController` di 3 tab dan penghapusan double-fetch `/access` & `/applications`.
- **Mobile (`mobile/`):** `api/verification.ts`, `utils/verificationUi.ts`, i18n ID & EN (`locales/{id,en}/verification.ts`), `VerificationScreen.tsx` (Telegram Modern `ProfileHeroBackdrop`, 6 state), `VerificationApplyModal.tsx` (Form A layar penuh ramah keyboard + 2-path Star/Play SKU), pintu masuk dinamis dengan pengaman escrow di `SettingsScreen.tsx` & `UserProfileScreen.tsx`, serta dialog *Profile Lock* di `EditProfileModal.tsx`.
- **Google Play Console & VPS Env (27 Des 2026):** Produk one-time product **`star_verified_30d`** (opsi beli `buy`, `Digital app sales` / `Digital content`, Age `13+`, Multi-quantity OFF, ID & EN) **Active** di 4 negara (IDR `50,000` / MYR `11.99` / SGD `3.98` / THB `99.00`); harga final ditetapkan **500 Star / 30 hari**. AAB **`1.54.0 (89)`** sudah dibangun & dikirim menunggu persetujuan Play Console; env VPS dinaikkan ke `LATEST_MOBILE_VERSION=1.54.0` & `LATEST_MOBILE_BUILD=89` (`MIN_MOBILE_BUILD=88`, `GET /health` 200).
- **Bukti Produksi & Tes Otomatis:** Auto-migration PostgreSQL/Supabase 0 error; uji live Tahap 1 & Tahap 2 di VPS + `RMX3506` (`lookup` & `manual` grant `@mywuzzpay` 200, `revoke` `@mollana` 200, `apply` escrow 200, delegasi `@mhdarifsetiawan` & penolakan *self-review* `403`, approve `wuzz_admin` 200 + FCM push terkirim, perpanjangan instan `30 → 60 hari` 200, Profile Lock `PUT /api/auth/profile` + *re-review* approve 200 dengan sisa 60 hari tetap utuh, `logcat` 0 crash/error); `security-scan.sh` (`PASS=10 WARN=1 FAIL=0`); `go vet`/`go build`/`go test -count=1 ./...` 100% PASS; `frontend` `npm run build` + `admin-verifications.cjs` PASS; `mobile` `npx tsc --noEmit` + `run-all.js` (72/72 suite PASS).

## Perbaikan grup yatim, audit Dashboard Admin, transfer kepemilikan & hapus grup (26 Des 2026)

Rilis **`49fa754`** (`e58838a` + hotfix urutan migrasi `2c638a9` + optimasi 1 query CTE `49fa754`) **terbukti live di VPS produksi & dashboard Vercel**; rencana diarsipkan ke `docs/plans/archived/26-12-2026-group-ownership-and-orphan-audit/`:
- **Fix bug grup yatim:** `SQLGroupStore.RemoveGroupMember` kini transaksional
  dengan kunci baris `conversations` (`FOR UPDATE` di Postgres), tanpa mengabaikan
  error query, dan menolak *self-leave* `creator` pada grup induk (`grp_`) dengan
  `409 creator_must_transfer` / `creator_must_delete` (forum `sub_` tetap boleh
  ditinggalkan pembuatnya).
- **Audit grup yatim read-only di Dashboard Admin:** endpoint `GET /api/admin/orphan-groups`
  (transaksi `READ ONLY`, 1 query CTE statis terindeks, 0 N+1 & 0 *full-table scan*, gerbang `requireAdminDiagnostics` khusus Admin Utama)
  dan halaman `/admin/orphan-groups` (menu **Sistem**) memisahkan kategori 0 anggota vs
  masih beranggota + kandidat pewaris baca-saja serta ekspor CSV (anti formula-injection) & JSON.
- **Transfer kepemilikan, soft-delete 7 hari, pemulihan & purge worker:**
  `POST /api/groups/{id}/transfer-ownership`, `DELETE /api/groups/{id}`,
  `POST /api/groups/{id}/restore`, penguncian ruang `pending_deletion` (WS, forward,
  search, join, invite, short links, Live), `GroupPurgeWorker` (purge pasca-7 hari +
  `MediaReleaser`, mempertahankan catatan Star/Live/audit `group_ownership_audit`),
  sinkronisasi kedua salinan `openapi.yaml`, serta UI mobile (`TransferOwnershipModal`,
  `DeleteGroupModal`, `GroupSettingsScreen`, `GroupInfoScreen`, `ChatScreen`, i18n ID/EN).

**Terbukti lokal (PostgreSQL 16 & HP fisik `RMX3506` dengan APK QA terpisah `com.wuzzchat.mobile.p5qa`, tanpa menyentuh `com.wuzzchat.mobile`):**
- `TestGroupOwnershipAndOrphanAudit_Postgres` (PostgreSQL 16 nyata: `FOR UPDATE`, transaksi `READ ONLY`, *concurrent join + creator leave*, audit 2 kategori, transfer → leave → soft-delete → restore → purge) **PASS** (4,28 dtk).
- Server QA lokal `127.0.0.1:18085` + `adb reverse`: `GET /api/admin/orphan-groups` (`401`/`403`/`405`/`200`, `empty_count=1`, `member_count=1`, `suggested_heir=qamember1`), halaman Next.js `/admin/orphan-groups` (`HTTP 200`), serta `DELETE /api/groups/{id}/members/{uid}` (`409 creator_must_transfer` / `creator_must_delete`).
- UI HP `RMX3506` (`com.wuzzchat.mobile.p5qa`, 0 crash/error logcat):
  - **Grup Solo QA (pemilik tunggal):** Keluar → otomatis buka `DeleteGroupModal` (flush bottom, KAV aman saat keyboard terbuka, tombol nonaktif sebelum judul cocok) → jadwalkan hapus 7 hari → banner `Group Scheduled for Deletion` + `Restore Group` di Info Grup & `GroupSettingsScreen` (`OWNERSHIP & DANGER ZONE`) → pulihkan grup → buka kembali chat terkunci dengan banner merah & composer nonaktif.
  - **Grup Tim QA (2 anggota):** Keluar → dialog `Transfer Ownership First` → `TransferOwnershipModal` → konfirmasi → transfer atomik (pemilik lama → Admin) → prompt `Leave Now` → keluar bersih & grup hilang dari daftar obrolan.
  - Perbaikan temuan QA perangkat: penambahan event WS terstruktur `group_ownership_transferred`, `group_pending_deletion`, dan `group_restored` (`backend/internal/ws/message.go`, `ownership_service.go`) + pembaruan optimistis status di `ChatScreen.tsx`.

**Terbukti produksi (VPS & Vercel `49fa754`, 26 Des 2026):**
- `wuzz-backend` sehat (`CPU = 0.00%`, `RAM = 8.24 MiB / 512 MiB`), migrasi kolom `deleted_at`/`deleted_by`/`purge_after`, indeks `idx_conversations_pending_purge`, dan tabel `group_ownership_audit` sukses di Supabase PostgreSQL; `GroupPurgeWorker` aktif (interval 15 menit).
- Probe VPS: `GET /health 200`, `GET /api/config 200`, `GET /api/admin/orphan-groups` anon `401`, `POST` `405`.
- Panel `/admin/orphan-groups` dibuka dari sesi Admin Utama: `GET /api/admin/orphan-groups 200` (`982ms` lalu `601ms` pasca optimasi 1 query CTE, turun dari `2.603s`/`2.225s`), 0 error/warning/panic; menemukan **3 grup kosong Kategori 1** dan **0 grup Kategori 2** (tindak lanjut pembersihan 3 grup kosong ditunda atas arahan pengguna).

**Tes saja:** seluruh suite backend (`go vet`, `go test ./...`, `TestOpenAPISpecCopiesInSync`, `security-scan.sh` `PASS=10 WARN=1 FAIL=0`), frontend (`admin-orphan-groups.cjs`, `npm run build`), dan mobile (`npx tsc --noEmit`, 71/71 unit test).
**Belum:** rilis APK/AAB produksi mobile ke Google Play dan tindak lanjut pembersihan 3 grup kosong Kategori 1 (ditunda).

## Status penyimpanan untuk Admin Utama

Rilis `724c27d` tayang di Vercel dan backend VPS. Halaman Penyimpanan menampilkan
pemakaian Docker, hasil harian R2, antrean purge dan sampai 50 kegagalan permanen
terbaru.
Kedua panel membaca snapshot Docker yang sama. Bucket diukur terjadwal dengan
batas durasi dan jumlah halaman. Pencatatan kegagalan permanen atomik dengan
keluarnya entri dari antrean.

**Tes saja:** build frontend, uji endpoint dan pencabutan sesi, kolektor Docker
dengan keluaran contoh, paginasi R2 dengan server lokal, serta pencatatan dan
rollback antrean dengan SQLite dan PostgreSQL 16 lokal.

**Terbukti produksi:** halaman dan bundle HTTP 200, health dan konfigurasi 200,
GET anonim 401, POST 405, snapshot Docker lengkap dan mount baca saja.
**Belum:** validasi nilai R2 serta purge dari sesi Admin Utama dan pengukuran
dampak di VPS.
[Runbook Penyimpanan](OPERATIONS.md#penyimpanan-di-dashboard-admin).

## Status VPS untuk Admin Utama

Dashboard menampilkan snapshot VPS, tren CPU/RAM, cache build, backup,
layanan dan rilis. API memverifikasi peran serta pencabutan sesi untuk setiap
permintaan. Hanya data yang sudah disaring dari snapshot yang dikirim ke
browser. [Runbook Status VPS](OPERATIONS.md#status-vps-di-dashboard-admin).

## Status produksi dan rilis — 26 Desember 2026

Follow P0–P7 aktif setelah backup Supabase dan cutover terverifikasi. Operator
menggunakan Maintenance Fitur dengan akun tester saat rollout, lalu kembali ke
mode Normal. Pemeriksaan akhir sesi mengonfirmasi konfigurasi publik HTTP 200
dengan Follow aktif. APK produksi untuk pengujian memakai build 87 tanpa bump
dan memverifikasi perbaikan chat/profil.
AAB 1.53.1 (88) dari `6c12c64` aktif di Play Production. VPS menerapkan
minimum 88 dan latest 88 / 1.53.1. Build 87 mendapat HTTP 426, build 88
mendapat HTTP 200 pada probe, dan backend kembali sehat. [Bukti cutover dan rilis](plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).

## Android — konfigurasi Follow dan pemeliharaan, 25 Desember 2026

APK Android memilih alur kontak dari konfigurasi backend. Popup maintenance
menangani HTTP `503 MAINTENANCE_MODE`, menunggu `Retry-After`, dan menutup
setelah API sehat. Catatan implementasi ini mendahului AAB 1.53.1 (88).
[Panduan pemeliharaan](OPERATIONS.md#mode-pemeliharaan-api-di-nginx).

## Profil Follow ringkas — 25 Desember 2026

Profil sendiri dan profil pengunjung diterapkan di Android dan web sesuai
desain yang disetujui. Build web dan tes browser lokal lulus. APK preview
1.51.0 (85) terpasang pada RMX3506 dan kedua profil dibuka dengan data
sintetis. [Desain profil](plans/active/FOLLOW_PROFILE_DESIGN.md).

## P7 — tindak lanjut QA terpasang, 25 Desember 2026

**LULUS perangkat lokal** memakai QA existing 1.51.0 (85) pada RMX3506 dan CLI
dengan fixture P7 baru di loopback 18085. Follow pending/approval/mutual, E2EE
dua arah, clear/cold start, revoke/history/restore, call saat DM tertutup dan
nobody ditolak sesudah prepare pada foreground/background/keyguard PASS. Restart
recovery menjaga keputusan dan menahan mutasi; kembali normal tanpa backfill.
Kode produk/versi APK tidak diubah; aplikasi utama 1.50.0 (84) tetap utuh.

Regresi backend 33 paket/762 metode dan build web 26 halaman PASS. Helper/report/
screenshot sintetis ada di [bukti perangkat P7](plans/active/FOLLOW_P7_EVIDENCE/DEVICE_HANDOVER.md).
QA/CLI/backend/reverse sudah dihentikan/dibersihkan. **P7 tetap TERBLOKIR rilis /
NO-GO**: UI APK lama/dua HP, staging representatif, Redis/FCM/web push/proses mati/
audio tersambung dan rollout artifact belum terbukti. Jalur WS lokal tidak
menggantikan provider push. Berikutnya lanjutan P7; tanpa commit/push/deploy/rilis/
migrasi produksi.


## Follow dan privasi kontak — P7 (25 Desember 2026, `dev`)

**TERBLOKIR verifikasi rilis / NO-GO; implementasi dan simulasi lokal lulus.**
Seal DB global mengoordinasikan follow/DM/call/profil/game mutual; offline pause
sebelum snapshot, fingerprint input, preflight semua tenant, delta ditolak, dan
recovery mempertahankan nobody/revoked/block. Legacy request/respond/unfriend/
pending 426, daftar hanya mutual, status komunikasi dari server. API/config dan
kedua OpenAPI sinkron. Perubahan P0–P6 dipertahankan; tidak mengubah kode klien.

Backend full suite, race SQLite/PG P1–P4/game dan P7 runner/compatibility/wiring,
web build 26 halaman + 7 unit/9 cache, mobile typecheck/68 berkas unit PASS;
security termasuk go vet 10 PASS/1 WARN/0 FAIL. Fixture 2 tenant/9 akun/8 relasi/
11 room/21 membership/10 pesan: delta 0, 4 arah accepted, 2 arsip, 1 blokir,
permission 4 allowed/2 revoked/15 unopened. Belum staging representatif, artifact
UI/rollout, dua HP APK lama/baru, Redis/push/background/layar terkunci atau recovery
staging. UI gate masih false; tidak ada aktivasi aplikasi utama/produksi.
[File, perintah, bukti, recovery dan pekerjaan tersisa P7](plans/active/FOLLOW_P7_HANDOVER.md).
Berikutnya lanjutan verifikasi P7, bukan P8; tanpa commit/push/deploy/rilis/migrasi
produksi. Semua layanan fixture dihentikan setelah verifikasi.



## Follow dan privasi kontak — P6 (25 Desember 2026, `dev`)

**LULUS LOKAL**: API/UI web pada profil sendiri/kontak, pencarian, header/pesan,
member list dan `/u/…`; follow satu arah, review/cancel, empat daftar hanya pemilik,
privasi independen/rollback, grant dari server, clear/revoke terpisah dan call
prepare tanpa DM. Cache/history/revisi sesi mencegah riwayat clear muncul lagi.

`npx tsc --noEmit` dan `npm run build` standar (26 halaman) PASS dengan compiler
API Next resmi; masalah baseline --showConfig pada catatan P5 di bawah sudah
teratasi. 7 berkas unit + 9 cache dan 18 skenario Chrome dua akun fixture
(desktop/mobile web) PASS; backend 32 paket PASS (PG/AI live skip sesuai env),
scan 10 PASS/1 WARN/0 FAIL, mobile regresi typecheck + 68/68 unit PASS.
Manifest, perintah, screenshot, batas dan pekerjaan tersisa ada di
[serah terima P6](plans/active/FOLLOW_P6_HANDOVER.md). Gate mobile/web/backend
checkout tetap tertutup. Layanan loopback QA dimatikan. **Berikutnya P7 setelah
penugasan terpisah**; belum staging/cutover/push/audio/perangkat fisik web.
Tidak ada commit, push, deploy, rilis atau migrasi produksi.

## Follow dan privasi kontak — P5 (25 Desember 2026, `dev`)

**LULUS LOKAL — implementasi, tes otomatis dan dua akun HP + CLI pada fixture lokal.**
API follow/status/daftar/privacy/revoke/prepare, profil dan daftar pemilik,
editor tiga kontrol, composer dari server, dua aksi clear/revoke dan panggilan
terpisah DM tersedia lokal. Snapshot dibatasi tenant/akun/token/target, di-refresh
pada fokus/resume/realtime, tanpa grant dari SQLite teman. Clear memakai cutoff
cache lokal tahan cold start; penolakan call harus cocok ID offer/room.

`npx tsc --noEmit` PASS, `npm run test:unit` PASS 68/68 berkas. Regresi backend
PASS 32 paket; security scan PASS=10 WARN=1 FAIL=0. Web tsc/wrapper API TypeScript
PASS, build CLI masih gagal existing --showConfig. APK QA terpisah di RMX3506
lulus follow/daftar/privasi, DM E2EE dua arah, revoke/pemulihan, clear/cold start
dan call tanpa DM/reject sesudah privacy berubah. Busy profil setelah kembali
dari chat, route profil dari pencarian serta ringkasan/label privacy diperbaiki.
Build/install/smoke APK QA ARM64 PASS. **Belum FCM/audio tersambung, background,
dua HP, matriks APK lama/baru atau cutover**. Gate checkout tetap mati;
gate bersama hanya aktif dalam salinan QA loopback, tanpa data akun produksi.
Manifest, perintah, hasil, checklist tersisa dan paket berikutnya P6 ada di
[serah terima P5](plans/active/FOLLOW_P5_HANDOVER.md). Tidak ada commit/push/
deploy VPS/rilis/migrasi produksi. P7 menunggu P6; VPS tidak diperlukan untuk uji ini.

### Follow dan privasi kontak — P4 (25 Desember 2026, `dev`)

- **LULUS LOKAL, tes saja:** `POST /api/calls/prepare` menyiapkan room direct
  tanpa hak DM. CallService/repository SQL menegakkan empat aturan telepon
  penerima, accepted/mutual, block dan live user/tenant/pasangan room dengan lock
  akun P2 sebelum room. Offer diperiksa ulang di Hub.BroadcastRoom sebelum
  state/fanout/broker/push; penolakan ber-ID/room/code hanya ke socket caller.
  Pengaturan masuk caller dan DM independen; sesi yang sudah diterima tetap
  memakai lifecycle existing, tanpa audio/skema baru.
- **Verifikasi final:** backend `GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...`
  PASS 32 paket/753 metode. Dengan PG_TEST_ADMIN_DSN fixture/cache sama,
  `go test -race -v ./internal/connection ./internal/ws ./internal/app ./internal/store -run 'Test(CallContact|DMContact|Follow|ContactPolicy|MapLegacyContact)' -count=1`
  PASS 4 paket/30 metode termasuk SQLite/PostgreSQL, race privasi/blokir,
  prepare/rollback, isolasi, gate, HTTP, dua perangkat, spy push/broker dan lifecycle.
  Scan keamanan PASS=10 WARN=1 FAIL=0 termasuk go vet; OpenAPI identik,
  unique keys/350 refs/140 path, whitespace PASS. TypeScript web/mobile PASS;
  unit mobile 63/63 PASS. `npm run build` web masih gagal existing --showConfig;
  wrapper API TypeScript PASS tipe/prerender 26 halaman.
- **Status/serah terima:** domain calling/koneksi, konteks backend, API/kedua
  OpenAPI, security, operasi, progres, status/roadmap, primer dan rencana aktif
  sinkron. Daftar file/perintah/hasil dan batas di
  [serah terima P4](plans/active/FOLLOW_P4_HANDOVER.md).
- **Batas/berikutnya:** gate call/follow/DM tetap tertutup. Belum staging, data/
  latensi representatif, Redis/FCM/perangkat nyata, UI P5/P6 atau cutover P7.
  Paket berikutnya P5 setelah penugasan (P6 juga memenuhi dependensi).
  PostgreSQL fixture port 54329 dihentikan/bersih. P0–P3 dipertahankan;
  tanpa commit, push, deploy, rilis atau migrasi produksi.

### Follow dan privasi kontak — P3 (25 Desember 2026, `dev`)

- **LULUS LOKAL, tes saja:** enforcement transaksi DM/forward SQL memakai lock
  akun P2 dan evaluator shared; first-message, history satu arah, revoke per
  penerima, owner restore, retry scoped, clear/history/list terpisah, typing
  serta penolakan sebelum broadcast/push. Forward aktif rollback seluruh batch.
  Self-chat lookup dan fallback Hub persist-before-fanout juga diperbaiki.
- **Gate tertutup:** ConfigureDMContactPolicy(false, notifier) dan Ready=false;
  belum aktivasi, call P4, UI P5/P6 atau cutover P7. Event invalidasi sesudah
  commit memakai NotifyUsers bertenant/broker, tanpa outbox/push baru.
- **Verifikasi final:** `GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...`
  PASS 32 paket bertes. Dengan PG_TEST_ADMIN_DSN lokal dan cache yang sama,
  `go test -race -v ./internal/connection ./internal/ws ./internal/app ./internal/store -run 'Test(DMContact|Follow|ContactPolicy|MapLegacyContact)' -count=1`
  PASS 4 paket / 20 metode, termasuk fixture SQLite/PostgreSQL, rollback insert/
  revoke, send–revoke–block, retry, forward batch, tenant/gate dan regresi P1/P2.
  Groq live/Redis integration SKIP; PostgreSQL opsional diuji di race suite.
- Scan keamanan **PASS=10 WARN=1 FAIL=0** termasuk go vet; govulncheck tidak
  tersedia. TypeScript web/mobile dan **63/63** berkas unit mobile PASS. Build
  web CLI tetap gagal --showConfig; wrapper API TypeScript P0 PASS tipe dan
  prerender 26 halaman. OpenAPI identik, YAML unique keys/345 refs/139 path dan
  diff whitespace PASS. PostgreSQL uji sudah dihentikan.
- **Belum:** staging/data historis/volume/biaya lock representatif, Redis/push/
  perangkat nyata, composer dan UI klien, call P4, readiness/delta/cutover/rollback
  P7. Tidak ada kode klien diubah, commit, push, deploy, rilis atau migrasi produksi.
- **Berikutnya P4**, setelah penugasan terpisah. File lengkap, kontrak, perintah
  ulang, hasil dan batas ada di [serah terima P3](plans/active/FOLLOW_P3_HANDOVER.md).
  Domain messaging/koneksi, konteks backend, API/kedua OpenAPI, arsitektur,
  operasi, status/roadmap, rencana/runbook/indeks aktif dan PROMPT disinkronkan.
  Seluruh perubahan awal P0–P2 dipertahankan.


### Follow dan privasi kontak — P2 (24 Desember 2026, `dev`)

- **LULUS LOKAL, tes saja:** domain/API follow satu arah, approval privat dengan
  ID request baru dan review kondisional, daftar/counter pemilik, status hubungan,
  preferensi independen, kuota durable dan cooldown. Block/unblock SQL memakai
  transaksi yang menghapus dua arah follow sekaligus revoke izin DM; account
  erasure diserialisasi. Query papan Teman mutual + block/opt-out tersedia.
- **Gate tertutup:** wiring menetapkan Ready=false tanpa env aktivasi parsial.
  Rute follow/contact-privacy memberi 503 dan counter profil belum dipublikasikan.
  Enforcement DM/offer, proyeksi legacy dan cutover belum diaktifkan.
- **Verifikasi:** `GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...` dari backend
  PASS 32 paket bertes. Race suite dengan PG_TEST_ADMIN_DSN lokal pada connection,
  game dan store PASS 12 metode termasuk fixture SQLite/PostgreSQL, rollback,
  balapan block/follow/approve/cancel dan erasure, serta regresi P1. Scan keamanan
  PASS=10 WARN=1 FAIL=0 termasuk go vet; govulncheck tidak tersedia. Build web
  standar masih gagal CLI --showConfig; workaround API TypeScript P0 PASS tipe
  dan prerender 26 halaman. OpenAPI identik; YAML/kunci/referensi lokal dan diff
  whitespace PASS. PostgreSQL uji sudah dihentikan.
- **Belum:** staging/data historis/volume representatif, push/Redis/perangkat
  nyata, UI klien dan enforcement P3/P4, readiness/delta/cutover/rollback P7.
  Tidak ada commit, push, deploy, rilis, atau migrasi produksi.
- **Berikutnya P3**, setelah penugasan terpisah. P4 juga sudah memenuhi dependensi
  P2 tetapi tidak dimulai. File, contoh klien, perintah ulang dan hasil di
  [serah terima P2](plans/active/FOLLOW_P2_HANDOVER.md); domain koneksi/profil, API/kedua OpenAPI,
  arsitektur, konteks backend, operasi, status produk, roadmap, runbook dan
  PROMPT telah disinkronkan. Perubahan P0/P1 yang sudah ada dipertahankan.

### Izin Live Host dan tamu panggung (25 Desember 2026)

- Dicatat [pemeriksaan izin kamera/mikrofon sebelum host mulai live](plans/backlog/LIVE_HOST_PERMISSIONS.md): blokir pembuatan sesi selama izin belum lengkap, tampilkan peringatan dan akses pengaturan, serta lindungi layanan Android dari kegagalan native.
- Laporan pengguna: host Oppo Android 15 mengalami force close, penonton biasa tidak; setelah izin yang dibutuhkan diaktifkan, host dapat live normal. Jenis exception belum diverifikasi dari stack trace.
- **Status: diimplementasikan di mobile dan diuji di Android 11.** Verifikasi pada Oppo Android 15 dan media LiveKit nyata masih terbuka.

### Follow dan privasi kontak — P1 (24 Desember 2026, `dev`)

- **LULUS LOKAL, tes saja:** skema aditif, model penyimpanan, snapshot dan ledger
  `follow_contact_v1`, batch atomik per tenant, arsip pending/declined legacy,
  backfill DM per pengirim tanpa isi pesan, serta pembersihan follow/arsip kedua
  arah saat hapus akun. Signup, external provisioning dan OAuth baru menulis
  publik + `everyone/friends`; akun lama dipetakan per kontrak P0.
- **Verifikasi:** `go test -v ./...` PASS 32 paket bertes, termasuk satu run dengan
  PostgreSQL uji lokal; race test P1 PASS SQLite/PostgreSQL, termasuk rollback
  trigger, dua worker, schema failure, phase kosong dan rerun setelah perubahan.
  `go vet ./...` PASS; scan skill PASS=10 WARN=1 FAIL=0 (govulncheck tidak ada).
  Build web standar masih gagal CLI TypeScript `--showConfig`; workaround API
  TypeScript P0 PASS tipe dan prerender 26 halaman tanpa skip error. Smoke runner
  `schema/backfill/rerun` PASS kedua DB. Kedua OpenAPI tetap identik.
- **Belum:** aktivasi kebijakan, API/UI/enforcement baru, staging/data historis
  representatif, gate pause writer, rekonsiliasi delta dan cutover/recovery P7.
  Startup hanya menyiapkan skema, bukan backfill. Paket berikutnya **P2**, belum
  dikerjakan. Tidak ada migrasi produksi, commit, push, deploy, atau rilis.
- File, kontrak, perintah ulang, hasil fixture dan recovery tercatat di
  [serah terima P1](plans/active/FOLLOW_P1_HANDOVER.md) dan riwayat runbook; spesifikasi domain, arsitektur,
  peta backend, operasi, status produk dan roadmap disinkronkan. API/OpenAPI
  tidak diedit karena belum ada perubahan kontrak runtime.

### Follow dan privasi kontak — P0 (24 Desember 2026, `dev`)

- **LULUS LOKAL, tes saja:** inventaris caller, pemetaan preferensi historis,
  bukti DM per pengirim tanpa isi pesan, kontrak payload P2–P6 dan strategi cutover
  tercatat di [serah terima P0](plans/active/FOLLOW_P0_HANDOVER.md).
  Fixture sintetis PASS 3 metode; suite Go PASS 32 paket, scan keamanan
  PASS=10 WARN=1 FAIL=0 termasuk go vet; build web PASS dengan API TypeScript
  setelah CLI bawaan gagal `--showConfig`. Rincian perintah dan keterbatasan di
  [riwayat runbook](plans/active/FOLLOW_IMPLEMENTATION_RUNBOOK.md#riwayat-pelaksanaan).
- P1 berikutnya, belum dikerjakan. Staging/data historis representatif, dua akun
  lintas perangkat dan migrasi/cutover belum diuji. Tidak ada perubahan kode
  aplikasi, migrasi produksi, commit, push, deploy, atau rilis dalam P0.

### Audit OpenAPI B8 untuk izin dan moderasi grup (`dev`)

- Lima operasi izin grup, override admin, dan mute/unmute dicocokkan dengan handler. Kedua salinan OpenAPI, referensi API, dan kontrak REST grup sudah sinkron. **Tes lokal:** validasi YAML dan suite backend lulus. **VPS `ae9f67c`:** health 200 dan spesifikasi baru tertanam pada binary yang berjalan. Audit operasi grup lain masih terbuka. Lihat [progres backend](progress/BACKEND.md#audit-openapi-b8-untuk-izin-dan-moderasi-grup-dev).

### Build APK uji tanpa bump dan signing lokal (24 Desember 2026, `dev`)

- **Terbukti di laptop:** Gradle menghasilkan APK ARM64 dan ARM 32-bit `1.51.0 (85)`. Versi dan tanda tangan kedua APK terverifikasi dan isi `mobile/app.json` serta `mobile/package.json` sama dengan sebelum build. Alur uji berikutnya mengecualikan task upload mapping Crashlytics.
- **Terverifikasi terpisah:** helper lokal dapat memeriksa signing melalui GNOME Keyring dan ADB mendeteksi HP USB ARM64. Rangkaian build–instal–smoke test melalui helper belum dijalankan. Izin eksekusi setelah pengguna meminta dan panduan lintas sesi ada di [runbook](OPERATIONS.md).

### Label role grup ID/EN (24 Desember 2026, `dev`)

- `group_role_labels.display_label_en` ditambahkan melalui migrasi idempoten. `/admin/roles` menyediakan isian dan pratinjau untuk label English. `GET /api/config` menyertakan label opsional dan mencerminkan perubahannya di `config_version`. Mobile memakai label sesuai bahasa di bubble grup dan Info Grup.
- **Tes saja:** migrasi SQLite dan PostgreSQL lokal lulus, seluruh paket Go lulus setelah suite API dan store diulang dengan batas waktu lebih panjang, build frontend lulus dengan API TypeScript Next.js, dan mobile lulus TypeScript serta 63/63 berkas uji.
- **Terbukti di VPS (`07a4326`):** migrasi PostgreSQL dan pemeriksaan health lulus. Setelah pengguna menyimpan label English di dashboard admin, `/api/config` mengembalikan `Pemilik` → `Owner`, `Admin` → `Admin`, dan `Anggota` → `Member`. Pengujian pada build mobile baru masih terbuka.
- **Terbukti di RMX3506:** APK lokal hasil rebuild `1.50.0 (84)` berhasil dipasang sebagai pembaruan. Di Grup Tes Privat dalam mode English, badge Semantic tampil `Owner`, kutipan balasan Semantic ke pesannya sendiri tampil `Semantic`, dan kutipan pesan sendiri pada balasan milik akun di HP tampil `You`. Switch balik ke ID dan Info Grup masih perlu diuji pada build ini.

### International Readiness Wave 1 — ID/EN dan paket listing SEA (24 Desember 2026, `dev`)

- Mobile memakai kamus ID/EN dengan mode Ikuti sistem. Empat padanan halaman legal Inggris tetap tampil saat web dijeda pada build lokal. Paket listing Singapura, Malaysia, dan Thailand tersedia di [WAVE1_SEA_LISTING.md](play-store/WAVE1_SEA_LISTING.md).
- **Tes otomatis:** mobile TypeScript dan 63/63 berkas uji lulus, termasuk paritas 910 key. Build frontend dengan mode jeda aktif menghasilkan kedelapan halaman legal dan tetap menjeda beranda.
- **Terbukti di RMX3506 dan produksi web:** uji utama APK arm64 `1.49.0 (83)` mencatat 0 crash. Uji lanjutan mencakup sematan dan kutipan terkirim, lalu label pengirim diperiksa pada APK 84 hasil rebuild. Keempat halaman legal Inggris sudah tampil di produksi.
- **Terbukti di Play Console, 24 Desember 2026:** Production `1.51.0 (85)` berstatus `Available on Google Play`. Indonesia, Malaysia, Singapura, dan Thailand tampil sebagai `Targeted`. Pengguna mengonfirmasi persetujuan dan publikasi. Harga tiga paket Star untuk negara baru sudah tersimpan. **Belum teruji dari akun Play negara baru:** pemasangan, tampilan listing Inggris, serta ketersediaan dan harga Star. Lihat [handover](plans/archived/24-12-2026-wave1-international-readiness/HANDOVER.md) dan [konfigurasi Play](play-store/WAVE1_SEA_LISTING.md).

### Group Permissions & Moderation Suite — Mute Member, Izin Member, Slow Mode & Hapus Pesan Admin (23 Desember 2026, di `main` `0e79a91`, **dideploy live di VPS & terbukti di HP fisik `RMX3506`**)

- Menambahkan kontrol moderasi & izin grup lengkap (Backend Go + Mobile React Native) pada domain `GROUP_FORUM`:
  - **Backend (`store/{sql,group_permissions,group_store,sql_group_store,store,memory}.go`, `ws/{message,hub,client,group_moderation}.go`, `api/{group_handler,group_permissions_handler}.go`, `messaging/{repository,service,infra/sql_repository}.go`, `app/wire.go`, kedua salinan `openapi.yaml`):**
    - Migrasi aditif kolom `muted_until`, `muted_by`, `mute_reason` pada `conversation_members` (Postgres & SQLite; sentinel `9999-12-31T23:59:59Z` untuk permanen).
    - Perluasan `MemberPermissions` (`send_links`, `slow_mode_seconds` allowlist `0|10|30|60|300`) & `AdminPermissions` (`mute_members`, `delete_messages`) 100% backward-compatible untuk grup lama.
    - Endpoint `POST|DELETE /api/groups/{id}/members/{uid}/mute` + pengayaan `GET /api/groups/{id}/permissions` (`my_role`, `my_mute`, `my_effective_admin_permissions`) & `GetGroupDetails`/`GetGroupMembers`, plus event WS `group_permissions_updated`, `group_member_muted`, `group_member_unmuted`.
    - Penegakan fail-closed di WS `onMessage` & REST `EditMessage`: status mute berlaku lintas `grp_` & `sub_`; `send_messages`, `send_media`, `send_links`, dan bounded `slow_mode_seconds` berlaku khusus `grp_` (Forum `sub_` tetap aktif berdiskusi).
    - Hapus pesan member oleh Creator/Admin (`DeleteMessageAsModerator`, tanpa batas 60 detik, hirarki RBAC ketat, pelepasan media R2 lewat `MediaReleaser`, teks `"🚫 Pesan ini dihapus oleh Admin"`).
  - **Mobile (`api/{types,groups}.ts`, `utils/groupModeration.ts`, `screens/{GroupSettingsScreen,GroupInfoScreen,ChatScreen}.tsx`, `components/MessageActionSheet.tsx`):**
    - Perbaikan bug `groupsApi` (`updateGroupPermissions` `PUT` → `PATCH` & unwrap `{ permissions }`).
    - Seksi **Izin Anggota Grup** (`send_messages`, `send_media`, `send_links`, pemilih **Mode Lambat**) & **Izin Moderasi Admin** (`mute_members`, `delete_messages`) di `GroupSettingsScreen`.
    - Aksi **Bisukan / Lepas Bisukan** (durasi `15m`/`1h`/`24h`/`7d`/`permanent` + alasan opsional) & lencana status bisu di `GroupInfoScreen`.
    - Kunci input bar real-time (saat dibisukan di `grp_`/`sub_` atau mode pengumuman di `grp_`), countdown slow mode di `ChatScreen`, dan tombol **Hapus untuk Semua (Admin)** di `MessageActionSheet`.
- **Verifikasi (*terbukti live di VPS `0e79a91` & HP fisik `RMX3506` ARM64*, 23 Des 2026):**
  - *Terbukti live di VPS:* deploy `./deploy-chat.sh` (`0e79a91`) sukses, `GET /api/config` → `200`, `POST /api/groups/grp_test/members/u1/mute` tanpa token → `401`, seluruh trafik `WuzzChat-Mobile/1.48.0` → `200` (0 error).
  - *Terbukti di HP fisik (`app-arm64-v8a-release.apk` `1.48.0 / 82`, `allowBackup="false"` terverifikasi lewat `aapt2` + `tools:replace="android:allowBackup"`):* di `Test Share Group`, toggle `send_links` & `Mode Lambat: 10 detik` (`PATCH /permissions`) sukses tersimpan & dikembalikan; bisukan `@semantic` 15 menit menampilkan lencana `Dibisukan · 15 menit` dan `Lepas Bisukan` sukses; tahan lama pesan `@semantic` (>60 dtk) → `Hapus untuk Semua (Admin)` sukses menghapus pesan untuk semua anggota; **0 crash & 0 error logcat**.
  - *Tes otomatis:* Backend `go vet ./...`, `go build ./...`, suite `store`/`messaging`/`ws`/`app`/`api` (`TestGroupPermissions_*`, `TestGroupModeration_*`, `TestMessageService_DeleteMessageAsModerator`, `TestOpenAPISpecCopiesInSync`) PASS 100%; Mobile `npx tsc --noEmit` (0 error) & `npm run test:unit` (**60/60 berkas uji lulus**, termasuk `group-moderation.test.js`); Frontend `npx tsc --noEmit && npm run build` (**22/22 rute**); `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**.

### Security Hardening Wave 3 (P2) — Opsi 1 (`W3-A` s.d. `W3-E`: Backend, Web, Docker & Mobile) (23 Desember 2026, di `main` `7833b8a`, **dideploy live di VPS & teruji di HP**)

- Menutup sisa temuan `Medium` & `Low` prioritas P2 (kompatibel penuh dengan APK `1.47.1 / 81` & `1.48.0 / 82`; `mobile/` siap rilis APK berikutnya tanpa ubah `version`/`versionCode`):
  - **Backend (`W3-A`..`W3-C`):** CORS fail-closed (`https://chat.wuzzhub.id,https://wuzz-chat.vercel.app`, tolak `Origin: null`, strict subdomain match), security headers global + default `Cache-Control: no-store` di `/api/`, gate `/api/docs` & `/api/openapi.yaml` via `ENABLE_API_DOCS=false`, pembatasan `GET`/`HEAD` `/api/*/public-key` tanpa JWT hanya `?id=<uuid>` tenant `default`, guard tenant `default` admin global, `jsonBodyLimitMiddleware(512 KB)`, batas `users.metadata <= 4 KB`, `RemoveDevice` tanpa auto-register, `failClosedRoleResolver`, validasi WS media/SDP (`dm_` allowlist, SDP `<= 64 KB`), LiveKit webhook `WithExpirationRequired()` + bounded anti-replay, `escapeLikePattern`, HEIC major brand, `AcknowledgeDownload` fail-closed, `R2FeedMediaVerifier` tolak URL luar bucket saat R2 aktif, validasi `AvatarURL` grup, redaksi error 500 + `r.Context()`, hapus komentar IP VPS, batas `StarValueMinor <= 1_000_000`, serta anti-traversal `TenantID` & tolak symlink di `LocalStorage`.
  - **Frontend & Docker (`W3-D`):** HSTS + CSP frontend & hapus `X-XSS-Protection`, `clearIdentityCacheStorage()` saat `logout()`, CSPRNG `getOrCreateDeviceId()`, verifikasi pasangan kunci P-256 saat impor QR, `backend/.dockerignore` baru, pinned `Dockerfile` (`golang:1.26-alpine`/`alpine:3.21` + `HEALTHCHECK`), dan hardened `docker-compose.yml` (`cap_drop: [ALL]`, `no-new-privileges`, `pids_limit: 256`, `mem_limit: 512m`).
  - **Mobile (`W3-E`):** `safeOpenOfficialUpdateUrl` & `safeOpenMailto`, migrasi seluruh `Linking.openURL` mentah, `parseDeepLink` ketat, dan `"allowBackup": false`.
- **Verifikasi (*terbukti live di VPS `7833b8a` `healthy` & HP fisik `RMX3506` ARM64*):** Backend `go vet ./...`, `go build ./...`, 8 berkas uji baru + suite `shared`/`app`/`api`/`ws`/`live`/`store`/`storage`/`group` PASS (`api` `-skip TestE2E_Tahap4_SSRFAndDNSRebindingProtection` karena DNS sandbox); Frontend `npx tsc --noEmit && npm run build` (**22/22 rute**); Mobile `npx tsc --noEmit` & `npm run test:unit` (**59/59 lulus**, siap rilis APK berikutnya); `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**; probe HTTPS live (`CORS 403/200`, `/api/docs 404`, `public-key 401/400`, security headers, anti-spoof log IP `a26eab6`) & uji penuh di HP (`Obrolan`, DM E2EE `Semantic`, `Grup Tes Privat`, `Feed`, `Panggilan`, `Pengaturan`) lulus **0 crash & 0 error log**.

### Security Hardening Wave 2 (P1) — Proxy Trust, Auth Lifecycle, AI/Link SSRF, Live/Billing & Transfer (23 Desember 2026, di `main` `1ac77e1`, **dideploy live di VPS & teruji di HP**)

- Menutup seluruh paket Wave 2 (`W2-A` s.d. `W2-E`, kompatibel penuh dengan APK `1.47.1 / build 81` & `1.48.0 / build 82`, tanpa ubah `mobile/`):
  - **Backend (`shared/config/config.go`, `shared/ratelimit/ratelimit.go`, `app/{wire,router}.go`, `api/{auth,provisioning,link_preview,media,transfer}_handler.go`, `tenant/service.go`, `store/{session_store,sql,stars_play}.go`, `authz/{repository,service}.go`, `authz/infra/sql_repository.go`, `ai/{provider,service}.go`, `live/{service,stage_service}.go`, `ws/{handler,hub,live_events,client}.go`, `playbilling/{client,service}.go`):** trusted-proxy `X-Real-IP` + `TRUSTED_PROXY_CIDRS` & bounded `IPRateLimiter` (`10000`), rate limit B2B/directory/refresh, dummy bcrypt `ValidateAPIKey`, redaksi error 500 provisioning; `RevokeSession` atomik, revokasi penuh `ChangePassword` & `ConfirmOverride`, auto-generate `dev_<uuid>`, dan `RefreshToken` atomik single-claim; pre-DNS cache/rate-limit Link Preview, hostname YouTube eksak, oEmbed `64 KB` + `safeAssetURL`; Gemini header `x-goog-api-key` + delimiter acak `<discussion_data_<hex>>` + batas output terstruktur; Live mute/stage/paused-slot + partial unique index `uq_live_sessions_group_live` + filter WS server-side `BroadcastRoomFiltered` (tetap `Room: groupID`) + rate limit frame WS + perbaikan `ListVoided` `token` & callback `EvictViewerFromLive`; serta mutex per-user kuota upload + `ThumbSize`, token transfer CSPRNG 32-byte, uniform `404`, dan binding `claims.DeviceID`.
  - **Frontend (`lib/safeRedirect.ts`, `app/{login,register}/page.tsx`, `public/sw.js`):** helper `getSafeRedirect` mencegah open redirect & guard origin pada `notificationclick` Service Worker.
- **Verifikasi (*terbukti live di VPS `1ac77e1` & HP fisik `RMX3506` ARM64*):** `go vet ./...`, `go build ./...`, 7 berkas uji regresi baru + suite `ratelimit`/`tenant`/`authz`/`ai`/`live`/`ws`/`playbilling`/`store`/`api`/`app` PASS 100%; Frontend `npx tsc --noEmit && npm run build` (**22/22 rute**) + `node --check public/sw.js` PASS; `security-scan.sh` **`PASS=8 WARN=3 FAIL=0`** (cek `?key=` → `[PASS]`); probe HTTPS produksi & uji HP fisik (`Grup Tes Privat`, Feed, WS) lulus 0 crash.
- **Tindak lanjut (`a26eab6`, dideploy bersama Wave 3 `7833b8a`):** `requestLoggerMiddleware` di `backend/internal/app/router.go` disatukan ke `ratelimit.GetClientIP(r)` + unit test `router_logger_test.go`; terverifikasi live di VPS menolak header spoofed (`CF-Connecting-IP`/`X-Forwarded-For`).

### Security Hardening Wave 1 (P0) — `CRIT-01` & Temuan `HIGH` Backend + Web (23 Desember 2026, di `main` `9e2674b`, **dideploy live di VPS & teruji di HP**)

- Menutup seluruh paket Wave 1 (`W1-A` s.d. `W1-F`, kompatibel penuh dengan APK Play Store `1.47.1 / build 81`, tanpa ubah `mobile/`):
  - **Backend (`shared/config/config.go`, `auth/{jwt,middleware}.go`, `app/{wire,router}.go`, `shared/netutil/ssrf.go`, `api/{link_preview,notification_handler,suspension_middleware,link_freeze_middleware,auth_google_handler,auth_handler,upload_security}.go`, `push/push.go`, `ws/handler.go`, `store/{session_store,token_store}.go`):** fail-closed `JWT_SECRET` (min 32 byte + cek SHA-256 placeholder lama), strict `HS256`/`exp`/`iss`, `ExtractRequestToken` (tolak konflik header vs query) + `CheckClaimsRevocation` fail-closed di `/ws`, shared `netutil` anti-SSRF (termasuk CIDR IPv6 transisi/reserved) untuk `link_preview` & Web Push (`https://` allowlist + `SendNotificationWithContext` 10s + `MaxBytesReader` 4 KB + rate limit 30/mnt), binding `claims.DeviceID` & anti-hijack `devices` lintas user, blokir bypass `google_id_token` di `verifyOwnership` akun ber-password + flag env `REQUIRE_PASSWORD_FOR_GOOGLE_LINK` (Opsi 4A default, siap naik ke 4B), `RowsAffected()` di `RevokeSession` (`404` + rate limit 30/mnt), hapus `userRevocationsCache` tanpa TTL, serta allowlist ekstensi upload + unconditional `CSP: default-src 'none'; sandbox` & `nosniff` di `/uploads/`.
  - **Frontend (`app/chat/MessageBubble.tsx`, `server.js`):** cek `new URL()` exact origin `/uploads/` sebelum kirim `Authorization` + allowlist skema `<a href>`; hapus log `req.url` di WS upgrade, normalisasi path + tolak `..`/`%2e%2e`, dan guard `!res.headersSent && !res.writableEnded`.
- **Verifikasi (*terbukti live di VPS `9e2674b` & HP fisik `RMX3506` ARM64*):** Backend `go vet ./...`, `go build ./...`, 6 berkas uji regresi baru + suite `auth`/`netutil`/`push`/`ws`/`store`/`authz`/`app`/`api` PASS 100%; Frontend `npx tsc --noEmit && npm run build` (**22/22 rute**) + `node --check server.js` PASS; `security-scan.sh` **`PASS=7 WARN=4 FAIL=0`**; probe HTTPS produksi & cold start/Feed R2/grup chat di HP lulus 0 crash.

### Workspace Skill Keamanan Proyek (`wuzz-chat-security`) & Audit Defensif 9 Domain (23 Desember 2026, di `dev`)

- Membuat workspace skill khusus proyek di `.agents/skills/wuzz-chat-security/` (`SKILL.md`, `references/attack-surface-checklist.md`, `references/remediation-patterns.md`, `scripts/security-scan.sh`) — sepenuhnya terisolasi di repositori tanpa menyentuh konfigurasi global.
- Menyelesaikan audit keamanan defensif *read-only* pada 9 domain (`backend/`, `frontend/`, `mobile/`, dan infra/supply chain): **1 Critical, 11 High, 25 Medium, 14 Low, 7 Info** (deduplicated) beserta verifikasi kontrol kuat (zero SQLi, zero `os/exec`, zero DOM XSS sinks, atomisitas ledger Stars/Play Billing, dan hardening SecureStore/crypto mobile).
- **Verifikasi:** `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` berjalan tuntas (`PASS=3 WARN=7 FAIL=1`; `FAIL=1` adalah deteksi nyata fallback `JWT_SECRET` `CRIT-01`, `go vet ./...` PASS, 0 perubahan kode aplikasi).

### Feed Reader, Upload Hardening & Optimasi Gambar — Backlog 1.4 Fase 1–4 (23 Desember 2026, di `main` `7e2a3f4`, **terbukti live di VPS & HP fisik `RMX3506`**)

- Menyelesaikan hardening upload, optimasi gambar mobile (0 dependency native baru), blokir `.apk` dinamis (**1A**), kuota harian dinamis via Web Admin (**2A**), guard IDN/homograph, penyatuan link chat, dan galeri swipe Feed (C4 `metadata` sponsor sengaja tidak disentuh agar selaras `ADS_AND_REWARDS_PLAN.md`):
  - **Mobile (`imagePrepUtils.ts`, `imagePrep.ts`, `api/media.ts`, `CreatePostModal.tsx`, `ChatScreen.tsx`, `EditProfileModal.tsx`, `linkUtils.ts`, `MessageBubble.tsx`, `MediaViewerModal.tsx`, `PostMedia.tsx`, `FeedScreen.tsx`, `PostReaderScreen.tsx`):** kompresi & strip EXIF gambar memakai `react-native-compressor@2.0.3` (`1600px` q=`0.8` feed/chat, `640px` q=`0.82` avatar, skip GIF, `exif: false`), normalisasi nama file tanpa ekstensi (`C7`), guard domain `xn--`/non-ASCII (`B6`), penyatuan `MessageBubble` ke `tokenizeLinks` (`C1`), dan galeri swipe multi-gambar (`C2`).
  - **Backend (`store/upload_settings.go`, `store/sql.go`, `store/upload_tickets.go`, `api/upload_security.go`, `api/media_handler.go`, `api/upload_settings_handler.go`, `api/feed_media_verifier.go`, `storage/r2_storage.go`, `feed/entity.go`, `feed/service.go`, `api/feed_handler.go`, `app/wire.go`, `app/router.go`, kedua salinan `openapi.yaml`):** tabel `upload_settings` (default `100` file / `250` MB / 24 jam, `exempt_admin=true`, `block_apk_uploads=true`, `0`/off = tanpa batas, RAM cache 30 dtk + instant invalidation), `upload_tickets.file_size` + indeks agregasi, verifikasi magic-bytes R2 pasca-upload via presigned GET `Range: bytes=0-511` pada `POST /api/feed` (`B1`), dan `GET`/`PUT /api/admin/upload-settings` khusus `wuzz_admin`.
  - **Web Admin (`/admin/uploads`, `AdminShell.tsx`, `AdminIcons.tsx`, `lib/admin-api.ts`):** ringkasan upload 24 jam terakhir, edit/nonaktifkan kuota harian (tombol *Tanpa Batas*), toggle pengecualian admin & blokir `.apk`.
- **Verifikasi (*terbukti live di VPS `7833b8a` & HP fisik `RMX3506` ARM64*, 23 Des 2026):**
  - *Terbukti di HP fisik (`app-arm64-v8a-release.apk` `1.48.0 / 82`, `adb install -r`):* unggah 2 gambar uji sintetis `2000×1500` JPEG melalui `CreatePostModal` → kompresi `react-native-compressor` (`A1`) + direct R2 upload + verifikasi magic-bytes R2 `POST /api/feed` (`B1`) + kuota harian (`B4`) sukses dan tampil berdampingan di Feed; `MediaViewerModal` menampilkan indikator `Foto 1 / 2` + panah kanan (`>`), swipe horizontal ke kiri berpindah mulus ke `Foto 2 / 2` + panah kiri (`<`) (`C2`); hapus postingan uji sukses; **0 crash & 0 error logcat**. Catatan manifest: `android:allowBackup="false"` juga sudah disinkronkan di `mobile/android/app/src/main/AndroidManifest.xml` lokal untuk build AAB rilis Play Console berikutnya.
  - *Tes otomatis:* Backend `go vet ./...`, `go build ./...`, 5 berkas uji baru, `TestOpenAPISpecCopiesInSync`, dan `store`/`feed`/`storage`/`app`/`api` (selain `TestE2E_Tahap4_SSRFAndDNSRebindingProtection` yang butuh DNS internet sandbox) PASS 100%; Frontend `npx tsc --noEmit && npm run build` (**22/22 rute Next.js**); Mobile `npx tsc --noEmit` (0 error) & `npm run test:unit` (**59/59 berkas uji lulus**).

### Pengarsipan Rencana Exclusive Group Live Streaming (V1) & Sinkronisasi Backlog (23 Desember 2026)

- Mengarsipkan seluruh berkas workspace `docs/plans/active/` (7 berkas) beserta spesifikasi `docs/plans/backlog/GROUP_LIVE_STREAMING.md` ke `docs/plans/archived/23-12-2026-group-live-streaming/` dan mereset `docs/plans/active/` ke status **Standby** (karena Fase 0.1–0.2, Fase 1–5, hardening 16 Des, keep-awake `3c60410`, dan persetujuan FGS `camera`/`microphone` Play Console pada rilis `81 / 1.47.1` telah tuntas).
- Menyelaraskan tautan silang dan status di `PROMPT.md`, `docs/plans/backlog/README.md`, `docs/domains/GROUP_LIVE_STREAMING.md`, dan `docs/OPERATIONS.md` (0 perubahan kode produksi).

### Fondasi Server-Driven UI Config & Manajemen Label Role Grup (`/admin/roles`) (21 Desember 2026)

- Memisahkan kode RBAC grup (`creator`, `admin`, `member`, dsb.) dari label tampilan agar perubahan teks/warna/visibilitas role (serta perluasan masa depan seperti tema chat & tema grup) dapat dikelola dari DB & Web Admin **tanpa perlu rebuild APK / update Play Console**:
  - **Backend (`store/group_role_labels.go`, `store/sql.go`, `api/role_labels_handler.go`, `api/media_handler.go`, `app/wire.go`, `app/router.go`, kedua salinan `openapi.yaml`):** tabel aditif `group_role_labels` (dengan kolom JSON `metadata` siap ekstensi, seed default `creator` = `"Creator"`, `admin` = `"Admin"`, `member` = `"Anggota"` tersembunyi), RAM cache TTL 5 menit + *instant invalidation* (0 query DB di `GET /api/config`), validasi ketat (`role_key` regex, sanitasi Unicode bidi-override, allowlist 7 varian WCAG AA, maks 30 role, proteksi hapus role inti, `MaxBytesReader` 8 KB), dan endpoint khusus `wuzz_admin` (`GET|POST /api/admin/group-role-labels`, `PUT|DELETE /api/admin/group-role-labels/{roleKey}`, rate-limit 60/menit).
  - **Web Admin (`/admin/roles`, `AdminShell.tsx`, `lib/admin-api.ts`):** halaman tab-ready *"Label Role & Kustomisasi UI"* khusus `wuzz_admin` dengan pratinjau langsung Mode Terang & Gelap, edit label/varian/visibilitas, tambah role kustom, dan hapus role kustom berkonfirmasi.
  - **Mobile & Web (`mobile/src/services/appConfigStore.ts`, `frontend/lib/appConfigStore.ts`, `groupBubble.ts`, `MessageBubble.tsx`, `ChatScreen.tsx`, `GroupInfoScreen.tsx`, `App.tsx`, `globals.css`):** pusat store *server-driven UI config* (`GET /api/config`, hidrasi 0ms dari `FileSystem`/`localStorage` cache, throttle refresh 5 menit, `AbortController` 10 dtk, forward-compatible untuk tema masa depan), mendukung 7 varian WCAG AA secara serentak di bubble chat grup maupun Info Grup.
- **Verifikasi (*terbukti live di VPS produksi & HP fisik `RMX3506` ARM64*, 21 Des 2026):**
  - *Terbukti live:* backend `ad382fa` dideploy ke VPS (`GET https://chat-api.wuzzhub.id/api/config` → `200 OK`, `config_version: "f0e42284ab1b7292"`, 3 seed role aktif); APK rilis terpasang via `adb install -r` pada Realme `RMX3506`, pengguna mengonfirmasi tampilan grup & sinkronisasi label role dari `/admin/roles` sesuai.
  - *Tes otomatis:* Backend `go vet`/`go build`/`TestGroupRoleLabelStore_CRUDValidationAndCache`/`TestRoleLabelsHandler_RBACConfigSyncAndCRUD`/`TestOpenAPISpecCopiesInSync`/`internal/app/...` & YAML `openapi.yaml` (129 paths) PASS 100%; Web `tsc` 0 error & `npm run build` (**21/21 rute Next.js**); Mobile `tsc` 0 error & `npm run test:unit` (**56/56 berkas uji lulus**).

### Redesign Tampilan Percakapan Grup Ala WhatsApp + Sentuhan WuzzChat (Mobile, Web & Backend Enrichment) (20 Desember 2026)

- Meredesain tampilan percakapan **Grup (`grp_`) & Sub-grup/Forum (`sub_`)** di Mobile & Web tanpa mengubah tampilan chat 1-on-1 (DM):
  - **Backend (`store/store.go`, `store/sql.go`, `messaging/infra/sql_repository.go`, `ws/message.go`, `ws/client.go`, `ws/handler.go`, `ws/hub.go`, `api/auth_handler.go`, kedua salinan `openapi.yaml`):** menambah 4 field JSON opsional aditif (`avatar_url`, `is_verified`, `sender_username`, `sender_role`) lewat `LEFT JOIN` pada subquery luar riwayat (`GetRoomHistoryForUser`, `GetRoomHistorySince`, `GetRoomHistoryBefore`, maks 50–100 baris, 0 migrasi DB), pewarisan role grup induk untuk sub-grup, broadcast live WS (dengan cache role 1 menit & refresh instan `UpdateClientProfile` saat profil diubah), serta `sender_role` kosong khusus DM.
  - **Mobile (`src/utils/groupBubble.ts`, `src/components/MessageBubble.tsx`, `src/components/Avatar.tsx`, `src/screens/ChatScreen.tsx`, `src/context/MessageContext.tsx`, `src/api/types.ts`):** foto profil kiri-atas `32dp` dengan ring peran WuzzChat (`Pembuat` amber, `Admin` Wuzz Azure, role kustom ungu, anggota netral), grouping pesan beruntun `≤ 5 menit` (spacer sejajar + jarak rapat + sudut bubble berklaster), header nama berwarna + `VerifiedBadge` + pil badge role dinamis (mendukung role kustom masa depan tanpa ubah UI), ketuk foto/nama membuka `UserProfileScreen`, dukungan avatar `emoji:` & reset galat gambar pada `Avatar.tsx`, serta fallback instan dari `groupDetails.members`/`parentGroupDetails.members`.
  - **Web Frontend (`frontend/lib/groupBubble.ts`, `frontend/lib/types.ts`, `frontend/app/chat/ChatWindow.tsx`, `frontend/app/chat/MessageBubble.tsx`, `frontend/app/globals.css`):** menyelaraskan avatar foto asli + ring peran, header dalam bubble dengan `VerifiedBadge` + pil role dinamis, grouping beruntun `≤ 5 menit`, dan klik foto/nama membuka `ContactProfileModal` (responsif desktop & mobile web).
- **Verifikasi (*tes saja*, di `dev`, belum dideploy VPS / belum diuji di HP fisik):**
  - Backend: `go vet ./...`, `go build ./...`, `TestSQLMessageStore_GroupSenderMetadataEnrichment`, `TestOpenAPISpecCopiesInSync`, serta paket `store`, `ws`, `messaging`, `group` PASS 100%.
  - Mobile: `npx tsc --noEmit` (0 error) & `npm run test:unit` (**56/56 berkas uji lulus**, termasuk `group-bubble.test.js` & `bubble-palette-contrast.test.js`).
  - Web Frontend: `npx tsc --noEmit` (0 error) & `npm run build` (**20/20 rute Next.js** lulus).
- Dokumen sinkron: `docs/domains/GROUP_FORUM.md`, `docs/progress/{BACKEND,MOBILE,FRONTEND}.md`, `docs/PROGRESS.md`, dan kedua salinan `openapi.yaml`.

### Hardening Keamanan & Stabilitas Klien Mobile + Web (Chat, Calling, Media & E2EE) — Fase 2 Batch M1–M3 (20 Desember 2026)

- Menutup seluruh temuan klien Mobile & Web Frontend pasca-audit (3 batch: **M1 Chat 1-on-1 & Presence**, **M2 Voice Calling & LiveKit**, **M3 Media & E2EE Klien**, 0 perubahan backend sehingga VPS tetap memakai Fase 1 `1bfcb31`):
  1. **Batch M1 — Chat 1-on-1 & Presence Real-Time (`mobile/src/screens/ChatScreen.tsx`, `MessageContext.tsx`, `ChatListItem.tsx`, `RecentChatsScreen.tsx`, `websocket.ts`, `utils/messageStatus.ts`, `utils/historyMerge.ts`, `MessageBubble.tsx`):** menutup bug *"selalu online"* DM via `peer_online` + event WS `presence`/`room_users`; transisi status pesan monotonik (`sending < sent < delivered < read`) + ACK error/timeout 15 dtk → status `failed` dengan tombol kirim ulang (WCAG-compliant); guard zombie-socket + reconnect foreground instan; reset `roomAESKeyRef`/`peerPublicKey` saat ganti room; fail-closed E2EE saat kirim/edit; perbaikan hapus reaksi terakhir & sinkronisasi `loadOlderMessages`/`reconcileHistory`.
  2. **Batch M2 — Panggilan Suara & Regresi LiveKit (`mobile/App.tsx`, `callAudioManager.ts`, `CallContext.tsx`, `LiveContext.tsx`, `services/mediaSessionGuard.ts`, `webrtcService.ts`, `notificationBackgroundTask.ts`, `notificationService.ts`, `utils/callLifecycle.ts`, `ActiveCallOverlay.tsx`):** `registerGlobals({ autoConfigureAudioSession: false })` cegah LiveKit membajak routing earpiece; counter generasi `audioSessionGen` + `skipStopFgs` agar cleanup lama tidak mematikan `OngoingCallService` panggilan baru; mutual exclusion Call ↔ Group Live (`mediaSessionGuard`); tolak push panggilan usang (>65 dtk) + ID notifikasi unik per panggilan agar panggilan ke-2 bisa diketuk; isolasi event WS per room aktif + timeout dering 45 dtk + pemulihan `OfferSDP` cold-start + teardown saat logout/`4001`; hapus SDP palsu `0.0.0.0`.
  3. **Batch M3 — Media & E2EE Klien Mobile + Web (`mobile/src/api/media.ts`, `mediaCache.ts`, `MediaViewerModal.tsx`, `MessageBubble.tsx`, `crypto.ts`, `AuthContext.tsx`, `keyTransfer.ts`, `DeviceTransferModal.tsx`; `frontend/lib/crypto/keyTransfer.ts`, `app/chat/DeviceTransferModal.tsx`, `app/transfer/page.tsx`, `app/chat/page.tsx`, `app/chat/MessageBubble.tsx`):** streaming upload dari disk via `FileSystem.createUploadTask(..., BINARY_CONTENT)` + timeout 60/180 dtk & early abort pada `uploadVideo`; hapus file target sebelum `moveAsync` (anti-crash iOS); `expo-sharing` untuk share URI `file://` di Android; kartu lampiran dokumen (`isDocument`); **Zero-Knowledge Key Transfer sejati** memisahkan `sessionToken` (lookup server) dan `wrappingKey` (client-only di `#k=<wrappingKey>` / `<token>.<k>`, kompatibel mundur legacy); `clearCryptoMemoryCaches()` menol-kan byte kunci AES di RAM saat logout/`4001`/reset/hapus akun; nonaktifkan `LinkPreviewCard` pada DM/E2EE (Mobile + Web); enkripsi `reply_to.content` di wire & dekripsi riwayat (Mobile + Web); serta enkripsi edit DM & dekripsi live `message_edited` (Web + Mobile).
- **Verifikasi:**
  - *Tes saja:* `cd mobile && npx tsc --noEmit` (0 error) & `npm run test:unit` (**55/55 berkas uji lulus**, termasuk `message-status.test.js`, `call-hardening.test.js`, `key-transfer-zk.test.js`); `cd frontend && npx tsc --noEmit && npm run build` (0 error, **20/20 rute Next.js**).
  - *Terbukti di HP fisik (`RMX3506` ARM64 APK rilis + live VPS + CLI peer):* header DM `Offline · 🔒 E2EE` → `Online · 🔒 E2EE` → `Offline · 🔒 E2EE` real-time; stabilitas header saat keyboard virtual terbuka; pesan + URL di DM terenkripsi `e2ee:v1:...` di wire tanpa `LinkPreviewCard`; `reply_to.content` tersimpan terenkripsi `e2ee:v1:...` di server & terdekripsi pasca-reopen; kartu dokumen (`qa-wuzz-dokumen-uji.txt`) tampil & membuka `ChooserActivity` Android; panggilan suara WebRTC 46 detik (`2.196.960` frame, `underrun count: 0`, earpiece default, tetap bersuara saat layar redup dekat telinga, 0 service `OngoingCallService` nyangkut pasca-tutup, 0 crash `logcat -b crash`).
  - *Belum teruji di perangkat fisik:* pengujian 2 HP dengan APK baru yang sama via Play Internal Testing (termasuk panggilan ke-2 background, mutual exclusion Group Live fisik, dan QR transfer `#k=` lintas perangkat fisik).
- Dokumen sinkron: `docs/progress/MOBILE.md`, `docs/progress/FRONTEND.md`, `docs/domains/{MESSAGING_CHAT,WEBRTC_CALLING,MEDIA_LIFECYCLE,AUTH_SESSION}.md`, `docs/SECURITY_AND_PERFORMANCE.md`, `PROMPT.md`.

### Keamanan & Stabilitas Calling WebRTC + Presence Real-Time — Batch B4 (20 Desember 2026)

- Menutup seluruh 5 klaster temuan panggilan WebRTC & presence backend (**Fase 1 Backend-Only 100% tuntas**, kompatibel APK `1.47.1` tanpa rebuild, di branch `dev`, belum dideploy ke VPS):
  1. **FCM Anti-Hapus Token & Cold-Start Recovery (`push/fcm.go`, `ws/hub.go`, `ws/client.go`):** error `INVALID_ARGUMENT` ukuran payload tidak lagi menghapus token FCM valid; batas 3.500 byte di `buildFCMData`; Android `ttl: "60s"` untuk panggilan; pemulihan `OfferSDP` >3.500B lewat WS `onJoin` (TTL 60 dtk).
  2. **Blokir Group Call & Rate Limit Signaling (`ws/client.go`):** tolak panggilan di `grp_*`/`sub_*` + rate limit 30 sinyal/5 detik per koneksi.
  3. **Blokir Panggilan Akun Terblokir (`connection/service.go`):** `PrivacyCallChecker` menolak `StatusBlocked` dua arah pada akun publik & privat secara *fail-closed* (1 query `FindConnection`).
  4. **Pembersihan `activeCalls` & Optimasi Push Panggilan (`ws/hub.go`, `push/push.go`):** caller disconnect membersihkan panggilan `ringing` + kirim `call_end`/`NotifyCallCancelled`; `call_busy` menghapus `activeCalls`; cegah `call_answer` menghidupkan ulang panggilan batal; 1 query `GetConversationMemberIDs` + bersihkan `lastCallPushTime` usang + skip caller pada push batal.
  5. **Presence Real-Time Zero-DB (`ws/message.go`, `ws/hub.go`, `store/user_store.go`, `api/chat_handler.go`, `openapi.yaml`):** `Hub.IsUserOnline` + field aditif `peer_online` di `GET /api/conversations` + event WS `presence` untuk room DM aktif pada tenant yang sama (**0 query DB**).
- **Verifikasi (*tes saja*, SQLite):** `go vet ./...`, `go build ./...`, `internal/push/...`, `internal/connection/...`, `internal/ws/...`, `internal/api` (`OpenAPI|Chat|Connection`), dan validasi YAML `openapi.yaml` (127 paths) PASS 100%. Dokumen sinkron: `WEBRTC_CALLING.md`, `MESSAGING_CHAT.md`, `SECURITY_AND_PERFORMANCE.md`, `docs/progress/BACKEND.md`, dan kedua salinan `openapi.yaml`.

### Stabilitas Chat 1-on-1, Receipts, Ghost Socket & Push — Batch B3 (20 Desember 2026)

- Menutup seluruh 7 klaster temuan kritis/tinggi stabilitas chat 1-on-1, WebSocket Hub, dan Push (100% backend Go di branch `dev`, kompatibel APK `1.47.1` tanpa rebuild, belum dideploy ke VPS):
  1. **Scoped `MarkUserMessagesAsDelivered` (`store/sql.go`):** membatasi update `sent → delivered` khusus percakapan anggota (`conversation_members`).
  2. **Perbaikan `isPeerOnline` (`ws/client.go`):** membandingkan `peerC.ID != c.ID` (bukan `SessionKey`), mencegah pesan ke peer offline ditandai `delivered`.
  3. **Penutupan *Ghost Socket* (`ws/hub.go`):** `Unregister` memverifikasi pointer identity (`existing == c`, `devs[devKey] == c`) pada reconnect perangkat sama; `Register` menutup channel & menyiarkan `room_users` koneksi yang diganti.
  4. **Persist-First & Anti-Duplikat (`ws/client.go`, `ws/hub.go`, `store/sql.go`, `store/memory.go`):** `onMessage` menyimpan ke DB terlebih dahulu (`SaveWithResult`, timeout 5 dtk + `RowsAffected()`) sebelum dedup/broadcast/ACK; gagal DB membalas `ACK error` agar retry aman.
  5. **Anti-Stall Hub (`ws/hub.go`, `ws/client.go`):** `getRoomMembers` dipanggil di luar `h.mu.RLock()` dengan cache ber-TTL 5 menit (maks 5.000 entri).
  6. **Optimasi & Privasi Push (`push/push.go`, `store/user_store.go`, `ws/hub.go`):** 1 query `GetConversationMemberIDs` (hapus N+1), hormati `onlineUserIDs`, masker body DM, dan propagasi `TenantID` + anti-regresi pada delivery callback.
  7. **Receipt Monotonik, Conversations & Edit/Search (`ws/client.go`, `store/user_store.go`, `store/sql.go`, `messaging/service.go`, `api/chat_handler.go`):** tolak downgrade `read → delivered` & *self-receipt*, `sendRoomHistory` sebelum `MarkRoomMessagesAsRead`, tidak memotong `reply_to.content` `e2ee:`, pisah rate limit `typing`, kecualikan `deleted_for_users`/`is_deleted`/`server` di daftar chat & pencarian, serta hardening `EditMessage`.
- **Verifikasi (*tes saja*, SQLite):** `go vet ./...`, `go build ./...`, `internal/ws/...`, `internal/push/...`, `internal/messaging/...`, `internal/store`, dan `internal/api` (`Chat|Forward`) PASS 100%. Dokumen sinkron: `MESSAGING_CHAT.md`, `SECURITY_AND_PERFORMANCE.md`, `docs/progress/BACKEND.md`.

### Audit Keamanan Media & Cloudflare R2 — Batch B2 (20 Desember 2026)

- Menutup seluruh 5 klaster temuan keamanan & siklus hidup media backend (100% backend Go di branch `dev`, kompatibel APK `1.47.1` tanpa rebuild, belum dideploy ke VPS):
  1. **Anti-Bypass Kuota 5 GB R2 (`api/media_handler.go`, `storage/r2_storage.go`):** mewajibkan `file_size > 0` untuk seluruh signed upload + selalu menandatangani `content-length` pada SigV4, serta menegakkan awalan `video/` untuk `.mp4`/`.mov`/`.m4v` (dan `.webm` non-audio).
  2. **Anti-Penghapusan Media Terpakai di `PurgeWorker` (`store/media_release.go`, `storage/purge_worker.go`, `app/wire.go`):** menambah `IsReferencedElsewhere` (1 query cek pesan forward aktif, avatar user/grup, `feed_posts.media_urls`, & `OwnsURL`) sebelum hapus fisik, loop batch, serta fail-safe bila delete gagal tanpa antrean.
  3. **Anti-Path Traversal (`storage/local_storage.go`):** validasi containment `filepath.Abs` + `filepath.Rel` di `LocalStorage.Delete`.
  4. **Anti-Stored XSS Origin R2 (`api/upload_security.go`, `api/media_handler.go`):** memblokir `.svg`/`.svgz`/`.xml` dkk. serta menegakkan allowlist MIME `isAllowedUploadMIME` berbasis `mime.ParseMediaType`.
  5. **Hardening Siklus Media (`api/media_handler.go`, `store/account_eraser.go`, `storage/supabase_storage.go`):** blokir *self-ACK* pengirim di `/api/media/ack`, hapus log nama file mentah, filter `OwnsURL` + proteksi avatar grup & Feed di `SQLAccountEraser`, serta `json.Marshal` pada bulk delete `SupabaseStorage`.
- **Verifikasi (*tes saja*, SQLite):** `go vet ./...`, `go build ./...`, `internal/storage/...`, `internal/store` (`Media|Account|Erase`), `internal/api` (`Media`), dan `internal/app/...` PASS 100%. Dokumen sinkron: `MEDIA_LIFECYCLE.md`, `SECURITY_AND_PERFORMANCE.md`, `docs/progress/BACKEND.md`.

### Audit Keamanan & Privasi Kritis Backend — Batch B1 (20 Desember 2026)

- Menutup seluruh 4 klaster temuan kritis keamanan & privasi backend (100% backend Go di branch `dev`, kompatibel APK `1.47.1` tanpa rebuild, belum dideploy ke VPS):
  1. **Anti-Exfiltrasi AI Memory 4-Lapis (`group/service.go`, `store/sql_group_store.go`, `store/memory_store.go`, `group/infra/forum_context_source.go`, `api/group_handler.go`):** menolak `dm_*`, grup induk tanpa `parent_id`, room `is_e2ee`, dan subgrup milik grup/tenant lain secara *fail-closed*, menyaring konten `e2ee:`, serta meneruskan `r.Context()` & HTTP `404`.
  2. **Anti-IDOR Messaging & Eliminasi Double-Save (`messaging/service.go`, `api/chat_handler.go`, `ws/hub.go`, `ws/client.go`, `store/sql.go`):** verifikasi keanggotaan room sumber pada `ForwardMessage` + flag `SkipPersist` (hemat 1 RTT Supabase ±171 ms per target room), `ToggleReaction` terikat `room_id` dalam transaksi `FOR UPDATE`, serta cek keanggotaan + pemetaan `403`/`404` eksplisit pada `DeleteMessage`.
  3. **DM `is_e2ee = TRUE` & Pertahanan Moderasi (`store/user_store.go`, `store/sql.go`, `store/moderation_store.go`):** DM baru selalu menyimpan `is_e2ee = TRUE` + backfill idempoten di `autoMigrate`; moderasi menolak baca/hapus pesan DM meskipun `is_e2ee = FALSE`.
  4. **Validasi P-256 JWK, Atomic Key Update & Hardening Transfer Kunci (`api/auth_handler.go`, `store/user_store.go`, `store/transfer_store.go`, `api/transfer_handler.go`, `app/router.go`):** validasi *on-curve* P-256 (`d == ""`), transaksi `FOR UPDATE` + kenaikan `key_version`, penutupan *state oracle* & pembersihan instan `encrypted_bundle = ''` pada `ConsumeTransferSession`, batas payload, serta rate limit endpoint `public-key` & `transfer/*`.
- **Verifikasi (*tes saja*, SQLite):** `go vet ./...`, `go build ./...`, dan seluruh unit/regression test B1 (`internal/group/...`, `internal/messaging/...`, `internal/ai/...`, `internal/memory/...`, `internal/ws`, `b1_security_test.go`, `auth_e2ee_test.go`, `chat_handler_forward_test.go`, `multi_device_*`, `transfer_handler_test.go`, `moderation*`) PASS 100%. Dokumen sinkron: `AUTH_SESSION.md`, `MESSAGING_CHAT.md`, `SECURITY_AND_PERFORMANCE.md`, `docs/progress/BACKEND.md`.

### Audit & Hardening Anti-Fraud Mekanisme Star, Play Billing & Live Monetization (20 Desember 2026)

- Menutup seluruh 8 temuan audit keamanan anti-fraud Star (100% backend Go di branch `dev`, belum dideploy ke VPS, tanpa perubahan mobile/frontend):
  1. **Jaring Pengaman Kartu Uji Play (`PLAY_TEST_PURCHASE_ALLOWLIST`):** pembelian Google Play dengan `IsTest=true` bawaan ditolak (`403 test_purchase_disabled`, *fail-closed*) kecuali username/userID terdaftar di env allowlist (`config.go`, `playbilling/service.go`, `stars_handler.go`, `wire.go`).
  2. **Anti-Race `VoidPlayPurchaseDetailed` (`stars_play.go`):** mengunci `star_escrows` → `star_wallets` (`lockWalletForUpdate`, `FOR UPDATE` di Postgres) secara deterministik agar void paralel tidak pernah gagal `ErrInsufficientStars` atau deadlock.
  3. **Anti-Race Pelunasan `star_debts` (`stars_escrow.go`, `stars_play.go`):** menyatukan pelunasan utang lewat `repayDebtWithActorTx` (`FOR UPDATE` + `UPDATE ... WHERE amount >= ?`).
  4. **Guard Kursor Voided Sweep (`playbilling/service.go`):** kursor tidak dimajukan bila sapuan mencapai batas `maxVoidedPages` dengan `nextPageToken != ""`.
  5. **Anti-TOCTOU `star_debts` & Optimasi Round-Trip (`stars.go`, `stars_escrow.go`, `live_monetization.go`):** menyatukan pemotongan saldo + verifikasi `star_debts == 0` lewat `applySpendNoDebtTx` di dalam transaksi pada seluruh 5 jalur belanja Star (hemat ~171 ms RTT Supabase Seoul karena menghapus query ganda).
  6. **Anti-Fraud Live & Disputed Earnings:** melarang *self-gifting* oleh Creator/Host (`403 self_gift_forbidden`), mencabut tiket Live (`live_session_tickets`) saat pembelian Play di-void, dan tidak menjumlahkan baris `disputed` ke `AmountMinor` di `StarsReceived`.
  7. **Tutup IDOR `GET /api/groups/{id}/paid`:** dibatasi khusus `creator`/`admin` grup dalam 1 query `LEFT JOIN` (`RequireGroupPaidViewer`, hemat 1 round-trip DB).
  8. **Batas Input & Isolasi Tenant:** `Idempotency-Key` `1..100` karakter di semua jalur Star/Live, batas atas `LiveGift.PriceStars ≤ 100.000` & `Play LineItem.Quantity ≤ 100`, serta `RequireStarsTenant` di gerbang atas `HandleAdmin` & `/api/me/stars/packages`.
- **Verifikasi (*tes saja*):** `go vet ./...`, `go build ./...`, serta seluruh unit/concurrency test `store`, `playbilling`, `live`, `shared/config`, dan `api` (`TestStars|TestLive|TestOpenAPI|TestCreatorApplication` 17/17 PASS). Dokumen sinkron: `STARS_WALLET.md`, `GROUP_LIVE_STREAMING.md`, `OPERATIONS.md`, `docs/progress/BACKEND.md`.

### Keep Screen On Android Selama Sesi Live Streaming (16 Desember 2026)

- Menambahkan mekanisme menjaga layar HP tetap menyala selama sesi *Exclusive Group Live Streaming* berlangsung (berlaku untuk Host/streamer, tamu panggung, maupun seluruh penonton) tanpa menambah library maupun izin Android baru (ikut di build APK/AAB berikutnya):
  - **Native Android (`mobile/plugins/android-live-service/LiveForegroundModule.kt`, sinkron ke `mobile/android/`):** menambahkan `@ReactMethod fun setKeepScreenOn(enabled: Boolean)` menggunakan `WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON` (`addFlags`/`clearFlags`) pada UI thread + pelepasan otomatis pada `invalidate()` (0 izin `WAKE_LOCK` tambahan).
  - **Mobile JS (`liveForegroundService.ts`, `LiveRoomScreen.tsx`):** mengaktifkan `setKeepScreenOn(true)` selama `session.status === 'live'` dan `!endedReason`, lalu melepas otomatis saat keluar ruang Live atau saat sesi dijeda/berakhir.
- **Verifikasi:** `cd mobile && npx tsc --noEmit` (0 error) & `npm run test:unit` (**52/52 berkas lulus**, termasuk verifikasi `FLAG_KEEP_SCREEN_ON` & 0 izin `WAKE_LOCK` pada `live-fgs-plugin.test.js`).

### Perbaikan Wiring Komentar Live Streaming + Hardening Keamanan & Optimasi Performa (16 Desember 2026)

- Memperbaiki bug komentar Live Streaming yang tidak muncul di layar streamer maupun penonton sekaligus mengeraskan keamanan dan memangkas beban database pada jalur WebSocket `live_chat_message` (100% backend Go, langsung aktif di APK `1.47.1 (81)` setelah deploy VPS tanpa perlu rebuild APK):
  - **Perbaikan Wiring (`backend/internal/app/wire.go`):** memindahkan registrasi `hub.SetLiveChatValidator(...)` ke setelah `app.Hub = hub` (sebelumnya dijalankan saat `app.Hub` masih `nil`, sehingga setiap komentar ditolak dengan `"Live chat belum tersedia"`).
  - **Optimasi Performa (`backend/internal/store/live_store.go`, `backend/internal/live/stage_service.go`):** menambahkan `GetLiveChatAuthSnapshot(ctx, liveID, userID)` dengan **1 query SQL berindeks PK** (menggabungkan `live_sessions`, `conversation_members`, `live_session_bans`, `live_session_tickets`, dan `users`), memangkas 5 round-trip DB menjadi 1 (~80% hemat beban Supabase & ~5× lebih cepat).
  - **Hardening Keamanan (`stage_service.go`, `live_events.go`, `monetization_service.go`):** menambahkan rate-limit burst pra-DB (`allowLiveChatAttempt`, maks 15 percobaan/10 dtk per user lintas semua `liveID` anti spam/DB exhaustion), sanitasi teks (`sanitizeLiveChatContent`: lipat newline/tab anti *vertical flood*, buang kontrol & Unicode *bidi override*, maks 300 rune), batas panjang `liveID ≤ 64`, serta masking error internal DB agar tidak bocor ke klien WebSocket.
- **Verifikasi:** `go vet ./...`, `go build ./...`, dan `go test ./...` PASS 100% — termasuk regression test end-to-end baru `TestLiveChat_FullAppWiringEndToEnd` (`internal/app/live_chat_wiring_test.go`), `TestLiveChatMessage_InternalErrorMaskedAndOversizedLiveIDRejected` (`internal/ws/live_events_test.go`), serta anti-DoS pra-DB di `internal/api/live_stage_test.go`. Rincian: `SECURITY_AND_PERFORMANCE.md`.

### Redesain UI/UX & Pengerasan Keamanan/Performa Web Admin Dashboard (`/admin/*`) (16 Desember 2026)

- Meredesain total seluruh 8 halaman Web Admin Dashboard (`frontend/app/admin/*`, `frontend/lib/admin-api.ts`, `frontend/next.config.ts`) dengan tema Dark default + toggle Light, navigasi sidebar desktop (`256px`) & slide-over drawer mobile (`≤ 960px`), tanpa perubahan backend Go maupun aplikasi mobile:
  - **Komponen & Design System Baru:** `AdminIcons.tsx` (ikon SVG vektor), `AdminThemeToggle.tsx` (sinkron antar-tab `localStorage`), `AdminConfirmDialog.tsx` (dialog konfirmasi `<dialog>` native dengan fokus aman pada tombol Batal untuk aksi destruktif), serta `admin.css` terisolasi (`.adm-root`, `max-width: 1180px`, modern switches, sticky unsaved save bar, skeleton, dan empty state).
  - **Halaman Overview (`/admin`) & Penyelarasan Modul:** mengganti redirect `/admin` menjadi halaman Ringkasan KPI 1× muat (**0 auto-polling**); merombak `/admin/live` & `/admin/stars` dengan **lazy-load per tab** (memangkas query awal `/admin/stars` dari 6 request ke 1 request) dan sticky save bar; menyelaraskan `/admin/reports`, `/admin/reports/[id]`, `/admin/users`, `/admin/users/[id]`, `/admin/plans`, dan `/admin/staff`.
  - **Hardening Keamanan:** menambahkan header HTTP khusus `/admin/:path*` (`Cache-Control: no-store, max-age=0`, `Referrer-Policy: no-referrer`, `X-Robots-Tag: noindex, nofollow`) di `next.config.ts`, `AbortSignal` eksternal pada `adminFetch`, serta pemeriksaan kedaluwarsa sesi saat `visibilitychange` di `AdminShell.tsx`.
- **Verifikasi:** `cd frontend && npx tsc --noEmit` (0 error), 5/5 unit test `scripts/test/*.cjs` PASS, `npm run build` (**20/20 route** lulus), dan `cd backend && go test ./internal/live` ok. Rincian keamanan & performa: `SECURITY_AND_PERFORMANCE.md`.

### Pembaruan Kebijakan Privasi & Syarat Layanan untuk Persiapan Google Play (`/privacy` & `/terms`) (16 Desember 2026)

- Menyelaraskan dokumen legal web (`frontend/app/privacy/page.tsx`, `frontend/app/terms/page.tsx`, `frontend/lib/legal.ts` → `LEGAL_EFFECTIVE_DATE = 16 Desember 2026`) sebelum pengajuan build AAB dengan Foreground Service `camera` + `microphone` ke Google Play Console:
  - Menjelaskan penggunaan izin **Kamera** & **Mikrofon** untuk Siaran Langsung Grup (`LiveBroadcastService`) dan panggilan suara latar belakang (`OngoingCallService`), serta menegaskan video/audio siaran tidak direkam dan *live chat* bersifat *ephemeral*.
  - Menambahkan pemroses media real-time (*saat ini LiveKit*), menyelaraskan penyimpanan media ke **Cloudflare R2** + basis data **Supabase**, menghapus kalimat duplikat Creator, dan memperluas Bagian `5a` Syarat Layanan untuk tiket, Gift Star, jeda sesi oleh Host, serta moderasi siaran.
- **Verifikasi:** `cd frontend && npm run build` **lulus 20/20 route** (0 error).

### Audit & Pengerasan Security + Optimasi Performa Exclusive Group Live Streaming (16 Desember 2026)

- Menutup seluruh temuan audit Security & Performance untuk fitur *Exclusive Group Live Streaming* (0 Critical/High, seluruh temuan Medium/Low selesai):
  - **Backend Security (`router.go`, `live_store.go`, `live_store_test.go`):** menambahkan rate limiter pada `/api/groups/*/lives*` (60/mnt per user) dan `POST /api/webhooks/livekit` (180/mnt per IP anti *JWT verify CPU flood*), serta validasi skema `https://` pada `LiveGift.AssetURL` (anti `javascript:`/`data:` URI).
  - **Backend Performance (`sql.go`, `live_store.go`, `service.go`, `livekit_provider.go`):** menambahkan index `idx_live_sessions_media_room` pada `live_sessions(media_room_name)` untuk lookup webhook O(log n), cache in-memory 15 dtk pada `LiveStore.GetSettings()` dengan auto-invalidasi di `UpdateSettings()`, throttling sapuan `ListExpiredPausedSessions` & idle `ListLiveSessions` tiap 5 menit (hemat >98% query Supabase saat idle), serta drain `resp.Body` di `LiveKitProvider.callTwirp` agar koneksi HTTP/2 & Keep-Alive dipakai ulang.
  - **Mobile Security & Performance (`LiveBroadcastService.kt`, `LiveRoomScreen.tsx`, `LiveMediaViewport.tsx`):** menambahkan `NotificationCompat.VISIBILITY_PRIVATE` pada FGS kamera/mikrofon, `BackHandler` Android untuk mencegah Host keluar mendadak tanpa sheet Jeda/Akhiri, serta isolasi `<LiveDurationTimer>` + `React.memo(LiveMediaViewport)` untuk menghilangkan re-render 1 detik penuh.
- **Verifikasi (*tes saja*):** Backend `go vet` & seluruh tes Live/OpenAPI (`internal/live`, `internal/store`, `internal/ws`, `internal/worker`, `internal/app`, `internal/api`) PASS 100%; Mobile `npx tsc --noEmit` & `npm run test:unit` (52/52 berkas lulus); Frontend `npm run build` (20/20 route) PASS. Rincian: `SECURITY_AND_PERFORMANCE.md`.

### Perbaikan Uji Nyata Live Streaming — Parsing `numParticipants` Webhook & Sinkronisasi Real-Time Mobile (16 Desember 2026)

- Memperbaiki 2 temuan dari pengujian nyata *Exclusive Group Live Streaming* di perangkat Android (`Realme RMX3506` + LiveKit Cloud `wuzz-chat-live`):
  - **Backend Go (`backend/internal/live/livekit_provider.go`, `livekit_provider_test.go`):** mendukung field ProtoJSON *camelCase* `"numParticipants"` dari LiveKit Cloud (dengan fallback `"num_participants"`) agar jumlah penonton aktif dan puncak penonton pada kartu rekap tercatat akurat.
  - **Mobile React Native (`LiveMediaViewport.tsx`, `LiveRoomScreen.tsx`, `LiveContext.tsx`, `ChatScreen.tsx`, `liveSession.ts`):** menampilkan hitungan penonton instan dari `useParticipants()` saat media tersambung (`computeLiveViewerDisplayCount`), memastikan WS `joinRoom(group_id)` di `LiveRoomScreen`, auto-refresh `/api/live/config` saat `AppState` kembali aktif (throttle 15 dtk), serta auto-sync kartu rekap grup saat event `live_ended` tiba.
- **Verifikasi (*tes saja*):** Backend `go vet` & unit/integration test Live (`TestLiveKitProvider_VerifyWebhookCamelCaseProtoJSON`, `internal/live`, `internal/store`, `internal/ws`, `internal/worker`, `internal/app`) PASS; Mobile `npx tsc --noEmit` (0 error) & `npm run test:unit` (52/52 berkas lulus); Frontend `npm run build` (20/20 route) PASS.

### Exclusive Group Live Streaming V1 — Fase 0.1–0.2 & Fase 1–5 (Backend, Web Admin `/admin/live`, Mobile SDK LiveKit, LiveKit Cloud & Dashboard) (14–15 Desember 2026)

- Mengimplementasikan penuh fondasi lintas-stack **Exclusive Group Live Streaming (V1)** khusus anggota grup (`grp_*`, tenant `'default'`, *fail-closed* bawaan `live_enabled=false`):
  - **Backend Go (Fase 1 & 2):** 8 tabel aditif `live_*`, `AdminPermissions.StartLive`, `LiveMediaProvider` (`LiveKitProvider` JWT HS256 + Twirp RoomService + Webhook SHA-256 tanpa dependency Go baru & `MockMediaProvider`), lifecycle `live` ⇄ `paused` (`DeleteRoom()` → 0% beban media) → `ended` + `LiveLifecycleWorker`, monetisasi Star atomik (`live_ticket`, `live_gift`, `live_paused_slot`, proteksi `star_debts > 0`, 100% `creator_earnings` ke `creator_id` pemilik grup), manajemen panggung (`max_stage_guests` atomik), moderasi Host (`mute_chat`, `kick`), live chat WS ephemeral (`TypeLiveChatMessage`, rate-limited), `GET /api/lives/dashboard` (kuota slot jeda + rincian per Host/Admin), `/api/admin/live/*`, dan sinkronisasi 2 salinan `openapi.yaml`.
  - **Web Admin (Fase 3):** `frontend/lib/adminLive.ts`, `frontend/app/admin/live/page.tsx` (3 tab: Pengaturan & Batas Dinamis, Katalog Gift CRUD, Monitor Sesi + Force End), tautan navigasi di `AdminShell.tsx`, dan `frontend/scripts/test/admin-live.cjs`.
  - **Mobile React Native & LiveKit SDK (Fase 0.2, 4 & 5):** mengganti `react-native-webrtc` → `@livekit/react-native-webrtc@150.2.0` + `@livekit/react-native@3.2.0` + `@livekit/react-native-expo-plugin@1.2.0` + `livekit-client@2.26.3` (`DEC-LIVE-07`, `webrtcService.ts` drop-in compatible untuk panggilan 1-on-1); `mobile/src/api/live.ts`, `src/utils/liveSession.ts`, `src/context/LiveContext.tsx`, komponen grup (`LiveBanner`, `CreateLiveModal`, `LiveTicketSheet`, kartu rekap di `SystemMessageRow`, toggle `start_live` di `GroupSettingsScreen`), `LiveRoomScreen` (header terisolasi di luar KAV, `<LiveKitRoom>` + `<VideoTrack>` + `AudioSession` di `LiveMediaViewport`, `GiftDrawer`, `GiftAnimationOverlay`, `StageControlSheet`), `LiveManagementScreen` + `HostReportCard` bergaya **Telegram Modern**, serta FGS Android kamera/mikrofon (`withAndroidLiveForegroundService.js`, `LiveBroadcastService`, pembersihan `io.livekit.reactnative.webrtc.MediaProjectionService` & `BLUETOOTH_ADMIN` `maxSdkVersion=30`).
  - **Media Plane & Kredensial (Fase 0.1):** Setup proyek LiveKit Cloud Free Tier (`wuzz-chat-live`) via `lk` CLI v3.0.1, service account key (`wuzzchat-backend`), webhook `https://chat-api.wuzzhub.id/api/webhooks/livekit`, panduan rotasi/maintenance di `docs/OPERATIONS.md`, `docs/domains/GROUP_LIVE_STREAMING.md`, `backend/.env.example`, serta catatan akses lokal gitignored di `docs/local/LIVEKIT_ACCESS.md`.
- **Verifikasi (*tes saja*):** Backend `go vet`, SQLite & PostgreSQL 16 nyata (`PG_TEST_ADMIN_DSN` — konkurensi tiket/gift/slot/stage + OpenAPI sync) PASS 100%; Frontend `admin-live.cjs` + `npm run build` (20/20 route) PASS 100%; Mobile `npx tsc --noEmit` + `npm run test:unit` (52/52 berkas lulus termasuk `live-session.test.js`, `live-fgs-plugin.test.js`, `call-lifecycle.test.js`); Koneksi & kredensial LiveKit Cloud (`lk --legacy-auth room list`) terverifikasi PASS. **Belum teruji:** build APK lokal & cek 16 KB ELF alignment, serta uji nyata 2 HP Android (Live video & regresi panggilan suara 1-on-1). Rincian: `domains/GROUP_LIVE_STREAMING.md`, `OPERATIONS.md`, `PLAY_STORE_MIGRATION.md`, `plans/active/HANDOVER.md`.

### Android Ongoing Call Foreground Service, Cold-Start WebRTC Calling & Audit Live Device (13 Desember 2026)

- Menyelesaikan masalah panggilan suara WebRTC Android yang ikut terputus saat layar HP mati dan masalah panggilan masuk dari notifikasi (aplikasi tertutup / cold-start) yang terjebak di *"Menyambungkan audio..."* tanpa perubahan backend VPS:
  - **Native Android `OngoingCallService`** (`mobile/plugins/withAndroidCallForegroundService.js`, `mobile/plugins/android-call-service/*.kt`, sinkron ke `mobile/android/` lokal): Foreground Service bertipe `microphone` (`exported="false"`, `stopWithTask="true"`, `START_NOT_STICKY`), notifikasi `VISIBILITY_PRIVATE` + `publicVersion` generik & tombol *Tutup Panggilan*, `PARTIAL_WAKE_LOCK`, `PROXIMITY_SCREEN_OFF_WAKE_LOCK`, dan routing `MODE_IN_COMMUNICATION` (prioritas Bluetooth/headset). Tanpa `setShowWhenLocked` dan tanpa `FLAG_KEEP_SCREEN_ON`.
  - **Fix Cold-Start Calling & Forensik Audio**: perbaikan regresi `.trim()` SDP RFC 4566 di `notificationTarget.ts` + normalisasi CRLF di `webrtcService.ts`, paralel `ensureConnected(6000)` + `createAnswer()` dengan `answerIceRef` sebelum `joinRoom → sendCallAnswer` di `CallContext.tsx`, pelepasan `AudioPlayer.remove()` + `toneGeneration` guard + urutan `stopOngoingCall()` di `finally` pada `callAudioManager.ts`, re-assert `MODE_IN_COMMUNICATION` saat media connected, WS room rejoin, durasi anti-reset dari `mediaConnectedAt`, dan Back button guard di `ActiveCallOverlay.tsx`.
  - **Catatan Play Console**: rilis berikutnya wajib mengisi deklarasi Foreground Service (`microphone`) di Google Play Console (`docs/PLAY_STORE_MIGRATION.md` bagian 2.1b).
- **Verifikasi (*terbukti*)**: `mobile` `npx tsc --noEmit` (0 error), `npm run test:unit` (**50/50 lulus** termasuk `call-lifecycle.test.js` & `notification-target.test.js`), audit live device di Realme `RMX3506` (`User 0`: panggilan layar mati & 2x cold-start dari notifikasi tersambung ~1,6 dtk, `underrun count: 0`, 0 WakeLock/FGS/Focus leak, IPC `exported=false` ditolak OS, 0 PII log, `FOR_COMMUNICATION = FORCE_NONE`), serta cek log VPS read-only (0 peringatan SDP > 3500 bytes). Rincian: `domains/WEBRTC_CALLING.md`, `progress/MOBILE.md`, `context/MOBILE.md`, `PLAY_STORE_MIGRATION.md`.

### Redesign Mobile Profil, Pengaturan & Edit Profil Bergaya Telegram Modern (13 Desember 2026)

- Menetapkan pola desain kanonik **Telegram Modern** sebagai aturan baku layar mobile baru/redesign (`.agents/AGENTS.md`, `mobile/DESIGN.md` bagian 9, `docs/context/MOBILE.md`, `PROMPT.md`) dan mengimplementasikannya pada 3 layar profil mobile (`SettingsScreen.tsx`, `UserProfileScreen.tsx`, `EditProfileModal.tsx`) tanpa perubahan backend/API:
  - Komponen baru `ProfileHeroBackdrop.tsx` (`react-native-svg` radial glow Light/Dark), ikon vektor `qr`/`key`/`contrast` + ikon brand media sosial (`instagram`, `youtube`, `linkedin`, `tiktok`), dan helper murni `utils/profileDraft.ts`.
  - `EditProfileModal.tsx` dirombak menjadi editor layar penuh bertingkat (*Utama* → *Info & Tautan Sosial* / *Privasi Interaksi*) dengan header di luar `KeyboardAvoidingView` dan input *inline borderless*.
  - `SettingsScreen.tsx` & `UserProfileScreen.tsx` menghilangkan kartu profil berkotak, menu dobel, dan 100% emoji mentah, diganti hero lega, ikon squircle vektor `GroupedSection`/`GroupedRow`, serta chip tautan sosial ringkas.
- **Verifikasi (*terbukti*)**: `mobile` `npx tsc --noEmit` (0 error), `npm run test:unit` (**49/49 lulus**, termasuk `profile-draft.test.js`), serta dipasang & diverifikasi pengguna di HP Android (`Realme RMX3506`, profil utama `User 0`). Rincian: `progress/MOBILE.md`, `mobile/DESIGN.md` bagian 9, `domains/PROFILE_IDENTITY.md`.

### Redesain UI/UX Mobile Bergaya Telegram & WhatsApp (13 Desember 2026)

- Redesain antarmuka klien mobile (`mobile/`) untuk menghilangkan kesan kotak-dalam-kotak (*box-in-box*) dengan sistem *Inset Grouped Sections* tanpa border keras, *hairline divider* ber-indent, *Hero Header*, dan *4 Quick-Action Tiles* yang mendukung penuh **Mode Gelap & Mode Terang**:
  - Komponen bersama baru `src/components/ui/GroupedList.tsx` (`GroupedSection`, `GroupedRow`, `QuickActionBar`, `QuickActionTile`).
  - Layar khusus baru `GroupSettingsScreen.tsx` (*Pengaturan & Izin Grup*: visibilitas Publik/Privat + `@username`, `Perlu Persetujuan Admin` + keterangan escrow, akses sheet *Grup Berbayar* & *Tautan Undangan*, daftar *Admin Grup*).
  - Redesain `GroupInfoScreen.tsx` (top bar transparan, hero header + badge Star, 4 quick-action tiles, kartu `PENGELOLAAN GRUP`, tab `Anggota | Media | Forum`, bottom sheet *flush bottom* untuk Grup Berbayar, Tautan Undangan, & Manajemen Anggota, auto-refresh `useFocusEffect`).
  - Redesain `UserProfileScreen.tsx` (hero avatar + verified, 4 quick-action tiles `Pesan`/`Telepon`/`Teman`/`Bagikan`, `@username` tap salin, Bio & tautan sosial, kartu E2EE, aksi merah lembut `Blokir`/`Laporkan`).
  - Penyeragaman `GroupPreviewModal.tsx` (*flush bottom sheet* dengan ringkasan biaya vs saldo Star + banner escrow), `PaidGroupSection.tsx`, `InviteLinkSection.tsx`, `SettingsScreen.tsx`, dan `StarsScreen.tsx`.
- **Verifikasi**: `npx tsc --noEmit` (0 error), `npm run test:unit` (48/48 lulus), `frontend` build (19/19), `backend` smoke test PASS, dan **terbukti** dipasang & diverifikasi pengguna di HP Android (`Realme RMX3506`, profil utama User 0). Rincian: `progress/MOBILE.md`.

### Grup Berbayar Terbuka (Publik & Privat), Permission Grup, Star Escrow, dan Anti-Fraud 4-Lapis (12–13 Desember 2026)

- Evolusi menyeluruh lintas **Backend Go**, **Web Admin (`/admin/stars`)**, dan **Mobile React Native** untuk menjadikan Star sebagai fondasi mata uang virtual universal:
  - **3 Kontrol Independen Grup Utama (`grp_`)**: Visibilitas (`is_public`: dicari vs tersembunyi), **Permission Grup** (`group_permissions.require_approval` + JSON extensible untuk izin anggota/admin + override per admin di `conversation_members.admin_permissions`), dan **Berbayar** (`paid_groups.enabled`, berlaku untuk Publik & Privat bagi seluruh pembuat grup yang lolos gerbang otomatis).
  - **Star Escrow (Opsi C)** (`star_escrows` + `EscrowExpiryWorker` 7 hari): menahan Star pembeli (`escrow_hold`) saat `require_approval=true`, capture ke `creator_earnings` saat disetujui admin, dan auto-refund (`escrow_refund` + `debt_repay`) saat ditolak, dibatalkan pembeli, kedaluwarsa, akun dihapus, atau blokir darurat kreator.
  - **Anti-Fraud 4-Lapis** pada voided Google Play (`VoidPlayPurchaseDetailed`): auto-cancel escrow `held`, refund melunasi `star_debts` dulu, auto-dispute `creator_earnings` `pending`, serta `auto_kick_on_void`.
  - **Fondasi Commerce Multi-Item**: penambahan kolom `item_type` & `item_id` (bawaan `'group_access'`) pada `star_ledger`, `star_escrows`, dan `creator_earnings` untuk kesiapan fitur Paid Media/item digital ke depan.
- **Rollout Aman (Cara 1)**: kedua sakelar baru (`open_creators_enabled=false`, `public_paid_groups_enabled=false`) bawaan mati di DB sehingga 100% kompatibel dengan APK produksi `1.46.0 (78)` & `1.46.1 (79)`.
- **Verifikasi (*tes saja*)**: PostgreSQL 16 nyata (`PG_TEST_ADMIN_DSN`) **22/22 tes lulus** (migrasi, konkurensi double-hold & cancel-vs-approve, account eraser, anti-fraud 4 lapis); backend Go SQLite/HTTP PASS; Web Admin `npm run build` (19/19 route) & `admin-stars.cjs` PASS; Mobile `tsc --noEmit` & 48/48 berkas uji PASS. Rincian: `progress/BACKEND.md`, `progress/FRONTEND.md`, `progress/MOBILE.md`, `domains/STARS_WALLET.md`, `domains/GROUP_FORUM.md`.

### Perbaikan gagal unduh gambar sesaat setelah dikirim di chat mobile (12 Desember 2026)

- Memperbaiki bug di klien mobile (`ChatScreen.tsx`, `api/media.ts`) yang menyebabkan gambar baru terkirim menampilkan *"Gagal Mengunduh Gambar — Ketuk untuk mencoba lagi"* hingga pengguna keluar lalu masuk ulang chat (penyebab: ketidaksesuaian ukuran byte `base64` vs file disk `asset.uri` di Android `CompressionImageExporter`, serta `optimisticMsg.media_url` yang tetap memakai URI lokal).
- Kompresi foto (`quality: 0.8`) dan video (`videoPrep.ts`) tetap utuh. Verifikasi: `npx tsc --noEmit` 0 error, `npm run test:unit` 48/48 lulus, dan *terbukti* berhasil di HP Android (APK lokal 1.46.0 build 78). Rincian: `progress/MOBILE.md`, `context/MOBILE.md`.

### Persiapan membuka Star untuk umum (15 November 2026)

- Build 1.45.0 (77) disetujui dan di-Publish di Produksi 15 Nov 2026 (sakelar Star mati). Pengguna memutuskan membuka pembelian Star untuk semua pengguna tanpa menunggu gerbang Tahap 0 B/C (risiko diterima; `plans/backlog/STARS_STAGE0.md` bagian 4). Grup berbayar tetap khusus mitra kreator.
- Kode di `dev` (*tes saja*): "Daftar menjadi Creator" (backend + notifikasi Telegram, `/admin/stars`, mobile), daftar pembelian Play + utang di `/admin/stars`, Saldo Star dimuat ulang saat aplikasi aktif kembali, `/privacy`. Rincian: `progress/BACKEND.md`, `progress/FRONTEND.md`, `progress/MOBILE.md`; aturan `domains/STARS_WALLET.md` 6a; urutan menyalakan `OPERATIONS.md`.

### Rapikan dokumentasi, arsipkan backlog selesai, tambah runbook (28 Oktober 2026)

- Tujuan: sumber kebenaran lintas sesi/AI ada di dokumen, bukan memori pribadi. Dokumen baru: [`OPERATIONS.md`](OPERATIONS.md) (sakelar env produksi, rilis, Play Console, AdMob, tenggat, jebakan) dan [`plans/backlog/README.md`](plans/backlog/README.md) (indeks backlog dan sisa).
- Diarsipkan ke `plans/archived/28-10-2026-backlog-selesai/`: `MODERATION_TOOL`, `TOKEN_SESSION_LIFETIME`, `MOBILE_PERFORMA_DAN_PENYIMPANAN`, `FORUM_COMPLETION_LOOP`, `DAILY_GAME_WUZZ_GRID` (tiap berkas diberi banner status akhir; tautan silang diperbarui).
- Header status usang diperbaiki di `GOOGLE_LOGIN`, `VIDEO_MESSAGE_R2`, `FORUM_MONETIZATION_PLAN/_BACKLOG`, `FORUM_BUBBLE`, `FEED_UPLOAD_HARDENING`. `PROJECT_STATE.md` (bagian 2, 11, 12, 14), `ROADMAP.md` (Fase 14), `PLAY_STORE_MIGRATION.md`, indeks `domains/` dan `context/` disegarkan. Tidak ada perubahan kode (selain komentar di `mobile/src/api/gameApi.ts`).
- Rilis produksi Play **1.43.0/75 disetujui 28 Okt 2026**; Data Safety dan IARC beres; gate web menunjuk Play (`47a9ca1`, `dfa68ae`); `MIN_MOBILE_BUILD=74`. Wuzz Grid ditutup pengguna.
- AdMob: akun dibuat, `frontend/public/app-ads.txt` ditambahkan (`94c3ad2`), menunggu verifikasi AdMob. Belum ada kode iklan.
- Belum diverifikasi ulang terhadap kode: isi tabel kapabilitas selain baris yang diubah, `openapi.yaml` (dua salinan disatukan 21 Nov 2026; skema per endpoint belum dicocokkan, ±45-50 operasi belum tercantum), dan sebagian dokumen domain.


### Handoff Forum Completion Loop — Paket B berikutnya (18 Oktober 2026)

- Paket A sudah diimplementasikan dan main dipush (`3fa080a`); main/dev lokal diselaraskan ke `eadd5d0` (1.39.1 build 70), branch kerja dev. Dokumentasi hasil uji dan handoff diperbarui lokal, belum di-commit pada sesi handoff.
- APK terbaru dipasang pengguna. Forum berakhir terbuka dari Forum Saya dan Info Grup, riwayat terbaca, banner read-only tampil, input/rekaman suara disabled. Arsip Memori, background/resume normal, dan cold start normal berhasil; log error kosong.
- Uji notifikasi Memori nyata warm/background/cold start dan dedup ketukan **ditunda pengguna**, tetap belum terverifikasi; tidak ada notifikasi aktif atau draf pending. Bukan blocker Paket B.
- Sesi berikutnya: **Paket B — Buat lifecycle terlihat** (Tahap 2 + 4), dengan role/tenant/membership/whitelist tetap fail-closed. Paket C, pencarian arsip, dan perubahan edit/hapus/reaksi belum dikerjakan.
- Deploy dan build APK/AAB sepenuhnya tugas pengguna. AI hanya memberi tahu kebutuhannya, tidak menaikkan versi/build number. Lihat `docs/plans/archived/28-10-2026-backlog-selesai/FORUM_COMPLETION_LOOP.md` bagian 13 sebelum memulai.


### Perapian desain Perangkat Tertaut (18 Oktober 2026)

- Pisahkan Perangkat Ini dan Perangkat Lain; gunakan daftar dengan divider, ikon sesuai platform (HP/Web/Desktop), tanggal lebih pendek, dan aksi teks Keluarkan di samping identitas perangkat dengan target sentuh minimal 44 dp.
- Muat Ulang menjadi aksi kecil di baris ringkasan jumlah perangkat aktual. Transfer kunci menjadi baris navigasi dengan ikon dan deskripsi singkat. Konfirmasi mengganti isi sheet, menampilkan target dan pasangan tombol Batal/Keluarkan berdampingan; tidak menambahkan kartu panjang di bawah daftar.
- Hapus klaim kuota dari teks pengantar yang sebelumnya tidak cocok dengan 3 entri server; audit registry/kuota tetap terbuka. Tambahkan token `colorErrorText` untuk kontras aksi kecil pada kedua tema, serta verifikasi kontras otomatis. Token baru tidak mengubah warna komponen lain.
- Typecheck mobile, 40/40 berkas tes unit mobile, build frontend, tes backend, dan build APK release lulus. APK pemeriksaan dibangun dengan signing lokal dan `-PskipSmartBump` (versi tetap 1.38.1 build 67), lalu dipasang sebagai update di HP Android 11.
- Verifikasi visual HP: daftar terang/gelap terbaca tanpa pemotongan, ikon Android/Web sesuai, aksi teks Keluarkan ringkas, target konfirmasi jelas, tombol berdampingan, Back dan Batal kembali ke daftar. Tema Terang semula dikembalikan setelah pemeriksaan gelap. Tidak ada pengeluaran perangkat sungguhan. Belum commit/push.
- Muat Ulang pada desain final tetap menampilkan 3 perangkat; log ReactNativeJS:E/AndroidRuntime:E sejak pemasangan APK pemeriksaan tidak memuat error. HP ditinggalkan pada daftar Perangkat Tertaut dengan tema Terang agar pengguna dapat meninjau hasilnya.

### Verifikasi Perangkat Tertaut di HP (18 Oktober 2026)

- Pengguna mengonfirmasi backend sudah dideploy dan APK diperbarui. Pemeriksaan ADB pada APK terpasang v1.38.1 build 67 membuktikan menu baru tersedia dan daftar perangkat berhasil dimuat dari server.
- Penanda Perangkat Ini tampil pada Android yang digunakan, tanpa tombol Keluarkan. Dua entri lain memiliki tombol Keluarkan. Nama, platform, dan timestamp terbaca; sheet bisa digulir ketika konfirmasi ditampilkan.
- Konfirmasi perangkat Web tampil dengan nama target, penjelasan dampak, tombol bahaya Ya, Keluarkan, dan Batal. Hanya Batal yang ditekan; tidak ada sesi perangkat yang dicabut. Muat Ulang mempertahankan daftar, pintasan Transfer Kunci membuka pengirim dengan QR/countdown tanpa tab penerimaan, dan Back/buka ulang bekerja. Log ReactNativeJS:E/AndroidRuntime:E sejak awal pemeriksaan tidak menunjukkan error.
- Temuan: server mengembalikan **3 entri perangkat aktif** (Android saat ini, Android terakhir terlihat 9 Oktober, Web terakhir terlihat 7 Oktober), sedangkan teks UI menyebut maksimal 2. Ini bukti ketidaksesuaian inventaris/kuota, bukan bukti tiga perangkat sedang online. Asal entri dan konsistensi registrasi/kuota perlu diaudit; data/sesi tidak diubah.
- Pengeluaran perangkat sungguhan, pencabutan HTTP/WebSocket pada perangkat kedua, jaringan offline/timeout, tema gelap, dan iOS belum diuji pada sesi pemeriksaan ini.
- Pemeriksaan otomatis setelah uji HP: `go test -v ./...` dan build frontend lulus; kode aplikasi tidak diubah. Hasil pemeriksaan dicatat di dokumentasi, belum di-commit/push.

### Implementasi tahap pertama Perangkat Tertaut (18 Oktober 2026)

- Pengaturan mobile kini memiliki sheet daftar perangkat aktif, penanda Perangkat Ini, platform/aktivitas terakhir, konfirmasi Keluarkan, Muat Ulang, serta akses ke Transfer Kunci. Kunci E2EE akun tidak direset oleh aksi keluarkan.
- API memakai `devices.id`, `X-Device-ID`, dan token sesi pembuka. Controller mencegah operasi ganda, menahan baris saat timeout/gagal, membatalkan request dan mengabaikan respons setelah modal/sesi berganti. API client kini meneruskan pembatalan caller sambil mempertahankan timeout.
- Backend memvalidasi pemilik dan mencabut sesi sebelum menonaktifkan target. Pencabutan gagal menghasilkan error tanpa menyembunyikan target. Tes integrasi membuktikan token registrasi/login perangkat target ditolak HTTP, token pemanggil tetap valid, dan kick diarahkan ke target.
- Verifikasi otomatis: typecheck mobile, 40/40 berkas tes unit mobile, build frontend, dan seluruh tes backend lulus. `go test -race ./...` juga lulus pada pengulangan; percobaan pertama gagal pada timeout konteks 5 detik `TestTenantServiceFlow` saat beban paket lain tinggi, tanpa laporan data race. Uji UI/dua perangkat nyata belum dilakukan; belum build APK, deploy, commit, atau push. Perubahan backend memerlukan deployment `ssh deploy@<VPS_IP> ./deploy-chat.sh` setelah izin pengguna.

### Pencatatan backlog Perangkat Tertaut mobile (18 Oktober 2026)

- Tambahkan [backlog Perangkat Tertaut](plans/backlog/MOBILE_LINKED_DEVICES.md) dan tautan checklist di Roadmap Fase 11: inventaris perangkat, penanda perangkat ini, informasi aktivitas, konfirmasi keluarkan perangkat lain, serta akses ke transfer kunci.
- Status masih direncanakan; belum ada perubahan kode. Checklist mencakup audit kontrak sesi/perangkat, pencabutan HTTP/WebSocket, ketahanan jaringan, dan pengujian dua perangkat.

### Pemisahan pengirim/penerima transfer kunci mobile (18 Oktober 2026)

- Pengaturan dan menu aksi Obrolan memakai nama **Transfer Kunci ke Perangkat Lain**, membuka pengirim (`ready` + keypair) dengan QR/salin kode. Penerima hanya dibuka dari konflik kunci setelah login, menampilkan Pindai QR/Input Kode.
- AuthContext mengimpor berdasarkan kode transfer, menolak perangkat yang sudah siap, menyerialkan impor, dan memeriksa sesi/status/pembatalan sebelum serta setelah consume/dekripsi dan selama penyimpanan. Service consume tidak lagi menulis kunci; pasangan P-256 hasil dekripsi divalidasi.
- Penulisan/reset/penghapusan keypair SecureStore diserialkan; penulisan parsial gagal/dibatalkan dipulihkan, cleanup bersyarat mempertahankan kunci reset yang lebih baru. Timer modal dibersihkan dan hasil upload lama diabaikan; consume yang sudah diproses server tetap dapat menghabiskan token.
- Verifikasi otomatis: mobile `npx tsc --noEmit` PASS; `npm run test:unit` PASS (37/37 berkas, termasuk 3 berkas regresi transfer); frontend `npm run build` PASS di luar sandbox setelah Next.js gagal membaca konfigurasi TypeScript di sandbox; backend `go test -v ./...` PASS.
- Verifikasi HP setelah pengguna memasang ulang APK (Android 11, v1.38.0 build 66): label menu Pengaturan/Obrolan sesuai; modal pengirim menampilkan QR, countdown, dan salin kode tanpa Pindai QR/Input Kode; indikator salin berhasil; Back dan X menutup modal; buka ulang termasuk tutup saat loading tidak memicu error ReactNativeJS/AndroidRuntime pada log yang diperiksa. QR baru berhasil dimuat dari menu Obrolan. Penerimaan pada sesi konflik, expiry penuh 5 menit, mode gelap, dan iOS belum diuji langsung.
- Panduan integrasi mobile, primer mobile, catatan keamanan, dan rencana disinkronkan. Pengguna menyatakan selesai dan menyetujui commit di `dev` lalu merge lokal ke `main`, tanpa push. Rencana diarsipkan dan direktori rencana aktif dikembalikan ke standby.

### Perbaikan crash Perangkat Tertaut mobile (18 Oktober 2026)

- Reproduksi di HP: Pengaturan → Perangkat Tertaut memicu `Rendered more hooks than during the previous render` pada `DeviceTransferModal` (log ADB).
- Hapus guard visibilitas sebelum hook; guard setelah seluruh hook dipertahankan supaya urutan hook stabil saat modal dibuka/ditutup dan efek cleanup tetap berjalan.
- Verifikasi: mobile `npx tsc --noEmit` PASS, `npm run test:unit` PASS (34/34 berkas), frontend `npm run build` PASS (di luar sandbox setelah pembacaan konfigurasi TypeScript gagal di sandbox), backend `go test -v ./...` PASS.
- Panduan integrasi mobile diperbarui. Pengguna mengonfirmasi menu kembali normal tanpa error; perubahan disetujui untuk commit di `dev` saja, tanpa merge/push.

**Tanggal:** 19 September 2026  
**Status Proyek:** Fase 1 s/d 8 (Partial) — Milestone 8.8 & 8.9 (Scalability & Mobile-Ready Reliability) SELESAI ✅  
**Branch Aktif:** `dev`

---

## 📌 1. Ringkasan Proyek

**Wuzz Chat** adalah platform pesan instan modern yang dibangun dengan arsitektur monorepo:
- **Backend (Golang 1.26)**: Engine WebSocket real-time dengan goroutine concurrency, middleware JWT, REST API auth & chat, dan database abstraction.
- **Frontend (Next.js 16 App Router + TypeScript)**: Reverse proxy Next.js, Auth Context, layout 2-kolom kelas WhatsApp/Telegram, real-time presence drawer, dan auto-reconnect WebSocket client.
- **Database (PostgreSQL / Supabase)**: Skema relasional persisten (`users`, `conversations`, `conversation_members`, `messages`) dengan auto-migration.

---

## ✅ 2. Apa yang Sudah Dikerjakan (Fase 1 s/d Fase 3)

### A. Fase 1: Real-Time Engine Foundation
- [x] **Golang WebSocket Hub**: Arsitektur hub berbasis goroutine dan channels (`readPump`/`writePump`) dengan graceful shutdown.
- [x] **Next.js Reverse Proxy (`server.js`)**: Menangkap event HTTP upgrade dan me-reverse proxy koneksi WebSocket & REST API ke backend Go tanpa membocorkan port/URL backend asli.
- [x] **Client Abstraction (`ws-client.ts`)**: WebSocket client dengan exponential backoff auto-reconnect dan event emitter.
- [x] **Vanilla CSS Design System**: Tampilan Dark Mode modern yang responsif dan elegan.

### B. Fase 2: Cloud Persistence & Group Presence
- [x] **Multi-Database Flexible Store**: Driver store independen mendukung **Supabase PostgreSQL**, **Local Postgres**, **SQLite**, dan **In-Memory** fallback tanpa ubah kode.
- [x] **Auto-Migration Engine**: Otomatis membuat tabel `messages` dan indeks saat backend dinyalakan.
- [x] **Chat History Persistence**: Riwayat chat otomatis tersimpan di cloud database dan dimuat seketika saat user me-refresh tab.
- [x] **Room-Based Isolation & Sharing**: Fitur room kode (`room-XXXX`), URL invite parameter, dan tombol *Salin Link* instan.
- [x] **Real-Time Presence Tracking**: Event `room_users` dan drawer daftar anggota aktif (`👥 X Online`).

### C. Fase 3: User Identity, JWT Authentication & Direct Messages
- [x] **Autentikasi Akun (Go Backend)**:
  - Pendaftaran akun dengan password hashing `bcrypt` (`POST /api/auth/register`).
  - Login dan pembuatan token JWT 7 hari (`POST /api/auth/login`).
  - Ambil profil user login (`GET /api/auth/me`).
  - Middleware `RequireJWT()` untuk memvalidasi Bearer token.
- [x] **Model Percakapan & Kontak Permanen**:
  - Pencarian kontak/user lain secara instan (`GET /api/users/search?q=...`).
  - Pembuatan Direct Message 1-on-1 antar dua user (`POST /api/conversations`).
  - Daftar obrolan aktif dengan cuplikan pesan terakhir (`GET /api/conversations`).
- [x] **Frontend Modern 2-Kolom (WhatsApp / Telegram Grade)**:
  - Halaman Login ([`/login`](../frontend/app/login/page.tsx)) dan Register ([`/register`](../frontend/app/register/page.tsx)).
  - Global `AuthProvider` & `useAuth` hook.
  - **Sidebar Kiri**: Info akun, pencarian kontak, daftar *Recent Chats*.
  - **Layar Standby (Welcome Screen)**: Muncul saat belum ada obrolan yang dipilih di `/chat`.
  - Responsive Mobile Drawer (`☰ Buka Obrolan`).

---

### D. Fase 4: Modern Chat UX & Interactive Dynamics (Sedang Berjalan)
- [x] **Milestone 4.1: Sound FX Synthesizer (Web Audio API)**:
  - Procedural Web Audio API sound generator (`lib/sound.ts`) untuk efek suara kirim (*pop*) dan terima (*ding*).
  - Tombol toggle mute di status bar dengan persistensi `localStorage`.
  - 100% tanpa dependensi file eksternal (bebas lag & 404).
- [x] **Milestone 4.2: Live Typing Indicator**:
  - Broadcast event `TypeTyping` dengan nickname pengirim dan unit test `TestHubTypingBroadcast`.
  - Debounce throttling pada textarea input.
  - Tampilan animated label di StatusBar dan author bubble di ChatWindow.
- [x] **Milestone 4.3: Real-Time Sidebar Snippet & Unread Badge Counter**:
  - Auto-increment badge unread saat pesan masuk ke room yang sedang tidak aktif.
  - Reset unread counter saat room dibuka oleh user.
  - Cuplikan pesan terakhir (*snippet*), pengirim, timestamp `HH:mm`, dan indikator status tanda centang (`✓` sent, `✓✓` delivered, `✓✓` read) terupdate real-time.
  - Dynamic sorting percakapan (room terupdate otomatis naik ke paling atas).
- [x] **Milestone 4.4: Message Receipts Status Transitions**:
  - Transisi status tanda terima 4-tahap lengkap: `🕒 Pending` ➔ `✓ Sent` (centang 1 abu-abu) ➔ `✓✓ Delivered` (centang 2 abu-abu saat lawan bicara online) ➔ `✓✓ Read` (centang 2 biru `#53bdeb` saat lawan bicara membuka obrolan).
  - Tampilan receipt realtime terintegrasi di balon chat linimasa dan di daftar percakapan Sidebar kiri.
  - Bulk read & delivered receipts synchronization saat client tersambung kembali ke WebSocket atau membuka room.
  - Penambahan kolom `status VARCHAR(32) DEFAULT 'sent'` pada tabel database `messages` dengan auto-migration & method `UpdateMessageStatus`, `MarkRoomMessagesAsRead`, dan `MarkUserMessagesAsDelivered`.
  - Unit test `TestHubReceiptsFlow` lulus 100%.
- [x] **Milestone 4.5: Emoji Reactions & Reply/Quote Message**:
  - Tombol aksi kutip pesan (*reply/quote*) dengan preview banner di atas textarea input dan kartu kutipan interaktif di dalam balon pesan.
  - **Click-to-Scroll & Glow Highlight**: Mengklik kotak kutipan balasan pada pesan secara otomatis melakukan smooth scroll ke pesan asli dan memicu animasi highlight pulse hijau.
  - Floating emoji toolbar cepat (`👍 ❤️ 😂 😮 😢 🙏`) saat hover balon pesan.
  - **Audio Notification pada Reaksi**: Memberikan atau mengubah reaksi emoji kini membunyikan chime audio notifikasi pada browser lawan bicara.
  - Badge reaksi interaktif di bawah balon pesan dengan fitur toggle penambahan/penghapusan reaksi secara real-time.
  - Skema tabel `messages` diperkaya kolom `reply_to_id`, `reply_to_nickname`, `reply_to_content`, dan `reactions`.
  - Unit test `TestHubReplyAndReactions` lulus 100%.
- [x] **Milestone 4.6: Long Message Clamped View & Zen Read Mode**:
  - **Auto-Clamp Text**: Pesan panjang (> 300 karakter atau > 7 baris) otomatis dibatasi tingginya (`max-height: 160px`) dengan efek *smooth bottom gradient mask*.
  - **Inline Toggle**: Tombol `📖 Baca Selengkapnya / ▲ Sembunyikan` untuk memperluas teks langsung di linimasa balon chat.
  - **Zen Reader View Modal**: Menggunakan React Portal (`createPortal`) ke root `document.body` dengan overlay layar penuh, tema solid gelap `#111b21`, tipografi lega, dan bebas distraksi.
- [x] **Milestone 4.7: Proportional Sidebar & Search Hierarchy Refinement**:
  - **Lebar Sidebar Proporsional**: Peningkatan lebar desktop dari `340px` ke `400px` (`min-width: 360px`, `max-width: 450px`) untuk ruang obrolan kelas WhatsApp/Telegram Web yang lebih lega di layar widescreen.
  - **Responsif Mobile**: Optimasi lebar drawer sidebar mobile menjadi `min(340px, 85vw)` yang adaptif.
  - **Tata Letak 2-Baris Hasil Pencarian**: Pemisahan baris Display Name + @username dengan bio status di hasil pencarian kontak `Sidebar.tsx`.
- [x] **Milestone 4.8: Delete Conversation for Me (Privacy & Asymmetric Clear Chat)**:
  - **Kolom `cleared_at` Non-Destruktif**: Auto-migration `conversation_members` dengan kolom `cleared_at TIMESTAMP DEFAULT NULL`.
  - **Filter Privasi & Keamanan Lawan Bicara**: User yang menghapus percakapan tidak akan melihat chat lama sebelum `cleared_at`. Riwayat lawan bicara tetap utuh 100%. Percakapan muncul kembali secara otomatis jika ada pesan baru setelah `cleared_at`.
  - **REST API Endpoints**: `DELETE /api/conversations?id=...` dan `POST /api/conversations/clear` dengan otorisasi JWT.
  - **UI Modal Konfirmasi**: Ikon 🗑️ saat hover item obrolan di `Sidebar.tsx` dengan modal konfirmasi protektif.
  - Unit test `TestClearConversation_PrivacyFilter` lulus 100%.
- [x] **Milestone 4.9: Delete Specific Message (For Me vs For Everyone with 1-Minute Limit)**:
  - **Skema Database Non-Destruktif**: Kolom `is_deleted BOOLEAN DEFAULT FALSE` dan `deleted_for_users TEXT DEFAULT '[]'` pada tabel `messages` dengan auto-migration di SQLite dan Supabase PostgreSQL.
  - **Business Logic Validasi**:
    - *Hapus untuk Saya*: Selalu diizinkan kapan saja, menambahkan `userID` ke `deleted_for_users` JSON array.
    - *Hapus untuk Semua Orang*: Hanya diizinkan jika pesan dikirim oleh pemanggil (`from_id == userID`) DAN usia pesan **≤ 1 menit (60 detik)**. Melebihi 1 menit ditolak dengan HTTP 400 Bad Request.
    - Menghapus media fisik dari transit buffer jika pesan ditarik untuk semua orang, mengubah isi pesan menjadi `🚫 Pesan ini telah dihapus`, dan mengosongkan reaksi.
  - **Real-Time WebSocket Sync**: Broadcast event `message_deleted` (`TypeMessageDeleted`) ke seluruh client di room obrolan seketika tanpa refresh.
  - **Frontend UI & Interactive Countdown**:
    - Tombol tempat sampah (🗑️) pada floating action toolbar di `MessageBubble.tsx`.
    - Modal opsi hapus: *"Hapus untuk Semua Orang"* (dengan badge live countdown detik sisa waktu) & *"Hapus untuk Saya Saja"*.
    - Render balon chat terhapus dengan styling transparan bergaris putus-putus dan teks italic `🚫 Pesan ini telah dihapus`.
  - Unit test `TestDeleteMessage_Scenarios` lulus 100%.

### E. Fase 3.5: Authentication Hardening & Security Polish (Selesai)
- [x] **Milestone 3.5.1: Next.js Auth Guard & Route Protection**:
  - Proteksi penuh rute `/chat`: Pengguna yang belum login otomatis dialihkan ke `/login` (dengan preservasi parameter room `?room=...`).
  - Proteksi rute `/login`, `/register`, dan Landing page `/`: Pengguna yang telah terautentikasi otomatis dialihkan ke `/chat`.
  - HTTP 401 Unauthorized interceptor pada `frontend/lib/api.ts` yang otomatis menghapus session token lama dan mengarahkan user ke `/login?expired=1` dengan banner peringatan.
  - Suspense-safe search params wrapper pada seluruh client route.
- [x] **Milestone 3.5.2: WebSocket JWT Handshake Authentication**:
  - Validasi token JWT sebelum upgrade connection di endpoint `/ws` (backend Go).
  - Penolakan otomatis (HTTP 401 Unauthorized) jika token tidak valid atau tidak disediakan.
  - Pengikatan identitas klien (`c.ID = claims.UserID`, `c.Nickname = claims.DisplayName`) langsung dari token terverifikasi anti-spoofing.
  - Abstraksi `WsClient` frontend yang otomatis membaca token dari `localStorage` dan menyertakannya dalam query param handshake (`/ws?token=...`).
  - Unit test `TestWebSocketJWTAuthentication` lulus 100% (mencakup unauthorized rejection, invalid token rejection, dan authorized connection acceptance).
- [x] **Milestone 3.5.3: User Profile & Status Bio Management**:
  - Kolom `status_message` (default: `'Tersedia untuk mengobrol'`) dan `avatar_url` pada skema database `users` dengan auto-migration.
  - Method `UpdateProfile` pada `UserStore` interface dan `SQLUserStore` (PostgreSQL & SQLite).
  - REST endpoint `PUT /api/auth/profile` dengan middleware JWT untuk memperbarui `display_name`, `status_message`, dan `avatar_url`.
  - Komponen Modal Glassmorphism `ProfileModal.tsx` di frontend dengan avatar selector dan preset bio status cepat.
  - Pembaruan `Sidebar.tsx` untuk menampilkan status bio real-time di bawah nama user dan tombol edit profil.
  - Unit test `TestSQLUserStore_Profile` lulus 100%.
  - **Fitur Lihat Profil Kontak (Contact Profile Viewer)**:
    - Endpoint `GET /api/users/profile?id=...` (atau `?username=...`) untuk mengambil profil publik pengguna lain.
    - Komponen `ContactProfileModal.tsx` untuk melihat kartu profil lawan bicara lengkap (avatar besar, display name, `@username`, status bio, dan tanggal bergabung).
    - Integrasi klik nama/avatar di `StatusBar.tsx` (header chat), `MemberListModal.tsx` (daftar anggota room), dan cuplikan bio di hasil pencarian `Sidebar.tsx`.
- [x] **Milestone 3.5.4: Backend Security Hardening & BOLA Protection**:
  - **Anti-Spoofing Identitas**: Server mengunci identitas pengirim (`c.Nickname` & `msg.From`) dari klaim JWT terverifikasi dan menolak penimpaan identitas via payload WebSocket.
  - **Room Access Authorization (BOLA Prevention)**: Method `IsUserInConversation` memvalidasi keanggotaan sah di tabel `conversation_members` sebelum mengizinkan join room, pengiriman pesan, atau penarikan riwayat chat.
  - **Content Sanitization & Payload Limits**: Validasi pemotongan spasi kosong, penolakan pesan kosong, batasan panjang pesan maks 5.000 karakter, quote preview maks 500 karakter, dan emoji maks 16 karakter.
  - **Rate Limiting & Brute-Force Protection**: `IPRateLimiter` sliding window untuk endpoint login/register (15 req/menit per IP) dan WebSocket anti-flood limiter (10 pesan/2 detik per client).
  - **Configurable CORS Origin**: Menggunakan variabel `CORS_ALLOWED_ORIGIN` untuk mengunci domain request yang diizinkan di production.
  - **Registration Hardening & Anti-Impersonation Filter**: Modul validator terpusat (`validator.go`), pembatasan body 64 KB, batas username 3–30 karakter, password 6–128 karakter (Bcrypt DoS guard), display name maks 50 karakter, regex karakter `^[a-zA-Z0-9_.-]+$`, serta filter kata terlarang hybrid (substring: `jancok`, `puki`, `pepek`, `semantic`; brand/sensitif: `admin`, `official`, `support`, `wuzz`, `verified`; exact: `bot`, `dev`, `api`, `chat`).
  - Unit test `TestIPRateLimiter`, `TestRateLimitMiddleware`, `TestSQLUserStore_RoomAccessAuthorization`, `TestValidateRegistration`, dan `TestAuthHandler_RegisterValidation` lulus 100%.


---

### E. Fase 5: Rich Media, Voice Notes & Attachments (Sedang Berjalan 🎯)
- [x] **Milestone 5.1: Backend Storage Engine, Upload API & Dynamic Feature Flag**:
  - Interface `MediaStorage` mendukung multi-driver (`LocalStorage`, `SupabaseStorage`, `S3Storage`).
  - Endpoint `POST /api/media/upload` dengan otentikasi JWT, validasi MIME magic bytes, pembatasan ukuran berkas (25 MB), dan sanitasi UUID anti-traversal.
  - Endpoint publik `GET /api/config` menyajikan status dynamic toggle `media_upload_enabled`.
  - Auto-migration database non-destruktif menambah kolom `media_url`, `media_type`, `file_name`, dan `file_size` pada tabel `messages`.
  - Static file serving handler `/uploads/` dengan HTTP caching header.
  - Unit test `storage_test.go` dan `media_handler_test.go` lulus 100%.
- [x] **Milestone 5.2: Frontend Image Sharing, Drag & Drop, Paste `Ctrl + V`, dan Image Lightbox Modal**:
  - Tombol lampiran `📎` di MessageInput dengan pembacaan otomatis dynamic config toggle (`media_upload_enabled`).
  - Fitur Clipboard Paste (`Ctrl + V`): otomatis menangkap gambar dari clipboard (misal tangkapan layar/screenshot).
  - Drag & Drop Overlay Zone di `ChatWindow`: visual dropzone interaktif saat file diseret ke area obrolan.
  - Staging Media Preview Bar di atas textarea: menampilkan thumbnail, nama file, ukuran MB, tombol pembatalan `✕`, dan animasi pengunggahan.
  - Balon pesan gambar di linimasa chat (`MessageBubble`) dengan aspect-ratio rapi, lazy-loading, dan timestamp overlay.
  - Komponen `ImageLightboxModal` (React Portal): fullscreen image viewer dengan dark glassmorphism backdrop, Zoom In (`+`), Zoom Out (`-`), Reset Zoom (`100%`), Unduh Berkas langsung, dan penutupan via tombol `✕` / tombol `Esc` / backdrop click.

- [x] **Milestone 5.3: Document & File Sharing Card (PDF, Word, Excel, ZIP, TXT)**:
  - Ekstensi file otomatis terklasifikasi dengan tema warna ikon visual yang kaya (📕 Merah PDF, 📘 Biru DOC, 📗 Hijau Sheet, 📙 Oranye Slide, 🗜️ Ungu ZIP, 📄 Abu-abu Text/Code).
  - Format pembacaan ukuran berkas dinamis (`bytes` ➔ `KB` / `MB`).
  - Balon pesan kartu dokumen `message-doc-card` dengan nama file, metadata ukuran, dan tombol *Direct Download*.
  - Pemilihan berkas luas melalui file picker dialog di MessageInput.
- [x] **Milestone 5.4: Voice Note Recording (MediaRecorder API) & Waveform Audio Player Bubble**:
  - Perekam suara langsung di peramban via `VoiceRecorder.tsx`: permission guard, timer rekaman real-time (`00:05`), animasi live wave bar, tombol batal/hapus `🗑️`, dan tombol kirim `➤`.
  - Otomatis membuat blob berkas audio terkompresi (`.webm` / `.mp4` / `.ogg`), mengunggah via `uploadMedia()`, dan mengirim pesan tipe `audio`.
  - Pemutar audio kustom bergaya WhatsApp/Telegram (`AudioPlayerBubble.tsx`): tombol Play/Pause kustom, simulated dynamic waveform scrubber track, timer progres audio, dan toggle kecepatan pemutaran (`1x` / `1.5x` / `2x`).
  - Single-active player auto-pause saat audio lain diputar.
- [x] **Milestone 5.5: WhatsApp-Style Store-and-Forward Media Lifecycle, TTL Auto-Purge & Client-Side Caching**:
  - Arsitektur Store-and-Forward ($0 Storage Cost): File di server hanya berfungsi sebagai transit buffer dan otomatis dibersihkan.
  - Background Worker Auto-Purge (`PurgeWorker`): membersihkan berkas yang usianya melampaui `MEDIA_RETENTION_DAYS` (default 7 hari).
  - Download Acknowledgment (`POST /api/media/ack`): saat klien mengunduh file, server menghapus berkas fisik dari storage dan memperbarui `media_status`.
  - Client-Side Offline Storage (`IndexedDB` via `mediaCache.ts`): file tersimpan di cache lokal browser pengguna sehingga tetap dapat dibuka instan dan offline meskipun berkas di server telah dihapus.
  - Expired State Graceful UI: menampilkan placeholder blur dan badge *"Media telah kedaluwarsa"* jika file di server terhapus dan belum pernah di-cache lokal.
  - Client-Side Pre-Upload Image Compressor (`imageCompressor.ts`): kompresi otomatis gambar sebelum diunggah (resize max 1600px, WebP quality 0.82) dengan toggle on/off yang dapat dimatikan kapan saja di modal Profil.

---

### F. Fase 6: Distributed Scale & Reliability (100% Selesai & Terdeploy di Fly.io 🚀)
- [x] **Milestone 6.1: Redis Pub/Sub Broker Layer & Multi-Instance Go WebSocket Synchronization**:
  - Interface `MessageBroker` (`internal/broker/broker.go`) mendukung `Publish`, `Subscribe`, `Get`, `Set` (TTL cache), dan `Close`.
  - **Graceful Fallback Mode**: `InMemoryBroker` aktif otomatis ketika `REDIS_URL` tidak diisi (bebas error di lokal).
  - **Upstash & Production Ready**: `RedisBroker` (`internal/broker/redis_broker.go`) mendukung koneksi TCP TLS (`rediss://...`) dan standard TCP (`redis://...`) via `github.com/redis/go-redis/v9`.
  - **WebSocket Hub Multi-Instance Sync**: `Hub` Go otomatis tersinkronisasi antar instan server melalui channel Redis `wuzz:cluster:events`.
  - **Anti-Echo Loop Mechanism**: Setiap event disematkan `node_id` (UUID), node pengirim asal mengabaikan event miliknya sendiri saat kembali dari Redis.
  - **Deduplikasi Database Write**: Penyimpanan ke database hanya dilakukan oleh node pengirim awal sehingga data di database tidak terduplikasi.
  - Unit test `broker_test.go` & integration test `hub_cluster_test.go` lulus 100%.
- [x] **Milestone 6.2: Dynamic Multi-Origin CORS & WebSocket Whitelist Configuration**:
  - Struct `CORSValidator` (`internal/auth/cors.go`) mengelola whitelist domain dinamis untuk REST API dan WebSocket handshake.
  - **Dukungan Domain Fleksibel**: Mendukung wildcard `*`, exact match (`http://localhost:3047`, `https://wuzz-chat.vercel.app`), serta wildcard subdomain (`https://*.vercel.app` untuk branch preview Vercel).
  - **Integrasi Penuh**: `CheckWebSocketOrigin` terpasang di `upgrader` WebSocket handler dan `corsValidator.Middleware` membungkus seluruh REST API & static file serving di `main.go`.
  - Unit test `cors_test.go` lulus 100%.
- [x] **Milestone 6.3: OpenGraph Rich Link Previewer (WhatsApp / Telegram Grade)**:
  - **Backend Safe Scraper (`internal/api/link_preview.go`)**: Endpoint `GET /api/link-preview?url=...` dengan autentikasi JWT.
  - **Anti-SSRF Protection**: Validasi DNS resolution dan pemblokiran otomatis seluruh private IP subnets (`127.0.0.1`, `10.0.0.0/8`, `192.168.0.0/16`, `169.254.169.254`, `localhost`, `::1`).
  - **OpenGraph Metadata Extraction**: Ekstraksi meta tag `og:title`, `og:description`, `og:image`, `og:site_name`, dan favicon dengan batasan ukuran body 512KB.
  - **Redis & In-Memory Caching (TTL 24 Jam)**: Caching MD5 key untuk menghindari redundant scraping dari URL yang sama.
  - **Frontend UI Card (`LinkPreviewCard.tsx`)**: Menampilkan kartu preview thumbnail, judul, deskripsi, favicon, dan domain badge di dalam balon chat [`MessageBubble.tsx`](../frontend/app/chat/MessageBubble.tsx).
  - Unit test `link_preview_test.go` lulus 100% dan frontend build `npm run build` sukses 100%.
- [x] **Milestone 6.4: Production Deployment Configuration & Live Launch**:
  - **Multi-Stage Dockerfile (`backend/Dockerfile`)**: Build Go Alpine super ringan (< 25MB image size), unprivileged non-root user `appuser`, dan sertifikat SSL bawaan.
  - **Live Production Backend di Fly.io**: App `wuzz-chat-backend` berhasil dideploy di region Singapura (`sin`) dengan auto-start/stop machine.
    - REST API URL: `https://wuzz-chat-backend.fly.dev`
    - WebSocket URL: `wss://wuzz-chat-backend.fly.dev/ws`
    - Health Check: `https://wuzz-chat-backend.fly.dev/health` (HTTP 200 OK)
  - **Live Production Frontend di Vercel & Custom Domain**:
    - URL Produksi: `https://chat.wuzzhub.id` & `https://wuzz-chat.vercel.app`
    - Cloudflare DNS unproxied (DNS-only CNAME ke `cname.vercel-dns.com`).
  - **CORS Whitelist Dinamis**: Dikonfigurasi di Fly.io secrets untuk membatasi origin terverifikasi (`chat.wuzzhub.id`, `wuzz-chat.vercel.app`, `*.vercel.app`, `localhost`).
  - **Security Hardening**:
    - Dynamic multi-cloud IP resolution (`CF-Connecting-IP`, `Fly-Client-IP`, `True-Client-IP`, `X-Forwarded-For`).
    - HTTP Security Headers (`X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy`, `Permissions-Policy`).
    - Input validation enforcement (username ≥ 3 karakter, password ≥ 6 karakter).

---

## ⏳ 3. Apa yang Sedang Dikerjakan & Peningkatan Terbaru (Current State)

- **Shared Media Hub for Group & Forum Topics (Fix Premature Media Expiration)**:
  - Mengatasi isu berkas gambar di obrolan grup (`grp_...`) dan forum topik (`sub_...`) yang langsung kedaluwarsa (*"Media telah kedaluwarsa"*) ketika salah satu anggota pertama selesai mengunduh.
  - Memperbarui `SQLMessageStore.AcknowledgeMediaDownload` dan `MemoryMessageStore.AcknowledgeMediaDownload` agar mendeteksi tipe obrolan grup dan forum.
  - Untuk percakapan grup dan forum, panggilan `POST /api/media/ack` dari anggota tidak lagi menghapus berkas fisik dari Supabase Storage dan tidak mengubah `media_status` menjadi `'expired'`, sehingga seluruh anggota grup memiliki kesempatan mengunduh gambar ke IndexedDB masing-masing kapan saja selama masa TTL aktif.
  - Direct message (1-on-1) tetap mempertahankan pola *Store-and-Forward* instan ($0 storage cost).
  - Teruji 100% pada suite pengujian `TestMediaHandler_AcknowledgeDownload_SharedMediaHub_GroupAndSubGroup`.

- **UI/UX Enhancement (WhatsApp Mobile Single-Screen & Dual-Platform Architecture)**:
  - Transformasi tampilan mobile dari konsep *sidebar drawer* menjadi **WhatsApp Single-Screen Flow**:
    - **Layar 1 (Daftar Chat Fullscreen)**: Header WuzzChat, Search Bar terintegrasi, Filter Pills (`Semua`, `Belum Dibaca`, `Langsung`, `Grup`), Floating Action Button (FAB) hijau, dan Bottom Navigation Bar.
    - **Layar 2 (Ruang Obrolan Fullscreen)**: Header kontak dengan tombol navigasi `← Back` untuk kembali ke daftar chat, timeline pesan responsif, dan sticky message input.
    - **Optimasi Browser Handphone**: Menerapkan Dynamic Viewport Height (`100dvh`), `position: sticky; top: 0;` pada status bar obrolan, safe area padding `env(safe-area-inset-bottom)` pada navigasi bawah, dan membersihkan teks shortcut desktop di layar HP.
    - **Real-Time Unread Badge & Read Receipts**: Sinkronisasi instan *unread counter* di Sidebar tanpa reload (Optimistic UI 0ms saat room dibuka), filter pill "Belum Dibaca" akurat, dan pengiriman bulk `read` receipt otomatis via WebSocket & Page Visibility API.
    - **Room Transition History State Fix**: Memperbaiki `chatReducer` agar riwayat pesan selalu tersinkronisasi bersih dari database (`messages: action.payload`) saat berpindah room tanpa menahan atau menggabungkan state lama, sehingga pesan terbaru langsung tampil seketika saat room dibuka dari home HP.
    - **Mobile Back Navigation Stale Message Guard**: Menambahkan `lastHandledMsgIdRef` pada `Sidebar.tsx` untuk mencegah pesan lama di-reprocess sebagai "pesan belum dibaca baru" saat pengguna menekan tombol `← Back` di handphone.
    - **Real-Time Read Receipt Sync in Sidebar**: Memisahkan listener event `receipt` di Sidebar agar status centang 2 biru langsung terupdate secara real-time pada daftar obrolan tanpa tertahan oleh filter ID, dan me-reload daftar obrolan saat kembali ke Home di HP.
    - **Mobile Backpress Modal Interception & Stale Lightbox Guard**: Menambahkan hook `useModalBackHandler` untuk mencegat event `popstate` browser mobile saat gambar (Lightbox) atau modal (MemberList, Profile, Contact, Reader, Delete) terbuka sehingga backpress HP hanya menutup modal tanpa keluar dari obrolan, serta mereset `lightboxData` saat perpindahan room untuk mencegah error gambar kadaluwarsa/revoked blob.
    - **Centered Delete Modal**: Memperbaiki posisi modal konfirmasi hapus percakapan agar presisi di tengah layar (fixed viewport backdrop).
    - **Modern Chat History Synchronization Indicator & Graceful Timeout**:
      - Menerapkan indikator sinkronisasi modern dengan dark-mode glassmorphic card (`.chat-sync-card`), spinner gradien halus, dan teks yang manusiawi (*"Menyinkronkan Percakapan - Mengambil riwayat pesan terbaru dengan aman..."*) untuk mengeliminasi efek kedipan *Flash of Empty State* saat room dibuka.
      - **Backend Guarantee (`internal/ws/hub.go`)**: Backend dipastikan selalu mengirim event `history` dengan payload list (meskipun room kosong) sehingga frontend mendapat sinyal pasti kapan proses fetch selesai.
      - **Graceful Timeout & Retry Action**: Dilengkapi safety timeout (7.5s) dan tombol interaktif *🔄 Coba Sinkronkan Lagi* jika koneksi database/jaringan terhambat, dengan jaminan pesan user tetap aman.
    - **Security Hardening, Stability Guards & Search Debouncing**:
      - **Backend SSRF Redirect Hardening (`internal/api/link_preview.go`)**: Menambahkan `CheckRedirect` pada OpenGraph scraper HTTP client yang memvalidasi host tujuan di setiap lompatan HTTP 30x untuk mencegah bypass SSRF menuju IP privat/internal loopback.
      - **Safe String Slice Bounds Panic Guard (`internal/store/user_store.go` & `internal/ws/client.go`)**: Menambahkan helper `safePrefix` pada pemotongan ID pengguna untuk menjamin server backend bebas dari fatal crash `runtime error: slice bounds out of range`.
      - **Frontend Contact Search Debouncing (`Sidebar.tsx`)**: Menerapkan debounce 450ms dan batas minimum 2 karakter pada pencarian kontak untuk menghemat beban query database dan lalu lintas jaringan.
- **Mandatory Dual-Platform Frontend Architecture SOP**:
  - Dituangkan secara permanen ke dalam [`.agents/AGENTS.md`](../.agents/AGENTS.md) agar seluruh modifikasi frontend di masa mendatang wajib memverifikasi kompatibilitas Desktop (2-Kolom Split) dan Mobile (WhatsApp Single-Screen).
- **Mandatory Backend Change Notification & Fly.io Deployment Warning SOP**:
  - Dituangkan ke dalam [`.agents/AGENTS.md`](../.agents/AGENTS.md) agar setiap modifikasi pada kode backend Go selalu menyertakan peringatan & konfirmasi deployment ulang ke Fly.io demi mencegah desinkronisasi protokol/query dengan frontend produksi.
- **Mobile Link Preview Card & Safe Auto-Linking Engine (`mobile/`)**:
  - Integrasi kartu pratinjau thumbnail OpenGraph/oEmbed di React Native (`LinkPreviewCard.tsx`) dengan in-memory cache ber-TTL 1 jam untuk menjaga performa scrolling 60 FPS di FlatList.
  - Parser auto-linking aman dengan sanitasi trailing punctuation, dukungan domain umum (`.id`, `.com`, dll.), dan pembukaan browser via `safeOpenUrl` yang membypass limitasi package visibility Android 11–16+.

- **Fase 7 (Bagian 1): End-to-End Encryption (E2EE) Signal Protocol / Web Crypto API (SELESAI)**:
  - **Arsitektur Kriptografi Standar Terbuka (Multi-Platform Ready)**:
    - Key Exchange: **ECDH (NIST P-256 / secp256r1)** via Web Crypto API.
    - Key Derivation: **HKDF-SHA256 (RFC 5869)** dengan room-level salt.
    - Symmetric Cipher: **AES-256-GCM (NIST SP 800-38D)** dengan 96-bit random initialization vector (IV).
    - Payload Format: `e2ee:v1:<base64_iv>:<base64_ciphertext>`.
    - 100% interoperabel dengan klien mobile masa depan (**Kotlin Android**, **Flutter**, **React Native**, **Swift iOS**).
  - **Backend Public Key Registry & Storage**:
    - Auto-migration kolom non-destruktif `public_key TEXT DEFAULT ''` pada tabel `users`.
    - Endpoint REST API: `PUT /api/users/public-key` (upload/update key) & `GET /api/users/profile?id=...` (retrieval).
    - Optimasi query `GetUserConversations` yang menyertakan `peer_public_key` untuk mengeliminasi extra HTTP round-trip saat membuka chat.
  - **Frontend KeyStore & Cryptographic Pipeline (`frontend/lib/crypto/`)**:
    - `e2ee.ts`: Primitif Web Crypto untuk generate key pair, derive AES key, encrypt, decrypt, dan fingerprint generation.
    - `keyStore.ts`: Manajemen penyimpanan aman private key di `IndexedDB` (`wuzz_crypto_db`) dan in-memory cache derived AES key.
    - Inisialisasi otomatis key pair saat user login atau registrasi.
  - **Integrasi Seamless di Chat & UI Indicator**:
    - Pengiriman pesan otomatis terenkripsi di kabel WebSocket & database Supabase (`e2ee:v1:...`).
    - Render lokal pengirim tetap optimistik (plaintext instan 0ms).
    - Riwayat pesan lama & pesan masuk baru otomatis terdekripsi di timeline penerima.
    - Banner edukasi gembok kuning/emas 🔒 di atas timeline obrolan (*"Pesan di ruang ini terenkripsi end-to-end..."*).
    - **Auto-Decryption Snippet Sidebar**: Cuplikan pesan terakhir di Sidebar daftar chat didekripsi otomatis secara paralel dan real-time menggunakan `foundConv.peer_id` & `foundConv.peer_public_key` untuk tampilan teks biasa yang mulus.
    - Modal Verifikasi Nomor Keamanan (*Safety Number Fingerprint 30-digit*) di `SafetyNumberModal.tsx` dengan integrasi tombol 🔒 di status bar dan tombol salin kode.
    - **Reactive Auto-Decryption & Ciphertext Preservation Engine**: Riwayat pesan (`raw_content`) disimpan aman di memori dan otomatis ter-dekripsi secara instan begitu kunci AES percakapan selesai dimuat tanpa terpengaruh race-condition jaringan.
- **Fase 7 (Bagian 2 - Milestone 7.2A): WebRTC 1-on-1 Voice / Audio Calling (SELESAI)**:
  - **Backend Go WebSocket Signaling Hub**:
    - Penambahan tipe pesan signaling: `call_offer`, `call_answer`, `ice_candidate`, `call_reject`, `call_end`, `call_busy`.
    - Payload forwarding ringan dengan atribut `sdp` dan `candidate` tanpa overhead penyimpanan database server.
  - **Procedural Ringtone Synthesizer (Web Audio API)**:
    - `playOutgoingRing()`: Nada sambung panggilan keluar (*tuuut... tuuut...*) frekuensi dual-sine 440Hz / 480Hz.
    - `playIncomingRing()`: Nada dering panggilan masuk harmonik C5-E5-G5-C6.
    - `stopCallSounds()`: Penghentian instan saat panggilan tersambung, ditolak, atau diakhiri.
  - **WebRTC Audio Session Engine (`webrtcAudio.ts`)**:
    - Manajemen koneksi P2P `RTCPeerConnection` dengan Google Public STUN (`stun:stun.l.google.com:19302`).
    - Auto-attach mikrofon lokal dengan *echo cancellation*, *noise suppression*, dan *auto gain control*.
    - Auto-playback remote audio stream, toggle mute lokal mikrofon, dan lifecycle cleanup hardware menyeluruh.
  - **UI Overlays & Modals**:
    - `IncomingCallModal.tsx`: Dialog pop-up panggilan masuk dengan animasi denyut avatar dan aksi Terima / Tolak.
    - `AudioCallOverlay.tsx`: Layar panggilan berlangsung dengan avatar wave, timer durasi live, tombol mute mikrofon, dan tombol akhiri panggilan.
    - Tombol panggil suara 📞 pada status bar obrolan direct 1-on-1.
- **Bug Fix & UI Polish**:
  - **Contact Search Persistence**: Memisahkan state loading API `isSearching` dengan state visibilitas panel pencarian `isSearchActive` di `Sidebar.tsx` sehingga hasil pencarian kontak tetap menetap dan tidak tertutup otomatis setelah 1 detik.
- [x] **Milestone Security & Scale Hardening (Tahap 1 s/d 5 Lengkap Selesai ✅)**:
  - **Tahap 1: BOLA / IDOR WebSocket Protection**: Memvalidasi kepemilikan dan hak akses keanggotaan room (`isAuthorizedForRoom`) pada seluruh event WebSocket (`call_offer`, `call_answer`, `ice_candidate`, `receipt`, `reaction`, `typing`, `message`, `join`) di `backend/internal/ws/client.go`.
  - **Tahap 1: End-to-End (E2E) Test Suite**: Dibuat suite pengujian live server komprehensif di `backend/internal/ws/e2e_full_flow_test.go` (`TestE2E_FullChatAndSecurityLifecycle`) yang menguji alur multi-user chat, WebRTC calling, dan penolakan penetrasi penyusup (attacker isolation).
  - **Tahap 1: SQLite Concurrency & Busy Timeout**: Konfigurasi `PRAGMA journal_mode=WAL` dan `PRAGMA busy_timeout=5000` di `backend/internal/store/sql.go` untuk keandalan concurrency multi-goroutine.
  - **Tahap 2: IDOR Media File ACK Deletion Protection**: Memvalidasi kepemilikan room pada endpoint `POST /api/media/ack` di `backend/internal/api/media_handler.go`. Mencegah penyerang (attacker/intruder) menghapus file fisik transit media milik percakapan privat user lain. Dilengkapi unit test `TestMediaHandler_AcknowledgeDownload_IDORProtection`.
  - **Tahap 3: Solusi Query $N+1$ pada `GetUserConversations` & Indeks Database**: Merefaktor pemuatan daftar percakapan sidebar dari $1 + 3N$ queries menjadi **$O(1)$ batched queries (tepat 3 query database)** menggunakan Common Table Expressions (CTE), `ROW_NUMBER() OVER (PARTITION BY ...)` dan `LEFT JOIN`. Menambahkan database performance index untuk `conversation_members` dan `messages` di PostgreSQL & SQLite.
  - **Tahap 4: Mitigasi TOCTOU / DNS Rebinding & SSRF Guard (`link_preview.go`)**: Mengimplementasikan `safeDialContext` dengan validasi IP level socket TCP (`validateIP`) yang mem-pin IP koneksi, memblokir subnet loopback, private (RFC 1918, RFC 4193), link-local, IPv4-mapped IPv6, Cloud Metadata (`169.254.169.254`), Carrier-Grade NAT (`100.64.0.0/10`), dan redirect chaining. Dilengkapi E2E test suite `TestE2E_Tahap4_SSRFAndDNSRebindingProtection`.
- [x] **Optimasi UX & Bug Fixes (E2EE Sidebar & Conversation Lifecycle ✅)**:
  - **Instant E2EE Sidebar Snippet Decryption**: Mengeliminasi ketergantungan *stale state closure* pada `useEffect` di `Sidebar.tsx` dengan memanfaatkan `conversationsRef`, fallback resolusi `peer_id` dari event WebSocket `lastIncomingMessage.from` / `to`, serta auto-fetch profil dan derivasi kunci AES secara reaktif. Cuplikan teks pesan terenkripsi langsung didekripsi seketika (0ms) menjadi teks asli tanpa perlu me-refresh halaman.
  - **Auto-Close Active Room on Conversation Deletion**: Memperbaiki logika penghapusan percakapan (`Delete for Me`) di `Sidebar.tsx` dengan pencocokan multi-identifier (`activeRoomId === conv.id`, `activeRoomId.includes(conv.peer_id)`, dan substring UUID). Menambahkan pembersihan state linimasa pesan dan room users pada `page.tsx` (`handleSelectRoom('')`), sehingga saat percakapan yang sedang dibuka dihapus, tampilan otomatis kembali ke layar Welcome Standby tanpa perlu navigasi manual.
- [x] **Milestone 8.1: Universal Push Notification Engine (Fase 8 - Selesai ✅)**:
  - **Standar W3C Web Push & VAPID RFC 8292**: Integrasi library `github.com/SherClockHolmes/webpush-go` di backend Golang dengan auto-generation keypair VAPID yang persisten.
  - **Skema Database Multi-Platform `push_subscriptions`**: Mendukung penyimpanan endpoint dan cryptographic keys untuk platform `'web'`, `'android'`, dan `'ios'` dengan relasi cascading ke `users`.
  - **Backend REST API**:
    - `GET /api/notifications/vapid-public-key`: Pengambilan public key untuk handshake browser.
    - `POST /api/notifications/subscribe`: Pendaftaran endpoint subscription (Protected JWT).
    - `POST /api/notifications/unsubscribe`: Pencabutan endpoint subscription saat logout atau toggle off.
  - **Asynchronous Offline Dispatcher di Go WebSocket Hub**: Saat pesan teks/media masuk (`TypeMessage`), Hub mendeteksi recipient yang sedang offline/tidak berada di room dan mengirimkan push notification via goroutine non-blocking (dengan auto-cleanup subscription expired HTTP 404/410).
  - **Frontend Service Worker & Helper**:
    - Service Worker standard di `frontend/public/sw.js` menangani event `push` dan `notificationclick` (deep link navigasi langsung ke room obrolan).
    - **Zero-Knowledge Client-Side Background Decryption**: Mengimplementasikan dekripsi kriptografi E2EE (Web Crypto ECDH P-256 + HKDF + AES-256-GCM) langsung di dalam Service Worker (`sw.js`) dengan membaca private key pengguna dari IndexedDB (`wuzz_crypto_db`). Server Go tetap memegang prinsip Zero-Knowledge (tidak mengetahui plaintext pesan), sementara notifikasi push OS menampilkan isi teks pesan asli secara aman dan transparan layaknya WhatsApp Web dan Signal.
    - Helper `lib/pushNotification.ts` untuk registrasi VAPID, subscribe, unsubscribe, dan auto-sync.
  - **UI/UX Pengaturan Notifikasi & PWA Install Engine**:
    - Toggle ON/OFF Push Notification di `ProfileModal.tsx` dengan indikator status izin (*Diizinkan / Diblokir Browser / Belum Diizinkan*).
    - Tombol Header **"📲 Instal App"** di `Sidebar.tsx` yang memicu dialog instalasi resmi sistem operasi via event `beforeinstallprompt`, serta otomatis tersembunyi 100% (*auto-hide*) saat aplikasi dibuka dalam Standalone PWA Mode.
  - **Pengujian E2E & Unit Test 100% PASS**:
    - `TestSQLUserStore_PushSubscriptions`: CRUD database SQLite.
    - `TestNotificationHandler_Endpoints`: Verifikasi REST handler VAPID, Subscribe, dan Unsubscribe.
    - `TestE2E_PushNotificationLifecycle`: Pengujian alur utuh registrasi -> offline push dispatch -> unsubscribe.
- [x] **Milestone 7.4: Android PWA Background Web Push Reliability & Key Persistence (SW v1.0.5)**:
  - **Static VAPID Key Persistence**: Mengonfigurasi pasangan kunci VAPID publik-privat statis permanen di Fly.io Secrets dan Go push engine fallback untuk mencegah rotasi kunci otomatis yang menggugurkan token FCM/Web Push browser.
  - **Dynamic Subscription Re-sync on Key Mismatch**: Menambahkan verifikasi `applicationServerKey` pada `frontend/lib/pushNotification.ts`. Jika kunci server berubah atau token lama tidak cocok, browser otomatis melakukan `unsubscribe()` dan registrasi ulang instan.
  - **Android LevelDB Lock Bypass via CacheStorage**: Memperbarui `frontend/public/sw.js` (v1.0.5) untuk membaca private key dari `CacheStorage` (`wuzz-crypto-keys`) dalam waktu < 1ms saat PWA di-kill atau dalam status background OS Android.
  - **Direct Message Recipient Fallback**: Menambahkan resolusi anggota direct room `dm_userA_userB` di `backend/internal/push/push.go` agar notifikasi push tetap terkirim meskipun entri relational table belum diinisialisasi.
- [x] **Milestone 7.5: E2EE Single Active Device & Key Conflict Guard (Opsi A)**:
  - **Database Schema Non-Destruktif**: Menambahkan kolom `key_version` (INTEGER DEFAULT 1) dan `active_device_id` (TEXT DEFAULT '') di tabel `users`.
  - **Device-Aware Key Management**: `UpdatePublicKeyWithDevice` menolak penimpaan kunci dari device berbeda dengan error `ErrKeyConflict` (HTTP 409 Conflict `KEY_ALREADY_REGISTERED`).
  - **Explicit Key Rotation**: Endpoint `POST /api/users/public-key/reset` untuk rotasi kunci resmi ke perangkat baru yang menginkrementasikan `key_version`.
  - **Frontend UI Conflict Modal (`DeviceConflictModal.tsx`)**: Dialog interaktif untuk memilih antara membatalkan sesi atau mereset kunci ke perangkat baru, serta penanganan sesi kedaluwarsa saat kunci dirotasi dari perangkat lain.
  - **Pencegahan Ketidaksinkronan Safety Number**: Menjamin fingerprint Safety Number selalu 100% konsisten antar perangkat dan percakapan.
- [x] **Milestone 7.6: Zero-Knowledge QR Code Key Migration (Opsi 2)**:
  - **Tabel `device_transfer_sessions`**: Penyimpanan paket ciphertext sesi sementara dengan batas waktu kedaluwarsa (`expires_at`, TTL 5 menit) dan status penggunaan sekali pakai (`is_used`).
  - **Atomic Transaction & One-Time Retrieval**: Endpoint `POST /api/users/transfer/create` dan `POST /api/users/transfer/consume` yang menandai status `is_used = true` dan mengalihkan `users.active_device_id` ke perangkat baru secara atomik dalam 1 transaksi database.
  - **Kriptografi Hybrid E2EE**: Menggunakan AES-256-GCM dengan kunci turunan PBKDF2 (100.000 iterasi, SHA-256) dari 256-bit entropy random token, menjamin private key tidak pernah menyentuh server dalam bentuk plaintext.
  - **Komponen Frontend & Deep Link**: `DeviceTransferModal.tsx` (mode QR generator dengan live countdown timer dan fallback salin kode manual), tombol integrasi di `ProfileModal.tsx` dan `DeviceConflictModal.tsx`, serta halaman deep link otomatis `/transfer?token=...`.
  - **Unit Test Komprehensif**: `TestTransferHandler_Lifecycle` dan `TestTransferHandler_ExpiredSession` lulus 100% (atomic consume, anti-replay 410 Gone, unauthorized 403 Forbidden, expired TTL).
- [x] **Milestone 7.7: Hard Blocker UI, In-App Camera QR Scanner, Fail-Closed E2EE Guard, & Single-Session WebSocket Kick**:
  - **Hard Blocker UI Guard**: Layar chat di belakang modal konflik terkunci total dan tidak dirender ke DOM saat terjadi konflik perangkat. Tombol back HP dan gestur dismissal otomatis diarahkan ke `logout()` bersih.
  - **In-App Camera QR Scanner (`html5-qrcode`)**: Terintegrasi viewfinder kamera pemindai QR langsung di dalam `DeviceTransferModal.tsx` dengan auto-detection token URL, eliminasi kebutuhan aplikasi luar, dan pembersihan stream kamera otomatis.
  - **Smart Tab Filtering**: Tab "Buat QR (Perangkat Lama)" otomatis disembunyikan pada perangkat baru (`hideGenerate={true}`), mencegah kebingungan dan menghilangkan pesan error *"Kunci keamanan lokal tidak ditemukan"*.
  - **Fail-Closed E2EE Guard**: Pengiriman pesan teks/media pada direct room otomatis dibatalkan jika kunci AES sesi belum terverifikasi di perangkat, menjamin 0% kebocoran pesan plaintext.
  - **Single-Session WebSocket Kick**: Backend Go `Hub.Register` mendeteksi login baru dari UserID yang sama, mengirim event `SESSION_REPLACED`, dan memutus koneksi WebSocket perangkat lama secara instan.
  - **Unit Test Baru**: `TestHub_SingleActiveDeviceKick` (100% PASS).

- **Backend Go & Frontend Next.js telah LIVE di Production!**
  - Backend: `https://wuzz-chat-backend.fly.dev`
  - Frontend: `https://chat.wuzzhub.id` & `https://wuzz-chat.vercel.app`
- Terhubung aktif ke:
  - Supabase PostgreSQL Database (`DATABASE_URL`)
  - Supabase Storage Bucket (`wuzz-chat-media`)
  - Upstash Redis Cluster Pub/Sub (`REDIS_URL`)
- Seluruh pengujian unit & integrasi E2E lulus 100%.

---

### 🚩 CHECKPOINT (16 September 2026, Sesi 1): E2EE Device Conflict & PWA Key Transfer

- **Status Pengerjaan (100% Sukses & Live di Production):**
  1. [x] **Single-Active Device E2EE Stabilization**: Masalah bentrok saling tendang antara Device 1 & Device 2 selesai total (Strict `e2eeVerified` socket gatekeeper & graceful 409 handling).
  2. [x] **Mobile Nested Modal History Decoupling**: Memperbaiki bug tombol *"Pindah Kunci via QR Code / Kode"* yang sebelumnya tertutup seketika (< 10ms) akibat benturan `window.history.back()` pada hook `useModalBackHandler`.
  3. [x] **PWA Offscreen Image QR Processor**: Mengeliminasi error *"Container pemindai tidak siap"* saat upload foto/screenshot QR code dengan membuat dedicated offscreen processor (`qr-file-scanner-box`).
  4. [x] **PWA Camera Gesture Guard**: Mematikan auto-start kamera background agar tidak diblokir oleh Android WebAPK Permissions Policy.
  5. [x] **Pengguna Mengonfirmasi**: Transfer sesi dan pemindahan kunci E2EE di PWA telah berhasil (**"oke berhasil"**).

---

### 🚩 CHECKPOINT (16 September 2026, Sesi 2): PWA Android Camera & Mobile Viewport Bug Fixes

- **Status Pengerjaan (100% Sukses & Live di Production via `main`):**

  #### 🔧 Bug Fix 1: Camera Permission Dialog Tidak Muncul di Android PWA
  1. [x] **Pre-Warm Permission Strategy** (`DeviceTransferModal.tsx`): Merefaktor `startScanner()` agar memanggil `navigator.mediaDevices.getUserMedia()` sebagai **langkah pertama sebelum `await` apapun**, sehingga gesture token user masih hidup dan dialog permission Android dapat muncul. Sebelumnya, 3+ lapisan `await` (`getCameras` → `Html5Qrcode.start`) memutus gesture token sehingga Chrome Android langsung `NotAllowedError` tanpa menampilkan dialog.
  2. [x] **Native Camera Intent Capture** (`DeviceTransferModal.tsx`): Menambahkan fallback tombol "📷 Foto via Kamera Native" yang menggunakan `<input type="file" accept="image/*" capture="environment">` — memicu intent kamera native Android system camera yang terbukti berhasil meski izin kamera WebView belum diberikan. Tombol ini tampil setelah error kamera terdeteksi.
  3. [x] **PWA Manifest Camera Permission Declaration** (`manifest.json`): Menambahkan `"permissions": ["camera"]` di manifest untuk deklarasi izin kamera pada saat instalasi WebAPK di Android, sehingga izin kamera muncul di daftar izin Pengaturan Aplikasi Android.
  4. [x] **Catatan Platform**: Kamera streaming/live scan tetap hanya bisa diaktifkan sepenuhnya via HTTPS dengan izin kamera di browser settings; tombol kamera native (`capture`) terbukti berhasil sebagai workaround yang solid. Jika ingin akses kamera native penuh (live scanner), solusi terbaik adalah Android Native App.

  #### 🔧 Bug Fix 2: Tampilan Chat Naik ke Atas Setelah Device Transfer
  5. [x] **Mobile Viewport Displacement Fix** (`globals.css`, `ChatWindow.tsx`, `DeviceTransferModal.tsx`, `page.tsx`): Mengunci `.chat-app-container` pada mobile dengan `position: fixed` dan `overscroll-behavior: none` untuk mencegah displacement viewport. Mengganti `bottomRef.scrollIntoView()` dengan `containerRef.scrollTo()` di ChatWindow agar scroll tidak menggeser window keseluruhan. Menambahkan `window.scrollTo(0, 0)` pada transisi room dan penutupan modal transfer untuk memastikan halaman kembali ke posisi teratas.

  #### 🔧 Bug Fix 3: Header Chat Keangkat Saat Keyboard Virtual Muncul
  6. [x] **Android Virtual Keyboard Header Fix** (`layout.tsx`, `globals.css`, `page.tsx`): Menambahkan `interactiveWidget: 'resizes-content'` pada viewport metadata agar layout di-resize (bukan di-pan) saat keyboard virtual muncul. Menghapus constraint `100dvh` yang rigid dari mobile container agar container beradaptasi smooth dengan ukuran keyboard. Menambahkan listener `visualViewport` dan `window scroll` di `page.tsx` untuk mengunci `window.scrollY` selalu di 0 sehingga header tidak pernah keluar dari viewport.

---

### 🚩 CHECKPOINT (16 September 2026, Sesi 3): Milestone 8.4 — IndexedDB Message Cache & E2EE Continuity

- **Status Pengerjaan (100% Selesai & Terverifikasi Build 0 Error):**
  1. [x] **Local Storage Engine (`messageCache.ts`)**: Modul IndexedDB kustom (`wuzzchat_msg_db`) dengan store `messages`, index `by_room`, anti-downgrade receipt status weight (`pending` < `sent` < `delivered` < `read`), dan fungsi batch `cacheMessages`, `getCachedMessages`, `updateCachedMessageStatus`, `revokeCachedMessage`, `deleteCachedMessage`, serta `clearRoomCache`.
  2. [x] **Cache-First Instant Room Load (`page.tsx`)**: Mengurangi perceived loading time menjadi 0ms saat room dibuka dengan memuat snapshot lokal IndexedDB terlebih dahulu ke reducer UI sebelum server response tiba.
  3. [x] **Write-Through Synchronization (`page.tsx`)**: Integrasi cache sinkron di seluruh titik mutasi pesan (pesan masuk WebSocket, pengiriman pesan mandiri optimistik & terkonfirmasi, pembaruan tanda terima, penarikan pesan untuk semua orang, penghapusan lokal untuk saya, dan hapus riwayat room).
  4. [x] **E2EE Readability Continuity**: Bob tetap dapat membaca seluruh pesan lama secara utuh meskipun Alice me-reset perangkat dan mengunggah pasangan kunci E2EE baru, karena pesan tersimpan persisten dalam status terdekripsi di IndexedDB Bob.
  5. [x] **Security Key Change Detection & UI (`page.tsx`, `MessageBubble.tsx`, `globals.css`)**: Deteksi perubahan public key lawan bicara via `localStorage` + `lastKnownPeerKeyRef` saat dekripsi, dengan penyisipan pesan sistem amber bertema `security-notice` ke timeline percakapan layaknya WhatsApp.
  6. [x] **Fix Bug 2-Device Conflict Reset Redirect & Anti-Race Condition (`page.tsx`)**:
     - Memperbaiki bug di hard blocker `DeviceConflictModal` di mana `onClose` salah mengarahkan ke `handleDeviceConflictLogout` saat user mengklik "Reset & Masuk di Perangkat Ini", yang menyebabkan Device 2 terlempar kembali ke `/login` dan menimbulkan perebutan sesi enkripsi (*ping-pong race condition*).
     - Diperbaiki menjadi `onClose={() => setDeviceConflict({ isOpen: false })}` sehingga Device 2 langsung masuk ke obrolan secara mulus.
     - Menambahkan pembersihan kunci lokal `clearLocalKeyPair(user.id)` saat logout konflik agar perangkat lama bersih dari sisa kunci usang saat user login ulang.
     - Menambahkan script pengujian simulasi otomatis 2-device ([`frontend/test-two-device-simulation.mjs`](../frontend/test-two-device-simulation.mjs)) yang memvalidasi otentikasi akun, 409 conflict detection, key reset, transfer sesi WebSocket, dan pengiriman `SESSION_REPLACED` ke Device 1 dengan 100% kelulusan.
  7. [x] **Decoupled WebSocket Connection & Room Switcher (Eliminasi Self-Kick & Race Condition `page.tsx`)**:
     - Memisahkan siklus hidup koneksi WebSocket dari state `roomId`. Sebelumnya, setiap kali user berpindah ruang obrolan atau menekan tombol `← Back` di mobile, koneksi WebSocket di-destroy dan dibuat ulang, yang memicu backend Hub mengirim `SESSION_REPLACED` ke koneksi lama yang belum tuntas di socket TCP (menendang diri sendiri).
     - WebSocket kini hanya diinisialisasi **SATU KALI** per sesi login, dan perpindahan ruang obrolan hanya mengirimkan event `{ type: 'join', room: roomId }` seketika (0ms reconnect).
  8. [x] **Anti-False-Logout on Slow Networks (`auth-context.tsx`)**:
     - Memperbaiki pengecekan `/api/auth/me` pada startup di mana `logout()` sebelumnya dipicu oleh sembarang nilai `error` (seperti koneksi lambat, timeout, atau status 500).
     - Kini `logout()` secara ketat **HANYA** dipanggil jika respon server adalah `status === 401` (Unauthorized/Token kadaluarsa sah), menjaga kestabilan sesi di jaringan seluler/HP yang lambat.
  9. [x] **Safe-Merge Server History with IndexedDB Cache (Anti-Ciphertext Overwrite `page.tsx`)**:
     - Mengatasi masalah di mana server history menimpa pesan yang sudah berhasil didekripsi di IndexedDB dengan placeholder `🔒 [Pesan Terenkripsi]` ketika lawan bicara pernah melakukan reset kunci di masa lalu.
     - Sistem safe-merge secara cerdas memeriksa cache lokal IndexedDB: jika hasil dekripsi server gagal tetapi teks asli tersedia di IndexedDB, teks asli dari cache lokal dipertahankan 100%.
  10. [x] **End-to-End Simulation 2-User (`test-two-user-e2ee-simulation.mjs`)**:
      - Pengujian live otomatis antara Alice dan Bob: Alice Device 1 chat ke Bob -> Alice pindah ke Device 2 (reset key) -> verifikasi chat lama di Bob tetap 100% terbaca jelas via IndexedDB Cache (tidak rusak/terenkripsi), dan chat baru dari Device 2 tetap sukses didekripsi dengan kunci baru. Hasil: 100% PASS.
  11. [x] **Android PWA vs Laptop Desktop Simulation (`test-android-pwa-simulation.mjs`)**:
      - Simulasi interaksi lintas platform: Laptop Desktop ThinkPad (Chrome) vs Handphone Samsung Galaxy S24 (Wuzz Chat PWA Standalone WebAPK).
      - Memvalidasi skenario Android OS Doze Mode / Background Sleep (socket teardown dan auto-reconnect tanpa memicu `SESSION_REPLACED` atau saling tendang).
      - Pengujian CacheStorage mock untuk Service Worker push background key caching.
      - Verifikasi kontinuitas linimasa di sisi Bob: pesan lama dari Laptop tetap terbaca jelas (IndexedDB cache) dan pesan baru dari Android PWA terdekripsi dengan kunci baru. Hasil: 100% PASS.
  12. [x] **Device Key Transfer & Anti-Race Condition Hardening**:
      - Backend Gatekeeper (`handler.go`): Validasi `device_id` saat HTTP upgrade handshake. Jika akun telah memiliki `active_device_id` di database dan klien yang mencoba konek memiliki `device_id` tidak cocok atau kosong, request ditolak langsung dengan status `HTTP 403 Forbidden` (`DEVICE_MISMATCH` / `SESSION_REPLACED`). Klien usang tidak akan pernah berhasil upgrade WebSocket dan tidak akan bisa menendang perangkat aktif yang sah.
      - Backend Hub (`hub.go`): Mengirim WebSocket Close Control Frame resmi `4001: SESSION_REPLACED` dan memperpanjang grace period flush ke 500ms (write timeout 1000ms) sebelum `conn.Close()`, mengeliminasi silent socket drop (code 1005) pada perangkat lama bahkan di lingkungan server lambat-medium atau latensi tinggi.
      - Frontend API Client (`api.ts`): Menambahkan safeguard timeout terkelola (15 detik untuk query REST umum, 60 detik untuk upload media) menggunakan `AbortController` agar UI tidak macet/menggantung jika server sedang lambat atau kelebihan beban.
      - Frontend (`ws-client.ts` & `page.tsx`): Menautkan `device_id` pada URL koneksi (`/ws?token=...&device_id=...`) dan menambahkan proteksi pada `onclose` untuk code 4001 / `SESSION_REPLACED`, menghentikan auto-reconnect permanen agar tidak terjadi ping-pong disconnect / saling tendang antar perangkat.
      - Frontend (`DeviceTransferModal.tsx`): Menambahkan helper `downscaleImageFile` yang otomatis mengompresi foto kamera HP beresolusi tinggi (12MP–50MP) ke dimensi optimal 1200px sebelum dipindai `Html5Qrcode`, menyelesaikan kegagalan deteksi barcode ZXing pada kamera smartphone modern.
      - Frontend (`DeviceConflictModal.tsx`): Menambahkan tombol *"📲 Ambil Alih Sesi Kembali ke Perangkat Ini via QR"* saat `isRotated: true`, mengeliminasi dead-end UX yang memaksa user logout dan mengetik password ulang.
      - Frontend (`keyStore.ts`): Memperbaiki `importAndSaveTransferredKeyPair` agar menggunakan `PUT /api/users/public-key` (zero-rotation) dan menambahkan safeguard pemulihan `userId` dari storage, menjaga versi kunci tetap konsisten tanpa rotasi semu.
      - Test (`test-qr-device-transfer-simulation.mjs`): Script simulasi transfer 2-arah lengkap (HP -> Laptop via Kamera, Laptop -> HP via Foto QR) dengan pesan Bob tetap terbaca 100% di semua siklus dan Key Version tetap konstan.
   13. [x] **Soft Tri-Color Glassmorphism Redesign & Modular Avatar Architecture**:
       - Frontend Tokens (`globals.css`): Implementasi palet 3 warna harmonis (Soft Azure `#3b82f6` utama, Soft Lavender `#818cf8` sekunder, Soft Coral `#f472b6` tersier) dengan specular border dan ambient background radial lighting.
       - Modular Avatar Generator (`avatarColor.ts`): Utilitas murni deterministik berbasis hash dengan 8 variasi warna pastel dan border glow, terintegrasi ke seluruh komponen (Sidebar, StatusBar, MemberListModal, ContactProfileModal, Call Modals).
       - Mobile & High-Contrast Polish: Slate Frosted Glass pada bubble pesan masuk (`rgba(30, 41, 59, 0.88)`), penajaman timestamp sendiri (`rgba(255, 255, 255, 0.88)`), read receipts Electric Cyan (`#67e8f9`), dan dark glass quote reply box (`rgba(0, 0, 0, 0.38)`).
   14. [x] **Peer Message Avatar & Glassmorphism Detailing (Option 4)**:
       - Peer Bubble Mini Avatar (`MessageBubble.tsx` & `globals.css`): Mini avatar deterministik (28px Desktop, 26px Mobile) di samping bubble pesan masuk (peer), terintegrasi dengan layout `.message-row-inner` dan `.message-content-wrapper` untuk pesan aktif maupun pesan ditarik/dihapus (`is_deleted`).
       - Sidebar User Profile Card Polish (`Sidebar.tsx` & `globals.css`): Specular top-border highlight, inset glass shadow, dan indikator panah chevron mini untuk interaksi modal profil.
       - Active Filter Pills Polish (`globals.css`): Soft Azure-Lavender specular gradient dengan glowing border pada pill kategori chat aktif.
   15. [x] **Ultra-Modern Aurora Glassmorphism Header Redesign**:
       - Ambient Aurora Mesh Lighting (`globals.css`): Pendaran radial halus Soft Azure (`rgba(59, 130, 246, 0.3)`) dan Soft Lavender (`rgba(168, 85, 247, 0.22)`) di belakang header dengan frosted glass `backdrop-filter: blur(20px) saturate(180%)`.
       - Integrated Profile Avatar Button (`Sidebar.tsx` & `globals.css`): Mengintegrasikan avatar profil pengguna langsung ke pojok kanan atas berdampingan dengan tombol lonceng notifikasi (dengan online dot dan specular ring), mengeliminasi kotak profil besar di tengah dan menghemat ~80px ruang vertikal di layar smartphone.
       - Futuristic Emblem Branding (`Sidebar.tsx` & `globals.css`): Emblem logo kilat berpendar dengan gradien modern di samping teks `WuzzChat` yang bersih dan minimalis.
   16. [x] **Modular Emoji Picker & Flagship Precision Chat Input Bar**:
       - Modular Emoji Catalog (`emojis.ts`): Modul katalog terisolasi dengan 5 kategori (Wajah, Gestur, Hati, Populer, Hewan & Alam) yang mudah diperluas tanpa menyentuh komponen UI.
       - Frosted Glass Emoji Picker Tray (`MessageInput.tsx` & `globals.css`): Panel popover pemilih emoticon dengan navigasi tab kategori, dismiss klik luar / Escape, dan penyisipan instan di kursor textarea.
       - Precision Flagship Input Layout: Placeholder `"Message"`, kapsul pil organik (`border-radius: 24px`), perataan optik seimbang (`😊` kiri, `📎` kanan teks), dan tombol aksi rekam suara / kirim melayang (*floating circular button 48x48px*) mandiri gaya WhatsApp & Telegram.
   17. [x] **High-Contrast SVG Read Receipt & Electric Neon Cyan Glow Engine**:
       - Reusable Vector Receipt Component (`ReceiptIcon.tsx`): Menggantikan karakter teks tipis `✓✓` dengan komponen vektor SVG standar WhatsApp/Telegram (`stroke-width: 2`, 45-degree parallel geometry) yang tajam di semua resolusi layar (baik di bubble chat maupun riwayat percakapan sidebar).
       - Electric Neon Cyan Contrast Guard (`globals.css`): Memperbaiki isu kontras rendah *blue-on-blue* pada bubble pesan keluar (Soft Blue-Indigo) menggunakan warna Electric Neon Cyan (`#00f2fe`) yang didukung filter ganda: dark drop shadow (`rgba(0, 0, 0, 0.95)`) sebagai garis tepi kontras dan neon glow aura (`rgba(0, 242, 254, 0.9)`) sehingga status terbaca menyala tajam dan terbaca seketika.
   18. [x] **Browser History Stack & Mobile Back Navigation Hardening (v0.1.1 / SW v1.0.6)**:
       - **Root Cause Resolution**: Mengeliminasi duplikasi entry browser history pada navigasi room di `frontend/app/chat/page.tsx` di mana sebelumnya `window.history.pushState` dieksekusi bersamaan dengan `router.push`, melipatgandakan entry history untuk setiap obrolan.
       - **Clean SPA History Flow**: Menggunakan `router.push` tunggal saat memasuki room dan `router.replace('/chat')` saat kembali ke home/sidebar. Tombol Back browser/HP kini keluar dari linimasa dengan bersih tanpa berputar-putar di history stack room sebelumnya.
       - **Cache Busting & Release**: Bump versi Frontend ke `0.1.1` (`package.json`) dan Service Worker cache ke `wuzzchat-sw-v1.0.6` (`sw.js`) dengan mekanisme auto-purge cache lama untuk memastikan pembaruan langsung aktif di browser seluler klien.
   19. [x] **Interactive Profile Studio, Verified Badge & Unified Real-Time Avatar Engine (17 September 2026)**:
       - **Redesain ProfileModal Bertab Modern**: Menata ulang modal profil menjadi 3 tab intuitif: *Profil* (nama tampilan, bio preset, upload foto asli & Avatar Studio), *Media* (toggle kompresi otomatis & pembersih cache media IndexedDB), dan *Keamanan* (Transfer Kunci QR, Safety Number).
       - **Interactive Avatar Studio (`AvatarStudio.tsx`)**: Studio pemilihan avatar interaktif dengan 3 opsi fleksibel: (1) Unggah Foto Asli (dengan kompresi WebP otomatis max 512px via `imageCompressor.ts`), (2) Pilihan 3D Preset Emoji Populer (Robot, Astronot, Kucing, Ninja, Alien, dsb.), dan (3) Pembuat Avatar Inisial Dinamis dengan 8 pilihan gradien warna elegan.
       - **Verified Badge Indicator (`VerifiedBadge.tsx`)**: Komponen visual centang biru (*blue checkmark*) dengan tooltip terpercaya untuk akun terverifikasi (`is_verified`), tampil harmonis di header profil, daftar percakapan, hasil pencarian user, dan modal profil kontak.
       - **Komponen Universal `UserAvatar.tsx`**: Komponen avatar terpusat yang menggantikan render inisial teks polos lama di seluruh aplikasi, mendukung tag `<img>` untuk foto asli/base64 dengan error fallback inisial cerdas, serta status dot online hijau terintegrasi.
       - **Sinkronisasi Backend SQL `peer_avatar_url`**: Memperbarui struct `ConversationItem` dan query SQL `GetUserConversations` di `backend/internal/store/user_store.go` (PostgreSQL & SQLite) agar menyertakan `peer.avatar_url`, mengatasi kendala foto kontak yang sebelumnya tidak tampil di daftar percakapan.
       - **End-to-End Chat Header Data Flow**: Menghubungkan `peerAvatarUrl` dan `peerUserId` ke `ChatState` di `frontend/app/chat/page.tsx`, mengalirkannya langsung ke `StatusBar.tsx` untuk menampilkan foto profil kontak secara real-time saat ruang chat dibuka.
   20. [x] **Anti-Stale History Overwrite & Offline Contact Profile Resolution (17 September 2026)**:
       - **Anti-Stale History Overwrite Guard**: Mengeliminasi bug penimpaan nama kontak di header chat dari event WebSocket `history` (`page.tsx`), mempertahankan nama resmi terbaru dari database/profil (`found.title`) agar tidak tertimpa snapshot nama lampau dari tabel `messages`.
       - **Offline Contact Profile Resolution (`StatusBar.tsx`)**: Memperbaiki modal Info Kontak (`ContactProfileModal`) agar mengutamakan `peerUserId` (UUID unik) alih-alih `peerNickname`, memastikan profil kontak selalu 100% ditemukan via `/api/users/profile?id=<UUID>` meskipun lawan bicara sedang offline.
       - **1-on-1 Direct Chat Sender Label Cleanup**: Menghilangkan label nama pengirim yang berlebihan di atas balon pesan pada percakapan 1-on-1 (`MessageBubble.tsx`) sesuai standar industri WhatsApp & Telegram, serta menghubungkan `UserAvatar` pada mini avatar pesan lawan bicara.


    21. [x] **Security Hardening Registration & Anti-Impersonation Filter (17 September 2026)**:
        - **Modular Validator Terpusat (`backend/internal/auth/validator.go`)**: Seluruh logika validasi pendaftaran dieksternalisasi ke `ValidateRegistration()` — dapat diuji secara mandiri.
        - **Batasan Karakter & Panjang**: `username` 3-30 karakter (regex `^[a-zA-Z0-9_.-]+$`), `password` 6-128 karakter (Bcrypt DoS guard), `display_name` maks 50 karakter.
        - **Filter Kata Terlarang Hybrid (3 Lapisan)**:
          - *Substring* (blokir jika mengandung): `jancok`, `puki`, `pepek`, `semantic`.
          - *Brand/sensitif prefix/suffix* (blokir jika diawali/diakhiri dengan pemisah): `admin`, `official`, `support`, `wuzz`, `verified`, `moderator`, `staff`, `helpdesk`, `security`, `team`, `service`, `contact`, `info`.
          - *Exact match* (blokir hanya jika persis sama): `bot`, `dev`, `api`, `chat`, `null`, `undefined`, `root`, `system`, `anonymous`.
        - **Anti-DoS Body Cap**: `http.MaxBytesReader` 64 KB pada endpoint registration.
        - **Fail-Closed BOLA Guard (`ws/client.go`)**: `isAuthorizedForRoom` menolak akses jika ada error DB.
        - **JWT Runtime Warning (`auth/jwt.go`)**: `sync.Once` warning jika `JWT_SECRET` kosong di environment.
        - **Tests**: `validator_test.go` (33 cases) & `auth_register_test.go` (11 cases) — 100% pass.
        - **Frontend Validation (`register/page.tsx`)**: Regex & batas panjang real-time sebelum request.
        - **Deployment**: Live di Fly.io production — health check `{"status":"ok"}` selesai.

- **🎯 Next Milestone:**
  1. [x] **Milestone 8.2: Group Chat Engine & Member Management** — Percakapan multi-user, role Admin/Member, multicast WebSocket broadcast, unread count per-anggota, dan Bad Words Sensor Filter.
  2. [x] **Milestone 8.3: Message Management Suite** — Edit pesan (15 menit), forward pesan, pin chat & pin message, starred message, dan in-chat search.
  3. [ ] *(Opsional Future)* Android Native App untuk akses kamera native penuh (Live QR Scanner tanpa batasan WebAPK permissions).


---

## 📂 Struktur File Utama Proyek

```text
wuzz-chat/
├── docs/
│   ├── ROADMAP.md                  -> Master Roadmap Fase 1 s/d 7
│   ├── ARCHITECTURE.md             -> Desain database (ERD), WS protocol, & REST API
│   ├── SECURITY_AND_PERFORMANCE.md -> Dokumentasi lengkap arsitektur keamanan & performa
│   └── PROGRESS.md                 -> Dokumen status pengerjaan ini
├── backend/
│   ├── internal/
│   │   ├── api/            -> REST Handlers (auth_handler.go, chat_handler.go)
│   │   ├── auth/           -> JWT helper & RequireJWT middleware
│   │   ├── store/          -> SQLUserStore, SQLMessageStore, Auto-migration
│   │   └── ws/             -> Hub WebSocket, Client connection, presence
│   ├── main.go             -> Server entry point & routing
│   └── .env                -> Konfigurasi Supabase PostgreSQL
├── frontend/
│   ├── app/
│   │   ├── chat/           -> Sidebar, StatusBar, ChatWindow, MemberListModal, page.tsx
│   │   ├── login/          -> Halaman Login
│   │   ├── register/       -> Halaman Register
│   │   └── globals.css     -> Design system & 2-column styles
│   ├── lib/
│   │   ├── api.ts          -> REST API client helper
│   │   ├── auth-context.tsx-> Global Auth Provider
│   │   ├── avatarColor.ts  -> Modular Deterministic Soft Avatar Color Generator
│   │   ├── sound.ts        -> Web Audio API procedural sound synthesizer
│   │   ├── types.ts        -> TypeScript definitions
│   │   └── ws-client.ts    -> WebSocket abstraction
│   └── server.js           -> Custom Next.js server & proxy layer
└── README.md
```

---

## 🔮 Future Backlog — Catatan Teknis Pengembangan Mendatang

Bagian ini mencatat temuan arsitektur dan pekerjaan yang BELUM dikerjakan namun SUDAH dianalisa sehingga tidak perlu investigasi ulang saat waktunya tiba.

### 📌 [BACKLOG-1] User Verified Account — Milestone 9.1

**Tanggal Analisa & Implementasi**: 17 September 2026

**Status Engine**: ✅ **SELESAI DIIMPLEMENTASI SECARA END-TO-END (Core Engine Live)**

**Temuan & Detail Implementasi**:
- ✅ Backend `is_verified BOOLEAN` **sudah diimplementasi** di struct `User` Go (`user_store.go`) dan semua query SELECT (`GetUserByID`, `GetUserByUsername`, `GetUserByUsernameOrDisplayName`, `SearchUsers`)
- ✅ Backend `PeerIsVerified bool` (`peer_is_verified`) **sudah diimplementasi** di struct `ConversationItem` Go (`user_store.go`) dan query `GetUserConversations` (PostgreSQL & SQLite)
- ✅ Auto-migration `ALTER TABLE users ADD COLUMN IF NOT EXISTS is_verified BOOLEAN DEFAULT false` sudah aktif di `sql.go`
- ✅ Frontend `is_verified?: boolean` dan `peer_is_verified?: boolean` terhubung di `frontend/lib/types.ts`
- ✅ Komponen `VerifiedBadge.tsx` terpasang dan live di seluruh touchpoint UI:
  - Sidebar daftar obrolan (`Sidebar.tsx`) membaca `peer_is_verified`
  - Header chat status bar (`StatusBar.tsx`) membaca `peerIsVerified`
  - Modal profil kontak lawan bicara (`ContactProfileModal.tsx`) membaca `is_verified`
  - Modal profil pengguna sendiri (`ProfileModal.tsx`) membaca `is_verified`
  - Chat state reducer (`page.tsx`) memelihara dan mendistribusikan `peerIsVerified`

**Pekerjaan Tersisa (Admin Tooling)**:
1. Buat endpoint admin: `PATCH /api/admin/users/:id/verify` → toggle `is_verified`
2. Buat tabel `admin_actions` untuk audit log setiap perubahan
3. Tentukan business logic kriteria verifikasi (pilihan: manual admin review / konfirmasi email domain / tier subscription)
4. Buat Admin Dashboard minimal untuk manajemen akun verified

**Estimasi Kompleksitas**: 🟡 Medium (backend 1-2 hari, frontend admin panel 1-2 hari)

---

### 📌 [BACKLOG-2] Avatar Premium Asset System — Milestone 9.2

**Tanggal Analisa**: 17 September 2026

**Temuan**:
- ✅ `users.avatar_url TEXT` sudah ada — ini tetap menjadi "slot aktif" yang dirender seluruh UI
- ❌ Tidak ada tabel `avatar_assets` / `user_avatar_inventory` — perlu dibuat dari nol
- ❌ Tidak ada sistem wallet / in-app currency — perlu desain terpisah
- ✅ Frontend `UserAvatar.tsx` sudah universal — tidak perlu diubah, tinggal mengisi `avatar_url` dari sistem baru

**Skema Tabel yang Perlu Dibuat (Migration)**:
```sql
-- Katalog avatar (dikelola admin)
CREATE TABLE avatar_assets (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(100) NOT NULL,
    category    VARCHAR(50) NOT NULL,   -- 'emoji' | 'illustration' | 'animated'
    preview_url TEXT NOT NULL,
    asset_url   TEXT NOT NULL,
    price       INTEGER NOT NULL DEFAULT 0,  -- 0 = gratis
    is_free     BOOLEAN NOT NULL DEFAULT false,
    created_at  TIMESTAMP DEFAULT NOW()
);

-- Inventory avatar per user
CREATE TABLE user_avatar_inventory (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    asset_id    UUID NOT NULL REFERENCES avatar_assets(id),
    source      VARCHAR(20) NOT NULL DEFAULT 'purchased',  -- 'purchased' | 'gifted' | 'promo'
    acquired_at TIMESTAMP DEFAULT NOW(),
    UNIQUE(user_id, asset_id)
);

-- Audit log aksi admin
CREATE TABLE admin_actions (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id       UUID NOT NULL REFERENCES users(id),
    target_user_id UUID REFERENCES users(id),
    action         VARCHAR(50) NOT NULL,  -- 'verify' | 'unverify' | 'ban'
    notes          TEXT,
    created_at     TIMESTAMP DEFAULT NOW()
);
```

**Endpoint REST yang Perlu Dibuat**:
| Method | Path | Keterangan |
|---|---|---|
| `GET` | `/api/avatar/catalog` | Katalog + status `owned` user login |
| `GET` | `/api/avatar/inventory` | Daftar avatar milik user |
| `POST` | `/api/avatar/equip` | Aktifkan avatar dari inventory |
| `POST` | `/api/wallet/purchase/avatar` | Beli dengan in-app currency |
| `POST` | `/api/admin/avatar` | Upload avatar baru (admin) |
| `DELETE` | `/api/admin/avatar/:id` | Hapus dari katalog (admin) |

**Komponen Frontend yang Perlu Dibuat**:
- `AvatarMarketplace.tsx` — Grid katalog avatar premium
- `AvatarInventory.tsx` — Drawer koleksi milik user
- Integrasi ke `AvatarStudio.tsx` sebagai opsi ke-4: *"Koleksi Premium-ku"*

**Estimasi Kompleksitas**: 🔴 Tinggi (backend 3-5 hari, frontend 3-4 hari, payment/wallet design terpisah)

**Referensi Arsitektur**: Lihat [`docs/ARCHITECTURE.md#10-arsitektur-monetisasi--trust`](./ARCHITECTURE.md) untuk desain lengkap alur sistem.

---

### 📌 [MILESTONE] UUID-First Identity Architecture Migration (Full-Stack)

**Tanggal Implementasi**: 17 September 2026

**Status**: ✅ **SELESAI & DEPLOYED** (Live di Fly.io, Merged ke `main`)

**Latar Belakang & Motivasi**:
Sebelumnya, beberapa bagian sistem menggunakan `display_name` / `nickname` (string mutable) sebagai identifier untuk logika otorisasi, receipt tracking, dan ownership check. Ini menimbulkan risiko:
- User yang mengubah `display_name` akan menyebabkan riwayat chat dan receipt tracking salah identifikasi.
- Logika perbandingan berbasis string rentan terhadap edge case (case sensitivity, whitespace, dll.).
- Tidak ada jaminan immutability — dua user bisa berkolisi jika ada perubahan nama.

**Perubahan yang Diimplementasikan**:

**Backend**:
- `backend/internal/store/store.go`: Interface `MessageStore` diselaraskan:
  - `DeleteMessage(msgID, userID string, deleteForEveryone bool)`: Menghapus parameter `userNickname`. Validasi kepemilikan pesan untuk *Delete for Everyone* murni memverifikasi `msg.FromID == userID` (UUID).
  - `ToggleReaction(msgID, emoji, userID string)`: Parameter diganti menjadi `userID` (UUID). Reaksi emoji tersimpan dengan array UUID sehingga tidak pernah rusak jika user mengganti display name.
  - `MarkRoomMessagesAsRead(roomID, excludeUserID string)` & `MarkUserMessagesAsDelivered(userID string)`: Parameter murni UUID, query SQL memfilter menggunakan `from_id != ?`.
- `backend/internal/store/sql.go` & `memory.go`: Implementasi store mengadopsi interface UUID-first, menghilangkan klausa `LOWER(from_nickname)` dari SQL query, dan menambahkan guard `excludeUserID != ""` pada `MarkRoomMessagesAsRead`.
- `backend/internal/ws/client.go`:
  - `onReaction` meneruskan `c.ID` (UUID) ke `ToggleReaction`.
  - `onJoin` & `onReceipt` memanggil `MarkUserMessagesAsDelivered` dan `MarkRoomMessagesAsRead` menggunakan `c.ID` (UUID).
  - Siaran broadcast `delivered` receipt ke room lain saat user terhubung diproteksi guard `c.isAuthorizedForRoom(rID)` untuk mencegah kebocoran status ke room yang tidak sah.
- `backend/internal/api/chat_handler.go`: Endpoint `DeleteMessage` hanya meneruskan `claims.UserID` (UUID dari token JWT) tanpa passing `DisplayName`.
- `backend/internal/store/sql_test.go`: 4 skenario test `DeleteMessage` disesuaikan dengan signature baru (hanya UUID, tanpa DisplayName) — lulus 100%.

**Frontend**:
- `frontend/app/chat/page.tsx`: Peer discovery pada riwayat pesan room (`otherMsg`) diperbarui murni membandingkan `senderId !== myUserId` (UUID), menghapus seluruh fallback perbandingan teks `nickname`, `display_name`, dan `username`.
- `frontend/app/chat/MessageBubble.tsx`: `isSelf` logic memprioritaskan `msgSenderId === selfId` (UUID). `hasReacted` memprioritaskan kecocokan UUID `u === selfId`.
- `frontend/app/chat/Sidebar.tsx`: Tanda centang (`✓`/`✓✓`) di preview menggunakan `conv.last_sender_id === currentUser.id` (UUID).
- `frontend/app/chat/StatusBar.tsx`: `isPeerOnline` dan lookup peer menggunakan `peerUserId` (UUID).
- `frontend/app/chat/MemberListModal.tsx`: `isMe` check menggunakan `member.id === currentUser.id` (UUID).
- `frontend/lib/types.ts`: Interface `ConversationItem` diperkaya dengan field `last_sender_id?: string`.

**Efek Arsitektur**:
- Sistem kini **sepenuhnya tahan terhadap perubahan `display_name`** — riwayat chat, receipt tracking, dan ownership check tetap akurat.
- Tidak ada breaking change pada pesan-pesan lama — field `nickname`/`from_nickname` tetap ada sebagai display label, bukan identifier.
- **Anti-pattern** yang dibuang: `if (msg.from === user.nickname)` → **Pattern baru**: `if (msg.from === user.id)`

**Definition of Done (DoD) Checklist**:
- [x] Backend: `from_id` UUID sebagai primary identifier di semua query database
- [x] Backend: `c.ID` (UUID) di semua WebSocket event handling
- [x] Backend: `LastSenderID` di `ConversationItem`
- [x] Frontend: `isSelf` menggunakan UUID di `MessageBubble.tsx`
- [x] Frontend: `hasReacted` menggunakan UUID di `MessageBubble.tsx`
- [x] Frontend: `last_sender_id` di `Sidebar.tsx`
- [x] Frontend: UUID-based peer lookup di `StatusBar.tsx` & `page.tsx`
- [x] Frontend: UUID-based `isMe` di `MemberListModal.tsx`
- [x] Deployed ke Fly.io (backend live)
- [x] Merged `dev` → `main` → pushed ke GitHub
- [x] Dokumentasi diperbarui (ARCHITECTURE.md, BACKEND_API.md, SECURITY_AND_PERFORMANCE.md, PROGRESS.md, MOBILE_INTEGRATION_GUIDE.md)

---

### 🐛 Bugfix: Normalisasi Kontrak Payload Delete for Everyone (Frontend & Backend Sync)
**Tanggal**: 17 September 2026  
**Status**: ✅ **SELESAI & TERVERIFIKASI**

**Deskripsi Masalah**:
- Pengguna melaporkan bahwa saat menghapus pesan dengan opsi "Hapus untuk Semua Orang" (*Delete for Everyone*), teks pesan terhapus di layar pengirim (berubah jadi placeholder dihapus), namun lawan bicara masih dapat melihat teks pesan aslinya secara utuh.
- **Akar Masalah**:
  1. Frontend (`frontend/lib/api.ts`) mengirim body JSON `{ message_id, type: "for_everyone" }`.
  2. Backend Go (`backend/internal/api/chat_handler.go`) mencari struct field `DeleteForEveryone bool` (`json:"delete_for_everyone"`).
  3. Karena field `type` diabaikan oleh Go `json.Decoder`, nilai `DeleteForEveryone` selalu default `false`.
  4. Backend menganggap seluruh penghapusan sebagai *Delete for Me* (hanya menambahkan UUID pengirim ke `deleted_for_users` tanpa mengupdate kolom pesan atau memancarkan event WebSocket `message_deleted`).

**Solusi & Perbaikan**:
- **Backend (`backend/internal/api/chat_handler.go`)**: Memperluas parser request agar secara fleksibel membaca `type`, `delete_type`, `delete_for_everyone`, dan URL query parameters (`?for_everyone=true`).
- **Frontend (`frontend/lib/api.ts`)**: Memperbarui payload `deleteMessageApi` agar mengirimkan `delete_for_everyone: isForEveryone` sekaligus `type: deleteType` demi redundansi ganda (backward compatible dengan klien lama).
- **Automated Tests (`backend/internal/api/chat_handler_delete_test.go`)**: Menambahkan pengujian menyeluruh (4 skenario) untuk memverifikasi payload variasi format frontend, boolean, Delete for Me, dan proteksi otorisasi non-pengirim.

**Definition of Done (DoD) Checklist**:
- [x] Backend parser fleksibel: membaca `delete_for_everyone` (bool), `type` (string), `delete_type` (string), dan URL query `?for_everyone=true`
- [x] Frontend `deleteMessageApi` mengirim payload redundan ganda: `delete_for_everyone: true` + `type: "for_everyone"`
- [x] Backend broadcast event WebSocket `message_deleted` ke seluruh anggota room saat Delete for Everyone
- [x] Automated tests 4 skenario lulus 100% (`chat_handler_delete_test.go`)
- [x] Bug terverifikasi: lawan bicara sekarang menerima event `message_deleted` secara real-time
- [x] Deployed ke Fly.io production (`wuzz-chat-backend.fly.dev`) — Health check HTTP 200 OK
- [x] Merged `dev` → `main` → pushed ke GitHub remote

---

### 🚀 Milestone 8.2A: Core Group Chat Engine & Member Management (Subgroup-Ready, Public/Private, & E2EE-Ready)
**Tanggal**: 17 September 2026  
**Status**: ✅ **SELESAI & TERVERIFIKASI (Dev Branch)**  
**Branch Aktif**: `dev`

**Ringkasan Fitur & Perubahan Arsitektur**:
1. **Identitas & Skema Auto-Migration Database**:
   - Kolom baru pada tabel `conversations`: `title VARCHAR(255)`, `description TEXT`, `avatar_url TEXT`, `is_public BOOLEAN DEFAULT FALSE`, `group_username VARCHAR(64) DEFAULT NULL`, `parent_id VARCHAR(128) DEFAULT NULL`, `expires_at TIMESTAMP DEFAULT NULL`, `created_by VARCHAR(64) DEFAULT NULL`, `is_e2ee BOOLEAN DEFAULT FALSE`.
   - Kolom baru pada tabel `conversation_members`: `role VARCHAR(32) DEFAULT 'member'`.
   - Indeks performa baru: `idx_conv_parent`, `idx_conv_public`, `idx_conv_members_role`.
   - SQLite & PostgreSQL compatibility query: filter `WHERE (c.parent_id IS NULL OR c.parent_id = '')` pada `GetUserConversations` menjamin sub-grup masa depan tidak mengotori linimasa utama sidebar.
2. **Backend Group Store (`backend/internal/store/group_store.go`)**:
   - Transaksi database atomik (`*sql.Tx`): `CreateGroup`, `GetGroupDetails`, `GetGroupMembers`, `JoinPublicGroup`, `AddGroupMembers`, `RemoveGroupMember`, `UpdateMemberRole`, `UpdateGroupInfo`, `SearchPublicGroups`, `GetUserRoleInGroup`.
   - Unit test suite komprehensif (`group_store_test.go`) dengan SQLite in-memory: 100% lulus.
3. **Backend REST API (`backend/internal/api/group_handler.go`)**:
   - Endpoint terdaftar: `POST /api/groups`, `GET /api/groups/search`, `GET /api/groups/{id}`, `POST /api/groups/{id}/join`, `GET /api/groups/{id}/members`, `POST /api/groups/{id}/members`, `DELETE /api/groups/{id}/members/{userId}`, `PATCH /api/groups/{id}/members/{userId}/role`, `PATCH /api/groups/{id}`.
   - Unit test suite handler (`group_handler_test.go`): 100% lulus.
4. **Frontend Components**:
   - `CreateGroupModal.tsx`: Wizard 2 langkah pembuatan grup (Nama & toggle 🔒 Privat / 🌐 Publik + Pemilih anggota cerdas dengan tab Recent DM Contacts dan live user search via `/api/users/search`).
   - `GroupInfoDrawer.tsx`: Drawer profil grup, daftar anggota lengkap dengan badge role (`creator`, `admin`, `member`) dan centang biru verified, fitur promosi/demosi admin (hanya untuk creator), kick anggota, edit profil grup (creator/admin), dan leave group dengan konfirmasi aman.
   - `Sidebar.tsx`: Tombol "+ Grup" di header bar, integrasi pencarian grup publik pada filter global, render avatar grup (emoji / inisial).
   - `StatusBar.tsx`: Header chat dinamis mendukung grup (`groupDetails.title`), indikator `🔒 Wuzz Cloud` / `🌐 Grup Publik`, hitungan anggota, dan tombol aksi "Info Grup".
   - `MessageBubble.tsx`: Linimasa pesan grup dengan warna nickname deterministik unik per pengirim (`SENDER_COLORS`) ala WhatsApp / Telegram.
   - `page.tsx`: Pengambilan detail grup dinamis via `/api/groups/{id}`, bypass fail-closed pairwise ECDH crypto check untuk room grup, dan integrasi modal `GroupInfoDrawer`.

**Definition of Done (DoD) Checklist**:
- [x] Auto-migration database backend untuk kolom grup & peran anggota (`conversations` & `conversation_members`)
- [x] Indeks database `idx_conv_parent`, `idx_conv_public`, `idx_conv_members_role`
- [x] 9 REST Endpoints backend untuk grup diproteksi JWT & CORS
- [x] Automated tests backend: `go test -v ./...` 100% pass
- [x] Frontend build: `npm run build` 0 error (TypeScript & Turbopack)
- [x] Kompatibilitas Dual-Platform: Desktop split mode & Mobile single-screen mode
- [x] Proteksi slow/flaky server: `AbortController` 15 detik, disabled state tombol aksi, write-through offline cache
- [x] UI/UX Audit & Polish: Tampilan modal "+ Grup" (`CreateGroupModal.tsx`) dan "Info Grup" (`GroupInfoDrawer.tsx`) distandarisasi ke sistem desain Aurora Glassmorphic (fixed backdrop overlay `z-index: 1050`, modalScaleIn animation, dark form inputs, `.btn-secondary`, dan mobile bottom-sheet adaptation)
- [x] Dokumentasi Arsitektur Retensi Media Grup: Model Shared Media Hub berbasis TTL 7 hari di server (tanpa auto-delete saat first download ACK) dipadukan dengan auto-caching IndexedDB `wuzzchat_media_db` lokal
- [x] Dokumentasi Arsitektur Riwayat Pesan $O(\log N)$: Limitasi 50 pesan awal server via indeks komposit dipadukan dengan Cache-First load IndexedDB `wuzzchat_msg_db` dan rencana cursor pagination (Milestone 8.3)
- [x] Dokumentasi Semantik Tanda Terima Grup: Status `sent` / `delivered` ke room (pencegahan event storm tanpa tracking read per-anggota individu pada linimasa)

---

### 🚀 Milestone 8.2B: Ephemeral Sub-Groups & TTL Lifecycle Engine (Parent Gate, TTL Presets, AI Summary-Ready)
**Tanggal**: 18 September 2026  
**Status**: ✅ **SELESAI & TERVERIFIKASI (Dev Branch)**  
**Branch Aktif**: `dev`

**Ringkasan Fitur & Perubahan Arsitektur**:
1. **Identitas & Skema Auto-Migration Database**:
   - Kolom baru pada tabel `conversations`: `status VARCHAR(32) NOT NULL DEFAULT 'active'`, `ai_summary TEXT DEFAULT ''`.
   - Indeks komposit performa baru: `idx_subgroups_active ON conversations(parent_id, expires_at)`.
   - Identitas subgrup unik: Format `sub_<UUIDv4>` menjamin isolasi mutlak dari grup utama (`grp_<UUIDv4>`).
2. **Enforcement Identitas Immutable (DEC-008)**:
   - Seluruh logika otorisasi, relasi, perbandingan, dan filter di backend & frontend murni menggunakan variabel immutable (`user.id` / UUID, `conversation.id`, `parent_id`).
   - Tidak ada ketergantungan pada variabel mutable seperti `username`, `display_name`, atau nama grup.
3. **Parent-Membership Gate & RBAC Enforcement (Strict Fail-Closed)**:
   - Hanya Pembuat (`creator`) atau Admin (`admin`) grup induk yang dapat membuat topik forum baru (`handleCreateSubGroup` & `CreateSubGroup` -> HTTP 403 Forbidden bagi anggota biasa).
   - Bukan anggota grup induk tidak dapat melihat daftar subgrup (`handleGetSubGroups` -> HTTP 403 Forbidden).
   - Bukan anggota grup induk tidak dapat bergabung ke subgrup (`JoinSubGroup` -> HTTP 403 Forbidden).
   - Bukan anggota grup induk tidak dapat melihat detail subgrup (`GetGroupDetails` -> HTTP 403 Forbidden).
   - Bukan anggota grup induk tidak dapat mendengarkan WebSocket subgrup (`IsUserInConversation` -> fail-closed false).
4. **Preset Masa Aktif (TTL Presets)**:
   - Pilihan durasi terbatas hanya pada 1 minggu (`"7_days"`, default) dan 1 bulan (`"30_days"`).
5. **SubGroupTTLWorker (Background Go Daemon)**:
   - Worker Go non-blocking berkala dengan ticker 15 menit menjalankan `ExpireSubGroupsBatch` untuk mentransisikan subgrup kedaluwarsa ke status `'expired'`.
6. **Fail-Closed Write Gate & AI Summary Readiness**:
   - Subgrup yang kedaluwarsa dikunci menjadi *read-only*: WebSocket menolak pengiriman pesan baru (`sendError`) dan input textarea frontend di-disable.
   - Pesan dan riwayat subgrup tidak di-hard delete agar siap digunakan oleh worker AI Summarization di masa depan (`ai_summary`).
7. **Frontend Components & Dual-Platform Compatibility**:
   - `SubGroupListDrawer.tsx`: Drawer daftar topik aktif dengan hitungan mundur sisa waktu dinamis (`⏳ X hari lagi`), tombol gabung/buka, tombol buat topik yang di-hidden otomatis bagi anggota biasa, dan panel review izin bagi admin.
   - `CreateSubGroupModal.tsx`: Modal pembuatan subgrup bertema Aurora Glassmorphic dengan radio card preset durasi (1 minggu vs 1 bulan), validasi form, dan proteksi anti double-click.
   - `StatusBar.tsx`: Integrasi tombol `💬 Subgrup` pada grup utama, badge status subgrup, badge `Kedaluwarsa (Terkunci)`, dan tombol navigasi kembali `← [Nama Grup Utama]`.
   - `GroupInfoDrawer.tsx`: Tombol aksi `Lihat Topik & Subgrup Aktif`.

7. **Sub-Group Access Control Engine (Terbuka vs Privat)**:
   - Dukungan `is_public` boolean pada subgrup:
     - 🌐 **Terbuka**: Anggota grup induk dapat langsung bergabung secara mandiri (`Gabung & Buka`).
     - 🔒 **Privat**: Anggota grup induk harus mengajukan permohonan izin (`Minta Izin Gabung`) atau diundang oleh admin/creator.
   - **Tabel `conversation_join_requests`**: Skema relasional persisten mencatat antrean permohonan (`id`, `conversation_id`, `user_id`, `status`, `reviewed_by`, `created_at`, `updated_at`) dengan indeks komposit unik `(conversation_id, user_id)` untuk mencegah *duplicate requests*.
   - **Auto-Purge Kedaluwarsa**: Saat subgrup kedaluwarsa via `SubGroupTTLWorker` (`ExpireSubGroupsBatch`), seluruh data permohonan di `conversation_join_requests` langsung dihapus tuntas untuk menjaga kebersihan database.
   - **Panel Review Admin**: Admin/creator dapat melihat daftar permohonan pending via endpoint `GET /api/groups/{id}/join-requests` dan menyetujui/menolak via `POST /api/groups/{id}/join-requests/{requestId}/action`.
   - **Frontend Dynamic Action Buttons**: Kartu subgrup menampilkan badge 🌐 Terbuka vs 🔒 Privat, tombol `Gabung & Buka`, `🔒 Minta Izin Gabung`, `⏳ Menunggu Izin`, serta tombol `📋 Kelola Izin` bagi admin/creator.

**Definition of Done (DoD) Checklist**:
- [x] Auto-migration database: kolom `status`, `ai_summary`, composite index `idx_subgroups_active`, tabel `conversation_join_requests`, dan unique index `idx_join_requests_conv_user`
- [x] Parent-Membership Gate fail-closed di seluruh level (Store, REST API, WebSocket)
- [x] Endpoint REST baru:
  - `GET /api/groups/{id}/subgroups` (dengan `is_public` & `has_pending_request`)
  - `POST /api/groups/{id}/subgroups` (menerima `is_public`)
  - `POST /api/groups/{id}/join-request` (mengajukan izin bergabung)
  - `GET /api/groups/{id}/join-requests` (daftar permohonan pending)
  - `POST /api/groups/{id}/join-requests/{requestId}/action` (approve/reject izin)
- [x] Handler `POST /api/groups/{id}/join` memvalidasi `is_public` (subgrup privat tolak direct join)
- [x] Background Daemon `SubGroupTTLWorker` mengeksekusi `ExpireSubGroupsBatch` + auto-purge `conversation_join_requests`
- [x] Read-only lock saat subgrup kedaluwarsa di backend (WS gate) dan frontend (UI input disable)
- [x] Dual-platform compatibility: Desktop 2-column & Mobile single-screen flow
- [x] Proteksi Slow/Flaky Server: AbortController 15s, disabled state on submit
- [x] Automated tests: `go test ./...` 100% lulus (termasuk `TestSubGroup_AccessControlAndJoinRequests` dan auto-purge)
- [x] Frontend build: `npm run build` lulus 0 error

---

### 🎨 Milestone 8.2C: Forum & Topik Diskusi Rebranding & Mobile Header Redesign
**Tanggal**: 18 September 2026  
**Status**: ✅ **SELESAI & TERVERIFIKASI (Dev Branch)**  
**Branch Aktif**: `dev`

**Ringkasan Fitur & Perubahan UX**:
1. **Rebranding Resmi Menjadi "Forum & Topik Diskusi"**:
   - Istilah "Subgrup" resmi ditingkatkan menjadi **"Forum"** (mengikuti standar Telegram Forums & Topics) untuk memberikan kesan yang lebih terorganisir, profesional, dan berkelas.
   - Tombol pada grup induk: `🏛️ Forum` (selalu tampak di luar untuk akses 1-tap instan).
   - Panel Drawer: `🏛️ Forum & Topik Diskusi` dengan tombol `➕ Buat Topik Forum Baru`.
   - Modal Pembuatan: `Buat Topik Forum Baru` dengan pilihan durasi aktif dan hak akses 🌐 Terbuka vs 🔒 Privat.
2. **Redesain Total Header Obrolan (Spacious & Clean)**:
   - **Breadcrumb Interaktif di Subtitle**: Menghilangkan tombol melayang `← [Nama Parent]` di atas judul. Parent group dipindahkan ke subtitle obrolan: `[↖ Bacot Rumpi] • Forum • 4 anggota` yang dapat diklik untuk melompat kembali ke grup utama.
   - **Ruang Judul Lapang (3x Lebih Lebar)**: Nama topik obrolan kini memiliki ruang horizontal penuh tanpa terpotong konyol seperti `Khus...`.
   - **Collapsible Action Menu (Tombol Titik Tiga `⋮`)**: Di layar mobile, icon-icon aksi sekunder (`Info`, `Link`, `Sound`, `Call`, `E2EE`) dilipat rapi di dalam tombol `⋮` dan meluncur keluar dengan animasi halus saat ditekan, dilengkapi auto-close pada pemilihan aksi atau klik di luar.
3. **Navigasi Back Mobile yang Cerdas**:
   - Di tampilan mobile saat berada di dalam topik forum, tombol `←` otomatis kembali ke grup induk (jika masuk dari grup utama).
4. **Verifikasi Build**:
   - `npm run build` sukses 100% tanpa error TypeScript maupun CSS.

---

### 🔔 Milestone 8.5: Group & Subgroup Multi-User Mention Engine (@username)
**Tanggal**: 18 September 2026  
**Status**: ✅ **SELESAI & TERVERIFIKASI (Dev Branch)**  
**Branch Aktif**: `dev`

**Ringkasan Fitur & Keputusan Arsitektur**:
1. **Isolasi Keanggotaan Ketat (Group vs Forum Subgroup Scope)**:
   - Autocomplete dan mention di grup utama (`grp_<UUID>`) hanya mengizinkan anggota grup tersebut.
   - Di subgrup/forum (`sub_<UUID>`), hanya anggota yang telah bergabung ke subgrup tersebut yang dapat di-mention.
2. **Standardisasi Data Kekal Murni (DEC-013: 100% Immutable Identifiers)**:
   - Seluruh logika bisnis, otorisasi, filtering, targeting Web Push, dan persistensi database mutlak menggunakan UUID (`user.id` dan `room_id`).
   - Tidak ada logika yang menggunakan atribut yang dapat berubah seperti `username`, `display_name`, atau nama grup.
   - Kolom database: `messages.mentions TEXT DEFAULT '[]'` menyimpan array JSON UUID pengguna ter-mention (`["<UUID1>", "<UUID2>"]`).
3. **Komponen Autocomplete Aurora Glassmorphism (`MessageInput.tsx`)**:
   - Deteksi `@` realtime dengan pelacakan kursor.
   - Popover mengambang dengan filter nama/username, avatar, verified badge, role, dan navigasi keyboard lengkap (ArrowUp/Down/Enter/Tab/Esc) serta tap mobile (min 44px).
4. **Highlight Interaktif Linimasa (`MessageBubble.tsx`)**:
   - Token `@username` dirender sebagai `.mention-tag`.
   - Token yang menunjuk pada user sendiri di-highlight khusus dengan aksen `.mention-tag-self` dan bubble pesan bergaris tepi cyan `message-bubble-mentioned` berdasarkan pencocokan immutable `user_id === selfId`.
5. **Validasi Fail-Closed WebSocket Hub (`hub.go`)**:
   - Server Go WebSocket memeriksa setiap UUID pada `msg.Mentions` menggunakan `IsUserInConversation(roomID, mUID)`. Jika user bukan anggota sah, ID di-drop sebelum persistensi dan broadcast.
6. **Prioritized Web Push Notifications (`push.go`)**:
   - Penerima offline yang tercantum pada `mentions` menerima push notification prioritas bertag `chat-mention-[roomID]` dengan judul `🔔 [Pengirim] menyebut Anda`.
7. **Verifikasi Kualitas**:
   - Backend: `go test -count=1 ./...` lulus 100% di semua paket.
   - Frontend: `npm run build` lulus 0 error.

---

### 🛡️ RBAC Hardening: Restriksi Pembuatan Forum/Subgrup Hanya untuk Admin & Pembuat (DEC-011)

**Tanggal**: 18 September 2026  
**Status**: ✅ **SELESAI & TERVERIFIKASI (Dev Branch)**  
**Branch Aktif**: `dev`

**Ringkasan Perbaikan & Proteksi**:
1. **Pencegahan Topic Flooding & Spamming**:
   - Menutup celah otorisasi di mana anggota biasa (`member`) sebelumnya dapat membuat ruang topik forum baru.
2. **Backend Enforcement (Fail-Closed)**:
   - `backend/internal/store/group_store.go` (`CreateSubGroup`): Validasi role creator via `GetUserRoleInGroup`. Menolak peran selain `creator` dan `admin` dengan `ErrUnauthorizedGroup`.
   - `backend/internal/api/group_handler.go` (`handleCreateSubGroup`): Menolak pemanggilan pembuatan subgrup oleh anggota biasa dengan status `HTTP 403 Forbidden` (`"Akses ditolak: Hanya admin atau pembuat grup yang dapat membuat topik forum"`).
3. **Frontend UI Hidden & Anti-False Affordance**:
   - `frontend/app/chat/SubGroupListDrawer.tsx`: Tombol `➕ Buat Topik Forum Baru` di-hidden secara otomatis untuk pengguna dengan peran selain `creator` atau `admin`.
   - Pesan ramah ditampilkan jika daftar forum kosong (*"Belum ada ruang diskusi aktif. Hanya admin atau pembuat grup yang dapat membuat topik forum baru"*).
4. **Propagasi Role Akurat (`page.tsx`)**:
   - Menyimpan `parentGroupRole` saat membuka subgrup agar hak akses drawer forum tetap terkalibrasi akurat dari grup induk.
5. **Verifikasi Test Suite**:
   - Backend: Unit test `subgroup_test.go` & `group_handler_test.go` menguji penolakan `403` bagi anggota biasa dan kelulusan bagi admin (100% PASS).
   - Frontend: `npm run build` lulus 0 error.

---

### 🌐 Public Group Preview & Explicit Confirmation Modal (DEC-012)

**Tanggal**: 18 September 2026  
**Status**: ✅ **SELESAI & TERVERIFIKASI (Dev Branch)**  
**Branch Aktif**: `dev`

**Ringkasan Perbaikan & UX Hardening**:
1. **Eliminasi Auto-Join Instan**:
   - Menghilangkan perilaku *accidental auto-join* saat baris grup publik diklik pada hasil pencarian Sidebar. Pengguna kini disajikan pratinjau lengkap profil grup terlebih dahulu sebelum memutuskan bergabung.
2. **Komponen Pratinjau Interaktif (`GroupPreviewModal.tsx`)**:
   - Menampilkan Hero card bertema Aurora Glassmorphism: Avatar besar, judul grup, lencana 🌐 Grup Publik, handle `@group_username`, jumlah anggota, dan deskripsi grup lengkap.
   - Dilengkapi dua aksi: Tombol "Batal" dan "Gabung ke Grup" dengan indikator loading spinner dan penonaktifan tombol (*disabled state*) untuk mencegah *double-click race condition*.
3. **Ketahanan Jaringan (Slow/Flaky Network Resilience)**:
   - Pemanggilan `POST /api/groups/${id}/join` dibungkus dengan `AbortController` (batas waktu 15 detik) dan penanganan pesan error yang ramah.
4. **Dukungan Direct URL Navigation (`page.tsx`)**:
   - Pengguna yang membuka tautan grup publik langsung via URL query param (`/chat?room=grp_...`) saat belum menjadi anggota akan otomatis disajikan modal pratinjau konfirmasi sebelum ruang percakapan WebSocket aktif.
5. **Verifikasi Kualitas**:
   - Frontend: `npm run build` lulus 0 error (Turbopack, TypeScript 100% type-safe).
   - Backend: `go test -v ./...` lulus 100% di semua paket.

---

### 🔒 Private Group Direct Link Gate & Authorization Shield (DEC-013)

**Tanggal**: 18 September 2026  
**Status**: ✅ **SELESAI & TERVERIFIKASI (Dev Branch)**  
**Branch Aktif**: `dev`

**Ringkasan Masalah & Root Cause**:
1. **Masalah UX & Otorisasi**: Ketika tautan grup privat (`/chat?room=grp_xxx`) dibagikan dan dibuka oleh pengguna yang bukan anggota grup:
   - Halaman `/chat` langsung merender layar ruang obrolan kosong secara optimistik.
   - WebSocket client mengirim `{ type: "join", room: "grp_xxx" }` yang ditolak backend (BOLA protection).
   - Timer 7.5 detik timeout riwayat pesan terpicu, memunculkan kartu *"📡 Koneksi Sedang Terhambat"* seolah-olah terjadi masalah koneksi internet server.
   - Status bar menampilkan info palsu *"Grup 🔒 • 0 anggota"* dan input bar pesan tetap terbuka.
2. **Root Cause**: Inisialisasi optimistik `selectedRoomId` dari parameter URL `searchParams.get('room')` terjadi sebelum verifikasi keanggotaan grup HTTP selesai. Ketika `GET /api/groups/{id}` mengembalikan `HTTP 403 Forbidden` (`"Akses ditolak: Anda bukan anggota grup ini"`), kode lama hanya menampilkan `alert()` browser yang rentan terblokir, sementara timer riwayat terus berjalan.

**Solusi & Implementasi**:
1. **State Otorisasi Eksplisit (`privateGroupDenied`)**:
   - Menambahkan state `privateGroupDenied: { id: string; error?: string } | null` di `frontend/app/chat/page.tsx`.
   - Di-reset secara bersih saat pengguna berpindah room atau memilih obrolan lain.
2. **Penanganan HTTP 403 pada `fetchGroupDetails`**:
   - Ketika `res.status === 403` atau body response memuat pesan akses ditolak untuk room grup (`grp_`) maupun subgrup (`sub_`), set state `privateGroupDenied({ id: targetRoomId, error })`.
   - Batalkan timer timeout riwayat (`clearTimeout(historyTimeoutRef.current)`) dan set `isLoadingHistory(false)`, `setIsHistoryError(false)`.
3. **WebSocket Join Guard**:
   - Pada `useEffect` pergantian room: jika `privateGroupDenied?.id === roomId`, hentikan pengiriman `{ type: "join" }` ke server dan jangan jalankan timeout riwayat.
4. **Aurora Glassmorphism Authorization Shield UI**:
   - Jika `privateGroupDenied?.id === selectedRoomId`, gantikan seluruh tampilan linimasa obrolan (termasuk StatusBar, ChatWindow, dan MessageInput) dengan kartu proteksi otorisasi bertema Aurora Glassmorphic:
     - Ikon gembok 🔒 besar beraksen pendaran merah/merah-muda.
     - Judul: *"Grup Ini Bersifat Privat"*.
     - Deskripsi: *"Anda tidak dapat mengakses atau melihat pesan di dalam grup ini karena Anda bukan anggota. Hubungi admin atau pembuat grup untuk menambahkan akun Anda."*.
     - Tombol aksi utama: *"← Kembali ke Beranda Obrolan"* yang memanggil `handleSelectRoom('')` dan membersihkan query parameter URL via `router.replace('/chat')`.
5. **Verifikasi Kualitas**:
   - Frontend: `npm run build` lulus 0 error (Turbopack, TypeScript 100% type-safe).
   - Backend: `go test -v ./...` lulus 100% di semua paket.

---

### 🚀 Milestone 8.8: Realtime Engine Scalability & High-ROI Optimizations

**Tanggal**: 19 September 2026  
**Status**: ✅ **SELESAI & TERVERIFIKASI (Dev Branch)**  
**Branch Aktif**: `dev`

**Ringkasan Masalah & Bottleneck yang Diselesaikan**:
1. **$O(N)$ Fanout & Query SQL Berulang di Hub**:
   - `broadcastLocal` di `Hub` Go sebelumnya mengeksekusi query database `GetConversationMemberUsernames` dan melakukan scan linier ke seluruh koneksi aktif (`h.clients`) untuk setiap pesan masuk.
   - Solusi: Menerapkan `roomMembersCache map[string][]string` dengan lock RWMutex di `Hub`, dan mengubah algoritma broadcast menjadi direct lookup $O(M)$ berdasarkan daftar ID member. Cache di-invalidation otomatis saat event keanggotaan grup berubah.
2. **Flood Typing DoS Vulnerability**:
   - Handler `onTyping` tidak memiliki pembatasan laju, memungkinkan spam frame WebSocket yang membebani CPU server.
   - Solusi: Menerapkan sliding-window rate limiter (maks 3 event per 2 detik per koneksi) di `onTyping()`.
3. **Overhead Sinkronisasi Riwayat Pesan**:
   - Saat pengguna reconnect, server selalu mengirim ulang 50 pesan penuh meskipun sebagian besar sudah ada di IndexedDB klien.
   - Solusi: Menambahkan query checkpoint `GetRoomHistorySince(roomID, userID, since, limit)` di database layer (`store/sql.go` & `store/memory.go`), serta menyertakan `since` timestamp dari IndexedDB lokal saat klien mengirim event `join`.
4. **Hilangnya Pesan Klien saat Jaringan Labil**:
   - Klien web/PWA sebelumnya langsung membuang pesan jika socket belum dalam state `OPEN`.
   - Solusi: Menambahkan FIFO `outboundQueue` (maks 100 pesan) di `frontend/lib/ws-client.ts` yang menahan pesan saat socket terputus dan mem-flush otomatis seketika saat `onopen` terpicu.

**Verifikasi & Test Suite**:
- Backend: Unit test `scalability_optimizations_test.go` (`TestHub_DirectMemberLookupO_M`, `TestClient_TypingRateLimit`, `TestHub_DeltaHistorySince`) — **100% PASS**.
- `go test -v ./...` di seluruh direktori `backend/` — **100% PASS**.
- Frontend: `npm run build` di direktori `frontend/` — **100% PASS (0 error, 0 warning)**.

---

### 🛡️ Milestone 8.9: Mobile-Ready Reliability (Request ID + ACK Protocol & Server-Side In-Memory Idempotency)

**Tanggal**: 19 September 2026  
**Status**: ✅ **SELESAI & TERVERIFIKASI (Dev Branch)**  
**Branch Aktif**: `dev`

**Ringkasan Masalah & Solusi Arsitektur**:
1. **Transport Delivery Uncertainty**:
   - Sebelumnya, pengiriman pesan hanya mengandalkan respon `TypeReceipt` (yang mencerminkan apakah peer sedang online), bukan transport acknowledgment bahwa payload telah divalidasi dan di-commit di database.
   - Solusi: Menambahkan konstanta `TypeAck = "ack"` dan field `RequestID string` pada struct `ws.Message`. Setiap pesan masuk yang memiliki `request_id` langsung dibalas secara deterministik dengan paket transport `{ type: "ack", request_id: "...", status: "ok" }`.
2. **Duplicate Broadcast saat Mobile Reconnect**:
   - `outboundQueue` klien melakukan retransmission otomatis saat reconnect. Jika soket terputus setelah server memproses pesan namun sebelum klien menerima broadcast balik, pengiriman ulang memicu server membroadcast pesan yang sama dua kali ke anggota room.
   - Solusi: Mengimplementasikan **Server-Side Idempotency Guard (DEC-015)** di `Hub` Go menggunakan in-memory cache `dedupHistory` dengan presisi `UnixNano()` dan TTL 2 menit. Jika `msg.ID` terdeteksi duplikat, server membatalkan broadcast ganda dan publish Redis, namun langsung mengirimkan ACK kembali ke pengirim.
3. **Pemberhentian Blind Pop di Client Outbound Queue**:
   - `WsClient.ts` sebelumnya melakukan `shift()` langsung saat flush `onopen`.
   - Solusi: Pesan durable dipertahankan di antrean dan hanya di-pop jika event `ack` atau `receipt` yang cocok diterima dari server, menjamin *at-least-once delivery* pada jaringan seluler tidak stabil.

**Verifikasi & Test Suite**:
- Backend: Unit test `ack_idempotency_test.go` (`TestClient_MessageAckDispatch`, `TestHub_ServerSideIdempotency`, `TestHub_IdempotencyTTL`) — **100% PASS**.
- `go test -v ./...` di seluruh modul backend — **100% PASS**.
- Frontend: `npm run build` — **100% PASS (0 error, 0 warning)**.

---

### 💬 Milestone 8.3: Message Management Suite (Edit, Forward, Pin Chat, Pin Message, In-Chat Search)

**Tanggal**: 19 September 2026  
**Status**: ✅ **SELESAI & TERVERIFIKASI (Dev Branch)**  
**Branch Aktif**: `dev`

**Ringkasan Fitur & Arsitektur yang Diimplementasikan**:
1. **Sub-8.3.A: Edit Pesan (Window 15 Menit)**:
   - REST API `PUT /api/messages/edit` dengan body `{"message_id": "...", "content": "..."}`.
   - Otorisasi ketat UUID: hanya pengirim asli (`from_id == user.id`) yang berhak mengedit.
   - Window 15 menit ditegakkan di backend (`time.Since(CreatedAt) > 15*time.Minute` mengembalikan HTTP 400).
   - Penolakan pesan ditarik (`is_deleted` = true).
   - Kolom `is_edited BOOLEAN DEFAULT false` dan `edited_at TIMESTAMP` pada tabel `messages` dengan auto-migration SQLite/Postgres.
   - Real-time event WebSocket `type: "message_edited"` disiarkan ke seluruh anggota room dan diteruskan ke Redis pub/sub.
   - Frontend inline editing di `MessageInput.tsx` dengan preview tombol Batal/Simpan, penyesuaian cache lokal `messageCache.ts`, dan label visual `(diedit)` di `MessageBubble.tsx`.
2. **Sub-8.3.B: Forward Pesan (Multi-Kontak 1–5 Target)**:
   - REST API `POST /api/messages/forward` dengan body `{"message_id": "...", "target_room_ids": [...]}`.
   - Validasi batas 1 s/d 5 room tujuan sekaligus.
   - Validasi BOLA per room: pengguna wajib merupakan anggota di setiap target room (HTTP 403 jika melanggar).
   - Penandaan kekal `is_forwarded: true` pada pesan hasil forward di database dan cache.
   - Siaran real-time via WebSocket Hub ke masing-masing target room.
   - Komponen modal interaktif `ForwardMessageModal.tsx` bertema Aurora Glassmorphic dengan filter pencarian kontak/grup dan counter target.
   - Lencana visual `↪ Diteruskan` di bagian atas bubble pesan.
3. **Sub-8.3.C: Pin Chat (Sidebar Per-User)**:
   - Kolom `is_pinned BOOLEAN DEFAULT false` dan `pinned_at TIMESTAMP` pada tabel `conversation_members`.
   - Terisolasi penuh per user: menyematkan chat tidak mempengaruhi urutan obrolan user lain di room yang sama.
   - REST API `POST /api/conversations/pin` dan `POST /api/conversations/unpin`.
   - Query `GetUserConversations` mengurutkan percakapan dengan prioritas: `ORDER BY is_pinned DESC, last_message_time DESC`.
   - Lencana pin 📌 di `Sidebar.tsx`, menu konteks desktop, dan aksi pin/unpin instan.
4. **Sub-8.3.D: Pin Message (Dalam Chat / Room Pinned Messages)**:
   - Tabel relasional `pinned_messages` (`id`, `conversation_id`, `message_id`, `pinned_by`, `created_at`) dengan composite index `idx_pinned_messages_conv(conversation_id, created_at)`.
   - Batas maksimal 3 pin per room ditegakkan secara FIFO otomatis di backend: saat pesan ke-4 disematkan, pesan terlama otomatis dilepas.
   - Proteksi integritas: pesan yang terhapus (`is_deleted = true`) ditolak untuk disematkan (HTTP 400).
   - Sinkronisasi penarikan pesan: saat pesan ditarik for everyone, backend otomatis menghapus sematan dari `pinned_messages`.
   - REST API: `POST /api/messages/pin`, `POST /api/messages/unpin`, `GET /api/messages/pinned?conversation_id=...`.
   - WebSocket event: `message_pinned` dan `message_unpinned` real-time broadcast ke room.
   - Banner interaktif `PinnedMessageBanner.tsx` dengan carousel navigasi multi-pin (1/3, 2/3), tombol unpin, dan aksi klik lompat (*jump-to-message*) dengan animasi pendaran emas `.msg-highlight-glow`.
5. **Sub-8.3.E: In-Chat Text Search**:
   - REST API `GET /api/messages/search?conversation_id=...&q=...`.
   - Mesin pencarian case-insensitive substring match di database store (`SearchMessages`).
   - Privasi mutlak: menghormati timestamp `cleared_at` milik pengguna agar riwayat yang sudah dibersihkan tidak bocor dalam hasil pencarian.
   - Mengecualikan pesan ditarik (`is_deleted = false`).
   - Integrasi search bar elegan di `StatusBar.tsx` dengan badge penghitung temuan (misal: "2 / 5"), tombol navigasi Atas/Bawah (ArrowUp/ArrowDown), shortcut Escape untuk menutup, dan otomatis scroll-into-view dengan animasi highlight biru pendar `.msg-search-highlight`.
6. **Security & Performance Audit**:
   - Analisis STRIDE menyeluruh lulus 100%.
   - Proteksi BOLA/IDOR pada seluruh endpoint pin, unpin, forward, edit, search.
   - Indeks database komposit mencegah full table scan saat query pinned messages dan search.

7. **Post-Release Hotfix — Forward Message Long Room ID (Postgres VARCHAR(64) Value Too Long)**:
   - Root cause: ID room Direct Message (`dm_<uuid1>_<uuid2>`) memiliki panjang 76 karakter. Pada fungsi `ForwardMessage`, field `ToID` secara keliru diisi dengan `targetRoomID` (76 karakter) sehingga ditolak oleh Postgres Supabase dengan error `pq: value too long for type character varying(64) (22001)`.
   - Solusi: Koreksi `ToID: ""` pada `ForwardMessage` (`sql.go` & `memory.go`) serta pelebaran kolom `to_id VARCHAR(128)` via auto-migration PostgreSQL. Skenario uji coba `Forward ke direct room dengan ID panjang > 64 karakter` ditambahkan ke `chat_handler_forward_test.go` (100% PASS).

**Verifikasi & Test Evidence**:
- Backend: `go test -count=1 ./...` — **100% PASS** (termasuk 8 skenario forward di `chat_handler_forward_test.go`).
- Frontend: `npm run build` di `frontend/` — **100% PASS** (0 TypeScript/ESLint error).


---

## Milestone 8.4 — Message Context Menu UI/UX Redesign (Discord-Style)
**Tanggal**: 2026-09-19
**Branch**: `dev`

### Latar Belakang
Floating hover toolbar (`bubble-action-bar`) yang menampilkan semua ikon sekaligus (emoji + reply + forward + pin + delete) dinilai terlalu padat dan tidak premium. Dilakukan redesign lengkap mengikuti pola Discord (Opsi B).

### Perubahan Implementasi

1. **Komponen Baru: `MessageContextMenu.tsx`**:
   - Di-render via `createPortal` langsung ke `document.body` agar tidak terpotong oleh `overflow: hidden` parent.
   - **Desktop**: right-click pada bubble → dropdown context menu muncul tepat di posisi kursor dengan auto-clamp ke viewport edge.
   - **Mobile**: long press 500ms → bottom sheet slide dari bawah dengan backdrop blur + safe-area-inset padding.
   - Deteksi platform via `window.matchMedia('(pointer: coarse)')`.
   - Proteksi scroll guard: `touchMovedRef` mencegah long press terpicu saat user scroll.

2. **Modifikasi `MessageBubble.tsx`**:
   - Dihapus: seluruh blok JSX `bubble-action-bar` (floating hover toolbar lama).
   - Ditambah: `onContextMenu` handler (right-click desktop) dan `onTouchStart` / `onTouchEnd` / `onTouchMove` handlers (long press mobile).
   - State baru: `contextMenu: { x, y } | null`, `longPressTimerRef`, `longPressFiredRef`, `touchMovedRef`.

3. **Modifikasi `globals.css`**:
   - Dihapus: `.bubble-action-bar`, `.quick-emoji-list`, `.quick-emoji-btn`, `.bubble-action-btn` (semua style toolbar lama).
   - Ditambah: sistem CSS `.ctx-*` — desktop dropdown dengan animasi `ctxFadeIn` (scale + opacity), mobile bottom sheet dengan animasi `ctxSheetUp` (translateY spring), emoji row dengan spring scale animation, separator, action items dengan `ctx-item--danger` (merah) untuk Hapus.

4. **Fitur Context Menu**:
   - Emoji reaction row: 👍❤️😂😮😢🙏 — dengan highlight `ctx-emoji-btn--active` jika user sudah bereaksi.
   - Aksi: Balas, Edit (jika dalam 15 menit), Teruskan, Sematkan/Lepas Sematan.
   - Hapus (warna merah, terpisah oleh separator — destruktif visual cue).

**Verifikasi & Test Evidence**:
- Frontend: `npm run build` di `frontend/` — **✓ Compiled successfully** (0 TypeScript error, 0 ESLint error).
- Backend: tidak ada perubahan kode backend pada milestone ini.

---

## Milestone 8.5 — Bugfix: Forward Message E2EE Cross-Room "Pesan Terenkripsi"
**Tanggal**: 2026-09-19
**Branch**: `dev` → `main`
**Commit**: `24d2d90`
**Deploy**: Fly.io `wuzz-chat-backend.fly.dev` ✅

### Latar Belakang & Root Cause
Pesan yang di-forward dari DM E2EE ke DM E2EE yang **berbeda** sering muncul sebagai "🔒 [Pesan Terenkripsi]" di kedua sisi (pengirim dan penerima).

**Root cause**: `ForwardMessage` backend menyalin `srcMsg.Content` dari database ke room tujuan. Namun `srcMsg.Content` adalah ciphertext E2EE dengan format `e2ee:v1:<iv>:<ciphertext>` yang di-enkripsi menggunakan **kunci AES room asal** (ECDH+HKDF dengan `roomSalt = room_id`). Ketika penerima mencoba mendekripsi dengan kunci AES **room tujuan** (berbeda), GCM authentication tag mismatch → dekripsi gagal → tampil "🔒 [Pesan Terenkripsi]".

**Intermittent** karena hanya terjadi pada skenario: forward teks dari DM E2EE → DM E2EE berbeda. Forward media, forward dari grup, atau forward ke room yang sama tetap berjalan normal.

### Solusi: `plaintext_content` Override

Frontend mengirim `plaintext_content` (teks yang sudah ter-decrypt di UI, diambil dari `forwardingMessage.content`) bersama request `POST /api/messages/forward`. Backend menggunakan plaintext ini sebagai konten pesan terusan, menggantikan `srcMsg.Content` dari DB.

### Perubahan File

1. **`backend/internal/store/store.go`**: Update interface `MessageStore.ForwardMessage` — tambah parameter `plaintextContent string`.
2. **`backend/internal/store/sql.go`**: `ForwardMessage` — hitung `forwardContent = plaintextContent` jika non-empty, fallback ke `srcMsg.Content`.
3. **`backend/internal/store/memory.go`**: Idem dengan sql.go.
4. **`backend/internal/api/chat_handler.go`**: Tambah field `PlaintextContent string` di request struct, teruskan ke store layer.
5. **`frontend/app/chat/page.tsx`**: `handleForwardMessage` — kirim `plaintext_content: forwardingMessage?.content` di POST body.
6. **`backend/internal/api/chat_handler_forward_test.go`**: Regression test baru *"Forward dengan plaintext_content override menggantikan ciphertext E2EE"* — assertion bahwa content pesan terusan adalah plaintext, bukan ciphertext room asal.

**Verifikasi & Test Evidence**:
- Backend: `go test -count=1 ./...` — **9/9 PASS** (semua skenario forward termasuk regression test E2EE baru).
- Frontend: `npm run build` — **✓ Compiled successfully** (0 TypeScript/ESLint error).
- Fly.io Health Check: `GET /health` → **HTTP/2 200 OK**.

---

## Milestone 8.6 — Design Debt Batch Fix #1: 112 Hex → Design Token
**Tanggal**: 2026-09-19
**Branch**: `feature/design-token-codemod` → `dev` → `main` → `origin/main`
**Commit**: `8693581` (merge `57ed585` ke dev, `1414a99` ke main)

### Latar Belakang
Audit design-debt via plugin Qoder **Design Review** (skill `design-debt-review`; artefak di `frontend/.design-qa/reports/design-debt.md`) menemukan 1000+ temuan; prioritas teratas: hex literal yang menduplikasi nilai token `:root` di 15 file.

### Perubahan Implementasi
- Codemod `hex → var(--token)` — hanya nilai yang PERSIS sama dengan token `:root` (peta divalidasi otomatis): **112 penggantian** (107 otomatis + 5 ternary multi-baris manual + 10 cleanup fallback `var()` redundan).
- Pengecualian konteks non-CSS: `themeColor` meta viewport, atribut SVG `stopColor`/`stroke`, opsi QR library, array `SENDER_COLORS`, `lib/avatarColor.ts`.

**Verifikasi & Test Evidence**:
- Frontend: `npm run build` — **✓ Compiled successfully** (0 TypeScript error).
- Backend: tidak ada perubahan kode backend.
- Render ekuivalen: fingerprint computed-styles **identik** sebelum/sesudah di `/` dan `/login`; screenshot login identik.
- Temuan sampingan: 6 token `var()` dangling pre-existing (`--border-focus`, `--bg-input`, `--bg-surface-hover`, `--transition-normal`, `--shadow-lg`, `--color-success`).

---

## Milestone 8.7 — Design Debt Batch Fix #2+#6: Standarisasi Warna Status + Hapus CSS Mati
**Tanggal**: 2026-09-19
**Branch**: `feature/design-debt-batch-6-2` (dipotong dari `dev`)
**Commit**: — *(menyusul pasca-merge; entri ditulis sebelum commit)*

### Latar Belakang
Warna status drift untuk peran semantik yang sama: merah error 5 nilai (`--color-error #f87171` vs `#ef4444/#dc2626/#fc8181/#fca5a5`), hijau sukses/online 3 nilai (`#34d399/#22c55e/#10b981`). Ditambah `app/page.module.css` (starter Next.js) yang mati (0 import) dan mendefinisikan tema terang yang berlawanan dengan design system dark-first. Keputusan semantik warna: lihat `docs/plans/active/DECISION_LOG.md` D-002.

### Perubahan File
1. **`frontend/app/globals.css`** — +3 token status di `:root` (`--color-success`, `--color-danger`, `--color-danger-strong`); 18 replacement sadar-properti (peran teks vs fill dibedakan); perbaikan fallback salah `var(--accent-500, #22c55e)`.
2. **`frontend/app/page.module.css`** — **dihapus** (150 baris dead code; batch #6).
3. **8 file TSX** (`DeviceTransferModal`, `ProfileModal`, `GroupInfoDrawer`, `CreateGroupModal`, `CreateSubGroupModal`, `GroupPreviewModal`, `SubGroupListDrawer`, `app/transfer/page.tsx`) — 14 replacement; perbaikan token dangling `var(--danger-color, #ef4444)` → `var(--color-error)`.
4. **`frontend/.design-qa/`** — codemod `codemod-status-colors.mjs` + laporan `codemod-batch2.json` + pembaruan laporan `design-debt.md` (total **32 replacement**).

**Verifikasi & Test Evidence**:
- Frontend: `npm run build` — **✓ Compiled successfully** (0 TypeScript error, 6 route static).
- Backend: `go test ./...` — **PASS** (8 paket ber-test ok; tidak ada perubahan kode backend).
- Browser (localhost:3047): 3 token baru resolve benar di computed styles; `varsMissing` 6 → 5; screenshot login normal.
- Sisa hex drift warna status di kode fitur: **0** (hanya definisi `:root` + 1 gradient palet avatar).
- Audit ulang: 52 file dipindai (−1 file mati); capped `hard-coded-color` 98 → 84.


---

## Milestone 8.8 (Design Debt) — Batch Fix #3–#7: Token Lengkap, Utility CSS, Unified Modal, DESIGN.md
**Tanggal**: 2026-09-19
**Branch**: `feature/design-debt-batch-3-to-7` (dipotong dari `dev`)

### Perubahan Implementasi

**Batch #3 — Token Baru + Codemod Sisa Hex (20 file):**
- `:root` globals.css +53 token baru: `--color-verified`, `--text-on-accent`, `--color-cyan-neon`, 10× tint aksen, 5× tint error, palet `--wa-*`, fix 5 dangling var, `--shadow-lg`, `--transition-normal`, z-index scale `--z-*`.
- Codemod `#ffffff/#fff` → `var(--text-on-accent)`, `#38bdf8` → `var(--color-verified)`, WA hex → `var(--wa-*)`, rgba() → `var(--tint-*)`.
- `zIndex: 99999` → **0** di seluruh codebase.

**Batch #4 — Utility CSS Classes (globals.css):**
- 120+ kelas: `u-flex`, `u-gap-*`, `u-text-*`, `u-fw-*`, spacing, scroll, `btn-ghost`, `u-bg-accent-tint`, `u-bg-error-tint`, z-class helpers `.z-modal/modal-top/dropdown`.

**Batch #5 — Unified Modal Primitive (globals.css + 4 TSX):**
- `.modal-overlay`, `.modal-card-unified`, `.modal-header/body/footer-unified`, `.modal-danger-zone`, `.modal-confirm-overlay`, animasi `slideUp` + `slideInRight`.
- `group-modal-backdrop` + class `z-modal` di 4 file TSX; hardcoded zIndex → `var(--z-modal/modal-top)`.

**Batch #7 — `frontend/DESIGN.md` [NEW] (173 baris):**
- Single source of truth design system: token palette, z-index scale, typography, unified modal API, utility catalog, exceptions, prevention checklist.

**Total**: 21 file (20 modified + 1 new), +497 insertions / −151 deletions.

### Test Evidence
- `npm run build` — **✓ PASS** 3× (gate #3, gate #4+#5, final). TypeScript clean, 6 routes.
- `go test ./...` — **PASS** 8 paket OK.
- `zIndex: 99999` → **0** ✅. Dangling `var()` → **0** ✅.

---

## Milestone 8.10 — Backend Logout Endpoint & Consolidated Encrypted Messages Banner
**Tanggal**: 2026-09-19
**Branch**: `dev`

### Latar Belakang & Masalah
1. **False Conflict pada Perangkat Baru Pasca-Logout**: Pengguna (Alice) logout dari Device 1, lalu mencoba login di Device 2. Device 2 terblokir pop-up *"Perangkat lain sedang aktif"* (409 Conflict) karena backend tidak memiliki endpoint logout dan `active_device_id` di database masih terkunci pada Device 1.
2. **Visual Clutter Pesan Terenkripsi**: Ketika akun login di perangkat baru setelah reset kunci, puluhan pesan masa lalu yang gagal didekripsi tampil sebagai deretan bubble `🔒 [Pesan Terenkripsi]` yang mengotori linimasa chat.

### Perubahan File
1. **`backend/internal/store/user_store.go`**: Menambahkan metode `ClearActiveDevice(userID string) error` pada interface `UserStore` dan struct `SQLUserStore` (`UPDATE users SET active_device_id = '' WHERE id = ?`).
2. **`backend/internal/api/auth_handler.go`**: Menambahkan handler `Logout(w, r)` yang mengekstrak identitas user dari JWT token dan mengosongkan `active_device_id`.
3. **`backend/main.go`**: Mendaftarkan endpoint `POST /api/auth/logout` dibungkus middleware CORS & `auth.RequireJWT()`.
4. **`backend/internal/api/auth_logout_test.go` [NEW]**: Test suite 5 skenario (unauthorized check, login Device 1, penolakan Device 2 sebelum logout, eksekusi logout, dan keberhasilan Device 2 registrasi setelah logout).
5. **`frontend/lib/auth-context.tsx`**: Menghubungkan fungsi `logout()` ke endpoint `POST /api/auth/logout`.
6. **`frontend/app/chat/ChatWindow.tsx`**: Mengganti deretan bubble pesan terenkripsi dengan **1 buah banner sistem terpadu** (`.encrypted-messages-banner`) di paling atas linimasa, serta optimasi $O(N)$ single-pass loop menggunakan `useMemo`.
7. **`frontend/app/globals.css`**: Menambahkan styling token design system resmi untuk `.encrypted-messages-banner`.

### Test Evidence
- **Backend Tests (`go test -count=1 ./...`)**: **100% PASS** di seluruh package (`api`, `auth`, `broker`, `push`, `storage`, `store`, `worker`, `ws`).
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully** (0 TypeScript/ESLint error, 8 static pages).

---

## Bugfix & Hardening — Device Conflict Cancellation & Device-Aware Logout Protection
**Tanggal**: 2026-09-19
**Branch**: `dev`

### Latar Belakang & Masalah
Ketika akun login di Device 1 (aktif), lalu mencoba login di Device 2 dan muncul modal `DeviceConflictModal`, pengguna menekan tombol *"Batalkan & Keluar"* di Device 2. Sebelumnya, tombol ini memanggil fungsi `logout()` dari `useAuth()`, yang mengirim request `POST /api/auth/logout` ke backend. Karena backend mengeksekusi pembersihan `active_device_id` tanpa mengecek device pemohon, `active_device_id` milik Device 1 di database terhapus secara tidak sengaja, membuka celah keamanan dan merusak integritas proteksi single active device Device 1.

### Solusi & Perubahan (Defense-in-Depth)
1. **`backend/internal/store/user_store.go`**:
   - Memperbarui `ClearActiveDevice(userID string, deviceID ...string) error` di interface `UserStore` dan struct `SQLUserStore`.
   - Menggunakan query kondisional: `UPDATE users SET active_device_id = '' WHERE id = $1 AND (active_device_id = $2 OR active_device_id = '')`.
   - Hanya menghapus sesi jika `deviceID` pemohon cocok dengan `active_device_id` di database.
2. **`backend/internal/api/auth_handler.go`**:
   - Handler `Logout` kini mengekstrak `device_id` dari JSON payload (`LogoutRequest`), header `X-Device-ID`, atau query parameter, lalu meneruskannya ke `ClearActiveDevice`.
3. **`backend/internal/api/auth_logout_test.go`**:
   - Menambahkan skenario uji Device 2 membatalkan login via `POST /api/auth/logout`: verifikasi ketat bahwa `active_device_id` di database tetap `"device_laptop"` (Device 1 aman).
4. **`frontend/lib/auth-context.tsx`**:
   - Menambahkan `localLogout()` untuk membersihkan sesi di browser lokal (hapus token dan profil di `localStorage`) tanpa memanggil server.
   - Mengirim `device_id` (dari `getOrCreateDeviceId()`) pada header dan body saat pemanggilan `logout()` resmi.
5. **`frontend/app/chat/page.tsx`**:
   - Pada `handleDeviceConflictLogout`, jika `!deviceConflict.isRotated` (perangkat penantang yang ditolak), aplikasi hanya memanggil `localLogout()` dan membersihkan IndexedDB lokal tanpa memanggil endpoint backend.

### Test Evidence
- **Backend Tests (`go test -count=1 ./...`)**: **100% PASS** di seluruh 8 package.
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully** (0 error).

---

## Milestone 8.11 — Anti-Infinite Reset Loop, 30s Server Timeout & Loading Logout UI
**Tanggal**: 2026-09-19  
**Branch**: `dev`

### Latar Belakang & Masalah
1. **Infinite Ping-Pong Reset Loop**:
   Ketika Device 1 aktif, lalu Device 2 login dan memilih *"Reset & masuk..."*, Device 1 menerima modal konflik rotasi (*"Kunci keamanan telah diperbarui"*). Jika pengguna di Device 1 mengklik *"🔄 Atau Keluar & Masuk Ulang Akun"*, sebelumnya terjadi navigasi prematur ke `/login` sebelum token lama di `localStorage` terhapus bersih. Akibatnya, `useEffect` di halaman login mendeteksi token masih tersimpan dan seketika melakukan auto-redirect kembali ke `/chat` tanpa meminta password. Di `/chat`, Device 1 mendeteksi konflik dan jika pengguna memilih reset, Device 1 mengambil alih kembali tanpa input kredensial, menciptakan siklus ping-pong tiada akhir.
2. **Ketiadaan Batas Waktu Terkelola & Indikator Loading**:
   Pemanggilan `POST /api/auth/logout` sebelumnya rentan menggantung jika koneksi seluler lambat. Selain itu, tidak ada feedback loading visual dan tombol tidak di-disable saat logout diproses, sehingga berisiko memicu *double-click race condition*.

### Solusi & Perubahan Terverifikasi
1. **`frontend/lib/auth-context.tsx`**:
   - **Synchronous 0ms Local Purge**: Memindahkan `localLogout()` ke baris pertama fungsi `logout()`. Token dan profil pengguna di `localStorage` serta auth state React dihapus seketika (0ms) sebelum request jaringan dijalankan.
   - **Saved Token Snapshot**: Mengambil snapshot token sebelum dihapus agar header `Authorization: Bearer <savedToken>` tetap terkirim secara sah ke backend.
   - **30-Second AbortController**: Membungkus API request logout dengan batas waktu terkelola 30.000 ms (30 detik). Jika server lambat atau timeout, error ditangani secara anggun (*graceful*) karena kredensial lokal sudah terhapus bersih.
2. **`frontend/app/chat/DeviceConflictModal.tsx` & `frontend/app/chat/ProfileModal.tsx`**:
   - Menambahkan state `isLoggingOut`.
   - Tombol logout di-disable (`disabled`, `opacity: 0.7`, `cursor: not-allowed`) dan menampilkan teks `⏳ Memproses Keluar...` saat proses logout sedang berjalan.
3. **`frontend/app/chat/page.tsx`**:
   - Pada handler `handleDeviceConflictLogout`, `localLogout()` dipanggil secara instan, menunggu `logout()` jika `isRotated`, lalu mengarahkan ke `/login?logout=1`.
4. **`frontend/app/login/page.tsx`**:
   - Menambahkan deteksi parameter `?logout=1` via `useSearchParams()`.
   - Mengabaikan auto-redirect ke `/chat` saat parameter `logout=1` terdeteksi, membersihkan sisa kredensial di storage, dan menampilkan banner notifikasi: *"ℹ️ Anda telah berhasil keluar. Silakan masuk kembali."*.
   - Pengguna diwajibkan memasukkan username dan password baru untuk masuk.

---

## Milestone 8.12 — Anti-Stale History Poisoning & `replaceState` Logout URL Sanitizer
**Tanggal**: 2026-09-19  
**Branch**: `dev`

### Latar Belakang & Masalah
Ketika pengguna telah berhasil login kembali setelah logout, riwayat URL di peramban sebelumnya masih dapat menyimpan entri `/login?logout=1` jika navigasi menggunakan `window.location.href` atau `router.push`. Jika pengguna kemudian menekan tombol *Back* berkali-kali di peramban hingga mencapai entri URL tersebut, `useEffect` di `/login` sebelumnya mengeksekusi `localLogout()` karena query parameter `?logout=1` masih terbawa, sehingga pengguna yang sedang aktif ter-logout secara tidak sengaja (*stale history poisoning*).

### Solusi & Perubahan Terverifikasi
1. **`frontend/app/login/page.tsx`**:
   - **Prioritas Autentikasi Utama**: Menempatkan pengecekan `!isAuthLoading && user` di baris pertama `useEffect`. Jika pengguna sudah dalam keadaan login sah dan menavigasi ke halaman login (misal via tombol Back peramban), sistem **tidak akan pernah memanggil `localLogout()`**, melainkan langsung memantulkan (*bounce back*) pengguna ke `/chat` via `router.replace('/chat')`.
   - **Instan URL Sanitization (`history.replaceState`)**: Saat baru saja tiba dari proses logout resmi (`isLogout === true` dan belum login), parameter `?logout=1` seketika disanitasi dari bilah URL menggunakan `window.history.replaceState(null, '', window.location.pathname + cleanSearch)` tanpa me-reload halaman. Dengan demikian, tombol *Back/Forward* browser di masa mendatang tidak akan pernah membawa parameter `?logout=1`.
   - **Navigasi Bersih Pasca-Login (`router.replace`)**: Saat submit form login berhasil, navigasi ke `/chat` dialihkan menggunakan `router.replace()` sehingga halaman login tidak meninggalkan jejak di history stack.
2. **`frontend/app/chat/page.tsx` & `frontend/app/chat/ProfileModal.tsx`**:
   - Seluruh pengalihan ke `/login?logout=1` diubah menggunakan `window.location.replace('/login?logout=1')` atau `router.replace('/login?logout=1')` untuk mencegah penumpukan riwayat halaman.

### Test Evidence
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully in 265ms** (0 TypeScript error, 0 lint error).
- **Backend Tests (`go test -v ./...`)**: **100% PASS** di seluruh package internal WebSocket & REST API.

---

## Milestone 8.13 — Direct WebSocket Kick on E2EE Key Transfer & Modal Hierarchy Hardening
**Tanggal**: 2026-09-20  
**Branch**: `dev`

### Latar Belakang & Masalah
Ketika akun login di browser laptop dan menghasilkan QR Code transfer kunci E2EE, lalu pengguna memindai QR Code tersebut dari aplikasi HP (PWA), login di HP berhasil dan sesi terambil alih. Namun di browser laptop:
1. Sesi WebSocket laptop tidak otomatis terlogout dan tetap terhubung karena endpoint `POST /api/users/transfer/consume` di backend belum memicu kick WebSocket langsung.
2. `DeviceConflictModal` di laptop memiliki z-index 150 yang tertutup secara visual di belakang backdrop modal `DeviceTransferModal` (z-index 1000).
3. `DeviceTransferModal` di laptop tidak mendengarkan event pergantian sesi (`wuzz:session_replaced`) dan tidak memiliki auto-dismiss/transition feedback.

### Solusi & Perubahan Terverifikasi
1. **`backend/internal/ws/hub.go`**:
   - Menambahkan method `KickClientByUserID(userID, exceptDeviceID, reason string)` pada WebSocket `Hub`.
   - Mengirim payload `SESSION_REPLACED` ke channel `send`, menerapkan jeda 500ms grace period untuk buffer flush, mengirim Close Frame (Code 4001), dan menutup koneksi socket secara tertib.
2. **`backend/internal/api/transfer_handler.go` & `backend/main.go`**:
   - Mendefinisikan interface `WebSocketHub` dan menginjeksi `Hub` ke `TransferHandler`.
   - Pada `ConsumeSession`, seketika bundle diverifikasi dan `active_device_id` diperbarui, backend langsung memanggil `h.hub.KickClientByUserID(session.UserID, req.DeviceID, "SESSION_REPLACED")`.
3. **`backend/internal/api/transfer_handler_test.go`**:
   - Menambahkan unit test `TestTransferHandler_DirectWebSocketKick` untuk memverifikasi pemanggilan `KickClientByUserID` saat sesi di-consume.
4. **`frontend/lib/ws-client.ts`**:
   - Memancarkan CustomEvent `wuzz:session_replaced` saat menerima Close Code 4001 atau event `SESSION_REPLACED`.
5. **`frontend/app/chat/DeviceTransferModal.tsx`**:
   - Menambahkan listener `wuzz:session_replaced`.
   - Menampilkan visual feedback *"✅ Kunci Keamanan Berhasil Dipindahkan!"* saat sesi terambil alih.
   - Mengotomatiskan auto-dismiss modal dalam 1.2 detik.
6. **`frontend/app/chat/DeviceConflictModal.tsx` & `frontend/app/chat/ProfileModal.tsx`**:
   - Menyelaraskan z-index `DeviceConflictModal` ke `1100` (`var(--z-modal-top)`) agar selalu berada di lapisan teratas.
   - Menambahkan auto-close `ProfileModal` saat event `wuzz:session_replaced` diterima.

### Test Evidence
- **Backend Tests (`go test -v ./...`)**: **100% PASS** di seluruh package internal (API, Crypto, DB, WS).
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully** (0 error, 0 lint warning).

---

## Milestone 8.14 — Root-Level React Portal Architecture & Z-Index Modal Stacking Hardening
**Tanggal**: 2026-09-20  
**Branch**: `dev`

### Latar Belakang & Masalah
1. **Bug Popup Profil Desktop/Laptop Tidak Bisa Ditutup**:
   - `ProfileModal.tsx` dirender di dalam `<aside className="chat-sidebar">`. Karena `.chat-sidebar` memiliki properti CSS `backdrop-filter: var(--glass-blur)` dan `transition: transform ...`, browser modern membentuk *new containing block* bagi elemen `position: fixed`.
   - Akibatnya, backdrop modal terkurung di dalam lebar sidebar 400px, kartu modal (480px) meluap ke kanan dan jatuh di bawah tumpukan `.chat-main-pane` / `.status-bar` (`z-index: 10/50`).
   - Tombol tutup (`✕`) di pojok kanan atas (`right: 12px` / x = 428px) berada tepat di bawah `.status-bar`, sehingga klik mouse tidak pernah mencapai tombol. Klik di luar kartu juga mengenai area chat, bukan backdrop. Modal tampak tidak bisa ditutup sama sekali di desktop.
2. **Bug Tombol "Pindah Kunci via QR / Kode" Tidak Beraksi di PWA HP**:
   - Pada `DeviceConflictModal.tsx` ("Perangkat Lain Sedang Aktif"), `zIndex` disetel ke `1100`, sementara modal pemindai QR `DeviceTransferModal.tsx` memiliki `zIndex: 1000`.
   - Karena `1000 < 1100`, saat tombol diklik, `DeviceTransferModal` sebenarnya terbuka tetapi tenggelam di belakang backdrop hitam 85% milik `DeviceConflictModal`. Pengguna di HP/PWA melihat tidak ada respon apa-apa.

### Solusi & Perubahan Terverifikasi
1. **Arsitektur Root-Level Portal (`createPortal`)**:
   - Membungkus modal-modal dengan `createPortal(..., document.body)` dari `react-dom` dengan null guard `typeof document === 'undefined'`:
     - `frontend/app/chat/ProfileModal.tsx`
     - `frontend/app/chat/ContactProfileModal.tsx`
     - `frontend/app/chat/DeviceConflictModal.tsx`
     - `frontend/app/chat/DeviceTransferModal.tsx`
     - `frontend/app/chat/CreateGroupModal.tsx`
     - `frontend/app/chat/GroupPreviewModal.tsx`
     - `frontend/app/chat/MemberListModal.tsx`
     - Modal konfirmasi hapus percakapan (`confirmDeleteConv`) di `frontend/app/chat/Sidebar.tsx`
   - Menjamin seluruh modal melepaskan diri dari stacking context dan clipping container lokal (sidebar, status bar, header).
2. **Restrukturisasi Skala Z-Index (Design System Compliant)**:
   - Menyelaraskan seluruh modal dasar (`DeviceConflictModal`, `ProfileModal`, `ContactProfileModal`, dll) ke `zIndex: 'var(--z-modal)' as any` (1000).
   - Menyelaraskan modal anak / overlay bertingkat (`DeviceTransferModal`) ke `zIndex: 'var(--z-modal-top)' as any` (1100).
   - Menjamin `DeviceTransferModal` selalu tampil 100 level di atas modal konflik maupun profil.
3. **Event Isolation & Bubbling Guard**:
   - Menambahkan `onClick={e => e.stopPropagation()}` pada seluruh `.modal-card` dan tombol aksi agar klik di dalam konten modal tidak memicu trigger backdrop.

### Test Evidence
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully in 1692ms** (0 error TypeScript & Turbopack).
- **Backend Tests (`go test ./...`)**: **100% PASS** di seluruh unit & integration test.

---

## 🚀 Milestone 8.10: Dual-Tier Background Delivery Receipt (20 September 2026)

### Latar Belakang Masalah
Pesan yang dikirimkan ke penerima yang sedang menutup aplikasi PWA/web tertahan di status **Centang 1 (✓ `sent`)**, meskipun notifikasi push sudah masuk dan tampil di HP penerima. Pesan baru berubah menjadi **Centang 2 abu-abu (✓✓ `delivered`)** saat penerima membuka aplikasi PWA / web (karena status delivered sebelumnya hanya dipicu pada event WebSocket `onJoin`).

### Solusi & Perubahan Terverifikasi
1. **Backend Go — Web Push & Gateway Delivery ACK**:
   - Menambahkan parameter `msgID string` ke `NotifyOfflineRecipients` di `backend/internal/push/push.go` dan menyertakannya ke payload push notification (`"message_id": msgID`).
   - Mendaftarkan `SetDeliveryCallback` di `backend/internal/ws/hub.go`: seketika gateway WebPush (Google FCM / Apple APNs) menerima pesan (HTTP 201/200), server Go langsung menandai pesan sebagai `delivered` di DB dan mem-broadcast `TypeReceipt (status: delivered)` ke room pengirim via WebSocket Hub.
   - Menambahkan **Anti-Downgrade Status Guard** pada `backend/internal/store/sql.go` dan `backend/internal/store/memory.go` agar status `read` (centang 2 biru) tidak pernah ter-downgrade menjadi `delivered`.
2. **Backend Go — REST API Delivery Receipt Endpoint**:
   - Menambahkan method `UpdateReceipt(w, r)` di `backend/internal/api/chat_handler.go` untuk menangani `POST /api/messages/receipt`.
   - Mendaftarkan route di `backend/main.go` dengan proteksi middleware `auth.RequireJWT()` dan validasi BOLA `IsUserInConversation`.
   - Menambahkan unit test `backend/internal/api/chat_handler_receipt_test.go` (lulus 100%).
3. **Frontend Next.js — CacheStorage & Service Worker ACK**:
   - Menambahkan `saveAuthTokenToCache` dan `clearAuthTokenFromCache` di `frontend/lib/pushNotification.ts`.
   - Sinkronisasi token autentikasi ke `CacheStorage` browser (`wuzz-auth-cache`) pada `frontend/lib/auth-context.tsx`.
   - Memperbarui Service Worker di `frontend/public/sw.js` (bump ke `v1.0.7`): saat event `push` aktif, Service Worker melakukan background `fetch('/api/messages/receipt')` dengan token dari CacheStorage.

### Test Evidence
- **Backend Tests (`go test -count=1 ./...`)**: **100% PASS** di seluruh unit & integration test.
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully** (0 error TypeScript & Turbopack).

---

## 🚀 Milestone 8.11: Scoped Real-Time Join Request Notification & Badge Counter (20 September 2026)

### Latar Belakang Masalah
Ketika pengguna mengajukan izin bergabung (*join request*) ke subgrup/forum privat (`POST /api/groups/{id}/join-request`), permohonan hanya tersimpan diam di database relasional `conversation_join_requests`. Tidak ada notifikasi real-time WebSocket, tidak ada Web Push notification, dan tidak ada indikator badge jumlah permohonan tertunda di tombol `📋 Kelola Izin`. Admin hanya dapat mengetahui adanya permohonan jika membuka subgrup drawer dan mengklik tombol tersebut secara berkala.

### Solusi & Perubahan Terverifikasi (DEC-014)
1. **Penyaringan Ketat Penerima Notifikasi (*Scoped Recipient Model*)**:
   - Menambahkan method `GetSubGroupAdmins(subGroupID)` di `backend/internal/store/group_store.go`: hanya mengambil `creator` subgrup dan anggota dengan role `admin` atau `creator` di dalam subgrup tersebut.
   - Admin grup induk yang **tidak bergabung** ke subgrup privat **TIDAK dikirimi notifikasi**, mencegah spam notifikasi dan menjaga privasi ruang diskusi.
2. **Pengiriman Notifikasi Real-Time Ganda (WebSocket + Web Push)**:
   - Menambahkan method `NotifyUsers` di `backend/internal/push/push.go` dan `backend/internal/ws/hub.go`.
   - Menambahkan `TypeJoinRequest` di `backend/internal/ws/message.go` dan `types.ts`.
   - Pada `handleRequestToJoinSubGroup`: dispatch WebSocket event dan Web Push notification langsung ke admin/creator subgrup terkait.
   - Pada `handleRespondJoinRequest`: dispatch notifikasi balik secara live ke pemohon (`targetUserID`) saat permohonan disetujui atau ditolak.
3. **Pending Requests Counter di Endpoint Subgrup**:
   - Menambahkan kolom `pending_requests_count` pada kueri `GetActiveSubGroups` di `backend/internal/store/group_store.go`.
   - Menambahkan `pending_requests_count?: number` pada interface `SubGroupItem` di `frontend/lib/types.ts`.
4. **Indikator Badge & In-App Banner di Frontend**:
   - Pada `frontend/app/chat/SubGroupListDrawer.tsx`: tombol `📋 Kelola Izin` kini menampilkan badge counter permohonan pending (misal `📋 Kelola Izin 🔴 1`), serta memperbarui counter secara optimistik saat aksi setujui/tolak dieksekusi.
   - Pada `frontend/app/chat/page.tsx`: WebSocket listener menangkap event `join_request` dan memunculkan toast banner in-app serta notifikasi native peramban jika tab sedang di latar belakang.

### Test Evidence
- **Backend Tests (`go test ./...`)**: **100% PASS** di seluruh unit, store, api, dan integration test suite (termasuk unit test join request di `subgroup_test.go` dan `group_handler_test.go`).
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully** (0 error TypeScript & Turbopack).

---

## 🚀 Milestone 8.12: Production Load Testing, Dual-Tier Rate Limiting & Scalability Optimizations (20 September 2026)

### Latar Belakang & Hasil Load Test Production
Pengujian beban (load & stress test) menggunakan Grafana k6 v0.55.0 dijalankan secara langsung ke production Fly.io (`wuzz-chat-backend.fly.dev`) dan Supabase PostgreSQL (`ap-northeast-2`):
- **Skenario 1b (14 DM Users)**: 100% stabil, latensi WS 244ms, zero disconnect.
- **Skenario 1 (100 Concurrent DM Users)**: Berhasil mentransmisikan 7.778 pesan (~11.7 msg/s), latensi WS p(95) 1.75s.
- **Skenario 2 (Group Chat 10 Users)**: 12.445 pesan tersalurkan (Fanout 10.35x), 0% packet loss.
- **Skenario 3 (Stress 250 Users)**: 37.020 pesan diterima live (23 MB throughput), 100% WS handshake success.
- **Skenario 4 (Spike DDoS Test)**: Memblokir lonjakan 50 login/detik dengan 0 server error (500).

### Solusi & Optimasi Backend Terverifikasi
1. **Dual-Tier Rate Limiting (`backend/internal/auth/ratelimit.go`)**:
   - **Layer 1 (Per-IP / Anti-DDoS)**: Batas dilonggarkan ke **100 request/menit per IP** untuk mencegah false-positive pada jaringan kantor/kampus (shared NAT).
   - **Layer 2 (Per-Username / Anti-Brute Force)**: Dibatasi maksimal **15 request/menit per username** dengan pesan penolakan yang presisi.
   - **Body Stream Preservation**: Membaca field `username` dari body JSON secara aman (dibatasi 4KB) dan me-restore `r.Body` (`io.NopCloser`) untuk downstream handler.
2. **Database Connection Pool Tuning (`backend/internal/store/sql.go`)**:
   - `db.SetMaxOpenConns(25)` dan `db.SetMaxIdleConns(10)`.
   - `db.SetConnMaxIdleTime(2 * time.Minute)` dan `db.SetConnMaxLifetime(5 * time.Minute)`.
3. **Live Redis Pub/Sub Cluster Verification (`backend/internal/broker/`, `backend/internal/ws/`)**:
   - Streaming channel `ReceiveMessage(r.ctx)` pada `redis_broker.go` tanpa perantara channel buffer wrapper.
   - Uji E2E Live Redis (`TestHub_LiveRedisClusterSync` & `TestRedisBroker_Integration`) PASS 100% antar-instance node via Upstash Redis.
4. **Deploy Fly.io Production**:
   - Berhasil di-deploy ke `wuzz-chat-backend.fly.dev` (Health check: HTTP/2 200 OK).

### Test Evidence
- **Backend Tests (`go test -v ./...`)**: **100% PASS** di seluruh unit, store, api, broker, ws, dan integration test suite.
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully** (0 error TypeScript & Turbopack).
- **Production Health Check**: `curl -sI https://wuzz-chat-backend.fly.dev/health` ➔ `HTTP/2 200 OK`.

---

## 🚀 Milestone 8.13: Real-Time Read Receipt Fix & Bulk Status Storage Sync (20 September 2026)

### Latar Belakang Masalah
Saat User A mengirim pesan dan terkirim (centang 2 abu-abu), ketika User B membuka chat, status di device User A tidak langsung berubah menjadi centang 2 biru dan baru berubah saat User B membalas pesan. Penyebabnya adalah:
1. Guard `if (currentRoom && ...)` di WebSocket listener frontend membuang event `TypeReceipt` saat User A berada di halaman Home / Daftar Chat / Sidebar.
2. Bulk read receipt (`!msg.id`) saat membuka room tidak memperbarui status di IndexedDB lokal pengirim.

### Solusi & Implementasi
1. **IndexedDB Batch Status Update (`frontend/lib/messageCache.ts`)**:
   - Menambahkan fungsi `updateRoomCachedMessagesStatus(roomId, newStatus)` yang memanfaatkan index `by_room` untuk iterasi cepat non-blocking.
   - Menerapkan *anti-regression guard* berbasis `STATUS_WEIGHT` (mencegah status `read` tertimpa kembali menjadi `delivered`/`sent`).
2. **WebSocket Event Routing (`frontend/app/chat/page.tsx`)**:
   - Menyesuaikan penanganan `case 'receipt':` agar selalu meneruskan event ke `setLastIncomingMessage(msg)` sehingga snippet dan icon di `Sidebar.tsx` langsung ter-update secara real-time.
   - Mengintegrasikan pembaruan status bulk ke IndexedDB lokal saat menerima `TypeReceipt` tingkat room.
3. **Automated Test Suite (`frontend/test-message-cache.mjs`)**:
   - Menambahkan skenario Test 6b untuk memverifikasi `updateRoomCachedMessagesStatus` dan proteksi anti-downgrade.

### Test Evidence
- **Frontend IndexedDB Tests (`node frontend/test-message-cache.mjs`)**: **100% PASS** (9 skenario uji).
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully** (0 error TypeScript & Turbopack).
- **Backend Tests (`go test ./...`)**: **100% PASS**.

---

## 🚀 Milestone 9.0: Architecture Discovery, Refinement & Technical Specification for Group Memory AI (20 September 2026)

### Latar Belakang & Visi Produk
Merumuskan arsitektur dan spesifikasi teknis fitur pembeda utama WuzzChat: **Group Memory AI** dengan filosofi:
*"AI captures. Humans validate. Wuzz remembers."*
Forum diskusi sementara (sub-group) yang memiliki batas waktu (TTL 1 minggu / 1 bulan) akan diubah menjadi memori pengetahuan grup permanen setelah melalui gerbang validasi Admin grup.

### Keputusan Produk & Desain Kunci (Approved)
1. **Journey Lite Masuk MVP**: Rekonstruksi perjalanan diskusi secara kausal (Awalnya... → Kemudian... → Akhirnya...) untuk menangkap perubahan pemikiran kelompok, bukan sekadar rangkuman statis.
2. **Evidence-Backed Decisions**: Setiap poin keputusan (*decision*) wajib memiliki bukti kutipan pesan (*evidence snapshot*) yang tahan terhadap penghapusan pesan asli.
3. **Structured Confidence Level**: AI menghasilkan level keyakinan (`HIGH`, `MEDIUM`, `LOW`) dengan rubrik deterministic scoring.
4. **Batas Pesan Terproses**: Limit maksimum 1.000 pesan per forum untuk menjaga kualitas memori dan biaya token.
5. **Human Review Flow Cepat (<30 Detik)**: Admin grup diberikan 4 aksi: *Setujui Semua (Approve All)*, *Edit Per-Artefak*, *Hapus Journey Lite*, atau *Tolak Draft*.
6. **Strict Group-Scoped Isolation**: Data memori terisolasi penuh pada grup induk terkait; dilarang keras terjadi kebocoran lintas grup atau memori global.

### Hasil Deliverable Spesifikasi Teknis
- **`docs/GROUP_MEMORY_AI_SPEC.md`**: Dokumen spesifikasi teknis komprehensif (1.408 baris) mencakup 16 area arsitektural:
  1. Domain Model
  2. State Machine (Job & Draft)
  3. Database Schema Proposal (7 Tabel SQL PostgreSQL)
  4. Job Queue Design (PostgreSQL `FOR UPDATE SKIP LOCKED`)
  5. AI Prompt Contract (System Prompt & Boundary `[DATA DISKUSI]`)
  6. Structured Output Contract (JSON Schema & TypeScript Interfaces)
  7. Evidence Model (Self-contained snapshot)
  8. Confidence Model (Deterministic scoring)
  9. Review Flow Backend (5 REST API endpoints)
  10. Review Flow Frontend (Client state machine & modal drawer)
  11. Notification Flow (WebSocket & push events)
  12. Publication Flow (Draft → Immutable read-model `approved_memories`)
  13. Failure Handling & Fallback
  14. Retry Strategy (Exponential backoff 3x)
  15. Metrics & Analytics tracking
  16. Security & Privacy (Prompt injection defense, data minimization)
- **Pembaruan Roadmap & Arsitektur**:
  - `docs/ROADMAP.md`: Menambahkan **Fase 10: Group Memory AI** beserta milestone M1 s/d M7.
  - `docs/ARCHITECTURE.md`: Menambahkan bab arsitektur antrean worker PostgreSQL `SKIP LOCKED` dan relasi 7 tabel memori.

### Status Implementasi
- Dokumen spesifikasi teknis: **100% SELESAI & DISETUJUI**.
- Rencana eksekusi: Milestone M1 & M2 SELESAI di branch `feature/group-memory-ai`.

---

## 🚀 Milestone 10.1: Group Memory AI — Foundation & Data Model (20 September 2026)

### Latar Belakang & Implementasi
Membangun fondasi data persisten dan layer Go repository untuk mendukung 7 tabel entitas Group Memory AI:
1. **Auto-Migration DDL 7 Tabel (`backend/internal/store/sql.go`)**:
   - `forum_memory_jobs`: Job antrean AI asinkron (`QUEUED`, `PROCESSING`, `COMPLETED`, `FAILED`).
   - `memory_drafts`: Kontainer draft hasil AI sebelum disetujui.
   - `memory_artifacts`: Butir memori (`SUMMARY`, `DECISION`, `JOURNEY_LITE`) dengan confidence level.
   - `artifact_evidences`: Kutipan pesan asli pendukung keputusan yang tahan terhadap penghapusan pesan asli.
   - `approved_memories`: Read-model terdenormalisasi berkecepatan tinggi dengan snapshot JSONB keputusan.
   - `memory_review_actions`: Audit log append-only merekam tindakan validasi admin.
   - `memory_view_events`: Analitik pembacaan memori oleh anggota grup.
2. **Domain Models & SQL Repository (`backend/internal/store/memory_store.go`)**:
   - Interface `MemoryStore` dan implementasi `SQLMemoryStore` kompatibel PostgreSQL & SQLite.
   - Integrasi inisialisasi `memoryStore` di `backend/main.go`.
3. **Automated Test Suite**:
   - `memory_store_test.go`: 100% PASS (Job lifecycle, Draft & Artifacts, Approval/Rejection, View Events).

---

## 🚀 Milestone 10.2: Group Memory AI — Job Queue & Expiry Trigger (20 September 2026)

### Latar Belakang & Implementasi
Menghubungkan trigger kedaluwarsa forum ke antrean AI dan membangun background daemon Go untuk memproses antrean job secara atomik dan non-blocking:
1. **Ekstensi `ExpireSubGroupsBatchDetailed` (`backend/internal/store/group_store.go`)**:
   - Mengembalikan daftar forum dan grup induk yang baru saja expired secara atomik dan membersihkan join request.
2. **Pemicu Otomatis di `SubGroupTTLWorker` (`backend/internal/worker/subgroup_ttl_worker.go`)**:
   - Injeksi `memoryStore` ke `SubGroupTTLWorker`.
   - Saat subgrup kedaluwarsa, otomatis membuat `ForumMemoryJob` (`status = 'QUEUED'`) dengan guard idempotency.
3. **Daemon Background Worker `MemoryJobWorker` (`backend/internal/worker/memory_worker.go`)**:
   - Polling antrean `forum_memory_jobs` berstatus `QUEUED` secara berkala (default 15 detik).
   - Operasi klaim atomik `ClaimJob` (`QUEUED` → `PROCESSING`) aman untuk multi-instance cluster.
   - Menghitung jumlah pesan percakapan di forum dan menyediakan interface hook `MemoryJobProcessor` (siap diinjeksi modul AI di M3).
   - Retry scheduler dengan exponential backoff bertingkat (30 detik, 2 menit, 8 menit / terminal fail).
4. **Wiring Lifecycle Server (`backend/main.go`)**:
   - Menjalankan `MemoryJobWorker` secara concurrent saat booting dengan graceful shutdown terkelola.
5. **Automated Test Suite**:
   - `subgroup_ttl_worker_test.go` & `memory_worker_test.go`: 100% PASS.

---

## 🚀 Milestone 10.3: Group Memory AI — AI Service Integration & Structured Output (20 September 2026)

### Latar Belakang & Implementasi
Mengintegrasikan layanan AI dan pemrosesan terstruktur untuk menyaring riwayat diskusi forum expired menjadi draft pengetahuan yang komprehensif, tahan injeksi prompt, dan terverifikasi bukti snapshot:
1. **Definisi Kontrak & Immutable Prompt Engine (`backend/internal/ai/service.go`)**:
   - Tipe data kontrak `MemoryGenerationInput`, `MemoryGenerationOutput`, `DecisionWithEvidence`, `JourneyPhaseInput`.
   - System prompt immutabel dengan pembatas `[DATA DISKUSI]` untuk pencegahan prompt injection dari pesan pengguna.
   - Interface `AIService` untuk abstraksi provider model kecerdasan buatan.
2. **Parser JSON, Normalizer & Providers (`backend/internal/ai/provider.go`)**:
   - `ParseStructuredOutput()` yang membersihkan markdown fence, memvalidasi JSON schema, serta menormalisasi confidence score (0.0 - 1.0).
   - `MockAIService` untuk pengujian offline dan `GeminiProvider` untuk integrasi REST API Google Gemini (`gemini-1.5-flash`).
   - Pabrik instansiasi `NewAIServiceFromEnv()` yang mendeteksi `GEMINI_API_KEY` / `AI_API_KEY` dengan fallback otomatis ke mock provider saat dev/test.
3. **Pipeline Pemrosesan & Evidence Resolver (`backend/internal/ai/processor.go`)**:
   - Implementasi `MemoryProcessor` yang memenuhi interface `worker.MemoryJobProcessor`.
   - Mengambil hingga 1.000 riwayat pesan forum dan mengirimkannya ke AI Service.
   - Resolusi bukti snapshot pesan (`message_preview` max 200 karakter, `message_sender_name`, dan `message_sent_at`) yang memastikan integritas bukti keputusan meskipun pesan asli dihapus (`delete for everyone`).
   - Menyimpan seluruh artefak (Summary, Decisions + Evidences, Journey Lite) secara atomik ke dalam `MemoryDraft` berstatus `pending_review`.
4. **Wiring System & Test Suite (`backend/main.go` & `backend/internal/ai/service_test.go`)**:
   - Menghubungkan `MemoryProcessor` ke `MemoryJobWorker` via `memoryWorker.SetProcessor(memoryProcessor)`.
   - Pengujian unit dan full pipeline (`service_test.go`) lulus 100%.

### Test Evidence
- **Backend Tests (`go test ./...`)**: **100% PASS** di seluruh unit, store, worker, broker, api, dan ai package.
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully** (0 error TypeScript & Turbopack).

---

## 🚀 Milestone 10.4: Group Memory AI — Review Backend API & Knowledge Endpoints (20 September 2026)

### Latar Belakang & Implementasi
Membangun REST API terproteksi dengan kontrol akses multi-tier (RBAC) untuk validasi/kurasi draft memori oleh Admin serta konsumsi pengetahuan permanen bagi seluruh anggota grup:
1. **Helper Kueri Store (`backend/internal/store/memory_store.go`)**:
   - Menambahkan `GetArtifactByID` untuk validasi scope kepemilikan draft dan manipulasi artefak.
   - Menambahkan `GetApprovedMemoryByID` untuk pemuatan detail memori terkurasi.
2. **REST API Handler & Controller (`backend/internal/api/memory_handler.go`)**:
   - **Admin Review Endpoints (Hanya Role Admin/Creator)**:
     - `GET /api/memory/drafts?group_id={id}`: Mengambil daftar draft pending review di grup.
     - `GET /api/memory/drafts/{draft_id}`: Detail draft lengkap dengan artefak dan evidence snapshot.
     - `POST /api/memory/drafts/{draft_id}/approve`: Persetujuan draft secara atomik, publikasi `ApprovedMemory`, pencatatan `MemoryReviewAction`, dan broadcast WebSocket real-time ke grup.
     - `POST /api/memory/drafts/{draft_id}/reject`: Penolakan draft dengan alasan dan pencatatan audit log `REJECTED`.
     - `PATCH /api/memory/drafts/{draft_id}/artifacts/{artifact_id}`: Penyuntingan teks artefak, menandai `is_human_edited = true`, dan mencatat action audit `EDITED_*`.
     - `DELETE /api/memory/drafts/{draft_id}/journey`: Penghapusan Journey Lite (`is_removed = true`) dan pencatatan action audit `REMOVED_JOURNEY_LITE`.
     - `POST /api/memory/drafts/{draft_id}/approve-with-changes`: Persetujuan dengan penanda eksplisit `has_human_edits = true`.
   - **Member Knowledge Endpoints (Semua Anggota Grup)**:
     - `GET /api/groups/{id}/memories`: Daftar memori grup terkurasi dengan pagination limit & offset.
     - `GET /api/memories/{memory_id}`: Detail memori terkurasi lengkap beserta snapshot keputusan dan perjalanan diskusi, sekaligus mencatat `memory_view_events` analitik secara async non-blocking.
3. **Router Wiring & Sub-path Integration (`backend/main.go` & `backend/internal/api/group_handler.go`)**:
   - Pendaftaran rute `/api/memory/` dan `/api/memories/` dengan middleware autentikasi JWT.
   - Dispatching rute `/api/groups/{id}/memories` langsung di `RouteGroupRequest`.
4. **Automated Test Suite (`backend/internal/api/memory_handler_test.go`)**:
   - Pengujian otorisasi berlapis (Admin 200 OK vs Member/Outsider 403 Forbidden).
   - Pengujian siklus hidup review penuh (List, Detail, Edit, Delete Journey, Approve with Changes, Reject, View List & Detail, View Events Tracking) 100% PASS.

### Test Evidence
- **Backend Tests (`go test ./...`)**: **100% PASS** di seluruh unit, store, worker, broker, api, dan ai package (termasuk `TestMemoryHandler_AdminReviewLifecycle` & `TestMemoryHandler_RejectDraft`).
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully** (0 error TypeScript & Turbopack).

---

## 🚀 Milestone 10.5: Group Memory AI — Admin Review UI (20 September 2026)

### Latar Belakang & Implementasi
Membangun antarmuka web (UI/UX) bagi Admin dan Creator grup untuk meninjau, menyunting, dan memvalidasi draft memori AI sebelum dipublikasikan secara permanen:
1. **Definisi Tipe & Kontrak TypeScript (`frontend/lib/types.ts`)**:
   - `MemoryConfidence`, `ArtifactEvidenceItem`, `MemoryArtifactItem`, `MemoryDraftDetail`, `MemoryDraftListItem`.
   - `ApprovedEvidenceItem`, `ApprovedDecisionItem`, `ApprovedMemoryListItem`, `ApprovedMemoryDetail`.
2. **Klien REST API Helper (`frontend/lib/api.ts`)**:
   - `fetchMemoryDrafts`, `fetchMemoryDraftDetail`, `approveMemoryDraft`, `rejectMemoryDraft`, `updateMemoryArtifact`, `removeJourneyLite`.
   - Terintegrasi dengan mekanisme `AbortController` timeout 15 detik dan otomatis token recovery.
3. **Komponen Kartu Review (`frontend/app/chat/memory/`)**:
   - `ConfidenceBadge`: Badge visual tingkat keyakinan (HIGH: hijau ●, MEDIUM: amber ◐, LOW: merah ○).
   - `SummaryReviewCard`: Menampilkan teks ringkasan diskusi AI dengan mode penyuntingan inline.
   - `DecisionReviewCard`: Menampilkan poin keputusan terstruktur beserta kutipan bukti sumber percakapan (`message_preview`, pengirim, tanggal) dan link tautan "Buka di diskusi asli →".
   - `JourneyLiteReviewCard`: Menampilkan kronologi alur diskusi (*Awalnya... Kemudian... Akhirnya...*) serta opsi tombol [🗑 Hapus dari Memori] dengan dialog konfirmasi aman.
   - `JourneyLiteSkippedCard`: Komponen placeholder saat forum singkat langsung mencapai konsensus.
4. **Modal Container & Sticky Action Bar (`frontend/app/chat/memory/MemoryDraftReviewModal.tsx`)**:
   - Mengikuti kaidah *Dual-Platform (Mobile 100dvh & Desktop Modal)* dengan sticky header dan sticky action bar berpadding safe-area insets.
   - Tombol `[✅ Setujui & Publikasikan]` (otomatis mendeteksi suntingan untuk `approve-with-changes`).
   - Tombol `[❌ Tolak Draft]` dengan dialog input alasan penolakan.
   - Perlindungan loading state & disabled button untuk mencegah duplikasi submit (*double-click race condition*).
5. **Integrasi Entry Point di Chat UI (`SubGroupListDrawer.tsx` & `page.tsx`)**:
   - Banner **"Draft Memori AI Siap Direview"** otomatis tampil di drawer topik forum bagi Admin saat ada forum kedaluwarsa yang siap divalidasi.
   - Integrasi modal review ke state utama chat dengan feedback in-app toast saat disetujui/ditolak.

### Test Evidence
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully** (0 error TypeScript & Turbopack).
- **Backend Tests (`go test ./...`)**: **100% PASS** di seluruh paket backend.

---

## 🚀 Milestone 10.6: Group Memory AI — Member Knowledge Viewer (20 September 2026)

### Latar Belakang & Implementasi
Membangun antarmuka bagi seluruh anggota grup untuk menelusuri, membaca, dan mempelajari memori pengetahuan yang telah divalidasi dan dipublikasikan oleh admin:
1. **Modal Arsip Linimasa Memori (`frontend/app/chat/memory/GroupMemoryListModal.tsx`)**:
   - Menampilkan daftar linimasa arsip memori grup dengan kartu ringkasan interaktif.
   - Fitur pencarian instan klien (filtering judul forum, ringkasan, atau nama admin validator).
   - Badge jumlah keputusan dan indikator status penyuntingan (*Telah Disunting*).
2. **Modal Detail Pengetahuan Terpublikasi (`frontend/app/chat/memory/GroupMemoryDetailModal.tsx`)**:
   - Menampilkan ringkasan eksekutif (*Snapshot Summary*), kartu butir keputusan terverifikasi (*Decisions*), kutipan bukti asli (*Evidence Citations*) dengan metadata pengirim dan cap waktu lokal.
   - Menampilkan visualisasi *Journey Lite* (*Awalnya... Kemudian... Akhirnya...*) jika tersedia.
   - Signature verifikasi admin dengan nama validator dan tanggal persetujuan.
   - Deep-linking interaktif "Buka di percakapan asli →" dan "Buka Forum Asli" yang langsung menavigasi pengguna ke riwayat pesan forum terkait.
3. **Integrasi Entry Point Pengguna (`frontend/app/chat/`)**:
   - **Status Bar (`StatusBar.tsx`)**: Menambahkan tombol aksi `🧠 Memori` pada header grup untuk akses langsung satu ketukan ke koleksi pengetahuan AI.
   - **Drawer Topik Forum (`SubGroupListDrawer.tsx`)**: Menambahkan tombol permanen **"🧠 Arsip Memori Pengetahuan AI"** bagi seluruh anggota grup.
   - **Banner Forum Kedaluwarsa (`page.tsx`)**: Menampilkan banner informatif otomatis saat anggota membuka forum yang telah kedaluwarsa dengan tombol **"🧠 Lihat Memori Grup →"**.
   - **Wiring State Global (`page.tsx`)**: State `isMemoryListOpen` dan `selectedApprovedMemoryId` terhubung mulus dengan routing chat.

### Test Evidence
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully in 2.4s** (Next.js 16.3.5 Turbopack, 0 TypeScript & lint error).
- **Backend Tests (`go test -v ./...`)**: **100% PASS** di seluruh modul backend Go.
- **Server Lifecycle**: 0 listening ports terabaikan (`ss -tulpn` bersih).

---

## 🚀 Milestone 10.7: Group Memory AI — E2E Integration, Web Push Notifications & Final Polish (20 September 2026)

### Latar Belakang & Implementasi
Menuntaskan seluruh rangkaian implementasi fitur Group Memory AI ("AI captures. Humans validate. Wuzz remembers.") dengan menghubungkan orkestrasi notifikasi push, pemisahan dependensi provider AI, dan integrasi deep-linking PWA:
1. **Multi-Vendor Provider Factory & Universal Error Taxonomy (`backend/internal/ai/`)**:
   - `NewAIServiceFromEnv()` mendukung konfigurasi dinamis via environment variable `AI_PROVIDER` (default `gemini`, opsi `openai`, `ollama`, `mock`) dan `AI_MODEL`.
   - Fallback otomatis ke `MockAIService` saat API key tidak tersedia untuk menjamin keamanan continuous integration dan pengujian lokal tanpa internet/kuota.
   - Taksonomi error: membedakan `ErrAIRateLimited` (429, timeout) sebagai *retryable error* untuk dieksekusi ulang dengan exponential backoff, serta `ErrAIBadAuth` (401, 403) sebagai *fatal terminal failure*.
2. **Helper Web Push Notification Terstruktur (`backend/internal/push/`)**:
   - Menambahkan `NotifyMemoryEvent(userIDs, title, body, tag, data)` pada `push.Service` untuk dispatch notifikasi Web Push VAPID terenkripsi.
   - Mengintegrasikan fallback otomatis parameter `deep_link` ke field `url` payload push.
3. **Dispatch Notifikasi Siklus Hidup Memori AI (`backend/internal/ai/` & `backend/internal/api/`)**:
   - **`MemoryProcessor.ProcessMemoryJob`**: Mengirim push notification `memory_draft_ready` ke seluruh Admin dan Creator grup saat pemrosesan ringkasan AI selesai.
   - **`MemoryHandler.handleApproveDraft`**: Mengirim push notification `memory_published` ke seluruh anggota grup (`user_id != approved_admin_id`) seketika saat draft divalidasi dan dipublikasikan, serta menyiarkan pesan sistem `BroadcastGroupSystemEvent`.
4. **PWA Deep-Linking & Dynamic Search Param Routing (`frontend/`)**:
   - **Service Worker (`public/sw.js`)**: Memperbarui event listener `notificationclick` untuk memprioritaskan navigasi ke `data.deep_link` jika tersedia.
   - **Chat Page (`frontend/app/chat/page.tsx`)**: Mendukung URL query parameter `?openDraft=<id>` dan `?openMemory=<id>` untuk membuka modal review atau modal memori secara otomatis saat aplikasi dibuka dari push notification.

### Test Evidence
- **Frontend Turbopack Build (`npm run build`)**: **✓ Compiled successfully in 2.2s** (0 TypeScript & Turbopack error).
- **Backend Test Suite (`go test -v ./...`)**: **100% PASS** di seluruh modul (`internal/store`, `internal/worker`, `internal/ai`, `internal/api`, `internal/ws`, `internal/push`).
- **Server Lifecycle**: 0 listening ports terabaikan (`ss -tulpn` bersih).

---

## 🚀 Milestone 10.8: Group Memory AI — Groq Provider Integration, Instant Expiry Bypass & Full Config Modularization (20 September 2026)

### Latar Belakang & Implementasi
Menyempurnakan keandalan operasional, fleksibilitas integrasi, serta kecepatan respons dari ekosistem Group Memory AI:
1. **Groq LPU Provider Engine (`backend/internal/ai/provider.go`)**:
   - Menambahkan implementasi `GroqProvider` yang kompatibel dengan protokol OpenAI Chat Completions dan format keluaran `response_format: {"type": "json_object"}`.
   - Model aktif terverifikasi: `qwen/qwen3.8-27b` dengan waktu pemrosesan inferensi ~2 detik per ringkasan forum.
   - Menambahkan dukungan URL base modular (`GROQ_BASE_URL`, `GEMINI_BASE_URL`, `AI_BASE_URL`).
2. **Instant Expiry & TTL Bypass Flow (`backend/` & `frontend/`)**:
   - **Database Store (`backend/internal/store/group_store.go`)**: Method `ExpireSubGroupNow(subGroupID string)` untuk memanipulasi `expires_at` ke masa lampau.
   - **REST API (`backend/internal/api/group_handler.go`)**: Endpoint `POST /api/groups/{id}/subgroups/{subId}/expire` yang secara atomik mengunci forum dan langsung menjadwalkan `ForumMemoryJob`.
   - **Frontend UI (`frontend/app/chat/SubGroupListDrawer.tsx`)**: Tombol aksi admin **"⚡ Akhiri & AI"** pada setiap kartu forum topik.
3. **Pembersihan Seluruh Hardcoded Constants Menjadi Modular**:
   - Seluruh batasan, timeout, interval, dan parameter dihubungkan ke environment variables:
     - Hyperparameter AI: `AI_TIMEOUT_SECONDS` (default 45s), `AI_TEMPERATURE` (default 0.2).
     - Pemrosesan Pesan: `MEMORY_MAX_MESSAGES_ANALYSIS` (default 1000), `MEMORY_EVIDENCE_MAX_PREVIEW_LEN` (default 200).
     - Background Worker: `MEMORY_WORKER_INTERVAL_SECONDS` (default 15s), `MEMORY_JOB_BATCH_SIZE` (default 5), `MEMORY_JOB_MAX_ATTEMPTS` (default 3).
     - Negative Error Recovery: `MEMORY_RETRY_DELAY_1` (30s), `MEMORY_RETRY_DELAY_2` (2m), `MEMORY_RETRY_DELAY_3` (8m).
   - Pemutakhiran menyeluruh pada `backend/.env.example` dan `backend/.env`.
4. **Verifikasi Simulasi Live End-to-End Headless**:
   - Menjalankan simulasi penuh tanpa browser: Registrasi user, pembentukan grup, pembuatan forum, pengiriman 5 chat interaktif via WebSocket, instant expire bypass, ekstraksi AI Groq (2 decisions + snapshot evidence + summary), validasi dan publikasi admin, serta pembacaan linimasa memori oleh anggota grup.

### Test Evidence
- **Backend Tests (`go test ./...`)**: **100% PASS** di seluruh modul backend Go.
- **Frontend Build (`npm run build`)**: **✓ Compiled successfully** (0 error TypeScript & Turbopack).
- **Server Lifecycle**: 0 listening ports terabaikan (`fuser 8080/tcp 3000/tcp` bersih).

---

## 🐛 Bug Fix: SubGroupListDrawer React Hooks Order Violation (20 September 2026)

### Latar Belakang & Perbaikan
- **Isu**: Mengklik tombol `🏛️ Forum` di status bar menyebabkan seluruh halaman crash ke error boundary (*"This page couldn't load"*).
- **Root Cause**: Deklarasi hook `const [expiringId, setExpiringId] = useState<string | null>(null)` berada di bawah *early return* `if (!isOpen) return null`, melanggar aturan urutan rendering React (*Rendered more hooks than during previous render*).
- **Solusi**: Memindahkan hook `expiringId` ke puncak komponen (sebelum pengecekan `isOpen`) di [`frontend/app/chat/SubGroupListDrawer.tsx`](../frontend/app/chat/SubGroupListDrawer.tsx).
- **Verifikasi**: `npm run build` Turbopack lulus 100% tanpa error.



---

## 🐛 Bug Fix: Modal Memori Terpotong di Mobile & Banner Draft Tidak Muncul (20 September 2026)

### Bug 1 — Banner "Draft Siap Direview" tidak muncul untuk Admin
- **Isu**: Setelah forum expired dan AI memproses draft, banner review di `SubGroupListDrawer` tidak muncul meskipun draft sudah ada di database.
- **Root Cause**: `canCreateTopic` dipakai di dalam `useCallback` tapi tidak masuk dependency array `[parentGroupId]` → fetch draft tidak pernah dipicu ulang saat role user ter-load setelah render pertama.
- **Solusi**: Pisahkan fetch draft dari `fetchSubgroups` ke `useEffect` tersendiri dengan dependency `[isOpen, canCreateTopic, parentGroupId]` agar reaktif terhadap perubahan role. Juga reset `memoryDrafts` saat drawer ditutup.
- **File**: [`frontend/app/chat/SubGroupListDrawer.tsx`](../frontend/app/chat/SubGroupListDrawer.tsx)

### Bug 2 — Modal "Arsip Memori" terpotong/berantakan di mobile
- **Isu**: Saat klik "Buka Arsip →", modal `GroupMemoryListModal` muncul hanya setengah layar dan tidak punya overlay penuh di mobile.
- **Root Cause**: `.chat-main-pane` di CSS memiliki `overflow: hidden` + `position: relative` + `z-index: 10` → menciptakan **stacking context baru** yang menjebak `position: fixed` child. Modal `fixed inset-0` menjadi relatif terhadap container, bukan viewport.
- **Solusi**: Gunakan `createPortal(modalContent, document.body)` di ketiga modal memory (`GroupMemoryListModal`, `GroupMemoryDetailModal`, `MemoryDraftReviewModal`) agar di-render langsung ke `<body>`, bebas dari stacking context parent.
- **Files**: `frontend/app/chat/memory/GroupMemoryListModal.tsx`, `GroupMemoryDetailModal.tsx`, `MemoryDraftReviewModal.tsx`

### Bug 3 — Drawer & modal terbuka bersamaan (visual clash)
- **Isu**: Saat klik "Buka Arsip" atau "Review →" di drawer, drawer dan modal tampil bersamaan sebelum animasi tutup selesai.
- **Solusi**: Tambah `setTimeout(..., 300ms)` di handler `onOpenMemoryList` dan `onOpenReviewModal` di `page.tsx` agar drawer selesai animasi menutup sebelum modal terbuka.
- **File**: [`frontend/app/chat/page.tsx`](../frontend/app/chat/page.tsx)

### Test Evidence
- `npm run build` (Turbopack Next.js 16) lulus ✅ — 0 TypeScript error, 0 kompilasi error.

---

## 🎨 UI/UX Refactor: AI Memory Modals Design System Compliance & Portal Root Isolation (20 September 2026)

### Latar Belakang & Masalah
- **Isu**: Tampilan modal "Arsip Memori" dan "Review Draft Memori AI" di mobile melayang tidak beraturan, backdrop tidak muncul, dan card terhimpit di bagian atas layar.
- **Root Cause**: Komponen modal memori sebelumnya ditulis menggunakan utility classes Tailwind CSS (`fixed inset-0 z-[1000]`, `bg-slate-900`, dll) padahal proyek `wuzz-chat` menggunakan Custom Design System berbasis CSS Variables di `globals.css` tanpa Tailwind CSS compiler, sehingga seluruh class styling tersebut tidak dirender oleh browser.

### Perbaikan yang Dilakukan
1. **Portal Root Isolation (`frontend/app/layout.tsx` & `frontend/lib/usePortalTarget.ts`)**:
   - Menambahkan `<div id="modal-portal-root" />` di luar konteks `.chat-app-container`.
   - Mengimplementasikan custom hook `usePortalTarget()` untuk binding portal modal ke target elemen yang valid.
2. **Standardisasi Design System Primitives**:
   - Mengonversi `GroupMemoryListModal.tsx` dan `GroupMemoryDetailModal.tsx` ke primitive `.group-modal-backdrop.z-modal`, `.group-modal-card`, `.group-modal-header`, `.group-modal-close-btn`, `.group-form-input`, dan `.group-modal-body`.
   - Di mobile (`@media (max-width: 640px)`), modal otomatis tampil sebagai bottom sheet dengan transisi halus (`modalSlideUp`).
3. **Kartu Tinjauan & Komponen Pendukung (`ReviewCards.tsx`, `MemoryDraftReviewModal.tsx`, `ConfidenceBadge.tsx`, `globals.css`)**:
   - Menambahkan utility classes `.memory-review-card`, `.memory-textarea`, dan `.memory-evidence-item` di `globals.css`.
   - Mengganti seluruh sisa class Tailwind di `ConfidenceBadge` dan dialog tolak draft dengan styling berbasis token CSS (`var(--bg-elevated)`, `var(--border-default)`, `var(--accent-500)`).

### Test Evidence
- `npm run build` (Turbopack Next.js 16) lulus ✅ — 0 TypeScript error, 0 linting error.
- `go test ./...` (Backend Go) lulus ✅ — 100% test passed.

---

## 🛡️ Fase 0: Identity & Auth Hardening (Quick Wins) (21 September 2026)

### Latar Belakang & Masalah
Berdasarkan Audit Arsitektur Identitas dan Autentikasi WuzzChat, ditemukan 3 kerentanan kritis yang perlu diselesaikan tanpa memicu breaking change:
1. **R1: JWT Stateless Tanpa Revocation**: Logout tidak mencabut JWT, token tetap valid 7 hari setelah logout.
2. **R2: ForceResetPublicKey Tanpa Re-Auth**: Siapapun yang memiliki token JWT valid dapat mengganti public key dan ID perangkat E2EE tanpa verifikasi ulang password.
3. **R3: Tidak Ada Fitur Ganti Password**: Tidak ada endpoint untuk mengubah password atau memutus semua sesi aktif saat kredensial akun dicurigai bocor.

### Solusi & Implementasi Teknis
1. **JWT Revocation & Blacklist Management (R1)**:
   - Membuat tabel non-destruktif `revoked_tokens` dan `user_token_revocations` di [`store/sql.go`](../backend/internal/store/sql.go).
   - Menambahkan kontrak & implementasi `TokenStore` (`SQLTokenStore`) dengan fast-path memory cache `sync.Map` di [`store/token_store.go`](../backend/internal/store/token_store.go).
   - Menyematkan JTI UUID (`uuid.New()`) pada `jwt.RegisteredClaims` di [`auth/jwt.go`](../backend/internal/auth/jwt.go).
   - Middleware `RequireJWT` di [`auth/middleware.go`](../backend/internal/auth/middleware.go) memvalidasi status pencabutan token (JTI blacklist dan global user token revocation) berstatus `401 Unauthorized`.
   - Menjalankan background cleanup worker setiap 1 jam di [`main.go`](../backend/main.go) untuk membersihkan token kedaluwarsa.
2. **Re-Auth Gate pada Reset Kunci E2EE (R2)**:
   - `ResetPublicKey` (`POST /api/users/public-key/reset`) kini mewajibkan kolom `password` dan memverifikasinya via `userStore.VerifyPassword` sebelum mengizinkan rotasi kunci perangkat di [`api/auth_handler.go`](../backend/internal/api/auth_handler.go).
   - Menambahkan endpoint pre-check `POST /api/auth/verify-password` untuk re-autentikasi tindakan sensitif.
3. **Change Password & Global Invalidation (R3)**:
   - Menambahkan endpoint `POST /api/auth/change-password` di [`api/auth_handler.go`](../backend/internal/api/auth_handler.go).
   - Memvalidasi password lama, memvalidasi kekuatan password baru (6–128 karakter via `auth.ValidatePassword`), memperbarui hash bcrypt di database, dan mencabut semua token JWT aktif pengguna tersebut (`RevokeAllUserTokens`).
4. **Frontend Synchronization (Auth, Logout, Device Conflict & Password UI)**:
   - **API Interceptor Safe 401 Handling (`frontend/lib/api.ts`)**: Menambahkan whitelist endpoint verifikasi kredensial (`verify-password`, `change-password`, `public-key/reset`, `login`, `register`) agar kegagalan password (status 401) tidak memicu auto-logout dan redirect ke `/login?expired=1`.
   - **Re-Auth E2EE Key Reset (`frontend/lib/crypto/keyStore.ts`)**: Fungsi `forceResetUserE2EE(userId, password)` kini mengirimkan field `password` ke `POST /api/users/public-key/reset`. Menghapus fallback reset tanpa password pada `importAndSaveTransferredKeyPair` karena transfer kunci via QR sudah didukung native oleh `PUT /api/users/public-key`.
   - **Password Prompt pada Konflik Perangkat (`frontend/app/chat/DeviceConflictModal.tsx` & `page.tsx`)**: Menambahkan input password saat pengguna mengklik "🔑 Reset & Masuk di Perangkat Ini", meneruskan kredensial ke `forceResetUserE2EE`.
   - **UI Ganti Password (`frontend/app/chat/ProfileModal.tsx`)**: Menambahkan form interaktif "🔑 Ganti Password Akun" di tab Keamanan & Akun. Terintegrasi dengan `POST /api/auth/change-password`, mengonfirmasi pengalihan, dan melakukan logout otomatis saat seluruh sesi lama dicabut.
   - **Pembaruan Skrip Simulasi Pengujian (`frontend/test-*.mjs`)**: Menambahkan field `password` pada seluruh panggilan reset kunci di `test-two-device-simulation.mjs`, `test-group-simulation.mjs`, `test-two-user-e2ee-simulation.mjs`, `test-qr-device-transfer-simulation.mjs`, dan `test-android-pwa-simulation.mjs`.

### Test Evidence
- `go test -v ./...` di backend: **PASS 100%** (Termasuk `internal/api/auth_phase0_test.go` dan `internal/api/auth_e2ee_test.go`).
- `npm run build` di frontend: **PASS 100%** (Next.js 16.3.5 Turbopack compilation 0 error).
- **Live Curl Testing**: **PASS 100%** (12/12 skenario live curl lulus sempurna terhadap server backend nyata).

---

## 🖥️ Phase 1: Session Foundation & Remote Logout (22 September 2026)

### Latar Belakang & Masalah
Sebagai kelanjutan dari Phase 0 (JWT Revocation & Password Hardening), pengguna memerlukan visibilitas penuh atas sesi aktif mereka dan kemampuan untuk melakukan pencabutan sesi secara jarak jauh (*Remote Logout*):
1. **R5: Tidak Ada Session Inventory**: Pengguna tidak dapat melihat di perangkat atau peramban mana saja akun mereka sedang masuk.
2. **Kebutuhan Remote Logout**: Pengguna tidak dapat mengeluarkan akun dari satu perangkat tertentu (misal: laptop kantor yang tertinggal) tanpa harus mengubah password akun.
3. **Pencatatan Sesi Terpusat**: Perlunya tabel `sessions` terikat pada JTI token JWT untuk Stateful Session Tracking non-destruktif.

### Solusi & Implementasi Teknis
1. **Skema Basis Data & Auto-Migration (`backend/internal/store/sql.go`)**:
   - Menambahkan tabel `sessions` di PostgreSQL dan SQLite:
     ```sql
     CREATE TABLE IF NOT EXISTS sessions (
         id VARCHAR(64) PRIMARY KEY,              -- JTI dari JWT
         user_id VARCHAR(64) NOT NULL,
         device_id TEXT DEFAULT '',
         user_agent TEXT DEFAULT '',
         ip_address VARCHAR(45) DEFAULT '',
         is_revoked BOOLEAN DEFAULT FALSE,
         created_at TIMESTAMP NOT NULL,
         expires_at TIMESTAMP NOT NULL,
         last_active_at TIMESTAMP NOT NULL
     );
     CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id, is_revoked);
     CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);
     ```
2. **Session Store & Domain Layer (`backend/internal/store/session_store.go` [NEW])**:
   - Definisikan struct `Session` dan interface `SessionStore`.
   - Implementasi `SQLSessionStore` dengan method: `CreateSession`, `GetActiveSessions`, `RevokeSession`, `RevokeAllOtherSessions`, `IsSessionRevoked`, `TouchSession`, dan `CleanupExpiredSessions`.
   - Menyelaraskan `IsTokenRevoked` di [`backend/internal/store/token_store.go`](../backend/internal/store/token_store.go) agar langsung mendeteksi sesi yang dicabut di tabel `sessions`.
3. **JWT Helper & REST API Handlers (`backend/internal/auth/jwt.go`, `api/auth_handler.go`, `main.go`)**:
   - Menambahkan `GenerateTokenDetailed` di `jwt.go` untuk mengekstraksi JTI dan masa kedaluwarsa secara langsung.
   - Perekaman sesi login & register (`CreateSession`) dengan ekstraksi client IP (`CF-Connecting-IP`, `X-Forwarded-For`, `RemoteAddr`) dan `User-Agent`.
   - Menambahkan endpoint REST baru:
     - `GET /api/auth/sessions`: Menampilkan inventaris sesi aktif dengan penanda `is_current: true`.
     - `DELETE /api/auth/sessions/:id`: Mencabut sesi tertentu dari jarak jauh.
     - `POST /api/auth/sessions/revoke-others`: Mencabut seluruh sesi lain kecuali sesi saat ini.
   - Mengintegrasikan pencabutan sesi di `Logout` dan `ChangePassword`.
   - Background worker periodik (setiap 1 jam) di `main.go` untuk membersihkan sesi kedaluwarsa.
4. **Frontend UI Manajemen Sesi Aktif (`frontend/lib/types.ts`, `frontend/app/chat/ProfileModal.tsx`)**:
   - Menambahkan interface `AuthSession` di `types.ts`.
   - Menambahkan kartu interaktif **"🖥️ Sesi Login Aktif"** pada Tab Keamanan di modal profil.
   - Parsing User-Agent otomatis (label & icon Chrome di Windows, Safari di iOS, Firefox di Linux, dll).
   - Indikator badge *"🟢 Sesi Ini"* pada sesi aktif perangkat saat ini.
   - Tombol *"Cabut"* per-sesi dengan proteksi konfirmasi dan loading spinner.
   - Tombol *"🚪 Keluar dari Semua Perangkat Lain"* jika terdapat lebih dari satu sesi aktif.

### Test Evidence
- **Backend Unit & Integration Tests (`backend/internal/api/auth_session_test.go` [NEW])**: **PASS 100%** (5 skenario pengujian sesi aktif, penanda `is_current`, remote revoke, revoke all others, dan expired cleanup).
- **Full Backend Suite (`go test ./...`)**: **PASS 100%** across all packages.
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 TypeScript error, 0 lint error).

---

## 2026-09-22: Fix React Hook Order Violation on ProfileModal Open

### Problem Description
Saat pengguna mengklik tombol avatar profil di header obrolan, aplikasi frontend Next.js mengalami crash dengan pesan *"This page couldn't load. Reload to try again, or go back."*.

### Root Cause
Di [`frontend/app/chat/ProfileModal.tsx`](../frontend/app/chat/ProfileModal.tsx), terdapat guard kondisional awal `if (!isOpen || !user || typeof document === 'undefined') return null` di baris 109. Ketika fitur manajemen sesi aktif ditambahkan di Phase 1, hooks baru (`useCallback` untuk `fetchSessions` dan `useEffect` untuk listener event) diletakkan di bawah baris 109. Akibatnya, saat modal tertutup dieksekusi 13 hooks, namun saat dibuka dieksekusi 15 hooks, melanggar *Rules of Hooks* React (`Rendered more hooks than during the previous render`) dan memicu fatal Error Boundary Next.js.

### Implementation Details
- Menghapus guard conditional return prematur dari baris 109 di [`frontend/app/chat/ProfileModal.tsx`](../frontend/app/chat/ProfileModal.tsx).
- Memindahkan guard return `if (!isOpen || !user || typeof document === 'undefined') return null` ke posisi paling bawah komponen tepat sebelum pemanggilan `return createPortal(...)`.
- Memastikan `user?.is_verified` aman dari NPE (`null-safe`).
- Seluruh hooks kini selalu dieksekusi secara seragam dan tanpa syarat (*unconditionally*) di setiap render.

### Test Evidence
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 TypeScript error, 0 lint error).
- **Backend Test Suite (`go test ./...`)**: **PASS 100%**.

---

## 2026-09-22: Otomatisasi Pencabutan Sesi (Session Revocation) pada Transfer, Reset, dan Keluar

### Problem Description
1. Saat transfer perangkat berhasil (`ConsumeSession`), sesi perangkat lama di tabel `sessions` tidak ter-revoke dan frontend modal QR hanya menutup modal tanpa memanggil `logout()`.
2. Saat reset kunci publik (`ResetPublicKey`), sesi perangkat lain tidak ter-revoke dan WebSocket perangkat lain tidak ditendang.
3. Saat pengguna membatalkan konflik perangkat (`!isRotated`) di `DeviceConflictModal`, `await logout()` tidak dipanggil ke server sehingga sesi tetap menggantung.

### Implementation Details
1. **Backend Transfer Handler (`backend/internal/api/transfer_handler.go`, `backend/main.go`)**:
   - Menambahkan method `SetSessionStore(ss store.SessionStore)` pada `TransferHandler`.
   - Pada `ConsumeSession`, saat transfer sukses dikonsumsi perangkat baru, otomatis memanggil `sessionStore.RevokeAllOtherSessions(claims.UserID, claims.ID)`. Sesi perangkat lama langsung ditandai `is_revoked = TRUE` di tabel database `sessions`.
2. **Backend Auth Handler (`backend/internal/api/auth_handler.go`, `backend/main.go`)**:
   - Menambahkan method `SetHub(hub WebSocketHub)` pada `AuthHandler`.
   - Pada `ResetPublicKey`, saat kunci publik di-reset dengan verifikasi password:
     - Memutus koneksi WebSocket perangkat lama seketika dengan sinyal `SESSION_REPLACED` melalui `hub.KickClientByUserID()`.
     - Mencabut seluruh sesi perangkat lain di database via `sessionStore.RevokeAllOtherSessions(claims.UserID, claims.ID)`.
   - Pada `RevokeAllOtherSessions`, backend juga menendang koneksi WebSocket perangkat lain secara live.
   - Menyambungkan dependensi `sessionStore` dan `hub` di `backend/main.go`.
3. **Frontend Auto-Logout & Clean Navigation (`frontend/app/chat/DeviceTransferModal.tsx`, `frontend/app/chat/page.tsx`)**:
   - Di `DeviceTransferModal.tsx`, saat menerima sinyal transfer berhasil (`handleSessionReplaced`), status sukses ditampilkan selama 1,5 detik lalu mengeksekusi `await logout()` dan mengarahkan browser ke `/login?logout=1`.
   - Di `page.tsx`, memastikan `await logout()` selalu dipanggil pada `handleDeviceConflictLogout` baik untuk kasus rotasi maupun pembatalan login baru.
4. **Backend Automated Tests (`backend/internal/api/transfer_handler_test.go`, `backend/internal/api/auth_e2ee_test.go`)**:
   - `TestTransferHandler_SessionRevocationOnConsume`: Memvalidasi sesi lama otomatis dicabut saat transfer selesai.
   - `TestAuthHandler_ResetPublicKey_RevokesOtherSessionsAndKicksWebsocket`: Memvalidasi sesi lama dicabut dan WebSocket ditendang saat reset kunci.

### Test Evidence
- **Backend Unit & Integration Tests (`go test -v ./...`)**: **PASS 100%** across all packages.
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 TypeScript error, 0 lint error).

---

## 2026-09-22: Arsitektur Multi-Device Level 1 (Device Registry & Remote Logout)

### Problem Description
1. Database backend sebelumnya hanya menyimpan 1 string `active_device_id` di tabel `users`, tanpa riwayat perangkat yang pernah terhubung, metadata User-Agent/OS/browser, atau IP address.
2. Pengguna tidak memiliki visibilitas perangkat apa saja yang sedang aktif dan tidak bisa mengeluarkan perangkat lama/hilang dari jarak jauh (*remote logout*).
3. Pengiriman `device_id` di frontend belum diintegrasikan ke halaman login dan registrasi awal.

### Implementation Details
1. **Skema & Store Perangkat (`backend/internal/store/sql.go`, `backend/internal/store/device_store.go`)**:
   - DDL non-destruktif tabel `devices` (`id`, `user_id`, `name`, `platform`, `user_agent`, `ip_address`, `is_active`, `last_seen_at`, `created_at`) dan index `idx_devices_user_active`.
   - Interface `DeviceStore` dan implementasi `SQLDeviceStore` dengan dukungan upsert dan pembaruan timestamp `last_seen_at`.
2. **WebSocket Remote Kick (`backend/internal/ws/hub.go`, `backend/internal/ws/handler.go`, `backend/internal/api/transfer_handler.go`)**:
   - Method `KickClientByDeviceID(userID, deviceID, reason)` pada Hub untuk memutuskan koneksi perangkat tertentu secara seketika dengan kode Close `4001: DEVICE_KICKED`.
   - Injeksi `deviceStore` ke WebSocket handler untuk memperbarui `last_seen_at` otomatis saat upgrade HTTP ke WS berhasil.
3. **REST API Device Management (`backend/internal/api/device_handler.go`, `backend/internal/api/auth_handler.go`, `backend/main.go`)**:
   - `GET /api/auth/devices`: Mengembalikan daftar seluruh perangkat aktif milik pengguna.
   - `DELETE /api/auth/devices/:id`: Mengeluarkan perangkat dari jarak jauh (guard: tolak jika perangkat saat ini).
   - Injeksi pencatatan perangkat otomatis pada handler `Login` dan `Register`, lengkap dengan helper deteksi User-Agent ramah (`parseDeviceName`).
4. **Frontend UI & State (`frontend/app/chat/ProfileModal.tsx`, `frontend/lib/types.ts`, `frontend/lib/auth-context.tsx`, `frontend/app/login/page.tsx`, `frontend/app/register/page.tsx`)**:
   - Tab navigasi baru **"📱 Perangkat"** pada `ProfileModal.tsx` dengan daftar perangkat aktif, penanda *"Perangkat Ini"*, tombol *"Keluarkan"* per perangkat lain, dan tautan ke QR Device Transfer.
   - Sinkronisasi pembacaan `currentDeviceId` dengan fungsi kanonikal `getOrCreateDeviceId()` (`wuzz_device_id`).
   - Injeksi `device_id` pada form submit login & register.

### Test Evidence
- **Backend Unit & API Tests (`backend/internal/store/device_store_test.go`, `backend/internal/api/device_handler_test.go`)**: **PASS 100%**.
- **Backend Full Test Suite (`go test -v -count=1 ./...`)**: **PASS 100%**.
- **Frontend IndexedDB & Continuity Cache Tests (`npm run test:cache`)**: **PASS 100% (9/9)**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors)**.

---

## 2026-09-22: Arsitektur Multi-Device Level 2 (Multi-Session HP + Laptop Bersamaan)

### Problem Description
1. Sebelumnya in-memory Hub hanya mengizinkan 1 koneksi WebSocket per user (`clients map[string]*Client` dengan key `userID`), sehingga ketika user login di Laptop lalu membuka HP, koneksi Laptop langsung tertimpa dan terputus (*single active device limitation*).
2. Pesan yang dikirim dari satu perangkat (misal Laptop) tidak diforward kembali ke perangkat lain milik user yang sama (HP), menyebabkan linimasa pesan antar perangkat tidak sinkron secara real-time.
3. Saat perangkat dikeluarkan dari jarak jauh (*remote logout*), private key E2EE lokal di browser perangkat yang dikeluarkan belum dimusnahkan secara otomatis dari `IndexedDB`.

### Implementation Details
1. **Multi-Device Hub Architecture (`backend/internal/ws/hub.go`)**:
   - Menambahkan konstanta `DefaultMaxActiveDevicesPerUser = 2` dan method konfigurasi dinamis `SetMaxActiveDevices(limit int)`.
   - Mengubah struktur pemetaan koneksi menjadi `clients map[string]*Client` (key: `sessionKey`) dan `userClients map[string]map[string]*Client` (key: `userID -> deviceID -> *Client`).
   - Penegakan **FIFO Session Eviction**: Ketika user yang sudah memiliki 2 perangkat aktif menghubungkan perangkat ke-3, perangkat yang paling awal aktif (`JoinedAt` tertua) otomatis menerima Close Code `4001` dengan pesan `SESSION_REPLACED: Akun Anda dibuka dari perangkat lain.`.
   - **Broadcast Fanout & Self-Sync**: `broadcastLocal()` mengirim pesan ke seluruh perangkat aktif setiap anggota room. Untuk pengirim pesan (`mID == senderUserID`), pesan tetap diteruskan ke perangkat pengirim yang lain sehingga linimasa chat HP & Laptop seketika sinkron.
2. **WebSocket Client & Handler Routing (`backend/internal/ws/client.go`, `backend/internal/ws/handler.go`)**:
   - Menambahkan field `SessionKey` dan helper `getSenderKey()` pada struct `Client`.
   - Seluruh pemanggilan `BroadcastRoom` menggunakan `c.getSenderKey()` agar socket pengirim asal tidak menerima echo pesannya sendiri, namun perangkat lain milik pengirim tetap menerima pesan.
   - Relaksasi gatekeeper: memvalidasi status keaktifan perangkat di `deviceStore` (menolak dengan status 403 jika `is_active = false`).
3. **Frontend Terminal Kick & Keypair Cleanup (`frontend/lib/ws-client.ts`, `frontend/app/chat/page.tsx`)**:
   - `ws-client.ts`: Penanganan Close Code 4001 (`SESSION_REPLACED` & `DEVICE_KICKED`) menghentikan loop reconnect otomatis secara terminal (`destroyed = true`).
   - `page.tsx`: Memanggil `clearLocalKeyPair(user.id)` saat sinyal `DEVICE_KICKED` diterima untuk menghapus private key lokal dari `IndexedDB` (`wuzz_crypto_db`) dan `CacheStorage`.
4. **Automated Testing (`backend/internal/ws/hub_multisession_test.go`, `frontend/test-multi-device-frontend.mjs`)**:
   - Backend unit tests untuk kuota 2 perangkat, FIFO eviction perangkat ke-3, broadcast fanout, remote kick per-device, dan configurable limit (`PASS 100%`).
   - Frontend integration tests untuk pemusnahan kunci lokal saat kick, penanganan terminal code 4001, dan deteksi pesan keluar self-sync (`PASS 100%`).

### Test Evidence
- **Backend Multi-Session Tests (`go test -v -run TestHub_MultiSession ./internal/ws/...`)**: **PASS 100%**.
- **Backend Full Test Suite (`go test ./...`)**: **PASS 100%** (seluruh paket lulus tanpa regresi).
- **Frontend Multi-Device Test (`npm run test:multi-device`)**: **PASS 100% (4/4 skenario)**.
- **Frontend Cache Continuity Test (`npm run test:cache`)**: **PASS 100% (9/9 skenario)**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 error TypeScript/lint)**.

---

## 2026-09-23: Phase 5 — Multi-Device E2EE Continuity (Shared Master Key Pattern)

### Problem Description
1. Setelah Phase 2 mengizinkan 2 koneksi WebSocket paralel, login perangkat kedua (Laptop) tetap memicu `DeviceConflictModal` yang mengunci layar karena `UpdatePublicKeyWithDevice` di `user_store.go` menolak update kunci dengan HTTP 409 `ErrKeyConflict`.
2. Handler `ConsumeSession` di `transfer_handler.go` secara otomatis memanggil `KickClientByUserID` dan `RevokeAllOtherSessions` yang menendang perangkat lama (HP) saat QR transfer berhasil.
3. Alur transfer di frontend mengasumsikan pemindahan kunci 1 arah dengan melakukan logout perangkat lama.

### Implementation Details
1. **Backend Key-Matching Store (`backend/internal/store/user_store.go`)**:
   - Menambahkan relaksasi key-matching pada `UpdatePublicKeyWithDevice`. Jika kunci publik yang dikirim oleh perangkat ke-2 identik dengan yang tersimpan di server (`strings.TrimSpace(pubKey) == trimmedKey`), kembalikan `(keyVer, nil)` (200 OK) tanpa menimpa `active_device_id`.
2. **Transfer Handler Non-Destructive Continuity (`backend/internal/api/transfer_handler.go`)**:
   - Menghapus pemanggilan `KickClientByUserID` dan `RevokeAllOtherSessions` saat transfer dikonsumsi. Kedua perangkat tetap aktif berdampingan.
3. **Frontend Synchronized Flow (`frontend/app/chat/DeviceTransferModal.tsx`, `frontend/package.json`)**:
   - Memperbarui teks pada modal transfer agar mencerminkan sinkronisasi multi-device.
   - Menambahkan script verifikasi frontend `test:phase5` (`test-phase5-key-transfer.mjs`).
4. **Automated Testing**:
   - Backend unit tests (`backend/internal/store/user_store_multidevice_test.go`): Key-matching, reconnect, 409 conflict.
   - Backend integration tests (`backend/internal/api/multidevice_e2ee_test.go`): HTTP 200 OK identik, expired 410, wrong user 403, replay 410, payload 400, unauthorized 401.
   - Backend transfer test update (`backend/internal/api/transfer_handler_test.go`): Memastikan `kickCalled == false` dan sesi tetap aktif.
   - Frontend tests: `npm run test:phase5` (3/3), `npm run test:multi-device` (4/4), `npm run test:cache` (9/9), dan `npm run build`.

### Test Evidence
- **Backend Unit & API Tests (`go test -v ./internal/store ./internal/api`)**: **PASS 100%**.
- **Backend Full Test Suite (`go test ./...`)**: **PASS 100%**.
- **Frontend Phase 5 Test (`npm run test:phase5`)**: **PASS 100% (3/3)**.
- **Frontend Multi-Device Test (`npm run test:multi-device`)**: **PASS 100% (4/4)**.
- **Frontend Cache Continuity Test (`npm run test:cache`)**: **PASS 100% (9/9)**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors)**.

---

## 2026-09-23: Phase 3 — Credential Separation (Multi-Credential Architecture)

### Problem Description
1. Kredensial password (`password_hash`) disimpan bercampur di tabel `users`.
2. Hal ini menyulitkan penambahan metode login baru di masa depan (Passkey / WebAuthn, OAuth/SSO, atau OTP) tanpa menambah kolom kustom di tabel `users`.
3. Diperlukan tabel terpisah `user_credentials` dan pola transisi Dual-Read/Dual-Write agar transisi berjalan mulus tanpa downtime (zero-downtime & non-destructive).

### Implementation Details
1. **Auto-Migration DDL (`backend/internal/store/sql.go`)**:
   - Menambahkan DDL tabel `user_credentials` (`id`, `user_id`, `type`, `identifier`, `secret_data`, `name`, `created_at`, `updated_at`).
   - Menambahkan indeks `idx_credentials_user(user_id, type)` dan `idx_credentials_ident(identifier)`.
   - Menjaga kolom `users.password_hash` tetap utuh untuk non-destructive compatibility.
2. **Credential Store (`backend/internal/store/credential_store.go`)**:
   - Model `UserCredential` dan interface `CredentialStore`.
   - Implementasi `SQLCredentialStore` dengan query SQL adaptif untuk Postgres dan SQLite.
   - Mengikuti DEC-003: `GetPasswordCredential` mengembalikan `(nil, nil)` jika tidak ditemukan (bukan error).
3. **Dual-Read & Dual-Write (`backend/internal/store/user_store.go`)**:
   - Menambahkan dependency `credentialStore CredentialStore` pada `SQLUserStore` dan method `SetCredentialStore`.
   - `Register`: Menyimpan akun ke tabel `users` dan dual-write ke `user_credentials`.
   - `Authenticate`: Menerapkan strategi Dual-Read: mencoba verifikasi via `user_credentials` terlebih dahulu; jika belum ada, fallback ke `users.password_hash` dan otomatis melakukan auto-backfill ke `user_credentials`.
   - `ChangePassword`: Melakukan update password ke `users` dan `user_credentials`.
4. **Credential API Handler (`backend/internal/api/credential_handler.go`)**:
   - Handler `ListCredentials` untuk endpoint `GET /api/auth/credentials` yang mengembalikan daftar metode login user terautentikasi tanpa membocorkan `secret_data`.
5. **Main Wire-Up (`backend/main.go`)**:
   - Inisialisasi `store.NewSQLCredentialStore`, penyuntikan ke `SQLUserStore`, dan registrasi route `GET /api/auth/credentials` dengan middleware `auth.RequireJWT()`.
6. **Automated Unit Testing (`backend/internal/store/credential_store_test.go`)**:
   - 4 skenario test: Create & Get, Not Found (nil return), Update Password, dan List Credentials (secret sanitization).

### Test Evidence
- **Backend Credential Unit Tests (`go test -v -run TestCredentialStore ./internal/store/...`)**: **PASS 100% (4/4 skenario)**.
- **Backend Store Package Tests (`go test ./internal/store/...`)**: **PASS 100%**.
- **Backend API Package Tests (`go test ./internal/api/...`)**: **PASS 100%**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors)**.

---

## 2026-09-23: Login Device Limit Guard & Interactive Device Eviction Modal

### Problem Description
1. Pengguna dapat login di perangkat ke-3 tanpa ada peringatan awal di form login, namun saat masuk ke `/chat`, perangkat ke-3 tidak dapat beroperasi secara normal akibat terbentur proteksi kunci E2EE (`KEY_ALREADY_REGISTERED` / `DeviceConflictModal`) dan batas koneksi WebSocket Hub (`DefaultMaxActiveDevicesPerUser = 2`).
2. Ketiadaan validasi dini di endpoint `POST /api/auth/login` menimbulkan ambiguitas bagi pengguna.

### Implementation Details
1. **Backend Device Limit Gate (`backend/internal/api/auth_handler.go`)**:
   - Memperluas `LoginRequest` dengan parameter `confirm_override` (bool) dan `kick_device_id` (string).
   - Menambahkan pengecekan kuota perangkat aktif (`GetUserDevices`).
   - Jika kuota 2 perangkat terpenuhi dan perangkat yang mencoba login adalah perangkat baru ke-3:
     - Jika `confirm_override == false`: Mengembalikan HTTP 409 Conflict dengan kode `DEVICE_LIMIT_REACHED` dan payload daftar perangkat aktif (`active_devices`).
     - Jika `confirm_override == true`: Menonaktifkan perangkat yang dipilih (`DeactivateDevice`), mencabut sesi perangkat terkait (`RevokeDeviceSessions`), dan memutuskan koneksi WebSocket secara real-time (`KickClientByDeviceID`).
2. **Session Store Device Revocation (`backend/internal/store/session_store.go`)**:
   - Menambahkan method `RevokeDeviceSessions(deviceID, userID string) error` untuk mencabut seluruh sesi JWT yang terikat pada perangkat yang dikeluarkan.
3. **Backend Unit Testing (`backend/internal/api/auth_handler_device_limit_test.go`)**:
   - Menambahkan skenario test komprehensif: registrasi, login device ke-2, re-login device ke-1 (tanpa error), penolakan device ke-3 (409 Conflict), dan pergantian perangkat berhasil via `confirm_override`.
4. **Frontend Device Limit Modal (`frontend/app/login/DeviceLimitModal.tsx`)**:
   - Komponen modal interaktif menggunakan token primitives `DESIGN.md` (`.modal-overlay`, `.modal-card-unified`, `.modal-header-unified`, dst).
   - Menampilkan daftar perangkat aktif dengan ikon platform, nama OS/peramban, waktu aktif terakhir, dan penanda "Paling Lama".
   - Mengintegrasikan `useModalBackHandler` untuk penanganan tombol Back di browser mobile.
5. **Frontend Login Integration (`frontend/app/login/page.tsx`, `frontend/lib/api.ts`)**:
   - Memperbarui `apiRequest` agar menyertakan data respons pada kondisi non-OK (`!res.ok`).
   - Menangkap error `DEVICE_LIMIT_REACHED` di halaman login dan membuka modal pemilihan perangkat.
   - Mengirim ulang login dengan `confirm_override: true` dan `kick_device_id`.

### Test Evidence
- **Backend Unit Tests (`go test -v ./internal/api/ -run TestAuthHandler_DeviceLimitFlow`)**: **PASS 100%**.
- **Backend Full Test Suite (`go test -v ./...`)**: **PASS 100%**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors)**.

---

## 2026-09-23: Modular Monolith Refactoring (Fase 1: Pemisahan GroupStore dari SQLUserStore)

### Problem Description
1. Implementasi `store.GroupStore` (22 method untuk operasi grup & forum) sebelumnya digabungkan di dalam `SQLUserStore` pada `backend/internal/store/group_store.go`.
2. Hal ini mencampurkan batasan domain antara Identity/Auth (pengguna, sesi, kunci, profil) dengan Group Domain (grup, subgrup/forum, join request, peran keanggotaan).
3. Untuk evolusi jangka panjang WuzzChat sebagai messaging engine yang reusable (Modular Monolith), domain boundaries perlu dipisahkan secara bersih tanpa merusak database schema dan tanpa mengubah behavior aplikasi.

### Implementation Details
1. **Dedicated SQL Group Store (`backend/internal/store/sql_group_store.go`)**:
   - Membuat struct `SQLGroupStore` mandiri dengan konstruktor `NewSQLGroupStore(db *sql.DB, driverName string) *SQLGroupStore`.
   - Memindahkan seluruh 22 method publik `GroupStore` dan helper internal (`touchConversation`, `groupGroupID`) ke `SQLGroupStore`.
   - Menggunakan pool koneksi `*sql.DB` bersama dari `SQLMessageStore` sehingga tidak menimbulkan koneksi database tambahan.
2. **Interface & Entity Extraction (`backend/internal/store/group_store.go`)**:
   - Membersihkan seluruh implementasi konkret method pada `SQLUserStore`.
   - File `group_store.go` kini murni berfungsi sebagai kontrak interface `GroupStore`, types, dan error sentinels.
3. **Application Entrypoint Wiring (`backend/main.go`)**:
   - Memperbarui inisialisasi `groupStore` agar menggunakan `store.NewSQLGroupStore(sqlStore.DB(), sqlStore.DriverName())` secara terpisah dari `sqlUserStore`.
4. **Dependency Inversion & Test Suites Alignment**:
   - Memperbarui test suite (`internal/worker`, `internal/ws`, `internal/api`, `internal/ai`, `internal/store`) agar mengonsumsi `SQLGroupStore` untuk operasi grup/forum dan `SQLUserStore` untuk operasi akun/pengguna.

### Test Evidence
- **Backend Full Test Suite (`go test -count=1 ./...`)**: **PASS 100% (Semua 9 package lulus tanpa cache)**.
- **Backend Compilation (`go build ./...`)**: **PASS 100% (0 errors)**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors)**.

---

## 2026-09-23: Bug Fix: Multi-Device Remote Logout & WebSocket Reconnect Resilience

### Problem Description
1. Saat user berada di perangkat aktif (Device 1) dan mengeluarkan perangkat lain (Device 2) via menu Profil ➔ Tab Perangkat (`DELETE /api/auth/devices/{id}`), Device 2 berhasil dikeluarkan.
2. Namun, Device 1 mengalami kegagalan koneksi: indikator koneksi di bar atas menjadi kuning (`reconnecting`/`connecting`) berulang kali hingga timeout dan tidak dapat terhubung lagi ke WebSocket.
3. Root cause:
   - Endpoint `RemoveDevice` hanya menonaktifkan Device 2 di tabel `devices` tanpa memperbarui kolom `users.active_device_id`.
   - Di WebSocket handshake (`internal/ws/handler.go`), jika Device 1 belum tercatat di tabel `devices` (misal login lama sebelum migrasi), query `GetUserDevices` menghasilkan 0 perangkat aktif karena Device 2 sudah dinonaktifkan.
   - Sistem jatuh ke fallback *single-device* dan membandingkan ID Device 1 dengan `users.active_device_id` yang masih berisi ID Device 2, menyebabkan penolakan HTTP 403 Forbidden berulang kali.

### Implementation Details
1. **DeviceStore & UserStore Extension (`backend/internal/store/`)**:
   - Menambahkan method `GetDeviceByID(deviceID string) (*Device, error)` di `DeviceStore` dan `SQLDeviceStore` untuk membaca status perangkat tanpa terhalang filter `is_active`.
   - Menambahkan method `SetActiveDevice(userID, deviceID string) error` di `UserStore` dan `SQLUserStore` untuk mengalihkan otoritas perangkat aktif.
2. **Device Handler Resilience (`backend/internal/api/device_handler.go`)**:
   - Menyuntikkan `UserStore` ke `DeviceHandler`.
   - Di `RemoveDevice`: jika perangkat yang dikeluarkan merupakan `active_device_id`, sistem otomatis mengalihkan otoritas `active_device_id` ke perangkat pemanggil (`currentDeviceID`).
   - Memastikan perangkat pemanggil terdaftar aktif di `deviceStore`.
   - Mencabut seluruh sesi token JWT perangkat yang dikeluarkan (`RevokeDeviceSessions`).
3. **WebSocket Handshake Gatekeeper Update (`backend/internal/ws/handler.go`)**:
   - Memanfaatkan `GetDeviceByID` untuk mengecek apakah perangkat yang terhubung berstatus nonaktif (`is_active == false` ➔ tolak HTTP 403 `DEVICE_DEACTIVATED`).
   - Otomatis mendaftarkan (*auto-register*) perangkat sah dengan token JWT valid jika belum ada di tabel `devices`.
   - Otomatis menyinkronkan `active_device_id` ke perangkat yang sedang terhubung jika `active_device_id` lama kosong atau menunjuk ke perangkat yang sudah nonaktif.
   - Membatasi fallback single-device hanya jika `deviceStore` bernilai `nil`.
4. **Integration Test Suite (`backend/internal/api/multi_device_lifecycle_test.go`)**:
   - Menambahkan pengujian integrasi lifecycle lengkap: login Device 1, link Device 2 via QR, remote logout Device 2 dari Device 1, verifikasi WebSocket reconnect Device 1 sukses (101 Switching Protocols / Indikator Hijau), penolakan Device 2 (403 Forbidden), dan sinkronisasi `active_device_id`.

5. **Atomic UPSERT on Conflict & Cross-User Device Rebinding (`backend/internal/store/device_store.go`, `backend/internal/ws/handler.go`)**:
   - Memperbaiki `RegisterOrUpdateDevice` agar menggunakan query atomic `INSERT ... ON CONFLICT (id) DO UPDATE SET user_id=EXCLUDED.user_id, is_active=TRUE...` di PostgreSQL dan SQLite. Ini mencegah error `pq: duplicate key value violates unique constraint "devices_pkey" (23505)` ketika satu browser/device ID digunakan bergantian oleh akun yang berbeda.
   - Memperbaiki WebSocket handshake: jika perangkat sebelumnya tercatat di bawah user lain, sistem otomatis melakukan rebind kepemilikan perangkat ke akun yang sedang login dan mengaktifkannya, alih-alih menolak koneksi secara keliru.

### Test Evidence
- **Backend Lifecycle Test (`go test -v ./internal/api -run TestMultiDevice_CompleteUserFlow`)**: **PASS 100%**.
- **Backend Device Rebind Test (`go test -v ./internal/store -run TestSQLDeviceStore_SQLite`)**: **PASS 100%**.
- **Backend Full Test Suite (`go test -count=1 ./...`)**: **PASS 100% (Semua package lulus)**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors)**.

---

## 2026-09-23: Roadmap v2.0 Harmonization & Context Primer (PROMPT.md) Synchronization

### Description
1. Melakukan harmonisasi master roadmap tanpa membuang artefak historis maupun rencana fitur masa depan, bertransformasi menjadi **Dual-Track Evolving Architecture v2.0**:
   - **Track A (Product Features & Platform Parity)**: Mempertahankan kontinuitas fitur Fase 1–8, Fase 10 (Group Memory AI), Fase 11 (Multi-Device Sessions & Continuity), serta rencana Fase 9 (Avatar & Monetisasi) dan Mobile Native.
   - **Track B (Modular Monolith & DDD Engine)**: Mengintegrasikan transisi arsitektur backend Go menjadi Reusable Messaging Engine (Fase 1 GroupStore Decoupling [Done], Fase 2 Auth Application Service [Next]).
2. Menyinkronkan [PROMPT.md](../PROMPT.md) sebagai Single Source of Truth context primer AI:
   - Menambahkan rujukan dokumen `docs/MODULAR_MONOLITH_DDD.md`, `docs/ARCHITECTURE_AUDIT.md`, dan `docs/GROUP_MEMORY_AI_SPEC.md` (ketiganya dihapus 27 Sep 2026, `b2f53ec`; penggantinya di [`context/`](context/README.md) dan [`domains/`](domains/README.md)).
   - Memperbarui tabel tech stack dan daftar kemajuan terkini (Fase 9, 10, 11, serta Track Modular Monolith).

### Test Evidence
- **Backend Full Test Suite (`go test ./...`)**: **PASS 100%**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors)**.

---

## 2026-09-23: Multi-Node WebSocket Cluster Session Kick via Redis Pub/Sub (Post-Milestone 8)

### Problem Description
1. Pada konfigurasi multi-instance Fly.io (misal Instance A di Singapura dan Instance B di Tokyo), koneksi WebSocket klien terikat pada mesin fisik tempat socket di-upgrade.
2. Jika pengguna login dari perangkat baru atau mereset kunci keamanan di Instance A, pemanggilan `KickClientByUserID` atau `KickClientByDeviceID` sebelumnya hanya menendang koneksi yang terhubung secara fisik di Instance A (`h.userClients[userID]`).
3. Jika perangkat lama pengguna terhubung ke Instance B, koneksi tersebut tidak terputus dan tetap aktif, menyebabkan desinkronisasi sesi dan celah pergantian perangkat (*ghost active session*).

### Implementation Details
1. **ClusterEvent Struct Extension (`backend/internal/ws/hub.go`)**:
   - Menambahkan field `EventType string` (`"session_kick"`, `"device_kick"`), `ExceptDeviceID string`, dan `KickReason string` dengan tag `omitempty` untuk kompatibilitas penuh dengan event cluster yang sudah ada.
2. **Cluster Subscriber Dispatcher (`backend/internal/ws/hub.go`)**:
   - Mengganti handler `SetBroker` dengan `switch event.EventType`:
     - `"session_kick"`: Memanggil `h.kickClientByUserIDLocal(event.TargetUserID, event.ExceptDeviceID, event.KickReason)`.
     - `"device_kick"`: Memanggil `h.kickClientByDeviceIDLocal(event.TargetUserID, event.SenderID, event.KickReason)`.
     - `default`: Memproses broadcast room / direct message seperti sebelumnya.
3. **Local Disconnect vs Cluster Broadcast Separation (`backend/internal/ws/hub.go`)**:
   - Memisahkan eksekusi lokal ke `kickClientByUserIDLocal` dan `kickClientByDeviceIDLocal`.
   - `KickClientByUserID` dan `KickClientByDeviceID` mengeksekusi penutupan soket lokal dan mem-publish `ClusterEvent` ke Redis channel `wuzz:cluster:events`.
   - Pemisahan ini mencegah *re-publishing loop* antar node cluster sekaligus memastikan node pengirim tetap mem-broadcast event ke Redis walaupun target tidak memiliki koneksi lokal di node tersebut.
4. **Unit Test Suite Komprehensif (`backend/internal/ws/hub_cross_instance_kick_test.go`)**:
   - `TestHub_CrossInstanceSessionKick`: Menguji 2 Hub (Node A dan Node B) dengan broker bersama. Node A memanggil `KickClientByUserID`, memastikan perangkat di Node B terputus dan perangkat pengecualian di Node A tetap aman.
   - `TestHub_CrossInstanceDeviceKick`: Node A dengan 0 koneksi lokal untuk user berhasil menendang perangkat spesifik di Node B via Redis Pub/Sub.
   - `TestHub_AntiEchoLoop_SessionKick`: Memastikan node pemanggil tidak menerima duplikasi kick akibat echo loop dari Redis.

### Test Evidence
- **Cross-Instance Kick Tests (`go test -v -run "TestHub_Cross|TestHub_AntiEchoLoop" ./internal/ws/...`)**: **PASS 100% (3/3 tests)**.
- **Backend Full Test Suite (`go test ./...`)**: **PASS 100% (Semua paket internal)**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors)**.

---

## 2026-09-23: Track B Modular Monolith — Tahap 1 (Shared Package) & Tahap 2 (Auth Application Service)

### Problem Description
1. Backend Go sebelumnya memiliki arsitektur 1-layer flat di mana utilitas cross-cutting (CORS, Rate Limiting, Validasi) bercampur di dalam `internal/auth/`, menimbulkan potensi circular dependency saat domain-domain baru ditambahkan.
2. Handler HTTP `api/auth_handler.go` berukuran masif (860+ baris) memuat business logic (registrasi, login, kuota multi-device, revocations, session kicks) bercampur dengan HTTP transport layer, sehingga sulit diuji tanpa transport HTTP.

### Implementation Details
1. **Tahap 1: Shared Package Refactoring (`backend/internal/shared/`)**:
   - Memindahkan utilitas umum ke package mandiri:
     - `internal/shared/cors`: Validator asal domain (CORS) & HTTP middleware.
     - `internal/shared/ratelimit`: IP Rate Limiter & Dual-Tier Limiter (IP + Username anti-brute force dengan preservasi body stream).
     - `internal/shared/validator`: Validasi format akun, username, password, dan filter kata terlarang.
     - `internal/shared/errors`: Kontrak domain errors terpadu.
   - Mengalihkan seluruh consumer import di `main.go`, `ws/handler.go`, dan `api/auth_handler.go` ke package `shared/`.
   - Menghapus file usang di `internal/auth/` (`cors.go`, `ratelimit.go`, `validator.go`, dan unit test terkait).
2. **Tahap 2: Auth Application Service (`backend/internal/authz/`)**:
   - **Domain Entities & Repository Contract (`internal/authz/entity.go`, `internal/authz/repository.go`)**:
     - Menetapkan kontrak `AuthRepository` untuk abstraksi penyimpanan data identitas, kredensial, sesi, perangkat, token revocation, dan transfer kunci.
   - **Application Service (`internal/authz/service.go`)**:
     - Mengorkestrasi use case: `Register`, `Login` (dengan aturan multi-device max 2 perangkat), `Logout`, `GetActiveSessions`, `RevokeSession`, `RevokeAllOtherSessions`, `ChangePassword`, dan `CreateTransferToken` / `ConsumeTransferToken`.
     - Menggunakan interface `SessionKicker` untuk memutus circular dependency antara `authz` dan `ws.Hub`.
   - **Infrastructure Adapter (`internal/authz/infra/sql_repository.go`)**:
     - Menerapkan Strangler Fig Pattern: adapter tipis yang mendelegasikan pemanggilan ke store yang sudah ada (`UserStore`, `SessionStore`, `DeviceStore`, `TokenStore`, `TransferStore`) tanpa mengubah store sama sekali.
   - **Unit Test Suite (`internal/authz/service_test.go`)**:
     - Menguji use case pendaftaran, validasi duplikat, login sukses/gagal, kuota multi-device 2 perangkat, eviksi perangkat ke-3 via override, pencabutan sesi, dan ganti password.
3. **Transport Layer & Main Wiring (`backend/internal/api/auth_handler.go`, `backend/main.go`)**:
   - Menambahkan dukungan injeksi `AuthService` ke `AuthHandler` via `NewAuthHandlerWithService` dan `SetAuthService`.
   - Handler bertransformasi menjadi *thin transport layer*: parse HTTP request ➔ panggil `AuthService` ➔ kembalikan respons JSON.
   - Menginjeksi `SQLAuthRepository` dan `AuthService` di `main.go`.

### Test Evidence
- **Domain & Service Unit Tests (`go test -v ./internal/authz/...`)**: **PASS 100% (3/3 test suite)**.
- **Shared Packages Tests (`go test -v ./internal/shared/...`)**: **PASS 100% (cors, ratelimit, validator)**.
- **API & Multi-Device End-to-End Tests (`go test -v -run "TestAuth|TestMultiDevice|TestDevice|TestTransfer" ./internal/api/...`)**: **PASS 100%**.
- **Backend Full Test Suite (`go test -v ./...`)**: **PASS 100% (Semua paket internal)**.
- **Frontend Payload Simulation (Live HTTP against Backend Go port 8080)**: **PASS 100% (8/8 skenario frontend)**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors)**.

---

## 2026-09-24: Track B Modular Monolith — Tahap 3 (Messaging Application Service & Hub Decoupling)

### Problem Description
1. Handler pesan HTTP `api/chat_handler.go` berukuran masif (900+ baris) memuat business logic (edit window 15 menit, kuota forward 5 percakapan, batas 3 sematan pin, validasi kepemilikan dan hak akses pesan) yang bercampur aduk dengan layer transport HTTP.
2. WebSocket Hub (`ws/hub.go`) dan Client (`ws/client.go`) memiliki dependensi erat ke database melalui injeksi langsung `store.UserStore`, yang menyulitkan pengujian terisolasi dan perancangan clustering.

### Implementation Details
1. **Domain Messaging (`backend/internal/messaging/`)**:
   - `entity.go`: Mendefinisikan model domain (`Message`, `PinnedMessage`, `Conversation`) dan input DTOs (`EditMessageInput`, `DeleteMessageInput`, `ForwardMessageInput`, `PinMessageInput`, `UnpinMessageInput`, `UpdateReceiptInput`).
   - `repository.go`: Kontrak interface murni `MessageRepository`, `ConversationRepository`, dan `UserLookupRepository`.
   - `infra/sql_repository.go`: Adapter Strangler Fig Pattern yang membungkus `store.MessageStore` & `store.UserStore` tanpa menyentuh struktur tabel SQL atau migrasi database baru.
2. **Application Service (`backend/internal/messaging/service.go`)**:
   - Mengorkestrasi use cases pesan: `EditMessage` (dengan broadcast real-time), `DeleteMessage` (delete for me vs everyone), `ForwardMessage` (validasi kuota 1-5 target room), `PinMessage` / `UnpinMessage` (kuota 3 pin per room), `GetPinnedMessages`, `UpdateReceipt` (delivered / read), `SearchMessages`, `GetConversations`, `StartDirectChat`, dan `ClearConversation`.
   - Menggunakan interface `MessageBroadcaster` untuk menjaga decoupling dari implementasi `ws.Hub`.
3. **WebSocket Hub Decoupling (`backend/internal/ws/hub.go`, `backend/internal/ws/client.go`)**:
   - Memperkenalkan interface otorisasi minimal `RoomAuthorizationChecker` (`GetConversationMemberUsernames`, `IsUserInConversation`, `IsConversationExpired`).
   - Menggantikan field `h.userStore` dengan `h.roomAuth RoomAuthorizationChecker`.
   - Menyediakan method `SetRoomAuth` dan mempertahankan `SetUserStore` sebagai backward-compatible bridge.
4. **Transport Layer & Main Wiring (`backend/internal/api/chat_handler.go`, `backend/main.go`)**:
   - Menjadikan `ChatHandler` sebagai *thin transport layer* yang mendelegasikan use cases ke `MessageService`.
   - Tetap mempertahankan fallback alur lama jika `service == nil` demi transisi bertahap yang aman.
   - Menghubungkan `SQLMessagingRepository` dan `MessageService` di `backend/main.go`.

### Test Evidence
- **Domain & Service Unit Tests (`go test -v ./internal/messaging/...`)**: **PASS 100% (5/5 unit test suites)**.
- **WebSocket & Hub Tests (`go test -v ./internal/ws/...`)**: **PASS 100% (Semua skenario cluster, mentions, rate limits, push)**.
- **API Handler Tests (`go test -v ./internal/api/...`)**: **PASS 100%**.
- **Backend Full Test Suite (`go test -v ./...`)**: **PASS 100% (Seluruh paket backend Go)**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors)**.

---

## 2026-09-24: Track B Modular Monolith — Tahap 4 (Group & Forum Application Service & Domain Refactor)

### Problem Description
1. Handler grup `api/group_handler.go` berukuran masif (948 baris) mencampuradukkan parsing HTTP, validasi hak akses role (`creator`, `admin`, `member`), mutasi database `store.GroupStore`, dan pemicu broadcast WebSocket `ws.Hub` serta Web Push `push.Service`.
2. Domain grup menggabungkan dua konsep dengan karakteristik berbeda: Grup Persisten dan Forum/Subgrup *ephemeral* bertempo waktu (TTL lifecycle) yang terintegrasi dengan ekstraksi memori AI.
3. Background worker auto-expire (`SubGroupTTLWorker`) masih berada di package umum `internal/worker/`.

### Implementation Details
1. **Domain Group & Contracts (`backend/internal/group/`)**:
   - `entity.go`: Mendefinisikan konstanta role (`RoleCreator`, `RoleAdmin`, `RoleMember`), alias entitas domain (`GroupDetails`, `GroupMemberItem`, `SubGroupItem`, `JoinRequestItem`, `ExpiredSubGroupItem`), sentinel error domain (`ErrCannotKickCreator`, `ErrParentMemberOnly`, dll.), dan use case input DTOs.
   - `repository.go`: Kontrak interface murni `GroupRepository` dan `UserLookupRepository`.
   - `infra/sql_repository.go`: Strangler Fig Adapter yang mengimplementasikan `GroupRepository` dan `UserLookupRepository` membungkus `store.GroupStore` dan `store.UserStore` (zero schema changes).
2. **Application Services (`backend/internal/group/service.go`)**:
   - `GroupBroadcaster` (WebSocket), `GroupNotifier` (Web Push), dan `MemoryJobCreator` (AI Memory Engine) sebagai interface komunikasi decoupled.
   - `GroupService`: Mengorkestrasi use cases grup persisten (`CreateGroup`, `GetGroupDetails`, `GetGroupMembers`, `JoinPublicGroup`, `AddGroupMembers`, `RemoveGroupMember`, `UpdateMemberRole`, `UpdateGroupInfo`, `SearchPublicGroups`).
   - `ForumService`: Mengorkestrasi use cases forum/subgrup *ephemeral* (`CreateSubGroup`, `GetActiveSubGroups`, `JoinSubGroup`, `RequestToJoinSubGroup`, `GetPendingJoinRequests`, `RespondJoinRequest`, `InstantExpireSubGroup`, `ExpireSubGroupsBatchDetailed`).
3. **Domain Background Worker (`backend/internal/group/worker/ttl_worker.go`)**:
   - Migrasi `SubGroupTTLWorker` ke domain `group/worker` dengan dependensi `GroupRepository` dan `MemoryJobCreator`.
4. **Thin Transport Handler & Main Wiring (`backend/internal/api/group_handler.go`, `backend/main.go`)**:
   - `GroupHandler` disederhanakan murni menjadi *thin transport layer* yang mendelegasikan use cases ke `GroupService` dan `ForumService`.
   - Menyediakan `NewGroupHandlerWithServices` dan tetap mempertahankan backward-compatible constructor `NewGroupHandler`.
   - Wiring dependency injection di `backend/main.go`.

### Test Evidence
- **Domain & Service Unit Tests (`go test -v ./internal/group/...`)**: **PASS 100% (7/7 test suites)**.
- **API Handler Integration Tests (`go test -v ./internal/api -run "TestGroupHandler|TestMemoryHandler"`)**: **PASS 100% (semua subtests)**.
- **Backend Full Test Suite (`go test ./...`)**: **PASS 100% (seluruh paket internal backend)**.
- **Real Frontend Client Simulation (`frontend/test-group-simulation.mjs`)**: **PASS 100% (9/9 skenario lifecycle grup, WebSocket live system events diterima lengkap)**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors, 8/8 routes prerendered)**.

---

## 2026-09-24: Track B Modular Monolith — Tahap 5 (Memory Engine Generalization & ContextSource Abstraction)

### Problem Description
1. Domain Memory AI sebelumnya terikat erat (*tightly coupled*) secara langsung ke tabel `conversations` subgrup/forum dan `store.GroupStore` serta `store.MessageStore`, menyulitkan penggunaan kembali engine memori untuk konteks lain (misal percakapan 1-on-1, transkrip call, channel pengumuman, atau thread spesifik).
2. Handler `api/memory_handler.go` (432 baris) mencampuradukkan parsing HTTP, verifikasi hak akses admin grup, manipulasi artefak memori, dan pembuatan snapshot.
3. Ketiadaan lapisan domain entity murni dan application service yang mandiri untuk siklus hidup review draft memori.

### Implementation Details
1. **Domain Memory Core & ContextSource Abstraction (`backend/internal/memory/`)**:
   - `entity.go`: Mendefinisikan entitas domain murni (`MemoryContext`, `ContextType`, `MemoryJob`, `MemoryDraft`, `MemoryArtifact`, `ApprovedMemory`) beserta helper mapper domain-to-store / store-to-domain.
   - `context_source.go`: Interface `ContextSource` (`GetMessages`, `GetContextMeta`, `GetAuthorizedViewers`) dan thread-safe `Registry` untuk mendaftarkan dan menyelesaikan sumber konteks berdasarkan tipe (`ContextTypeForum`, dll.).
   - `repository.go`: Kontrak interface murni `MemoryRepository`.
   - `infra/sql_repository.go`: Strangler Fig Adapter yang mengimplementasikan `MemoryRepository` membungkus `store.MemoryStore` dengan penerjemahan error domain bersih.
2. **ContextSource Implementation untuk Forum Ephemeral (`backend/internal/group/infra/`)**:
   - `forum_context_source.go`: Mengimplementasikan `memory.ContextSource` untuk forum / subgrup ephemeral, menghubungkan ke `group.GroupRepository` dan `store.MessageStore`.
3. **Refactoring AI Memory Processor (`backend/internal/ai/processor.go`)**:
   - `MemoryProcessor` dimodifikasi agar menarik pesan riwayat dan metadata percakapan via `ContextSource` yang diselesaikan secara dinamis dari `Registry`, memutus hardcoded coupling ke `store.GroupStore`.
4. **Application Service (`backend/internal/memory/service.go`)**:
   - `MemoryService`: Mengorkestrasikan seluruh use cases: listing draft antrean admin, detail draft beserta artefak, penyuntingan artefak, penghapusan journey lite, approval draft dengan denormalisasi snapshot, penolakan draft (reject), pemuatan arsip memori grup, dan pencatatan view event analitik.
5. **Thin Transport Handler & Main Wiring (`backend/internal/api/memory_handler.go`, `backend/main.go`)**:
   - `MemoryHandler` disederhanakan murni menjadi *thin transport layer* yang mendelegasikan use cases ke `MemoryService`.
   - Registrasi dependency injection `ForumContextSource`, `ContextSourceRegistry`, dan `MemoryProcessor` di `backend/main.go`.

### Test Evidence
- **Memory Domain & Service Unit Tests (`go test -v ./internal/memory/...`)**: **PASS 100% (10/10 use cases)**.
- **AI ContextSource Registry Unit Tests (`go test -v ./internal/ai -run "TestAI_MemoryProcessor_WithContextSourceRegistry"`)**: **PASS 100%**.
- **Backend Full Test Suite (`go test ./...`)**: **PASS 100% (seluruh paket internal backend)**.
- **Real Frontend Client Simulation (`frontend/test-memory-simulation.mjs`)**: **PASS 100% (14 langkah end-to-end lifecycle penuh: expire forum, worker AI draft generation, draft detail, patch artifact, approve draft, read memory archive & detail, RBAC/BOLA validation)**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors, 8/8 routes prerendered)**.

---

## 2026-09-24: Bug Fix — AI Memory Draft Curation Queue & Drawer Notification Desync

### Problem Description
1. Pada `SubGroupListDrawer`, banner "Draft Memori AI Siap Direview" menampilkan jumlah draf yang tidak nol (misal 3) padahal seluruh draf forum telah disetujui sebelumnya dan sudah muncul di tab Arsip Memori.
2. Ketika admin membuka antrean tersebut dan mengklik "Setujui & Publikasikan", muncul error `HTTP 409 Conflict: "Draft telah disetujui atau ditolak sebelumnya"`.
3. **Penyebab Akar**: Endpoint backend `GET /api/memory/drafts?group_id={id}` (`MemoryService.ListDrafts`) sebelumnya tidak menerapkan default filter status saat query parameter `status` kosong, sehingga mengambil seluruh draf di database (termasuk `APPROVED` dan `REJECTED`). Modal review di frontend juga tidak menangani kondisi status draf non-`DRAFT` secara anggun.

### Implementation Details
1. **Backend Default Status Filter (`backend/internal/memory/service.go`)**:
   - `filterStatus` diinisialisasi default ke `DraftStatusDraft` ("`DRAFT`") jika `status == ""`. Klien dapat meneruskan `status=all` untuk mematikan filter jika memerlukan riwayat penuh.
2. **Backend Unit Test (`backend/internal/memory/service_test.go`)**:
   - Menambahkan assertion lifecycle: setelah draf diapprove, `ListDrafts(groupID, "")` harus mengembalikan `0` pending draf, dan `ListDrafts(groupID, "all")` mengembalikan `1` draf.
3. **Frontend Drawer Sanitasi (`frontend/app/chat/SubGroupListDrawer.tsx`)**:
   - Menerapkan defense-in-depth: `res.data.filter((d) => d.status === 'DRAFT')` sebelum dimasukkan ke state `memoryDrafts`.
4. **Frontend Modal Fallback (`frontend/app/chat/memory/MemoryDraftReviewModal.tsx`)**:
   - Menampilkan badge status di header ("Sudah Disetujui" / "Ditolak").
   - Menampilkan banner alert di body yang ramah pengguna jika draf telah divalidasi.
   - Mengganti tombol aksi footer menjadi hanya tombol "Tutup" jika status draf bukan `DRAFT` (mencegah double-approval & HTTP 409).

### Test Evidence
- **Memory Unit Tests (`go test -v ./internal/memory/...`)**: **PASS 100%**.
- **Backend Full Suite (`go test ./...`)**: **PASS 100%**.
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors, 8/8 routes prerendered)**.

---

## 2026-09-24: Bug Fix — AI Memory Review Toast Sticking & Header Collision (Mobile & Desktop)

### Problem Description
1. Setelah admin/creator menyetujui atau menolak draf memori AI, muncul notifikasi floating toast `🔔 🧠 Memori grup berhasil divalidasi dan dipublikasikan!`.
2. **Bug 1 (Stuck Permanen)**: Toast tidak pernah hilang karena dipanggil tanpa timer `setTimeout`.
3. **Bug 2 (Tabrakan Header di Mobile)**: Menggunakan `top: 16px; left: 50%`, toast bertumpuk tepat di atas sticky header chat (menutupi tombol back, avatar, nama grup, dan tombol forum).
4. **Bug 3 (Teks Transparan & Bertumpuk)**: Properti background memakai `var(--bg-card)` yang belum terdaftar di `:root` CSS variables sehingga bernilai transparan, menyebabkan teks toast bertabrakan dengan elemen di belakangnya.
5. **Bug 4 (Posisi Canggung di Laptop)**: Pada layar desktop, `top: 16px` menaruh toast tepat di bilah header obrolan di antara judul grup dan deretan tombol aksi.

### Implementation Details
1. **Design System & CSS Tokens (`frontend/app/globals.css`, `frontend/DESIGN.md`)**:
   - Mendaftarkan token `--bg-card: rgba(30, 41, 59, 0.95);` di `:root`.
   - Menambahkan utility class `.in-app-toast-banner` dengan latar *opaque frosted glass* (`rgba(15, 23, 42, 0.94)` + `backdrop-filter: blur(16px)`), specular border token, shadow lembut, animasi `@keyframes inAppToastSlideDown`, dan *safe header offset* (`top: calc(56px + env(safe-area-inset-top, 0px) + 12px)` pada desktop dan `+ 8px` pada mobile).
2. **Centralized Toast Lifecycle & Handlers (`frontend/app/chat/page.tsx`)**:
   - Mengimplementasikan helper terpusat `showInAppToast(message, duration, icon)` dengan `inAppToastTimeoutRef` dan cleanup saat unmount.
   - Mengintegrasikan auto-dismiss 4 detik serta interaksi tap/click dan tombol tutup `✕` untuk dismiss seketika.
   - Merapikan callback `onApproved` (ikon `🧠`), `onRejected` (ikon `ℹ️`), dan `join_request` (ikon `🔔`).
   - Menyempurnakan callback `onJumpToMessage` di modal review dan detail memori dengan navigasi `messageId`.

### Test Evidence
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100% (0 errors, 8/8 routes prerendered)**.
- **Backend Full Suite (`go test -v ./...`)**: **PASS 100%**.

---

## 2026-09-24: Track B Modular Monolith — Tahap 6 (Cleanup & Slim Entrypoint Wiring)

### Problem Description
1. Entrypoint utama `backend/main.go` sebelumnya berukuran 598 baris dan bertindak sebagai *God Object* yang mencampuradukkan pembacaan variabel lingkungan OS, inisialisasi database dan storage, perakitan puluhan dependensi DDD, 3 goroutine pembersih background tanpa lifecycle terkelola, 50+ registrasi rute HTTP mux, dan loop HTTP server.
2. Kondisi ini menyulitkan pemahaman dan kolaborasi bagi pengembang junior, serta meningkatkan risiko regresi saat menambahkan fitur baru.

### Implementation Details
1. **Sentralisasi Konfigurasi Runtime (`backend/internal/shared/config/`)**:
   - `config.go`: Struct `Config` terpadu memuat konfigurasi Server, Storage, Auth, Rate Limit, dan Background Worker Intervals dengan default fallback yang aman.
   - `config_test.go`: Unit test parser konfigurasi (100% PASS).
2. **Sentralisasi Background Cleaner Worker (`backend/internal/authz/worker/`)**:
   - `cleaner_worker.go`: Struct terkelola `AuthCleanupWorker` yang mengelola siklus hidup pembersihan token revoked, sesi login expired, dan sesi transfer QR via channel selector dan `sync.WaitGroup`.
   - `cleaner_worker_test.go`: Unit test lifecycle worker `Start()`, `Stop()`, dan `RunOnce()` (100% PASS).
3. **Application Container & Dependency Injection Wiring (`backend/internal/app/`)**:
   - `wire.go`: Struct container `Application` yang merakit dependensi secara berurutan dalam 7 tahap terstruktur (Storage, Infrastructure, Repositories, Services, Workers, Handlers, WebSocket Hub) disertai komentar panduan yang jelas bagi programmer junior.
   - `router.go`: Pemetaan 50+ rute HTTP mux dan WebSocket dikelompokkan secara tematik per domain fungsional.
   - `app_test.go`: Unit test inisialisasi aplikasi container dan health check `/health` (100% PASS).
4. **Refactoring Slim Entrypoint (`backend/main.go`)**:
   - Berhasil memangkas `backend/main.go` dari 598 baris menjadi 55 baris.
   - Menerapkan Go idiomatic *Graceful Shutdown* menggunakan `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)` dan `application.Shutdown(ctx)` dengan batas waktu 10 detik.
   - Kompatibilitas 100% dengan `Dockerfile` (`go build -ldflags="-w -s" -o /app/wuzz-backend main.go`) dan eksekusi lokal `go run main.go`.

### Test Evidence
- **Backend Full Suite Tests (`go test -count=1 ./...`)**: **PASS 100%** pada seluruh 19 internal package (`ai`, `api`, `app`, `auth`, `authz`, `authz/worker`, `broker`, `group`, `memory`, `messaging`, `push`, `shared/config`, `shared/cors`, `shared/ratelimit`, `shared/validator`, `storage`, `store`, `worker`, `ws`).
- **Frontend Turbopack Compilation (`npm run build`)**: **PASS 100%** (0 lint/TS errors, 8/8 static routes prerendered).
- **Frontend Client-Side Test Suites**: `test-message-cache.mjs` (9/9 PASS), `test-multi-device-frontend.mjs` (4/4 PASS), `test-login-device-limit.mjs` (3/3 PASS), `test-phase5-key-transfer.mjs` (3/3 PASS).
- **Real Client End-to-End Simulation terhadap Server Backend Asli**:
  - `test-group-simulation.mjs` (100% PASS: auth, group CRUD, WebSocket live system event, RBAC/BOLA).
  - `test-memory-simulation.mjs` (100% PASS: 14/14 langkah end-to-end lifecycle Memory AI & Groq LLM processing).

---

## 2026-09-24: Post-Audit Modular Monolith Hardening — Milestone 1 (Zero-Risk Handler Cleanup)

### Problem Description
1. Pasca-refactor Track B, beberapa HTTP handler di `backend/internal/api/` (`AuthHandler`, `ChatHandler`, `GroupHandler`, `MemoryHandler`) masih mempertahankan jalur ganda (*dual-path debt*): memeriksa apakah application service bernilai non-nil, dan jika nil mengeksekusi logika fallback warisan langsung ke store.
2. Pola cabang ganda ini membingungkan pengembang junior, menambah beban pemeliharaan kode (code debt), dan meningkatkan risiko desinkronisasi logika bisnis antara handler dan domain service.

### Implementation Details
1. **Auto-Wiring Application Services di Konstruktor Handler**:
   - `AuthHandler` (`backend/internal/api/auth_handler.go`): `NewAuthHandler` otomatis menginisialisasi `authz.AuthService` menggunakan `authzinfra.NewSQLAuthRepository(us, ...)`.
   - `ChatHandler` (`backend/internal/api/chat_handler.go`): `NewChatHandler` dan `NewChatHandlerWithService` otomatis menginisialisasi `messaging.MessageService` menggunakan `messaginginfra.NewSQLMessagingRepository(ms, us)`.
2. **Pembersihan Jalur Ganda (Eliminasi Fallback Store)**:
   - `auth_handler.go`: Menghapus seluruh blok fallback store pada `Register`, `Login`, `Logout`, `ChangePassword`, `GetActiveSessions`, `RevokeSession`, dan `RevokeAllOtherSessions`. Menghapus duplikasi update aktivitas perangkat.
   - `chat_handler.go`: Menghapus seluruh blok fallback store pada `GetConversations`, `StartDirectChat`, `ClearConversation`, `DeleteMessage`, `EditMessage`, `ForwardMessage`, `PinConversation`, `UnpinConversation`, `PinMessage`, `UnpinMessage`, `GetPinnedMessages`, `SearchMessages`, dan `UpdateReceipt`.
   - `group_handler.go`: Menghapus field mati `groupStore` dari struct dan konstruktor.
   - `memory_handler.go`: Menghapus field mati `groupStore` dan `userStore` dari struct dan konstruktor.
   - `authz/service.go`: Menambahkan helper `SetRepository(repo AuthRepository)`.
   - Net pengurangan: **-599 baris kode mati/fallback**.
3. **Penyusunan Script Verifikasi Integrasi Frontend Asli (`frontend/test-frontend-real-e2e.mjs`)**:
   - Menguji langsung Next.js SSR server (`server.js` port 3047) dan WebSocket proxy terhadap backend Go (port 8080) pada 19 skenario (SSR pages, auth, sessions, devices, conversations, direct chat, WebSocket connect, message send, edit, pin, unpin, receipts, search, delete, clear, logout).

### Test Evidence
- **Backend Full Suite (`go test ./...`)**: **PASS 100%** (seluruh 19 internal package lolos).
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 errors, 8/8 routes prerendered).
- **Frontend Real Integration E2E (`test-frontend-real-e2e.mjs`)**: **PASS 100%** (seluruh 19 alur fungsi berjalan mulus melalui Next.js proxy).
- **Simulasi Klien Frontend**: `test-two-user-e2ee-simulation.mjs` (PASS 100%), `test-multi-device-frontend.mjs` (PASS 100%), `test-group-simulation.mjs` (PASS 100%).

---

## 2026-09-24: Post-Audit Modular Monolith Hardening — Milestone 2 (Realtime Message Ingestion Decoupling)

### Problem Description
1. Pada layer WebSocket real-time, `ws.Hub` dan `ws.Client` masih mengonsumsi persistensi pesan langsung melalui `store.MessageStore` alih-alih melalui domain repository `messaging`.
2. Paket `messaging` sudah mengimpor `ws` untuk broadcasting pesan, sehingga jika `ws` mengimpor `messaging`, Go compiler akan menolak kompilasi dengan error `import cycle not allowed`. Diperlukan decoupling yang elegan tanpa circular dependency.

### Implementation Details
1. **Interface Decoupling di WebSocket Hub (`backend/internal/ws/hub.go`)**:
   - Mendefinisikan interface `RealtimeMessageManager` di dalam package `ws` yang mencakup method: `Save`, `UpdateMessageStatus`, `MarkRoomMessagesAsRead`, `MarkUserMessagesAsDelivered`, `ToggleReaction`, `GetRoomHistoryForUser`, `GetRoomHistorySince`.
   - Menambahkan method setter `SetMessageManager(mm RealtimeMessageManager)` serta helper methods aman secara thread-safe (`SaveMessage`, `UpdateMessageStatus`, `MarkRoomMessagesAsRead`, `MarkUserMessagesAsDelivered`, `ToggleReaction`, `GetRoomHistoryForUser`, `GetRoomHistorySince`).
   - Menerapkan isolasi mutex: `h.mu.RLock()` hanya ditahan saat meng-copy pointer manager ke local variable dan langsung dilepas sebelum pemanggilan I/O database, mencegah lock contention dan deadlock.
2. **Refactor Pemrosesan Pesan Client (`backend/internal/ws/client.go`)**:
   - Menghapus akses langsung `c.hub.messageStore.*` pada event receipt (`read`/`delivered`) dan reaction toggle (`onReaction`), menggantikannya dengan delegasi aman ke `c.hub.*`.
3. **Ekspansi Domain Messaging (`backend/internal/messaging/`)**:
   - Menambahkan method `SaveMessage(msg Message) error` pada `MessageRepository`.
   - Mengimplementasikan `SaveMessage` dan `Save` pada adapter `messaginginfra.SQLMessagingRepository`.
   - Menambahkan use cases pada `messaging.MessageService`: `SaveIncomingMessage`, `ToggleReaction`, `GetRoomHistory`, `GetRoomHistorySince`, `MarkUserMessagesAsDelivered`, `MarkRoomMessagesAsRead`.
   - Menambahkan unit test baru di `service_test.go` (100% pass).
4. **Wiring Domain Repository ke WebSocket Hub (`backend/internal/app/wire.go`)**:
   - Menyuntikkan `messagingRepo` ke WebSocket Hub via `hub.SetMessageManager(messagingRepo)`.

### Test Evidence
- **Backend Full Suite (`go test ./...`)**: **PASS 100%** (seluruh internal package lolos).
- **Go Race Detector (`go test -race ./internal/ws ./internal/messaging ./internal/app`)**: **PASS 100%** (0 data races detected).
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 errors, 8/8 routes prerendered).
- **Frontend Real Integration E2E (`node test-frontend-real-e2e.mjs`)**: **PASS 100%** (seluruh 19 alur integrasi Next.js proxy ⇄ backend Go lolos sempurna).
- **Server Lifecycle Guard**: Seluruh server uji lokal (port 8080 & 3047) dimatikan tuntas.

---

## 2026-09-24: Post-Audit Modular Monolith Hardening — Milestone 3 (Mobile Gateway Readiness & Multi-Platform Support)

### Problem Description
1. Aplikasi sebelumnya belum memiliki penanganan eksplisit untuk platform perangkat (`web`, `android`, `ios`) pada layer autentikasi domain `authz`, sehingga seluruh login secara implisit dianggap sebagai browser web generik.
2. Layer push notification (`push.Service`) terikat langsung pada standar WebPush VAPID (RFC 8291/8292) dengan endpoint URL Google/Apple/Mozilla. Ketika aplikasi native Android/iOS (misal Flutter/React Native/Kotlin) mengirimkan native FCM Device Token langsung (`dK4x...`), engine WebPush akan gagal dan memunculkan error parsing URL.
3. Kesiapan arsitektur gerbang mobile (Mobile Gateway Readiness) diperlukan agar aplikasi Android Native, iOS Native, dan PWA Mobile dapat terhubung bersamaan dengan Desktop Laptop tanpa konflik atau degradasi fitur.

### Implementation Details
1. **Device Platform Resolution & User-Agent Detection (`backend/internal/authz/`)**:
   - Menambahkan field `Platform` pada `RegisterInput` dan `LoginInput`.
   - Mengimplementasikan `resolvePlatform(explicitPlatform, userAgent)`: prioritas diberikan pada flag platform eksplisit (`"android"`, `"ios"`, `"web"`), dengan fallback otomatis mendeteksi OS dari User-Agent jika tidak disediakan.
   - Memperbarui `parseDeviceName(userAgent, platform)` untuk memberikan label ramah perangkat mobile (`"Android Device"`, `"iOS Device"`).
   - Menambahkan method use case baru pada `AuthService`: `GetUserDevices(ctx, userID)` dan `DeactivateDevice(ctx, userID, deviceID)`.
   - Unit test `TestAuthService_DevicePlatformHandling` mencakup pengujian registrasi eksplisit Android, iOS, dan deteksi otomatis User-Agent (100% PASS).
2. **HTTP Handler Multi-Platform Adapter (`backend/internal/api/auth_handler.go`)**:
   - Memperbarui `RegisterRequest` dan `LoginRequest` untuk mengekstrak field `platform` dari body JSON atau dari HTTP header `X-Device-Platform`.
3. **Pluggable Multi-Push Architecture (`backend/internal/push/`)**:
   - Memperkenalkan interface `PushProvider` (`Name() string`, `Send(ctx, sub, payload) error`).
   - Mengimplementasikan `VAPIDWebPushProvider` (RFC 8291/8292 untuk browser Desktop & mobile PWA).
   - Mengimplementasikan `FCMv1PushProvider` (scaffolding siap pakai untuk FCM HTTP v1 native token).
   - Menambahkan mekanisme dynamic routing pada `push.Service`: jika endpoint berupa URL HTTP (`https://...`), notifikasi dialirkan ke WebPush VAPID; jika berupa device token native (`dK4x...`), dialirkan ke provider native FCM.
   - Unit test `TestPushProviders_RoutingAndMultiPlatform` mencakup routing provider dan verifikasi multi-platform (100% PASS).
4. **Verifikasi Frontend Asli Multi-Platform (`frontend/test-multiplatform-real-frontend.mjs`)**:
   - Menguji koneksi nyata frontend Next.js (port 3047) dan backend Go (port 8080) pada 5 skenario multi-device:
     1. Login Desktop Browser (`platform: "web"`, Chrome on Windows).
     2. Login Mobile PWA Android (`platform: "android"`, Chrome on Android) dan berdampingan dengan laptop.
     3. Login iPhone Safari (`platform: "ios"`, Safari on iPhone).
     4. Registrasi push subscription multi-platform (WebPush VAPID + Native FCM Token).
     5. WebSocket multi-device live chat: PWA Android mengirim pesan langsung diterima seketika oleh iPhone iOS via Next.js proxy.

### Test Evidence
- **Backend Full Suite (`go test ./...`)**: **PASS 100%** (seluruh 19 internal package lolos).
- **Go Race Detector (`go test -race ./internal/authz/... ./internal/push/...`)**: **PASS 100%** (0 data race).
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 errors, 8/8 routes prerendered).
- **Real Multi-Platform Integration (`test-multiplatform-real-frontend.mjs`)**: **PASS 100%** (5/5 multi-platform scenario lolos).
- **Server Lifecycle Guard**: Seluruh server port 8080 dan 3047 dipastikan mati.

---

## 2026-09-24: Single Source of Truth (SSOT) Documentation Alignment & Canonical Architecture Setup (Milestone 5)

### Problem Description
1. Pasca-penyelesaian Track B (Modular Monolith Fase 1–6) dan Post-Audit Hardening (Milestones 1–3), dokumentasi repositori mengalami desinkronisasi (*stale context*).
2. `README.md` masih menyebutkan aplikasi chat 1-on-1 dengan 5 package backend internal lama, `ROADMAP.md` memiliki kontradiksi internal (Track B ditandai selesai di tabel namun narasi bawah masih menyebutkan "Fase 3: TAHAP BERIKUTNYA"), dan `GROUP_MEMORY_AI_SPEC.md` masih berstatus "Specification Only" padahal sudah 100% diimplementasikan.
3. Diperlukan dokumen kanonikal tunggal (*Single Source of Truth*) yang merangkum kondisi produk aktual, arsitektur modular monolit, domain map, kesiapan mobile, utang teknis (TD-01 s/d TD-05), dan panduan AI developer agar sesi kerja berikutnya tidak perlu melakukan audit ulang dari nol.

### Implementation Details
1. **Penyusunan Dokumen Kanonikal Utama (`docs/PROJECT_STATE.md`)**:
   - Merangkum 14 bagian esensial: Product Context & Philosophy (*"AI captures. Humans validate. Wuzz remembers."*), Matriks Kapabilitas Produk Aktual (status eksplisit `IMPLEMENTED`, `PARTIAL`, `NOT IMPLEMENTED`, `BLOCKED`), Batas Domain Modular Monolith, Peta Domain, Arsitektur Memori AI, Model Identitas & Perangkat, Batasan Kluster Real-Time, Matriks Kesiapan Mobile (`BACKEND READY` vs `CLIENT NOT YET IMPLEMENTED`), Model Keamanan Zero-Trust, Register Utang Teknis (TD-01 s/d TD-05), Roadmap Milestone, Snapshot 2 Menit, Aturan Main AI Developer, dan Tata Kelola Dokumentasi.
2. **Penyelarasan Seluruh Dokumentasi Proyek**:
   - `README.md`: Diperbarui dengan positioning baru (*Actionable Knowledge Messaging Engine*), pohon direktori monorepo aktual (15 internal packages Go), dan tautan SSOT.
   - `docs/ARCHITECTURE.md`: Ditambahkan banner SSOT dan Bagian 11 dilengkapi dengan dokumentasi kontainer aplikasi (`app/wire.go`), *slim bootstrap* (`main.go`), serta Milestones 1–3.
   - `docs/ROADMAP.md`: Menghapus kontradiksi internal, menetapkan Track B selesai 100%, dan menetapkan **Milestone 6 (Mobile Client App)** sebagai fokus berikutnya (*NEXT*).
   - `docs/MOBILE_INTEGRATION_GUIDE.md`: Menegaskan status `BACKEND READY` vs `CLIENT NOT YET IMPLEMENTED`, serta memperbarui payload registrasi push token FCM native via `PushProvider`.
   - `docs/SECURITY_AND_PERFORMANCE.md`: Menambahkan banner SSOT yang merujuk pada analisis batasan arsitektur realtime kluster.
   - `docs/GROUP_MEMORY_AI_SPEC.md`: Status diperbarui menjadi **100% IMPLEMENTED & DEPLOYED ✅**.
   - `docs/MODULAR_MONOLITH_DDD.md`: Ditandai secara resmi sebagai **HISTORICAL ARCHITECTURAL PROPOSAL — 100% IMPLEMENTED & DEPLOYED ✅**.
   - `PROMPT.md`: Memposisikan `docs/PROJECT_STATE.md` sebagai rujukan #1 Single Source of Truth, dan memperbarui ringkasan fase dengan penyelesaian Post-Audit Hardening (Milestones 1–3).

### Test Evidence
- **Backend Full Suite (`go test ./...`)**: **PASS 100%** (seluruh internal package lolos).
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 errors, 8/8 routes prerendered).
- **Server Lifecycle Guard**: Seluruh server port 8080 dan 3047 dipastikan mati.

---

## 2026-09-24: WuzzChat Engine Evolution — Milestone 0: Codebase & Hub Prerequisite Stabilization

### Problem Description
1. In-Memory WebSocket Hub (`ws.Hub`) menyimpan map `clientsByNick` yang memetakan koneksi berdasarkan username. Dalam lingkungan tenant-aware di masa depan, dua tenant dapat memiliki username yang sama (`@admin`, `@budi`) sehingga berisiko tabrakan koneksi real-time.
2. Handler pencarian kontak (`SearchUsers`) dan pengambilan profil publik (`GetUserProfile`, `GetUserPublicKey`) di `ChatHandler` memotong langsung ke `store.UserStore` tanpa melalui Application Service layer (`AuthService`), sehingga tidak dapat diproteksi isolasi tenant secara tersentralisasi.
3. Ketiadaan carrier konteks tenant standar pada `context.Context` Go untuk propagasi HTTP request ke database.

### Implementation Details
1. **Tenant Context Carrier Abstraction (`backend/internal/shared/tenant/`)**:
   - Dibuat package `tenant` dengan tipe data immutable `TenantContext` (`WithTenant`, `WithTenantContext`, `FromContext`, `DefaultTenant`, `MustFromContext`).
   - Dilengkapi unit test dengan statement coverage 100%.
2. **Purifikasi In-Memory UUID Routing di WebSocket Hub (`backend/internal/ws/hub.go`)**:
   - Dihapus map `clientsByNick` dari struct `Hub`, constructor `NewHub`, alur `registerClient`, `unregisterClient`, dan `findClientsLocked`.
   - Routing perpesanan unicast dan broadcast murni berbasis User UUID (`userClients[userID]`).
   - Ditambahkan unit test `TestHub_UUIDPurification_NoNickCollision` yang membuktikan dua pengguna dengan username sama tidak mengalami tabrakan pesan.
3. **Enkapsulasi Identitas & User Lookup di Domain `authz`**:
   - Ditambahkan entitas `UserSummary` dan `UserProfile` pada `backend/internal/authz/entity.go`.
   - Ditambahkan kontrak `SearchUsers`, `GetUserByID`, dan `GetUserByUsernameOrDisplayName` pada `AuthRepository` dan adapter `backend/internal/authz/infra/sql_repository.go`.
   - Ditambahkan use case `SearchUsers` dan `GetUserProfile` pada `backend/internal/authz/service.go`.
   - Ditambahkan unit test `TestAuthService_SearchUsersAndProfile` di `backend/internal/authz/service_test.go`.
4. **Refactor ChatHandler & Wire Injection**:
   - Injeksi `authSvc *authz.AuthService` ke `ChatHandler` di `backend/internal/api/chat_handler.go`.
   - `SearchUsers`, `GetUserProfile`, dan `GetUserPublicKey` dialihkan murni ke `AuthService`.
   - Injeksi dependensi dimutakhirkan di `backend/internal/app/wire.go`.
   - Ditambahkan unit test komprehensif `backend/internal/api/chat_handler_identity_test.go`.

### Test Evidence
- **Backend Full Suite (`go test ./...`)**: **PASS 100%** (seluruh unit dan integrasi test internal lolos).
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 error, 8/8 routes prerendered).
- **Real Frontend Integration E2E (`node test-frontend-real-e2e.mjs`)**: **PASS 100%** (19/19 alur Next.js proxy ⇄ Go Backend lolos sempurna).
- **Real Multi-Platform Integration (`node test-multiplatform-real-frontend.mjs`)**: **PASS 100%** (Desktop, Android PWA, iOS Safari, realtime chat lolos).
- **Server Lifecycle Guard**: Seluruh server port 8080 dan 3047 dimatikan bersih (0 lingering open ports).

---

## 2026-09-24: WuzzChat Engine Evolution — Milestone 1: Additive Schema Migration & Tenant Registry

### Problem Description
1. Evolusi WuzzChat Engine menuju Multi-Tenancy B2B menuntut pemisahan data per organisasi/klien mandiri tanpa menimbulkan risiko *data loss* atau *downtime* pada basis data produksi eksisting.
2. Dibutuhkan registri tenant master (`tenants`), entitas kredensial otentikasi API pihak ketiga (`tenant_api_keys`), serta penyisipan kolom batas logis `tenant_id` pada seluruh entitas relasional utama (`users`, `conversations`, `forum_memory_jobs`, `memory_drafts`, `approved_memories`).
3. Seluruh pengguna dan obrolan lama wajib tetap beroperasi normal tanpa intervensi manual dengan mengasosiasikannya ke tenant bawaan (`default`).

### Implementation Details
1. **Additive Schema Migration & Zero-Downtime Seeder (`backend/internal/store/sql.go`)**:
   - DDL tabel master `tenants` (`id`, `name`, `slug` UNIQUE, `is_active`, timestamps).
   - DDL tabel `tenant_api_keys` (`id`, `tenant_id`, `app_id` UNIQUE, `secret_hash`, `name`, `is_active`, `created_at`) beserta indeks komposit.
   - Kolom aditif non-destruktif `tenant_id VARCHAR(64) DEFAULT 'default'` pada 5 tabel relasional (`users`, `conversations`, `forum_memory_jobs`, `memory_drafts`, `approved_memories`) untuk PostgreSQL dan SQLite.
   - Indeks komposit `idx_users_tenant_username (tenant_id, username)` dan indeks relasi `idx_*_tenant`.
   - Seeder otomatis startup (`seedDefaultTenant`): jika record tenant `default` belum ada, sistem langsung membuatnya secara otomatis (`id: "default"`, `name: "Default Tenant"`, `slug: "default"`).
2. **Domain Package Tenant DDD (`backend/internal/tenant/`)**:
   - `entity.go`: Model `Tenant` dan `TenantAPIKey` beserta metode validasi internal.
   - `repository.go`: Kontrak interface `TenantRepository` dan sentinel error domain.
   - `infra/sql_repository.go`: Implementasi adapter SQL yang mendukung PostgreSQL (`$1`) dan SQLite (`?`).
   - `service.go`: Use-case service `TenantService` untuk registrasi tenant, validasi keaktifan, pembuatan pasangan kredensial API (`app_*` & `sec_*` dengan bcrypt hashing), serta validasi API Key.
3. **Container Dependency Injection (`backend/internal/app/wire.go`)**:
   - Injeksi `TenantRepo` dan `TenantService` ke struct `Application`.
4. **Automated Verification Suites**:
   - Dibuat unit & integration test komprehensif di `backend/internal/tenant/tenant_test.go` (4 skenario test: seeder otomatis, repository CRUD, API key repository, tenant service flow).

### Test Evidence
- **Tenant Test Suite (`go test -v ./internal/tenant/...`)**: **PASS 100%** (4/4 tests passed).
- **Backend Full Suite (`go test ./...`)**: **PASS 100%** (seluruh internal package lolos).
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 errors, 8/8 routes prerendered).
- **Frontend Functional Test Suites**:
  - `npm run test:cache`: **PASS 100%** (9/9 skenario IndexedDB cache & E2EE).
  - `npm run test:multi-device`: **PASS 100%** (4/4 skenario multi-device level 2).
  - `npm run test:phase5`: **PASS 100%** (3/3 skenario QR key transfer).
  - `npm run test:device-limit`: **PASS 100%** (3/3 skenario HTTP 409 & modal limit).
- **Live Frontend & Backend Proxy Smoke Test**: Next.js custom server (`:3047`) ⇄ Go Backend (`:8080`) aktif melayani `GET /login`, `GET /chat`, `POST /api/auth/register`, dan `POST /api/auth/login` secara real dengan status `HTTP 200 OK`.
- **Server Lifecycle Guard**: Seluruh server port 8080 dan 3047 dimatikan bersih (`fuser -k <port>/tcp`).

---

## 2026-09-24: WuzzChat Engine Evolution — Milestone 2: Tenant Context Propagation in Services & Repositories

### Problem Description
1. Pada Milestone 1, skema tabel relasional telah diperluas dengan kolom `tenant_id` dan tabel master `tenants`. Namun, context tenant belum dipropagasikan secara end-to-end melalui HTTP middleware, service layer, dan repository queries.
2. Dibutuhkan HTTP Tenant Middleware yang mampu mengekstrak konteks tenant secara fleksibel (prioritas: header `X-Tenant-ID` ➔ JWT claim `tenant_id` ➔ default fallback `"default"`), memvalidasi status keaktifan tenant, dan menginjeksi `TenantContext` ke `r.Context()`.
3. Seluruh lapisan repository SQL (`UserStore`, `SQLAuthRepository`, `SQLGroupStore`, `SQLGroupRepository`, `SQLMessagingRepository`, `ConversationRepository`, dan `SQLMemoryStore`) wajib menerapkan filter ketat `WHERE tenant_id = ?` untuk menjamin isolasi data mutlak antar tenant (*zero cross-tenant leak*).
4. Pengguna eksisting pada versi default tanpa header `X-Tenant-ID` (klien frontend lama) wajib beroperasi 100% normal tanpa breaking change (*zero regressions*).

### Implementation Details
1. **HTTP Tenant Middleware & Context Injection (`backend/internal/api/tenant_middleware.go`)**:
   - Dibuat `TenantMiddleware(tenantSvc *tenant.TenantService)` yang dipasang di pipeline router root HTTP (`router.go`).
   - Resolusi prioritas bertingkat:
     1. Header `X-Tenant-ID` (jika ada).
     2. JWT Claim `tenant_id` (di-decode via `auth.ExtractTenantFromToken`).
     3. Fallback tenant `"default"` (menjamin 100% backward compatibility dengan frontend existing).
   - Validasi keaktifan tenant melalui `tenantSvc.ValidateTenantActive(ctx, tenantID)`. Jika tenant tidak aktif/tersuspend, mengembalikan HTTP `403 Forbidden` (`{"error": "tenant is suspended or inactive"}`).
   - Injeksi aman `tenantshared.WithTenant(r.Context(), tenantID)` ke `r.Context()`.
   - Ditambahkan unit test lengkap `backend/internal/api/tenant_middleware_test.go` (100% PASS).
2. **JWT Tenant Claims (`backend/internal/auth/jwt.go`)**:
   - Struct `UserClaims` diperkaya dengan field `TenantID string`.
   - Ditambahkan fungsi helper `GenerateTokenDetailedWithTenant` dan `ExtractTenantFromToken`.
3. **Repository Layer Data Isolation (`WHERE tenant_id = ?`)**:
   - **Users & Auth (`backend/internal/store/user_store.go` & `backend/internal/authz/infra/sql_repository.go`)**:
     - Ditambahkan composite unique constraint `(tenant_id, username)` pada skema SQL.
     - Ditambahkan context-aware methods: `RegisterWithContext`, `GetUserByUsernameWithContext`, `SearchUsersWithContext`, `GetOrCreateDirectConversationWithContext`, `GetUserConversationsWithContext`.
     - Query dibatasi ketat dengan `tenant_id = ?` (dengan fallback backward compatibility `(tenant_id = ? OR tenant_id = 'default')`).
   - **Groups & Forums (`backend/internal/store/group_store.go`, `sql_group_store.go`, & `backend/internal/group/infra/sql_repository.go`)**:
     - Ditambahkan `CreateGroupWithContext`, `SearchPublicGroupsWithContext`, `CreateSubGroupWithContext`, `GetActiveSubGroupsWithContext`.
     - Pewarisan tenant otomatis: grup mewarisi tenant creator/parent jika context `"default"`.
   - **Messaging (`backend/internal/messaging/infra/sql_repository.go` & `repository.go`)**:
     - Context propagation pada pembuatan obrolan dan pengiriman pesan.
     - Deterministik room ID terisolasi: `dm_<tenantID>_<userA>_<userB>`.
   - **AI Memory (`backend/internal/store/memory_store.go`)**:
     - `CreateJob`, `CreateDraftWithArtifacts`, dan `ApproveDraft` kini menyisipkan `tenant_id` dari context.
4. **Service Layer Context Propagation**:
   - `authz.AuthService` (`Register`, `Login` menerima context via input DTO, menghasilkan token dengan `tenant_id`).
   - `group.GroupService` dan `group.ForumService` mempropagasi `ctx` ke repository layer.
   - `messaging.MessageService` mempropagasi `ctx` ke `ConversationRepository`.
5. **Multi-Tenant Anti-Leak Test Suite (`backend/internal/tenant/isolation_test.go`)**:
   - Dibuat 8 skenario pengujian komprehensif:
     - `TestMultiTenant_UserIsolation_SameUsername`: Membuktikan dua tenant dapat memiliki username identik secara terisolasi tanpa bentrok.
     - `TestMultiTenant_SearchUsers_Isolation`: Membuktikan pencarian kontak hanya menampilkan user dalam tenant yang sama.
     - `TestMultiTenant_DirectConversation_Isolation`: Membuktikan direct chat room ID `dm_tenant_...` terisolasi dan tidak dapat diakses lintas tenant.
     - `TestMultiTenant_PublicGroup_SearchIsolation`: Membuktikan pencarian grup publik hanya menampilkan grup milik tenant yang sama.
     - `TestMultiTenant_GroupInheritance`: Membuktikan sub-grup mewarisi `tenant_id` dari induknya.
     - `TestMultiTenant_JWTClaims_TenantPersistence`: Membuktikan JWT token menyimpan dan merefleksikan claim tenant secara akurat.
     - `TestMultiTenant_Middleware_SuspendedTenantBlocked`: Membuktikan middleware memblokir tenant tersuspensi dengan HTTP 403.
     - `TestMultiTenant_LegacyClient_BackwardCompatibility`: Membuktikan klien warisan tanpa header tenant beroperasi mulus di tenant "default".

### Test Evidence
- **Multi-Tenant Anti-Leak Suite (`go test -v ./internal/tenant/...`)**: **PASS 100%** (8 skenario isolasi lolos).
- **Backend Full Suite (`go test ./...`)**: **PASS 100%** (seluruh internal package lolos tanpa regresi).
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 errors, 8/8 routes prerendered).
- **Live Real Frontend Integration E2E (`node test-frontend-real-e2e.mjs`)**: **PASS 100%** (Next.js SSR, REST Auth, direct chat, WebSocket 101 handshake, message send/edit/pin/delete/logout lolos pada tenant default).
- **Live Real Multi-Platform Verification (`node test-multiplatform-real-frontend.mjs`)**: **PASS 100%** (Desktop, Android PWA, iPhone Safari).
- **Live Real Group Simulation (`node test-group-simulation.mjs`)**: **PASS 100%** (Group creation, public search, WebSocket fanout, BOLA guard).
- **Server Lifecycle Guard**: Seluruh server port 8080 dan 3047 dimatikan bersih (`fuser -k 8080/tcp 3047/tcp` -> 0 lingering ports).

---

## 🚀 Milestone 3: External Provisioning & B2B Auth Gateway (24 September 2026) — SELESAI ✅

### 1. Deskripsi & Arsitektur
Membangun gerbang autentikasi B2B Server-to-Server dan alur Client Token Exchange untuk integrasi headless chat tanpa mengharuskan pendaftaran manual pengguna:
- **B2B API Key Authentication Guard (`backend/internal/api/b2b_middleware.go`)**: Memvalidasi kredensial `X-App-ID` & `X-App-Secret` menggunakan `TenantService.ValidateAPIKey` dan menginjeksi `TenantContext` ke request context.
- **JIT User Provisioning Endpoint (`POST /api/v1/auth/provision-token`)**: Atomic upsert user pada tenant (`UpsertExternalUserWithContext`), penerbitan one-time exchange token (`ext_...`, TTL 60 detik).
- **Client Token Exchange Endpoint (`POST /api/v1/auth/exchange`)**: Penukaran atomic single-use exchange token, pendaftaran perangkat ke Level 2 Multi-Device registry, penerbitan Session JWT ber-claim lengkap (`user_id`, `tenant_id`, `device_id`, `jti`).
- **Skema Database Additive (`backend/internal/store/sql.go`)**:
  - Kolom `external_user_id VARCHAR(128)` dan indeks `idx_users_tenant_ext` pada tabel `users`.
  - Tabel baru `exchange_tokens` dengan indeks pencarian cepat.
- **Backward Compatibility & WebSocket Ingestion**:
  - Token JWT exchange dapat langsung digunakan untuk koneksi `/ws?token=<JWT>&device_id=<device_id>`.
  - Alur registrasi/login eksisting (`/api/auth/register`, `/api/auth/login`) tetap berjalan 100% tanpa regresi.

### 2. Bukti Pengujian Otomatis
- **Unit & Integration Suite (`go test -v ./internal/tenant/...`)**: **PASS 100%** (Guard validation, JIT creation/update, exchange single-use, anti-expired, anti double-spend, E2E WebSocket handshake).
---

## ⚡ Milestone 4: Realtime & Cluster Envelope Tenant Isolation (24 September 2026) — SELESAI ✅

### 1. Deskripsi & Arsitektur
Mengisolasi seluruh alur pengiriman pesan realtime (WebSocket In-Memory Hub) dan sinkronisasi multi-instance (Redis Pub/Sub Cluster) agar strictly tenant-scoped, mencegah segala potensi kebocoran pesan (*cross-tenant message leak*) antar tenant:
- **In-Memory WebSocket Client Scoping (`backend/internal/ws/client.go` & `handler.go`)**:
  - Struct `Client` diperkaya dengan field `TenantID string` (fallback default `"default"`).
  - Pada saat handshake HTTP Upgrade WebSocket (`ServeHTTP`), `tenant_id` diekstrak dari Session JWT Claims dan diikatkan ke struct `Client`.
  - Pada `ReadPump`, server secara paksa menimpa `msg.TenantID = c.getTenantID()` dan `msg.From = c.ID` untuk mencegah manipulasi/spoofing tenant dari payload JSON mentah klien.
  - Seluruh event handler internal (`onJoin`, `onMessage`, `onReceipt`, `onTyping`, `onReaction`, `onCallSignaling`) menyertakan `msg.TenantID = c.getTenantID()`.
- **Multicast Room & Direct Message Tenant Isolation (`backend/internal/ws/hub.go`)**:
  - `broadcastLocal`: Menambahkan filter ketat pada `targetMap` loop sehingga klien dari tenant berbeda dilarang menerima pesan room, meskipun room ID-nya identik.
  - `BroadcastRoomUsers`: Mengelompokkan klien aktif per tenant sehingga event `room_users` (presence) terisolasi dan tidak membocorkan daftar pengguna ke tenant lain.
  - `NotifyUser` & `NotifyUsers`: Memfilter pengiriman pesan langsung dan notifikasi hanya ke klien lokal yang memiliki `TenantID` yang cocok.
  - `KickClientByUserID` & `KickClientByDeviceID`: Didukung varian `WithTenant` untuk menendang perangkat dengan isolasi tenant yang aman tanpa memutus koneksi pengguna ber-ID sama di tenant lain.
- **Cluster Event Envelope Tenant Scoping (`backend/internal/ws/hub.go`)**:
  - Struct `ClusterEvent` diperkaya dengan field `TenantID string json:"tenant_id,omitempty"`.
  - Seluruh publikasi ke channel Redis `ClusterEventsChannel` (`wuzz:cluster:events`) menyertakan `TenantID`.
  - Listener Redis Pub/Sub pada node penerima memeriksa `event.TenantID` dan menyuntikkannya ke `event.Message.TenantID` sebelum mendistribusikan ke klien lokal, memastikan sinkronisasi multi-instance terisolasi penuh per tenant.

### 2. Bukti Pengujian Otomatis
- **Dedicated Suite (`hub_tenant_isolation_test.go`)**: **PASS 100%**
  - `TestHub_LocalRoom_TenantIsolation`: Klien `tenant-alpha` dan `tenant-beta` di room `"shared-lobby"` yang sama terisolasi sempurna.
  - `TestHub_BroadcastRoomUsers_TenantIsolation`: Daftar kehadiran pengguna (*room presence*) terpisah per tenant.
  - `TestHub_ClusterSync_TenantIsolation`: Event cluster Redis dari Node 1 tidak bocor ke klien di Node 2 yang berbeda tenant.
  - `TestHub_DirectMessage_TenantIsolation`: Panggilan langsung dan WebRTC signaling terisolasi per tenant.
  - `TestHub_ClusterKick_TenantIsolation`: Sinyal session kick cluster hanya menendang koneksi tenant target.
- **Full Backend Test Suite (`go test -v ./...`)**: **PASS 100%** di seluruh packages internal (`api`, `auth`, `authz`, `group`, `messaging`, `push`, `store`, `tenant`, `ws`).
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 errors, 8/8 routes prerendered).

---

## 🧠 Milestone 5: AI Memory Context Tenant Scoping (24 September 2026) — SELESAI ✅

### 1. Deskripsi & Arsitektur
Mengisolasi seluruh siklus hidup AI Memory Engine (antrean job worker, ekstraksi konteks percakapan, review/validasi draft memori, penyimpanan artefak, hingga retrieval memory) agar strictly tenant-scoped untuk mencegah kebocoran konteks data AI (*cross-tenant memory leak*):
- **Domain Entity & DTO Isolation (`backend/internal/memory/entity.go` & `backend/internal/store/memory_store.go`)**:
  - Menyematkan `TenantID string` pada entity domain `MemoryJob`, `MemoryDraft`, dan `ApprovedMemory`.
  - Menyematkan `TenantID string` pada store entities `ForumMemoryJob`, `MemoryDraft`, dan `ApprovedMemory`.
  - Menyematkan `TenantID string` pada `GroupDetails` (`group_store.go`) dan membaca `COALESCE(tenant_id, 'default')` pada `sql_group_store.go`.
- **Storage & Queue Layer Isolation (`backend/internal/store/memory_store.go`)**:
  - `GetPendingJobs`: Memfilter `AND tenant_id = $X` dan menerapkan PostgreSQL row-level locking `FOR UPDATE SKIP LOCKED` untuk konkurensi cluster bebas race condition.
  - `ClaimJob`: Memfilter `WHERE id = $2 AND tenant_id = $3 AND status = 'QUEUED'`.
  - `CompleteJob` & `FailJob`: Memfilter berdasarkan `id` dan `tenant_id`.
  - `GetDraftByID`, `GetDraftByForumID`, `GetDraftsByGroupID`: Memfilter `AND tenant_id = $X` dan membaca `draft.TenantID`.
  - `GetArtifactByID` & `GetArtifactsByDraftID`: Menggunakan `INNER JOIN memory_drafts md ON a.draft_id = md.id WHERE md.tenant_id = $X`.
  - `UpdateArtifact` & `RemoveJourneyLite`: Menggunakan subquery filter `draft_id IN (SELECT id FROM memory_drafts WHERE tenant_id = $X)`.
  - `ApproveDraft` & `RejectDraft`: Memvalidasi `tenant_id` dan menyematkan `approvedMemory.TenantID`.
  - `GetApprovedMemoryByID`, `GetApprovedMemoryByForumID`, `GetApprovedMemoriesByGroupID`: Memfilter `AND tenant_id = $X`.
- **ContextSource & Service Scoping (`backend/internal/group/infra/` & `backend/internal/memory/service.go`)**:
  - `ForumContextSource`: Memvalidasi kecocokan tenant pada `GetMessages`, `GetContextMeta`, dan `GetAuthorizedViewers`, menolak akses cross-tenant dengan `ErrUnauthorizedAccess`.
  - `MemoryService`: Menerapkan Two-Tier Defense di mana seluruh aksi review (`ListDrafts`, `GetDraftDetail`, `UpdateArtifactContent`, `RemoveJourneyLite`, `ApproveDraft`, `RejectDraft`, `GetGroupMemories`, `GetApprovedMemoryDetail`) memvalidasi kecocokan tenant pemanggil dengan entitas draft, grup, dan memori.
  - Background notification goroutine pada `ApproveDraft` didekorasi dengan tenant context (`bgCtx := tenantshared.WithTenant(context.Background(), draftTenant)`) agar panggilan metadata forum tetap membawa boundary tenant yang valid.
- **Worker Scoping (`backend/internal/worker/memory_worker.go`)**:
  - Menambahkan dukungan `SetTenantID(tenantID string)` pada `MemoryJobWorker`.
  - `ProcessOnce` dan `processSingleJob` secara otomatis mendekorasi context eksekusi dengan `job.TenantID` untuk processor AI dan operasi complete/fail job.

### 2. Bukti Pengujian Otomatis
- **Dedicated Suite (`memory_tenant_isolation_test.go`)**: **PASS 100%**
  - `TestMemoryTenantIsolation_JobQueue`: Pemisahan antrean pending jobs dan proteksi cross-tenant claim.
  - `TestMemoryTenantIsolation_DraftReviewSecurityGate`: Penolakan review, penyuntingan artefak, persetujuan, dan penolakan draf lintas tenant.
  - `TestMemoryTenantIsolation_MemoryRetrievalScoping`: Penolakan pembacaan linimasa memori dan detail memori terpublikasi lintas tenant.
  - `TestMemoryTenantIsolation_ServiceDefenseInDepth`: Pembuktian bahwa sekalipun repository mengembalikan data, service layer tetap menolak dengan `ErrUnauthorizedAccess`.
  - `TestMemoryTenantIsolation_ContextSource`: Penolakan ekstraksi riwayat pesan dan metadata forum lintas tenant.
- **Full Backend Test Suite (`go test ./...`)**: **PASS 100%** di seluruh packages internal (`ai`, `api`, `app`, `auth`, `authz`, `broker`, `group`, `memory`, `messaging`, `push`, `shared`, `storage`, `store`, `tenant`, `worker`, `ws`).
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 errors, 8/8 routes prerendered).

---

## 📜 Milestone 6: OpenAPI Contract & Headless Integration Guide (25 September 2026) — SELESAI ✅

### 1. Deskripsi & Arsitektur
Menyediakan spesifikasi kontrak mesin terstandarisasi, panduan integrasi headless B2B yang menyeluruh, serta endpoint dokumentasi API mandiri pada backend Go:
- **Canonical OpenAPI 3.1.0 Contract (`docs/openapi.yaml` & `backend/internal/api/openapi.yaml`)**:
  - Memetakan 100% surface area REST API backend Go (12 kategori modul: B2B Gateway, Identity & Auth, Multi-Device Sessions, E2EE Keys, Conversations, Messages, Media Store-and-Forward, Groups, Ephemeral Fora/Subgroups ber-TTL, AI Memory Engine, Push Notifications, Utility & Diagnostics).
  - Skema otorisasi terstandar: `BearerAuth` (JWT 7 hari), `B2BAppID` (`X-App-ID`), `B2BAppSecret` (`X-App-Secret`), dan `HeaderTenantID` (`X-Tenant-ID`).
  - Standarisasi format error envelope RFC 7807 Problem Details (`ProblemDetails`).
  - Salinan identik tertanam di `backend/internal/api/openapi.yaml` menggunakan `//go:embed` untuk menjamin portabilitas binary tanpa ketergantungan file eksternal pada kontainer runtime.
- **Headless B2B Integration Guide (`docs/HEADLESS_INTEGRATION_GUIDE.md`)**:
  - Arsitektur headless WuzzChat Engine dan prinsip isolasi data tenant.
  - Alur Server-to-Server JIT User Provisioning (`POST /api/v1/auth/provision-token`) dan 60s Token Exchange (`POST /api/v1/auth/exchange`) lengkap dengan sequence diagram Mermaid dan contoh kode Node.js/TypeScript menggunakan environment variable dinamis.
  - Realtime WebSocket RFC 6455 Event Catalog & Wire Format (`message`, `typing`, `receipt`, `reaction`, `memory_approved`), keep-alive ping/pong 30s, dan penanganan WebSocket Close Code `4001: SESSION_REPLACED`.
  - Panduan implementasi enkripsi end-to-end (ECDH NIST P-256 + HKDF-SHA256 + AES-256-GCM).
  - Siklus hidup forum ephemeral (subgroup) ber-TTL dan integrasi AI Memory review.
- **Self-Hosted Documentation Endpoints (`backend/internal/api/openapi_handler.go`)**:
  - `GET /api/openapi.yaml`: Menyajikan file spesifikasi mentah dengan MIME type `application/yaml; charset=utf-8` dan dukungan CORS.
  - `GET /api/docs`: Menyajikan halaman web interaktif mandiri (*embedded*) yang memuat UI dokumentasi Scalar API Reference modern dengan built-in offline fallback UI.
  - Pendaftaran rute dan integrasi CORS pada `backend/internal/app/router.go` dan `backend/internal/app/wire.go`.

### 2. Bukti Pengujian Otomatis
- **OpenAPI Unit Tests (`backend/internal/api/openapi_test.go`)**: **PASS 100%**
  - `TestOpenAPIHandler_ServeOpenAPISpec`: Validasi ketersediaan spesifikasi, format YAML, parsing rute, verifikasi header MIME, dan penolakan method yang tidak diizinkan (`405 Method Not Allowed`).
  - `TestOpenAPIHandler_ServeDocsUI`: Validasi penyajian UI HTML, referensi skrip `/api/openapi.yaml`, dan penanganan method `HEAD` & `GET`.
- **Full Backend Test Suite (`go test ./...`)**: **PASS 100%** di seluruh package backend.
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 lint/typecheck error, 8/8 static routes).

---

## 🛡️ Opsi A: Quick-Patch 4 Blocker Isolasi Multi-Tenant B2B & Transisi Mobile (25 September 2026) — SELESAI ✅

### 1. Deskripsi Pekerjaan
Menutup tuntas 4 celah teknis isolasi data multi-tenant di backend Go agar platform siap 100% untuk B2B, membekukan roadmap engine di Milestone 6, dan menyiapkan landasan untuk pengembangan klien mobile resmi (React Native):
1. **Blocker 1 (Group Isolation & Member Injection)**:
   - `backend/internal/store/sql_group_store.go`:
     - `GetGroupDetails`: Menolak akses jika grup bukan milik tenant pemanggil.
     - `JoinPublicGroup`: Memverifikasi tenant pengguna sesuai dengan tenant grup publik.
     - `AddGroupMembers`: Memverifikasi setiap anggota baru agar tidak ada injeksi user lintas tenant ke dalam grup.
2. **Blocker 2 (User ID Profile Lookup Isolation)**:
   - `backend/internal/authz/infra/sql_repository.go` & `backend/internal/api/chat_handler.go`:
     - Menolak akses `GET /api/users/{id}` jika pengguna yang dicari bukan milik tenant yang sama dengan pemanggil.
3. **Blocker 3 (Media Storage Directory Partitioning)**:
   - `backend/internal/storage/local_storage.go`:
     - Berkas tenant non-default disimpan di sub-direktori `./uploads/{tenant_id}/{uuid}.{ext}`.
     - Berkas `tenant_default` tetap di `./uploads/{uuid}.{ext}` menjaga kompatibilitas penuh.
   - `backend/internal/storage/supabase_storage.go`:
     - Object key dipartisi berpola `{tenant_id}/{uuid}.{ext}`.
4. **Blocker 4 (Push Subscription Schema Scoping)**:
   - `backend/internal/store/sql.go` & `user_store.go`:
     - Menambahkan kolom `tenant_id VARCHAR(64) NOT NULL DEFAULT 'default'` dan indeks `idx_push_subs_tenant_user(tenant_id, user_id)` pada tabel `push_subscriptions`.
     - Menyisipkan dan memfilter `tenant_id` pada seluruh kueri push subscription.

### 2. Bukti Pengujian Otomatis
- **Multi-Tenant Isolation Tests (`backend/internal/tenant/isolation_test.go`)**: **PASS 100%**
  - `TestTenant_CrossTenantGroupIsolationAndMemberInjection`: Memvalidasi penolakan group detail, join, dan injeksi member antar tenant.
  - `TestTenant_PushSubscriptionAndStoragePartition`: Memvalidasi partisi direktori storage dan skema push subscription per tenant.
- **Full Backend Test Suite (`go test ./...`)**: **PASS 100%** di seluruh package backend.
- **Frontend Turbopack Build (`npm run build`)**: **PASS 100%** (0 lint/typecheck error).

### 3. Sinkronisasi Dokumen & Status Roadmap
- `docs/DUAL_MODE_READINESS_AUDIT.md`: Kesiapan B2B dinaikkan ke 100% (Enterprise Ready & Fully Isolated).
- `docs/TENANT_ENGINE_MASTER_PLAN.md`: Milestone 0–6 dan 4 Blocker ditandai DONE; Milestone 7–9 dibekukan (*Frozen*).
- Roadmap berikutnya: Memulai inisiasi codebase Mobile App (React Native) untuk produk mandiri.

---

## 📱 Milestone M-Mobile: Official First-Party Mobile App Initiation & Realtime Core (25 September 2026) — SELESAI ✅

### 1. Deskripsi & Arsitektur Implementasi
Membangun aplikasi mobile resmi WuzzChat (`mobile/`) berbasis **Expo Managed Workflow (React Native) + TypeScript**:
- **Milestone M-Mobile-1: Mobile App Initiation & Auth Layer**:
  - Inisialisasi struktur modular (`src/api/`, `src/services/`, `src/context/`, `src/screens/`, `src/components/`, `src/theme/`).
  - Identitas perangkat persisten & aman: wrapper `expo-secure-store` untuk persistensi JWT dan UUIDv4 `device_id` unik per instalasi.
  - REST API Client terpadu dengan standard headers (`X-Device-Platform: android`, `X-Tenant-ID: default`, `Authorization`), dynamic base URL, dan *AbortController* 15 detik.
  - WebSocket Client Singleton dengan auto-reconnect bertingkat (*exponential backoff* 1s–30s) dan *Terminal Guard* untuk WebSocket Close Code `4001: SESSION_REPLACED`.
  - Layar autentikasi (`LoginScreen.tsx`, `RegisterScreen.tsx`) dan daftar obrolan (`RecentChatsScreen.tsx`) bertema Dark Mode WhatsApp Aurora (`frontend/DESIGN.md`).
- **Milestone M-Mobile-2: Chat Room Screen & Realtime Messaging**:
  - Layar ruang obrolan (`ChatScreen.tsx`) dengan sticky header WhatsApp, indikator status online, timeline pesan, dan input bar auto-expanding (`ChatInputBar.tsx`).
  - Sinkronisasi riwayat pesan bersih melalui event WebSocket `join` dan `history` (menghindari HTTP 405 REST).
  - *Message Bubble* modern (`MessageBubble.tsx`) dengan status tanda terima pengiriman (`✓` / `✓✓` / 🕒), pesan terenkripsi E2EE, dan pewarnaan dinamis.
  - Alur navigasi WhatsApp Single-Screen Flow (`Home ⇄ Chat Room`) dengan Android hardware `BackHandler` dan *Anti-Stale Reprocessing Guard* (`lastHandledMsgIdRef`).
  - Perbaikan WebSocket Handshake CSWSH CORS via custom `Origin: https://chat.wuzzhub.id` pada constructor socket Android OkHttp.
- **Milestone M-Mobile-3: Contact Search & Start New Conversation**:
  - Endpoint REST pencarian pengguna `searchUsers` (`GET /api/users/search?q=...`) dan inisiasi obrolan langsung `startDirectChat` (`POST /api/conversations`).
  - Layar pencarian kontak (`NewChatScreen.tsx`) dengan pencarian *live debounced* (300ms), daftar hasil kontak terdaftar, avatar dinamis, centang verified, dan proteksi *anti-double-action*.
  - *Floating Action Button* (FAB) biru (`💬`) di pojok kanan bawah dan ikon pensil (`✏️`) di header kanan `RecentChatsScreen`.
  - Deteksi jenis obrolan otomatis (`isDirect` vs `isGroup`) pada header chat room (`dm_*` ID matching & fallback handling) sehingga langsung menampilkan status `🟢 Terhubung (Online)`.
- **Milestone M-Mobile-4: End-to-End Encryption (E2EE) Mobile Integration**:
  - Cryptography service baru (`mobile/src/services/crypto.ts`) dengan NIST P-256 ECDH key agreement, HKDF-SHA256 derivation, dan AES-256-GCM encryption/decryption. 100% bit-exact interoperable dengan Web Crypto API frontend (`frontend/lib/crypto/e2ee.ts`).
  - CSPRNG polyfill via `expo-crypto` untuk `crypto.getRandomValues` di React Native runtime (diperlukan oleh `@noble/curves` p256.keygen).
  - Integrasi lifecycle E2EE ke `AuthContext.tsx`: auto-generate keypair, persistent storage via SecureStore, auto-register public key ke backend, dan state `e2eeKeyPair` + `e2eeStatus`.
  - API endpoints baru di `mobile/src/api/users.ts`: `getUserPublicKey`, `updatePublicKey`, `resetPublicKey` (backend: `GET/POST /api/users/{id}/public-key`).
  - Transparent E2EE di `ChatScreen.tsx`: ECDH room key derivation per-room, retroactive decryption history, live incoming message decryption, dan encrypted send dengan optimistic UI.
  - `MessageBubble.tsx` diperbaharui dengan lock badge 🔒 dan E2EE status indicator.
  - Header ChatScreen menampilkan `🔒 Terenkripsi E2EE • Terhubung (Online)` saat kunci berhasil diderivasi.
  - Memory cache ECDH AES key & peer public key di `mobile/src/services/crypto.ts` (`peerPublicKeyMemoryCache`, `derivedAESKeyMemoryCache`) untuk lookup berlatensi 0ms tanpa redudansi komputasi.
  - Dekripsi otomatis snippet cuplikan pesan terakhir (`last_message`) di daftar chat (`RecentChatsScreen.tsx` & `ChatListItem.tsx`) sehingga cuplikan percakapan langsung terbaca (e.g. `tabung apa ?`, `lagi`, `Masih muncul gembok kah?`) seperti di WhatsApp & WuzzChat Web, dengan fallback `🔒 Pesan terenkripsi` untuk pesan usang yang tidak cocok kuncinya.

### 2. Bukti Pengujian Otomatis & Live Smoke Test
- **TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Backend Test Suite (`go test ./...` di `backend/`)**: **PASS 100%** di seluruh package backend.
- **Live Physical Smoke Test on Android Device (Realme RMX3506 Android 11 via ADB & Expo Tunnel)**:
  - Login & Session: Berhasil masuk ke akun pengguna via API backend Fly.io dan terkoneksi ke WebSocket hub (`🟢 Terhubung`).
  - Messaging: Mengirim dan menerima pesan realtime dua arah, tanda terima centang biru (`✓✓`), dan scrolling otomatis.
  - New Chat & Search: FAB dan ikon pensil membuka `NewChatScreen`, pencarian debounced mengembalikan user live, memilih kontak membuka room, dan tombol Back hardware Android mengembalikan ke Home secara mulus.
  - E2EE: Header ruang obrolan menampilkan `🔒 Terenkripsi E2EE • Terhubung (Online)`. Pesan baru berhasil dienkripsi saat dikirim dan didekripsi saat diterima. Pesan lama yang kuncinya berbeda ditampilkan `🔒 Pesan terenkripsi (kunci tidak cocok)` (Forward Secrecy).
  - Chat List Snippet E2EE: Daftar obrolan di `RecentChatsScreen` sukses mendekripsi preview cuplikan pesan terakhir secara transparan (misal pesan dari Dwi Rahayu Kartikasari, Surotong, dan Semantic langsung terbaca teks aslinya).

---

## 📱 Milestone M-Mobile-5: Media Attachments & Image/File Sharing (25 September 2026) — SELESAI ✅

### 1. Deskripsi & Arsitektur Implementasi
Mengimplementasikan kemampuan berbagi media gambar (kamera & galeri foto) pada aplikasi mobile resmi WuzzChat (`mobile/`) dengan kepatuhan penuh terhadap standar desain WhatsApp Aurora, arsitektur E2EE caption, dan mekanisme Store-and-Forward:
- **Dependensi & Kontrak Data**:
  - Menambahkan `expo-image-picker@~57.0.20` dan `base64-js@^1.5.1` di `mobile/package.json`.
  - Kontrak interface media di `mobile/src/api/types.ts`: `MediaUploadResponse`, `MediaAckRequest`, `MediaAckResponse`, serta ekstensi `Message` (`media_url`, `media_type`, `file_name`, `file_size`).
- **REST API Client & Robust FormData Handling**:
  - Modul API media `mobile/src/api/media.ts` dengan fungsi `uploadMedia` (batas waktu 60 detik via AbortController) dan `acknowledgeMediaDownload` (ACK konfirmasi penerimaan media).
  - Perbaikan `mobile/src/api/client.ts` untuk mendeteksi `body instanceof FormData || typeof (body as any).append === 'function'` secara akurat guna mencegah injeksi default `Content-Type: application/json` yang dapat merusak multipart boundary.
- **Expo SDK 57 / React Native 0.86 FormData & Scoped Storage WinterCG Stream**:
  - Menangani pembatasan Android Scoped Storage (di mana `fetch(localUri)` menghasilkan HTTP 404 `"File not found"` 14-byte ASCII).
  - Konfigurasi `ImagePicker` dengan `base64: true`, mendekode string base64 menjadi `Uint8Array` in-memory dengan `base64-js`, dan menginjeksi part object dengan metode `.bytes()` async (`bytes: async () => bytes`) ke `FormData.append('file', ...)`. Format ini mematuhi standar WinterCG Expo tanpa error binary blob React Native.
- **ChatInputBar Attachment Trigger & Staged Media Banner**:
  - Tombol lampiran (📎) di `mobile/src/components/ChatInputBar.tsx` dengan modal aksi pilihan: Kamera vs Galeri Foto.
  - Staged Media Banner di atas text input dengan preview thumbnail gambar, nama berkas, ukuran (KB/MB), loading spinner, dan tombol batalkan (✕).
- **MessageBubble Image Rendering & Fullscreen Lightbox Modal**:
  - Pembaruan `mobile/src/components/MessageBubble.tsx` untuk merender gambar responsif dengan rasio aspek terjaga, loading skeleton/spinner, dan fallback expired (`⌛ Media telah kedaluwarsa`).
  - Fullscreen Image Viewer Modal dengan latar belakang gelap pekat, animasi fade, tombol close (✕), dan informasi ukuran/nama file saat gambar di-tap.
  - Caption pesan ditampilkan rapi di bawah gambar dengan tanda gembok 🔒 saat terenkripsi E2EE dan status pengiriman/tanda terima (`✓` / `✓✓` / 🕒).
- **Integrasi Lifecycle & Store-and-Forward ACK di ChatScreen**:
  - Alur lengkap di `mobile/src/screens/ChatScreen.tsx`: Permintaan izin kamera/galeri ➔ upload ke `/api/media/upload` ➔ enkripsi caption teks AES-256-GCM jika E2EE aktif ➔ dispatch pesan WebSocket dengan payload media ➔ render optimistic di timeline ➔ pemetaan data media pada event WebSocket `history` dan `message`.
  - Trigger otomatis `acknowledgeMediaDownload` saat klien penerima berhasil memuat gambar dari lawan bicara (`sender_id !== currentUserId`), memastikan siklus hidup retensi media backend berjalan optimal.
- **ChatListItem Snippet Preview**:
  - Cuplikan pesan di daftar obrolan (`RecentChatsScreen.tsx` & `ChatListItem.tsx`) otomatis menampilkan `📷 Foto` atau `📷 Foto: [caption]` dengan dukungan dekripsi E2EE.

### 2. Bukti Pengujian Otomatis & Live Smoke Test
- **TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Frontend Turbopack Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors).
- **Backend Test Suite (`go test ./...` di `backend/`)**: **PASS 100%** di seluruh package backend.
- **Live Physical Smoke Test on Android Device (Realme RMX3506 via Expo Tunnel)**:
  - Berhasil memilih foto dari galeri dan mengambil gambar dari kamera fisik.
  - Berhasil mengunggah berkas JPEG asli ke backend Fly.io dan disimpan di Supabase CDN.
  - Penerima di aplikasi Web Next.js (`chat.wuzzhub.id`) dan lawan bicara di mobile berhasil merender pratinjau gambar berukuran penuh dengan kualitas sempurna dan caption E2EE terdekripsi utuh.

---

## 📱 Milestone M-Mobile-6: Quoted Reply, Swipe-to-Reply & WhatsApp-Style Emoji Picker (25 September 2026) — SELESAI ✅

### 1. Deskripsi & Arsitektur Implementasi
Mengimplementasikan interaksi chat tingkat lanjut sekelas WhatsApp & Telegram pada aplikasi mobile resmi WuzzChat (`mobile/`):
- **WhatsApp-Style Docked Emoji Picker**:
  - Dibuat katalog modular Unicode di `mobile/src/constants/emojis.ts` (Wajah 😀, Tangan 👍, Hati ❤️, Makanan & Objek ☕, Hewan & Alam 🐱, dan Quick Reactions).
  - Komponen `mobile/src/components/EmojiPicker.tsx` berketinggian tetap (280dp) yang menggantikan soft keyboard dengan tab kategori dan tombol hapus (`⌫`).
  - Toggle button dinamis 😊 ⇄ ⌨️ di `mobile/src/components/ChatInputBar.tsx` dengan transisi *anti-jump* (keyboard disembunyikan halus saat panel dibuka, dan kembali fokus saat kolom teks diketuk).
- **PanResponder Swipe-to-Reply**:
  - Mengimplementasikan `PanResponder` native pada `mobile/src/components/MessageBubble.tsx` dengan gesture filter `dx > 15 && dx > 1.5 * dy` sehingga scrolling vertikal FlatList tetap 100% mulus.
  - Geseran ke kanan memunculkan ikon panah balas (↩️) dengan animasi fade & scale, serta animasi pegas (`Animated.spring`) saat dilepas.
- **In-Bubble Quote Card & Tap-to-Scroll**:
  - Kotak kutipan beraksen border kiri 3.5px (`#38bdf8`) dan latar semi-transparan ditampilkan di atas teks/media balon pesan yang memiliki `reply_to`.
  - Mengetuk kotak kutipan memicu auto-scroll ke pesan asli via `flatListRef.current?.scrollToIndex(...)` disertai efek *highlight pulse* selama 1.5 detik.
- **Staged Reply Preview Banner**:
  - Banner pratinjau balasan disematkan di atas input bar pada `ChatInputBar.tsx`, menampilkan nama pengirim yang dikutip, cuplikan pesan (atau `📷 Foto`), dan tombol batal (✕).
- **Long-Press Contextual Action Sheet & Quick Reactions**:
  - Modal Action Sheet di `mobile/src/components/MessageActionSheet.tsx` dipicu oleh long-press pada balon pesan:
    - Quick Reactions Bar (👍, ❤️, 😂, 😮, 😢, 🙏) yang menyematkan reaksi emoji ke pesan.
    - Menu tindakan: Balas Pesan (↩️), Salin Teks (📋 via `expo-clipboard`), dan Hapus Pesan (🗑️ dengan validasi ≤ 60 detik "Tarik untuk Semua Orang" vs "Hapus untuk Saya").
- **E2EE & WebSocket Protocol Continuity**:
  - Teks balasan dienkripsi AES-256-GCM pada direct chat.
  - Wire format payload pesan WebSocket memuat metadata `reply_to: { id, nickname, content }` yang 100% kompatibel dengan Go backend dan Next.js web client.
  - Sinkronisasi realtime melalui listener WebSocket `reaction` dan `message_deleted`.

### 2. Bukti Pengujian Otomatis
- **TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Frontend Turbopack Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors).

---

## 📱 Milestone M-Mobile-7: Voice Notes & Audio Messaging (25 September 2026) — SELESAI ✅

### 1. Deskripsi & Arsitektur Implementasi
Mengimplementasikan fitur Voice Notes & Audio Messaging sekelas WhatsApp pada aplikasi mobile resmi WuzzChat (`mobile/`):
- **WhatsApp-Style Perekaman Suara (`ChatInputBar.tsx`)**:
  - Tombol mikrofon dinamis (🎙️) muncul saat kolom teks kosong (menggantikan tombol kirim teks ➤).
  - Integrasi modul resmi Expo SDK 57 terbaru `expo-audio` (`~57.0.5`) dengan hook `useAudioRecorder(RecordingPresets.HIGH_QUALITY)` untuk rekaman AAC (.m4a) berkualitas tinggi.
  - Penanganan elegan izin mikrofon perangkat via `requestRecordingPermissionsAsync()`.
  - Mode rekam visual: indikator titik merah berkedip 🔴, timer durasi berjalan, tombol batal (🗑️), dan tombol kirim (➤).
- **WhatsApp-Grade Audio Player Bubble (`AudioPlayerBubble.tsx`)**:
  - Visualisasi waveform 24 baris dinamis dengan scrubber penunjuk progress realtime.
  - Tombol Play / Pause interaktif dengan feedback visual langsung.
  - Durasi audio realtime saat pemutaran dan total durasi ("mm:ss").
  - Pengatur kecepatan playback terpadu (pill toggle: `1x` ➔ `1.5x` ➔ `2x` ➔ `1x`) via `player.setPlaybackRate(...)`.
- **Manajer Pemutaran Tunggal (`audioManager.ts`)**:
  - Singleton `audioManager` yang mengoordinasikan konfigurasi audio perangkat (`setAudioModeAsync`) dan mencegah pemutaran bertumpuk (*auto-pause sound lain saat salah satu diputar*).
- **Bypass Android Scoped Storage 404 (`media.ts` & `expo-file-system`)**:
  - Mengintegrasikan `expo-file-system` untuk membaca byte rekaman lokal (`file:///...`) via `new File(uri).bytes()`, kemudian merakit FormData streaming part (`entry.bytes()`) yang didukung penuh oleh Expo WinterCG `fetch`.
- **Store-and-Forward Cloud Lifecycle & Linimasa (`ChatScreen.tsx` & `MessageBubble.tsx`)**:
  - Pengiriman pesan suara menerapkan Optimistic UI (balon pesan muncul instan 0ms dengan URI lokal agar pengirim dapat langsung memutar suara sendiri).
  - Berkas audio diunggah di background ke `/api/media/upload` (60s timeout guard), kemudian disiarkan via WebSocket dengan `media_type: 'audio'`.
  - Dukungan balasan kutipan (quoted reply) yang menampilkan snippet `"🎙️ Pesan Suara"`.
  - Cuplikan obrolan terakhir pada daftar chat (`ChatListItem.tsx`) terformat otomatis menjadi `"🎙️ Pesan Suara"`.

### 2. Bukti Pengujian Otomatis & Verifikasi Perangkat
- **Pengujian Perangkat Fisik (scrcpy / adb)**:
  - Perekaman suara berjalan sempurna (timer aktif berkedip).
  - Pengunggahan berkas audio berhasil tanpa dialog error.
  - Balon pesan audio tampil dan dapat dimainkan (tombol jeda ⏸️ muncul, durasi berjalan).
  - Kecepatan pemutaran berhasil berganti ke 1.5x.
- **TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Frontend Turbopack Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors).
- **Backend Test Suite (`go test ./...` di `backend/`)**: **PASS 100%** (Seluruh unit/integration test lulus).

---

## 📱 Milestone M-Mobile-8: Core Group Chat Engine & Member Management (25 September 2026) — SELESAI ✅

### 1. Deskripsi & Arsitektur Implementasi
Mengimplementasikan dukungan penuh obrolan grup (*Core Group Chat Engine*) dan manajemen anggota hierarkis (RBAC) pada aplikasi mobile resmi WuzzChat (`mobile/`):
- **Pembuatan Grup Baru (New Group Wizard / Screen)**:
  - Opsi tetap `"👥 Grup Baru"` disematkan di baris teratas daftar kontak pada `NewChatScreen.tsx`.
  - Komponen layar `NewGroupScreen.tsx` dengan form input nama grup (max 128 karakter, auto-counter), deskripsi grup, chip kontak terpilih (horizontal scroll dengan tombol hapus ✕), dan daftar kontak interaktif dengan checkbox multi-select.
  - Integrasi dengan `POST /api/groups` dan proteksi anti-double-click, langsung mengarahkan pengguna ke ruang chat baru (`grp_<UUID>`).
- **Integrasi Daftar Obrolan (`RecentChatsScreen.tsx` & `ChatListItem.tsx`)**:
  - Dukungan rendering room berawalan `grp_...` (`is_group: true`).
  - Avatar grup unik (`Avatar.tsx`) dengan lencana ikon grup mini (👥) dan bingkai neon Aurora pembeda dari avatar 1-on-1.
  - Format snippet pesan terakhir grup menyertakan nama pengirim (contoh: `"Budi: Halo semua"` atau `"Anda: 📷 Foto"`).
- **Linimasa Obrolan Grup & E2EE Fail-Closed Bypass (`ChatScreen.tsx` & `MessageBubble.tsx`)**:
  - Header sticky menampilkan nama grup, subtitle jumlah anggota (`${memberCount} anggota • Info`), tombol info (`ℹ️`), serta area touchable untuk navigasi ke info grup.
  - Balon pesan lawan bicara (`isSelf = false`) menampilkan nama pengirim dengan warna deterministik unik per user (`getAvatarColor`).
  - Sesuai arsitektur sistem, room grup beroperasi menggunakan transmisi secure TLS server-relayed tanpa melempar error fail-closed pairwise ECDH.
- **Layar Info & Manajemen Anggota Grup (`GroupInfoScreen.tsx`)**:
  - Detail profil grup: Avatar besar, nama grup, `@group_username`, deskripsi, tanggal dibuat, total anggota.
  - Daftar anggota lengkap dengan lencana peran (👑 Pembuat, 🛡️ Admin, Anggota) dan verifikasi centang biru (`✓`).
  - Tindakan RBAC lengkap:
    - Admin & Pembuat dapat menambahkan anggota baru (`POST /api/groups/{id}/members`).
    - Pembuat dapat mempromosikan anggota ke Admin atau menurunkan Admin ke anggota biasa (`PATCH /api/groups/{id}/members/{userId}/role`).
    - Admin & Pembuat dapat mengeluarkan anggota (Kick) (`DELETE /api/groups/{id}/members/{userId}`).
    - Anggota biasa dapat keluar dari grup (Leave Group) dengan konfirmasi aman dan proteksi transfer peran bagi Pembuat.
- **Pencegahan Infinite Render Loop (DEC-031)**:
  - Menstabilkan callback `onGroupUpdated` menggunakan `useRef` di `GroupInfoScreen.tsx` dan memoizing seluruh handler di `App.tsx` via `useCallback` dengan shallow equality check, mengeliminasi masalah flickering/kedipan pada perangkat Android.

### 2. Bukti Pengujian Otomatis
- **TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Frontend Turbopack Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors).
- **Backend Test Suite (`go test ./...` di `backend/`)**: **PASS 100%** (Seluruh unit/integration test lulus).

---

## ✅ Milestone M-Mobile-8.2B: Ephemeral Sub-Groups, Forum Topics & Access Control (Mobile) — SELESAI

**Tanggal Selesai:** 25 September 2026 | **Branch:** `dev`

### 1. Perubahan Kode

**Files Baru:**
- `mobile/src/api/subgroups.ts`: REST API layer — 6 endpoint (`listSubGroups`, `createSubGroup`, `joinPublicSubGroup`, `requestJoinPrivateSubGroup`, `listJoinRequests`, `reviewJoinRequest`) dengan AbortController 15s timeout.
- `mobile/src/components/SubGroupListModal.tsx`: Bottom-sheet drawer daftar topik forum aktif dengan TTL countdown badge real-time, access control matrix (Gabung/Minta Izin/Menunggu/Admin Review), sortasi active-first, pull-to-refresh.
- `mobile/src/components/CreateSubGroupModal.tsx`: Form wizard pembuatan topik (judul, deskripsi, durasi TTL 7/30 hari, toggle Publik/Privat) dengan double-action protection.
- `mobile/src/components/JoinRequestsModal.tsx`: Panel review approve/reject join request (admin/creator only) dengan per-row loading state.

**Files Dimodifikasi:**
- `mobile/src/api/types.ts`: +`SubGroup`, `SubGroupTTL`, `SubGroupStatus`, `JoinRequest`, `CreateSubGroupRequest`, `CreateSubGroupResponse`, `Conversation.parent_id`.
- `mobile/src/api/groups.ts`: —
- `mobile/src/api/index.ts`: +export `subgroupsApi`.
- `mobile/src/components/index.ts`: +export 3 modal baru.
- `mobile/src/screens/ChatScreen.tsx`: +`isSubGroup`/`isParentGroup` flags, +fetch parent group for breadcrumb, +breadcrumb subtitle (`↖ Grup Induk • Forum • X anggota`), +Forum button 🏛️ (parent group only), +fail-closed banner+lock (expired), +`SubGroupListModal` integration, smart back button navigation.
- `mobile/src/screens/GroupInfoScreen.tsx`: +prop `onOpenForum`, +state `showForumModal`, +tombol 🏛️ Forum di action cards, +`SubGroupListModal` inline fallback.
- `mobile/App.tsx`: +state `forumParentConversation`, +`handleNavigateToParent`, modified `handleOpenGroupInfo` (sub-group detection), modified `handleBackFromChat` & `BackHandler` (parent-first navigation), +pass new props ke `ChatScreen`.

### 2. Fitur yang Diimplementasikan

- ✅ **Sub-Group Room Support** — Deteksi `sub_<UUID>` via immutable ID-based flags (DEC-008).
- ✅ **SubGroupListModal** — Daftar topik aktif + TTL countdown + access control (Publik/Privat/Pending/Expired).
- ✅ **CreateSubGroupModal** — Wizard buat topik (durasi 7/30 hari, toggle akses).
- ✅ **JoinRequestsModal** — Panel review izin admin (approve/reject).
- ✅ **Fail-Closed Read-Only Lock** — Input disabled + banner merah saat topik expired.
- ✅ **🏛️ Forum Button** — Tampil di header ChatScreen (grp_) dan GroupInfoScreen.
- ✅ **Breadcrumb Header** (`↖ NamaGrup • Forum • X anggota`) interaktif di sub-group.
- ✅ **Smart Back Navigation** — Sub-group → parent group → RecentChats (parent-first hierarchy), Android Back button & UI ← button.

### 3. Bukti Pengujian Otomatis
- **TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Frontend Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors).
- **Backend Test Suite (`go test ./...` di `backend/`)**: **PASS 100%** (tidak ada perubahan backend).

---

## ✅ Milestone M-Mobile-8.2A: Public Group Discovery & Preview Confirmation (DEC-012) & Private Group Shield (DEC-013) — SELESAI

**Tanggal Selesai:** 26 September 2026 | **Branch:** `dev`

### 1. Perubahan Kode

**Files Baru:**
- `mobile/src/components/GroupPreviewModal.tsx`: Modal pratinjau konfirmasi grup publik bertema Aurora Glassmorphism dengan avatar, status badge 🌐 Publik, member count, handle `@group_username`, deskripsi, notice, dan aksi dual-mode ("Buka Obrolan" untuk member vs "Gabung ke Grup" untuk non-member dengan AbortController 15 detik + anti-double-action).
- `mobile/src/components/AuthorizationShield.tsx`: Layar/kartu proteksi otorisasi bertema Aurora Glassmorphism dengan ikon gembok merah (`🔒`), lencana 403 Forbidden, pesan edukatif, dan tombol *"← Kembali ke Beranda Obrolan"*.

**Files Dimodifikasi:**
- `mobile/src/components/index.ts`: +export `GroupPreviewModal` & `AuthorizationShield`.
- `mobile/src/screens/NewChatScreen.tsx`: Pencarian paralel debounced untuk kontak (`searchUsers`) dan grup publik (`groupsApi.searchPublicGroups`), render `SectionList` terpisah, dan integrasi tap grup publik ke `GroupPreviewModal` (anti-accidental auto-join).
- `mobile/src/screens/ChatScreen.tsx`: Pre-flight group details check sebelum koneksi WebSocket:
  - Intersep status 403 Forbidden ➔ Tampilkan `AuthorizationShield`, suppress WebSocket `{ type: "join" }`, dan suppress false connection timeout.
  - Deteksi tautan langsung ke grup publik yang belum diikuti (`is_public && !my_role`) ➔ Tahan WebSocket join dan tampilkan `GroupPreviewModal`.
- `mobile/App.tsx`: Integrasi listener `Linking` untuk menangani deep link direct group room (`wuzzchat://chat?room=grp_...` atau URL web).
- `docs/MOBILE_INTEGRATION_GUIDE.md`: Check-off DEC-012 & DEC-013 pada checklist Bagian 7.

### 2. Bukti Pengujian Otomatis
- **TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Frontend Production Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors).
- **Backend Test Suite (`go test ./...` di `backend/`)**: **PASS 100%** (100% lulus).

---

## ✅ Milestone M-Mobile-8.2E: Persistent Local Media Cache & Resilient Expired-State Fallback (DEC-034) — SELESAI

**Tanggal Selesai:** 26 September 2026 | **Branch:** `dev`

### 1. Masalah & Akar Penyebab
Pada arsitektur *Store-and-Forward* WhatsApp di WuzzChat, berkas media pesan 1-on-1 (*Direct Message*) otomatis dihapus dari server saat penerima mengirim konfirmasi penerimaan (`POST /api/media/ack`), dan status media diubah menjadi `media_status = 'expired'`. Karena klien mobile sebelumnya belum memiliki *persistent local filesystem cache*, setiap kali riwayat obrolan dimuat ulang dari server, bubble pesan (baik milik pengirim maupun penerima) langsung merender placeholder *"⌛ Media telah kedaluwarsa"* dan menghilangkan foto/audio.

### 2. Perubahan Kode

**Files Baru:**
- `mobile/src/services/mediaCache.ts`: Service pengelola direktori `${documentDirectory}/wuzzchat_media/` via `expo-file-system/legacy` dengan fitur `saveLocalFileToCache` (sender persistence), `ensureMediaCached` (recipient download cache), dan `getCachedMediaUri` (fast local resolution).

**Files Dimodifikasi:**
- `mobile/src/services/index.ts`: +export `mediaCache`.
- `mobile/src/components/MessageBubble.tsx`:
  - Mengambil media dari cache lokal HP (`cachedMediaUri`).
  - Memperbaiki logika status expired: media HANYA dianggap expired jika di server berstatus `expired` DAN tidak ditemukan salinan berkas lokal di HP.
  - Auto-cache ke storage lokal saat gambar pertama kali dimuat oleh penerima.
  - Menggunakan `effectiveMediaUrl` pada tampilan linimasa dan modal pratinjau layar penuh (*fullscreen lightbox*).
- `mobile/src/components/AudioPlayerBubble.tsx`: Mendukung pemutaran dari cache lokal (`effectiveUrl`) dan auto-cache audio remote di latar belakang.
- `mobile/src/screens/ChatScreen.tsx`:
  - Menyimpan salinan berkas lokal pengirim (`saveLocalFileToCache`) saat mengirim gambar atau pesan suara.
  - Memastikan berkas di-cache lokal sebelum/bersamaan dengan pengiriman sinyal ACK di `handleMediaLoaded`.

### 3. Bukti Pengujian Otomatis
- **TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Frontend Production Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors).
- **Backend Test Suite (`go test ./...` di `backend/`)**: **PASS 100%** (100% lulus).

---

## ✅ Milestone M-Mobile-8.3: Message Management Suite (Mobile) — SELESAI

**Tanggal Selesai:** 26 September 2026 | **Branch:** `dev`

### 1. Ringkasan Fitur & Implementasi Mobile
Mengimplementasikan kesetaraan fitur pengelolaan pesan (*Message Management Suite*) pada klien React Native Mobile (`mobile/`):
1. **✏️ Edit Pesan (15-Minute Window)**:
   - Integrasi `PUT /api/messages/edit` dengan batasan 15 menit dari pengiriman.
   - Opsi edit di `MessageActionSheet.tsx` (khusus pesan sendiri).
   - Mode edit inline di `ChatInputBar.tsx` (banner pratinjau, tombol batal `✕` & simpan `✓`, auto-focus).
   - Listener WebSocket `message_edited` dan lencana `(diedit)` pada `MessageBubble.tsx`.
2. **↪️ Teruskan Pesan (Forward Message Multi-Target 1–5 Room)**:
   - Komponen modal `ForwardMessageModal.tsx` dengan pencarian dan multiselect 1–5 room.
   - Integrasi `POST /api/messages/forward` dengan resolusi E2EE plaintext lokal (`plaintext_content`).
   - Lencana visual `↪ Diteruskan` pada `MessageBubble.tsx`.
3. **📌 Pin Chat & Pin Message**:
   - Pin Chat di `RecentChatsScreen.tsx`: pengurutan prioritas pin di atas dan aksi long-press `pinConversation` / `unpinConversation`.
   - Indikator pin `📌` pada `ChatListItem.tsx`.
   - Pin Message di `ChatScreen.tsx`: `pinMessage`, `unpinMessage`, `getPinnedMessages` (unwrapping response envelope).
   - Komponen `PinnedMessagesBanner.tsx` bertema *Aurora Glassmorphism* dengan carousel multi-pin (hingga 3 pesan), tombol unpin `✕`, dan aksi lompat ke pesan (*jump-to-message*) dengan auto-scroll dan pendaran highlight.
   - Listener WebSocket real-time `message_pinned` dan `message_unpinned`.
4. **🔍 In-Chat Text Search**:
   - Header pencarian teks di `ChatScreen.tsx` dengan debounce input 300ms via `GET /api/messages/search`.
   - Counter hasil pencarian `(X/Y)` dan navigasi Atas/Bawah (`▲`/`▼`) dengan auto-scroll ke posisi pesan dan highlight glow.

### 2. File Dimodifikasi / Dibuat
- **Baru**: `mobile/src/components/ForwardMessageModal.tsx`, `mobile/src/components/PinnedMessagesBanner.tsx`.
- **Dimodifikasi**: `mobile/src/api/types.ts`, `mobile/src/api/messages.ts`, `mobile/src/api/conversations.ts`, `mobile/src/components/MessageActionSheet.tsx`, `mobile/src/components/MessageBubble.tsx`, `mobile/src/components/ChatInputBar.tsx`, `mobile/src/components/ChatListItem.tsx`, `mobile/src/components/index.ts`, `mobile/src/screens/ChatScreen.tsx`, `mobile/src/screens/RecentChatsScreen.tsx`, `docs/MOBILE_INTEGRATION_GUIDE.md`, `docs/PROGRESS.md`.

### 3. Bukti Pengujian Otomatis
- **TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Frontend Production Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors).
- **Backend Test Suite (`go test -v ./...` di `backend/`)**: **PASS 100%** (100% lulus).

---

## ✅ Milestone M-Mobile-8.4: Push Notification System & Background Sync (Expo / FCM / APNs) — SELESAI

**Tanggal Selesai:** 26 September 2026 | **Branch:** `dev`

### 1. Ringkasan Fitur & Implementasi Mobile
Membangun arsitektur push notification yang andal, aman, hemat baterai, dan ramah privasi (*Zero-Knowledge*) pada klien mobile WuzzChat menggunakan Expo Notifications, terintegrasi penuh dengan Go Backend WebSocket & Push Service (`/api/notifications/subscribe` & `/api/notifications/unsubscribe`):
1. **🔔 Device Token Registration & Subscription Flow**:
   - Integrasi `expo-notifications`, `expo-device`, dan `expo-constants` di `mobile/package.json` dan `mobile/app.json`.
   - API client `notificationsApi` (`subscribe`, `unsubscribe`, `getVapidPublicKey`) dengan batas waktu `AbortController` (15 detik).
   - Lifecycle auth di `AuthContext.tsx`: auto-subscribe saat login/restore sesi dan auto-unsubscribe saat logout atau sesi digantikan (`SESSION_REPLACED`).
   - Helper penyimpanan `PUSH_TOKEN` dan `NOTIFICATIONS_ENABLED` di `secureStorage.ts`.
2. **🛡️ Zero-Knowledge & Privacy-Safe Notification Payload Handling**:
   - Menangani payload notifikasi terenkripsi `e2ee:v1:...` dengan cuplikan aman `🔒 Pesan Baru (Terenkripsi)` tanpa membocorkan konten ke log backend.
   - Sinkronisasi unread badge counter pada app icon via `setBadgeCountAsync` dan `clearBadge()`.
3. **🚀 Notification Response & Deep Link Navigation**:
   - Penanganan tap notifikasi di `App.tsx` (`addNotificationResponseListener` dan `checkColdStartNotification`).
   - Navigasi instan langsung ke `ChatScreen` (DM / Group `grp_...` / Subgroup `sub_...`).
4. **⚙️ Notification Settings & Foreground Suppression**:
   - Peredaman banner foreground (*DEC-015*): banner pop-up otomatis diredam jika pesan masuk berasal dari ruang obrolan yang sedang aktif dibuka (`activeRoomId`).
   - Komponen modal preferensi `NotificationSettingsModal.tsx` diakses dari header `RecentChatsScreen.tsx` (tombol 🔔) dengan toggle notifikasi, uji coba notifikasi lokal, dan pembersihan badge.
   - Isolasi runtime dinamis (*DEC-016*): proteksi evaluasi side-effect modul Android Expo Go (SDK 53+) dengan simulasi in-app alert dan kesiapan 100% untuk Development/Production Build.

### 2. File Dimodifikasi / Dibuat
- **Baru**: `mobile/src/api/notifications.ts`, `mobile/src/services/notificationService.ts`, `mobile/src/components/NotificationSettingsModal.tsx`.

## ✅ Milestone M-Mobile-8.5: Contact Profile, Verified Identity & E2EE Safety Number Verification (30-Digit Key Fingerprint) — SELESAI

**Tanggal Selesai:** 26 September 2026 | **Branch:** `dev`

### 1. Ringkasan Fitur & Implementasi Mobile
Mengembangkan profil kontak, lencana identitas terverifikasi (*centang biru rosette*), dan sistem verifikasi 30-digit Safety Number E2EE pada WuzzChat Mobile yang memiliki interoperabilitas deterministik 100% dengan Web:
1. **🔐 E2EE 30-Digit Safety Number Engine (`mobile/src/services/e2eeService.ts`)**:
   - Algoritma hashing SHA-256 identik dengan `frontend/lib/crypto/e2ee.ts` (`[pubA, pubB].sort().join('::')`), mengekstrak 4 byte per blok untuk menghasilkan 6 blok $\times$ 5 digit angka.
   - Cache-first public key resolution via `getOrFetchPeerPublicKey(userId)` dengan fallback request API `getUserPublicKey(userId)`.
   - Persistensi status verifikasi kontak di `secureStorage` via `setContactSafetyVerified` dan `isContactSafetyVerified`.
2. **📱 Pure TypeScript QR Code Generator & Matrix Visualizer (`mobile/src/services/qrCodeService.ts` & `QRCodeView.tsx`)**:
   - Generator matrix QR Code murni tanpa dependensi native (2D boolean array) dan visualizer `<View>` pixel blocks resolusi tinggi.
3. **🛡️ Verified Account Badge (`VerifiedBadge.tsx`)**:
   - Rosette badge bergradasi electric cyan & azure (`#00f2fe` ke `#3b82f6`) dengan centang putih `✓`, terintegrasi di `ChatScreen` header, `ChatListItem`, dan `ContactInfoModal`.
4. **👤 WhatsApp Aurora Glassmorphism Contact Profile Modal (`ContactInfoModal.tsx`)**:
   - Interaksi tap header chat 1-on-1 membuka modal profil dengan avatar besar, display name, handle `@username`, status online / *last seen*, quick action buttons (Panggilan, Bagikan Kontak, Bisukan Notifikasi), Bio box, dan E2EE Security card.
5. **🔍 Dedicated Safety Number Verification Modal (`SafetyNumberModal.tsx`)**:
   - Tampilan 30 digit fingerprint dalam monospace grid 2-kolom, tab QR Code visual, tombol salin ke clipboard (`expo-clipboard`), dan toggle status verifikasi aman.
6. **📋 Planning Task Berikutnya (M-Mobile-8.6)**:
   - *In-App Live Camera QR Scanner & Zero-Knowledge Device Transfer* (`expo-camera` / `CameraView` barcode scanner) telah dicatat ke dalam roadmap perencanaan.

### 2. File Dimodifikasi / Dibuat
- **Baru**: `mobile/src/services/e2eeService.ts`, `mobile/src/services/qrCodeService.ts`, `mobile/src/components/QRCodeView.tsx`, `mobile/src/components/VerifiedBadge.tsx`, `mobile/src/components/SafetyNumberModal.tsx`, `mobile/src/components/ContactInfoModal.tsx`.
- **Dimodifikasi**: `mobile/src/services/index.ts`, `mobile/src/components/index.ts`, `mobile/src/api/types.ts`, `mobile/src/api/users.ts`, `mobile/src/screens/ChatScreen.tsx`, `mobile/src/components/ChatListItem.tsx`, `docs/MOBILE_INTEGRATION_GUIDE.md`, `docs/ROADMAP.md`, `docs/PROGRESS.md`.

### 3. Bukti Pengujian Otomatis
- **TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Backend Test Suite (`go test -v ./...` di `backend/`)**: **PASS 100%** (100% lulus).
- **Web Frontend Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors).

## ✅ Milestone M-Mobile-8.7: Real-time Message Deletion ("Hapus untuk Semua Orang" & "Hapus untuk Saya") — SELESAI

**Tanggal Selesai:** 26 September 2026 | **Branch:** `dev`

### 1. Ringkasan Fitur & Implementasi Mobile
Mengembangkan sistem penghapusan pesan real-time berkelas WhatsApp pada WuzzChat Mobile yang mendukung penarikan pesan untuk semua orang (*Delete for Everyone*) dan penghapusan salinan lokal (*Delete for Me*):
1. **🗑️ WhatsApp-Style Contextual Delete Modal (`mobile/src/components/MessageActionSheet.tsx`)**:
   - Menerapkan aturan *UUID-First Identity* (`message.from === currentUserId || isSelf`).
   - Penarikan pesan untuk semua orang (*Delete for Everyone*) dibatasi 60 detik (*1 menit*) sejak pengiriman dengan indikator countdown badge dinamis.
   - Pilihan kondisional: pengirim asli mendapatkan opsi "Hapus untuk Semua Orang" dan "Hapus untuk Saya", sedangkan penerima hanya mendapatkan opsi "Hapus untuk Saya".
2. **🔌 API Client Helper (`mobile/src/api/messages.ts`)**:
   - Menambahkan helper `deleteMessage(messageId, forEveryone, roomId)` dengan payload dual-key kompatibel backend Go (`message_id`, `id`, `delete_for_everyone`, `type: "for_everyone" | "for_me"`).
   - Memanfaatkan timeout 15 detik `AbortController` pada `apiClient`.
3. **🎨 Styling & Interaction Guard (`mobile/src/components/MessageBubble.tsx`)**:
   - Isolasi status `isDeleted` dari flag pesan dan string placeholder `🚫 Pesan ini telah dihapus`.
   - Menonaktifkan gesture swipe-to-reply pada `PanResponder`, mengabaikan *onLongPress*, serta menyembunyikan status receipt checklist, reaksi emoji, dan media preview.
   - Merender teks miring abu-abu (*italic*) dengan ikon `🚫`.
4. **⚡ WebSocket Real-time Timeline Update & Instant UUIDv4 ID Consistency (`mobile/src/screens/ChatScreen.tsx` & `websocket.ts`)**:
   - **Optimistic UI Update**: Mutasi linimasa lokal instan (0ms) dengan auto-rollback saat terjadi kegagalan jaringan.
   - **Dual WS Event Dispatch**: Menangani event incoming `message_deleted` dan `delete_message` dari server.
   - **Deterministic UUIDv4 Instant Consistency**: Mengganti prefix sementara `req_...` dengan `Crypto.randomUUID()` pada pengiriman pesan teks & audio, serta rekonsiliasi ID pada event `ack` & `receipt` sehingga mengeliminasi error 404 "pesan tidak ditemukan".

### 2. File Dimodifikasi
- `mobile/src/api/messages.ts`
- `mobile/src/components/MessageActionSheet.tsx`
- `mobile/src/components/MessageBubble.tsx`
- `mobile/src/screens/ChatScreen.tsx`
- `mobile/src/services/websocket.ts`
- `docs/MOBILE_INTEGRATION_GUIDE.md`
- `docs/PROGRESS.md`

### 3. Bukti Pengujian Otomatis
- **TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Backend Test Suite (`go test ./...` di `backend/`)**: **PASS 100%** (100% lulus).

## ✅ Milestone M-Mobile-8.6: In-App Live Camera QR Scanner & Instant Safety Number Verification — SELESAI

**Tanggal Selesai:** 26 September 2026 | **Branch:** `dev`

### 1. Ringkasan Fitur & Implementasi Mobile
Mengintegrasikan modul pemindai kamera live native dan verifikasi instan E2EE Safety Number pada WuzzChat Mobile:
1. **📷 Native Camera QR Scanner Modal (`mobile/src/components/CameraQRScannerModal.tsx`)**:
   - Memanfaatkan `CameraView` dari `expo-camera` SDK 57 dengan `barcodeScannerSettings={{ barcodeTypes: ['qr'] }}`.
   - Desain *Aurora Glassmorphism reticle viewfinder* dengan 4 siku neon cyan (`#00f2fe`) dan animasi laser pemindai vertikal looping halus (`Animated.loop`).
   - Kontrol lampu senter (*torch toggle*) dan tombol tutup responsif safe-area (`useSafeAreaInsets`).
   - Penanganan izin kamera ramah pengguna (`useCameraPermissions`) dengan fallback modal edukasi izin.
   - Double-scan lock guard (`scanLockRef`) untuk mencegah *multiple triggers* saat frame kamera menangkap QR berulang kali.
2. **🔐 Instant Multi-Format Safety Number Verification (`mobile/src/components/SafetyNumberModal.tsx`)**:
   - Fungsi normalisasi multi-format (`extractFingerprintFromQR`) mengenali URL scheme `wuzz-safety://...`, link web, payload JSON, serta string 30-digit numerik.
   - Tombol "📷 Pindai Kode QR" di Tab QR dan Tab 30-Digit angka.
   - Pencocokan instan: saat cocok, otomatis memperbarui status ke `isVerified = true`, menyimpan secara persisten via `setContactSafetyVerified`, dan memanggil callback `onVerificationChanged`.
   - Proteksi Anti-MITM: jika fingerprint tidak cocok, aplikasi menampilkan peringatan keamanan kritis (*Man-in-the-Middle Danger Alert*).
3. **📦 Ekspor Komponen & Dokumentasi**:
   - Komponen diekspor di `mobile/src/components/index.ts`.
   - Update status checklist di `docs/MOBILE_INTEGRATION_GUIDE.md` Section 7.

### 2. File Dimodifikasi / Dibuat
- `mobile/package.json` & `mobile/package-lock.json`
- `mobile/src/components/CameraQRScannerModal.tsx` *(baru)*
- `mobile/src/components/SafetyNumberModal.tsx`
- `mobile/src/components/index.ts`
- `docs/MOBILE_INTEGRATION_GUIDE.md`
- `docs/PROGRESS.md`

### 3. Bukti Pengujian Otomatis
- **Mobile TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Web Frontend Build (`npm run build` di `frontend/`)**: **PASS 100%** (Next.js 16.3.5 Turbopack 0 lint/compile error).
- **Backend Test Suite (`go test -v ./...` di `backend/`)**: **PASS 100%** (100% lulus).

## ✅ Milestone M-Mobile-8.8: Single Active Device Guard & Terminal Reconnect Protection (Mobile) — SELESAI

**Tanggal Selesai:** 26 September 2026 | **Branch:** `dev`

### 1. Ringkasan Fitur & Implementasi Mobile
Mengimplementasikan proteksi sesi tunggal (*Single Active Device Guard*) dan perlindungan reconnect terminal pada WuzzChat Mobile:
1. **🛡️ WebSocket Client Resiliency & Terminal Guard (`mobile/src/services/websocket.ts`)**:
   - Menambahkan flag `public destroyed = false;` dan `this.isTerminated = true;`.
   - Mengimplementasikan method idempoten `handleSessionReplaced(reason)` untuk mematikan socket secara permanen, membatalkan seluruh timer reconnect (`clearReconnectTimer()`), dan mengubah status koneksi ke `terminated`.
   - Menangkap trigger ganda: Close Code `4001: SESSION_REPLACED` / `DEVICE_KICKED` dari event `ws.onclose`, serta incoming payload pesan `SESSION_REPLACED` / `session_replaced` / system content dari server.
   - Men-dispatch event ke `session_replaced` dan `SESSION_REPLACED` listeners serta memanggil `sessionReplacedHandler`.
   - Memperbarui method `reset()` agar membersihkan flag `destroyed` dan `isTerminated` untuk login baru.
2. **🔐 Auth Context Session Purge & Storage Coordination (`mobile/src/context/AuthContext.tsx`)**:
   - Membatalkan langganan push notification (`unsubscribeDevice()`).
   - Membersihkan kredensial token dan user profile dari `secureStorage` secara aman sembari mempertahankan identitas perangkat permanen (`device_id`).
   - Menghapus kunci E2EE lokal (`deleteE2EEKeyPair`).
   - Memperbarui `dismissSessionAlert()` untuk melakukan write-through session clear dan reset socket client.
3. **📱 Global Root Hoisting Modal & Navigation (`mobile/App.tsx` & `RecentChatsScreen.tsx`)**:
   - Memindahkan komponen `SessionAlertModal` ke tingkat root `AppNavigator` sehingga dialog peringatan sesi tergantikan tampil di atas layar apapun (`ChatScreen`, `GroupInfoScreen`, `NewChatScreen`, `RecentChatsScreen`).
   - Saat tombol "Masuk Kembali" diklik: membersihkan pesan peringatan, me-reset seluruh active conversation/group screens, dan mengarahkan pengguna kembali ke `LoginScreen`.
   - Menghapus deklarasi modal redundan di `RecentChatsScreen.tsx`.
4. **🧪 Pengujian End-to-End Nyata & Simulasi**:
   - Menambahkan pengujian server nyata `backend/internal/ws/hub_mobile_eviction_e2e_test.go` yang memverifikasi skenario Android Login ➔ Web Login ➔ Android Evicted with Code 4001.
   - Menambahkan simulasi pengujian logika klien `frontend/test-mobile-session-guard.mjs`.

### 2. File Dimodifikasi / Dibuat
- `mobile/src/services/websocket.ts`
- `mobile/src/context/AuthContext.tsx`
- `mobile/App.tsx`
- `mobile/src/screens/RecentChatsScreen.tsx`
- `backend/internal/ws/hub_mobile_eviction_e2e_test.go` *(baru)*
- `frontend/test-mobile-session-guard.mjs` *(baru)*
- `docs/MOBILE_INTEGRATION_GUIDE.md`
- `docs/PROGRESS.md`

### 3. Bukti Pengujian Otomatis
- **Mobile TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Real Server E2E Eviction Test (`go test -v -run TestE2E_MobileEvictedByWebLogin ./...` di `backend/`)**: **PASS 100%**.
- **Mobile Client Session Guard Test (`node test-mobile-session-guard.mjs` di `frontend/`)**: **PASS 100%**.
- **Backend Full Test Suite (`go test -v ./...` di `backend/`)**: **PASS 100%** (100% lulus).
- **Web Frontend Build (`npm run build` di `frontend/`)**: **PASS 100%** (Next.js Turbopack 0 errors).

## ✅ Milestone M-Mobile-8.9: E2EE Key Conflict Handling & Reset Dialog (HTTP 409) — SELESAI

**Tanggal Selesai:** 26 September 2026 | **Branch:** `dev`

### 1. Ringkasan Fitur & Implementasi Mobile
Mengimplementasikan modul penanganan konflik kunci E2EE (*Key Conflict Handling*) dan dialog reset kunci terverifikasi pada WuzzChat Mobile:
1. **🔐 Key Conflict Modal Component (`mobile/src/components/KeyConflictModal.tsx`)**:
   - Membangun komponen modal dialog dengan desain token resmi (`colors`, `radius`, `spacing`, `typography`, `shadows`).
   - Menerapkan alur interaktif 2 tahap (*two-phase flow*):
     - **Tahap 1**: Menampilkan ikon badge `🔐`, judul *"Kunci Keamanan Terdaftar"*, penjelasan bahwa akun telah memiliki kunci aktif di perangkat lain, tombol *"Reset Kunci ke Perangkat Ini"*, dan tombol *"Batal / Keluar"*.
     - **Tahap 2**: Form input kata sandi dengan penyamaran teks (`secureTextEntry`), loading state saat pemrosesan, dan pesan error inline jika kata sandi salah.
   - Diekspor di `mobile/src/components/index.ts` dan penambahan token `tintWarning10` di `mobile/src/theme/colors.ts`.
2. **🛡️ Auth Context Local-Only Abort & Key Reset Actions (`mobile/src/context/AuthContext.tsx`)**:
   - Menambahkan fungsi `cancelKeyConflict()`: Jika pengguna membatalkan konflik, aplikasi **hanya membersihkan sesi lokal** (`secureStorage.clearSession()`, reset state ke `LoginScreen`) **tanpa memanggil `POST /api/auth/logout` ke server**, sehingga sesi aktif perangkat utama tidak terganggu (sesuai SOP `docs/MOBILE_INTEGRATION_GUIDE.md` baris 84).
   - Memastikan `resetE2EEKeys(password)` meneruskan kata sandi ke `POST /api/users/public-key/reset` dan memperbarui keypair lokal serta status E2EE kembali ke `'ready'`.
3. **📱 Global Root Hoisting di AppNavigator (`mobile/App.tsx`)**:
   - Me-mount `<KeyConflictModal visible={e2eeStatus === 'conflict'} ... />` di tingkat root `AppNavigator` dengan handler `onConfirmReset={resetE2EEKeys}` dan `onCancel={handleCancelKeyConflict}`.
4. **🧪 Pengujian Integrasi Otomatis (`frontend/test-mobile-key-conflict.mjs`)**:
   - Menambahkan skrip verifikasi penanganan error 409 `KEY_ALREADY_REGISTERED`, alur reset kunci dengan password, dan kepatuhan aturan *Local-Only Abort*.

### 2. File Dimodifikasi / Dibuat
- `mobile/src/components/KeyConflictModal.tsx` *(baru)*
- `mobile/src/components/index.ts`
- `mobile/src/theme/colors.ts`
- `mobile/src/context/AuthContext.tsx`
- `mobile/App.tsx`
- `frontend/test-mobile-key-conflict.mjs` *(baru)*
- `docs/MOBILE_INTEGRATION_GUIDE.md`
- `docs/PROGRESS.md`

### 3. Bukti Pengujian Otomatis
- **Mobile TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Mobile E2EE Key Conflict Test (`node test-mobile-key-conflict.mjs` di `frontend/`)**: **PASS 100%**.
- **Backend Full Test Suite (`go test -v ./...` di `backend/`)**: **PASS 100%** (100% lulus).
- **Web Frontend Build (`npm run build` di `frontend/`)**: **PASS 100%** (Next.js Turbopack 0 errors).

---

## 🚀 Milestone M-Mobile-8.10: QR Code E2EE Device Transfer & Multi-Device Companion Linking (Mobile) (26 September 2026)

### 1. Ringkasan Fitur & Implementasi Mobile
Mengimplementasikan alur **Zero-Knowledge QR Code E2EE Device Transfer & Multi-Device Companion Linking** pada WuzzChat Mobile (React Native / Expo 57):
1. **🔌 Transfer REST API Client (`mobile/src/api/transfer.ts`)**:
   - `createTransferSession(sessionToken, encryptedBundle)` ➔ `POST /api/users/transfer/create` (TTL 5 menit).
   - `consumeTransferSession(sessionToken, deviceId)` ➔ `POST /api/users/transfer/consume`.
2. **🔐 Cryptographic Key Wrapping Service (`mobile/src/services/keyTransfer.ts`)**:
   - Generator token sesi 32-byte (Hex 64-karakter) CSPRNG.
   - Derivasi kunci simetris AES-256-GCM dari token sesi menggunakan PBKDF2 (100.000 iterasi, SHA-256) dengan salt 16-byte CSPRNG — 100% bit-exact parity dengan Web Crypto API.
   - Enkripsi bundle keypair lokal (`privateKeyJWK`, `publicKeyJWK`) menjadi format `EncryptedTransferPayload` yang kompatibel silang platform.
   - Dekripsi bundle dan konversi format JWK skalar `d` ⇄ Keystore internal mobile (`privateKeyHex` & `publicKeyJWK`).
   - Parser multi-format QR Code (`parseTransferQRData`) yang mampu mengekstrak token dari URL web, payload JSON, maupun raw hex string.
3. **🛡️ AuthContext Reactive Key Import (`mobile/src/context/AuthContext.tsx`)**:
   - Menambahkan method `importTransferredKeyPair(pair: E2EEKeyPair)` untuk menyimpan keypair hasil transfer ke `secureStorage` dan mengubah status E2EE menjadi `'ready'`.
4. **📱 Multi-Mode UI Component (`mobile/src/components/DeviceTransferModal.tsx`)**:
   - **Mode Bagi Kunci (Pengirim / HP Sumber)**: Mengenkripsi keypair lokal, upload transfer session ke server, dan menampilkan QR Code dinamis via `QRCodeView` dengan countdown timer 5 menit (300s) dan tombol salin token manual.
   - **Mode Pindai QR (Penerima / HP Target)**: Mengintegrasikan live camera scanner `CameraQRScannerModal` untuk memindai QR perangkat lain, consume session, dan mengimpor keypair secara instan.
   - **Mode Input Kode (Fallback Manual)**: Form input manual token 64-hex karakter jika kamera tidak dapat digunakan.
5. **🧭 Navigasi & Entry Points Terpadu**:
   - Menambahkan tombol *"Tautkan Perangkat"* (`💻`) pada header `RecentChatsScreen.tsx`.
   - Menghubungkan opsi *"Transfer dari Perangkat Lain"* pada `KeyConflictModal.tsx` sehingga pengguna baru di HP kedua dapat langsung memindai QR tanpa harus mereset kunci.
6. **🧪 Pengujian Otomatis Interoperabilitas (`mobile/test-key-transfer-e2e.mjs`)**:
   - Pengujian 11 skenario enkripsi/dekripsi, parsing QR, dan uji silang Node.js/WebCrypto vs Mobile Noble Crypto dengan hasil **11/11 PASS 100%**.

### 2. File Dimodifikasi / Dibuat
- `mobile/src/api/transfer.ts` *(baru)*
- `mobile/src/api/index.ts`
- `mobile/src/services/keyTransfer.ts` *(baru)*
- `mobile/src/services/index.ts`
- `mobile/src/components/DeviceTransferModal.tsx` *(baru)*
- `mobile/src/components/index.ts`
- `mobile/src/components/KeyConflictModal.tsx`
- `mobile/src/screens/RecentChatsScreen.tsx`
- `mobile/src/context/AuthContext.tsx`
- `mobile/App.tsx`
- `mobile/test-key-transfer-e2e.mjs` *(baru)*
- `docs/MOBILE_INTEGRATION_GUIDE.md`
- `docs/PROGRESS.md`

### 3. Bukti Pengujian Otomatis
- **Mobile TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Mobile E2EE Key Transfer E2E & Cross-Platform Test (`node test-key-transfer-e2e.mjs` di `mobile/`)**: **PASS 100%** (11/11 tests pass).
- **Backend Full Test Suite (`go test -v ./internal/api/...` di `backend/`)**: **PASS 100%** (100% pass).
- **Web Frontend Build (`npm run build` di `frontend/`)**: **PASS 100%** (Next.js Turbopack 0 errors).

---

## 📱 Milestone M-Mobile-8.11: WebRTC 1-on-1 Voice Calling & Audio Session Management (Mobile) — 26 September 2026 ✅

### 1. Ringkasan Implementasi
1. **📞 WebRTC WebSocket Signaling Layer (`mobile/src/services/websocket.ts`)**:
   - Menambahkan helper method pengiriman sinyal WebRTC: `sendCallOffer`, `sendCallAnswer`, `sendIceCandidate`, `sendCallReject`, `sendCallEnd`, dan `sendCallBusy` dengan wire format 100% kompatibel dengan Go Backend & Web Frontend.
2. **🔊 Call Audio Session, Permissions & Ringtone Manager (`mobile/src/services/callAudioManager.ts` & `mobile/app.json`)**:
   - Mengonfigurasi `expo-audio` (`setAudioModeAsync`) untuk aktivasi mikrofon, playback saat silent mode, serta dynamic audio routing (Speakerphone vs Earpiece).
   - Menambahkan generator gelombang nada dering lokal (dual-tone melodic WAV) yang disimpan ke cache via `expo-file-system/legacy` dan diputar secara berulang dengan `createAudioPlayer` sehingga panggilan masuk berdering nyaring di perangkat Android.
   - Dual-layer runtime microphone permission guard (`requestRecordingPermissionsAsync`) dan static manifest declaration di `mobile/app.json`.
3. **🌐 WebRTC Calling Service & State Machine (`mobile/src/services/webrtcService.ts`)**:
   - Pengelolaan transisi status panggilan: `idle` ➔ `outgoing_calling` ➔ `incoming_ringing` ➔ `connecting` ➔ `connected` ➔ `ended`.
   - Konfigurasi STUN/TURN (Google Public STUN + OpenRelay TURN Fallback).
   - Standardisasi format raw SDP (`v=0...`) murni antar platform.
4. **🔄 React Call Context & Global Hook (`mobile/src/context/CallContext.tsx`)**:
   - Mengikat event WebSocket sinyal panggilan real-time ke state aplikasi secara global.
   - Timer durasi panggilan aktif real-time (`00:00`).
   - Menyediakan handler aksi: `startCall`, `acceptCall`, `rejectCall`, `endCall`, `toggleMute`, `toggleSpeaker`.
5. **🎨 Komponen UI Panggilan Aurora Dark Mode**:
   - Tombol panggil suara `📞` di header obrolan 1-on-1 di `mobile/src/screens/ChatScreen.tsx`.
   - `IncomingCallModal.tsx`: Dialog panggilan masuk dengan avatar penelepon, animasi berdenyut, tombol Terima & Tolak.
   - `ActiveCallOverlay.tsx`: Layar panggilan aktif dengan avatar lawan bicara, status koneksi, timer durasi, tombol Mute Mic, Speaker, dan Tutup Panggilan.
   - Mount `CallProvider` & modal di root level `mobile/App.tsx`.
6. **🌐 Web Frontend Resilience (`frontend/lib/webrtc/webrtcAudio.ts` & `frontend/app/chat/page.tsx`)**:
   - Menambahkan `extractRawSDP()` untuk menormalisasi SDP jika terbungkus JSON string.
   - Membedakan pesan error izin mikrofon vs kegagalan negosiasi WebRTC pada `handleAcceptCall`.

### 2. File Dimodifikasi / Dibuat
- `mobile/app.json`
- `mobile/src/services/websocket.ts`
- `mobile/src/services/callAudioManager.ts` *(baru)*
- `mobile/src/services/webrtcService.ts` *(baru)*
- `mobile/src/services/index.ts`
- `mobile/src/context/CallContext.tsx` *(baru)*
- `mobile/src/context/index.ts`
- `mobile/src/components/IncomingCallModal.tsx` *(baru)*
- `mobile/src/components/ActiveCallOverlay.tsx` *(baru)*
- `mobile/src/components/index.ts`
- `mobile/src/screens/ChatScreen.tsx`
- `mobile/App.tsx`
- `mobile/test-webrtc-signaling.mjs` *(baru)*
- `frontend/lib/webrtc/webrtcAudio.ts`
- `frontend/app/chat/page.tsx`
- `docs/MOBILE_INTEGRATION_GUIDE.md`
- `docs/PROGRESS.md`

### 3. Bukti Pengujian Otomatis
- **Mobile TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **WebRTC Signaling & Chromium Headless Test (`node mobile/test-webrtc-signaling.mjs`)**: **PASS 100%** (10/10 tests pass, including live Chromium engine DTLS RFC compliance).
- **Backend Full Test Suite (`go test ./...` di `backend/`)**: **PASS 100%** (100% pass).
- **Web Frontend Build (`npm run build` di `frontend/`)**: **PASS 100%** (Next.js Turbopack 0 errors).

---

## 🚀 Perbaikan Pasca-Testing: WebRTC DTLS Compliance & Audio Feedback Fix (26 September 2026)

### 1. Masalah yang Diperbaiki
- **PWA "Called with SDP without DTLS fingerprint"**: Mengatasi error Chromium saat callee mengeksekusi `setRemoteDescription` terhadap offer/answer dengan menyertakan atribut DTLS fingerprint sha-256, `a=ice-ufrag`, `a=ice-pwd` (22-256 karakter), `a=setup:actpass/active`, `a=group:BUNDLE 0`, dan `a=rtcp-mux`.
- **Dual-Layer Protection di Web Frontend (`normalizeSDP`)**: Sanitasi otomatis di `frontend/lib/webrtc/webrtcAudio.ts` sehingga klien web kebal terhadap error negosiasi SDP yang tidak lengkap.
- **Audible Ringtone & Rhythmic Vibration**: Integrasi `Vibration` di `mobile/src/services/callAudioManager.ts` dan pemaksaan volume maksimum (`volume = 1.0`).

### 2. Bukti Pengujian
- `node mobile/test-webrtc-signaling.mjs`: 10/10 PASS (Pengujian langsung pada Google Chrome headless via CDP).
- `npx tsc --noEmit` di `mobile/`: 0 errors.
- `npm run build` di `frontend/`: 0 errors.

---

## 📱 Android Production Release APK Build & Live Verification (26 September 2026)

### 1. Ringkasan Pengerjaan
- **Kompilasi Standalone Release APK (`./gradlew assembleRelease`)**:
  - Konfigurasi memori JVM Metaspace ditingkatkan (`-Xmx3072m -XX:MaxMetaspaceSize=1024m`) di `mobile/android/gradle.properties` untuk mencegah OOM Metaspace saat kompilasi Hermes, WebRTC native binaries, dan asset packaging.
  - Berhasil menghasilkan universal APK standalone (`mobile/wuzzchat-release.apk` dan `mobile/android/app/build/outputs/apk/release/app-release.apk`, ~144 MB) yang siap di-sideload ke perangkat Android manapun tanpa memerlukan Metro server / laptop.
- **Penyempurnaan Error Response di Mobile API Client (`mobile/src/api/client.ts`)**:
  - Menyempurnakan parsing `error.detail` untuk menangkap `data?.error` dari response backend (misal: `"Username atau password salah"`).
- **Pengabaian Berkas APK di Version Control (`mobile/.gitignore`)**:
  - Menambahkan aturan `*.apk` untuk menjaga kebersihan repositori Git.
- **Verifikasi Lapangan (Live Production Device)**:
  - Instalasi langsung di perangkat HP fisik berhasil.
  - Autentikasi dan login ke backend live Fly.io (`https://wuzz-chat-backend.fly.dev`) berhasil 100%.
  - Panggilan suara WebRTC 1-on-1 (WebRTC Voice Calling) antar perangkat berhasil 100% dengan audio jernih.

### 2. Bukti Pengujian Otomatis
- **Gradle Release Build (`./gradlew assembleRelease`)**: **SUCCESS** (403 actionable tasks, 216 executed, 187 up-to-date).
- **Mobile TypeScript Typecheck (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Frontend Build (`npm run build` di `frontend/`)**: **PASS 100%** (Next.js Turbopack 0 errors).
- **Backend Test Suite (`go test ./...` di `backend/`)**: **PASS 100%** (100% pass).

---

## 🔔 Integrasi FCM HTTP v1 Push Notification, Keyboard Android & Multi-Device Override (26 September 2026)

### 1. Ringkasan Pengerjaan
- **Firebase Cloud Messaging (FCM HTTP v1) Backend Provider (`backend/internal/push/fcm.go`)**:
  - Mengimplementasikan `FCMv1PushProvider` penuh dengan autentikasi OAuth2 assertion JWT berbasis RSA-256 (`google.PrivateKey`).
  - Mengirim payload push langsung ke Google endpoint resmi `https://fcm.googleapis.com/v1/projects/{project_id}/messages:send`.
  - Secret `FCM_CREDENTIALS` telah dideploy secara aman ke server produksi Fly.io (`https://wuzz-chat-backend.fly.dev`).
  - Unit test suite lengkap `backend/internal/push/fcm_test.go` (100% pass).
- **Native Device Push Token & Notification Service (`mobile/src/services/notificationService.ts`)**:
  - Menyesuaikan `registerForPushNotificationsAsync` untuk mengambil token perangkat native via `getDevicePushTokenAsync()`.
  - Menghapus trigger notifikasi lokal duplikat di `mobile/App.tsx` sehingga notifikasi hanya muncul tepat 1 kali secara bersih via FCM remote push.
- **Perbaikan Keyboard Layout Android (`mobile/src/screens/ChatScreen.tsx`, `LoginScreen.tsx`, `RegisterScreen.tsx`)**:
  - Menyesuaikan `KeyboardAvoidingView behavior="height"` pada Android untuk layar percakapan dan form autentikasi dengan status bar & navigation bar transparan.
  - Memperbaiki penataan layout agar chat input bar dan form input terangkat sempurna tepat di atas keyboard tanpa tertutup.
- **Konfirmasi Batas Perangkat (*Multi-Device Override Flow*) di Layar Login (`mobile/src/screens/LoginScreen.tsx`, `mobile/src/api/types.ts`)**:
  - Menangkap respons error `DEVICE_LIMIT_REACHED` (409 Conflict) saat akun mencapai kuota 2 perangkat.
  - Menampilkan dialog konfirmasi ramah bagi pengguna untuk menimpa (*override*) sesi lama dengan parameter `confirm_override: true` dan login langsung berhasil.
- **Pembaruan Label Nama Aplikasi**:
  - Memperbarui label di `strings.xml` dan `app.json` menjadi **"Wuzz Chat"**.

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`go test -v ./...` di `backend/`)**: **PASS 100%** (Seluruh unit & integration test lolos).
- **Frontend Next.js Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors, Turbopack verified).
- **Mobile TypeScript Gate (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Gradle Release Build (`./gradlew assembleRelease` di `mobile/android`)**: **BUILD SUCCESSFUL**.
- **Live Device Verification**:
  - Notifikasi FCM berhasil diterima di status bar Android HP fisik saat di-minimize.
  - Form login dan chat input bar terdorong secara mulus saat keyboard muncul.

---

## 🔒 Client-Side Background Decryption Push Notifikasi (WhatsApp-Style Zero-Knowledge E2EE) (26 September 2026)

### 1. Ringkasan Pengerjaan
- **Backend Silent Data-Only Push (`backend/internal/push/fcm.go`, `push.go`)**:
  - Mengubah payload FCM v1 menjadi pure *data-only* (menghapus blok `Notification` dan `Android.Notification`).
  - Mengirim seluruh metadata terenkripsi (`encrypted_content`, `sender_public_key`, `room_id`, `sender_nickname`, dll) dalam dictionary `data` dengan `priority: HIGH` agar OS Android membangkitkan background handler tanpa menampilkan placeholder teks dari server.
- **Client-Side Background Decryption Task (`mobile/src/services/notificationBackgroundTask.ts`)**:
  - Mengimplementasikan background task `WUZZ_BACKGROUND_NOTIFICATION_DECRYPT` menggunakan `expo-task-manager` dan `expo-notifications`.
  - Mengambil `current_user_id` dan private key E2EE lokal dari SecureStore secara aman saat perangkat dalam kondisi background.
  - Menghitung symmetric key via ECDH + HKDF secara lokal, mendekripsi teks pesan, dan memposting notifikasi lokal ke Status Bar Android.
  - Menyiapkan fallback graceful (`"🔒 Pesan Baru (Terenkripsi)"`) jika kunci belum disinkronkan.
- **Penyimpanan Identitas Pengguna Lokal (`mobile/src/services/secureStorage.ts`, `mobile/src/context/AuthContext.tsx`)**:
  - Menyimpan `wuzz_current_user_id` di `SecureStore` saat login dan me-restore auth agar task background non-React context dapat menemukan keypair E2EE yang tepat.
- **Registrasi Background Task (`mobile/src/services/notificationService.ts`, `mobile/App.tsx`)**:
  - Memanggil `registerTaskAsync` saat perizinan notifikasi aktif dan mengimpor modul background task di level root `App.tsx`.

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`go test -v ./...` di `backend/`)**: **PASS 100%** (Termasuk `TestFCMv1PushProvider_Lifecycle` dengan validasi payload data-only).
- **Mobile TypeScript Gate (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **Frontend Next.js Build (`npm run build` di `frontend/`)**: **PASS 100%** (Next.js Turbopack 0 errors).

---

## 📱 Stabilitas Multi-Device, Device Eviction E2EE, dan Deteksi Perangkat React Native (27 September 2026)

### 1. Ringkasan Pengerjaan
- **Penyelarasan Deteksi Perangkat React Native Mobile (`backend/internal/api/auth_handler.go`, `backend/internal/ws/handler.go`, `frontend/app/chat/ProfileModal.tsx`, `frontend/app/login/DeviceLimitModal.tsx`)**:
  - Mengatasi label *"Browser on Unknown OS"* dengan mengenali User-Agent `WuzzChat-Mobile`, runtime `okhttp`, serta parameter query `platform=android` dan `name`.
  - Memetakan icon perangkat menjadi `📱` dan label menjadi `"Aplikasi WuzzChat di Android"` di seluruh panel web dan modal batas perangkat.
- **Header Canonical & Handshake Param Mobile (`mobile/src/api/client.ts`, `mobile/src/services/websocket.ts`)**:
  - Menambahkan header `User-Agent: WuzzChat-Mobile/1.0 (Android; Mobile; React-Native)` pada seluruh request REST API.
  - Menyertakan query parameter `platform` dan `name` saat inisiasi koneksi WebSocket.
- **Stabilitas Keyboard & Pencegahan Modal Flicker di Mobile (`mobile/src/screens/ChatScreen.tsx`, `mobile/src/components/ChatInputBar.tsx`, `mobile/src/context/AuthContext.tsx`)**:
  - Mencegah pop-up "Kunci Terdaftar" berkedip atau menutup keyboard saat mengetik di ruang obrolan.
  - Memperbaiki penanganan `KeyboardAvoidingView` dan padding dynamic safe-area.
- **Simulasi & Pengujian 3 Perangkat E2EE (`frontend/test-three-device-transfer-simulation.mjs`)**:
  - Menjalankan simulasi transfer akun multi-perangkat (Laptop 1 Web, Laptop 2 Web, HP Android React Native).
  - Membuktikan pertukaran kunci E2EE berjalan sukses dan perangkat lama otomatis ter-logout via Close Code 4001 (`SESSION_REPLACED`).

### 2. Bukti Pengujian Otomatis
- **Backend Unit & Integration Tests (`go test -v ./...` di `backend/`)**: **PASS 100%**.
- **Frontend Next.js Production Build (`npm run build` di `frontend/`)**: **PASS 100%** (Turbopack 0 errors).
- **Mobile TypeScript Gate (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **APK Packaging & Install (`./gradlew assembleRelease` & `adb install`)**: **BUILD SUCCESSFUL & INSTALLED**.

---

## 🔄 Sinkronisasi Routing Riwayat Multi-Device & Pola Trusted Device Mobile (27 September 2026)

### 1. Ringkasan Pengerjaan
- **Targeted WebSocket Room History Routing (`backend/internal/ws/hub.go`, `client.go`)**:
  - Memperbaiki pengiriman paket riwayat pesan (`sendRoomHistory`) agar dikirim langsung secara deterministik ke channel soket perangkat pemohon (`c.send`), bukan disebar ke peta `h.userClients` yang memiliki urutan iterasi Go map acak.
  - Memastikan skenario multi-device (Laptop Web & HP React Native terhubung bersamaan) menerima riwayat chat lengkap di HP tanpa paket tersasar ke Laptop.
  - Menambahkan test `TestHub_MultiDevice_RoomHistoryDeliveredToCorrectDevice` pada test suite backend Go.
- **Penyelarasan Arsitektur Trusted Device Mobile (`mobile/src/context/AuthContext.tsx`)**:
  - Menyamakan perilaku mobile dengan Frontend Next.js (IndexedDB): kunci E2EE lokal tidak dihapus saat logout normal (`clearSession`), melainkan tetap tersimpan aman di Android Keystore / iOS Keychain per `userId`.
  - Saat login ulang di perangkat yang sama, aplikasi memverifikasi kunci ke server, menerima HTTP 200 OK, dan langsung masuk ke beranda obrolan tanpa modal konfirmasi transfer/reset berulang kali.
  - Memastikan isolasi multi-user di satu HP tetap terjaga penuh via prefix `wuzz_e2ee_priv_${userId}`.
  - Membersihkan kunci usang secara otomatis jika terdeteksi konflik HTTP 409 (misal saat kunci di-reset dari perangkat lain).
- **Proteksi Penimpaan Kunci Publik Sepihak (`backend/internal/store/user_store.go`)**:
  - Pada `UpdatePublicKeyWithDevice`, jika kunci identik dengan kunci server (baik dari web atau mobile paska transfer/reconnect), izinkan tanpa konflik.
  - Jika kunci berbeda dan terdapat perangkat yang sedang aktif, wajib kembalikan `ErrKeyConflict` (HTTP 409) untuk mencegah penimpaan kunci sepihak tanpa verifikasi password.

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`go test -v ./...` di `backend/`)**: **PASS 100%** (Termasuk `TestHub_MultiDevice_RoomHistoryDeliveredToCorrectDevice`).
- **Frontend Next.js Production Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors).
- **Mobile TypeScript Gate (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).
- **APK Release Packaging & USB Install (`./gradlew assembleRelease` & `adb install`)**: **BUILD SUCCESSFUL & INSTALLED ke device 2706294010BA1U6W**.

---

## 📚 Restrukturisasi & Modularisasi Dokumentasi Proyek (27 September 2026)

### 1. Ringkasan Pengerjaan
- **Pemekaran Arsitektur Dokumentasi 3-Tingkat**:
  1. `docs/domains/`: Spesifikasi Domain Bisnis Vertikal DDD Bounded Contexts (`AUTH_SESSION`, `PROFILE_IDENTITY`, `MESSAGING_CHAT`, `GROUP_FORUM`, `MEDIA_LIFECYCLE`, `WEBRTC_CALLING`, `AI_MEMORY`, `MULTI_TENANT`, `NOTIFICATION_SYNC`).
  2. `docs/context/`: Panduan Konteks Teknis Platform Horizontal (`BACKEND`, `FRONTEND`, `MOBILE`, `MULTI_TENANT`, `AI_MEMORY`, `ARCHITECTURE`).
  3. `docs/progress/`: Log Riwayat Pengerjaan & Status per Domain (`BACKEND`, `FRONTEND`, `MOBILE`, `MULTI_TENANT`, `AI_MEMORY`).
- **Pembersihan Dokumen Usang/Redundan (-113 KB)**:
  - Menghapus 7 file usang: `PRD-websocket-chat-app.md`, `MODULAR_MONOLITH_DDD.md`, `ARCHITECTURE_AUDIT.md`, `DUAL_MODE_READINESS_AUDIT.md`, `HEADLESS_INTEGRATION_GUIDE.md`, `TENANT_ENGINE_MASTER_PLAN.md`, `GROUP_MEMORY_AI_SPEC.md`.
  - Mengalihkan seluruh referensi internal ke dokumen domain kanonikal baru.
- **Master Context Router (`PROMPT.md`)**:
  - Menyederhanakan `PROMPT.md` menjadi router ramping (~80 baris) dengan tabel pemetaan tugas ke spesifikasi domain, konteks platform, dan log progres.

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`go test -v ./...` di `backend/`)**: **PASS 100%**.
- **Frontend Next.js Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors).
- **Mobile TypeScript Gate (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).

---

## 🎨 Spesifikasi Desain Antarmuka Mobile: mobile/DESIGN.md (27 September 2026)

### 1. Ringkasan Pengerjaan
- **Penyusunan `mobile/DESIGN.md`**: Dokumen acuan kanonikal (*blueprint & living document*) untuk antarmuka React Native.
  - Skema warna JS object (`colors.ts`), token spacing, radius, dan elevasi/shadow multi-platform.
  - Aturan layout *WhatsApp Single-Screen Flow* (HomeScreen ⇄ ChatScreen) dan hirarki penanganan hardware back button.
  - Standar aksesibilitas dan ergonomi sentuh (minimal 44 × 44 dp), gestur swipe-to-reply, dan virtual keyboard resilience.
  - Spesifikasi blueprint komponen utama: `MessageBubble`, `ChatInputBar`, `VoiceNotePlayer`, dan `BottomSheetCard`.
- **Pembaruan Konteks**:
  - Memperbarui rujukan di `docs/context/MOBILE.md` dan `docs/progress/MOBILE.md`.
  - Mencatat keputusan arsitektur pada `docs/plans/active/DECISION_LOG.md` (DEC-044).

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`go test -v ./...` di `backend/`)**: **PASS 100%**.
- **Frontend Next.js Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors).
- **Mobile TypeScript Gate (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).

---

## ⚡ Milestone M-Mobile-8.17: Room Messages SWR Cache & Reverse Infinite Scroll (27 September 2026)

### 1. Ringkasan Pengerjaan
- **In-Memory Message Cache Layer (`MessageContext.tsx`)**:
  - Global cache state `messagesByRoom: Record<string, Message[]>`.
  - Stale-While-Revalidate (SWR): Membuka ruang obrolan `ChatScreen` menghasilkan render 0ms instan tanpa UI flicker atau spinner blocking jika pesan sudah ada di memori.
  - Rekonsiliasi E2EE: Mempertahankan teks pesan yang telah didekripsi sebelumnya saat riwayat baru disinkronkan di background (`DEC-015`).
  - Penanganan WebSocket stream terpusat untuk pesan baru, receipts (`read`/`delivered`), reaksi, edit, pin, dan hapus pesan.
- **Load Older Messages / Reverse Infinite Scroll**:
  - Backend: Menambahkan `GetRoomHistoryBefore` pada store (`sql.go`, `memory.go`), service, dan handler `GET /api/messages` dengan validasi keanggotaan percakapan.
  - Mobile: Integrasi deteksi scroll mendekati atas (`contentOffset.y <= 40`) dan fallback tombol/spinner di `ListHeaderComponent`.
  - Guard `isPrependingRef`: Mencegah scroll snapping otomatis ke bawah saat riwayat lama disisipkan di atas.

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`go test -v ./...` di `backend/`)**: **PASS 100%** (termasuk unit test baru `TestChatHandler_GetMessages`).
- **Frontend Next.js Build (`npm run build` di `frontend/`)**: **PASS 100%** (0 errors).
- **Mobile TypeScript Gate (`npx tsc --noEmit` di `mobile/`)**: **PASS 100%** (0 errors).

---

## ⚡ Milestone M-Mobile-8.16: Native Stack Navigation & Aurora Action Bottom Sheet (27 September 2026)

### 1. Ringkasan Pengerjaan
- **Native Stack Navigation (`@react-navigation/native-stack`)**:
  - Migrasi seluruh alur navigasi mobile di `mobile/App.tsx` ke `@react-navigation/native-stack` (`createNativeStackNavigator`).
  - Arsitektur stack modular, scalable, dan dinamis di `mobile/src/navigation/` (`types.ts`, `navigationRef.ts`, `AppNavigator.tsx`) untuk kemudahan penambahan/pengurangan rute layar di masa mendatang.
  - Animasi native 60fps (`slide_from_right`) dan gesture swipe-to-back native tanpa unmounting/re-render glitch.
  - Integrasi ref navigasi global untuk deep-link room invitation dan push notification cold-start/tap response.
  - Listener navigasi otomatis untuk foreground suppression notifikasi push (`notificationService.setActiveRoomId`).
- **Aurora Action Bottom Sheet (`BottomSheetModal.tsx`)**:
  - Komponen reusable `BottomSheetModal` & `ActionMenuItem` dengan animasi spring native slide-up, swipe-down to dismiss via `PanResponder`, dan tap backdrop dismiss.
  - Penataan ulang header `RecentChatsScreen.tsx`: Tombol menu terpadu `⋮` dan Avatar membuka Bottom Sheet (Buat Grup Baru, Tautkan Perangkat, Profil & E2EE, Notifikasi, dan Keluar Akun).
  - Safe area inset padding dinamis (`useSafeAreaInsets`) dan token kepatuhan Aurora Dark Mode.

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`go test -v ./internal/authz/...` di `backend/`)**: **PASS 100%** (0 errors).
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS 100%** (0 errors).

---

## ⚡ Bugfix: E2EE Auto-Decryption on Key Availability in ConversationContext (27 September 2026)

### 1. Ringkasan Pengerjaan
- **Masalah**: Pesan berstatus terenkripsi ("🔒 Pesan terenkripsi") muncul saat cold start pada daftar obrolan mobile karena `refreshConversations()` dieksekusi sebelum kunci privat E2EE selesai dimuat dari SecureStorage (`AuthContext`).
- **Solusi**: Penambahan `useEffect` re-process otomatis di `ConversationContext.tsx` yang memantau ketersediaan `e2eeKeyPair?.privateKeyHex`. Ketika kunci siap, percakapan yang masih mentah `e2ee:...` didekripsi ulang secara lokal (in-place) tanpa request jaringan tambahan.
- **Defensive Guards**: Proteksi bertingkat pada ketiadaan kunci privat (early return, try-catch, graceful fallback UI) tanpa menyebabkan runtime crash.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS 100%** (0 errors).

---

## ⚡ Milestone M-Mobile-8.18: Offline-First SQLite Storage, Anti-Blink Guard & Reverse Scroll Hardening (27 September 2026)

### 1. Ringkasan Pengerjaan
- **Offline-First Persistent Storage Layer (`expo-sqlite`)**:
  - Implementasi `sqliteStorage.ts` dengan WAL Mode (`PRAGMA journal_mode = WAL`) dan `PRAGMA synchronous = NORMAL` untuk proteksi thermal & baterai HP.
  - Skema tabel lokal `local_conversations` dan `local_messages` terisolasi per `user_id` dengan indeks performa tinggi.
  - Cache-first hydration pada `ConversationContext.tsx` dan `MessageContext.tsx` untuk rendering instan (< 50ms) saat aplikasi dibuka setelah cold-start / di-kill dari background.
- **Anti-Blink Decryption Guard & Infinite Re-render Breaker**:
  - Menghilangkan kedipan ikon gembok pada cold-start dengan Anti-Regression Guard pada daftar obrolan (`ConversationContext.tsx`).
  - Menstabilkan `hydrateRoomFromLocalDB` menggunakan `messagesByRoomRef` untuk memutus re-render loop tak hingga pada perangkat hasil transfer QR.
- **Reverse Infinite Scroll Hardening & Safe Reaction Normalization**:
  - Root cause crash `TypeError: undefined is not a function` di `MessageBubble.tsx`: Wire format mismatch di mana REST API `/api/messages` mengembalikan `reactions` berupa string JSON `"[]"`, yang menyebabkan `"[]".map(...)` melempar fatal exception.
  - Implementasi `normalizeReactions()` di `types.ts` dan integrasi menyeluruh di `MessageContext.tsx`, `MessageBubble.tsx`, dan `sqliteStorage.ts`.
  - Penambahan `maintainVisibleContentPosition={{ minIndexForVisible: 0 }}` dan pelindung posisi scroll (`isNearBottomRef`) di `ChatScreen.tsx` untuk mencegah layar melompat ke bawah saat membaca chat lama.
- **WhatsApp-Style Floating Scroll-to-Bottom Button (FAB)**:
  - Tombol bulat mengambang `↓` di pojok kanan bawah yang muncul otomatis saat user scroll ke atas > 300px.
  - Sekali tap langsung meluncur mulus ke pesan terbaru (`scrollToEnd({ animated: true })`).
  - Badge counter pesan baru yang bertambah jika ada chat masuk saat user sedang membaca riwayat lama di atas.

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`go test ./...` di `backend/`)**: **PASS 100%**.
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS 100%** (0 errors).
- **Mobile Release Build (`./gradlew assembleRelease`)**: **BUILD SUCCESSFUL in 32s**.
- **Mobile Device Installation**: **Success** terpasang di HP fisik via `adb install -r`.

---

## ⚡ Milestone M-Mobile-8.20: CallsHistoryScreen — Integrasi Riwayat Panggilan Real, Dialer & Soft Keyboard Clamping (27 September 2026)

### 1. Ringkasan Pengerjaan
- **Skema & SQLite CRUD Persistence (`mobile/src/services/sqliteStorage.ts`)**:
  - Implementasi tabel `local_call_logs` di database SQLite lokal:
    - Kolom: `id`, `user_id`, `peer_id`, `peer_username`, `peer_display_name`, `call_type`, `duration_seconds`, `created_at`, `status`.
    - Indeks teroptimasi: `idx_call_user_created ON local_call_logs(user_id, created_at DESC)`.
  - Helper functions: `saveCallRecord`, `getCallHistory`, `clearCallHistory`, `deleteCallRecord`, serta integrasi pada `clearUserCache(userId)` saat logout.
- **Sinkronisasi Lifecycle Panggilan di `CallContext.tsx`**:
  - Integrasi pencatatan otomatis riwayat panggilan (`incoming`, `outgoing`, `missed`) dengan penghitungan durasi aktif saat tersambung.
  - Single-Invocation Guard (`loggedCallIdRef`) untuk mencegah duplikasi pencatatan saat penutupan lokal dan WebSocket teardown.
  - Auto-Resolve Room ID pada `startCall`: mendukung inisiasi panggilan suara bermodalkan `peerId` langsung via `startDirectChat(peerId)`.
  - Global state management: `callHistory`, `isLoadingHistory`, `refreshCallHistory`, `deleteCallRecord`, `clearAllCallHistory`.
- **Pembaruan Layar Tab Panggilan (`CallsHistoryScreen.tsx`)**:
  - Hapus mock data `MOCK_CALLS`, konsumsi data riil SQLite lokal via `useCall()` terisolasi per `user.id`.
  - Pull-to-refresh (`RefreshControl`), empty state informatif, dialog konfirmasi panggilan balik saat tap, tombol callback 📞, dan long-press konfirmasi hapus catatan panggilan.
  - FAB bulat membuka BottomSheetModal Contact Picker & Dialer dengan pencarian debounced `/api/users/search` dan daftar kontak obrolan langsung.
- **Perbaikan Soft Keyboard Clamping (`BottomSheetModal.tsx`)**:
  - Menambahkan safe area top clamping (`paddingTop: Math.max(insets.top, 24) + spacing.lg`) pada kontainer modal root serta `maxHeight: '100%'` dan `flexShrink: 1` pada kartu modal agar saat keyboard software Android muncul, header modal dan kotak pencarian tidak terdorong melewati status bar.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS 100% (0 errors)**.
- **Mobile Release Build (`./gradlew assembleRelease`)**: **BUILD SUCCESSFUL in 34s**.
- **Mobile Device Installation (`adb install -r`)**: **Success** terpasang di perangkat fisik.
- **Frontend Turbopack Build (`npm run build`)**: **Compiled successfully (0 errors)**.
- **Backend Test Suite (`go test ./...`)**: **PASS 100%**.

---

## ⚡ Milestone M-Mobile-8.22: Instant 0ms Group Chat Rendering via SWR & SQLite Local Hydration (28 September 2026)

### 1. Ringkasan Pengerjaan
- **Identifikasi Keanggotaan Terverifikasi (`isKnownGroupMember` di `ChatScreen.tsx`)**:
  - Deteksi apakah grup obrolan yang dibuka sudah ada di daftar percakapan aktif pengguna via `conversation.my_role`, `conversation.last_message !== undefined`, `conversation.unread_count !== undefined`, `conversation.updated_at`, atau ketersediaan pesan lokal di memori `messages.length > 0`.
- **Non-Blocking SWR Initialization (`isVerifyingGroup = false`)**:
  - Mengeliminasi full-screen blocking spinner `ActivityIndicator` saat membuka grup yang sudah ada di lokal. Linimasa chat langsung tampil seketika (0ms) dari memori atau database SQLite lokal (`hydrateRoomFromLocalDB`).
- **Background Sync & Resilient Offline View**:
  - `groupsApi.getGroupDetails(roomId)` dan WebSocket `joinRoom` berjalan di latar belakang secara non-blocking.
  - Memperkuat ketahanan offline: jika jaringan lambat atau terputus, pengguna tetap bisa membaca riwayat pesan offline tanpa interupsi `Alert.alert` atau `onBack()` otomatis.
  - Proteksi otorisasi DEC-012 (Preview grup publik) dan DEC-013 (403 Forbidden Shield) tetap aktif 100% untuk tautan langsung grup eksternal yang belum diikuti.
- **Dokumentasi Roadmap Retensi Penyimpanan (M-Mobile-8.23)**:
  - Pencatatan kebijakan retensi penyimpanan lokal SQLite: RAM capping (`MAX_CACHED_MESSAGES_PER_ROOM = 500`), disk retention cap (500–1.000 pesan per room), auto-pruning saat sync, tombol pembersih cache di halaman Settings, dan `PRAGMA auto_vacuum = INCREMENTAL;`.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS 100% (0 errors)**.
- **Backend Test Suite (`go test ./...`)**: **PASS 100%**.
- **Frontend Turbopack Build (`npm run build`)**: **Compiled successfully (0 errors)**.

---

## 📱 Milestone M-Mobile-8.21: SettingsScreen Modals & Interactive Settings + Direct Call Activation (28 September 2026)

### 1. Ringkasan Pengerjaan
- **Pembersihan Seluruh Placeholder di SettingsScreen (`SettingsScreen.tsx`)**:
  - **Perangkat Tertaut**: Terhubung langsung ke `DeviceTransferModal` (dukungan generate QR code dinamis, camera scan via `CameraQRScannerModal`, dan token input manual).
  - **Kunci & Keamanan E2EE**: Implementasi `E2EEKeyModal.tsx` dengan status hardware Android Keystore, spesifikasi kriptografi (ECDH NIST P-256 + AES-256-GCM + HKDF), sidik jari 8-blok dengan salin clipboard, dan QR code identitas profil.
  - **Penyimpanan & Data**: Section baru "Penyimpanan & Data" dan modal `StorageSettingsModal.tsx` untuk menghitung kapasitas lokal SQLite (`getStorageStats`), memantau file cache media (`FileSystem.cacheDirectory`), serta menyediakan tombol pembersih cache pesan (`clearMessageCacheOnly`) dan cache media yang aman.
  - **Notifikasi & Suara**: Terhubung langsung ke `NotificationSettingsModal` (toggle FCM v1, indikator status OS Android, tombol tes alert).
  - **Edit Profil**: Implementasi `EditProfileModal.tsx` untuk mengubah Display Name akun secara real-time via `PUT /api/auth/profile` dan sinkronisasi `updateCurrentUser` di `AuthContext`.
- **Aktivasi Langsung Panggilan Suara dari Info Kontak (`ContactInfoModal.tsx`)**:
  - Mengeliminasi placeholder alert *"Panggilan suara terenkripsi ... akan segera hadir"*.
  - Mengintegrasikan `useCall().startCall(...)` dengan room binding dari `ChatScreen.tsx`, sehingga mengetuk ikon 📞 di profil kontak langsung memicu panggilan suara WebRTC.
- **Pembersihan Komprehensif String Placeholder**:
  - Pencarian global memverifikasi teks *"segera hadir"* kini **0 (nihil)** di seluruh codebase `mobile/src/`.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.
- **Backend Test Suite (`go test ./...`)**: **PASS 100%**.
- **Frontend Turbopack Build (`npm run build`)**: **Compiled successfully (0 errors)**.
- **Standalone Android Release APK (`./gradlew assembleRelease`)**: **BUILD SUCCESSFUL**.
- **Instalasi Perangkat (`adb install -r`)**: **Success**.

---

## 📱 Milestone M-Mobile-8.23: In-Chat Search Hardening & Navigation Stability (28 September 2026)

### 1. Ringkasan Pengerjaan
- **Penyelesaian Akar Masalah Pencarian E2EE (*Client-Side Search*)**:
  - Mengubah arsitektur pencarian dalam obrolan di `mobile/src/screens/ChatScreen.tsx` dari REST API server-side (`messagesApi.searchMessages`) menjadi client-side in-memory search instan (0ms) pada pesan terdekripsi `messages`.
  - Database backend menyimpan ciphertext E2EE sehingga pencarian SQL server selalu mengembalikan 0 hasil; pencarian lokal menyelesaikan masalah ini secara tuntas sesuai pola WhatsApp dan Signal.
  - Mendukung pencarian isi pesan (`m.content`) dan nama berkas dokumen (`m.file_name`).
- **Stabilisasi Layout Bilah Pencarian & Pengalaman Mengetik**:
  - Menghilangkan layout shift drastis: `searchNavCol` kini selalu terpasang dengan dimensi stabil, mencegah `TextInput` menyusut/melebar yang sebelumnya memicu keyboard flicker dan kursor melompat di Android.
  - Menambahkan atribut keyboard: `autoCapitalize="none"`, `returnKeyType="search"`, dan handler `onSubmitEditing`.
- **Perbaikan Navigasi Tombol Panah ▲ dan ▼**:
  - Tombol tetap aktif saat terdapat 1 hasil pencarian (`disabled={searchResults.length === 0}`), memungkinkan pengguna melompat ke pesan yang dicari dari posisi scroll manapun.
  - Menggunakan referensi sinkron `currentSearchIndexRef` dan `searchResultsRef` untuk mencegah stale state saat tombol ditekan cepat secara beruntun.
  - Menghilangkan race condition `onContentSizeChange` yang sebelumnya memicu `scrollToEnd()` dan menarik scroll kembali ke bawah saat tombol `▲` ditekan.
  - Implementasi 2-step retry pada `onScrollToIndexFailed` di FlatList dengan `info.averageItemLength` dan delay pengukuran.
  - Integrasi listener `BackHandler` Android untuk menutup bilah pencarian terlebih dahulu sebelum meninggalkan ruang obrolan.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.
- **Frontend Turbopack Build (`npm run build`)**: **Compiled successfully (0 errors)**.
- **Backend Test Suite (`go test ./...`)**: **PASS 100%**.
- **Standalone Android Release APK (`./gradlew assembleRelease`)**: **BUILD SUCCESSFUL**.
- **Instalasi Perangkat (`adb install -r`)**: **Success**.

---

## ⚡ Milestone M-Mobile-8.22: Modifikasi Identitas Aplikasi 'WuzzChat' & Android Adaptive/Mipmap Icons (28 September 2026)

### 1. Ringkasan Pengerjaan
- **Sinkronisasi Identitas Nama 'WuzzChat' (Tanpa Spasi)**:
  - `mobile/app.json`: Mengubah properti `"name"` dari `"Wuzz Chat"` menjadi `"WuzzChat"`.
  - `mobile/android/app/src/main/res/values/strings.xml`: Memperbarui `<string name="app_name">WuzzChat</string>` untuk build Android native.
- **Implementasi Desain Ikon Aplikasi Baru**:
  - Mengadopsi logo resmi berlatar belakang biru pekat (`#0462E8`), double chat bubble putih berbentuk W, dan aksen petir kuning di tengah.
  - `mobile/android/app/src/main/res/values/colors.xml`: Menyesuaikan `<color name="iconBackground">#0462E8</color>`.
  - Skalasi presisi foreground adaptif di dalam **safe zone 66dp** (~61.1% dari kanvas 108dp) agar elemen gelembung chat dan petir tidak terpotong oleh launcher berbingkai lingkaran (Google Pixel), squircle (Samsung OneUI), maupun rounded rect (Xiaomi/Oppo).
- **Generate Asset Bundle Komprehensif**:
  - Layer Expo (`mobile/assets/`): `icon.png` (1024x1024), `favicon.png` (48x48), `android-icon-background.png` (512x512), `android-icon-foreground.png` (512x512), `android-icon-monochrome.png` (432x432 untuk Android 13+ Themed Icons), dan `splash-icon.png` (1024x1024).
  - Layer Native Android (`mobile/android/app/src/main/res/`): 25 file `.webp` di seluruh densitas layar (`mdpi`, `hdpi`, `xhdpi`, `xxhdpi`, `xxxhdpi`) untuk `ic_launcher`, `ic_launcher_round`, `ic_launcher_background`, `ic_launcher_foreground`, dan `ic_launcher_monochrome`. Serta `splashscreen_logo.png` di seluruh folder `drawable-*`.

### 2. Bukti Pengujian Otomatis
- **Verifikasi Asset & Metadata Script**: **LULUS 100%** (seluruh 25 mipmap, 6 asset Expo, dan validasi XML/JSON).
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.
- **Frontend Turbopack Build (`npm run build`)**: **Compiled successfully (0 errors)**.
- **Backend Test Suite (`go test ./...`)**: **PASS 100%**.
- **Standalone Android Release APK (`./gradlew assembleRelease`)**: **BUILD SUCCESSFUL in 15s**.
- **Instalasi Perangkat (`adb install -r`)**: **Success (Performing Streamed Install -> Success)** terpasang dan teruji di HP fisik.

---

## 📱 Milestone M-Mobile-8.24: Device Limit Selection Modal & Custom Kick Device on 409 Conflict (28 September 2026)

### 1. Ringkasan Pengerjaan
- **Ekspansi REST API Client & Types (`mobile/src/api/types.ts` & `client.ts`)**:
  - Menambahkan tipe `ActiveDeviceItem` (`id`, `name`, `platform`, `user_agent`, `last_seen_at`, `created_at`).
  - Memperluas `ApiError` agar menyimpan data `active_devices` yang dikembalikan dari respons HTTP 409 `DEVICE_LIMIT_REACHED`.
- **Implementasi Komponen `DeviceLimitModal.tsx` (`mobile/src/components/DeviceLimitModal.tsx`)**:
  - Modal interaktif React Native yang dirancang selaras dengan `frontend/app/login/DeviceLimitModal.tsx` dan Design System WuzzChat:
    - User-agent parser (`parseUserAgent`) untuk deteksi platform dan ikon perangkat (📱/💻/🖥️/🐧).
    - Format keaktifan perangkat (`formatRelativeTime`).
    - Badge indikator "Paling Lama" pada perangkat tertua (default seleksi FIFO).
    - Pilihan radio button / tap item seleksi untuk menentukan spesifik perangkat mana yang ingin dikeluarkan.
    - Tombol "Batal" dan "Keluarkan & Masuk" dengan indikator status loading.
- **Integrasi LoginScreen (`mobile/src/screens/LoginScreen.tsx`)**:
  - Menggantikan dialog pop-up `Alert.alert` biner dengan `DeviceLimitModal`.
  - Mengirim parameter `{ confirm_override: true, kick_device_id: selectedId }` ke endpoint login backend, memungkinkan pengguna secara fleksibel menentukan perangkat yang ingin di-kick alih-alih selalu otomatis menendang perangkat terlama.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.
- **Frontend Turbopack Build (`npm run build`)**: **Compiled successfully (0 errors)**.
- **Backend Test Suite (`go test ./...`)**: **PASS 100%**.

---

## 📱 Milestone M-Mobile-8.26: Optimasi Biner Release APK & AAB Android (R8, Resource Shrinking & ABI Splits) (28 September 2026)

### 1. Ringkasan Pengerjaan
- **Penyusutan Ukuran APK Ekstrem (-68.8% s/d -76.8%)**:
  - Memangkas ukuran APK rilis dari **151 MB** menjadi **47 MB** (`app-arm64-v8a-release.apk`) dan **35 MB** (`app-armeabi-v7a-release.apk`).
- **R8 Code Minifier & Tree-Shaking**:
  - Mengaktifkan `android.enableMinifyInReleaseBuilds=true` memangkas ukuran uncompressed DEX sebesar **58.6%** (dari 38.37 MB ke 15.89 MB) dan mengurangi multidex dari 4 ke 3 file.
- **Resource Shrinking & Clean ProGuard Rules**:
  - Mengaktifkan `android.enableShrinkResourcesInReleaseBuilds=true` dan menambahkan keep-rules proteksi di `proguard-rules.pro` untuk `org.webrtc.**`, `expo.modules.**`, dan JNI native methods.
- **ABI Splits Terpisah untuk Arsitektur Fisik**:
  - Konfigurasi `splits.abi` dengan `include "armeabi-v7a", "arm64-v8a"`, membuang total ~74 MB native library emulator Intel PC (`x86` dan `x86_64`).
- **Expo Config Plugin Terintegrasi (`mobile/plugins/withAndroidReleaseOptimization.js` & `mobile/app.json`)**:
  - Menjaga konfigurasi R8, ProGuard, dan ABI Splits tetap persisten terhadap `npx expo prebuild`.
- **Dukungan Build Google Play Store (Single AAB Bundle)**:
  - Conditional task guard yang memastikan `./gradlew bundleRelease` menghasilkan tepat **1 file `app-release.aab`** utuh (50 MB) siap upload ke Play Console.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.
- **Gradle Release APK Build (`./gradlew assembleRelease`)**: **BUILD SUCCESSFUL**.
- **Gradle Release AAB Bundle (`./gradlew bundleRelease`)**: **BUILD SUCCESSFUL**.

---

## 📱 Milestone M-Mobile-8.27: Mobile Instant Unread Reset & Return-to-Home Sync (28 September 2026)

### 1. Ringkasan Pengerjaan
- **Optimistic Unread Reset (`mobile/src/context/ConversationContext.tsx`)**:
  - Menambahkan method `markConversationAsRead(roomId)` untuk langsung mereset state lokal `unread_count` menjadi 0 seketika saat room obrolan ditekan atau dibuka (0ms latency).
  - Melacak `activeRoomId` di context agar pesan incoming di background/foreground tidak menimpa unread badge saat pengguna sedang berada di dalam room tersebut.
- **SQLite Local Storage Sync (`mobile/src/services/sqliteStorage.ts`)**:
  - Menambahkan fungsi `updateStoredConversationUnread(userId, roomId, unreadCount = 0)` untuk memastikan persistensi lokal di tabel `local_conversations` (kolom `unread_count` dan payload `raw_json`) tetap sinkron saat aplikasi dimatikan/cold start.
- **REST Fallback Receipt Update (`mobile/src/api/messages.ts`)**:
  - Menambahkan fungsi `updateReceipt(roomId, status, messageId)` sebagai fallback tangguh pengiriman status tanda terima (`read`) ke backend melalui endpoint `PUT /api/messages/receipt`.
- **Seamless Return-to-Home Synchronization (`mobile/src/screens/RecentChatsScreen.tsx` & `ChatScreen.tsx`)**:
  - Mengintegrasikan `useFocusEffect` pada `RecentChatsScreen` agar saat pengguna menekan tombol `← Back` dari obrolan, layar Home secara senyap melakukan revalidasi daftar obrolan (`refreshConversations(true)`).
  - Memastikan badge unread pada tab navigation dan daftar percakapan langsung bersih tanpa perlu refresh manual.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.
- **Frontend Turbopack Build (`npm run build`)**: **Compiled successfully (0 errors)**.
- **Backend Test Suite (`go test ./...`)**: **PASS 100%**.

---

## 📱 Milestone M-Mobile-8.28: Android Status Bar Notification Icon, Instant Decrypt & Anti-Loop Sync (28 September 2026)

### 1. Ringkasan Pengerjaan
- **Small Notification Icon Status Bar Android (DEC-016)**:
  - Mengganti template logo Expo default lama dengan siluet resmi WuzzChat monokromatik (`#FFFFFF` dengan alpha channel transparan) berukuran 512x512 di `mobile/assets/notification-icon.png`.
  - Meregenerasi seluruh file resource native Android di `mobile/android/app/src/main/res/drawable-*/notification_icon.png` (`mdpi`, `hdpi`, `xhdpi`, `xxhdpi`, `xxxhdpi`).
  - Menyelaraskan warna aksen notifikasi di `mobile/app.json`, `colors.xml`, `notificationService.ts`, dan `notificationBackgroundTask.ts` dari hijau `#10B981` menjadi biru brand WuzzChat `#0462E8`.
- **Multi-Tenant DM Peer ID Parsing (`extractDMPeerId`) (DEC-017)**:
  - Menyelesaikan bug pesan tertahan di status `Pesan terenkripsi (sedang menyinkronkan kunci...)` saat chat dibuka dari notifikasi bar.
  - Menambahkan helper `extractDMPeerId` di `mobile/src/services/crypto.ts` untuk mengabaikan prefix tenant (`default`) pada format `dm_<tenant>_<userA>_<userB>` dan mengekstrak UUID user lawan bicara secara presisi.
  - Memperbarui `ChatScreen.tsx`, `MessageContext.tsx`, dan `ConversationContext.tsx` untuk menggunakan `extractDMPeerId`.
- **Enriched Notification Tap Navigation & Anti-Loop Guard (DEC-018)**:
  - Memperluas `extractTargetRoom` di `notificationService.ts` untuk menyertakan `senderPublicKey`.
  - Memperkaya `handleTargetNavigation` di `mobile/App.tsx` untuk memprioritaskan percakapan yang sudah tersimpan di cache atau menyertakan `peer_id` dan `peer_public_key` langsung dari paket notifikasi FCM.
  - Menambahkan guard `handledResponseIdentifiers` Set di `notificationService.ts` untuk memastikan respons notifikasi hanya dieksekusi 1 kali seumur sesi.
  - Menggunakan `conversationsRef` dan `userRef` di `App.tsx` untuk mendecouple state `conversations` dari dependency array effect notifikasi, mencegah loop auto-redirect saat tombol `← Back` ditekan.

### 2. Bukti Pengujian Otomatis
- **Visual & Pixel Validation**: Mode RGBA, 100% pure white (`#FFFFFF`) dengan anti-aliased alpha transparan di seluruh 6 file PNG ikon (`non_white_count=0`).
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.
- **Frontend Turbopack Build (`npm run build`)**: **Compiled successfully (0 errors)**.
- **Backend Test Suite (`go test ./...`)**: **PASS 100%**.

---

## 📱 Milestone M-Mobile-8.29: SQLite Storage Retention Cap, Cache Pruning & Auto-Vacuum (28 September 2026)

### 1. Ringkasan Pengerjaan
- **SQLite Incremental Auto-Vacuum Configuration (`sqliteStorage.ts`)**:
  - Mengonfigurasi `PRAGMA auto_vacuum = INCREMENTAL;` pada inisialisasi basis data `getDatabase()` bersama `PRAGMA journal_mode = WAL;` dan `PRAGMA synchronous = NORMAL;`.
  - Menerapkan pemanggilan `PRAGMA incremental_vacuum;` (dengan fallback aman ke `VACUUM;`) pada fungsi pembersihan cache `clearMessageCacheOnly` dan proses pruning agar blok memori fisik yang kosong dikembalikan secara langsung ke sistem operasi Android/iOS.
- **Storage Retention Capping (500 Pesan per Room) (`sqliteStorage.ts`)**:
  - Menetapkan konstanta `MAX_LOCAL_MESSAGES_PER_ROOM = 500`.
  - Mengimplementasikan fungsi `pruneRoomMessages(userId, roomId, keepLimit)` dengan query `DELETE ... WHERE id NOT IN (SELECT id ... ORDER BY created_at DESC LIMIT ?)` yang memanfaatkan composite index `idx_msg_user_room_created`.
  - Mengembalikan jumlah baris yang dibersihkan (`changes`) dan secara otomatis menjalankan `incremental_vacuum` jika ada baris pesan yang dihapus.
- **Silent Non-Blocking Background Integration (`sqliteStorage.ts` & `MessageContext.tsx`)**:
  - Mengintegrasikan pembersihan auto-pruning pada penyimpanan batch `saveStoredMessages` dan hidrasi room obrolan dari SQLite `hydrateRoomFromLocalDB`.
  - Memastikan proses pruning berjalan sepenuhnya asinkron (`.catch(() => {})`) tanpa memblokir thread UI, mempertahankan state memori aktif `messagesByRoom` (maksimal 500 pesan), dan tidak mengganggu pagination pesan lama (*reverse infinite scroll* via REST API).
- **Pembaruan UI & Kebijakan Retensi (`StorageSettingsModal.tsx`)**:
  - Menambahkan kartu visual kebijakan retensi otomatis 500 pesan terbaru per room dengan gaya Aurora Dark Mode.
  - Memastikan tombol *"Bersihkan Cache Pesan"* menjalankan pembersihan tuntas dan memicu incremental vacuum serta sinkronisasi ulang statistik penyimpanan.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.
- **Frontend Turbopack Build (`npm run build`)**: **Compiled successfully (0 errors)**.
- **Backend Test Suite (`go test -v ./...`)**: **PASS 100%**.

---

## 📱 Milestone M-Mobile-8.30: Interactive Media Viewer (Pinch-to-Zoom) & Room Media Gallery (28 September 2026)

### 1. Ringkasan Pengerjaan
- **Fullscreen Interactive Media Viewer (`MediaViewerModal.tsx`)**:
  - Mengembangkan modal penampil media interaktif fullscreen dengan latar belakang hitam pekat (`rgba(0,0,0,0.95)`).
  - Mendukung gesture **Pinch-to-Zoom** (skala dinamis hingga 4x) dan **Pan 2D** mulus menggunakan `PanResponder` dan multi-touch tracking cross-platform (Android & iOS).
  - Mendukung **Double-Tap Zoom Toggle** (1x <-> 2.5x) dengan spring physics.
  - Mendukung **Swipe-Down to Dismiss** dengan deteksi kecepatan/jarak vertikal dan tombol tutup `✕` yang presisi.
  - Fitur **Cinematic Mode** (fade header dan caption footer pada tap tunggal).
  - Tombol aksi native share menggunakan `Share.share` dari React Native.
- **Integrasi Thumbnail Media di Obrolan (`MessageBubble.tsx`)**:
  - Menghubungkan tap thumbnail gambar secara instan ke `MediaViewerModal` menggantikan lightbox modal sederhana terdahulu.
  - Fallback visual terkelola jika gambar masih dalam proses unduh atau gagal dimuat.
- **Query Khusus Media di SQLite (`sqliteStorage.ts`)**:
  - Mengimplementasikan `getRoomMediaMessages(userId, roomId, mediaType?)` untuk mengambil pesan dengan `media_url` atau `local_media_uri` terurut `created_at DESC`.
  - Menambahkan composite index `idx_msg_user_room_media ON local_messages(user_id, room_id, type, created_at DESC)` untuk optimasi query media berkecepatan tinggi.
- **Conversation Media & Document Gallery (`ChatMediaGalleryModal.tsx`)**:
  - Menyediakan tab switcher terpadu: **Media (Foto & Video)** dalam 3-column grid dengan badge video dan **Dokumen / Berkas** dalam format list informatif dengan ukuran berkas, tanggal, dan tombol aksi share.
  - Tapping item di galeri langsung membuka `MediaViewerModal`.
- **Integrasi Terpadu UI Akses Galeri**:
  - Tombol aksi `🖼️` di header `ChatScreen.tsx`.
  - Kartu navigasi *"Media & Berkas"* di `ContactInfoModal.tsx`.
  - Kartu aksi *"Media & Berkas Grup"* di `GroupInfoScreen.tsx`.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.
- **Frontend Turbopack Build (`npm run build`)**: **Compiled successfully (0 errors)**.
- **Backend Test Suite (`go test ./...`)**: **PASS 100%**.

---

## 🛠️ Milestone 8.31: Fix WebSocket Closed Channel Panic & Room Reconnect Loop (28 September 2026)

### 1. Ringkasan Pengerjaan
- **Backend Channel Protection & Thread-Safety (`backend/internal/ws/client.go` & `hub.go`)**:
  - Mengimplementasikan `sendMu sync.Mutex` dan `closed bool` pada `Client` struct, serta method `SafeSend(msg Message) bool`, `CloseSend()`, dan `IsClosed() bool`.
  - Mengganti seluruh operasi raw send channel (`c.send <- msg` dan `target.send <- msg`) di `hub.go` dan `client.go` dengan `SafeSend` untuk menjamin tidak pernah terjadi `panic: send on closed channel`.
  - Memperbaiki `Unregister`, `JoinRoom`, dan `Register`: membersihkan client dari SEMUA room di `h.rooms` saat client berpindah atau terputus, mencegah timbulnya *zombie client pointer* di dalam room.
  - Menghapus penugasan prematur `c.RoomID = targetRoom` di `client.go` sebelum `JoinRoom` dieksekusi agar `oldRoomID` dapat terdeteksi dan dibersihkan secara benar.
  - Menambahkan unit test `TestHub_NoPanicOnClosedClientInRoomAndProperRoomCleanup` di `backend/internal/ws/hub_test.go`.
- **Frontend WebSocket Lifecycle Stabilization (`frontend/app/chat/page.tsx`)**:
  - Memutus dependensi `resolvePeerKeyAndDecrypt` dari `useEffect` inisialisasi WebSocket menggunakan `resolvePeerKeyAndDecryptRef`. WebSocket kini tetap persisten (Single Connection Lifecycle) saat user berganti-ganti chat room.
  - Memperluas parsing ID percakapan direct message untuk mendukung format multi-tenant (`dm_<tenant>_<userA>_<userB>`).

### 2. Bukti Pengujian Otomatis
- **Frontend Turbopack Build (`cd frontend && npm run build`)**: **Compiled successfully (0 errors, 0 warnings)**.
- **Backend Test Suite (`cd backend && go test ./...`)**: **PASS 100%**.

---

## 🛠️ Perbaikan UI Quoted Reply Sender & Anti-UUID Leak (29 September 2026)

### 1. Ringkasan Pengerjaan
- **Mobile Quoted Reply Banner (`mobile/src/components/ChatInputBar.tsx`)**:
  - Menambahkan prop `replySenderName?: string` ke `ChatInputBarProps`.
  - Mengeliminasi pembacaan keliru terhadap `replyTo.from` (yang berisi User ID UUID pengirim).
  - Menambahkan guard regex anti-UUID agar string identifier mentah tidak pernah bocor ke tampilan pengguna.
- **Mobile Chat Screen Resolution (`mobile/src/screens/ChatScreen.tsx`)**:
  - Mengimplementasikan helper `getMessageSenderName`: mengembalikan `"Anda"` untuk pesan sendiri, nama lawan bicara (`title`) untuk obrolan 1-on-1, atau nama anggota non-UUID untuk obrolan grup.
  - Mengoper `replySenderName` ke `ChatInputBar`.
  - Memperbaiki payload `reply_to` saat pengiriman teks & audio agar data tersimpan di backend selalu bersih dari UUID.
- **Mobile Bubble Quoted Card (`mobile/src/components/MessageBubble.tsx`)**:
  - Menambahkan regex filter anti-UUID pada tampilan nama pengirim di kartu pesan kutipan.
- **Web Frontend Consistency (`frontend/app/chat/MessageInput.tsx`)**:
  - Menyesuaikan banner preview agar menampilkan `"Membalas ke Anda"` saat membalas pesan sendiri.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.
- **Android APK Build & Install (`cd mobile/android && ./gradlew assembleRelease && adb install`)**: **BUILD SUCCESSFUL (1m 10s), Streamed Install Success**.
- **Frontend Turbopack Build (`cd frontend && npm run build`)**: **Compiled successfully (0 errors)**.
- **Backend Test Suite (`cd backend && go test ./...`)**: **PASS 100%**.

---

## 🛠️ Perbaikan Force Close Tab Dokumen pada ChatMediaGalleryModal (29 September 2026)

### 1. Ringkasan Pengerjaan
- **Pencegahan Invariant Violation React Native (`mobile/src/components/ChatMediaGalleryModal.tsx`)**:
  - Menetapkan `key="gallery-media-grid"` pada FlatList Media (3 kolom) dan `key="gallery-files-list"` pada FlatList Dokumen (1 kolom) untuk mencegah mutasi `numColumns` on-the-fly yang memicu force close saat berpindah tab.
  - Memperkuat `keyExtractor` dengan fallback `media_${index}` dan `file_${index}` untuk memastikan integritas string key di seluruh kondisi data.
  - Memvalidasi `formatFileSize` untuk data non-numeric/NaN dan `formatDate` dengan pengecekan `isNaN(d.getTime())` sebelum formatting tanggal.
  - Menjadikan seluruh card dokumen dapat disentuh (`TouchableOpacity`) dengan feedback visual saat ditekan.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.
- **Frontend Turbopack Build (`cd frontend && npm run build`)**: **Compiled successfully (0 errors)**.
- **Backend Test Suite (`cd backend && go test ./...`)**: **PASS 100%**.

---

## 📦 Multi-Device Media Sharing: 24-Hour Grace Period Retention (29 September 2026)

### 1. Ringkasan Pengerjaan & Keputusan Arsitektur (`DEC-036`)
- **Penyelesaian Masalah Media Multi-Device (DM 1-on-1)**:
  - Pada arsitektur Store-and-Forward sebelumnya, konfirmasi unduhan (`POST /api/media/ack`) langsung memicu penghapusan fisik file dari Supabase Storage secara instan (0ms). Akibatnya, saat akun penerima memiliki lebih dari 1 perangkat aktif (Web & Mobile), perangkat kedua yang baru dibuka mendapatkan respon HTTP 404 dan tidak dapat melihat media.
  - Mengubah logika `AcknowledgeMediaDownload` di `backend/internal/store/sql.go` dan `backend/internal/store/memory.go`: panggilan ACK pada DM kini memperbarui status menjadi `media_status = 'downloaded'` dan mengembalikan `canDelete = false`, membiarkan file fisik tetap aman di server storage.
- **Pembersihan Otomatis Pasca-24 Jam oleh PurgeWorker**:
  - Menetapkan masa tenggang (*Grace Period*) 24 jam (`MEDIA_RETENTION_DAYS = 1`) di `backend/internal/shared/config/config.go`.
  - Memperbarui query `GetExpiredMediaMessages` agar memindai status `'active'` maupun `'downloaded'`, sehingga file fisik tetap dibersihkan tuntas setelah 24 jam untuk menjaga biaya storage server tetap $0 long-term cost.
  - Memperbarui rangkaian pengujian unit dan E2E di `media_handler_test.go`, `chat_and_media_e2e_test.go`, `purge_worker_test.go`, dan `config_test.go`.

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`cd backend && go test -v ./...`)**: **PASS 100%**.
- **Frontend Turbopack Build (`cd frontend && npm run build`)**: **Compiled successfully (0 errors)**.
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.

---

## 📞 WebRTC Background Call Push Notification & Cold Start Integration (29 September 2026)

### 1. Ringkasan Pengerjaan
- **Penyelesaian Masalah Panggilan Saat Aplikasi Mobile Ditutup / Background**:
  - Sebelumnya, signaling WebRTC (`TypeCallOffer`) hanya dialirkan via WebSocket aktif tanpa mekanisme push notification. Jika aplikasi penerima berada di *background* atau dalam keadaan *killed*, perangkat penerima tidak berdering dan panggilan tidak terhubung.
- **Backend Go (`backend/internal/push/` & `backend/internal/ws/`)**:
  - Mengimplementasikan `NotifyIncomingCall` dan `NotifyCallCancelled` pada `push.Service` dengan payload berprioritas tinggi (`priority: "HIGH"`) FCM v1 data-only.
  - Memasang pengaman **Anti-Spam / Cooldown** (debounce 5 detik per room) dan **Payload Size Guard** (< 3500 bytes) agar memenuhi batas 4KB FCM.
  - Mengintegrasikan deteksi offline pada `TypeCallOffer` dan `TypeCallEnd` di `backend/internal/ws/hub.go` `BroadcastRoom`.
  - Menambahkan unit test `TestNotifyIncomingCall` dan `TestNotifyCallCancelled` di `backend/internal/push/push_test.go`.
- **Mobile React Native Expo (`mobile/`)**:
  - Menambahkan Android Notification Channel khusus panggilan: `CALL_NOTIFICATION_CHANNEL_ID = 'wuzz_chat_calls'` dengan `importance: MAX`, getaran berulang, dan sound dering.
  - Menambahkan penanganan `call_incoming` dan `call_cancelled` di `mobile/src/services/notificationBackgroundTask.ts`.
  - Menambahkan metode `ensureConnected` di `mobile/src/services/websocket.ts` untuk stabilitas koneksi soket saat aplikasi dibangunkan dari *cold start*.
  - Menambahkan metode `triggerIncomingCall` di `mobile/src/context/CallContext.tsx` dan mengintegrasikannya dengan listener notifikasi di `mobile/App.tsx`.

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`cd backend && go test ./...`)**: **PASS 100%**.
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.
- **Android APK Build & Install (`cd mobile/android && ./gradlew assembleRelease && adb install`)**: **BUILD SUCCESSFUL, Streamed Install Success**.

---

## 📞 Multi-Device WebRTC Calling, Simultaneous Answer Race Condition Guard & E2E Validation (29 September 2026)

### 1. Ringkasan Pengerjaan
- **Penyelesaian Masalah Multi-Device Panggilan Masuk**:
  - Ketika User B login di 2 perangkat mobile yang sama-sama running on background, panggilan masuk dari User A (Frontend Web) membunyikan nada dering FCM di KEDUA perangkat secara bersamaan.
  - Jika salah satu perangkat menolak (`call_reject`), User A di Web langsung menerima sinyal penolakan seketika, dan perangkat kedua otomatis menerima silent push `call_cancelled` untuk menghentikan dering.
  - Jika salah satu perangkat mengangkat (`call_answer`), audio dua arah WebRTC terhubung dengan User A, dan perangkat kedua otomatis berhenti berdering (notifikasi di-dismiss).
- **Proteksi Race Condition Jawaban Simultan (DEC-M34)**:
  - Mengimplementasikan `ActiveCallState` in-memory dengan mutex terisolasi `activeCallsMu` di `backend/internal/ws/hub.go`.
  - Mengunci status panggilan saat `TypeCallAnswer` pertama tiba (*first-device wins*). Jawaban kedua yang tiba di milidetik yang sama langsung ditolak (*dropped*) dan perangkat kedua dikirimi `TypeCallBusy` (*"Panggilan sudah dijawab di perangkat lain"*).
  - Menghindarkan Web browser User A dari `InvalidStateError` akibat *duplicate SDP answer*.
  - Menyertakan **Auto-TTL Eviction** (> 2 jam) jika map aktif melebihi 500 entri untuk menjamin nol kebocoran memori (*leak-free*).
- **Penyempurnaan Mobile React Native**:
  - [`mobile/src/services/notificationBackgroundTask.ts`](../mobile/src/services/notificationBackgroundTask.ts): Menyelaraskan identifier panggilan berbasis `room_id` agar pembatalan `call_cancelled` membersihkan semua varian identifier notifikasi.
  - [`mobile/src/context/CallContext.tsx`](../mobile/src/context/CallContext.tsx): Mengawal `rejectCall` dengan `ensureConnected(3000)` dan menambahkan penutupan modal otomatis pada perangkat kedua saat panggilan dijawab di perangkat lain.
- **Pengujian Otomatis End-to-End ([`backend/internal/ws/e2e_push_notification_test.go`](../backend/internal/ws/e2e_push_notification_test.go))**:
  - `TestE2E_MultiDevice_WebToMobileCalling_BackgroundPush`: PASS (0.89s).
  - `TestE2E_MultiDevice_WebToMobileCalling_Device1Answers`: PASS (0.70s).
  - `TestE2E_MultiDevice_WebToMobileCalling_RaceConditionSimultaneousAnswer`: PASS (1.49s).

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`cd backend && go test ./...`)**: **PASS 100%**.
- **Frontend Turbopack Build (`cd frontend && npm run build`)**: **Compiled successfully (0 errors)**.
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.

---

## 🐛 Fix Multi-Device Self-Calling Echo Bug on WebRTC Calling (29 September 2026)

### 1. Ringkasan Pengerjaan
- **Penyelesaian Bug Self-Calling Penelepon**:
  - Ditemukan isu ketika User B login di 2 device dan melakukan panggilan ke User A menggunakan Device 1, Device 2 milik User B justru ikut berdering dan menampilkan notifikasi panggilan masuk dari akun sendiri.
- **Perbaikan 3-Lapis (Triple-Layer Defense)**:
  1. **Backend WebSocket ([`backend/internal/ws/hub.go`](../backend/internal/ws/hub.go))**:
     - Memfilter pengiriman sinyal WebRTC (`TypeCallOffer`, `TypeCallAnswer`, `TypeIceCandidate`) pada `broadcastLocal` agar perangkat lain milik pengirim itu sendiri (`client.ID == msg.From || client.Username == msg.From`) tidak pernah menerima sinyal tersebut.
  2. **Backend Push Notification ([`backend/internal/push/push.go`](../backend/internal/push/push.go))**:
     - Menyaring seluruh identitas penelepon (ID, Username, Display Name) ke dalam `skipMap` pada `NotifyIncomingCall`, memastikan push notifikasi dering hanya ditujukan ke penerima sah (User A) dan tidak pernah dikirim ke perangkat penelepon lain.
  3. **Mobile Client Guards ([`mobile/src/context/CallContext.tsx`](../mobile/src/context/CallContext.tsx), [`mobile/App.tsx`](../mobile/App.tsx), [`mobile/src/services/notificationBackgroundTask.ts`](../mobile/src/services/notificationBackgroundTask.ts))**:
     - Mengabaikan sinyal dan notifikasi panggilan masuk jika `caller_id` / `peerId` sama dengan ID atau username akun yang sedang aktif.
- **Pengujian Otomatis**:
  - Menambahkan `TestE2E_MultiDevice_CallerSecondaryDevicesDoNotRingWhenCalling` di [`backend/internal/ws/e2e_push_notification_test.go`](../backend/internal/ws/e2e_push_notification_test.go) (PASS 0.83s).

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`cd backend && go test ./...`)**: **PASS 100%**.
- **Frontend Turbopack Build (`cd frontend && npm run build`)**: **Compiled successfully (0 errors)**.
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.

---

## 🚀 Migrasi Production Backend ke VPS & Pembaruan Mobile Endpoint (29 September 2026)

### 1. Ringkasan Pengerjaan
- **Ekstraksi Environment Variables Fly.io**:
  - Mengambil seluruh runtime environment variables & secrets dari instance Fly.io (`wuzz-chat-backend`) via `fly ssh console` untuk setup environment di server VPS baru.
  - Memastikan seluruh konfigurasi (Postgres Supabase, Upstash Redis, Supabase Storage, Web Push VAPID, Groq AI, dan FCM Service Account) siap dipasang pada VPS.
- **Verifikasi Konektivitas VPS**:
  - Menguji `https://chat-api.wuzzhub.id/health` (HTTP 200 OK via Nginx Ubuntu).
  - Menguji CORS preflight `OPTIONS /api/auth/login` (HTTP 200 OK dengan origin `chat.wuzzhub.id`).
  - Menguji WebSocket upgrade `wss://chat-api.wuzzhub.id/ws` (HTTP 101 Switching Protocols terverifikasi dengan JWT handshake).
- **Pembaruan Konfigurasi Mobile**:
  - Mengarahkan `LIVE_PRODUCTION_URL` di [`mobile/src/api/config.ts`](../mobile/src/api/config.ts) ke `https://chat-api.wuzzhub.id` dan WebSocket ke `wss://chat-api.wuzzhub.id/ws`.
  - Berhasil di-build dan di-install release APK via `./gradlew assembleRelease` dan `adb install`.
- **Sinkronisasi Dokumentasi**:
  - Memperbarui tabel endpoint di [`docs/MOBILE_INTEGRATION_GUIDE.md`](MOBILE_INTEGRATION_GUIDE.md).

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`cd backend && go test ./...`)**: **PASS 100%**.
- **Frontend Turbopack Build (`cd frontend && npm run build`)**: **Compiled successfully (0 errors)**.
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.
- **Mobile Release APK Build (`./gradlew assembleRelease`)**: **BUILD SUCCESSFUL**.

---

## ⚡ Implementasi Direct Signed Upload ke Supabase Storage (0 MB Egress VPS) (29 September 2026)

### 1. Ringkasan Pengerjaan
- **Arsitektur 0 MB Egress VPS untuk Media Upload**:
  - Mengubah alur unggah berkas media dari client (Web Next.js & Mobile React Native) agar mengunggah langsung (*direct upload*) ke Supabase Storage via Pre-signed Upload URL.
  - Server VPS Go kini hanya bertugas mengotentikasi user dan menerbitkan tiket upload bertanda tangan berukuran beberapa byte JSON, mengeliminasi 100% konsumsi egress VPS saat upload.
- **Backend (Golang)**:
  - **Storage Layer ([`backend/internal/storage/storage.go`](../backend/internal/storage/storage.go))**: Menambahkan struct `SignedUploadResult` dan method `CreateSignedUploadURL(ctx context.Context, filename string, contentType string) (*SignedUploadResult, error)` pada interface `MediaStorage`.
  - **Supabase Storage ([`backend/internal/storage/supabase_storage.go`](../backend/internal/storage/supabase_storage.go))**: Mengimplementasikan `CreateSignedUploadURL` yang menghubungi REST API Supabase Storage `POST /storage/v1/object/upload/sign/{bucket}/{objectKey}`, menghasilkan signed upload URL lengkap dengan token otorisasi dan public CDN URL. Mendukung multi-tenant prefixing.
  - **Local Storage ([`backend/internal/storage/local_storage.go`](../backend/internal/storage/local_storage.go))**: Mengembalikan `ErrSignedUploadNotSupported` agar client otomatis fallback ke endpoint VPS saat driver lokal aktif.
  - **Endpoint Handler ([`backend/internal/api/media_handler.go`](../backend/internal/api/media_handler.go))**: Membuat handler `CreateSignedUploadURL` dengan validasi ukuran berkas (`MAX_UPLOAD_SIZE_MB`), pemblokiran ekstensi berbahaya (`.exe`, `.sh`, `.bat`, dll), dan dynamic feature toggle.
  - **Router ([`backend/internal/app/router.go`](../backend/internal/app/router.go))**: Mendaftarkan `POST /api/media/signed-upload-url` dilindungi middleware `auth.RequireJWT()`.
  - **Graceful Fallback & Store-and-Forward**: Endpoint legacy `POST /api/media/upload`, ACK `/api/media/ack`, dan `PurgeWorker` tetap berjalan tanpa hambatan.
- **Frontend Next.js ([`frontend/lib/api.ts`](../frontend/lib/api.ts))**:
  - Memperbarui fungsi `uploadMedia` untuk meminta tiket pre-signed URL dari backend, lalu mengeksekusi `PUT` biner langsung ke Supabase Storage dengan timeout 60 detik.
  - Menyediakan fallback transparan ke `POST /api/media/upload` jika signed URL tidak didukung atau mengalami kegagalan.
- **Mobile Expo ([`mobile/src/api/media.ts`](../mobile/src/api/media.ts), [`mobile/src/api/types.ts`](../mobile/src/api/types.ts))**:
  - Menambahkan tipe `SignedUploadTicketRequest` dan `SignedUploadTicketResponse`.
  - Mengarahkan alur `uploadMedia` mobile untuk meminta signed upload ticket dan melakukan direct `PUT` ke Supabase CDN dengan automatic fallback ke VPS.
- **Pengujian Otomatis**:
  - Menambahkan unit test `TestSupabaseStorage_CreateSignedUploadURL` di [`backend/internal/storage/storage_test.go`](../backend/internal/storage/storage_test.go).
  - Menambahkan unit test `TestMediaHandler_CreateSignedUploadURL_*` di [`backend/internal/api/media_handler_test.go`](../backend/internal/api/media_handler_test.go).

### 2. Bukti Pengujian Otomatis
- **Backend Test Suite (`cd backend && go test ./...`)**: **PASS 100%**.
- **Frontend Turbopack Build (`cd frontend && npm run build`)**: **Compiled successfully (0 errors)**.
- **Mobile TypeScript Gate (`cd mobile && npx tsc --noEmit`)**: **PASS (0 errors)**.

---

## 🏆 Milestone: Multi-Device WebRTC Calling & Call Reject Teardown Shield (30 September 2026)

### 1. Deskripsi & Rincian Perubahan
- **Masalah**: Ketika User B login di 2 perangkat, User A menelepon User B, lalu User B mengangkat di Device 1. Saat Device 2 menolak/menutup panggilan, sesi panggilan di Device 1 ikut terputus. Selain itu, Device 2 terus berdering meskipun Device 1 sudah mengangkat.
- **Solusi**:
  1. **Deliver `call_answer` ke Secondary Devices (`backend/internal/ws/hub.go`)**: Mengeluarkan `TypeCallAnswer` dari filter pemblokiran di `broadcastLocal` sehingga Device 2 seketika menerima notifikasi bahwa panggilan sudah diangkat di perangkat lain, mematikan dering, membersihkan push notification (`notificationService.dismissNotification`), dan menutup modal panggilan masuk.
  2. **Active Call State Guard against Reject (`backend/internal/ws/hub.go`)**: Jika status panggilan di backend sudah `"answered"`, backend mengabaikan sinyal `call_reject` dari perangkat lain (drop & return early tanpa menghapus activeCall dan tanpa meneruskan sinyal reject ke room).
  3. **Connected Status Guard (`mobile/src/context/CallContext.tsx` & `frontend/app/chat/page.tsx`)**: Menambahkan pengecekan `if (current.status === 'connected') return;` pada handler `call_reject` agar panggilan yang sedang aktif berbicara terlindungi 100% dari sinyal reject perangkat lain.
  4. **Unit Test Otomatis (`backend/internal/ws/hub_test.go`)**: Menambahkan test `TestHub_MultiDeviceCallRejectAfterAnswer` yang memvalidasi alur multi-device answer & late reject protection.

### 2. Bukti Pengujian Otomatis
- **Backend Go**: `go test -v ./internal/ws -run TestHub_MultiDeviceCallRejectAfterAnswer` -> **PASS (0.20s)**, dan `go test -v ./...` -> **100% PASS**.
- **Mobile TypeScript**: `npx tsc --noEmit` -> **0 errors**.
- **Frontend Next.js**: `npm run build` -> **Compiled successfully (0 errors)**.

---

## 🪵 Implementasi HTTP Request Logger & Auth Lifecycle Logging di VPS Backend (30 September 2026)

### 1. Deskripsi & Rincian Perubahan
- **Latar Belakang Masalah**: Pengguna melaporkan bahwa saat mencoba login dari aplikasi mobile Android yang baru di-build, login tidak berhasil dan sama sekali tidak memunculkan log di terminal backend VPS (`journalctl -u wuzz-chat`).
- **Akar Masalah (Diagnosis)**:
  1. Backend Go `setupRouter()` di [`backend/internal/app/router.go`](../backend/internal/app/router.go) tidak memiliki middleware HTTP request logging. Hanya event WebSocket dan system error yang dicetak ke stdout/stderr.
  2. Method `Login` dan `Register` di [`backend/internal/api/auth_handler.go`](../backend/internal/api/auth_handler.go) tidak memiliki logging sama sekali untuk percobaan login, kegagalan 401, maupun konflik limit perangkat 409.
- **Solusi & Implementasi**:
  1. **HTTP Request Logger Middleware (`backend/internal/app/router.go`)**:
     - Membungkus seluruh HTTP handler dengan `requestLoggerMiddleware`.
     - Mengimplementasikan `responseWriterRecorder` dengan dukungan `http.Hijacker` dan `http.Flusher` untuk memastikan protokol WebSocket Upgrade (`/ws`) tetap berfungsi normal tanpa regresi.
     - Mencatat method, path, status code, durasi eksekusi, client IP (mendukung Cloudflare `CF-Connecting-IP`, `X-Forwarded-For`, `X-Real-IP`), dan User-Agent.
  2. **Auth Lifecycle Logging (`backend/internal/api/auth_handler.go`)**:
     - Menambahkan logging terstruktur untuk `Register` (attempt, success, fail).
     - Menambahkan logging terstruktur untuk `Login` (attempt, failure/invalid credentials, conflict/device limit reached, success).
  3. **Unit Testing (`backend/internal/app/app_test.go`)**:
     - Menambahkan unit test `TestRequestLoggerMiddleware_HijackAndFlush` untuk memverifikasi pencatatan status code, IP extraction, serta kompatibilitas antarmuka `http.Hijacker` dan `http.Flusher`.

### 2. Bukti Pengujian Otomatis
- **Backend Go**: `go test -v ./internal/app/... ./internal/api/...` -> **PASS 100%**.
- **Backend Suite**: `go test ./...` -> **PASS 100%**.
- **Mobile TypeScript**: `npx tsc --noEmit` -> **PASS (0 errors)**.

---

## 📱 Fix Unmount on Auth Error to Preserve Device Limit Modal & Login State di Mobile (30 September 2026)

### 1. Deskripsi & Rincian Perubahan
- **Latar Belakang Masalah**: Pengguna melaporkan bahwa saat login di aplikasi Android mencapai batas kuota perangkat (HTTP 409 `DEVICE_LIMIT_REACHED`), dialog modal konfirmasi (`DeviceLimitModal`) tidak muncul dan layar login kembali kosong seperti di-refresh.
- **Akar Masalah (Diagnosis)**:
  1. `login()` dan `register()` pada `mobile/src/context/AuthContext.tsx` memanggil `setIsLoading(true)` pada context global.
  2. Komponen root `mobile/App.tsx` merespons `isLoading === true` dengan menampilkan splash screen container (`if (isLoading) return <SplashScreen />`). Ini menyebabkan seluruh tree `LoginScreen` di-unmount dari memori.
  3. Saat API merespons dengan HTTP 409 (atau error kredensial 401), blok `finally` di `AuthContext.tsx` mengeksekusi `setIsLoading(false)`.
  4. Akibatnya, `App.tsx` me-mount komponen `LoginScreen` baru dari awal dengan initial state (`isDeviceLimitModalOpen: false`, field username/password kosong), sehingga modal dialog ter-reset sebelum sempat dilihat pengguna.
- **Solusi & Implementasi**:
  1. **Hapus Mutasi Global `setIsLoading` dari Auth Action (`mobile/src/context/AuthContext.tsx`)**:
     - Menghapus pemanggilan `setIsLoading(true)` dan `setIsLoading(false)` pada fungsi `login()` dan `register()`.
     - `isLoading` pada `AuthContext` kini secara eksklusif hanya digunakan untuk pengecekan cold-start token/session awal (`checkExistingAuth()`).
     - Komponen `LoginScreen` dan `RegisterScreen` sudah memiliki local state `loading` masing-masing untuk menampilkan spinner tombol tanpa meng-unmount layar.
  2. **Re-compilation & Installation**:
     - Build ulang APK rilis Android via `./gradlew assembleRelease` (sukses dalam 40 detik).
     - Install langsung ke perangkat fisik terhubung via ADB (`adb install -r app/build/outputs/apk/release/app-arm64-v8a-release.apk`).

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript**: `npx tsc --noEmit` -> **PASS (0 errors)**.
- **Android Release Build**: `./gradlew assembleRelease` -> **BUILD SUCCESSFUL (0 errors)**.
- **Device Deployment**: `adb install -r ...` -> **Success**.

---

## 📞 Fix WebRTC Call Log Resolution, Callback Dialer & Consecutive Grouping di Mobile (30 September 2026)

### 1. Deskripsi & Rincian Perubahan
- **Latar Belakang Masalah**: 
  1. Pengguna bertanya mengapa panggilan 5 kali ke kontak yang sama menghasilkan 5 baris log di tab panggilan.
  2. Saat tombol telepon/panggil balik pada salah satu baris log tersebut diklik, panggilan tidak terhubung ke tujuan ("tidak masuk"). Panggilan hanya bisa terhubung jika ditelepon dari dalam ruang obrolan (chat room).
- **Akar Masalah (Diagnosis)**:
  1. Di `ChatScreen.tsx`, handler panggilan suara `handleVoiceCall` menggunakan fallback `peerId = (conversation as any).peer_user_id || (conversation as any).user_id || conversation.id`. Karena `peer_user_id` tidak ada, nilai `peerId` jatuh ke `conversation.id` (yaitu Room ID, misal `conv_01J...`, bukan User ID lawan bicara). Akibatnya, catatan riwayat panggilan menyimpan Room ID di kolom `peer_id`.
  2. Di `CallsHistoryScreen.tsx`, fungsi callback `handleInitiateCall` memanggil `startCall('', item.peer_id, displayName)`. Backend menolak `startDirectChat` karena ID tersebut adalah Room ID, bukan User ID.
  3. Skema tabel SQLite `local_call_logs` dan antarmuka `LocalCallRecord` di `sqliteStorage.ts` belum memiliki kolom `room_id`.
  4. Pada `CallContext.tsx`, `startCall` dari luar chat room tidak mendaftarkan koneksi WebSocket ke room (`joinRoom`) dan tidak memverifikasi kesiapan soket (`ensureConnected`), sehingga paket offer SDP tidak ter-routing dengan tepat di Hub server.
- **Solusi & Implementasi**:
  1. **Resolusi Identitas Kontak Sah (`mobile/src/screens/ChatScreen.tsx`)**:
     - Menggunakan `resolvedPeerId || conversation.peer_id || ''` dan `title || conversation.name || conversation.peer_nickname || 'Pengguna'` agar `peer_id` yang dicatat ke SQLite adalah User UUID lawan bicara yang valid.
  2. **Dukungan `room_id` pada SQLite (`mobile/src/services/sqliteStorage.ts`)**:
     - Menambahkan kolom `room_id TEXT` pada DDL `local_call_logs` serta migrasi otomatis non-destruktif (`ALTER TABLE local_call_logs ADD COLUMN room_id TEXT;`).
     - Menyimpan `record.room_id` pada `saveCallRecord`.
  3. **Penguatan Lifecycle Panggilan & Routing Hub (`mobile/src/context/CallContext.tsx`)**:
     - Menyimpan `room_id: session.room` pada `recordCallLog`.
     - Menambahkan `ensureConnected(4000)`, backward-compatible recovery untuk room ID lama, dan pendaftaran `websocketClient.joinRoom(targetRoomId)` sebelum mengirim offer SDP.
  4. **Pencocokan Percakapan di Dialer (`mobile/src/screens/CallsHistoryScreen.tsx`)**:
     - Menghubungkan `handleInitiateCall` ke daftar `conversations` untuk resolusi `targetRoomId` dan `targetPeerId` yang presisi.
  5. **Pengelompokan Panggilan Beruntun (*Consecutive Call Grouping*)**:
     - Mengelompokkan panggilan berurutan dengan kontak & tipe yang sama menjadi 1 baris di UI bergaya WhatsApp dengan badge counter `(x)` (misal: `Budi Santoso (5)`).

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript**: `npx tsc --noEmit` -> **PASS (0 errors)**.
- **Go Backend Tests**: `go test -v ./internal/ws/... ./internal/messaging/...` -> **PASS (100% tests passed)**.
- **Web Frontend Build**: `npm run build` -> **Compiled successfully (0 errors)**.
- **Android Release Build**: `./gradlew assembleRelease` -> **BUILD SUCCESSFUL**.
- **Physical Device Install**: `adb install -r ...` -> **Success**.

---

## 🎨 Pembaruan Warna Identitas WuzzChat ke #30AFFF & Sinkronisasi Token (30 September 2026)

### 1. Deskripsi & Rincian Perubahan
- **Latar Belakang & Kebutuhan**:
  - Pengguna meminta agar warna biru identitas WuzzChat diganti secara menyeluruh menjadi `#30AFFF`.
- **Rincian Implementasi**:
  1. **Theme Colors (`mobile/src/theme/colors.ts`)**:
     - `accentPrimary`: diubah menjadi `#30AFFF`.
     - `accentHover`: disesuaikan ke `#169de8`.
     - `borderFocus`: diubah menjadi `#30AFFF`.
     - `colorVerified` & `unreadBadgeBg`: diubah menjadi `#30AFFF`.
     - `tintAccent10`, `tintAccent20`, `tintAccent30`: dikonversi menjadi `rgba(48, 175, 255, 0.08 / 0.16 / 0.24)`.
  2. **Message Bubbles (`mobile/src/components/MessageBubble.tsx`)**:
     - `selfBubble`: background bubble pesan terkirim diubah ke `#30AFFF`.
     - `receiptRead`: centang biru tanda telah dibaca diubah ke putih terang (`#ffffff`) dengan kontras tajam di atas bubble `#30AFFF`.
  3. **Avatar Generator (`mobile/src/components/Avatar.tsx`)**:
     - Warna biru pada palet `AVATAR_PALETTE` disinkronkan ke `#30AFFF`.
  4. **Komponen & Layar Mobile**:
     - Header brand `WuzzChat`: tulisan kata "Wuzz" otomatis mewarisi `#30AFFF`, sedangkan kata "Chat" menggunakan `#f59e0b`.
     - `ChatListItem.tsx`, `RecentChatsScreen.tsx`, `FeedScreen.tsx`: seluruh hardcoded tint lama diganti menggunakan token `colors.tintAccent10`.
     - `SafetyNumberModal.tsx`, `ChatInputBar.tsx`, `GroupPreviewModal.tsx`: distandarkan menggunakan token `colors.tintAccent20` dan `colors.tintAccent30`.
     - `notificationService.ts`: light color notifikasi Android disetel ke `#30AFFF`.
  5. **Web Design System (`frontend/app/globals.css`)**:
     - Variabel token `--accent-600` disinkronkan ke `#30AFFF`.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript**: `npx tsc --noEmit` -> **PASS (0 error)**.
- **Web Frontend Build**: `npm run build` -> **Compiled successfully Next.js Turbopack (0 error)**.
- **Android Release Build**: `./gradlew assembleRelease` -> **BUILD SUCCESSFUL in 39s**.
- **Physical Device Install**: `adb install -r ...` -> **Success (Pemasangan Sukses)**.

---

## 📅 Sesi Pengerjaan 30 September 2026 — Milestone M-Mobile-9.1: Fondasi Profil & Identitas Publik Mobile Fleksibel & Multi-Tenant

### 1. Rangkuman Pengerjaan
1. **Backend Go & Database Multi-Tenant (`backend/internal/store/`, `backend/internal/api/`, `backend/internal/authz/`)**:
   - Auto-migration kolom `bio VARCHAR(255)`, `role VARCHAR(64)`, dan `metadata JSONB` (Postgres) / `TEXT` (SQLite) pada tabel `users`.
   - Isolasi `tenant_id` ketat pada seluruh query profil di `UserStore`.
   - Method `UpdateProfileExtended` untuk persistensi display name, avatar, bio, role, dan extensible JSONB metadata.
   - Endpoint `PUT /api/auth/profile` diperbarui untuk menerima field profil publik lengkap.
2. **Mobile API Contracts & Types (`mobile/src/api/`)**:
   - Penambahan interface `SocialLinks`, `UserPrivacySettings`, `UserMetadata`, serta perluasan `User` dan `UpdateProfileRequest`.
   - Update `updateProfile` API client.
3. **Layar Profil Publik Modular (`mobile/src/screens/UserProfileScreen.tsx`)**:
   - Komponen modular profil publik dengan avatar 96px, `VerifiedBadge`, role, bio, kartu info lokasi/website, grid medsos interaktif (IG, YT, LinkedIn, TikTok), kartu E2EE fingerprint, dan action bar dinamis (Kirim Pesan / Panggilan / Edit Profil).
   - Registrasi rute `UserProfile` pada `RootStackParamList` dan trigger navigasi dari `ChatScreen.tsx` dan `GroupInfoScreen.tsx`.
4. **Form Pengeditan Profil & Upload Avatar Native (`mobile/src/components/EditProfileModal.tsx`, `mobile/src/screens/SettingsScreen.tsx`)**:
   - Integrasi `expo-image-picker` native (kamera/galeri) dan upload langsung via `mediaApi.uploadMedia()`.
   - Form lengkap: avatar, display name, role, bio (textarea counter), lokasi, website, medsos, dan policy privasi interaksi (Semua vs Teman).
   - Sinkronisasi kartu profil di menu Settings.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript**: `npx tsc --noEmit` -> **PASS (0 errors)**.
- **Backend Go Test**: `go test -count=1 ./internal/api/... ./internal/store/... ./internal/push/...` -> **PASS (100%)**.
- **Frontend Next.js Build**: `npm run build` -> **Compiled successfully Turbopack (0 errors)**.

---

## 📅 Sesi Pengerjaan 30 September 2026 — Milestone M-Mobile-9.2: Spesifikasi Domain, Skema DB & Backend Go Engine Community Social Feed

### 1. Rangkuman Pengerjaan
1. **Spesifikasi Domain DDD (`docs/domains/COMMUNITY_FEED.md`)**:
   - Definisikan agregat root `FeedPost`, entitas `FeedLike`, dan `FeedComment`.
   - Invarian bisnis: batasan teks postingan 1–1.000 karakter, maksimal 4 media URL, komentar 1–500 karakter.
   - Otorisasi berjenjang berbasis prefix `wuzz_`: `user` (default), `wuzz_moderator` (moderasi hapus konten pelanggaran), dan `wuzz_admin` (pembuatan pengumuman resmi, artikel, sponsor, pinning, dan moderasi hapus).
   - Pengurutan linimasa teroptimasi: `is_pinned DESC, created_at DESC` dengan cursor-based pagination.
2. **Skema Basis Data Relasional & Migrasi Multi-Tenant (`backend/internal/store/sql.go`)**:
   - DDL tabel `feed_posts` dengan `post_type`, `is_pinned`, dan `metadata` (JSON).
   - DDL tabel `feed_likes` dan `feed_comments`.
   - Indeks komposit: `(tenant_id, is_pinned DESC, created_at DESC)`, `(post_id, user_id)`, `(tenant_id, post_id, created_at ASC)`.
   - Kolom keamanan `users.system_role VARCHAR(32) NOT NULL DEFAULT 'user'` kompatibel SQLite dan PostgreSQL Supabase.
3. **Proteksi Anti-Privilege Escalation & Token Auth (`backend/internal/authz/`, `backend/internal/auth/jwt.go`)**:
   - Injeksi klaim `system_role` pada JWT claims pengguna.
   - Proteksi ketat: `PUT /api/auth/profile` dan registrasi publik diisolasi dari field `system_role`.
4. **Modul Domain Engine Modular (`backend/internal/feed/`)**:
   - `entity.go`: Definisi entitas domain, konstanta `SystemRole` (`wuzz_admin`, `wuzz_moderator`), sentinel errors.
   - `infra/sql_repository.go`: Query SQL linimasa kursor, sticky pinned, JOIN data author profil publik, atomic counter suka/komentar, dan cascade delete.
   - `service.go`: Validasi domain, normalisasi role guard (hanya `wuzz_admin` yang bisa pin/pengumuman), otorisasi delete (`wuzz_admin` / `wuzz_moderator` / author).
   - `service_test.go`: Unit test cakupan penuh untuk validasi, otorisasi role, dan toggle like.
5. **REST API & Wiring (`backend/internal/api/feed_handler.go`, `router.go`, `wire.go`)**:
   - Endpoints: `GET /api/feed`, `POST /api/feed`, `POST /api/feed/:id/like`, `GET /api/feed/:id/comments`, `POST /api/feed/:id/comments`, `DELETE /api/feed/:id`.
   - `feed_handler_test.go`: Integration test lengkap untuk alur feed, likes, komentar, otorisasi delete, serta validasi role moderator vs admin.

### 2. Bukti Pengujian Otomatis
- **Backend Go Unit & Handler Tests**: `go test -v ./internal/feed/... ./internal/api/...` -> **PASS (100%)**.
- **Backend Full Suite**: `go test -count=1 ./...` -> **PASS (100% di semua paket)**.
- **Mobile TypeScript**: `cd mobile && npx tsc --noEmit` -> **PASS (0 errors)**.
- **Frontend Web Build**: `cd frontend && npm run build` -> **Compiled successfully Next.js Turbopack (0 errors)**.

---

## 📅 Sesi Pengerjaan 30 September 2026 — Milestone M-Mobile-9.3: Integrasi Real Mobile UI, Interaksi & Viral Share Loop Community Social Feed

### 1. Rangkuman Pengerjaan
1. **API Client & Contracts (`mobile/src/api/types.ts`, `mobile/src/api/feedApi.ts`)**:
   - Definisikan tipe antarmuka `FeedPost`, `FeedComment`, `FeedAuthor`, dan `FeedTabKey` (`'latest'` | `'explore'`).
   - Implementasikan client methods `getTimeline` (dengan param `tab`, `seed`, `before`, `offset`, `limit`), `createPost`, `toggleLike`, `getComments`, `createComment`, dan `deletePost`.
2. **SQLite Offline Caching Layer & Auto-Pruning (`mobile/src/services/sqliteStorage.ts`)**:
   - Skema tabel `local_feed_posts` dengan kolom `feed_tab` dan indeks komposit `idx_feed_tab_sort (user_id, feed_tab, is_pinned DESC, created_at DESC)`.
   - Mengaktifkan WAL mode dan pragma performa SQLite.
   - Mekanisme **Rolling Window Auto-Pruning Cap**: Setiap kali batch baru disimpan, SQLite otomatis mempertahankan maksimal 50 postingan teratas per tab (`DELETE FROM local_feed_posts ... WHERE id NOT IN (SELECT id ... LIMIT 50)`), menjamin penggunaan storage tetap sangat hemat (< 200 KB per user).
3. **SWR State Management (`mobile/src/context/FeedContext.tsx`)**:
   - Cache-first instant rendering: Membaca cache lokal SQLite saat cold start (< 50ms) kemudian melakukan background revalidation ke server.
   - 0ms Optimistic UI pada interaksi Like dengan atomic rollback jika request jaringan gagal.
   - Manajemen tab linimasa ganda (`activeTab` `'latest'` vs `'explore'`) dan seed session pseudo-random acak per session untuk mencegah duplikasi konten pada tab Jelajah.
4. **Komponen Interaktif & Modal (`mobile/src/components/`)**:
   - `CreatePostModal.tsx`: Modal pembuatan postingan dengan batas karakter 1.000 live counter, pemilih media kamera/galeri via `expo-image-picker` terintegrasi upload media REST, dan kontrol admin (`is_pinned`, `post_type`).
   - `PostCommentsModal.tsx`: Bottom sheet modal untuk membaca dan menambahkan komentar (maks 500 karakter) dengan pembaruan instan `comments_count`.
   - `SharePostToChatModal.tsx`: Viral loop akuisisi pengguna untuk meneruskan postingan ke 1–5 ruang obrolan (DM atau Grup) melalui WebSocket realtime dengan preview format `[FEED_POST]`.
5. **Feed Screen Produksi (`mobile/src/screens/FeedScreen.tsx`)**:
   - Tab Bar Segmented Pill: `⏱️ Terbaru` dan `🎲 Jelajah`.
   - Penandaan tipe postingan (`📢 Pengumuman Resmi`, `⭐ Sponsored`, `📰 Artikel`), sticky pinned badge, render media gambar, tombol moderasi hapus untuk admin/author, serta FAB `+` Create Post.
6. **Backend Query Support untuk Dual Tab & Pseudo-Random Discovery (`backend/internal/`)**:
   - Pembaruan `sql_repository.go`, `service.go`, dan `feed_handler.go` untuk menerima parameter `tab` dan `seed`.
   - Implementasi deterministic pseudo-random ordering `is_pinned DESC, md5(p.id || $seed) ASC` (PostgreSQL) / `(p.id || ?) ASC` (SQLite) pada tab `explore`.
7. **UAT Postingan Sponsored & Admin Role**:
   - User `semantic` diperbarui menjadi `system_role = 'wuzz_admin'`.
   - Postingan sampel `sponsored` dengan gambar dan komentar berhasil diuji dan diverifikasi.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript Check**: `cd mobile && npx tsc --noEmit` -> **PASS (0 errors, Code 0)**.
- **Frontend Web Build**: `cd frontend && npm run build` -> **Compiled successfully Next.js Turbopack (0 errors, Code 0)**.
- **Backend Full Suite Tests**: `cd backend && go test -v -count=1 ./internal/feed/... ./internal/api/...` -> **PASS (100%)**.
- **Backend Package All**: `cd backend && go test -count=1 ./...` -> **PASS (100% di semua paket)**.













---

## 📅 Sesi Pengerjaan 30 September 2026 — Bug Fix: Like Race Condition & Komentar Infinite Scroll

### 1. Rangkuman Pengerjaan
1. **Fix Race Condition Rapid-Tap Like (`mobile/src/context/FeedContext.tsx`)**:
   - **Root Cause**: Tidak ada guard per-postId, tap like berkali-kali bisa menjalankan request paralel yang datang tidak berurutan → counter rusak, rollback ke nilai salah.
   - **Fix**: `likeInFlightRef` (`useRef<Set<string>>`) sebagai per-post lock — klik diabaikan saat request masih in-flight. Functional `setPosts(prev => ...)` updater memastikan capture `prevLiked`/`prevCount` selalu dari state terkini. Hapus `posts` dari `useCallback` deps untuk eliminasi stale closure. Server selalu jadi sumber kebenaran setelah sukses.

2. **Komentar Infinite Scroll (`mobile/src/components/PostCommentsModal.tsx`)**:
   - **Root Cause**: Modal hanya load 20 komentar pertama tanpa pagination — ribuan komentar tidak pernah terlihat user.
   - **Fix**: Cursor-based infinite scroll via `FlatList.onEndReached` (threshold 30%), state `hasMore` & `nextCursorRef`, guard `isLoadingMoreRef` cegah double-fetch, deduplication by `id`, footer dinamis (spinner / end marker), header count dari `post.comments_count`, dan full reset state antar postingan.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript**: `cd mobile && npx tsc --noEmit` → **PASS (0 errors, Code 0)**.
- **Frontend Web Build**: `cd frontend && npm run build` → **Compiled successfully (Code 0)**.
- **Backend**: Tidak ada perubahan kode backend pada sesi ini.

---

## 📅 Sesi Pengerjaan 30 September 2026 — Bug Fix: Virtual Keyboard Resilience, Header Push-Up & Modal Soft-Input Standardization

### 1. Rangkuman Pengerjaan
1. **Fix Header Tergeser Naik Saat Keyboard Terbuka di Android 11 (`mobile/src/screens/ChatScreen.tsx`)**:
   - **Root Cause**: Komponen sticky header sebelumnya berada di dalam `KeyboardAvoidingView` sehingga saat keyboard virtual muncul, seluruh header terdorong naik dan lenyap dari layar.
   - **Fix**: Mengeluarkan seluruh blok sticky header ke luar `KeyboardAvoidingView` sehingga posisinya tetap terkunci di bawah status bar.
2. **Fix Form Modal Tertutup Keyboard di Android 16 (`mobile/src/components/CreatePostModal.tsx`, dkk.)**:
   - **Root Cause**: Android 16 (API 35+) memberlakukan edge-to-edge layout baru di mana `behavior={undefined}` pada sub-window modal tidak menggeser modal ke atas.
   - **Fix**: Mengubah behavior KAV pada modal menjadi `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}` pada `CreatePostModal.tsx`, `PostCommentsModal.tsx`, `CreateSubGroupModal.tsx`, `EditProfileModal.tsx`, dan `KeyConflictModal.tsx`.
3. **Standarisasi Konfigurasi Sistem Desain & Aturan Workspace**:
   - Menetapkan `android:windowSoftInputMode="adjustResize"` di `mobile/android/app/src/main/AndroidManifest.xml`.
   - Menambahkan `"softwareKeyboardLayoutMode": "resize"` di `mobile/app.json`.
   - Mengkodifikasikan 4 pilar arsitektur penanganan keyboard ke dalam [mobile/DESIGN.md](../mobile/DESIGN.md) dan [.agents/AGENTS.md](../.agents/AGENTS.md).

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript**: `cd mobile && npx tsc --noEmit` → **PASS (0 errors, Code 0)**.
- **Frontend Web Build**: `cd frontend && npm run build` → **Compiled successfully (Code 0)**.

---

## 📅 Sesi Pengerjaan 30 September 2026 — Bug Fix: Kontras Teks Tombol Sekunder Modal & Bottom Sheet EditProfileModal Mepet Bawah

### 1. Rangkuman Pengerjaan
1. **Fix Kontras Teks Tombol Secondary pada Modal & Popup (`mobile/src/components/Button.tsx`)**:
   - **Root Cause**: Tombol dengan `variant="secondary"` memiliki background putih (`colors.bgSurface`), namun `getTextColor()` mengembalikan `colors.textOnAccent` (`#ffffff`), menyebabkan teks tombol putih di atas background putih sehingga tidak terbaca pada `KeyConflictModal` (tombol *Reset Kunci Baru* & *Batal / Keluar*), `EditProfileModal` (tombol *Batal*), `E2EEKeyModal` (*Tutup*), dan `StorageSettingsModal` (*Tutup*).
   - **Fix**: Mengubah `getTextColor()` untuk `variant === 'secondary'` ke `colors.textPrimary` (`#0f172a`), dan menyetel warna spinner loading sekunder ke `colors.accentPrimary` agar kontras dan terbaca jelas.
2. **Fix Modal Edit Profil Mengambang / Gap Bawah Tidak Proporsional (`mobile/src/components/EditProfileModal.tsx`)**:
   - **Root Cause**: Komponen `<Modal>` di Android belum memiliki properti `statusBarTranslucent`, dan `KeyboardAvoidingView` dibungkus di dalam `<View style={styles.overlay}>` tanpa `flex: 1` maupun `justifyContent: 'flex-end'`, menyebabkan dialog window terpotong oleh insets dan mengambang di atas bottom tab bar navigasi.
   - **Fix**: Menambahkan `statusBarTranslucent` pada `<Modal>`, menjadikan `KeyboardAvoidingView` sebagai overlay container utama (`flex: 1, justifyContent: 'flex-end'`) dengan backdrop transparan `StyleSheet.absoluteFill`, mengunci kartu modal agar menempel rapat di tepi bawah layar (*flush bottom sheet*) dengan `paddingBottom: Math.max(insets.bottom, spacing.lg)`, dan mengubah `formScroll` menjadi `flexShrink: 1` yang dinamis dan adaptif terhadap keyboard.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript**: `cd mobile && npx tsc --noEmit` → **PASS (0 errors, Code 0)**.
- **Backend Test Suite**: `cd backend && go test ./...` → **PASS (100%)**.
- **Frontend Web Build**: `cd frontend && npm run build` → **Compiled successfully (Code 0)**.

---

## 📅 Sesi Pengerjaan 01 Oktober 2026 — Milestone M-Mobile-10: Private Profile, Scalable User Connections & Friendlist Engine

### 1. Rangkuman Pengerjaan
1. **Backend Go Engine & Database Schema**:
   - Kolom `is_private_account BOOLEAN DEFAULT FALSE` pada tabel `users` (PostgreSQL & SQLite non-destructive migration).
   - Tabel `user_connections` dengan canonical uniqueness expression index (`LEAST/GREATEST` untuk PostgreSQL, `MIN/MAX` untuk SQLite) dan composite index kursor `(requester_id/receiver_id, updated_at, id)`.
   - Domain struct anti-hardcode `ConfigConnection` dengan environment variables override (`CONNECTION_*`).
   - Package `backend/internal/connection/` (`entity.go`, `repository.go`, `infra/sql_repository.go`, `service.go`): Anti-spam sliding rate limiter, mutual request bilateral auto-handshake, decline cooldown guard, IDOR zero-trust check, dan O(1) in-memory friend status cache dengan dynamic invalidation.
   - REST API Handlers di `backend/internal/api/connection_handler.go` (`/api/connections/request`, `/api/connections/respond`, `/api/connections/friends`, `/api/connections/pending`, `/api/connections/status/{targetUserId}`, `DELETE /api/connections/{targetUserId}`).
   - Guard privasi akun privat pada pembuatan direct chat (`chat_handler.go`) dan panggilan WebRTC signaling (`ws/client.go` & `ws/hub.go`).
2. **Mobile Client Types, SWR Context & Offline SQLite Storage**:
   - Tipe data TypeScript `UserConnection`, `FriendItem`, `PendingRequestItem`, dan client `mobile/src/api/connections.ts`.
   - Tabel `local_friends` pada SQLite lokal via `mobile/src/services/sqliteStorage.ts` dengan multi-user isolation dan transactional batching.
   - Context `ConnectionContext.tsx`: Pola SWR (Stale-While-Revalidate) memuat data teman < 50ms dari SQLite pada cold start dan background network sync, 0ms optimistic UI untuk aksi pertemanan, dan real-time pending request count badge.
3. **Mobile UI Screens & Modals**:
   - `FriendsListScreen.tsx`: Tab "Teman" dengan filter pencarian instan dan cursor infinite scroll virtualized (`maxToRenderPerBatch={10}`, `windowSize={7}`), serta Tab "Permintaan" dengan sub-tab Masuk/Terkirim ber-badge notifikasi.
   - Registrasi navigasi `FriendsList` pada Native Stack `AppNavigator.tsx`.
   - `UserProfileScreen.tsx`: Dynamic connection status action buttons (Tambah Teman, Menunggu Konfirmasi, Terima/Tolak, Terhubung) dan private account guard dialog.
   - `EditProfileModal.tsx`: Switch toggle *"🔒 Akun Privat"* yang tersinkronisasi ke API profil.
   - `SettingsScreen.tsx`: Menu navigasi *"👥 Teman & Permintaan"* dengan counter permintaan baru.
   - `NewChatScreen.tsx`: Akses cepat daftar teman dan deteksi akun privat pada kontak.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript**: `cd mobile && npx tsc --noEmit` → **PASS (0 errors, Code 0)**.
- **Backend Test Suite**: `cd backend && go test -count=1 ./internal/connection/... ./internal/api/...` & `go test ./...` → **PASS (100%, Code 0)**.
- **Frontend Web Build**: `cd frontend && npm run build` → **Compiled successfully (0 errors, Code 0)**.

---

## 📅 Sesi Pengerjaan 01 Oktober 2026 (Lanjutan) — UI/UX Polish: Private Profile Notice Modal & Friendly Error Handlers

### 1. Rangkuman Perbaikan & Solusi
1. **Backend Profile Serialization Fix (`backend/internal/authz/entity.go` & `infra/sql_repository.go`)**:
   - Menambahkan field `IsPrivateAccount bool` ke struct `UserProfile` dan memetakannya dari database di `toUserProfile`.
   - Mengatasi isu `is_private_account` bernilai `undefined` pada respons `GET /api/users/profile`, yang sebelumnya menyebabkan mobile mendeteksi akun privat sebagai akun publik dan tetap menampilkan tombol "Kirim Pesan".
2. **Private Account Notice & Action Modals (`mobile/src/components/`)**:
   - **`PrivateAccountNoticeModal.tsx`**: Menggantikan pop-up native `Alert.alert` kaku dengan dialog modal modern bersudut membulat (`radius.xl`), berlatar belakang redup elegan, dengan ikon visual dinamis 🔒 / 📞, chip user preview (avatar + nama + username), teks penjelasan ramah, serta tombol aksi langsung "+ Tambah Teman" (dengan loading spinner) dan "Nanti Saja".
   - **`ActionConfirmModal.tsx`**: Komponen konfirmasi aksi berstandar desain WuzzChat untuk menggantikan native alert saat melakukan unfriend atau aksi penting lainnya.
3. **Resilient Error Extraction & Screen Polish (`mobile/src/screens/UserProfileScreen.tsx`)**:
   - Menghubungkan deteksi akun privat secara menyeluruh via `isPrivate = Boolean(user?.is_private_account || connStatus?.is_private_account)`.
   - Mengekstrak pesan kesalahan server dari objek `ApiError` via `err?.detail || err?.title || err?.message` sehingga pesan spesifik dari backend (seperti *"Akun ini privat. Anda harus berteman terlebih dahulu..."*) tidak lagi tertimpa fallback *"Terjadi kesalahan jaringan"*.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript**: `cd mobile && npx tsc --noEmit` → **PASS (0 errors, Code 0)**.
- **Backend Test Suite**: `cd backend && go test ./...` → **PASS (100%, Code 0)**.
- **Frontend Web Build**: `cd frontend && npm run build` → **Compiled successfully (0 errors, Code 0)**.

---

## 📅 Sesi Pengerjaan 01 Oktober 2026 (Lanjutan 2) — In-Chat Private Call Guard & Multi-Tier Connection Cache Optimization

### 1. Rangkuman Perbaikan & Solusi
1. **Pre-Call Guard di Layar Obrolan (`mobile/src/screens/ChatScreen.tsx`)**:
   - Menghubungkan deteksi status relasi pertemanan via `checkConnectionStatus(resolvedPeerId)`.
   - Mengunci tombol panggilan jika lawan bicara menggunakan akun privat dan belum berteman (`isCallRestricted`). Menampilkan indikator gembok visual `🔒` pada tombol telepon di header.
   - Menggantikan panggilan WebRTC yang akan mati sia-sia dengan memunculkan `PrivateAccountNoticeModal` berikon `📞` ("Panggilan Dibatasi") dan tombol aksi langsung "+ Tambah Teman".
   - Menyertakan banner edukatif halus di atas linimasa chat (`"🔒 Akun ini privat. Tambah teman untuk mengaktifkan panggilan suara & video."`) dengan tombol aksi cepat `[+ Teman]`.
2. **Penanganan Alasan Reject pada Panggilan (`CallContext.tsx`, `ActiveCallOverlay.tsx`, `webrtcService.ts`)**:
   - Menambahkan properti `endReason?: string` pada struct `CallSession`.
   - Menangkap pesan alasan dari server (`msg?.content`) saat event `call_reject` diterima dan menampilkannya di overlay panggilan sebelum ditutup.
3. **Multi-Tier Connection Status Caching (`mobile/src/context/ConnectionContext.tsx`)**:
   - **Tingkat 1 (Local Fast-Path 0ms)**: Jika lawan bicara sudah ada di daftar `friends` lokal (SQLite / SWR state), fungsi langsung mengembalikan status `accepted` tanpa mengirim request ke server sama sekali.
   - **Tingkat 2 (In-Memory Cache TTL 2 Menit)**: Hasil pengecekan status untuk non-teman disimpan di RAM ponsel dengan TTL 120 detik untuk mengeliminasi request redundan saat pengguna bolak-balik antara Chat dan Home.
   - **Tingkat 3 (Dynamic Invalidation)**: Cache otomatis direset seketika saat ada aksi tambah teman, respon pertemanan, atau unfriend.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript**: `cd mobile && npx tsc --noEmit` → **PASS (0 errors, Code 0)**.
- **Backend Test Suite**: `cd backend && go test ./internal/ws/... ./internal/api/...` → **PASS (100%, Code 0)**.
- **Frontend Web Build**: `cd frontend && npm run build` → **Compiled successfully (0 errors, Code 0)**.

---

## 📅 Sesi Pengerjaan 01 Oktober 2026 (Lanjutan 3) — Milestone M-Mobile-11: Dynamic Client App Versioning, Build Tracking & Force Update Gatekeeper

### 1. Rangkuman Perubahan & Solusi
1. **Mobile App Versioning & Release Automation (`mobile/`)**:
   - Mendaftarkan `android.versionCode: 1` dan `ios.buildNumber: "1"` di `mobile/app.json`.
   - Skrip helper rilis otomatis `mobile/scripts/bump-version.js` yang terdaftar di `package.json` (`npm run bump:patch`, `npm run bump:minor`, `npm run bump:major`, `npm run bump:build`) untuk menyinkronkan versi semver dan integer build number tanpa intervensi manual.
   - Centralized utility `mobile/src/utils/appVersion.ts` untuk ekstraksi metadata dinamis runtime dari `expo-constants` (`X-App-Version`, `X-App-Build`, `X-Client-ID`).
   - Injeksi canonical version headers pada `mobile/src/api/client.ts` dan interceptor status HTTP `426 Upgrade Required`.
   - Injeksi query param `app_version` dan `app_build` saat handshake WebSocket di `mobile/src/services/websocket.ts` serta penanganan Terminal Close Code `4426`.
   - Komponen UI `ForceUpdateModal.tsx` non-dismissible yang menampilkan dialog pembaruan wajib dan tombol langsung ke Google Play Store / App Store.
2. **Backend Go Version Gatekeeper & Config (`backend/`)**:
   - Parameter konfigurasi dinamis `MIN_MOBILE_BUILD`, `PLAY_STORE_URL`, dan `APP_STORE_URL` di `backend/internal/shared/config/config.go` dengan fallback aman.
   - Middleware `backend/internal/api/version_middleware.go` untuk menegakkan ambang batas versi minimal pada seluruh request mobile (HTTP 426) dengan pengecualian transparan untuk browser web.
   - Pendaftaran `VersionMiddleware` pada router HTTP utama di `backend/internal/app/router.go`.
   - Pengujian unit dan live socket server di `backend/internal/api/version_middleware_test.go` (100% test pass).

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript**: `cd mobile && npx tsc --noEmit` → **PASS (0 errors, Code 0)**.
- **Backend Test Suite**: `cd backend && go test -v ./...` → **PASS (100%, Code 0)**.
- **Frontend Web Build**: `cd frontend && npm run build` → **Compiled successfully (0 errors, Code 0)**.
- **Live Version Middleware Tests**: `go test -v ./internal/api/version_middleware_test.go ./internal/api/version_middleware.go` → **PASS (100%, Code 0)**.

---

## 📅 Sesi Pengerjaan 01 Oktober 2026 (Lanjutan 4) — Milestone M-Mobile-12: Smart Version Bumper via Conventional Commits & Android Gradle Release Hook

### 1. Rangkuman Perubahan & Solusi
1. **SOP Baku Conventional Commits (`.agents/AGENTS.md`)**:
   - Menetapkan aturan wajib format commit: `feat:` (Minor), `fix/perf/refactor:` (Patch), `BREAKING CHANGE / !:` (Major), `chore/docs/test:` (Build number only).
2. **Engine Smart Version Bumper (`mobile/scripts/smart-bump.js`)**:
   - Membaca `git log` sejak rilis/bump terakhir untuk mendeteksi secara otomatis tipe kenaikan versi SemVer.
   - Sinkronisasi otomatis ke `mobile/app.json` dan `mobile/package.json`.
   - Mendukung argumen `--dry-run` dan shortcut script `"bump:smart"` di `mobile/package.json`.
3. **Android Gradle Single Source of Truth & Auto-Release Hook (`mobile/android/app/build.gradle` & `plugins/withAndroidReleaseOptimization.js`)**:
   - Menghapus angka statis `versionCode` dan `versionName` di `build.gradle`, menggantikannya dengan parser dinamis `JsonSlurper` dari `app.json`.
   - Menginjeksi hook otomatis: setiap kali `./gradlew assembleRelease` atau `./gradlew bundleRelease` dieksekusi, Gradle memicu `smart-bump.js` sebelum proses kompilasi rilis dimulai.
   - Mengintegrasikan hook ke dalam Expo config plugin `withAndroidReleaseOptimization.js` agar permanen saat `npx expo prebuild`.

### 2. Bukti Pengujian Otomatis
- **Smart Bump Dry Run**: `node mobile/scripts/smart-bump.js --dry-run` → **PASS (Akurat mendeteksi commit Conventional Commits dan merencanakan versi baru)**.
- **Gradle Release Dry Run**: `cd mobile/android && ./gradlew assembleRelease -m` → **BUILD SUCCESSFUL in 53s**.
- **Mobile TypeScript**: `cd mobile && npx tsc --noEmit` → **PASS (0 errors, Code 0)**.
- **Backend Test Suite**: `cd backend && go test -v ./...` → **PASS (100%, Code 0)**.
- **Frontend Web Build**: `cd frontend && npm run build` → **Compiled successfully (0 errors, Code 0)**.

---

## 📅 Sesi Pengerjaan 01 Oktober 2026 (Lanjutan 5) — Sinkronisasi Roadmap Fase 13: Client Security, Dynamic Versioning & API Protection Suite

### 1. Rangkuman Pembaruan Roadmap
- Mendaftarkan **Fase 13: Client Security, Dynamic Versioning & API Protection Suite** ke [`docs/ROADMAP.md`](./ROADMAP.md).
- Menetapkan status:
  - **Milestone M-Mobile-11: Dynamic Client App Versioning, Build Tracking & Force Update Gatekeeper**: **SELESAI ✅**
  - **Milestone M-Mobile-12: Smart Version Bumper via Conventional Commits & Android Gradle Release Hook**: **SELESAI ✅**
  - **Milestone M-Mobile-13: API Prefix Versioning (`/api/v1`) & Dual-Route Backward Compatibility Layer**: **🔮 PLANNED**
  - **Milestone M-Mobile-14: Client Integrity, HMAC Request Signature & Authorized App Protection (Play Integrity & Anti-Bot Shield)**: **🔮 PLANNED**

---

## 📅 Sesi Pengerjaan 01 Oktober 2026 (Lanjutan 6) — Bug Fix: Universal Android Keyboard Resilience & Input Clipping on Android < 16

### 1. Rangkuman Pengerjaan
1. **Diagnosis & Solusi WindowInsets Native Universal (`MainActivity.kt` & `withAndroidEdgeToEdgeKeyboard.js`)**:
   - **Root Cause**: `MainActivity.kt` sebelumnya membatasi listener insets `ViewCompat.setOnApplyWindowInsetsListener` dengan `Build.VERSION.SDK_INT >= 35`. Pada perangkat Android < 16 (Android 11–14 / API 30–34), listener native tidak terpasang dan `adjustResize` bawaan OS dinonaktifkan oleh layout edge-to-edge (translucent system bars).
   - **Fix**: Menghapus batasan `Build.VERSION.SDK_INT >= 35` di `MainActivity.kt` dan Expo plugin `withAndroidEdgeToEdgeKeyboard.js` agar listener native `WindowInsetsCompat.Type.ime()` aktif universal di seluruh versi Android.
2. **Standardisasi KAV Screen (`ChatScreen.tsx` & `mobile/DESIGN.md`)**:
   - **Root Cause**: `KeyboardAvoidingView` di `ChatScreen.tsx` menggunakan `behavior='height'`, yang menghitung offset `frame.y` secara relatif terhadap parent (`styles.root`), menyebabkan defisit `insets.top` (~35dp) sehingga bagian bawah `ChatInputBar` terpotong oleh keyboard.
   - **Fix**: Mengembalikan `behavior` pada `ChatScreen.tsx` menjadi `Platform.OS === 'ios' ? 'padding' : undefined` (konsisten dengan seluruh screen lain di aplikasi), mempercayakan penyesuaian tinggi keyboard di Android sepenuhnya pada padding native `rootView`.
   - Menyelaraskan referensi panduan desain pada `mobile/DESIGN.md`.

### 2. Bukti Pengujian Otomatis
- **Mobile TypeScript**: `cd mobile && npx tsc --noEmit` → **PASS (0 errors, Code 0)**.
- **Frontend Web Build**: `cd frontend && npm run build` → **Next.js 16.3.5 Turbopack Build SUCCESS (8/8 static pages rendered, 0 errors, Code 0)**.
---

## 📅 Sesi Pengerjaan 01 Oktober 2026 (Lanjutan 7) — Presisi Layout Android 16 (Edge-to-Edge), Dynamic Versioning & Branding Visi WuzzChat

### 1. Rangkuman Pengerjaan & Solusi
1. **Presisi Tata Letak Android 16 (`SettingsScreen.tsx` & `MainTabNavigator.tsx`)**:
   - **Root Cause**: Android 15 & 16 (API 35+) menerapkan *mandatory Edge-to-Edge*, melaporkan `insets.bottom` tinggi (~24–48dp) untuk bilah gestur/navigasi. `SettingsScreen.tsx` sebelumnya hanya menggunakan padding statis `paddingBottom: 32dp`, menyebabkan footer teks terhimpit tepat di bibir atas tab bar. Selain itu, titik indikator aktif tab bar menggunakan posisi absolut yang melayang turun menjauhi label teks.
   - **Fix**: Mengubah padding ScrollView menjadi dinamis `Math.max(insets.bottom + 88, 100)` (selaras dengan Beranda & Feed) dan mengunci titik indikator biru (*activeDot*) tepat 3px di bawah teks label tanpa layout jitter.
2. **Dynamic Versioning & Penataan Footer (`SettingsScreen.tsx`)**:
   - Mengintegrasikan helper `getAppVersionInfo()` dari `mobile/src/utils/appVersion.ts` menggantikan versi statis/hardcoded `v1.0.0 · Aurora Build`.
   - Menghapus `opacity: 0.6` yang menyebabkan teks pudar di latar terang, meningkatkan kontras keterbacaan sesuai standar WCAG AA.
3. **Penyelarasan Visi Branding & Modal "Tentang WuzzChat" (`AboutWuzzChatModal.tsx`)**:
   - Menghadirkan modal bottom sheet baru **Tentang WuzzChat** pada menu *Preferensi & Info* yang memuat misi WuzzChat (*"mengubah percakapan menjadi pengetahuan yang dapat dicari, dipahami, dan diingat kembali"*), 3 pilar platform (Zero-Knowledge E2EE, Knowledge Memory, Kinerja Real-Time), dan status build rilis.
   - Menyelaraskan footer halaman Pengaturan dengan identitas brand: `WuzzChat — Mengubah percakapan menjadi pengetahuan`.

### 2. Bukti Pengujian & Kompilasi Rilis
- **Mobile TypeScript**: `cd mobile && npx tsc --noEmit` → **PASS (0 errors, Code 0)**.
- **Frontend Web Build**: `cd frontend && npm run build` → **Compiled successfully (0 errors, Code 0)**.
- **Backend Test Suite**: `cd backend && go test ./...` → **PASS (100%, Code 0)**.
- **Gradle Release Build & Smart Bumper**: `./gradlew assembleRelease` → **BUILD SUCCESSFUL in 2m 11s** (Auto-bump: 1.1.1 ➔ 1.1.2, Build 3 ➔ 4).
- **Physical Device Install**: `adb install -r app-arm64-v8a-release.apk` → **Success**.

---

## 📅 Sesi Pengerjaan 01 Oktober 2026 (Lanjutan 8) — Milestone M-Mobile-14: Universal Contact Sharing, Deep Linking Engine & Android Digital Asset Links

### 1. Rangkuman Pengerjaan
1. **Konfigurasi Scheme & Intent Filters Android / Expo (`mobile/app.json` & `mobile/android/app/src/main/AndroidManifest.xml`)**:
   - Mendaftarkan custom scheme `wuzzchat://` dan HTTPS universal intent filter `https://chat.wuzzhub.id/` dengan autoVerify untuk prefix `/u`, `/g`, `/sub`, dan `/room`.
2. **Universal Deep Link Router & Privacy Dispatcher (`mobile/App.tsx`)**:
   - Mengimplementasikan deep link router untuk tautan profil `/u/:username` dan `wuzzchat://u/:username`.
   - Mengintegrasikan privacy guard (DEC-043): akun publik atau sudah berteman langsung membuka obrolan chat DM, sementara akun privat dan belum berteman diarahkan ke layar profil pengguna dengan dialog permintaan pertemanan.
   - Menambahkan deduplication guard (`lastHandledUrlRef`) dengan threshold 1500ms guna mencegah race condition / duplicate simultaneous dispatch antara cold start `getInitialURL` dan warm event `addEventListener`.
3. **Fitur "Bagikan Profil Saya" di UI Mobile (`SettingsScreen.tsx` & `UserProfileScreen.tsx`)**:
   - Menambahkan tombol bagikan profil di layar Pengaturan dan Profil Diri Sendiri menggunakan native React Native `Share.share` dengan tautan universal `https://chat.wuzzhub.id/u/{username}`.
4. **Android Digital Asset Links di Web Frontend (`frontend/public/.well-known/assetlinks.json` & `frontend/next.config.ts`)**:
   - Menghadirkan file `assetlinks.json` yang memetakan package `com.wuzzchat.mobile` ke SHA-256 fingerprint sertifikat penandatangan aplikasi agar sistem operasi Android 12–16 memverifikasi kepemilikan domain secara resmi dan otomatis membuka aplikasi WuzzChat tanpa terlempar ke web browser.
   - Mengonfigurasi header `Content-Type: application/json` dan `Cache-Control: public, max-age=86400, stale-while-revalidate=604800` pada `next.config.ts`.

### 2. Bukti Pengujian Otomatis
- **Frontend Web Build**: `cd frontend && npm run build` → **Compiled successfully (8/8 static pages rendered, 0 errors, Code 0)**.
- **Mobile TypeScript**: `cd mobile && npx tsc --noEmit` → **PASS (0 errors, Code 0)**.
- **Backend Test Suite**: `cd backend && go test ./...` → **PASS (100%, Code 0)**.

---



### Video galeri memakai cache yang sama dengan bubble (17 Oktober 2026)

- `ChatMediaGalleryModal` memakai `mediaCache.downloadToCache` untuk video yang belum tersimpan: progres persen di thumbnail, validasi unduhan lengkap memakai `file_size`, lalu putar lokal. Salinan lokal dan pekerjaan unduhan dibagi dengan bubble; tidak ada fallback streaming ketika unduh gagal.
- ACK video penerima dikirim hanya setelah berkas lokal tersedia. Galat membedakan kedaluwarsa dan kegagalan jaringan; ketuk ulang untuk mencoba lagi. Pengaman ketukan ganda dan permintaan usang mencegah pemutar muncul setelah galeri ditutup atau akun/room berubah. Transfer yang sudah berjalan boleh selesai ke cache setelah galeri ditutup.
- Pemeriksaan: mobile `npm run test:unit` 30/30 berkas lulus (termasuk tujuh skenario unduh video), `npx tsc --noEmit` lulus; frontend `npm run build` lulus di luar sandbox (percobaan sandbox gagal membaca keluaran TypeScript); backend `go test -v ./...` lulus. Belum dibuild atau diuji langsung di HP untuk perubahan galeri ini. Thumbnail persisten dan deduplikasi ACK lintas pembukaan tetap backlog terpisah.

### Penyatuan cache lampiran & penanganan kegagalan (17 Oktober 2026)

- Gambar chat memakai `CachedChatImage` di bubble dan galeri: otomatis unduh ke salinan persisten, baru decode lokal. Voice note/video diunduh saat diputar; dokumen saat diketuk lalu dibagikan sebagai berkas dengan `expo-sharing`. Tidak ada pemutar/penampil remote yang bersamaan mengunduh salinan kedua. Avatar, Feed dan thumbnail video tetap memakai jalur sebelumnya.
- `mediaCache` menjadi satu pengunduh file native: pekerjaan/progres bersama, 3 transfer + 48 antrean, timeout idle 45 dtk/total 10 menit, hard cap 100 MiB, pemeriksaan ruang kosong (cadangan 8 MiB), `.part` + HTTP/ukuran/Content-Length lalu pindah nama; salinan pengirim juga divalidasi. Berkas yang gagal tidak diregister; ketuk untuk mencoba lagi, tanpa loop retry otomatis. URL awal dibatasi ke penyimpanan yang didukung, tanpa bearer; URI lokal dari pesan tidak bisa membuka berkas privat lain. Sumber picker/recorder memerlukan pendaftaran dari handler kirim.
- Pembatalan: unmount melepas pelanggan; pelanggan terakhir membatalkan transfer/antrean. Keluar sesi membatalkan pekerjaan lama dan membersihkan indeks memori, mempertahankan media lengkap. Sisa `.part` dari proses mati dibersihkan pada transfer pertama. Cache memori/pencatatan ACK dibatasi.
- ACK terpusat (`mediaReceipt.ts`) hanya bila salinan lokal lengkap tersedia; deduplikasi pekerjaan/sukses per akun dalam sesi, retry setelah gagal, lewati status `downloaded`, pengirim dan grup/forum (ACK no-op). Voice note tidak lagi ACK saat mount. `audioManager` menjaga audio dari ketukan terakhir menang meski transfer sebelumnya selesai belakangan; tampilan lama tidak memutar setelah unmount.
- Keputusan ini menukar waktu tunggu pemutaran pertama dan ruang lokal dengan salinan offline yang tidak bergantung pada retensi server. Tidak menambah E2EE/enkripsi media atau hash konten tepercaya. Batas keamanan, sumber resmi dan kebijakan lengkap: `docs/SECURITY_AND_PERFORMANCE.md`, `docs/context/MOBILE.md`, `docs/MOBILE_INTEGRATION_GUIDE.md`.
- Verifikasi: `npm run test:unit` 33/33 berkas lulus, termasuk 17 skenario baru ketahanan/keamanan cache, tes ACK dan urutan pemutaran audio; `npx tsc --noEmit` lulus; `:app:compileDebugKotlin` dengan `expo-sharing` lulus; frontend `npm run build` dan backend `go test -v ./...` lulus. Build frontend/kompilasi native dilakukan di luar sandbox karena akses tool/cache dibatasi. Belum dibuild APK rilis atau diuji langsung di HP/iOS untuk perubahan ini; modul `expo-sharing` memerlukan APK baru.

- **Pemeriksaan APK pengguna di HP (17 Okt 2026, RMX3506, 1.38.0/65):** `lastUpdateTime` 22:05:07; `SharingFileProvider` terdaftar. Aplikasi membuka beranda tanpa crash/galat React Native yang teramati. Video 733 KB di Semantic diputar dari bubble dan galeri; dibuka ulang dari bubble ketika Wi-Fi/data dimatikan, `Active default network: none`, frame video tetap tampil. Empat gambar di galeri Tester WuzzChat tampil; satu dibuka fullscreen saat offline dengan status jaringan default `none`. Wi-Fi dan data seluler dipulihkan ke nilai awal `1`.
- **Batas uji HP:** beberapa gambar lama di Semantic menampilkan kegagalan unduh; pengguna menjelaskan kemungkinan berkas memang sudah hilang. Tidak disimpulkan sebagai regresi maupun dibuktikan respons 404. Belum menguji unduhan baru pada penerima tanpa cache, interupsi/retry transfer nyata, voice note baru, dan berbagi dokumen (tab Dokumen di dua galeri yang diperiksa kosong). Tidak mengirim/menghapus pesan, membagikan berkas, membersihkan cache, atau membaca database privat aplikasi. Tidak ada perubahan kode. Log native memuat PiP tidak didukung Activity, sementara pemutaran fullscreen tetap bekerja; konfigurasi PiP belum diubah. Bukti tangkapan layar disimpan sementara di `/tmp/wuzz-media-*.png`.

- **Uji media baru dari Semantic (17 Okt 2026, RMX3506, APK 1.38.0/65, sekitar 22:43–22:50 WIB):** tiga pesan baru terlihat belum dibuka di beranda (badge 3). Gambar 22:43 tampil otomatis ketika chat dibuka. Video 22:42 berukuran 2,7 MB masih berikon unduh. Voice note 22:43 baru diputar sesudah video, indikator 0:01/0:07 dan Android AudioTrack pada PID 11784 berstatus `started`; di galeri berkas audio tercatat 121,4 KB.
- **Kegagalan awal transfer & retry nyata:** data seluler dimatikan, video diketuk lalu Wi-Fi diputus 150 ms kemudian. Rekaman diperiksa 10 fps: progres yang tertangkap masih 0% (belum membuktikan pemutusan setelah sejumlah byte diterima); native mencatat `Software caused connection abort`, UI menampilkan "Gagal Mengunduh Video". Setelah koneksi kembali `VALIDATED`, tutup dialog dan ketuk ulang: video berhasil diunduh serta diputar. Pengujian berkas terpotong setelah progres nonzero masih mengandalkan unit test; tidak menghapus cache untuk memaksakan uji.
- **Persistensi dan offline:** aplikasi di-force-stop lalu dimulai ulang (PID baru 24740; startup dilakukan online). Setelah jaringan dimatikan, chat dibuka ulang: gambar tampil dan dapat dibuka fullscreen, video diputar, voice note diputar. Percobaan ulang voice note dan video galeri dilakukan setelah `Active default network: none` dipastikan sebelum ketukan. Video galeri benar-benar diputar; pemeriksaan lanjutan menemukan voice note replay hanya mengubah UI tanpa memulai AudioTrack lagi (lihat perbaikan di bawah). Galeri memuat gambar/video baru dan video yang sama berhasil diputar offline melalui galeri. Ini memverifikasi pembacaan salinan persisten setelah restart proses, bukan pengujian seluruh bootstrap aplikasi dalam keadaan offline.
- **Integrasi berbagi:** voice note muncul di tab Dokumen (1). Tombol berbagi membuka share sheet Android dengan berkas lokal `.m4a`; pemilih dibatalkan tanpa memilih aplikasi/penerima. Dokumen PDF/Office belum diuji. Catatan UI kecil pada APK 65: selama share sheet terbuka, label di belakangnya masih "Mengunduh 0%" walau berkas sudah tersedia; berbagi memakai berkas lokal dan tidak terblokir. Label diperbaiki di kode pada akhir sesi (lihat di bawah).
- Wi-Fi dan data seluler dipulihkan ke nilai awal `1`. Tidak mengirim/menghapus pesan atau menghapus cache/media pengguna. Rekaman pengujian dipindahkan ke `/tmp/wuzz-new-*.mp4` dan salinan rekaman/dump sementara yang dibuat untuk uji dibersihkan dari HP; screenshot bukti di `/tmp/wuzz-new-*.png`. Langkah perangkat di atas dilakukan pada APK 65; perbaikan kode setelah temuan uji dijelaskan di bawah. Tidak mengukur jumlah request R2/ACK secara langsung atau membaca database privat APK rilis.

- **Temuan replay voice note & perbaikan kode (17 Okt 2026):** voice note pertama benar-benar diputar (termasuk sekali sesudah restart proses). Pada ketukan replay setelah selesai, UI menjadi jeda/0:00 tetapi log Android PID 24740 hanya meminta audio focus tanpa memulai kembali AudioTrack 13063, yang telah berhenti. Penyebab: posisi native masih di akhir sementara UI direset ke 0; `player.play()` tidak memundurkan audio. `services/audioPlayback.ts` (`playOrReplayAudio`) kini menunggu `seekTo(0)` saat `didJustFinish` atau posisi native >= durasi, lalu memeriksa ulang intent/unmount sebelum `play()`. Pause/resume biasa mempertahankan posisi. Dipakai `AudioPlayerBubble`; uji regresi `audio-playback.test.js` mencakup replay, pause/resume, urutan seek/play, pembatalan dan kegagalan seek. Dasar: [contoh Replay resmi Expo Audio](https://docs.expo.dev/versions/v57.0.0/sdk/audio/).
- **Perapian status berbagi:** `ChatMediaGalleryModal` menghapus status "Mengunduh" begitu berkas lokal tersedia, sebelum membuka pemilih berbagi, sehingga latar tidak lagi tertulis 0% saat share sheet sudah terbuka.
- **Validasi perbaikan:** mobile unit 34/34 berkas lulus, TypeScript lulus, frontend build lulus, backend `go test -v ./...` lulus. Kode tetap di `dev`, belum di-commit. APK 65 yang terpasang pada 22:05 belum memuat dua perbaikan akhir ini; build ulang dengan nomor versi sama terpasang 23:06 dan diverifikasi di bawah. Belum menguji seek/replay perbaikan ini di perangkat iOS.

- **Verifikasi build ulang pengguna (17 Okt 2026, 23:09–23:12 WIB):** RMX3506 tetap versi 1.38.0/65, tetapi `lastUpdateTime` berubah menjadi 23:06:55 (PID 28488). Voice note Semantic 7 detik berhasil diputar sampai selesai dan direplay berulang. Android mencatat AudioTrack 13087 dan 13095 `started` lalu `stopped`, berbeda dari kegagalan replay sebelumnya. Replay berikutnya (13103) dijeda pada UI 0:02/0:07 lalu dilanjutkan; track yang sama mencatat `started → paused → started → stopped`, tanpa rewind saat resume.
- **Replay offline terverifikasi:** Wi-Fi/data dimatikan dan `Active default network: none` dipastikan sebelum ketukan. Dua replay berikutnya menunjukkan progres 0:02/0:07 dan masing-masing AudioTrack 13111/13119 `started → stopped`. Tidak perlu unduhan baru untuk memutar ulang salinan lokal. Wi-Fi dan data dipulihkan ke nilai awal `1`.
- **Status berbagi terverifikasi:** tab Dokumen membuka share sheet Android untuk salinan lokal `.m4a`; nama/ukuran berkas tetap tampil di latar tanpa label "Mengunduh 0%". Pemilih dibatalkan tanpa membagikan berkas. Tidak ditemukan galat pada log warning/error aplikasi yang difilter selama uji. Tidak mengubah kode aplikasi/backend, mengirim/menghapus pesan, atau membersihkan cache pengguna; screenshot uji di `/tmp/wuzz-replay-*.png`, dua salinan screenshot sementara milik pengujian di HP sudah dihapus. Batas yang tersisa: iOS, PDF/Office, serta pemutusan transfer setelah progres nonzero belum diuji di perangkat; jumlah request R2/ACK belum diukur.

---

### Grup Mention Presisi (`@username` & `@all`) + Mute Notifikasi per Percakapan (31 Desember 2026)

- **Backend Go (`backend/`)**: Menambah tabel terindeks `message_mentions` dan kolom terpisah `conversation_members.notify_muted` (aman dari bentrok `muted_until` moderasi admin), validasi `@all` khusus grup (`grp_*`) dengan cooldown 30 detik (`MENTION_ALL_COOLDOWN`) & batas 25 direct mention/pesan, filter push gaya WhatsApp (mute menahan pesan reguler & `@all`, `@mention` personal tetap tembus), query `GetNotifyMutedUserIDs` 1-parameter tetap (kebal batas 999 bind SQLite), serta endpoint `POST /api/conversations/mute|unmute`, `GET/POST /api/conversations/{id}/mentions/unread|read`, dan `GET /api/messages?around_message_id=...`.
- **Mobile React Native (`mobile/`)**: Menambah badge `@angka` + ikon `bellOff` + badge unread redup saat muted di `ChatListItem`, toggle long-press **Bisukan/Bunyikan Notifikasi** di `RecentChatsScreen`, autocomplete `@all` di `ChatInputBar`, highlight 3-level WCAG AA Light/Dark di `MessageBubble`, hook `useUnreadMentions` (debounced mark-read + proteksi race server lambat), `MentionJumpButton`, serta integrasi aman Fabric (`useRef` `onViewableItemsChanged`) di `ChatScreen`.
- **Verifikasi & Audit 2-Pass**: Backend `go vet ./...`, `go test -count=1 ./...` & `go test -race` 100% PASS; Mobile `tsc --noEmit` 0 error & `99/99` unit test PASS; `stability-scan.sh` (`PASS=6 WARN=1 FAIL=0`) & `security-scan.sh` (`PASS=10 WARN=1 FAIL=0`). Arsip rencana: `docs/plans/archived/31-12-2026-group-mentions-and-mute/`.

### Perbaikan WS Room Leave & Media-Safe Background Idle Disconnect (31 Desember 2026)

- **Backend Go (`backend/internal/ws/`)**: Menambah `Hub.LeaveRoom(c, roomID)` dan memperluas `case TypeLeave:` agar `{ type: "leave", room }` keluar dari 1 room saja tanpa memutus WS global (kompatibel penuh dengan `room == ""` yang tetap menutup socket).
- **Mobile React Native (`mobile/src/`)**: Menambah `wsBackgroundPolicy.ts` (guard Call, Podcast, Meeting, & Live lewat `mediaSessionGuard` + `activeMediaLock`), `websocketClient.leaveRoom(roomId)`, idle disconnect 5 detik di background + wake instan pada `ensureConnected()`, room leave/rejoin pada `ChatScreen`, serta auto-refresh daftar chat saat WS reconnect di `ConversationContext`.
- **Verifikasi & Audit 2-Pass**: Backend `go vet` & `go test -race ./internal/ws/...` 100% PASS; Mobile `tsc --noEmit` 0 error & `101/101` unit test PASS; `stability-scan.sh` (`PASS=6 WARN=1 FAIL=0`) & `security-scan.sh` (`PASS=10 WARN=1 FAIL=0`). Arsip rencana: `docs/plans/archived/31-12-2026-ws-room-leave-bg-idle/`.
