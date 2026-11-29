# Rencana kloning WuzzChat untuk aplikasi klien

> Dibuat 15 Nov 2026, diperbarui 30 Nov 2026 (draf, belum dikerjakan). Dikerjakan **di sesi lain dan repository lain**. Repo WuzzChat ini hanya sumber salinan kode; jangan mengubah WuzzChat sebagai bagian dari pekerjaan klien.
>
> Titik dasar kode: commit `1ea9a71` (`main` WuzzChat, 21 Nov 2026 — atau `main` terbaru saat mulai kloning). Catat hash yang benar-benar disalin di README repo klien.

## 0. Ringkasan

- **Fitur aplikasi klien (khusus mobile):** chat pribadi (**tanpa E2EE dulu**), grup chat, grup privat dengan tautan undangan, semua media chat (foto, voice note, berkas, video via R2), dan **grup berbayar dengan Star** (termasuk pendaftaran Creator dan `/admin/stars`).
- **Autentikasi:** pengguna mobile **100% Login Google sejak awal** (tanpa daftar/login password; user tetap memilih `username` sebagai *handle* saat onboarding). Panel web `/admin` tetap memakai **username + password** khusus staf agar tidak perlu mengubah alur login admin.
- **Tanpa web chat:** `frontend/` hanya memuat halaman legal (`/privacy`, `/terms`, `/delete-account`, `/child-safety`, `assetlinks.json`), landing sederhana, dan panel `/admin`.
- **Cara:** repo baru dari salinan kode **tanpa riwayat git dan tanpa `docs/` WuzzChat**. Fitur yang tidak dipakai **dibuang dari kode**, bukan sekadar dimatikan lewat sakelar.
- **Lingkungan:** semuanya terpisah, tidak ada yang dipakai bersama WuzzChat. Itu berlaku untuk VPS, database, Redis, penyimpanan media (R2), domain, Firebase, OAuth Google, bot Telegram, dan keystore (serta Play Console & service account bila nanti naik ke Play Store).
- **Tanpa ketergantungan Google Play Console di tahap awal:** seluruh aplikasi bisa jalan penuh (APK lokal, Login Google, FCM push, chat, grup, media, dan alur beli Star + grup berbayar) tanpa akun Play Console. Pembelian Star memakai **mode `mock`** + kredit uji admin; Play Billing sungguhan baru masuk fase lanjutan setelah klien memiliki akun Play Console (bagian 6).

## 1. Masukan yang harus ada sebelum mulai (dari pengguna/klien)

| # | Butuh | Dipakai untuk |
|---|---|---|
| 1 | Nama aplikasi, nama paket Android (mis. `com.klien.chat`), skema deep link | `app.json`, Firebase, OAuth, dan (nanti) Play Console |
| 2 | Domain web/API (mis. `chat.klien.id`) | nginx, TLS, App Links, `CORS_ALLOWED_ORIGINS`, halaman legal & `/admin` |
| 3 | *(Fase lanjutan Play Store)* Pemilik akun Play Console **dan** profil pembayaran (disarankan milik klien) | Belum wajib saat tahap awal/APK; baru wajib saat rilis Play Store |
| 4 | Penanggung jawab hukum/pajak Star dan email dukungan | `/terms`, `/privacy`, (nanti) listing Play |
| 5 | Ikon, warna, logo (SVG/PNG) | Ikon aplikasi, splash, halaman web legal/admin |
| 6 | **Sudah diputuskan (30 Nov 2026):** E2EE = **buang dulu (Opsi A)**, panggilan suara = **buang dulu**, login = **Google-only (mobile) + username/password khusus staf (`/admin`)**, web = **tanpa web chat (legal + `/admin` saja)**, media = **semua dipakai (foto, voice note, berkas, video R2)**, Play Console = **belum ada (semua dimock/dummy dulu)** | Menjadi acuan bagian 3–8 |
| 7 | Kepemilikan kode/lisensi (beli putus vs lisensi) | Kontrak; memengaruhi apakah perbaikan WuzzChat boleh dibawa ke repo klien |

