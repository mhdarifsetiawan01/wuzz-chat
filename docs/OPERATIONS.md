# OPERATIONS.md — Runbook Operasional & Serah Terima Lintas Sesi/AI

## Privasi Feed Fase 1

**1 Januari 2027.** Backend perbaikan `2e2a3445` beroperasi dalam mode Normal. Image sebelumnya ditandai sebelum build dan penggantian container. Backup final dan restore, migrasi dan verifikasi lima gambar, serta pencabutan URL lama lulus pada aktivasi awal. [Bukti deployment](plans/active/SOCIAL_NETWORK_R2_QA.md#deploy-backend-perbaikan--1-januari-2027) dan [audit lanjutan](plans/active/SOCIAL_NETWORK_R2_QA.md#audit-lanjutan-setelah-kembali-normal) mencatat pemeriksaan yang masih terbuka. Saat QA, pastikan proxy menerima POST JSON ke `/api/link-preview` tanpa cache bersama. Jika gagal, aplikasi menyembunyikan pratinjau. Uji respons 503 tanpa URL tiket saat pencatatan gagal di lingkungan terisolasi.

Fase 0 lulus di `b9a02a4` dan R1 digabung ke R2. Backend `0531ad8d` aktif setelah deploy Fase 2 pada 2 Januari 2027. AAB `1.61.0 (97)` sudah disetujui di Play Console, dan env VPS diperbarui ke `LATEST_MOBILE_VERSION=1.61.0`, `LATEST_MOBILE_BUILD=97`, `MIN_MOBILE_BUILD=93` (terverifikasi live `GET /health` 200 dan `GET /api/app/version` 200). [Status rilis R2](plans/active/SOCIAL_NETWORK_R2_QA.md#status-pengajuan-r2). Urutan di bawah mendokumentasikan prosedur aktivasi.

1. Sebelum aktivasi, jadwalkan jendela maintenance dan backup DB serta inventaris objek. Uji pemulihan di salinan terisolasi. Konfirmasi seal Follow aktif, indeks blokir, kompatibilitas APK lama dan koordinasi pembaruan CMS untuk `purpose=official`.
2. Sediakan bucket **privat** berbeda melalui `R2_FEED_BUCKET` pada akun R2 yang sama. Matikan akses publik termasuk r2.dev, domain kustom, transformasi gambar dan cache bersama. Batasi kredensial server ke bucket yang diperlukan. Tanpa bucket ini tiket gambar Feed ditolak 503. Jangan arahkan ke bucket publik. Verifikasi GET anonim pada objek uji, termasuk URL turunan, ditolak. Pastikan semua proxy yang melayani API melewati cache untuk `/api/feed` dan seluruh path di bawahnya. Periksa [status proxy](https://developers.cloudflare.com/dns/proxy-status/) untuk `chat-api.wuzzhub.id`. Operator mengonfirmasi record A berstatus DNS only pada 31 Desember 2026. Selama trafik API langsung ke origin, periksa Nginx dan header respons aktual. Jika trafik beralih melewati Cloudflare, gunakan bypass khusus Feed pada hostname API. Aturan untuk `media.wuzzhub.id` hanya berlaku pada host media lama. PUT langsung terkunci ukuran berlaku 10 menit. GET bertanda tangan 60 detik hanya di hop server ke R2. Klien memakai JWT dan diperiksa tiap GET, termasuk pratinjau.
3. Ukur jumlah, ukuran total dan biaya migrasi sebelum tindakan produksi. Bila biayanya terlalu tinggi, pelepasan lampiran lama dapat dipertimbangkan dengan tetap menjaga teks dan interaksi. Jangan hapus objek bersama atau melakukan penghapusan tanpa instruksi. Untuk migrasi, hentikan penulisan, tunggu tiket PUT lama kedaluwarsa dan inventarisasi seluruh `media_urls` non-announcement, metadata, thumbnail, salinan Supabase/lokal dan varian CDN. Petakan pemilik dan referensi silang di avatar, pengumuman, chat dan postingan lain. Pisahkan kasus ambigu untuk peninjauan sebelum aktivasi. Salin ke bucket privat dengan key UUID baru per lampiran, awalan tenant bila perlu. Verifikasi jumlah, ukuran, format dan checksum. Ganti URL di DB menjadi `https://feed.invalid/<key>` dalam transaksi dengan pemeriksaan ID, tenant dan nilai lama. Pertahankan urutan array. Handle hasil migrasi hanya untuk baca. Jangan memalsukan tiket unggah. URL lama yang belum dimigrasi disembunyikan API.
4. Setelah verifikasi dan otorisasi operator, tutup asal publik lama, bersihkan seluruh varian CDN dan uji ulang URL lama serta thumbnail secara anonim. Jika ada referensi publik bersama yang belum bisa dipisahkan atau URL lama masih terbaca, tahan aktivasi. Uji matriks dua akun, grup campuran, update tanpa hapus data, offline dan blokir di halaman terbuka. Ukur egress proxy, waktu GET dan query plan PostgreSQL. Gunakan sampel bucket privat dan penghitung trafik gambar di panel penyimpanan untuk melengkapi pengukuran.
5. Sampaikan bahwa cache APK lama, kutipan dan unduhan yang pernah diterima tidak bisa ditarik. Siapkan pembaruan wajib untuk rilis gabungan setelah Fase 2. Pastikan semua pengguna sasaran dapat memperoleh build baru sebelum menaikkan minimum dengan otorisasi. Uji respons 426 pada build lama dan akses normal pada build baru. Bila ada kegagalan, pertahankan penolakan akses, hentikan rilis dan perbaiki dalam maintenance. Jangan kembalikan pembacaan publik atau binary lama yang melewati filter. Jangan ubah MIN/LATEST tanpa instruksi.

> Diperbarui 28 Okt 2026. Dokumen ini adalah sumber kebenaran untuk **cara mengoperasikan** Wuzz Chat (sakelar produksi, rilis, Play Console, tenggat, jebakan). Status produk: [`PROJECT_STATE.md`](PROJECT_STATE.md). Sisa pekerjaan: [`plans/backlog/README.md`](plans/backlog/README.md). Aturan kerja AI: [`../PROMPT.md`](../PROMPT.md).
> **Tidak ada rahasia di sini.** Kata sandi, token, kunci API, IP VPS, dan perintah SSH tidak dicatat di berkas yang masuk git. Akses SSH ada di `docs/local/SSH_VPS_ACCESS.md` (di-gitignore; hanya ada di mesin pengguna). Minta kata sandi ke pengguna bila perlu; jangan disimpan.

---

## Verifikasi web follow P6 — 25 Desember 2026, lokal

`frontend/next.config.ts` memakai `experimental.useTypeScriptCli=false` sesuai
panduan Next 16.3.5 terpasang. Ini mengatasi kegagalan existing parsing
`--showConfig`; build standar memeriksa tipe melalui compiler API dan tidak
mengabaikan error. Tidak lagi memerlukan wrapper build sementara P0–P5.

Gate web `frontend/lib/follows.ts::FOLLOW_CONTACT_ENABLED=false` tetap tertutup,
bersama gate mobile dan backend checkout. Jangan mengaktifkannya sendiri sebelum
readiness/cutover P7. Helper [QA P6](plans/active/FOLLOW_P6_HANDOVER.md#ulangi-browser-dua-akun-lokal)
membuka gate hanya dalam salinan source di `/tmp`, tanpa env/DB produksi. Port
sementara 18086 (backend SQLite), 3048 (proxy web), 9228 (Chrome CDP) hanya
loopback dan wajib dimatikan dengan `fuser -k 18086/tcp 3048/tcp 9228/tcp` setelah
uji. Helper ini bukan prosedur rilis atau migrasi produksi.


## 1. Pembagian Tugas (keputusan pengguna, berlaku tetap)

| Pekerjaan | Siapa |
|---|---|
| Menulis kode, tes lokal, dokumen, commit di `dev` (setelah pengguna bilang "selesai") | AI |
| `git push` ke remote, merge ke `main` | AI hanya atas permintaan eksplisit; pola: tawarkan A (merge+push) / B (merge lokal) / C (tetap di `dev`) |
| Build APK lokal untuk uji, tanpa bump | AI boleh menjalankannya jika diminta secara eksplisit. Panduan lokal ada di `docs/local/APK_BUILD_NO_BUMP.md`. |
| Deploy backend, deploy frontend, build APK rilis dengan bump atau AAB, mengubah env VPS, unggah ke Play Console/Drive | **Pengguna.** AI hanya memberi tahu bila perlu |
| Menaikkan versi/build number, mengubah signing | **Pengguna** (skrip rilis melakukannya) |
| Mengakses DB produksi | Dilarang bagi AI (diblokir). SSH read-only (log, `grep` nama env tanpa nilai) diizinkan setelah izin |

Setelah deploy backend, AI boleh memeriksa: health, log, dan rute terlindungi (harus 401 tanpa token). Satu-dua respons 502 beberapa detik setelah container start itu normal; migrasi ke Supabase bisa membuat API tidak merespons ±13 detik.

## 2. Sakelar & Konfigurasi Produksi (env backend VPS)

File env ada di `~/wuzz-chat/backend/.env` di VPS (bukan di root home). Terapkan dengan `cd ~/wuzz-chat/backend && docker compose up -d` (**bukan** `restart`). Deploy = `./deploy-chat.sh` (git pull `main` + `docker compose up --build`). Daftar bernama lengkap: `backend/.env.example` (ada kekurangan: `GAME_*` dan sebagian `R2_*` belum tercantum di sana).

| Env | Nilai produksi / arti | Catatan |
|---|---|---|
| `GAME_ENABLED` | menyala | Mati → `/api/game/today` menjawab `{"enabled": false}`, endpoint lain 403 |
| `GAME_REMINDER_TIME` | bawaan `19:00` | Aplikasi memakai jam baru pada sinkron berikutnya, tanpa build baru |
| `SHORT_LINKS_ENABLED` | **`true` (menyala)**, diverifikasi di `.env` dan kontainer VPS 5 Nov 2026; pemakaian pertama di log 3 Nov 2026 | Mengizinkan pembuatan tautan pendek grup (`POST /api/links`). Mati = `503 short_links_disabled` dan APK baru memakai tautan panjang. Dinyalakan setelah build 1.44.0/76 beredar di Play: APK lama (< 76) membuka obrolan kosong berjudul "Obrolan" untuk kode pendek. `GET /api/links/{code}` selalu aktif, jadi kode yang sudah dibagikan tetap terbuka. Ubah lalu `docker compose up -d`. |
| `FORUM_LIMITS_ENABLED`, `MEMORY_QUOTA_ENABLED` | keduanya `true` | Free 1 forum aktif/7 hari/2 ringkasan AI per bulan; Pro 5 forum/7 atau 30 hari/20 ringkasan. Tenant non-default tidak dibatasi |
| `MEMORY_WORKER_ENABLED`, `MEMORY_ENABLED_GROUPS` | AI Memory hanya untuk grup di whitelist | Daftar ID dipisahkan **koma** (bukan titik koma). Kosong = mati (fail-closed), `*` = semua grup. `MEMORY_ENABLED_GROUPS` dicek lebih dulu dan menjadi sakelar darurat |
| `GOOGLE_OAUTH_CLIENT_IDS` | terisi (client Web) | Server hanya butuh client Web (aud token = Web) |
| `GOOGLE_LINK_DEADLINE`, `GOOGLE_LINK_FREEZE` | `2026-10-30` (sampai 23:59:59 WIB), `true` | Pembekuan akun tanpa Google **otomatis menyala pada tenggat itu** |
| `GOOGLE_LINK_FREEZE_EXEMPT` | `peninjau_play` | Akun peninjau Play. Akun staf (`semantic`, peran `wuzz_admin`) harus sudah menautkan Google atau ikut dibekukan |
| `MIN_MOBILE_BUILD` | **93** sejak 30 Des 2026 setelah build `1.58.0 (93)` aktif di Play Production (sebelumnya `90`). | Build di bawah batas mendapat HTTP 426 (`APP_UPDATE_REQUIRED`) atau WS 4426 (terverifikasi probe build `92` → `426`, build `93` → `200`). Naikkan setelah versi pengganti aktif di Production. |
| `LATEST_MOBILE_BUILD`, `LATEST_MOBILE_VERSION`, `APK_DOWNLOAD_URL`, `PLAY_STORE_URL` | Latest **97 / 1.61.0** sejak 2 Jan 2027 setelah AAB R2 disetujui di Play Console (sebelumnya `95 / 1.59.0`). | `GET /api/app/version?platform=android&channel=play` mengembalikan minimum, latest, dan tautan Play. Kanal APK memakai URL unduh yang dikonfigurasi untuk sideload. |
| `STORAGE_DRIVER` | `r2` | Wajib unggah langsung ke R2 lewat signed URL. **Dilarang fallback unggah lewat VPS** (semua jenis media). Env R2: `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET`, `R2_PUBLIC_BASE_URL`. Env Supabase dibiarkan agar media lama tetap bisa dihapus |
| `UPLOAD_ORPHAN_SWEEP`, `UPLOAD_ORPHAN_MIN_AGE_HOURS` | **kosong (mati)**, 72 | Penyapu unggahan yatim (kode 5 Nov 2026, sudah dideploy; sakelar masih kosong). Tiket unggah dicatat otomatis ke `upload_tickets` begitu backend baru jalan; penyapu baru bekerja bila `UPLOAD_ORPHAN_SWEEP=dry` (hanya log `[UploadSweep]`) atau `true` (antrekan hapus). Urutan aman: deploy dengan sakelar kosong, tunggu ≥ 4 hari agar ada tiket yang matang (umur minimum 72 jam), set `dry`, baca log satu-dua siklus (satu siklus per jam) dan cocokkan hitungan dengan inventaris terpisah (log versi Fase 1 tidak memuat contoh URL), baru `true`. Nilai tak dikenal = mati. Umur minimum tidak bisa di bawah 24 jam. Ubah lalu `docker compose up -d`. |
| `STARS_ENABLED`, `PAID_GROUPS_ENABLED`, `STARS_TEST_GRANTS` | `STARS_ENABLED=true` dan `PAID_GROUPS_ENABLED=true` sejak 15 Nov 2026 ±13.05 WIB. `STARS_TEST_GRANTS` sempat `true` (sengaja, untuk uji) lalu **dikosongkan pengguna 15 Nov 2026** | Star & grup berbayar (V2 Tahap 2a, kode 14 Nov 2026). **15 Nov 2026: pengguna memutuskan membuka Star untuk umum tanpa menunggu gerbang Tahap 0 B/C (risiko diterima, `plans/backlog/STARS_STAGE0.md` bagian 4).** Urutan menyalakan untuk pengguna: (1) rekening bank di profil pembayaran Play; (2) harga final paket `star_50/100/500` di Play Console dan `star_settings` di `/admin/stars`; (3) deploy backend + frontend yang memuat "Daftar menjadi Creator" dan daftar pembelian admin; (4) build 78+ tayang di Produksi, lalu `MIN_MOBILE_BUILD=78` (**selesai 21 Nov 2026**) (build 77 belum punya peringatan saldo saat hapus akun yang dijanjikan `/terms`); (5) `STARS_ENABLED=true`, `PAID_GROUPS_ENABLED=true`, `STARS_PLAY_BILLING=true` + kunci, **`STARS_TEST_GRANTS` tetap kosong**, `docker compose up -d`; (6) cek badge sakelar di `/admin/stars`, lalu satu pembelian nyata dengan akun yang bukan penguji lisensi dan refund dari Play Console (**pembelian nyata terbukti 15 Nov 2026 ±15.37 WIB dengan APK 1.46.0 di HP pengguna, sengaja tidak di-refund**; status 21 Nov 2026: (2), (3), (4), dan (5) selesai, (1) rekening bank belum; (2) angka final diputuskan 21 Nov 2026 (`plans/backlog/STARS_STAGE0.md` bagian D), `group_price_max`=1000 diterapkan di `/admin/stars`). Pendaftar Creator memicu pesan ke saluran `MODERATION_NOTIFY` (grup Telegram moderasi; tanpa nama, tautan `/admin/stars` khusus admin). Untuk uji: nyalakan sementara (`PAID_GROUPS_ENABLED` dan `STARS_TEST_GRANTS` hanya berlaku bila `STARS_ENABLED=true`), uji dengan akun uji, lalu matikan lagi; `STARS_TEST_GRANTS` membuat Star tanpa uang. Angka di tabel `star_settings` (`/api/admin/stars/settings`). Aturan: `docs/domains/STARS_WALLET.md`. |
| `STARS_PLAY_BILLING`, `PLAY_PACKAGE_NAME`, `PLAY_SERVICE_ACCOUNT_JSON` (atau `PLAY_SERVICE_ACCOUNT_FILE`), `PLAY_TEST_PURCHASE_ALLOWLIST` | **`true` sejak 15 Nov 2026 ±13.05 WIB** (log `⭐ Star aktif (… pembelian Play: true)`); `PLAY_TEST_PURCHASE_ALLOWLIST` bawaan **kosong (fail-closed)** sejak 20 Des 2026 | Pembelian Star lewat Google Play (V2 Tahap 2b, kode 14 Nov 2026). Butuh `STARS_ENABLED=true` dan kunci service account (terpisah dari FCM). **Di VPS pakai `PLAY_SERVICE_ACCOUNT_JSON` berisi JSON satu baris** (sama seperti `FCM_CREDENTIALS`), karena `docker-compose.yml` tidak me-mount berkas; `_FILE` hanya untuk lokal. **`PLAY_TEST_PURCHASE_ALLOWLIST`** (CSV **username WuzzChat** atau `user_id`, bukan email Google; case-insensitive) adalah jaring pengaman lapis kedua di server: bila kosong, seluruh pembelian kartu uji Google Play (`IsTest=true`) ditolak `403 test_purchase_disabled` walau akun masih ada di daftar *License Testers* Play Console (pembelian uang nyata tetap normal 100%). **Cara uji sementara pakai kartu uji di produksi:** (1) tambahkan `PLAY_TEST_PURCHASE_ALLOWLIST=<username_wuzz>` (mis. `PLAY_TEST_PURCHASE_ALLOWLIST=mhdarifsetiawan` atau beberapa akun dipisah koma) di `~/wuzz-chat/backend/.env` VPS; (2) jalankan `cd ~/wuzz-chat/backend && docker compose up -d` (cek log startup: `🧪 Daftar putih pembelian uji Play: N entri diizinkan`); (3) setelah uji selesai, hapus/kosongkan baris tersebut lalu `docker compose up -d` lagi agar kembali *fail-closed*. Kunci kosong/rusak = fitur tetap mati dan log `⚠️ Pembelian Star (STARS_PLAY_BILLING) tidak aktif`. Menyalakan worker per jam (konsumsi tertunda + pembalikan voided). Daftar pembelian semua pengguna dan utang: `/admin/stars` (kartu "Pembelian Star"); refund uang dilakukan di Play Console, Star dibalik otomatis pada sapuan per jam. Rincian: `plans/backlog/STARS_PLAY_BILLING.md`. |
| `star_settings` dinamis (`/admin/stars`, kode 12 Des 2026): `open_creators_enabled`, `public_paid_groups_enabled`, `non_kyc_price_max`, `creator_min_account_age_days`, `escrow_expiry_days`, `auto_kick_on_void` | Bawaan DB: `open_creators_enabled=false`, `public_paid_groups_enabled=false`, `non_kyc_price_max=100`, `creator_min_account_age_days=7`, `escrow_expiry_days=7`, `auto_kick_on_void=true` | **Urutan rollout aman (Cara 1, tanpa mengganggu APK 1.46.0/78 & 1.46.1/79):** (1) deploy backend VPS + Web Admin Vercel dengan kedua saklar tetap **`false`**; (2) untuk uji di HP memakai APK lokal (`-PskipSmartBump`), nyalakan sementara di `/admin/stars` lalu matikan kembali setelah selesai uji; (3) nyalakan permanen untuk umum hanya setelah build mobile `1.47.0 (80)` tayang di Play Store. Tidak butuh restart/redeploy VPS saat mengubah dari `/admin/stars`. Aturan lengkap: `docs/domains/STARS_WALLET.md`. |
| `LIVEKIT_URL`, `LIVEKIT_API_KEY`, `LIVEKIT_API_SECRET`, `LIVE_WORKER_INTERVAL_SECONDS` + `live_settings` dinamis (`/admin/live`, kode 14–15 Des 2026) | Bawaan DB *fail-closed*: `live_enabled=false`, `paid_live_enabled=false`, `live_gifts_enabled=false`, `paused_slot_purchase_enabled=false` | Exclusive Group Live Streaming V1 (`docs/domains/GROUP_LIVE_STREAMING.md`). Media plane memakai `LiveMediaProvider`: tahap uji memakai LiveKit Cloud Free Tier (proyek `wuzz-chat-live`, service account key `wuzzchat-backend`, webhook `https://chat-api.wuzzhub.id/api/webhooks/livekit` untuk event `room_started`, `room_finished`, `participant_joined`, `participant_left`). Migrasi ke Self-Hosted LiveKit VPS cukup mengganti 3 env `LIVEKIT_*` + `docker compose up -d` tanpa update APK. **Kredensial:** disimpan hanya di `~/wuzz-chat/backend/.env` VPS (`chmod 600`) & `backend/.env` lokal (gitignored); catatan lokal di `docs/local/LIVEKIT_ACCESS.md` (gitignored). Jangan nyalakan `live_enabled=true` permanen di `/admin/live` sebelum uji fisik silang 2 HP tuntas (deklarasi Play Console FGS `camera\|microphone` sudah disetujui pada rilis `81 / 1.47.1`). |
| `VOICE_LIVEKIT_URL`, `VOICE_LIVEKIT_API_KEY`, `VOICE_LIVEKIT_API_SECRET` + `voice_room_settings` (`/admin/voice`) & `pro_plan_settings` (`/admin/plans`) (V2 29 Des 2026) | Env opsional (kosong = fallback ke `LIVEKIT_*` Cloud); bawaan DB *fail-closed* `voice_enabled=false`, `pro_purchase_enabled=false` | Obrolan Suara V2 (Hybrid Self-Host VPS Jakarta via `backend/ops/livekit-voice/`, webhook `/api/webhooks/livekit-voice`, Standby `<=1` org, Anti-Zombie, Opus DTX, Free 60m/hari WIB vs PRO 24 jam, `member_permissions.start_voice_room=true` untuk Meeting & Podcast gratis, backward-compatible APK `1.55.0` via opt-in `supports_standby`) + pembelian mandiri Paket PRO (`300 Star / 30 hari`, SKU Play `star_pro_30d`). Untuk mengaktifkan Self-Host VPS: tambah DNS `A` `rtc.wuzzhub.id` (DNS-only non-proxy), buka Firewall Tencent `UDP 7882` & `TCP 7881`, pasang SSL Nginx + container `wuzz-livekit-voice`, lalu isi 3 env `VOICE_LIVEKIT_*`. |
| `MEDIA_RETENTION_DAYS` | 1 | Hanya `PurgeWorker` yang menghapus berkas; ACK unduhan tidak menghapus |
| `JWT_SECRET` | **Wajib disetel, minimal 32 byte** (non-placeholder) | Sejak Security Hardening Wave 1 (`CRIT-01`, 23 Des 2026), backend bersifat *fail-closed* saat startup dan menolak boot jika kosong, `< 32` byte, atau memakai placeholder lama. |
| `REQUIRE_PASSWORD_FOR_GOOGLE_LINK` | `false` (default, Opsi 4A) | Sakelar naik ke **Opsi 4B** (`HIGH-04`): bila `true`, `POST /api/auth/me/google` mewajibkan password saat ini untuk akun ber-password. Nyalakan hanya setelah APK mobile baru mengirim field `password`. |
| `TRUSTED_PROXY_CIDRS` | `127.0.0.1/32,::1/128,172.16.0.0/12,10.0.0.0/8` (default) | Daftar CIDR reverse proxy tepercaya (selaras bridge Docker + Nginx VPS) yang diizinkan memasok IP klien pada rate limiter (`HIGH-08`). |
| `TRUSTED_PROXY_HEADER` | `X-Real-IP` (default) | Header IP klien yang dibaca dari proxy tepercaya (selaras `proxy_set_header X-Real-IP $remote_addr` di Nginx VPS). Header lain seperti `CF-Connecting-IP`/`True-Client-IP` diabaikan agar tidak bisa di-spoof. |
| `CORS_ALLOWED_ORIGINS` | `https://chat.wuzzhub.id,https://wuzz-chat.vercel.app` (default fail-closed) | Allowlist origin web untuk REST & WS (`MED-02`). Kosong tidak lagi membuka `*`; `Origin: null` selalu ditolak; wildcard hanya subdomain satu level ketat (`https://*.domain`). |
| `ENABLE_API_DOCS` | `false` (default) | Sakelar halaman dokumentasi `/api/docs` dan `/api/openapi.yaml` (`MED-06`). Bawaan mati di produksi untuk mengurangi eksposur skema & ketergantungan CDN Scalar. |
| `MODERATION_NOTIFY`, `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID` | bot moderasi ke chat pribadi pemilik | Pesan hanya metadata + tautan. Pindah ke grup = ganti chat id + `docker compose up -d` |
| `REPORT_EVIDENCE_RETENTION_DAYS` | 90 | Worker tiap 6 jam; bukti yang ditahan tidak dihapus |
| `DATABASE_URL`, `REDIS_URL` | Postgres Supabase (Seoul, pooler), Upstash Redis | Setiap putaran ke DB ±171 ms; lantai API = 2 putaran |

**Frontend (Vercel, build-time):** `NEXT_PUBLIC_WEB_PAUSED=true` (web dijeda, `WebPausedGate`), `NEXT_PUBLIC_APK_URL` = tautan Play Store (28 Okt 2026), `NEXT_PUBLIC_SUPPORT_EMAIL` menimpa email dukungan bawaan. Mengubahnya butuh rebuild. Pengecualian route gate (`WEB_PAUSED_EXEMPT_PREFIXES` di `frontend/lib/app-download.ts`): `/u`, `/g`, `/sub`, `/room`, `/join` (undangan grup privat, 14 Nov 2026), `/transfer/share`, `/admin`, serta rute legal `/privacy`, `/terms`, `/delete-account`, `/child-safety` dan keempat padanannya di `/en/`. `app-ads.txt` dilayani sebagai berkas statis (`frontend/public/`), tidak lewat gate.

**R2 (Cloudflare):** bucket `wuzzchat`, domain publik `media.wuzzhub.id`, CORS untuk `https://chat.wuzzhub.id`, Cache Rule **Bypass cache** untuk hostname itu, lifecycle rule hanya untuk awalan `video/` (hapus setelah 3 hari). **Jangan** pasang aturan lifecycle tanpa awalan: avatar dan media Feed ada di bucket yang sama. Batas video 25 MB / 60 dtk. **Rekomendasi keamanan header:** aktifkan Cloudflare Transform Rule (*Modify Response Header*) untuk menambahkan `X-Content-Type-Options: nosniff` pada hostname `media.wuzzhub.id`. **Kuota & blok `.apk` dinamis (23 Des 2026):** dikelola langsung di `/admin/uploads` (`upload_settings`, bawaan `100` file / `250` MB per 24 jam, `exempt_admin=true`, `block_apk_uploads=true`; isi `0` atau matikan sakelar kuota untuk mode tanpa batas tanpa restart VPS).

**LiveKit Cloud / Media Plane (`lk` CLI v3+):** proyek `wuzz-chat-live` (paket gratis *Build* $0/bln untuk uji; catatan ID & prosedur akses lokal di `docs/local/LIVEKIT_ACCESS.md`, gitignored). Perintah harian: `lk room list` (cek room aktif), `lk project webhook list` & `lk project webhook test <ID>`, `lk project key list`. Prosedur rotasi kunci aman (tanpa kehilangan akses): buat kunci service account baru (`lk project key create --service-account`) → perbarui `--signing-key` webhook → ganti `LIVEKIT_API_KEY`/`LIVEKIT_API_SECRET` di VPS `~/wuzz-chat/backend/.env` (`chmod 600`) + `docker compose up -d` → uji webhook → baru hapus kunci lama. Bila nanti pindah ke Self-Hosted LiveKit VPS, cukup ganti 3 env `LIVEKIT_*` tanpa ubah kode/APK. Rincian: [`domains/GROUP_LIVE_STREAMING.md`](domains/GROUP_LIVE_STREAMING.md) bagian 4.

### Mode pemeliharaan API di Nginx

Konfigurasi ada di [`backend/nginx-wuzz.conf`](../backend/nginx-wuzz.conf).
Sakelar berlaku pada virtual host API. Saat aktif, request aplikasi dan upgrade
WebSocket baru mendapat JSON `503 MAINTENANCE_MODE` dengan `Retry-After: 60`
dan `Cache-Control: no-store`. Web yang origin-nya ada di allowlist dapat
menerima respons tersebut setelah preflight. APK lama mungkin menampilkan
pesan gangguan koneksi umum. Enam puluh detik adalah jeda percobaan ulang,
sedangkan waktu selesai bergantung pada hasil pemeriksaan backend.

1. **Pasang sekali.** Di VPS, cadangkan konfigurasi virtual host aktif dan
   gabungkan blok maintenance dari repo. Letakkan `map` pada konteks `http`,
   serta pemeriksaan flag dan named location pada virtual host HTTPS API.
   Pertahankan pengaturan Certbot dan setelan lokal. Cocokkan allowlist origin
   web dengan `CORS_ALLOWED_ORIGINS`. Jalankan `sudo nginx -t && sudo systemctl reload nginx`.
2. **Aktifkan sebelum restart backend.** Jalankan
   `sudo touch /etc/nginx/wuzz-chat-maintenance.enabled`. Dari luar backend,
   `curl -si https://chat-api.wuzzhub.id/api/config` harus menampilkan `503`,
   `Retry-After: 60`, dan `MAINTENANCE_MODE`. Koneksi WebSocket yang sudah
   tersambung baru ditutup saat backend dihentikan. Worker internal dan writer
   database mengikuti prosedur pemeliharaan masing-masing.
3. **Deploy dan cek lewat loopback VPS.** Periksa
   `curl -fsS http://127.0.0.1:8080/health` dan
   `curl -fsS http://127.0.0.1:8080/api/config`. Public `/health` juga memberi
   `503` selama maintenance. Sesudah cutover, kedua field
   `follow_contact_enabled` dan `contact_policy_enforced` harus `true` pada
   operasi normal. Saat recovery hanya `contact_policy_enforced` tetap `true`.
4. **Buka kembali.** Setelah backend sehat, jalankan
   `sudo rm -f /etc/nginx/wuzz-chat-maintenance.enabled`. Cek API publik,
   login, DM, dan panggilan. Bila backend gagal, pertahankan flag sampai
   backend yang sehat tersedia. Menyalakan dan mematikan flag tidak perlu
   reload Nginx. Flag tetap ada bila VPS restart.

**Verifikasi lokal, 25 Desember 2026.** Nginx 1.18 lulus uji konfigurasi TLS
loopback, proxy normal, HTTP 503 dan header maintenance, preflight web,
penolakan origin di luar allowlist, penolakan upgrade WebSocket saat aktif,
respons ketika backend mati, dan pemulihan setelah flag dihapus.

**Terpasang di VPS, 25 Desember 2026.** Pengguna menjalankan pemasangan.
Pemeriksaan SSH setelah pemasangan mengonfirmasi konfigurasi tersedia dan
API sehat. Pengujian berikutnya membuktikan HTTP 503 selama Maintenance Penuh
dan pemulihan popup di APK utama setelah flag dilepas.

**Klien Android rilis Follow.** Aplikasi menampilkan satu popup saat menerima
HTTP 503 dengan kode `MAINTENANCE_MODE`. Jika koneksi WebSocket gagal, aplikasi
memeriksa `/api/config`. Percobaan berikutnya mengikuti `Retry-After`; popup
menutup otomatis setelah konfigurasi kembali berhasil dibaca. Sesi dan draf
dipertahankan. Saat backend memakai mode lama, APK baru tetap memakai alur
pertemanan lama. Pada cutover atau recovery, kebijakan kontak tetap ditentukan
oleh backend.

#### Dashboard Maintenance

**Status akhir sesi 26 Desember 2026.** Dashboard dan controller VPS terpasang.
Operator mengembalikan mode Normal setelah rollout dan konfigurasi publik
terverifikasi HTTP 200. Saat Maintenance Fitur diuji sebelumnya, akun penguji
tetap dapat mengakses chat, sementara permintaan umum menerima HTTP 503
`MAINTENANCE_MODE` dengan `Retry-After` 60 detik. [Bukti cutover dan rilis](plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).

`/admin/maintenance` mengelola sakelar Nginx melalui proses
`wuzz-maintenance-control` di VPS. Dashboard tetap dapat dibuka lewat tautan
**Panel Maintenance** di layar masuk admin ketika backend chat berhenti.
Gunakan kunci maintenance terpisah yang disimpan operator di pengelola kata
sandi. Dashboard menahan kunci di memori tab sampai panel dikunci atau ditutup.
Kunci admin WuzzChat biasa tetap dipakai untuk menu dashboard lain.

Panel menulis `/var/lib/wuzz-maintenance/enabled`. Flag manual di
`/etc/nginx/wuzz-chat-maintenance.enabled` tetap dapat dipakai melalui SSH.
Nginx mengaktifkan Maintenance Penuh jika salah satu flag ada. Panel menolak membuka
akses bila flag manual masih dipasang atau backend belum merespons pemeriksaan
`http://127.0.0.1:8080/health`. Operator tetap memeriksa kesiapan database dan alur
aplikasi sebelum membuka akses. Perubahan flag langsung berlaku untuk
permintaan baru tanpa reload Nginx. Backend dengan mount maintenance juga
memutus WebSocket ketika panel mengaktifkan Maintenance Penuh. Untuk cutover
offline dengan sakelar manual, hentikan backend seperti biasa.

**Maintenance Fitur.** Admin utama dapat mencari username lewat **Tambah Akun**
dan menghapus akun dari daftar. Kebijakan akses memakai ID akun terverifikasi.
Mode dan daftar disimpan secara atomik di `/var/lib/wuzz-maintenance/feature.json`
tanpa tabel database baru. Docker Compose memasang direktori itu secara read-only
untuk backend. Backend memeriksa login, API, WebSocket, dan penerima push, serta
memutus koneksi WebSocket akun di luar whitelist. Akun penguji memakai build
Android yang mengirim sesi ke pemeriksaan konfigurasi, termasuk saat pemulihan
popup. Perbarui APK penguji sebelum mengaktifkan mode ini. Daftar tetap tersimpan
ketika beralih ke **Normal** atau **Maintenance Penuh**. Maintenance Fitur hanya
dapat diaktifkan jika backend dapat membaca kebijakan di mount dan whitelist
berisi minimal satu akun.

**Pemasangan awal di VPS.** Push frontend akan memicu build saat integrasi Git
Vercel untuk branch tersebut aktif. Unit systemd dan konfigurasi Nginx dipasang
sekali oleh operator VPS. Maintenance Penuh memakai popup yang sudah ada.
Maintenance Fitur memerlukan rilis Android yang menyertakan perbaikan cek sesi.

Untuk pemasangan dengan helper, siapkan binary bernama `wuzz-maintenance-control`,
unit systemd, dan `backend/ops/install-maintenance-control.sh` dalam satu
direktori privat di VPS. Operator menjalankan
`sudo bash install-maintenance-control.sh [accounts.json]`. Argumen opsional
berisi objek JSON dengan username sebagai key dan UUID akun sebagai value.
Helper mencadangkan vhost, menguji konfigurasi Nginx, dan memasang daftar awal
hanya saat mode **Normal**. File kunci tetap tersimpan di VPS dengan mode `0600`.

1. Build controller dari `backend/` untuk arsitektur VPS dengan
   `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /tmp/wuzz-maintenance-control ./cmd/maintenance-control`.
   Salin binary dan `backend/ops/wuzz-maintenance-control.service` ke VPS.
2. Buat akun sistem `wuzz-maintenance` dengan grup bernama sama dan tanpa login.
   Pasang binary sebagai root di `/usr/local/bin/wuzz-maintenance-control`
   dengan mode `0755`, dan unit di `/etc/systemd/system/` dengan mode `0644`.
   Buat kunci dengan `openssl rand -hex 32`, simpan di pengelola kata sandi,
   lalu letakkan nilainya di `/etc/wuzz-maintenance-control.token` dengan pemilik
   `root:root` dan mode `0600`. Systemd meneruskan berkas sebagai credential
   ke layanan. Untuk rotasi, ganti berkas token dan restart unit.
3. Jalankan `sudo systemctl daemon-reload && sudo systemctl enable --now wuzz-maintenance-control`.
   Dari VPS, pastikan `http://127.0.0.1:18089/api/ops/maintenance` memberi
   `401` tanpa kunci.
4. Cadangkan vhost API aktif. Gabungkan blok `/api/ops/maintenance`, blok yang
   menutup endpoint internal `/internal/maintenance/ready`, dan pemeriksaan
   `/var/lib/wuzz-maintenance/enabled` dari
   [konfigurasi Nginx](../backend/nginx-wuzz.conf) ke vhost HTTPS yang sama.
   Jalankan `sudo nginx -t && sudo systemctl reload nginx`. Pertahankan aturan
   TLS, CORS, dan proxy lokal. Pastikan endpoint publik juga memberi `401`
   tanpa kunci. Periksa status dari dashboard sebelum menjadwalkan maintenance.

Jika panel tidak tersedia saat mode dashboard aktif, pulihkan backend hingga
sehat lalu hapus flag dashboard dengan
`sudo rm -f /var/lib/wuzz-maintenance/enabled`. Bila flag manual juga ada,
ikuti langkah pemulihan manual di atas.

### Status VPS di dashboard admin

`/admin/vps-status` menyediakan pemakaian disk, tren CPU dan RAM dua jam,
ukuran cache build, status backend/Nginx/Coturn, backup terbaru, commit checkout,
minimum build Android, dan mode layanan. Panel tersedia untuk Admin Utama.
Snapshot lebih lama dari lima menit diberi label **Data kedaluwarsa**.

1. Setelah checkout VPS memuat fitur ini, jalankan
   `bash "$HOME/wuzz-chat/backend/ops/install-vps-status.sh"` sebagai akun
   deploy. Installer mengambil snapshot awal dan menjadwalkan pengumpulan
   setiap dua menit lewat cron akun itu.
2. Deploy ulang backend supaya volume baca-saja dan endpoint ikut aktif.
   Pengumpul menulis ke `~/.wuzz-vps/status/status.json` secara atomik.
   Runtime backend hanya menerima direktori snapshot. Berkas operasi dan log
   pengumpul tetap berada di direktori induk yang hanya dapat diakses deploy.
3. Buka **Sistem → Status VPS** dari dashboard yang sudah dibuild dan cek
   waktu pemeriksaan. Bila data kosong, cek `~/.wuzz-vps/collect.log` di VPS.
   Panel mengikuti ketersediaan backend. Saat Maintenance Penuh panel ini
   menampilkan status tidak tersedia. Panel Maintenance biasa tetap terpisah.

Pengumpul otomatis menampilkan arsip terbaru dari folder backup cutover dan
menggunakan `pg_restore --list` secara lokal jika image `postgres:18-alpine`
tersedia. Hasil `Daftar isi terbaca` memverifikasi daftar isi arsip. Pengujian
restore adalah prosedur terpisah. Angka target cache berasal dari pengaturan
cron 8 GB. Jadwal pengumpul dan jadwal penghapusan cache berjalan terpisah.

### Penyimpanan di dashboard admin

Buka **Sistem → Penyimpanan**. Deploy dashboard dan backend secara berdekatan.
Kolektor sistem yang sudah terpasang membaca skrip dari checkout VPS sehingga
mengambil rincian Docker pada siklus berikutnya setelah checkout diperbarui.
Bila cron belum terpasang, ikuti [langkah Status VPS](#status-vps-di-dashboard-admin).
Kedua halaman memakai pengukuran `docker system df` yang sama setiap dua menit.
Ukuran Docker merupakan estimasi per kategori. Jangan menjumlahkannya untuk
menghitung ruang fisik yang pasti karena layer dapat berbagi ruang.

Kolektor backend mulai bekerja 20 detik setelah start dan mengecek setiap jam
untuk menyimpan satu hasil lengkap per bucket per tanggal UTC. Ia memakai
kredensial backend yang sudah terpasang dengan izin daftar objek. Setiap
pengukuran memiliki batas 500 halaman dan tiga menit. Hasil yang berhasil disimpan
hingga 30 hari. Bila belum ada pengukuran, cek log backend untuk
`[StorageHistory]`, izin daftar objek, dan ukuran bucket. Sampel di atas 26 jam
ditandai kedaluwarsa. Pengukuran R2 mengikuti konfigurasi `VPS_STATUS_DIR` yang
sama dengan Status VPS.

Panel **Bucket Feed privat** memakai riwayat terpisah. Panel juga menampilkan
jumlah percobaan baca ke R2, pengiriman yang gagal, byte gambar yang dikirim dan
rata-rata waktu dari awal baca R2 sampai pengiriman selesai. Penghitung agregat
mulai dari nol pada setiap proses backend. Ambil selisih dua pengukuran dalam
proses yang sama untuk mengukur satu periode. Bandingkan dengan operasi pada
dashboard R2 dan penggunaan bandwidth penyedia VPS untuk menilai biaya.

Pembacaan status purge dibatasi tiga detik dan hanya menampilkan maksimal 50
kejadian permanen terbaru. Antrean memakai jadwal pemeriksaan worker yang sudah
ada. Catatan kegagalan permanen mulai dikumpulkan sejak deploy backend. Periksa
respons tanpa sesi (401), lalu verifikasi angka Docker, waktu pengukuran R2, dan
bagian purge dari dashboard dengan sesi Admin Utama.

### Audit grup yatim di dashboard admin

Buka **Sistem → Audit Grup Yatim** (`/admin/orphan-groups`, khusus Admin Utama).
Panel ini 100% baca-saja (`GET /api/admin/orphan-groups`, transaksi `READ ONLY`
di PostgreSQL, gerbang `requireAdminDiagnostics`: 401 anonim, 403 non-Admin
Utama, 405 non-GET, `Cache-Control: private, no-store`). Laporan memisahkan grup
induk (`grp_`) tanpa anggota berperan `creator` menjadi dua kategori:
1. **Kosong (0 anggota):** menampilkan sangkutan pesan, media, sub-forum,
   tautan undangan, pengaturan berbayar, escrow `held`, referensi transaksi Star,
   dan sesi Live aktif.
2. **Masih beranggota (≥ 1 anggota):** menampilkan sangkutan yang sama beserta
   kandidat pewaris teratas baca-saja (prioritas admin terlama, lalu anggota
   terlama) untuk bahan tinjauan admin sebelum menyepakati tindakan pemulihan.

Tersedia tombol **Ekspor CSV** (dengan proteksi *formula injection*) dan
**Ekspor JSON**. Tidak ada aksi mutasi data di panel ini.

Untuk penghapusan grup terjadwal (soft-delete 7 hari), backend menjalankan
`GroupPurgeWorker` (interval 15 menit) yang melakukan *re-check* atomik terhadap
grup berstatus `pending_deletion` dengan `purge_after <= now`, menghapus data
non-keuangan, melepas media R2 lewat `MediaReleaser`, dan tetap mempertahankan
catatan keuangan Star, riwayat Live, serta tabel `group_ownership_audit`.

### Follow/privasi kontak P7 — cutover produksi selesai

Operator melakukan cutover 25 Desember 2026 dengan backup online dan offline
Supabase PostgreSQL serta preflight pada seal paused. Backend aktif dan
`/api/config` mengonfirmasi kedua flag kontak bernilai true. [Bukti cutover dan rilis](plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).

Runner `backend/cmd/follow-contact-migrate` memakai DSN eksplisit
`FOLLOW_MIGRATION_DSN`, tanpa `.env`. Prosedur baru: schema → stop seluruh
writer/worker/cron/socket → pause -offline **sebelum snapshot** → backfill setiap
tenant -offline → preflight → activate -offline → mulai binary P7 seragam.
DB harus sudah mempunyai skema dasar. Urutan ini digunakan saat cutover produksi.

Seal global `follow_contact_cutover` tanpa baris mempertahankan legacy, paused
menolak startup P7, active mengaktifkan follow/DM/call/profil/legacy/game mutual
bersama. Preflight harus menunjukkan source_unchanged=true, incomplete_phases=0,
unmapped_users=0. Periksa juga statistik anomali ledger. Snapshot P1 yang dibuat
sebelum certified pause tidak dapat disertifikasi retroaktif. Jangan menghapus
ledger untuk rerun; restore salinan pra-backfill yang masih offline atau tinjau
migrasi versi baru. Tidak ada dual-write atau rekonsiliasi delta yang otomatis
menebak grant; delta nonnol menahan cutover.

`-offline` menyatakan operator telah menghentikan semua writer; bukan detektor
node lama. Jangan menjalankan proses apa pun yang menulis sumber selama jeda,
termasuk di antara preflight/activate/startup. Seal bukan pagar terhadap binary
pra-P7 yang masih berjalan. Seluruh gate backend berasal dari seal, bukan env
aktivasi terpisah. Android aplikasi utama membaca flag server. Gate Follow web tetap tertutup.

Env baru `FOLLOW_CONTACT_RECOVERY=true` lalu restart **binary P7 yang sama**
menahan follow/unfollow/review/PATCH privasi, termasuk toggle privat lewat profil,
tetapi tetap menegakkan nobody/revoked/block, DM/call/revoke/clear. False membuka
mutasi kembali tanpa rerun. Jangan rollback ke binary yang mengabaikan seal dan
kebijakan baru. Jangan menghapus marker atau mengembalikan backup lama di atas
keputusan pengguna setelah aktivasi.

`/api/config` membedakan follow_contact_enabled (active dan bukan recovery) dari
contact_policy_enforced (active termasuk recovery). Pemeriksaan Maintenance
memakai no-store dan sesi pengguna bila tersedia. Otorisasi setiap aksi
diperiksa server. Operasi legacy yang diganti menghasilkan 426. Block/unblock
dan riwayat tetap tersedia.

Verifikasi yang masih terbuka mencakup matriks lintas versi di dua HP, FCM
produksi pada background dan layar terkunci, dan latihan recovery dengan data
representatif. [Prosedur dan bukti P7](plans/active/FOLLOW_P7_HANDOVER.md).

## 3. Rilis Mobile (Android)

- **Label role English:** deploy backend terlebih dahulu agar migrasi `group_role_labels.display_label_en` berjalan, lalu deploy `/admin/roles`. Untuk role `creator`, isi label utama `Pemilik` dan label English `Owner` sesuai kebutuhan. Pastikan `GET /api/config` mengembalikan kedua label dan periksa bubble grup serta Info Grup di APK yang mendukung pemilihan bahasa label.

- Skrip rilis ada **di luar repo**: `~/wuzz-releases/build-release.sh full|aab` (butuh TTY; meminta kata sandi keystore sendiri; AI tidak menjalankannya dan tidak pernah meminta kata sandi di chat).
  - `full` = APK (channel `apk`, smart-bump menaikkan versi) lalu AAB (channel `play`) di versi yang sama. `aab` memakai versionCode yang sama dan **ditolak Play**; jangan dipakai untuk build baru.
  - Skrip mensyaratkan working tree bersih, mengarsipkan ke `~/wuzz-releases/<versi>-<build>/` (APK/AAB, `mapping.txt`, source map Hermes, `SHA256SUMS`, `BUILD_INFO`), dan memverifikasi bundle serta tanda tangan.
  - **Jebakan:** skrip meninggalkan repo di branch `main` dengan bump `app.json`/`package.json` belum di-commit. Jalankan `git branch --show-current` sebelum commit; pindah ke `dev` (bila `main`=`dev`) lalu commit. Pernah beberapa commit nyasar ke `main`.
  - `mapping.txt` dan source map **rahasia** (jangan ke Drive publik, repo, atau chat); salin sebelum build berikutnya menimpanya. Pembacaan crash: [`CRASH_REPORTING.md`](CRASH_REPORTING.md).
- **Build APK uji tanpa bump:** atas permintaan eksplisit, jalankan `./docs/local/build-apk-qa.py build` dari root repo. Tambahkan `--install --smoke` jika pengguna meminta instalasi USB dan uji buka aplikasi. Smoke test memastikan aplikasi dapat diluncurkan. Skenario fitur tetap diuji sesuai permintaan.
- Helper `docs/local/build-apk-qa.py` dan panduan `docs/local/APK_BUILD_NO_BUMP.md` hanya ada di laptop yang sudah disiapkan. Gunakan sesi desktop akun pemilik GNOME Keyring. `./docs/local/build-apk-qa.py check` memverifikasi kredensial tanpa build. Jika keyring terkunci, buka lewat sesi desktop. Jika entri hilang atau password berubah, pengguna dapat menyimpannya ulang dengan `./docs/local/build-apk-qa.py enroll` dan input tersembunyi.
- Di lingkungan yang punya signing lokal dan pohon Android tetapi belum punya helper, perintah build dari `mobile/android` adalah `./gradlew assembleRelease -PskipSmartBump -x :app:uploadCrashlyticsMappingFileRelease`. Gradle memerlukan `WUZZ_KEYSTORE_PATH`, `WUZZ_KEY_ALIAS`, `WUZZ_KEYSTORE_PASSWORD`, dan `WUZZ_KEY_PASSWORD`. Sediakan melalui lingkungan signing lokal. Verifikasi versi dan sertifikat kedua APK. Pemasangan uji memakai `adb install -r`; hentikan jika tanda tangan berbeda untuk melindungi data dan kunci E2EE perangkat.
- `mobile/android/` di-gitignore (hasil `expo prebuild`). Perubahan pengaturan native dari `app.json` atau plugin harus tercermin di pohon Android sebelum build. Rincian ada di [konteks mobile](context/MOBILE.md).
- Pola pemeriksaan APK/AAB baru: versi dengan `aapt dump badging`, tanda tangan dengan `apksigner verify --print-certs`, cocokkan source map dengan working tree, cari string fitur baru di bundle kedua ABI, arsipkan.
- Smart-bump: commit bertipe `feat` menaikkan MINOR; versionCode harus unik dan naik. Satu nomor build pernah dipakai beberapa biner berbeda: rilis berikutnya harus nomor baru.
- Build terbaru **1.53.1 (88)** dibuat dari `main` `6c12c64`. APK utama uji di RMX3506 adalah build 87 tanpa bump dengan source yang sama. Lihat status distribusi di bagian 4.

### Dua kunci tanda tangan (penting)

| Sumber | Tanda tangan | Akibat |
|---|---|---|
| APK keystore lokal (Drive, HP uji) | SHA-1 `BE:B3:11:41:...` (release); developer verification juga mendaftarkan kunci `D7:6A` | Tidak bisa di-update dari Play; uninstall menghapus kunci E2EE |
| Build Play (Play App Signing, kunci buatan Google) | SHA-1 `0D:23:63:A1:36:DD:DA:61:A5:F3:A5:9A:7A:25:E2:AB:76:5A:86:16` | Sidik jari ini wajib ada di `assetlinks.json` (sudah memuat dua sidik jari) dan di klien Android OAuth Google Cloud proyek `wuzzchat` |

Jangan menghapus klien OAuth Android lama (keystore). Klien Web `721755234013-ciptsooit78pk1vjmrevkmdaft0malhg.apps.googleusercontent.com` dipakai di `mobile/src/api/config.ts` dan server.

## 4. Play Console

- **Build 1.53.1 (88), 26 Desember 2026.** Play Console menunjukkan rilis aktif di Production untuk empat negara target. VPS menerapkan minimum dan latest build 88. Probe HTTPS build 87 menghasilkan 426 dan build 88 berhasil mengambil config. Backend sehat. Maintenance Fitur masih aktif saat verifikasi. [Riwayat rilis](PLAY_STORE_MIGRATION.md).

- **Wave 1 (24 Des 2026):** rilis Production `1.51.0 (85)` berstatus `Available on Google Play` dengan empat negara target (Indonesia, Malaysia, Singapura, Thailand). Verifikasi bahwa pengguna di negara target dapat memasang build sebelum menaikkan batas versi minimum mobile.
- **Harga Star:** edit harga opsi `buy` untuk SKU `star_50`, `star_100`, dan `star_500` di **One-time products**. Perubahan harga saja bisa disimpan tanpa AAB baru. Jalankan ulang konversi untuk negara yang ingin mengikuti harga IDR baru. Lihat [harga Wave 1 dan petunjuk konversi](play-store/WAVE1_SEA_LISTING.md).
- Produksi: rilis 75 disetujui 28 Okt 2026; 76 (1.44.0) tayang 30 Okt; **77 (1.45.0, ber-billing, sakelar Star mati) dikirim 15 Nov 2026, disetujui dan di-Publish pengguna 15 Nov 2026 (tayang)**. Closed testing (12 penguji opt-in) masih aktif. Data Safety **dipublikasikan ulang 15 Nov 2026** (Info keuangan untuk Star, plus 4 kategori yang ternyata belum pernah tersimpan: Pesan, Aktivitas aplikasi, App info, ID perangkat; catatan "diperbarui 28 Okt" sebelumnya tidak tersimpan di Console). IARC kuesioner baru 15 Nov 2026 (pembelian digital Ya; Brasil 14+). Rincian `PLAY_STORE_LISTING.md` 2.6. **Saat mengisi Data Safety, cek "processed ephemerally" di setiap tipe: Console memilih Yes secara bawaan.** Deklarasi iklan: tanpa iklan, tanpa izin `AD_ID` (**berubah bila SDK AdMob dirilis**, lihat `plans/backlog/ADS_AND_REWARDS_PLAN.md`).
- **Gerbang rilis:** sebelum mengunggah/mempromosikan build yang mengubah data yang dikumpulkan (mis. build dengan iklan atau fitur data baru), perbarui Data Safety memakai `PLAY_STORE_LISTING.md` bagian 2.5, cek ulang IARC, dan pastikan `/privacy`, `/terms`, `/delete-account` sudah tayang. Jangan ubah Data Safety atau jalur Closed saat pengajuan sedang direview atau hitungan penguji berjalan.
- Catatan rilis Play tidak boleh menyebut AI Memory dan tidak menyebut harga/cara bayar Pro. Penguji internal jangan akun yang sama dengan 12 penguji closed.
- **Jebakan Console:** track Open testing memuat rilis 75 ("Superseded"); dua perubahan menggantung (batas 10000 penguji, email umpan balik) ada di "Changes not yet submitted for review". "Managed publishing" aktif: **satu klik "Submit N changes" mengirim semua perubahan tertunda**, jadi jangan menekannya bila menyertakan Open testing. Perubahan tidak bisa dibuang per baris. Ikon perisai di menu kiri = Protected with Play. Halaman Data safety sulit ditemukan: URL `/app-content` mengalihkan ke home; coba `/app-content/data-privacy-security` atau daftar tugas di Dashboard.
- Akun peninjau `peninjau_play` (dibuat lewat API, belum pernah login di aplikasi): jangan login di perangkat sendiri; kata sandi ada pada pengguna. Instruksi App access: `PLAY_STORE_LISTING.md`. Pengguna memutuskan tidak perlu mengujinya di build Play.
- Aset toko: `mobile/assets/store/` (ikon 512, feature graphic 1024x500); screenshot 12 PNG 720x1280 ada di `~/wuzz-releases/screenshots-toko/`.
- **Gerbang build ber-billing (Star Tahap 2b, sejak 14 Nov 2026):** semua build dengan `expo-iap` memuat Play Billing Library dan izin BILLING walau sakelar Star mati. Boleh ke **Internal testing** kapan saja (juga prasyarat membuat produk Star). **Jangan promosikan ke Closed/Produksi** sebelum `PLAY_STORE_LISTING.md` bagian 2.6 dijalankan (`/privacy` + `/terms` bagian Star tayang, Data Safety, IARC pembelian digital Ya, deklarasi fitur keuangan).
- **Profil pembayaran (14 Nov 2026, Star Tahap 0):** dibuat, jenis **individu**, negara Indonesia (keduanya tidak bisa diubah). Profil penjual publik "WuzzChat"; account group "WuzzHub" (tanpa akun terkait); tarif layanan 15% sudah didaftarkan. **Rekening bank belum ada** (metode Indonesia: wire transfer/SWIFT); pendapatan ditahan sampai ditambahkan. Deklarasi status pedagang UE di dashboard belum diisi. Rincian: `plans/backlog/STARS_STAGE0.md`. Jangan membuat produk dalam aplikasi Star sebelum gerbang dokumen itu lengkap.
- Daftar kepatuhan: [`PLAY_STORE_MIGRATION.md`](PLAY_STORE_MIGRATION.md), [`PLAY_STORE_LISTING.md`](PLAY_STORE_LISTING.md). Play In-App Updates sengaja ditunda sampai ada alasan khusus.

### Uji token dua bucket Feed

Jalankan dari root repo di terminal lokal operator. Jalur ini tidak memakai database, API backend atau konfigurasi VPS. Masukkan Account ID Cloudflare, Access Key ID dan Secret Access Key dari kredensial S3 token baru. Input tersembunyi diteruskan lewat stdin. Jangan kirim kunci, tangkapan layar kredensial atau berkas konfigurasi. Jangan menimpa token aktif.

```bash
bash backend/ops/check-feed-access.sh
```

Mode bawaan hanya menjalankan ListObjectsV2 dengan awalan acak dan maksimal satu hasil di masing-masing bucket `wuzzchat` dan `wuzzchat-feed-private`. Dua PASS LIST membuktikan izin daftar saat pengujian. Kemampuan unggah dan perlindungan akses anonim perlu diuji terpisah.

Bila siap membuat objek sintetis sementara, tambahkan `--test-private` ke perintah tersebut. Mode ini mengulang dua pemeriksaan LIST dan hanya melanjutkan jika keduanya berhasil. Ia mengirim PNG 4×4 dengan UUID baru di awalan `r2-probe/` pada bucket privat lewat PUT bersyarat. GET bertanda tangan harus cocok byte per byte. GET anonim S3 harus ditolak (401, 403 atau 404). Untuk HTTP 400, alat hanya menerima [XML kesalahan S3](https://developers.cloudflare.com/r2/api/error-codes/) maksimum 8 KiB dengan satu kode `InvalidArgument` dan satu pesan `Authorization` atau `Invalid Argument: Authorization`. HTTP 400 tanpa bukti tersebut tetap gagal. Jangan bagikan respons mentah. Alat mencoba menghapus hanya objek uji yang berhasil dibuat dan memeriksa GET bertanda tangan menghasilkan 404. Bila proses dihentikan atau terjadi kegagalan jaringan, periksa sisa objek uji sebelum mengulang. Tidak ada unggahan ke bucket lama. Bagikan hanya baris PASS/FAIL.

Uji S3 tidak mencakup domain kustom, r2.dev, Worker, cache CDN atau akses melalui token lain. Sesuai keputusan pengguna pada 31 Des 2026, [tinjauan token build Semantic Academy](plans/backlog/README.md#tinjauan-token-r2-semantic-academy) ditunda dan tidak menjadi prasyarat migrasi. Akses admin lintas bucket masih ada. Jangan mencabut atau mengubah akses proyek lain tanpa koordinasi.

### Inventaris media Feed sebelum migrasi

Jalankan sendiri dari root repo di laptop operator dengan konfigurasi PostgreSQL dan R2 lama yang benar. AI tidak mengakses DB produksi. Gunakan terminal bersih dan berkas konfigurasi tepercaya. Jika variabel sudah tersedia, cukup jalankan `go run ./cmd/feedinventory` dari `backend/`. Jika menggunakan konfigurasi lokal proyek, jalankan perintah berikut.

```bash
cd backend && go run github.com/joho/godotenv/cmd/godotenv -f .env go run ./cmd/feedinventory
```

Alat lokal tanpa deploy. Satu transaksi PostgreSQL READ ONLY, maksimal 30 detik, membaca lampiran dan menghitung kecocokan URL dengan chat, avatar pengguna/grup dan antrean purge. Jalankan saat trafik rendah karena pemeriksaan bisa memindai tabel pesan. Setelah transaksi ditutup, alat menjalankan ListObjectsV2 pada bucket lama, maksimal 500 halaman dan tiga menit. Tidak mengunduh isi media. Jika gagal membaca atau daftar terpotong, laporan dibatalkan. Bagikan hanya satu baris JSON agregat.

- `UniqueBytes` menghitung objek pribadi yang ditemukan satu kali per kunci. `CopyBytes` menghitung salinan per lampiran. Estimasi ruang puncak bucket lama dan salinan baru adalah `BucketBytes + CopyBytes` sebelum thumbnail dan pemakaian bucket lain. Bagi dengan 1.000.000.000 untuk GB desimal. Ini ukuran sesaat, belum mencakup biaya operasi, rata-rata bulanan atau trafik VPS.
- `ReusedKeys`, `SharedWithOfficial`, `SharedWithChatOrAvatar` dan `Queued` menghitung kunci yang perlu ditinjau. Kategori dapat tumpang tindih. `OutsideBucket`, `MissingKeys` dan `InvalidArrays` menandai celah estimasi. `ThumbnailBytes` hanya untuk kandidat turunan video yang ditemukan.
- Laporan ini tidak memeriksa alias domain, salinan CDN, isi pesan, kutipan, objek di luar bucket atau izin URL. Dua sumber dapat berubah di sela pembacaan. Jangan pakai laporan sebagai dasar penghapusan otomatis. Lanjutkan [verifikasi sebelum aktivasi](#privasi-feed-fase-1).

### Simulasi migrasi lampiran Feed

Pengguna menjalankan dari root repo dengan konfigurasi lama yang sama. Cukup satu kali karena laporan sudah mencakup inventaris. Tidak perlu membuat bucket baru, mengubah konfigurasi VPS atau deploy.

```bash
cd backend && go run github.com/joho/godotenv/cmd/godotenv -f .env go run ./cmd/feedinventory -dry-run
```

Mode ini hanya menjalankan SELECT dan ListObjectsV2. Alat tidak mengikuti tautan postingan. Penggantian URL dengan handle UUID privat disimulasikan di memori sesuai tenant dan urutan lampiran. Opsi ini tidak menjalankan migrasi. Subperintah `migrate` terpisah menggunakan berkas asli dan dapat mengubah data. Bagikan hanya JSON agregat `Inventory` dan `DryRun`.

- `CandidatePosts`, `CandidateCopies` dan `CandidateBytes` menghitung kandidat dari postingan yang seluruh lampirannya lolos pemeriksaan metadata. `ProjectedBytes` menjumlahkan ukuran bucket lama dan kandidat salinan. Nilai ini belum termasuk objek lain di bucket privat, varian gambar atau lampiran tertahan.
- `HeldPosts` dan `HeldAttachments` menghitung postingan yang ditahan secara utuh. Tinjau pemilik postingan dan tenant, URL tidak baku, objek kosong atau hilang, format tidak didukung, kunci berulang, pemakaian bersama dan antrean purge. Array rusak dilaporkan terpisah dalam `Inventory.InvalidArrays`. Beberapa alasan dapat tumpang tindih.
- `SupabasePattern`, `UploadsPattern`, `OtherHTTPS` dan `UnknownSource` hanya mengelompokkan pola URL di luar bucket. Periksa asal, ukuran, kepemilikan dan akses melalui penyedia tepercaya sebelum memutuskan penanganannya. `ExistingPrivateHandles` juga termasuk dalam `Inventory.OutsideBucket`. Handle privat yang sesuai tenant dipertahankan. `ExistingPrivatePosts` menghitung postingan yang seluruh lampirannya sudah berbentuk handle privat sesuai tenant.
- `NeedsReview=true` menandakan ada postingan tertahan atau array rusak. Nilai `false` pun belum membuktikan kepemilikan objek, isi berkas, checksum, keberadaan objek privat, konfigurasi bucket tujuan atau penolakan akses anonim. Tetap ikuti [runbook aktivasi](#privasi-feed-fase-1).

### Pemeriksaan metadata Supabase lama

Jika simulasi menemukan pola Supabase, operator dapat memeriksa katalog pada database PostgreSQL yang sama dengan Feed. Dari root repo, jalankan saat trafik rendah dengan konfigurasi lokal tepercaya. Perintah ini tidak memerlukan deploy, bucket baru atau perubahan izin.

```bash
cd backend && go run github.com/joho/godotenv/cmd/godotenv -f .env go run ./cmd/feedinventory -check-supabase
```

Mode ini memakai transaksi READ ONLY maksimal 30 detik. Ia mencocokkan `SUPABASE_URL` dan `SUPABASE_STORAGE_BUCKET` (bawaan `chat-media` sesuai driver lama), menghitung referensi lain dan membaca [katalog Storage](https://supabase.com/docs/guides/storage/schema/design) untuk kunci yang cocok. Tidak membuka URL lampiran, meminta daftar R2 atau memakai kunci layanan Supabase. Bagikan hanya JSON agregat.

- Bandingkan `PatternAttachments` dan `ConfigMatched`. Tinjau perbedaan, bentuk URL, tenant, pemilik postingan, referensi bersama dan antrean purge sebelum mengambil tindakan.
- `MetadataMatches` dan `KnownBytes` meliputi kunci unik dengan baris yang terlihat dan jumlah byte yang diketahui. `UnresolvedKeys` atau `UnknownSizes` perlu ditelusuri lewat dashboard proyek lama. Bila katalog berbeda, akses dibatasi atau konfigurasi lama tidak tersedia, jangan menaikkan izin atau menyimpulkan objek sudah hilang.
- `PublicBucketKeys` menghitung kecocokan dengan bucket berstatus publik. Periksa keberadaan, kepemilikan berkas, checksum, akses langsung dan varian CDN secara terpisah. Jangan mengubah tabel Storage dengan SQL.

### Persiapan dan urutan aktivasi Feed

**Normal · sebelum menjadwalkan penghentian layanan**

1. Masuk sebagai admin lalu buka `/admin/maintenance` dengan kunci operator. Biarkan **Normal**. **Tambah Akun** mengubah daftar sementara. Klik **Simpan Pengaturan → Terapkan**, tunggu pesan berhasil dan pilih **Muat Ulang**. Pastikan kedua penguji tetap terdaftar. Lakukan saat backend masih tersedia karena pencarian akun memerlukan sesi admin.
2. Periksa revisi kandidat yang disetujui, posisi GitHub dan status VPS. Skrip deploy menarik upstream `origin/main`. Jika remote berubah, periksa selisih lagi. Push memerlukan instruksi tersendiri dan bisa memicu publikasi frontend. Koordinasikan CMS karena versi baru mengirim `purpose=official`. Jangan unggah pengumuman bergambar selama versi web dan API belum selaras.
3. Siapkan token dua bucket yang sudah diuji untuk laptop operator dan backend VPS. `R2_BUCKET=wuzzchat` dan domain publik lama tetap untuk konten publik. Hanya `R2_FEED_BUCKET=wuzzchat-feed-private` untuk Feed pribadi. Nama bucket di berkas env tidak membuktikan izin token atau aktivasi container. Jangan cabut token lama sebelum validasi. Jangan kirim nilai rahasia ke chat. Di laptop operator, kolom sementara `R2_V2_ACCESS_KEY_ID` dan `R2_V2_SECRET_ACCESS_KEY` di `backend/.env` hanya untuk persiapan. Backend tetap memakai pasangan standar. Alat lokal `python3 -IB docs/local/feed-r2.py` tanpa argumen hanya menguji LIST kedua bucket dengan pasangan sementara. Saat pemasangan, alat menyalin nilai v2 ke `R2_ACCESS_KEY_ID` dan `R2_SECRET_ACCESS_KEY` di VPS serta laptop. Alat mengosongkan kedua kolom sementara di laptop agar tidak menyimpan salinan kedua. Biarkan kolom sementara kosong setelah pemasangan. Periksa lagi konfigurasi efektif laptop dan Compose VPS. Container yang sudah berjalan tetap memakai kredensial yang dimuat saat dibuat. Pertahankan token lama sampai backend baru dan akses media terverifikasi.
4. Jalankan [preflight backup](#backup-lokal-feed-sebelum-migrasi), [pemeriksaan dua bucket](#uji-token-dua-bucket-feed) dan [pemeriksaan sumber](#pemeriksaan-sumber-sebelum-maintenance). Di laptop operator tersedia pintasan lokal `python3 -B docs/local/feed-preflight.py` dari root untuk dua LIST, preflight dan `migrate check` menggunakan konfigurasi laptop. Jika gagal, hentikan persiapan sebelum maintenance dan periksa langkah yang gagal. Simpan salinan arsip terenkripsi terpisah serta periksa binding environment lain, izin penyimpanan, kepemilikan dan rute publik.

**Penuh · hanya setelah instruksi aktivasi dan kesiapan operator**

1. Aktifkan Penuh dan pastikan permintaan umum menerima 503. Catat waktu tiket terakhir yang mungkin diterbitkan. Tunggu setidaknya 10 menit sejak itu dan pastikan unggahan berjalan sudah berakhir. Penuh menahan akses pengguna namun proses pembersihan backend masih bisa berjalan. Hentikan proses penulis dan worker terkait secara terkoordinasi. Panel tersedia terpisah dari backend.
2. Ulangi inventaris, backup final dan pemulihan terisolasi. Di laptop operator, jalankan `python3 -B docs/local/feed-final-backup.py` dari root setelah memastikan unggahan sudah berakhir. Pintasan lokal memeriksa mode Penuh, respons 503 dan status container melalui SSH. Alat menunggu sampai lebih dari 10 menit sejak waktu yang lebih akhir antara flag Penuh dan berhentinya backend, lalu menjalankan preflight, create dan rehearse. Masukkan frasa sandi di terminal pribadi saja. Bila hanya restore gagal, gunakan [rehearse](#backup-lokal-feed-sebelum-migrasi) dengan nama lokal arsip yang sudah dibuat. Hentikan bila berbeda dari lima gambar dengan total 5.758.532 byte atau bila verifikasi gagal. Persetujuan push, deployment, migrasi dan pencabutan sumber tetap terpisah.
3. Setelah kode tujuan tersedia di GitHub dan konfigurasi lengkap, operator menjalankan deployment yang diotorisasi. Periksa SHA yang digunakan, health lokal, mount maintenance, kesiapan Follow, dan akses storage tanpa mencetak rahasia. Backend baru harus menahan URL lama. `PurgeWorker` dapat berjalan sekitar 10 detik setelah startup. Setelah pengecekan, pastikan penulis dan worker terkait berhenti kembali sebelum transaksi migrasi. Dalam Penuh lewat panel, middleware aplikasi juga menolak `/api/config` di loopback. Jangan buka akses untuk memeriksa Follow. Di laptop operator, jalankan `python3 -B docs/local/feed-postdeploy.py` dari root untuk memeriksa status Follow, indeks blokir dan inventaris secara baca-saja. Periksa kedua flag API melalui sesi penguji saat Fitur.
4. Jalankan [plan, apply dan verify](#tahapan-terpisah) satu per satu saat penulisan tetap berhenti. Pertahankan ID rencana. Bila gagal, ikuti [batas pemulihan](#kegagalan-dan-batas-pemulihan). Sesudah verifikasi dan izin terpisah, cabut sumber publik, bersihkan cache serta uji akses anonim ke URL dan turunan lama. Jangan beralih ke Fitur bila sumber lama masih terbuka.

**Fitur lalu Normal.** Jalankan kembali backend baru dalam Penuh. Cek health dan kesiapan fitur dari origin. Pastikan kedua akun tersimpan sebelum membuka Fitur. Verifikasi akun umum tetap dibatasi, lalu jalankan [QA R2](plans/active/SOCIAL_NETWORK_R2_QA.md#gerbang-sebelum-play) yang relevan untuk Fase 1 termasuk klien lama pada perangkat terpisah. Mode Fitur sudah membuka penulisan penguji sehingga rollback awal tidak lagi aman. Kembali ke Normal setelah QA Fase 1 lulus dan operator menyetujui. Jangan ubah minimum versi untuk pengujian ini.

### Backup lokal Feed sebelum migrasi

**Khusus operator.** [Alat backup](../backend/ops/feed-backup.py) mengikuti cakupan cutover P7. Arsip berisi dump custom skema PostgreSQL `public` beserta data aplikasi, lima gambar asli dan peta referensi privat. Skema internal Supabase, akun server, hak akses asli, objek lain dan konfigurasi bucket berada di luar cakupan. Dump memuat data sensitif termasuk data selain Feed. Jangan mengirim arsip, URL, kredensial atau frasa sandi ke chat atau Git.

Siapkan terminal laptop Linux pribadi, Go dengan dependensi lokal, Python 3.10+ dengan psycopg2, GnuPG, tmpfs `/dev/shm` dan klien PostgreSQL yang sesuai. Pastikan ruang disk dan tmpfs cukup untuk beberapa salinan dump dan data hasil restore. Gunakan laptop dengan penyimpanan dan swap terlindungi. Berkas sementara diproses dalam direktori privat tmpfs dan dibersihkan saat program keluar normal. Jika proses dihentikan paksa, periksa sisa direktori privat sebelum memakai laptop bersama.

**1. Periksa prasyarat.** Dari root repo, jalankan di terminal tepercaya. Koneksi aplikasi harus mengarah ke database sumber yang dikehendaki. Pakai koneksi langsung atau session pooler. Bila perlu URL sesi terpisah, tambahkan `FEED_BACKUP_PROMPT_DSN=1` sebelum `go run` untuk memasukkannya melalui prompt tersembunyi pada tahap 1 dan 2. Jangan menyisipkan URL dalam perintah.

```bash
(cd backend && go run github.com/joho/godotenv/cmd/godotenv -f .env python3 ops/feed-backup.py preflight)
```

Preflight membuka transaksi baca-saja eksplisit, mengecek tabel aktif sama dengan `public.feed_posts`, izin SELECT dan versi server. Selanjutnya alat memeriksa klien dan ketersediaan server pemulihan lokal. Hasil ini belum membuktikan akses dump seluruh skema atau keberhasilan restore.

**2. Buat arsip.** Simpan frasa sandi unik yang panjang di pengelola sandi terpisah sebelum mengetikkannya dua kali di prompt tersembunyi. Cakupan ini mengikuti inventaris 4 R2 dan 1 Supabase, 5.758.532 byte. Jika inventaris berubah, periksa kembali sebelum memperluas cakupan.

```bash
(cd backend && go run github.com/joho/godotenv/cmd/godotenv -f .env python3 ops/feed-backup.py create)
```

Alat membaca sumber melalui `feedinventory backup-media`, membuat dump `public`, menghitung SHA-256 dan mengenkripsi ZIP dengan GnuPG AES256. Setelah dekripsi ulang, alat mencocokkan hash, membaca daftar isi dan mengekspor dump ke `/dev/null` dengan `pg_restore`. Arsip baru disimpan di `~/.wuzz-feed-backups/` (0700) sebagai `feed-…zip.gpg` (0600). Catat nama lokal. Bila gagal jangan lanjut ke migrasi.

**3. Uji pemulihan arsip tepercaya buatan sendiri.** Ganti `NAMA_ARSIP` dengan nama berkas saja. Jalankan dari root tanpa memuat env produksi. Gunakan frasa sandi tahap 2. [PostgreSQL mengingatkan](https://www.postgresql.org/docs/current/app-pgrestore.html) bahwa restore dapat menjalankan kode dari sumber.

```bash
python3 backend/ops/feed-backup.py rehearse NAMA_ARSIP
```

Tujuan selalu klaster kosong sementara melalui soket lokal tanpa TCP atau, untuk versi 17 tanpa server lokal yang sesuai, image Docker lokal `postgres:17` tanpa pull, jaringan, port, log Docker atau mount host. Kontainer menerima dump lewat stdin. Direktori data berada di tmpfs. Opsi clean hanya dipakai dalam klaster baru ini untuk mengganti skema public kosong. Tidak tersedia opsi restore ke URL atau host pengguna. Periksa `PASS restore lokal schema=public Posts=5 Images=5 Bytes=5758532`. Ini memeriksa pemuatan skema dan data, hubungan kelima lampiran ke postingan, pemilik, tenant, URL dan checksum berkas, tanpa menulis ke penyimpanan asal.

Dump dan GET media tidak satu transaksi lintas layanan. Backup awal saat aplikasi aktif digunakan untuk latihan. Ulangi backup dan uji pemulihan sesudah penulisan berhenti saat maintenance sebelum migrasi yang diotorisasi. Simpan salinan terenkripsi terpisah dalam penyimpanan yang dikuasai operator. Jangan memulihkan seluruh database di atas produksi untuk membatalkan migrasi Feed. Ikuti prosedur rollback terbatas di bawah.

### Migrasi Feed ke R2 privat

**Khusus operator.** Status pelaksanaan ada di [QA Fase 1](plans/active/SOCIAL_NETWORK_R2_QA.md#kesiapan-vps-dan-migrasi). Inventaris biasa, `-dry-run` dan `-check-supabase` tetap baca-saja. Mode `migrate` memakai isi berkas asli. `apply` menulis objek dan database. `rollback` mengubah database. Jangan menjalankan tahapan produksi tanpa instruksi terpisah. Lakukan gladi bersih di salinan terisolasi terlebih dahulu.

#### Pemeriksaan sumber sebelum maintenance

Operator dapat menjalankan pemeriksaan baca-saja dari root repo dengan konfigurasi lokal tepercaya seperti inventaris sebelumnya. Berikan nama bucket tujuan hanya untuk proses ini. Kredensial R2 cukup bisa membaca bucket lama. Perintah ini membaca gambar asli.

```bash
(cd backend && R2_FEED_BUCKET=wuzzchat-feed-private go run github.com/joho/godotenv/cmd/godotenv -f .env go run ./cmd/feedinventory migrate check)
```

Alat memakai transaksi PostgreSQL baca-saja untuk memeriksa pemilik postingan, tenant, referensi silang, antrean dan tiket yang ada. Setelah transaksi ditutup, alat membaca setiap sumber satu per satu melalui GET bertanda tangan ke R2 lama atau GET HTTPS langsung ke Supabase. Alat memeriksa ukuran dan tanda format serta menghitung SHA-256 dalam memori. Tidak ada PUT, perubahan DB, manifest lokal, ID rencana atau akses bucket tujuan. Bila tiket lama tidak ada, kepemilikan objek tetap perlu dikonfirmasi operator.

Bagikan hanya baris agregat `Mode=check`. Jika inventaris tetap sama, harapannya `Posts=5 Images=5 R2=4 R2Bytes=4284832 Supabase=1 SupabaseBytes=1473700 Bytes=5758532`. Bila berbeda, periksa kembali inventaris sebelum melanjutkan. Hash awal belum dapat dibandingkan dengan checksum historis. Tahap `plan` tetap diperlukan saat data sudah dibekukan.

Secara terpisah, cek binding Worker dan Pages yang dapat menyajikan isi bucket, rute publik, domain kustom, r2.dev, transformasi gambar serta aturan cache untuk jalur media dan `/api/feed`. Uji S3 sendiri tidak memverifikasi jalur tersebut. Simpan hasil pemeriksaan tanpa kredensial atau URL objek.

#### Prasyarat

1. Ikuti [persiapan dan verifikasi privasi](#privasi-feed-fase-1). Pastikan ada backup DB dan objek yang bisa dipulihkan, backend baru menahan URL lama dan aktivitas tulis dihentikan selama maintenance. Tunggu semua tiket PUT kedaluwarsa. Periksa juga pekerja pembersihan. Konfirmasi kepemilikan media lama, alias domain, varian CDN dan rujukan yang tidak tercakup inventaris.
2. Di laptop operator, gunakan konfigurasi tujuan yang benar untuk `DATABASE_URL`, `R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET`, `R2_PUBLIC_BASE_URL`, `R2_FEED_BUCKET`, `SUPABASE_URL` dan `SUPABASE_STORAGE_BUCKET` (bawaan `chat-media`). Mode ini memakai endpoint S3 standar akun R2, tanpa override endpoint. Batasi akses ke baca sumber dan baca/tulis tujuan. Proses ini tidak membutuhkan izin hapus atau kunci layanan Supabase.
3. **Periksa privasi bucket tujuan secara manual sebelum apply.** Pastikan bucket berbeda, tanpa r2.dev, domain publik, Worker publik atau cache bersama, dan GET anonim atas objek uji ditolak. Opsi konfirmasi hanya pernyataan operator. Alat tidak memeriksa pengaturan Cloudflare, maintenance, backup, deployment backend atau otorisasi bisnis.
4. Alat menangani satu batch awal seluruh postingan non-Resmi yang berlampiran. Batas 5.000 baris dengan array media tidak kosong termasuk Resmi, maksimal 4 gambar per postingan, 25 MiB per gambar, 32 MiB per manifest dan 10 menit per pemanggilan. Batch campuran dengan handle yang sudah privat, nama selain UUID kanonis atau data ambigu dihentikan. URL Supabase lama harus dapat dibaca langsung dari asal HTTPS terkonfigurasi tanpa pengalihan. R2 sumber dibaca dengan GET bertanda tangan. Periksa data secara manual jika format lama di luar cakupan. Jangan longgarkan pemeriksaan untuk melewati kegagalan.

#### Tahapan terpisah

Untuk tahap `plan` saja, laptop operator memiliki pintasan `python3 -B docs/local/feed-plan.py` dari root. Alat menjalankan `migrate plan`, memeriksa angka dan checksum, lalu menyimpan ID dalam `~/.wuzz-feed-migrations/phase1.plan-id` dengan izin 0600 tanpa mencetak ID. Bila manifest atau penanda sudah ada, pintasan berhenti. Jangan hapus manifest atau membuat ulang rencana.

Pada laptop operator, `python3 -B docs/local/feed-transfer.py apply` memakai ID lokal. Ketik `SALIN 5` hanya jika menyetujui perubahan, setelah memeriksa backup terpisah, privasi bucket dan penghentian penulisan. Langkah `python3 -B docs/local/feed-transfer.py verify` dijalankan terpisah. Keduanya mengecek integritas manifest dan status Penuh lewat SSH untuk jendela maintenance ini. Jika status VPS berubah, hentikan dan tinjau ulang. Jika hasil apply tidak pasti, jangan buat rencana baru atau mengulang apply sebelum verifikasi.

Dari `backend/` dengan lingkungan operator tepercaya yang sudah dimuat, gunakan awalan `go run ./cmd/feedinventory migrate`. Setiap baris berikut adalah tindakan terpisah. ID adalah nilai `PlanID` yang dicatat saat plan. Jangan menjalankan semua tahap sebagai skrip berurutan.

| Argumen lanjutan | Efek |
|---|---|
| `check` | Baca-saja untuk memeriksa sumber sebelum maintenance. Hanya mencetak agregat. |
| `plan` | Membaca DB dan berkas sumber satu per satu. Memeriksa tenant, referensi, tiket, tanda format gambar, ukuran dan SHA-256. Membuat UUID tujuan baru dalam urutan lampiran yang sama. Hanya menulis manifest lokal. Cocokkan jumlah dan ukuran dengan inventaris. |
| `apply ID --maintenance-backup-private` | Setelah izin dan pemeriksaan prasyarat, membaca ulang sumber, memeriksa checksum rencana, menyalin ke bucket privat dengan [PUT bersyarat](https://developers.cloudflare.com/r2/api/s3/conditional-operations/) dan membaca ulang tujuan. Menggunakan kembali salinan identik jika proses terputus. Mengganti hanya `feed_posts.media_urls` lewat satu transaksi serializable setelah semua salinan terverifikasi. |
| `verify ID` | Membandingkan keadaan database dengan hasil yang direncanakan dan memeriksa ukuran, tanda format serta SHA-256 tiap objek privat. Jalankan setelah apply saat data masih dibekukan. Pemeriksaan ini tidak menguji penolakan akses publik. |
| `rollback ID --maintenance-before-cutover` | Pemulihan DB sebelum aktivasi saja. Wajib tetap dalam maintenance, memakai backend yang menyembunyikan URL lama dan sumber lama masih utuh. Membaca ulang dan memverifikasi sumber, lalu memulihkan nilai asli array dalam satu transaksi. Tidak mengubah izin, menghapus objek atau mengaktifkan kembali backend lama. |

Manifest berada di `~/.wuzz-feed-migrations/<PlanID>.json` pada laptop operator (direktori 0700, berkas 0600). Isinya sensitif dan tidak dienkripsi oleh alat. Lindungi direktori serta backup terenkripsi, simpan ID asli secara terpisah, jangan masukkan ke repo, log atau chat. Jangan menyunting atau membuat ulang manifest untuk melanjutkan batch terputus. ID memeriksa isi manifest. Operator tetap harus memastikan lingkungan database yang dipilih benar.

#### Kegagalan dan batas pemulihan

Jika ada galat, pertahankan maintenance. Jika hasil commit tidak pasti, cocokkan keadaan dengan `verify` dan periksa DB sebelum mencoba lagi. Alat menolak perubahan susunan, pemilik, tenant, konflik referensi atau checksum. Bila DB masih pada keadaan semula, ulangi apply dengan **ID yang sama** setelah penyebab teratasi. Salinan privat dari percobaan gagal atau rollback tetap ada. Catat untuk rekonsiliasi manual. Alat tidak menghapus media, mengubah tiket atau membersihkan CDN.

Setelah verify dan persetujuan operator, tutup akses publik sumber lama secara terpisah, bersihkan varian cache dan uji penolakan URL lama, thumbnail serta akses lintas akun sebelum aktivasi. Setelah sumber dicabut atau penulisan dibuka, jangan gunakan rollback ini. Pulihkan ke penyimpanan privat menggunakan backup dalam maintenance. Jangan hidupkan kembali URL publik.

### Laporan berkas yatim bucket R2 (alat hanya-baca, 5 Nov 2026)

`cd backend && go run ./cmd/orphanreport -csv /tmp/kandidat.csv` (dijalankan **pengguna**; butuh kredensial R2 dan akses DB). Alat TIDAK membaca `.env` sendiri: muat ke shell dengan `set -a; source .env; set +a` (ingat: `.env` itu mengarah ke DATABASE PRODUKSI dan R2 produksi, memang itu maksudnya di sini). Ia hanya mendaftar objek bucket (`ListObjectsV2`) dan menjalankan `SELECT` dalam transaksi READ ONLY; tidak ada kode hapus di alat maupun pustakanya. Keluaran: hitungan dan ukuran objek per kategori (dipakai, sudah diantre hapus, terlalu baru, bertiket, **kandidat yatim**), kandidat per awalan kunci dan per umur, contoh kandidat tertua, dan (opsional, `-csv`) daftar lengkap kandidat. Flag: `-min-age-hours` (72), `-prefix`, `-max-objects` (500.000), `-sample` (10). Hasilnya dasar keputusan apakah sapu bucket (A3 langkah 3) layak; **jangan membangun penghapusan massal sebelum contoh kandidat dicek manual** (kandidat yang ternyata masih dipakai berarti pemeriksaan rujukan tidak lengkap).

## 5. AdMob (status 28 Okt 2026)

Akun AdMob dibuat; publisher `pub-2083809888162993`. `frontend/public/app-ads.txt` berisi `google.com, pub-2083809888162993, DIRECT, f08c47fec0942fa0` dan tayang di `https://chat.wuzzhub.id/app-ads.txt` (dikonfirmasi pengguna di browser). Domain situs pengembang di listing Play = `chat.wuzzhub.id`. Verifikasi AdMob menunggu crawler (24 jam sampai beberapa hari); pengguna menekan "Check for updates" sekali sehari. Bila masih gagal setelah 2-3 hari: periksa kolom **Website** di Play (Store presence → Main store listing → contact details; AdMob hanya membaca dari sana) dan `curl -I` berkas (harus 200, `text/plain`, tanpa redirect ke domain lain). Ini hanya persiapan akun: **belum ada SDK, kode iklan, atau perubahan deklarasi.** Rencana tetap draf dan tidak boleh dieksekusi tanpa perintah eksplisit.

## 6. Tenggat dan Pengingat Bertanggal

| Kapan | Apa | Tindakan |
|---|---|---|
| **30 Okt 2026 23:59:59 WIB** | Pembekuan akun tanpa Google menyala otomatis | Pastikan akun staf `semantic` sudah menautkan Google dan `peninjau_play` ada di `GOOGLE_LINK_FREEZE_EXEMPT`. Darurat: `GOOGLE_LINK_FREEZE=false` lalu `docker compose up -d`. Urutan aktivasi yang benar: deploy backend, build baru beredar, naikkan `MIN_MOBILE_BUILD`, baru freeze. Akun beku di perangkat tanpa kunci tidak boleh membuat kunci E2EE lokal |
| 1 Nov 2026 07:00 WIB | Kuota AI bulanan dihitung ulang | Akun uji Free `vanyzter` (2 dari 2) harus kembali 0 dari 2 |
| ±20 Des 2026 01:26 WIB | Pro 6 akun grandfather berakhir otomatis jadi Gratis | Putuskan: perpanjang lewat `/admin/plans` ("Ubah masa Pro") atau tunggu pembayaran (Fase 5 ditunda) |
| Kuartal 2 2027 | Tinjau Fase 5 Google (hapus akun tidak aktif) | Keputusan pengguna soal ambang, tenggang, pengecualian |

## 7. Aturan Penting Hasil Uji Nyata (jangan dilanggar)

- **Peran istimewa** (`wuzz_admin`, `wuzz_moderator`) diverifikasi ke database di `auth.RequireJWT` (cache 15 dtk, gagal tertutup). Mencabut peran berlaku ±15 dtk.
- **Penangguhan akun**: token **tidak** dicabut (hapus akun/`me`/logout akan 401); WS ditutup dengan kode **4004** (4001 membuat klien menghapus kunci E2EE dan data lokal!); `GET /api/auth/me` membawa `account_suspended`; mobile mengecek penangguhan sebelum cabang "sesi digantikan". "Buka kembali laporan" bukan "Pulihkan akun".
- **Cek pencabutan token tidak di-cache** (keputusan keamanan): pencabutan ditulis dari banyak jalur dan kegagalan invalidasi diam-diam. Layak di-cache hanya bila token akses sangat pendek atau pencabutan disiarkan lewat Redis.
- Pesan DM E2EE tidak pernah dibaca server; moderasi hanya menghapus post/komentar/pesan grup non-E2EE.
- Logout tidak melepas catatan perangkat (batas 2-3 per akun, `409 DEVICE_LIMIT_REACHED`). Jangan mengeluarkan/menimpa perangkat tanpa izin.
- **Reset kunci E2EE menghapus kunci** dan membuat pesan lama terkunci permanen bila tidak ada perangkat lain. Jangan menguji reset kunci di akun nyata dan jangan menekan "Reset Kunci Baru" tanpa persetujuan pengguna.
- Data Safety wajib mendeklarasikan **Alamat email** (login Google menyimpan email Google).
- Forum: durasi daftar kini satu sumber (`store.SubGroupDurationDays`); Perpanjang forum: `POST /api/groups/{id}/subgroups/{subId}/extend` body `{"days":1..3}`, hanya pembuat berpaket Pro, total maks 30 hari (`conversations.extended_days`); forum expired tidak bisa diaktifkan ulang (sengaja). Tombol "Perpanjang" tampil juga untuk akun Free; server yang menolak.
- Tautan pendek grup/forum (28 Okt 2026): migrasi kolom `conversations.short_code` berjalan otomatis saat backend start; tautan panjang lama tetap valid; domain tetap `chat.wuzzhub.id`. **Uji nyata: APK lama membuka obrolan kosong "Obrolan" untuk kode pendek** (menganggapnya ID DM), karena itu pembuatan kode ditahan sakelar `SHORT_LINKS_ENABLED` (default mati). **Status 5 Nov 2026: sakelar sudah menyala di produksi** (pemakaian pertama di log 3 Nov, semua dari 1.44.0); pengguna yang masih di build < 76 tetap berisiko melihat obrolan kosong. Urutan rilis yang dipakai: deploy backend + frontend, rilis build mobile baru dengan nomor build lebih tinggi ke Play, tunggu mayoritas update, baru nyalakan sakelar. Landing web menampilkan nama + avatar grup publik.
- Teks UI paket Pro harus netral (tanpa ajakan bayar). Sebagian kebijakan Play sudah diverifikasi dari teks resmi (5 Nov 2026): penjualan mata uang virtual wajib Play Billing, dan dilarang mengarahkan pengguna ke metode bayar lain di dalam aplikasi; rincian dan yang belum jelas (pencairan, Indonesia) di `plans/backlog/ADS_AND_REWARDS_PLAN.md` bagian 14.
- Epoch nomor puzzle `gridEpoch` (2026-10-25) tidak boleh lebih lambat dari hari pertama fitur menyala.

## 8. Jebakan Lingkungan & Pengujian

- **`backend/.env` lokal = DATABASE PRODUKSI** (Postgres Supabase, Redis Upstash, storage produksi). Jangan jalankan backend dari folder `backend/`. Jalankan binari dari folder lain dengan `env -i` dan override: `DB_DRIVER=sqlite`, `DATABASE_URL=`, `REDIS_URL=`, `STORAGE_DRIVER=local`, `AI_PROVIDER=mock`.
- Menguji jalur PostgreSQL: kontainer sementara `postgres:16-alpine` di port bebas (mis. 54329) dengan `PG_TEST_ADMIN_DSN` (helper `internal/testutil/pgtest`); jangan pakai Postgres lain di mesin (`personalops_postgres`, `wuzzhub_postgres`, Postgres sistem 5432); matikan sesudahnya. Suite penuh: `./internal/store ./internal/api ./internal/messaging ./internal/ws ./internal/authz`. SQLite tidak menegakkan `VARCHAR(n)`. Postgres baru dari nol: `users.metadata` TEXT bukan JSONB (pakai `pgtest.ProductionShape`). `TestForumLifecycleJoinsIsolationAndReviewUpdates` pernah gagal di Postgres sebelum monetisasi (placeholder `?` mentah), bukan regresi baru.
- Menambah kolom pada tabel produksi: `ALTER ... ADD COLUMN IF NOT EXISTS` di `autoMigrate` (ada `migration_test.go`). Kueri dengan `?` + `rebindQuery`: hitung jumlah argumen.
- **Dua salinan OpenAPI** (`backend/internal/api/openapi.yaml` tertanam dan `docs/openapi.yaml`) **identik sejak 21 Nov 2026** dan dijaga `TestOpenAPISpecCopiesInSync`: ubah salinan tertanam, lalu `cp backend/internal/api/openapi.yaml docs/openapi.yaml`. String YAML berisi `": "` wajib dikutip (pernah membuat spek produksi tidak terbaca). Sekitar 45-50 operasi belum ada di spek (`docs/progress/BACKEND.md` entri 21 Nov).
- Nama pengguna berawalan "admin" dicadangkan.
- **Jaringan kantor laptop (21 Nov 2026):** DNS jaringan (`10.1.255.153`) tidak me-resolve `*.supabase.com` dan `wuzzhub.id`, dan DNS publik (port 53) diblokir; `ssh wuzz-vps` tetap jalan. Akibatnya alat yang memakai `.env` lokal (mis. `cmd/orphanreport`) dan `curl` ke produksi gagal `no such host`. Jalan keluar: kompilasi silang lalu jalankan di VPS dengan `.env` VPS (`GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o /tmp/x ./cmd/<alat>`, `scp` ke `wuzz-vps:~`, jalankan dengan `set -a; source .env; set +a`, lalu hapus binernya), cek HTTP dari VPS ke `localhost:8080`, atau pindah ke hotspot.
- Jangan `pkill -f`/`pgrep -f` dengan teks yang ada di perintah sendiri (exit 144); pakai `fuser -k PORT/tcp`. Matikan port uji sebelum mengakhiri respons. `npm run dev` (server.js) pernah menjawab 500; `npx next dev -p 3047` berhasil. Perintah latar belakang: gunakan `nohup bash -c` + Monitor.
- Tes: backend `go test ./...`; mobile `npx tsc --noEmit` + `npm run test:unit`; frontend `npx tsc --noEmit` + `npm run build`.
- Verifikasi refresh token produksi (bila perlu): `ssh <alias-vps> 'docker logs --since 72h wuzz-backend 2>&1 | grep "auth/refresh" | grep WuzzChat-Mobile'`, cari `POST /api/auth/refresh 200`. Jangan minta pengguna logout/login ulang (itu menunda refresh 15 hari).
- Akses SSH: alias `wuzz-vps` memakai port 2222 karena ISP rumah memblokir port 22 dan 25 (detail dan perbaikan di `docs/local/SSH_VPS_ACCESS.md`). Bila SSH gagal, cek jaringan sebelum menyentuh server; hotspot HP yang membagikan WiFi rumah bukan tes yang valid.

## 9. Menguji di HP Asli (adb)

- Tangkap layar **sebelum** mengetuk: ketukan buta pernah membuka Kamera atau pratinjau grup. Koordinat dari screenshot, jangan tetap (keyboard menggeser layout). Layar HP Realme 720x1600 butuh `wm size 720x1280` untuk screenshot toko (kembalikan `wm size reset`); koordinat Infinix x1.2. `adb shell svc power stayon true` agar layar tak redup (kembalikan `false`).
- Buka aplikasi dengan `am start -n com.wuzzchat.mobile/.MainActivity` (bukan `monkey`). Rekam layar: `adb shell screenrecord`.
- Jangan memilih akun Google milik orang lain di pemilih akun; jangan menekan "Bersihkan Cache" di Pengaturan > Penyimpanan untuk menguji jalur jarak jauh (menyentuh media chat tersimpan yang mungkin satu-satunya salinan); Photo Picker menampilkan foto pribadi: hanya buka album Videos.
- Akun uji produksi: `mhdarifsetiawan` (juga login Google lewat ADB), `vanyzter`, staf `semantic`; boleh mengukur latensi dan membuat grup uji; DM ke `semantic`/`ebbas` hanya bila perlu. Ukur `receipt` dengan `message_id` palsu. Sesi probe latensi memakai `device_id` `claude-latency-probe` (selalu logout dan hapus token sesudahnya). Kata sandi diminta ke pengguna, tidak disimpan.
- Tenant non-default: tidak ada di produksi; multi-tenant B2B/widget ditunda.

## 10. Peta Dokumen untuk AI Baru

1. [`../PROMPT.md`](../PROMPT.md): aturan kerja dan router domain.
2. Dokumen ini: operasional.
3. [`PROJECT_STATE.md`](PROJECT_STATE.md): status produk dan kapabilitas.
4. [`plans/backlog/README.md`](plans/backlog/README.md): sisa pekerjaan.
5. Domain terkait di `docs/domains/` + konteks platform di `docs/context/`.
6. Riwayat: [`PROGRESS.md`](PROGRESS.md) (terbaru di atas) dan `docs/progress/*`. Rencana lama: `plans/archived/`.