Tanpa butir 1 dan 2, pekerjaan sampai bagian 3 tetap bisa jalan dengan nama sementara, tetapi ganti nama paket Android sesudah ada di Play **tidak mungkin**. Jadi butir 1 wajib final sebelum rilis publik pertama.

## 2. Membuat repo baru

1. Buat folder baru di luar repo WuzzChat dan repo kosong di remote milik pengguna/klien (privat).
2. Salin **hanya berkas yang dilacak git** dari commit dasar, misalnya `git archive 1ea9a71 | tar -x -C <folder-baru>`. Dengan cara ini berkas yang di-*ignore* (`.env`, kunci) tidak ikut.
3. **Jangan ikut disalin, atau langsung hapus:**
   - `docs/` seluruhnya. Tulis ulang ringkas untuk klien (bagian 9).
   - `PROMPT.md`. Buat versi klien (aturan kerja sama, tanpa referensi WuzzChat).
   - `load-test/results/`, `frontend/.design-qa/`.
   - `mobile/google-services.json`. Ini **milik project Firebase WuzzChat**; ganti dengan milik klien.
   - `frontend/public/.well-known/assetlinks.json`. Isinya sidik jari kunci WuzzChat; ganti.
   - `backend/nginx-wuzz.conf`. Buat ulang untuk domain klien.
4. **Tidak boleh pernah disalin:** `JANGAN-DI-COMMIT.md`, `wuzz-chat-*.json` (service account), `.env` apa pun, keystore `~/keystore/wuzzchat-release.jks`, `~/wuzz-releases/`.
5. Ganti modul Go `github.com/bms-del112/wuzz-chat` di `backend/go.mod` dan semua import.
6. Commit pertama: "initial import from base <hash>". Setelah itu kerja di `dev` seperti aturan WuzzChat.
7. Jalankan semua tes (backend, frontend, mobile) **sebelum** membuang fitur. Itu garis dasar; kegagalan setelahnya berarti akibat pemangkasan.

## 3. Pemangkasan fitur

Prinsip: buang dari luar ke dalam (layar/rute → handler → store → tabel), jalankan tes setelah tiap modul. Bila sebuah modul ternyata dipakai oleh grup berbayar, **pertahankan** dan catat.

### 3.1 Dibuang

| Fitur | Backend | Web (`frontend/app`) | Mobile | Tabel |
|---|---|---|---|---|
| Linimasa (feed) | `internal/feed`, `api/feed_handler.go` | bagian feed (cek komponen) | `FeedScreen`, `PostReaderScreen`, tab "Feed" | `feed_posts`, `feed_likes`, `feed_comments` |
| Game Wuzz Grid | `internal/game`, `api/game_handler.go`, `api/moderation_game.go` | papan/admin game bila ada | `GameScreen` | `game_*` (6 tabel) |
| AI Memory | `internal/ai`, `internal/memory`, `api/memory_handler.go`, worker memory | UI memory | UI memory di grup | `forum_memory_jobs`, `memory_*`, `artifact_evidences`, `approved_memories` |
| Paket forum Free/Pro | `internal/entitlement`, `api/entitlement_handler.go`, `store/entitlement_*`, `forum_extend` | `admin/plans` | layar paket/perpanjang | `user_entitlements`, `entitlement_events` |
| Forum/topik & subgrup | `store/forum_lifecycle`, `sql_group_store_forums`, `subgroup*`, `user_forums`, worker SubGroupTTL | `app/sub` | UI topik di grup | **cek dulu**: grup berbayar dibangun di atas grup privat biasa; pastikan tidak bergantung pada forum sebelum dibuang |
| Enkripsi chat (E2EE) — **Opsi A** | `api/transfer_handler.go`, `store/transfer_store.go`, tes E2EE/transfer | `lib/crypto/*`, `/transfer`, modal E2EE | `e2eeService.ts`, `crypto.ts`, `keyTransfer.ts`, `roomKeyStore.ts`, `undecryptable.ts`, `DeviceTransferModal`, `E2EEKeyModal`, `KeyConflictModal`, `SafetyNumberModal`, indikator gembok, simplifikasi `notificationBackgroundTask.ts` | Buang `key_transfers`; **pertahankan kolom `is_encrypted` (default `false`) di `messages`** agar fleksibel bila E2EE ditambah di v2 |
| Panggilan suara (WebRTC) | `api/ice_handler.go`, config `TURN_*`/`STUN_*` (tidak perlu `coturn`) | — | `CallsHistoryScreen`, tab "Calls", `react-native-webrtc`, layanan/UI panggilan masuk & aktif | — (izin mikrofon tetap dipakai untuk voice note) |
| Web chat (khusus mobile) | — | `/chat`, `/login` (chat), `/transfer`, `/sub`, `WebPausedGate`, `NEXT_PUBLIC_WEB_PAUSED`, klien WS & IndexedDB web | — | — (sisakan hanya halaman legal, landing sederhana, dan `/admin`) |
| Daftar/login password pengguna | Buang `POST /api/auth/register` & ganti sandi pengguna; batasi `POST /api/auth/login` **khusus akun staf (`/admin`)** | — (login `/admin` tetap pakai username/password tanpa perubahan) | Form login/daftar password & layar ganti password | — |
| Tenant B2B & provisioning | `api/b2b_middleware.go`, `provisioning_handler.go`, `credential_handler.go`, `store/tenant_audit` | — | — | `tenants`, `tenant_api_keys`, `exchange_tokens` |
| Pembekuan akun tanpa Google | `api/link_freeze_middleware.go`, env `GOOGLE_LINK_*` | pengumuman penautan | `GoogleLinkRequiredScreen` | — (logika migrasi khusus WuzzChat; di klien semua akun lahir dengan Google) |
| Tautan pendek | `short_link_handler`, `short_link_store` | — | — | cek tabel |
| Alat bantu | `cmd/orphanreport`, `internal/orphanreport`, `load-test/` | — | — | — (`cmd/r2check` dipertahankan karena R2 dipakai) |

Catatan:
- **Kolom `tenant_id`** tersebar di banyak tabel dan kueri. **Jangan dicabut**: biarkan semua data di tenant `default`. Cukup buang jalur B2B. Mencabutnya berisiko besar tanpa manfaat.
- **Kolom `is_encrypted` (Opsi A E2EE)**: semua DM baru dikirim dengan `is_encrypted: false` (plaintext saat aplikasi aktif, tetap terenkripsi TLS/WSS in-transit & at-rest di server). Pastikan preview notifikasi push (FCM) langsung menampilkan isi pesan (sesuai pengaturan privasi) tanpa fallback `"Pesan terenkripsi"`, dan hapus semua klaim "End-to-End Encrypted" di UI & halaman legal.
- Bersihkan juga: entri `openapi.yaml` (kedua salinan), rute di `internal/app/router.go`, wiring di `wire.go`, rate limit, `account_eraser.go` (hapus baris tabel yang dibuang), tes yang terkait, dan teks `/privacy` serta Data Safety.

### 3.2 Dipertahankan (inti produk klien)

- Auth: **Google Sign-In only** di mobile (`auth_google_handler`, `google_auth.go`, onboarding pilih `username` sebagai handle), refresh token, sesi, batas 2 perangkat; serta `POST /api/auth/login` khusus staf untuk panel web `/admin`.
- Chat pribadi (non-E2EE) dan grup, semua media chat (**foto, pesan suara, berkas, dan video via Cloudflare R2** + retensi 1 hari), pin, balas, hapus/ubah pesan, notifikasi push (FCM).
- Teman/akun privat dan blokir.
- Grup privat dengan tautan undangan dan persetujuan admin (`group_invite_links`).
- **Star:** `stars.go`, `stars_play.go` (dengan **mode `mock` sebagai jalur utama tahap awal**), `creator_applications.go`, `internal/playbilling`, `/admin/stars`, `StarsScreen`, `services/starBilling.ts`, tabel `star_*`, `creator_*`, `paid_group*`, `play_purchases`.
- Moderasi: laporan, penangguhan, staf, Telegram, retensi bukti.
- Hapus akun (di dalam aplikasi mobile + halaman informasi `/delete-account`), antrean hapus media, cek versi aplikasi (`MIN_MOBILE_BUILD`).
- Halaman web minimal: `/privacy`, `/terms`, `/delete-account`, `/child-safety`, `/.well-known/assetlinks.json`, landing sederhana, dan `/admin` (`/admin/stars` & moderasi).

## 4. Ganti merek

- Teks "Wuzz"/"WuzzChat" muncul di ±500 berkas yang dilacak (sebagian besar akan hilang bersama `docs/`). Cari ulang setelah pemangkasan dan ganti semua yang terlihat pengguna: string UI, notifikasi, email, Telegram, halaman legal, User-Agent `WuzzChat-Mobile`, judul web.
- `mobile/app.json`: `name`, `slug`, `scheme`, `android.package`, host App Links (`chat.wuzzhub.id` → domain klien), ikon, splash, warna.
- Domain `chat.wuzzhub.id` ada di ±30 berkas (config mobile, web, backend, legal). Jadikan satu konstanta/env bila belum.
- Klien OAuth Web Google di `mobile/src/api/config.ts` diganti milik klien.
- `build-release.sh`: buat salinan baru untuk klien (keystore, alias, folder arsip berbeda). Jangan pakai skrip WuzzChat.

## 5. Lingkungan baru (semuanya milik klien atau atas nama proyek klien)

| Komponen | Yang dibuat | Env/berkas |
|---|---|---|
| VPS | VPS baru (≥2 vCPU, 2 GB RAM, disk ≥40 GB), Docker, SSH dengan kunci, firewall | `backend/docker-compose.yml`, nginx + TLS |
| Database | Postgres baru (Supabase project baru atau Postgres terkelola) | `DATABASE_URL`/`DB_*`; skema dibuat otomatis dari `store/sql.go` |
| Redis | instance baru | `REDIS_URL` |
| Media | bucket Cloudflare R2 baru (wajib untuk foto/voice/berkas/video) | `R2_*`, `STORAGE_DRIVER=r2` |
| Web | project Vercel baru, domain klien (hanya legal, landing, `/admin`) | `NEXT_PUBLIC_*` |
| Push | project Firebase baru gratis (FCM — tidak butuh Play Console) | `mobile/google-services.json`, kredensial FCM di server |
| Login Google (wajib) | project Google Cloud baru gratis, klien OAuth Web + Android (SHA-1 keystore lokal dulu; nanti tambah SHA-1 Play App Signing bila naik Play) | `GOOGLE_OAUTH_CLIENT_IDS` |
| Play Billing *(fase lanjutan)* | **Belum perlu di tahap awal** (pakai `STARS_PLAY_BILLING=mock`). Service account baru dibuat nanti saat klien sudah punya Play Console | `PLAY_PACKAGE_NAME`, `PLAY_SERVICE_ACCOUNT_JSON` (kosong saat mode `mock`) |
| Moderasi | bot dan grup Telegram baru | `TELEGRAM_*`, `MODERATION_*` |
| Rahasia | `JWT_SECRET`, `VAPID_*` dibuat baru (jangan pakai ulang punya WuzzChat; tidak perlu `TURN_SECRET`) | `.env` VPS |
| Keystore | keystore lokal baru untuk penandatanganan APK (simpan aman; bisa dipakai sebagai upload key bila nanti naik Play) | di luar repo |

Simpan semua rahasia di luar repo, sama seperti aturan WuzzChat. Buat `.env.example` baru tanpa variabel fitur yang dibuang.

## 6. Pembayaran: mode `mock` dulu (tanpa Play Console), Play sungguhan belakangan

Prinsip utama: **aplikasi klien tidak boleh bergantung pada akun Google Play Console** agar seluruh alur (beli Star → masuk grup berbayar → Star masuk kreator → kelola di `/admin/stars`) bisa langsung dipakai dan didemokan lewat APK lokal.

1. **Tahap awal / tanpa Play Console (WAJIB — mode `mock` + kredit uji):**
   - Env: `STARS_ENABLED=true`, `PAID_GROUPS_ENABLED=true`, `STARS_TEST_GRANTS=true`, `STARS_PLAY_BILLING=mock`. `PLAY_PACKAGE_NAME` dan `PLAY_SERVICE_ACCOUNT_JSON` dibiarkan kosong.
   - **Backend:** `STARS_PLAY_BILLING=mock` memakai pemeriksa tiruan yang mengembalikan katalog paket Star dummy, menerima pembelian secara **idempoten**, mengkreditkan Star, dan menandai transaksi sebagai **uji/mock** di `play_purchases` serta tampil berlabel uji di `/admin/stars`. Admin juga tetap bisa menambah Star uji manual lewat `/admin/stars`.
   - **Pengaman:** server **menolak menyala** dengan `mock` bila kunci Play Billing produksi (`PLAY_SERVICE_ACCOUNT_JSON`) terpasang atau saat `STARS_PLAY_BILLING=true`.
   - **Mobile (`starBilling.ts`):** bila server menandai mode `mock`, tombol "Tambah Star" **tidak memanggil `expo-iap`**, melainkan membuka lembar konfirmasi simulasi (*Simulasi Pembelian — Mode Uji*: tombol **Simulasikan Berhasil** / **Batal**) lalu mengirim token uji ke server.
   - **Tes:** kredit masuk sekali (idempoten), transaksi berlabel uji di `/admin/stars`, dan ditolak jika kunci Play produksi terpasang.
2. **Fase lanjutan — saat klien sudah memiliki akun Play Console:** daftarkan aplikasi di Play Console klien, buat produk `star_*` (harga dari klien), daftar penguji lisensi khusus, unggah AAB ke **Internal testing**, lalu uji pembelian kartu uji (setuju, tolak, lambat, chargeback/voided) seperti tabel uji WuzzChat 15 Nov 2026.
3. **Produksi Play Store:** `STARS_TEST_GRANTS` kosong, `STARS_PLAY_BILLING=true`, satu pembelian nyata dari akun bukan penguji.

Aturan Play (berlaku bila nanti naik ke Play Store): Star adalah barang digital, jadi di aplikasi dari Play wajib lewat Google Play Billing (tidak boleh Midtrans/transfer untuk Star). Pencairan pendapatan kreator belum ada di WuzzChat; bila klien butuh, itu proyek terpisah dengan kajian hukum.

## 7. Play Console dan legal *(legal dipakai sejak awal; Play Console untuk fase lanjutan)*

- Halaman `/privacy`, `/terms` (termasuk ketentuan Star: tidak bisa dipindah/ditukar/diuangkan, hangus saat hapus akun; **tanpa klaim E2EE**, nyatakan enkripsi TLS/WSS in-transit & at-rest), `/delete-account` (konfirmasi akun Google dari dalam aplikasi), `/child-safety` atas nama klien.
- `assetlinks.json` di domain klien: tahap awal isi sidik jari SHA-256 keystore APK lokal klien; nanti tambahkan sidik jari kunci Play App Signing bila naik Play Store.
- *(Saat naik ke Play Console)*:
  - Data Safety lebih sedikit dari WuzzChat (tanpa game, feed, AI, panggilan suara). Mulai dari tabel `PLAY_STORE_LISTING.md` 2.2 dan 2.6 WuzzChat, lalu buang kategori fitur yang dihapus.
  - IARC: pembelian digital = Ya, interaksi pengguna = Ya.
  - Financial features: tidak ada (Star hanya untuk konten dalam aplikasi).
  - App Access: jelaskan alur Login Google dan siapkan akun Google uji khusus bila peninjau perlu menguji grup berbayar. Target audiens 13+ atau sesuai klien, trader status UE bila akun developer trader.

## 8. Urutan kerja dan kriteria selesai

| Tahap | Isi | Selesai bila |
|---|---|---|
| A | Repo baru, salinan bersih (`git archive 1ea9a71`), ganti modul Go, tes dasar | Semua tes lulus sama seperti di WuzzChat |
| B | Pemangkasan fitur (3.1: feed, game, AI, paket forum, forum, E2EE Opsi A, panggilan suara, web chat, auth password user, B2B, freeze), satu modul per commit | Tes lulus; tidak ada rute/tabel/layar fitur terbuang; `/admin` tetap bisa login username/password; `go vet`, `tsc`, lint bersih |
| C | Ganti merek (4) + hapus seluruh klaim E2EE | Pencarian "wuzz" tidak menemukan teks yang terlihat pengguna atau domain WuzzChat |
| D | Lingkungan lokal dan staging di VPS klien (5) + build APK lokal | Daftar/login Google, chat DM (non-E2EE) & grup di dua HP, semua media (foto/voice/berkas/video R2), undangan, notifikasi push jalan tanpa Play Console |
| E | Star dengan mode `mock` & kredit uji admin (6.1) | Alur simulasi beli Star → bayar grup berbayar → masuk grup → tampil di `/admin/stars` terbukti ujung ke ujung di dua HP tanpa Play Console |
| F *(fase lanjutan)* | Play Console: Internal testing + billing uji `expo-iap` (6.2), legal & Data Safety (7) | Pembelian kartu uji dan voided terbukti *(baru dikerjakan setelah klien punya akun Play Console)* |
| G *(fase lanjutan)* | Produksi Play Store | Rilis disetujui; satu pembelian nyata; `MIN_MOBILE_BUILD` dinaikkan **hanya setelah** build tayang |

Batas kerja AI sama seperti di WuzzChat: AI tidak deploy, tidak build APK/AAB rilis, tidak menaikkan versi di luar perintah, tidak push tanpa izin tertulis, dan tidak menyentuh rahasia.

## 9. Dokumen minimal di repo klien

`README.md` (cara jalan lokal, commit dasar), `PROMPT.md` versi klien, `docs/OPERATIONS.md` (env, sakelar, urutan rilis), `docs/domains/STARS_WALLET.md` (salin aturan Star yang relevan), `docs/PLAY_STORE_LISTING.md` (Data Safety klien), `docs/PROGRESS.md`.

## 10. Membawa perbaikan dari WuzzChat setelah kloning

- Kedua repo tidak berbagi riwayat, jadi perbaikan dibawa **manual** (patch/cherry-pick berkas). Catat di repo klien: "disinkronkan dari WuzzChat `<hash>`".
- Prioritas yang dibawa: perbaikan keamanan, auth, Star/billing, media R2, dan (nanti) kepatuhan Play.
- Pastikan kontrak (butir 1.7) mengizinkan arah sebaliknya bila perbaikan dari repo klien ingin dibawa ke WuzzChat.

## 11. Jebakan yang sudah diketahui dari WuzzChat

- Nama paket Android dan keystore tidak bisa diganti setelah rilis Play (simpan keystore lokal APK dengan aman sejak tahap awal).
- Jangan menaikkan `MIN_MOBILE_BUILD` sebelum build baru benar-benar tersedia ke pengguna (atau tayang di Play), atau pengguna terkunci HTTP 426.
- Perubahan `.env` baru berlaku setelah `docker compose up -d`.
- *(Fase Play Billing)* `STARS_PLAY_BILLING=true` tanpa kunci service account yang valid = fitur diam-diam mati (cek log `⚠️ Pembelian Star`); di tahap awal tanpa Play Console, gunakan `STARS_PLAY_BILLING=mock`.
- *(Fase Play Billing)* Akun Play yang ada di daftar penguji lisensi selalu mendapat kartu uji, juga di build Produksi; pembelian yang dibayar tetapi belum dikonfirmasi di-refund otomatis Google setelah 3 hari, jadi jangan matikan billing saat ada pembelian tertunda.
