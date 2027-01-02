# ⚙️ Backend Progress Log — Wuzz Chat

## Perbaikan audit lanjutan Feed Fase 1 · 1 Januari 2027

Cursor Terbaru dan Resmi memakai kombinasi sematan, waktu dan ID dengan kompatibilitas cursor lama. POST pratinjau menghilangkan URL aset. Kolektor menambah riwayat bucket privat dan API admin menyajikan penghitung pengiriman agregat. Builder dan toolchain menggunakan Go 1.26.12. [Bukti dan batas QA](../plans/active/SOCIAL_NETWORK_R2_QA.md#perbaikan-audit-lanjutan-fase-1).

**Terbukti di VPS.** Backend `2e2a3445` aktif dalam mode Normal. Health dan kesiapan origin lulus, Follow aktif, dan probe anonim pada Feed, gambar, pratinjau serta status penyimpanan mendapat 401 dengan `no-store`. QA dengan sesi sah dan sampel panel penyimpanan masih terbuka. [Bukti deployment](../plans/active/SOCIAL_NETWORK_R2_QA.md#deploy-backend-perbaikan--1-januari-2027).

## Aktivasi awal Feed Fase 1 · 1 Januari 2027

Backend `3b0170cd` kembali ke mode Normal setelah migrasi. Operator melaporkan migrasi dan verify lulus serta sumber lama dicabut. Probe publik mengonfirmasi API dan Follow aktif. Uji SQLite mengulangi bug pagination saat seluruh halaman tersemat atau batas halaman memiliki waktu terbit identik. [Audit sebelum perbaikan](../plans/active/SOCIAL_NETWORK_R2_QA.md#audit-lanjutan-setelah-kembali-normal).

## Deployment Fase 1 · 1 Januari 2027

**Terbukti di VPS.** Backend `3b0170cd` terpasang, sehat saat diuji dan dihentikan kembali dalam Maintenance Penuh. LIST kedua bucket lulus dengan konfigurasi container. **Tes lokal.** Lima kasus pemeriksaan Follow dan indeks blokir lulus pada PostgreSQL sementara. **Dilaporkan operator.** Pemeriksaan baca-saja pascadeploy mengonfirmasi Follow aktif, indeks blokir siap, LIST dua bucket serta kelima gambar cocok. **Tes lokal.** Tujuh simulasi pintasan plan dan dua belas simulasi apply atau verify lulus dengan data sintetis. Pemeriksaan baca-saja mode Penuh dan status container lulus di VPS. **Dilaporkan operator.** Plan tersimpan lokal untuk lima gambar dengan total 5.758.532 byte. Operator melaporkan `Mode=apply Posts=5 Images=5 Bytes=5758532`. Verifikasi terpisah masih menunggu. Sumber lama belum dicabut. [Bukti dan batas](../plans/active/SOCIAL_NETWORK_R2_QA.md#kesiapan-vps-dan-migrasi).

## Maintenance Penuh · 1 Januari 2027

**Terbukti.** Operator mengaktifkan Penuh. Container lama berhenti dengan exit 0. Panel tetap aktif dan ketiga jalur publik yang diuji menampilkan 503. **Hasil operator.** Backup final dan pemulihan lokal skema `public` lulus untuk lima postingan berlampiran dan lima gambar (5.758.532 byte). **Tes lokal.** Sebelas simulasi alur backup final dan tiga uji arsip serta pemulihan sintetis lulus. [Bukti dan batas](../plans/active/SOCIAL_NETWORK_R2_QA.md#kesiapan-vps-dan-migrasi).

## Persiapan Fase 1 · 1 Januari 2027

**Terbukti di VPS.** Variabel bucket privat tersedia di berkas env untuk deployment mendatang. Container lama belum memuatnya. Setelah pasangan S3 v2 dipasang di konfigurasi standar laptop dan VPS, LIST kedua bucket lulus pada keduanya. Token lama masih diperlukan container berjalan. **Dilaporkan operator.** Preflight baca-saja dengan v2 lulus untuk PostgreSQL 17 dan lima gambar sesuai inventaris awal. **Tes saja.** Kompilasi target Linux, suite Go, race terarah, backup, pemulihan dan migrasi sintetis lulus. [Bukti dan batas](../plans/active/SOCIAL_NETWORK_R2_QA.md#kesiapan-vps-dan-migrasi).

## Perbaikan audit Fase 1 · 31 Desember 2026 · tes saja

`auth/middleware.go` dan `store/token_store.go` menahan sesi yang tak dapat diperiksa. Tiket Feed memerlukan INSERT berhasil. POST pratinjau melewati cache dan laporan staf tidak memuat referensi gambar pribadi. Suite 879 lulus, 3 dilewati, vet dan uji race terarah lulus. Belum diuji di VPS. [QA R2](../plans/active/SOCIAL_NETWORK_R2_QA.md#audit-akhir-fase-1).

## Backup Feed lokal · 31 Desember 2026

**Terbukti oleh operator.** Preflight versi 17 lulus dengan transaksi PostgreSQL baca-saja, pg_dump 17 dan image Docker lokal. **Tes saja.** `cmd/feedinventory/backup.go`, `ops/feed-backup.py` dan `ops/test-feed-backup.py` memisahkan ekspor lima media, arsip terenkripsi dan restore terisolasi. Simulasi PostgreSQL 16 dan Docker 17 lulus, termasuk penolakan data rusak. Go vet, 11 tes alat dengan race detector, 876 tes backend dan build web lulus, tiga tes backend dilewati. Pemindaian keamanan mencatat peringatan lama Firebase. **Terbukti oleh operator.** Arsip awal terenkripsi berhasil dibuat dengan dump skema `public` yang terbaca dan lima gambar sebesar 5.758.532 byte. Pemulihan lokal dari arsip asli lulus. Kelima referensi postingan cocok dengan berkas yang diverifikasi. Backup saat penulisan sudah dihentikan dan migrasi produksi masih tertunda. [Prosedur operator](../OPERATIONS.md#backup-lokal-feed-sebelum-migrasi).

## Simulasi migrasi lima gambar · 31 Desember 2026 · tes saja

`cmd/feedinventory/migrate.go` menambah `migrate check` untuk membaca sumber tanpa manifest. `migrate_test.go` menguji lima lampiran dengan total 5.758.532 byte, penolakan redirect, penyalinan, verifikasi dan pemulihan referensi. 11 tes alat dengan `-race` lulus di PostgreSQL 16 sementara dan HTTP tiruan. Vet dan suite backend lulus dengan 876 tes tingkat atas lulus dan tiga dilewati. Build web lulus. Audit keamanan 10 lulus dan satu peringatan lama Firebase. [QA R2](../plans/active/SOCIAL_NETWORK_R2_QA.md) mencatat batas pengujian.

**Terbukti oleh operator.** `migrate check` membaca 4 gambar R2 (4.284.832 byte) dan 1 gambar Supabase (1.473.700 byte). Hasil sesuai inventaris. Akses anonim sumber Supabase masih terbuka. Settings Production untuk satu-satunya aplikasi Workers & Pages yang terlihat menunjukkan aset statis tanpa binding R2. Peninjauan token build tetap ditunda. Cache Rules menunjukkan bypass khusus `media.wuzzhub.id`. Dashboard menunjukkan DNS only untuk record A `chat-api.wuzzhub.id`. Transformations zona `wuzzhub.id` nonaktif saat diperiksa. Cache Nginx, respons aktual kedua akun dan penutupan URL lama masih perlu diverifikasi.

## Hapus Pengikut · 31 Desember 2026 · tes saja

Handler, service, repositori dan OpenAPI memakai ID relasi aktif. Tes integrasi Follow dan Feed dengan `-race` lulus pada SQLite dan PostgreSQL sementara. Belum diterapkan di VPS.

## Privasi Feed Fase 1 · 31 Desember 2026 · tes saja

`feed/infra/sql_repository.go` memeriksa Follow, blokir dan tenant sebelum pagination serta di transaksi. Tambahan indeks parsial dan pemeriksaan ID bersama. `api/feed_private.go`, `storage/feed_private.go` dan tiket R2 memisahkan foto dari CMS Resmi. Sinyal perubahan privasi di Hub dan normalisasi marker chat/forward/edit/push. Matriks SQLite dan PostgreSQL 16 dengan R2 tiruan lulus. Belum diuji dengan R2, CDN atau VPS produksi. [QA R2](../plans/active/SOCIAL_NETWORK_R2_QA.md).

**Inventaris media lama.** Alat lokal [feedinventory](../../backend/cmd/feedinventory/main.go) untuk operator mencocokkan referensi PostgreSQL dengan daftar R2. Uji PostgreSQL 16 sementara dan daftar sintetis lulus. Hasil operator menunjukkan 4 dari 5 lampiran cocok dengan 4 objek R2 (4.284.832 byte). Satu lampiran lain cocok dengan metadata Supabase (1.473.700 byte). [Petunjuk dan batas](../OPERATIONS.md#inventaris-media-feed-sebelum-migrasi).

**Simulasi migrasi.** `cmd/feedinventory -dry-run` mengelompokkan pola URL, memeriksa pemilik per tenant dan menyimulasikan penggantian seluruh lampiran per postingan di memori. `storage.ValidFeedHandle` dipakai bersama jalur penyajian untuk memeriksa bentuk handle. Uji lokal [tercatat di QA R2](../plans/active/SOCIAL_NETWORK_R2_QA.md#simulasi-migrasi--tes-lokal). Simulasi operator menghasilkan 4 kandidat R2 dan 1 lampiran berpola Supabase yang masih ditahan. Mode baca-saja `-check-supabase` memeriksa metadata di PostgreSQL tanpa membuka URL lampiran. Lulus uji sintetis. Hasil operator mengonfirmasi satu baris metadata pada bucket publik tanpa konflik yang terdeteksi. Tetap verifikasi berkas dan pencabutan akses lama sebelum aktivasi.

**Migrasi lokal.** `cmd/feedinventory/migrate*.go`, `transfer.go` dan `internal/storage/feed_migration.go` menambah subperintah eksplisit untuk menyalin objek R2 lama dan Supabase publik ke R2 privat. Manifest berizin privat, SHA-256, PUT bersyarat, pemeriksaan konflik dan transaksi dengan perbandingan nilai asli. Uji sintetis mencakup gangguan di tengah penyalinan, pengulangan, rollback transaksi dan pemulihan sebelum aktivasi. [Runbook](../OPERATIONS.md#migrasi-feed-ke-r2-privat). Belum ada operasi produksi.

**Pemeriksaan token R2.** `ops/check-feed-access.sh` dan `cmd/feedaccess` menyediakan pemeriksaan LIST dua bucket secara bawaan dan uji objek sementara khusus bucket privat secara opsional. Operator melaporkan PASS LIST pada kedua bucket R2. PUT, GET bertanda tangan dan pembersihan objek uji privat dikonfirmasi operator. Pemeriksa GET anonim kini membedakan penolakan otorisasi spesifik dari HTTP 400 umum tanpa mencetak XML. Uji ulang operator lulus pada R2 nyata dengan HTTP 400 dan XML `InvalidArgument/Authorization` untuk GET anonim objek sintetis. [Bukti dan batas verifikasi](../plans/active/SOCIAL_NETWORK_R2_QA.md#bucket-privat-dan-token-baru--31-desember-2026).

## Optimasi Latensi Pengiriman Pesan WebSocket & DM Contact Policy — 30 Desember 2026

- **Root Cause Audit (`RMX3506` baseline):** RTT HP⇄VPS hanya ~172–198 ms, namun pending kirim pesan DM memakan **~1.7 dtk** (tanpa mengetik) hingga **~3.1 dtk** (mengetik ➔ langsung kirim) akibat 17 SQL round-trip berurutan ke Supabase Seoul (`dm_contact_policy` + pre-save gates), `onTyping` yang menjalankan transaksi `FOR UPDATE` + 12 SQL secara sinkron di `ReadPump` (*head-of-line blocking*), dan `RedisBroker.Publish` sinkron ke Upstash sebelum `TypeReceipt`/`TypeAck`.
- **Implementasi (`store/contact_lock.go`, `store/dm_contact_policy.go`, `ws/client.go`, `ws/contact_policy.go`, `ws/hub.go`, `app/wire.go`):**
  - `CanSendContactTyping` 12 SQL + `FOR UPDATE` ➔ **1 query read-only** (*fresh fail-closed*, O(1) grup) + *non-blocking coalesced* `dispatchTypingAsync` di `ReadPump` (0 ms *head-of-line blocking*).
  - `saveContactMessages` 15 SQL ➔ **6 SQL** (batch `LockContactUsers`/`lockAndValidateContactUsers`, 1-query `readContactRoom` dengan `FOR UPDATE OF c`, fold cek duplikat+block single-message DM, short-circuit `openContactDM` 0 SQL pada DM harian) + skip `IsConversationExpired` & `isAuthorizedForRoom` ganda untuk DM policy aktif (**17 ➔ 6 SQL**).
  - Reorder `SafeSend(TypeReceipt)` + `sendAck` sebelum `BroadcastRoom` + bounded async worker pool `Hub.SetAsyncBrokerPublish(true)` di `wire.go`.
- **Verifikasi:** `go vet ./...` 0 error, `go test -count=1 ./...` 100% PASS (28 paket), `go test -race -count=1 ./internal/ws/...` 0 data race, ditambah `dm_contact_policy_perf_test.go`, `typing_nonblocking_test.go`, dan `hub_cluster_perf_test.go`. Arsip: [`docs/plans/archived/30-12-2026-ws-send-latency-opt/HANDOVER.md`](../plans/archived/30-12-2026-ws-send-latency-opt/HANDOVER.md).

## Obrolan Suara di Dalam Grup (*Group Voice Room* V1) & Hotfix Webhook LiveKit — 27 Desember 2026 (terbukti live di VPS `d1333e5`)

- Menambah modul `internal/voice/` (`types.go`, `service.go`, `moderation.go`), 5 tabel aditif (`voice_room_settings`, `voice_rooms` + `idx_voice_rooms_one_active_per_group`, `voice_room_participants`, `voice_room_tickets`, `voice_room_extensions`), ekstensi audio-only `LiveKitProvider` (`["microphone"]` JWT & `"MICROPHONE"` Twirp), `AdminPermissions.StartVoiceRoom`, mutual exclusion 2 arah (`live_sessions` ↔ `voice_rooms`), transaksi Star atomik tiket & tambah durasi live, `VoiceLifecycleWorker`, routing webhook `voice_`, serta *In-Chat Voice Card* (`media_type='voice_room_card'`, `SkipPersist: true`, auto-arsip saat berakhir). Mode terkunci sejak sesi dimulai (**DEC-V13**).
- **Hotfix `d1333e5`:** menambahkan `VoiceStore.MarkParticipantConnected` dan memperbaiki `HandleVerifiedEvent` (`participant_joined` / `participant_left`) agar webhook LiveKit Cloud yang mengosongkan `room.numParticipants` (`0`) tidak memicu `empty_since` dan *auto-close* 120 detik saat Host aktif bicara (dikunci `TestVoiceService_WebhookParticipantJoinedZeroNumParticipantsDoesNotAutoClose`).
- **Status verifikasi produksi:** **terbukti live di VPS** (`d1333e5`, `wuzz-backend` `healthy`, `GET /health 200`, auto-migrasi Supabase 0 error); `MIN_MOBILE_BUILD=90`, `LATEST_MOBILE_BUILD=90`, `LATEST_MOBILE_VERSION=1.55.0` aktif & terverifikasi probe (`89` → `426`, `90` → `200`); `go vet ./...` & `go test -count=1 ./...` lulus 100%.

## Ganti & hapus foto grup — 27 Desember 2026 (terbukti live di VPS `2994ec0`)

- Menambah gerbang unggah `purpose=avatar` (gambar statis maks 5 MB, `avatarImageMIMEs`, tanpa `.gif`/`.svg`, validasi magic bytes), `UploadTicketStore.GetTicketOwner`, serta `R2GroupAvatarVerifier` termasuk penolakan query/fragment/double-slash bypass (`api/upload_security.go`, `api/media_handler.go`, `store/upload_tickets.go`, `api/group_avatar_verifier.go`).
- Menambah `SQLGroupStore.UpdateGroupInfoEx` (mendukung `remove_avatar` & mode avatar-only tanpa merusak `UpdateGroupInfo` lama), penegakan `edit_info` RBAC, fail-closed `GetGroupSummary`, isolasi `sub_`, pelepasan `MediaReleaser`, pesan sistem khusus, dan event WS `ws.TypeGroupInfoUpdated` (`ws/message.go`, `store/sql_group_store.go`, `group/entity.go`, `group/infra/sql_repository.go`, `group/service.go`).
- Menambah `http.MaxBytesReader` (256 KB) dan rate limit `POST /api/groups` (15/10m) & `PATCH /api/groups/{id}` (30/10m) di `api/group_handler.go`, `app/router.go`, dan `app/wire.go`.
- **Status verifikasi:** **terbukti live di VPS** (`2994ec0`, diuji dari perangkat `RMX3506` pada `Tes PP Grup` untuk ganti/hapus foto & RBAC; `go vet ./...`, `go test ./...`, `TestOpenAPISpecCopiesInSync`, dan `security-scan.sh` lulus 100%).

## Pemantauan penyimpanan

Rilis `724c27d` menambah `GET /api/admin/storage-status`, riwayat agregat
R2, dan catatan kegagalan purge. Tes integrasi SQLite dan PostgreSQL 16 lokal
memeriksa riwayat harian, RLS dan pemulihan antrean saat pencatatan gagal.
VPS terverifikasi sehat dan endpoint menerapkan HTTP 401/405 untuk akses tanpa
sesi dan permintaan tulis. Empat kategori Docker tersedia pada snapshot.

## Follow cutover dan Maintenance — 26 Desember 2026

- Cutover produksi selesai pada 25 Desember setelah backup Supabase online
  dan offline serta preflight dengan sumber utuh dan semua fase selesai.
  Seal active, backend sehat, dan kedua flag kontak true.
- Controller Maintenance dan konfigurasi Nginx berjalan. Mode Fitur aktif
  dengan dua akun uji. Whitelist berbasis ID akun dan disimpan sebagai file
  konfigurasi VPS. [Bukti cutover dan rilis](../plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).

## Kompatibilitas metadata PostgreSQL — 25 Desember 2026

Instalasi PostgreSQL baru membuat `users.metadata` sebagai JSONB. Pembacaan
pengguna mendukung kolom TEXT lama tanpa perubahan tipe saat startup.
Tes regresi PostgreSQL untuk TEXT dan JSONB, suite backend (33 paket), `go vet`,
dan build frontend lulus. Smoke test P7 dengan fitur
mati pada fixture TEXT berisi 500.000 pesan lulus login, pertemanan legacy,
DM, signaling dan blokir. Log VPS ditinjau secara read-only. Tipe kolom
produksi belum diverifikasi langsung pada saat pengujian fixture.
[Bukti dan batas pengujian](../plans/active/FOLLOW_P7_HANDOVER.md#simulasi-lokal-deploy-dengan-fitur-mati--25-desember-2026). Perbaikan masuk backend `41e3e2b` dan terpasang sebelum cutover. [Verifikasi deploy legacy](../plans/active/FOLLOW_P7_HANDOVER.md#riwayat-deploy-dalam-mode-legacy--25-desember-2026).

## P7 — tindak lanjut QA terpasang, 25 Desember 2026

**LULUS perangkat lokal** memakai QA existing 1.51.0 (85) pada RMX3506 dan CLI
dengan fixture P7 baru di loopback 18085. Follow pending/approval/mutual, E2EE
dua arah, clear/cold start, revoke/history/restore, call saat DM tertutup dan
nobody ditolak sesudah prepare pada foreground/background/keyguard PASS. Restart
recovery menjaga keputusan dan menahan mutasi; kembali normal tanpa backfill.
Kode produk/versi APK tidak diubah; aplikasi utama 1.50.0 (84) tetap utuh.

Regresi backend 33 paket/762 metode dan build web 26 halaman PASS. Helper/report/
screenshot sintetis ada di [bukti perangkat P7](../plans/active/FOLLOW_P7_EVIDENCE/DEVICE_HANDOVER.md).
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
[File, perintah, bukti, recovery dan pekerjaan tersisa P7](../plans/active/FOLLOW_P7_HANDOVER.md).
Berikutnya lanjutan verifikasi P7, bukan P8; tanpa commit/push/deploy/rilis/migrasi
produksi. Semua layanan fixture dihentikan setelah verifikasi.


### Follow dan privasi kontak — P4 (25 Desember 2026, `dev`)

- **LULUS LOKAL, tes saja:** CallService dan repository transaksi pada
  `connection/{call_policy.go,infra/call_policy.go}`, transport
  `api/call_handler.go`, guard `ws/call_policy.go`, integrasi checker/client/hub/
  wire/router serta empat berkas tes P4. Prepare memakai room signaling tanpa
  hak DM; empat opsi call, accepted/mutual dan block diperiksa ulang pada offer
  sebelum state/fanout/push/broker. Penolakan hanya socket caller ber-ID/room/code;
  privasi yang berubah tidak memutus sesi yang sudah diterima.
- **Verifikasi:** `GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...` PASS
  32 paket/753 metode. Dengan PG_TEST_ADMIN_DSN fixture/cache sama,
  `go test -race -v ./internal/connection ./internal/ws ./internal/app ./internal/store -run 'Test(CallContact|DMContact|Follow|ContactPolicy|MapLegacyContact)' -count=1`
  PASS 4 paket/30 metode, termasuk SQLite/PostgreSQL, gate/HTTP/rate, matriks,
  prepare–offer, rollback, tenant, block/privacy race, dua perangkat, spy push/
  broker, SDP dan lifecycle. Scan PASS=10 WARN=1 FAIL=0 termasuk go vet;
  OpenAPI identik/unique keys/350 refs/140 path dan whitespace PASS.
  TypeScript web/mobile, unit mobile 63/63 PASS; build CLI web gagal existing
  --showConfig, wrapper API TypeScript PASS tipe/prerender 26 halaman.
- **Gate/batas:** Ready=false dan ConfigureContactPolicy(service,false), DM/follow
  tetap tertutup. Belum staging/volume/latensi representatif, provider push/Redis
  atau perangkat nyata. P5/P6/P7 belum. Berikutnya P5 setelah penugasan (P6 juga
  memenuhi dependensi). PG 54329 dihentikan/bersih; tanpa commit/push/deploy/
  rilis/migrasi produksi. Kontrak/file/perintah/batas lengkap di
  [serah terima P4](../plans/active/FOLLOW_P4_HANDOVER.md).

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
  ulang, hasil dan batas ada di [serah terima P3](../plans/active/FOLLOW_P3_HANDOVER.md).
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
  [serah terima P2](../plans/active/FOLLOW_P2_HANDOVER.md); domain koneksi/profil, API/kedua OpenAPI,
  arsitektur, konteks backend, operasi, status produk, roadmap, runbook dan
  PROMPT telah disinkronkan. Perubahan P0/P1 yang sudah ada dipertahankan.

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
  [serah terima P1](../plans/active/FOLLOW_P1_HANDOVER.md) dan riwayat runbook; spesifikasi domain, arsitektur,
  peta backend, operasi, status produk dan roadmap disinkronkan. API/OpenAPI
  tidak diedit karena belum ada perubahan kontrak runtime.

### Follow dan privasi kontak — P0 (24 Desember 2026, `dev`)

- **LULUS LOKAL, tes saja:** audit jalur WS/forward/store/call/push/block/clear,
  metadata lama dan konsumennya, bukti backfill struktural, serta kontrak P2–P6
  ada di [serah terima P0](../plans/active/FOLLOW_P0_HANDOVER.md).
  Fixture sintetis PASS 3 metode; `GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...`
  dari backend PASS 32 paket (Groq/Redis integration SKIP), dengan loopback tes
  di luar sandbox setelah persetujuan auto-review. Scan skill keamanan dengan cache
  yang sama PASS=10 WARN=1 FAIL=0 termasuk go vet; govulncheck tidak tersedia.
  Kedua OpenAPI tetap identik; tidak ada endpoint/skema runtime yang diubah.
- P1 belum dikerjakan. Pemetaan publik mempertahankan metadata friends per field;
  privat lama friends/friends. Default akun baru everyone/friends tetap kontrak
  target, belum aktif. Validasi PostgreSQL/data historis representatif, staging,
  perangkat, push, persaingan transaksi dan cutover masih pekerjaan paket berikutnya.
  Daftar file, perintah dan hasil lengkap ada di riwayat runbook. Tidak ada deploy.

### Audit OpenAPI B8 untuk izin dan moderasi grup (`dev`)

- Cocokkan lima operasi pada tiga rute dengan `group_permissions_handler.go` dan `store/group_permissions.go`. Spesifikasi mencakup akses baca grup publik/privat, respons `permissions` dan status pemanggil, akses tulis berdasarkan peran, semantik penggantian objek izin, override admin melalui `permissions`, serta payload dan galat mute/unmute.
- **Tes lokal:** kedua salinan OpenAPI identik. Parsing YAML, pemeriksaan kunci ganda dan referensi lokal, delapan tes terfokus, serta `go test -v ./...` lulus. Tes live Groq dan integrasi Redis dilewati oleh suite. Spesifikasi tertanam belum diverifikasi di VPS.
- **Verifikasi VPS pada `ae9f67c`.** Kontainer sehat tanpa restart. Health memberi 200 dan rute izin grup tanpa sesi memberi 401. Spesifikasi pada binary sama dengan spesifikasi yang dideploy. `/api/docs` dan `/api/openapi.yaml` memberi 404 saat `ENABLE_API_DOCS` mati.
- **Sisa B8:** audit operasi grup lain, lalu domain berikutnya berdasarkan urutan audit. B9 tetap terbuka untuk dokumen domain lain.

### Label role grup English opsional (24 Des 2026, `dev`)

- `group_role_labels.display_label_en` ditambahkan untuk PostgreSQL dan SQLite. `POST` dan `PUT` menyimpan label opsional dan mempertahankan edit lama ketika field tidak dikirim. `GET /api/config` menyertakan label bila terisi. `config_version` memperhitungkan label English.
- **Tes lokal:** migrasi tabel lama, migrasi ulang, fallback, dan perubahan hash lulus pada SQLite dan PostgreSQL terisolasi. Tes izin admin, respons konfigurasi, dan sinkronisasi OpenAPI lulus.
- **Terbukti di VPS, 24 Des 2026 13.46 WIB (`07a4326`):** deploy selesai, auto-migration PostgreSQL sukses, container `healthy` dengan 0 restart, dan `/health` mengembalikan `ok`. Setelah pengguna mengisi label English di dashboard admin, `/api/config` mengembalikan `Pemilik` → `Owner`, `Admin` → `Admin`, dan `Anggota` → `Member`. API publik sempat mengembalikan 502 saat container baru memulai koneksi dan migrasi.

### Group Permissions & Moderation Suite — Mute Member, Slow Mode, Link Guard & Moderator Delete (23 Des 2026, di `main` `0e79a91`, **dideploy & terbukti live di VPS**)

- **Store & Migrasi (`store/{sql,group_permissions,group_store,sql_group_store,store,memory}.go`):** kolom aditif `muted_until`, `muted_by`, `mute_reason` pada `conversation_members` (Postgres & SQLite); perluasan `MemberPermissions` (`send_links`, `slow_mode_seconds` allowlist `0|10|30|60|300`) & `AdminPermissions` (`mute_members`, `delete_messages`); `MuteMember`, `UnmuteMember`, `GetMemberMuteStatus`, `ResolveParentGroupID`, `CanModerateDeleteMessage`, `DeleteMessageAsModerator`, dan pengayaan `GetGroupDetails`/`GetGroupMembers`.
- **REST, WS Enforcement & OpenAPI (`api/{group_handler,group_permissions_handler}.go`, `ws/{message,hub,client,group_moderation}.go`, `messaging/{repository,service,infra/sql_repository}.go`, `app/wire.go`, kedua salinan `openapi.yaml`):** endpoint `POST|DELETE /api/groups/{id}/members/{uid}/mute`, event WS `group_permissions_updated`/`group_member_muted`/`group_member_unmuted`, `StoreGroupModerationChecker` (mute lintas `grp_`/`sub_`; izin member & bounded slow mode khusus `grp_`) pada `onMessage` & `EditMessage`, serta moderator delete tanpa batas 60 dtk dengan pelepasan media R2 via `MediaReleaser`.
- **Bukti (*terbukti live di VPS `0e79a91` & HP fisik `RMX3506`*):** deploy `./deploy-chat.sh` sukses, `GET /api/config` `200`, `POST /api/groups/grp_test/members/u1/mute` (tanpa token) `401`, seluruh trafik mobile `200`; `go vet ./...`, `go build ./...`, `store`/`messaging`/`ws`/`app`/`api` PASS 100% (`TestGroupPermissions_SlowModeValidationAndMuteRBAC`, `TestGroupPermissionsHandler_MuteAndSlowModeEndpoints`, `TestGroupModeration_EnforcementScopeAndSlowMode`, `TestMessageService_DeleteMessageAsModerator`, `TestOpenAPISpecCopiesInSync`), `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**.

### Security Hardening Wave 3 (P2) — `MED-02`, `04`..`06`, `LOW-02`..`09`, `11`, `INFO-02`..`04` (23 Des 2026, di `main` `7833b8a`, **dideploy & terbukti live di VPS**)

- **W3-A:** CORS fail-closed (`shared/cors/cors.go`, `shared/config/config.go`), security headers global & `ENABLE_API_DOCS=false` (`app/router.go`), pembatasan `GET`/`HEAD` `/api/*/public-key` tanpa JWT hanya `?id=<uuid>` tenant `default` (`api/chat_handler.go`, `optionalJWTMiddleware`), guard tenant `default` admin global (`role_labels`, `upload_settings`, `moderation`).
- **W3-B:** `jsonBodyLimitMiddleware(512 KB)`, batas `users.metadata <= 4 KB`, `RemoveDevice` tanpa auto-register, `failClosedRoleResolver`, validasi WS `MediaURL`/`MediaType`/`FileName`/`FileSize` + allowlist `dm_` & SDP `<= 64 KB`, LiveKit webhook `WithExpirationRequired()` + bounded anti-replay `seenWebhookEvents`.
- **W3-C & Docker:** `escapeLikePattern` + `ESCAPE '\'`, HEIC major brand, `AcknowledgeDownload` fail-closed & cek error `Read`, `R2FeedMediaVerifier` fail-closed saat R2 aktif, validasi `AvatarURL` grup, redaksi error 500 + `r.Context()`, hapus komentar IP VPS, batas `StarValueMinor <= 1_000_000`, `LocalStorage` anti-traversal/symlink, `backend/.dockerignore`, pinned `Dockerfile` (`golang:1.26-alpine`/`alpine:3.21` + `HEALTHCHECK`), & hardened `docker-compose.yml`.
- **Bukti (*terbukti live di VPS `7833b8a` `healthy` & HP fisik `RMX3506`*):** `go vet ./...`, `go build ./...`, 8 berkas uji regresi baru + suite `shared`/`app`/`api`/`ws`/`live`/`store`/`storage`/`group` PASS (`api` `-skip TestE2E_Tahap4_SSRFAndDNSRebindingProtection`), `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**, probe HTTPS live & log `WuzzChat-Mobile/1.48.0` seluruhnya `200` (0 error `4xx`/`5xx`).

### Security Hardening Wave 2 (P1) — `HIGH-07`..`HIGH-09` & `MED-03`, `08`..`19`, `23` (23 Des 2026, di `main` `1ac77e1`, **dideploy & terbukti live di VPS**)

- **W2-A (`shared/config/config.go`, `shared/ratelimit/ratelimit.go`, `app/{wire,router}.go`, `api/{auth,provisioning}_handler.go`, `ws/handler.go`, `tenant/service.go`):** `TRUSTED_PROXY_CIDRS` + `TRUSTED_PROXY_HEADER=X-Real-IP`, bounded `IPRateLimiter` (`10000`), rate limit provisioning/users/refresh, dummy bcrypt `ValidateAPIKey`, dan redaksi error 500 provisioning.
- **W2-B (`store/session_store.go`, `authz/{repository,service}.go`, `authz/infra/sql_repository.go`):** `RevokeSession` atomik (`is_revoked = FALSE/0`), `ChangePassword` revokasi penuh + kick WS, `ConfirmOverride` revokasi sesi perangkat evicted, auto-generate `dev_<uuid>`, dan `RefreshToken` atomik single-claim.
- **W2-C (`api/link_preview.go`, `ai/{provider,service}.go`):** URL `<= 2048`, cache + rate limit sebelum DNS `isSafeHost`, hostname YouTube eksak, oEmbed `64 KB` + `safeAssetURL`; Gemini header `x-goog-api-key` + `redactAPIKey` + `2 MB` cap, delimiter prompt acak per-request, dan batas output terstruktur.
- **W2-D (`live/{service,stage_service}.go`, `store/{sql,stars_play}.go`, `ws/{hub,live_events,client}.go`, `playbilling/{client,service}.go`, `app/wire.go`):** `JoinLive` cek `!IsMutedByHost`, `ManageStage accept` re-verifikasi role/ban/tiket, `PauseLive` cek kuota slot paused, unique partial index `uq_live_sessions_group_live`, `BroadcastRoomFiltered` (tetap `Room: groupID`), rate limit frame WS, perbaikan `ListVoided` `token` + guard duplicate `nextPageToken`, dan callback `SetOnLiveTicketVoided` → `EvictViewerFromLive`.
- **W2-E (`api/{media,transfer}_handler.go`):** per-user quota mutex + `ThumbSize`, transfer CSPRNG 32-byte server-side + regex validasi, uniform `404`, dan binding `claims.DeviceID` (`<= 128`).
- **Bukti (*terbukti live di VPS `1ac77e1` & HP fisik `RMX3506`*):** `go vet ./...`, `go build ./...`, 7 berkas uji regresi baru + suite `ratelimit`/`tenant`/`authz`/`ai`/`live`/`ws`/`playbilling`/`store`/`api`/`app` PASS 100%, `security-scan.sh` **`PASS=8 WARN=3 FAIL=0`** (`?key=` → `[PASS]`), probe HTTPS & uji HP fisik lulus 0 crash.
- **Tindak lanjut (`a26eab6`, dideploy live bersama `7833b8a`):** `requestLoggerMiddleware` memakai `ratelimit.GetClientIP(r)` (anti-spoof log akses HTTP terverifikasi live di VPS).

### Security Hardening Wave 1 (P0) — `CRIT-01` & `HIGH-01`..`HIGH-06` (23 Des 2026, di `main` `9e2674b`, **dideploy & terbukti live di VPS**)

- **W1-A JWT Fail-Closed (`shared/config/config.go`, `auth/jwt.go`, `auth/middleware.go`, `app/wire.go`):** startup menolak `JWT_SECRET` kosong, `< 32` byte, atau cocok SHA-256 placeholder lama (guard `testing.Testing()` khusus unit test); `ValidateToken` mem-pin `HS256`, `WithExpirationRequired()`, dan `WithIssuer("wuzz-chat")`; menambah `ExtractRequestToken` & `CheckClaimsRevocation`.
- **W1-B Shared Anti-SSRF & Web Push (`shared/netutil/ssrf.go`, `api/link_preview.go`, `push/push.go`, `api/notification_handler.go`, `app/router.go`):** memusatkan `ValidateIP` (termasuk CIDR IPv6 transisi/reserved), `SafeDialContext`, dan `NewSafeHTTPClient`; validasi allowlist `https://` Web Push, `SendNotificationWithContext` 10s anti-redirect, `io.LimitReader`, `MaxBytesReader(4 KB)`, dan rate limit `30/menit`.
- **W1-C/D/E/F (`ws/handler.go`, `api/{suspension,link_freeze}_middleware.go`, `api/{auth_google,auth}_handler.go`, `store/{session,token}_store.go`, `api/upload_security.go`):** cek revokasi JWT fail-closed di `/ws`, binding `claims.DeviceID`, anti-hijack `devices` lintas user, blokir `google_id_token` step-up akun ber-password + flag `REQUIRE_PASSWORD_FOR_GOOGLE_LINK` (Opsi 4A → siap 4B), `RowsAffected()` di `RevokeSession` (`404` + rate limit `30/menit`), hapus `userRevocationsCache`, dan allowlist upload + `CSP: default-src 'none'; sandbox` unconditional di `/uploads/`.
- **Bukti (*terbukti live di VPS `9e2674b` & HP fisik `RMX3506`*):** `go vet ./...`, `go build ./...`, 6 berkas uji regresi baru + suite `auth`/`netutil`/`push`/`ws`/`store`/`authz`/`app`/`api` PASS 100%, `security-scan.sh` **`PASS=7 WARN=4 FAIL=0`**, probe HTTPS produksi & uji HP fisik lulus 0 crash.

### Upload Hardening, Kuota Harian Dinamis, Blok `.apk` & Verifikasi Magic-Bytes R2 Feed — Backlog 1.4 (23 Des 2026, di `dev`, *tes saja*, belum dideploy)

- **Tabel & Store Dinamis (`store/sql.go`, `store/upload_settings.go`, `store/upload_tickets.go`)**: menambah tabel aditif `upload_settings` (baris tunggal `id = 1`, RAM cache TTL 30 dtk + instant invalidation; default `daily_quota_enabled=true`, `100` file / `250` MB per 24 jam, `exempt_admin=true`, `block_apk_uploads=true`, `0` = tanpa batas) dan kolom aditif `upload_tickets.file_size` + indeks `(user_id, created_at)` dengan `RecordSized`, `GetUserUsageSince`, dan `GetGlobalUsageSince`.
- **Kebijakan Upload & Blok `.apk` (`api/upload_security.go`, `api/media_handler.go`, `api/upload_settings_handler.go`, `app/wire.go`, `app/router.go`)**: blokir `.apk` dinamis (menutup celah `application/octet-stream`), penegakan kuota harian `429` (`daily_upload_files_exceeded`/`daily_upload_bytes_exceeded`) di `CreateSignedUploadURL` & `Upload`, endpoint `GET`/`PUT /api/admin/upload-settings` khusus `wuzz_admin` (rate-limit 60/mnt, 4 KB body cap), serta sinkronisasi 2 salinan `openapi.yaml` (identik).
- **Verifikasi Magic-Bytes R2 Pasca-Upload (`storage/r2_storage.go`, `api/feed_media_verifier.go`, `feed/entity.go`, `feed/service.go`, `api/feed_handler.go`)**: `ReadObjectHead` (presigned GET S3 `Range: bytes=0-511`, timeout 3 dtk/URL) memvalidasi magic bytes hingga 4 gambar paralel di `POST /api/feed`; berkas palsu/404 ditolak `400` + dilepas lewat `MediaReleaser`; gangguan jaringan R2 sementara mengembalikan `503`.
- **Bukti (*tes saja*, SQLite; belum dideploy VPS)**: `go vet ./...`, `go build ./...`, `internal/store`, `internal/feed`, `internal/storage`, `internal/app`, `TestOpenAPISpecCopiesInSync`, dan 5 berkas uji baru (`upload_settings_test.go`, `upload_settings_handler_test.go`, `media_upload_policy_test.go`, `r2_head_test.go`, `feed_media_verify_test.go`) PASS 100%; asersi usang `.svg` pada `upload_security_test.go` diperbarui. *(Catatan: `TestE2E_Tahap4_SSRFAndDNSRebindingProtection` butuh DNS internet di luar sandbox.)*

### Server-Driven Group Role Labels & Extensible `/api/config` (21 Des 2026, di `main` `ad382fa`, **dideploy & terbukti live di VPS**)

- **Store & Cache (`store/group_role_labels.go`, `store/sql.go`, `store/group_role_labels_test.go`)**: tabel aditif `group_role_labels` (dengan kolom JSON `metadata` siap ekstensi tema/ikon, seed idempoten `creator` = `"Creator"`, `admin` = `"Admin"`, `member` = `"Anggota"` tersembunyi), validasi ketat (regex `role_key`, sanitasi Unicode bidi-override, allowlist 7 varian WCAG AA, maks 30 role, proteksi hapus 3 role inti), dan RAM cache TTL 5 menit + *instant invalidation* dengan `config_version` SHA-256.
- **API & Wiring (`api/role_labels_handler.go`, `api/media_handler.go`, `app/wire.go`, `app/router.go`, kedua salinan `openapi.yaml`)**: mengekspos `config_version` & `group_role_labels` di `GET /api/config` (`Cache-Control: public, max-age=60`, 0 query DB pada cache hit) serta CRUD `GET|POST|PUT|DELETE /api/admin/group-role-labels[/{roleKey}]` khusus `wuzz_admin` (verifikasi live via `RolePolicy`, `MaxBytesReader` 8 KB, rate-limit 60/mnt).
- **Bukti (*terbukti live di VPS*):** `GET https://chat-api.wuzzhub.id/api/config` mengembalikan `200 OK` dengan `config_version` dan 3 seed `group_role_labels` aktif; seluruh unit/integration test & validasi YAML `openapi.yaml` (129 paths) PASS 100%.

### Pengayaan Metadata Pengirim Pesan Grup (`avatar_url`, `is_verified`, `sender_username`, `sender_role`) (20 Des 2026, di `dev`, belum dideploy)

- **History Queries (`store/store.go`, `store/sql.go`, `messaging/infra/sql_repository.go`)**: menambah 4 field JSON opsional aditif pada `StoredMessage` dan `LEFT JOIN users` / `conversations` / `conversation_members` (termasuk pewarisan role grup induk pada sub-grup `sub_`, kosong pada DM `direct`, 0 migrasi DB) pada subquery luar `GetRoomHistoryForUser`, `GetRoomHistorySince`, dan `GetRoomHistoryBefore` + helper `GetSenderEffectiveRole`.
- **Live WebSocket & Sinkronisasi Profil (`ws/message.go`, `ws/client.go`, `ws/handler.go`, `ws/hub.go`, `api/auth_handler.go`)**: mengisi snapshot profil pengirim saat WS handshake, menyegarkan instan via `Hub.UpdateClientProfile` saat `PUT /api/auth/profile`, dan menyematkan `avatar_url`/`is_verified`/`sender_username`/`sender_role` (dengan cache TTL 1 menit terbatas & invalidasi saat anggota/role berubah) pada broadcast live WS + `sendRoomHistory`. Kedua salinan `openapi.yaml` disinkronkan.
- **Bukti (*tes saja*, SQLite; belum dideploy VPS)**: `go vet ./...`, `go build ./...`, `TestSQLMessageStore_GroupSenderMetadataEnrichment`, `TestOpenAPISpecCopiesInSync`, serta paket `store`, `ws`, `messaging`, `group` PASS 100%.

### Keamanan & Stabilitas Calling WebRTC + Presence Real-Time — Batch B4 (20 Des 2026, di `dev`, belum dideploy)

- **B4.1 FCM & Cold-Start SDP (`push/fcm.go`, `ws/hub.go`, `ws/client.go`)**: mencegah `INVALID_ARGUMENT` payload-size menghapus token FCM valid; cap keras 3.500 byte di `buildFCMData`; Android `ttl: "60s"` pada `call_incoming`/`call_cancelled`; menyimpan `OfferSDP` >3.500B di `ActiveCallState` (TTL 60 dtk) untuk pemulihan saat WS `onJoin`.
- **B4.2–B4.4 Keamanan & Siklus Panggilan (`ws/client.go`, `ws/hub.go`, `connection/service.go`, `push/push.go`)**: tolak panggilan di `grp_*`/`sub_*` + rate limit 30/5 dtk; `PrivacyCallChecker` cek `StatusBlocked` dua arah untuk akun publik & privat secara *fail-closed* (1 query `FindConnection`); `Unregister` membatalkan panggilan `ringing` saat caller disconnect; `call_busy` menghapus `activeCalls`; cegah `call_answer` menghidupkan ulang panggilan yang dibatalkan; `NotifyIncomingCall`/`NotifyCallCancelled` pakai 1 query `GetConversationMemberIDs` + bersihkan `lastCallPushTime` usang + skip perangkat caller pada pembatalan.
- **B4.5 Presence Real-Time (`ws/message.go`, `ws/hub.go`, `store/user_store.go`, `api/chat_handler.go`, `openapi.yaml`)**: menambah `Hub.IsUserOnline` + field aditif `peer_online` di `GET /api/conversations` + event WS `presence` ke room DM aktif tenant sama (**0 query DB**).
- **Bukti (*tes saja*, SQLite; belum dideploy)**: `go vet ./...`, `go build ./...`, `internal/push/...`, `internal/connection/...`, `internal/ws/...`, `internal/api` (`OpenAPI|Chat|Connection`), dan validasi YAML `openapi.yaml` (127 paths) PASS 100%.

### Stabilitas Chat 1-on-1, Receipts, Ghost Socket & Push — Batch B3 (20 Des 2026, di `main`, **dideploy pengguna 20 Des 2026 (`ae188ee`)**)

- **B3.1–B3.4 Stabilitas Inti WS & DB (`store/sql.go`, `store/memory.go`, `ws/hub.go`, `ws/client.go`)**: membatasi `MarkUserMessagesAsDelivered` ke `conversation_members`; memperbaiki `isPeerOnline` (`peerC.ID != c.ID`); menutup *ghost socket* saat reconnect perangkat sama lewat cek identitas pointer di `Unregister` + `CloseSend()`/`BroadcastRoomUsers` di `Register`; menegakkan persist-first (`SaveWithResult`, timeout 5 dtk + `RowsAffected()`) sebelum broadcast/ACK/dedup-record.
- **B3.5–B3.7 Performa Hub, Push & Akurasi Query (`ws/hub.go`, `push/push.go`, `store/user_store.go`, `store/sql.go`, `messaging/service.go`, `api/chat_handler.go`)**: memindahkan `getRoomMembers` ke luar `h.mu.RLock()` + TTL 5 mnt / maks 5.000 entri; menambah `GetConversationMemberIDs` (hapus N+1 push), menghormati `onlineUserIDs`, masker body DM; receipt monotonik (tolak `read → delivered` & *self-receipt*); `sendRoomHistory` sebelum `MarkRoomMessagesAsRead`; jangan potong `reply_to.content` `e2ee:`; pisah rate limit `typing`; filter `deleted_for_users`/`is_deleted`/`server` di `GET /api/conversations` & `SearchMessages`; hardening `EditMessage`.
- **Bukti (*tes saja*, SQLite; belum dideploy)**: `go vet ./...`, `go build ./...`, `internal/ws/...`, `internal/push/...`, `internal/messaging/...`, `internal/store` (`B3|Message|Conversation|SQL|Memory`), dan `internal/api` (`Chat|Forward`) PASS 100%.

### Audit Keamanan Media & Cloudflare R2 — Batch B2 (20 Des 2026, di `main`, **dideploy pengguna 20 Des 2026 (`7b5c4f1`)**)

- **B2.1 Anti-Bypass Kuota 5 GB R2 (`api/media_handler.go`, `storage/r2_storage.go`)**: mewajibkan `file_size > 0` untuk seluruh signed upload + selalu menandatangani `content-length` pada SigV4; mengarahkan `.mp4`/`.mov`/`.m4v` (dan `.webm` non-audio) ke prefix `video/` walau MIME `application/octet-stream`.
- **B2.2 Anti-Penghapusan Media Terpakai (`store/media_release.go`, `storage/purge_worker.go`, `app/wire.go`)**: menambah `IsReferencedElsewhere` (1 query cek pesan aktif/forward lain, avatar user/grup, `feed_posts.media_urls`, & `OwnsURL`) sebelum hapus fisik di `PurgeOnce` & `MediaHandler`; `PurgeOnce` berjalan iteratif per batch dan fail-safe bila delete gagal tanpa queue.
- **B2.3 Anti-Path Traversal (`storage/local_storage.go`)**: validasi containment `filepath.Abs` + `filepath.Rel` di `LocalStorage.Delete`.
- **B2.4 Anti-Stored XSS Origin R2 (`api/upload_security.go`, `api/media_handler.go`)**: blokir `.svg`/`.svgz`/`.xml`/`.xsl`/`.xslt`/`.swf`/`.mht`/`.mhtml` + allowlist MIME `isAllowedUploadMIME` berbasis `mime.ParseMediaType`.
- **B2.5 Hardening Siklus Media (`api/media_handler.go`, `store/account_eraser.go`, `storage/supabase_storage.go`, `app/wire.go`)**: blokir *self-ACK* pengirim (`ignored_sender`), hapus nama file mentah dari log, filter `OwnsURL` + proteksi avatar grup & media Feed set-based di `SQLAccountEraser`, dan `json.Marshal` pada bulk delete `SupabaseStorage`.
- **Bukti (*tes saja*, SQLite; belum dideploy)**: `go vet ./...`, `go build ./...`, `internal/storage/...`, `internal/store` (`Media|Account|Erase`), `internal/api` (`Media`), dan `internal/app/...` PASS 100%.

### Audit Keamanan & Privasi Kritis Backend — Batch B1 (20 Des 2026, di `main`, **dideploy pengguna 20 Des 2026 (`a6d6567`)**)

- **B1.1 Anti-Exfiltrasi AI Memory (`group/service.go`, `api/group_handler.go`, `store/sql_group_store.go`, `store/memory_store.go`, `group/infra/forum_context_source.go`)**: menolak `dm_*`, grup induk tanpa `parent_id`, room `is_e2ee`, dan subgrup milik grup/tenant lain secara *fail-closed* di 4 lapis; menyaring konten `e2ee:`; meneruskan `r.Context()` dan memetakan `ErrGroupNotFound` ke HTTP `404`.
- **B1.2 Anti-IDOR Messaging & Eliminasi Double-Save (`messaging/service.go`, `api/chat_handler.go`, `ws/message.go`, `ws/hub.go`, `ws/client.go`, `store/sql.go`, `store/memory.go`)**: cek keanggotaan pengirim di room sumber pada `ForwardMessage` + flag internal `SkipPersist` agar `BroadcastRoom` tidak double-save ke DB (hemat 1 RTT Supabase/target); `ToggleReaction` terikat `room_id` dalam transaksi `FOR UPDATE`; `DeleteMessage` wajib anggota room untuk *for-me*/*for-everyone* + pemetaan `ErrNotFound`/`ErrForbidden` eksplisit di `ChatHandler`.
- **B1.3 DM `is_e2ee = TRUE` & Moderasi Defense-in-Depth (`store/user_store.go`, `store/sql.go`, `store/moderation_store.go`)**: DM baru selalu diisi `is_e2ee = TRUE` + backfill idempoten di `autoMigrate`; moderasi menolak baca/hapus pesan DM (`is_e2ee || direct || dm_ || e2ee:`).
- **B1.4 Validasi P-256 JWK, Atomic Key Update & Transfer Hardening (`api/auth_handler.go`, `store/user_store.go`, `store/transfer_store.go`, `api/transfer_handler.go`, `app/router.go`)**: validasi *on-curve* P-256 (`d == ""`, `ecdh.P256().NewPublicKey`) + `MaxBytesReader`; transaksi `FOR UPDATE` + bump `key_version` pada update/reset public key; `ConsumeTransferSession` cek pemilik akun sebelum `is_used`/`expires_at` dan langsung mengosongkan `encrypted_bundle = ''`; rate limit endpoint `public-key` & `transfer/{create,consume}`.
- **Bukti (*tes saja*, SQLite; belum dideploy)**: `go vet ./...`, `go build ./...`, `internal/group/...`, `internal/messaging/...`, `internal/ai/...`, `internal/memory/...`, `internal/ws`, serta seluruh tes regresi B1 (`b1_security_test.go`, `forum_context_source_test.go`, `auth_e2ee_test.go`, `chat_handler_forward_test.go`, `auth_google_handler_test.go`, `multi_device_*`, `transfer_handler_test.go`, `moderation*`) PASS 100%.

### Audit & Hardening Anti-Fraud Mekanisme Star, Play Billing & Live Monetization (20 Des 2026, di `dev`, belum dideploy)

- **Jaring Pengaman Pembelian Uji Google Play (`config/config.go`, `playbilling/service.go`, `api/stars_handler.go`, `app/wire.go`, `.env.example`)**: menambah env `PLAY_TEST_PURCHASE_ALLOWLIST` (CSV username/userID, case-insensitive; bawaan kosong = *fail-closed*) sehingga pembelian `IsTest=true` ditolak `403 test_purchase_disabled` kecuali akun tercantum di allowlist.
- **Anti-Race Condition `VoidPlayPurchaseDetailed` & `star_debts` (`store/stars_play.go`, `store/stars_escrow.go`)**: menambah `lockWalletForUpdate` + urutan kunci deterministik `FOR UPDATE` di Postgres (`play_purchases` → `star_escrows` → `star_wallets` → `star_debts` → `creator_earnings`) serta menyatukan pelunasan utang lewat `repayDebtWithActorTx` (`SELECT ... FOR UPDATE` + `UPDATE ... WHERE amount >= ?`).
- **Kursor Voided Sweep (`playbilling/service.go`)**: menambah `SweepResult.Truncated`; kursor `play_voided_cursor_ms` tidak dimajukan bila putaran mencapai batas `maxVoidedPages` dengan `nextPageToken != ""`.
- **Anti-TOCTOU Utang & Optimasi Round-Trip (`store/stars_play.go`, `store/stars.go`, `store/stars_escrow.go`, `store/live_monetization.go`)**: menyatukan pemotongan saldo + cek `star_debts == 0` lewat `applySpendNoDebtTx` di dalam transaksi setelah lock `star_wallets` pada seluruh 5 jalur belanja Star (`purchaseInstantGroup`, `holdEscrowForGroup`, `PurchaseTicket`, `SendGift`, `PurchasePausedSlot`) — menghapus query `star_debts` ganda (hemat ~171 ms RTT Supabase Seoul per transaksi).
- **Anti-Fraud Live Monetization & Disputed Earnings (`store/live_store.go`, `store/live_monetization.go`, `live/monetization_service.go`, `api/live_handler.go`, `store/stars_play.go`, `store/stars.go`)**: melarang self-gifting oleh `CreatorID`/`HostUserID` (`403 self_gift_forbidden`), mencabut baris `live_session_tickets` saat pembelian Play terkait di-void (`RevokedLiveTickets`), serta mengecualikan baris `disputed` dari `AmountMinor` di `StarsReceived`.
- **Tutup IDOR, Batas Input & Isolasi Tenant (`store/stars.go`, `store/live_monetization.go`, `store/live_store.go`, `playbilling/service.go`, `api/stars_handler.go`)**: membatasi `GET /api/groups/{id}/paid` khusus `creator`/`admin` grup dalam 1 query `LEFT JOIN` (`RequireGroupPaidViewer`), membatasi `Idempotency-Key` `1..100` karakter di semua jalur Star/Live, batas atas `LiveGift.PriceStars ≤ 100.000` & `Play LineItem.Quantity ≤ 100`, serta menegakkan `RequireStarsTenant` di gerbang atas `HandleAdmin` & `/api/me/stars/packages`.
- **Bukti (*tes saja*, SQLite; belum diuji di Postgres `PG_TEST_ADMIN_DSN` & belum dideploy)**: `go vet ./...` PASS, `go build ./...` PASS, seluruh paket `go test -count=1 ./...` PASS (100% paket lulus termasuk `store`, `playbilling`, `live`, `app`, `worker`, `ws`, `shared/config`, serta 17/17 tes `TestStars|TestLive|TestOpenAPI|TestCreatorApplication` di `internal/api`; satu tes unrelated `TestE2E_Tahap4_SSRFAndDNSRebindingProtection` butuh DNS eksternal di luar sandbox).

### Grup Berbayar Terbuka (Publik & Privat), Permission Grup, Star Escrow & Anti-Fraud 4-Lapis (12–13 Des 2026, di `dev`, belum dideploy)

- **Skema & Migrasi Aditif (`internal/store/sql.go`)**: tabel baru `group_permissions` & `star_escrows` (+ 6 indeks); `ALTER TABLE` idempoten (Postgres & SQLite) untuk `conversation_members.admin_permissions`, `star_ledger.{kind VARCHAR(24), item_type, item_id}`, `creator_earnings.{item_type, item_id, dispute_reason}` (+ 2 indeks), `paid_group_creators.{kyc_verified, custom_price_max, custom_platform_pct}`, indeks `paid_groups`, dan `backfillStarCommerceOnce()`.
- **Permission Grup (`store/group_permissions.go`, `api/group_permissions_handler.go`)**: `require_approval`, `member_permissions`, `default_admin_permissions`, override per admin; endpoint `GET|PATCH /api/groups/{id}/permissions` & `PATCH /api/groups/{id}/members/{uid}/permissions`. Menutup celah bypass `JoinPublicGroup` untuk grup berbayar (402 `payment_required`) dan grup `require_approval` (`ErrApprovalRequired`).
- **Kreator Terbuka & Grup Publik Berbayar (`store/stars.go`, `store/sql_group_store.go`, `group/service.go`)**: 6 pengaturan baru di `star_settings` (`open_creators_enabled=false`, `public_paid_groups_enabled=false`, `non_kyc_price_max=100`, `creator_min_account_age_days=7`, `escrow_expiry_days=7`, `auto_kick_on_void=true`); `CheckCreatorEligibility` (anti-blocked, Google-linked via `user_credentials.type='oauth' AND identifier LIKE 'google:%'`, umur akun, cap non-KYC vs KYC, override per kreator); batch query `ActivePaidPrices` (0 N+1); `POST /api/groups/{id}/purchase`, `POST|DELETE /api/groups/{id}/join-request`, 4 mode tautan undangan (`direct`, `approval`, `paid`, `paid_approval`).
- **Star Escrow & Worker (`store/stars_escrow.go`, `worker/escrow_expiry_worker.go`, `store/account_eraser.go`)**: `hold`/`capture`/`release`/`cancel`/`expire` dengan urutan lock deterministik (`star_wallets` → `star_escrows` → `conversation_join_requests`), `repayDebtTx` di setiap refund, `ExpireEscrowsBatch` (`FOR UPDATE SKIP LOCKED` di Postgres, worker 15 menit batch 20), auto-refund escrow saat akun kreator/pembeli dihapus atau kreator diblokir darurat.
- **Anti-Fraud 4-Lapis (`store/stars_play.go`, `playbilling/service.go`)**: `VoidPlayPurchaseDetailed` (auto-cancel escrow LIFO → debt-first refund → auto-dispute `creator_earnings` LIFO → `auto_kick_on_void` + hook WS/system message) serta endpoint moderasi admin `/api/admin/stars/{creators/block,creators/kyc,creators/overrides,disputes,disputes/{id}/resolve}`. Rate limit di `app/router.go` (10/jam purchase & join-request, 20/jam edit harga berbayar).
- **OpenAPI**: `backend/internal/api/openapi.yaml` & `docs/openapi.yaml` disinkronkan untuk seluruh endpoint dan skema baru.
- **Bukti (*tes saja*)**:
  - **PostgreSQL 16 nyata (`postgres:16-alpine` via `PG_TEST_ADMIN_DSN`)**: `go test -v ./internal/store -run "TestGroupPermissions|TestOpenCreators|TestPublicPaidGroup|TestAntiFraud|TestEscrow|TestStar|TestInvite"` → **PASS (22/22 tes lulus)** termasuk migrasi, konkurensi double-hold & cancel-vs-approve, `SQLAccountEraser`, dan anti-fraud 4 lapis.
  - **SQLite & HTTP**: `go test ./internal/store ./internal/group ./internal/playbilling ./internal/worker ./internal/app` & `go test ./internal/api -run "TestStars|TestGroup|TestOpenAPI"` → **PASS**.

### Celah akses receipt dan ACK media (21 Nov 2026, di `main`, **dideploy pengguna 21 Nov 2026 ±02.42 WIB (`c5b0f23`)**)

- **Receipt tidak dibatasi room:** REST `POST /api/messages/receipt`, WebSocket `receipt`, dan callback pengiriman push memeriksa keanggotaan untuk `room_id`, tetapi `UpdateMessageStatus` mengubah pesan berdasarkan ID saja; anggota room A bisa mengubah status (dibaca/terkirim) pesan di room lain bila tahu ID-nya (UUID, jadi sulit ditebak). Kini signature `UpdateMessageStatus(msgID, roomID, status)` di `store.MessageStore`, `messaging.MessageRepository`, `ws` hub; SQL menambah `AND room_id = ?`, store memori hanya mencari di room itu; `roomID` kosong = tidak mengubah apa pun.
- **ACK media gagal-terbuka:** bila `IsUserInConversation` galat, `POST /api/media/ack` tetap memproses ACK (dan bisa menghapus berkas media DM). Kini menjawab 503 tanpa mengubah apa pun.
- **Tes:** `store/message_status_scope_test.go` (SQL dan memori: room lain dan room kosong tidak mengubah status), `TestMediaHandler_AcknowledgeDownload_FailsClosedOnMembershipError` (terbukti gagal pada kode lama: 200 + `media_status: downloaded`; lolos pada kode baru); `go test ./...` lolos (SQLite).
- **Cek setelah deploy (AI lewat `ssh wuzz-vps`):** startup bersih (Star, R2, Google, worker aktif), `/health`, `/api/docs`, `/api/openapi.yaml`, `/api/config` 200; `/api/openapi.yaml` produksi kini YAML valid (PyYAML, 103 path); `receipt` dan `media/ack` tanpa token 401. Belum ada lalu lintas receipt/ACK nyata saat dicek.
- **Tidak dikerjakan (keputusan):** melebur cek keanggotaan ke query untuk menghemat satu putaran DB; alasan di `docs/SECURITY_AND_PERFORMANCE.md`.

### Audit OpenAPI tahap 1: dua salinan disatukan, YAML diperbaiki, cakupan dipetakan (21 Nov 2026, di `main`, **dideploy pengguna 21 Nov 2026 ±02.42 WIB (`c5b0f23`)**)

- **Temuan utama:** kedua `openapi.yaml` **tidak valid YAML sejak `295068ba` (15 Nov 2026)**: `description` POST `/api/me/stars/creator-application` berisi `": "` tanpa kutip. Akibatnya `/api/openapi.yaml` produksi tidak bisa diurai dan halaman `/api/docs` kemungkinan gagal menampilkan spek (belum dilihat di produksi). Diperbaiki dengan mengutip string itu.
- **Penyatuan:** salinan tertanam (`backend/internal/api/openapi.yaml`, dilayani) lebih baru untuk forum/entitlement (403 `forum_limit_reached`, `GET /api/me/entitlement`, `memory` pada expire, `CreateSubgroupRequest` yang benar); `docs/openapi.yaml` lebih baru untuk `GET /api/messages` (`message_id` konteks sumber forum, 404). Keduanya digabung; kini **identik byte demi byte**, dijaga `TestOpenAPISpecCopiesInSync` (`internal/api/openapi_test.go`). Ubah salinan tertanam lalu `cp backend/internal/api/openapi.yaml docs/openapi.yaml`.
- **Cakupan (dari `internal/app/router.go` dan dispatcher prefiks):** spek memuat 85 path / 100 operasi. **Belum ada di spek (±45-50 operasi):** Feed (`/api/feed`, `/api/feed/{id}`, `comments`, `like`); Koneksi/teman/blokir (`/api/connections/...`); Laporan pengguna (`/api/reports`, `PATCH /api/reports/{id}`); moderasi admin (`/api/admin/reports[/{id}[/action]]`, `/api/admin/users[/{id}[/suspend|unsuspend|revoke-sessions]]`, `DELETE /api/admin/users/{id}`, `/api/admin/staff[/lookup|/{id}/grant|revoke]`, `/api/admin/entitlements`, `/api/admin/notify/test`); login Google (`/api/auth/google`, `google/register`, `google/link`, `/api/auth/me/google`); `/api/auth/me` selain GET (hapus akun), `/api/auth/credentials`; `/api/media/signed-upload-url`; `/api/calls/ice-servers`; `/api/forums/mine`; `/api/messages/edit` dan `/api/messages/delete`; `/api/users/public-key[/reset]`; `/api/chat/messages`. `/ws` dan `/uploads/` sengaja di luar spek REST. Endpoint `/api/groups/{id}/...` sesuai spek (dicocokkan dengan dispatcher `group_handler.go`).
- **Belum:** mencocokkan skema request/response 100 operasi yang sudah ada dengan handler (B8 sesungguhnya); menulis spek untuk operasi yang belum ada; validasi YAML otomatis di tes (butuh dependensi YAML Go, belum ditambahkan).
- **Tes:** `go test ./internal/api/ -run OpenAPI` lolos; tes sinkron terbukti gagal saat salinan dibuat berbeda. Validasi YAML: PyYAML `safe_load` lolos (85 path, 100 operasi).
- **Tahap 2, domain autentikasi (21 Nov 2026, dicocokkan dengan `auth_handler.go`, `auth_google_handler.go`, `credential_handler.go`, `router.go`):** skema `ProblemDetails` (RFC 7807) yang dirujuk 17 kali **tidak pernah dipakai handler mana pun**; diganti `ErrorResponse` (`{"error", "code"?, "message"?}`; catatan: sebagian handler lama mengirim JSON ini dengan `Content-Type: text/plain` lewat `http.Error`). `User` disamakan dengan `store.User` (`status` → `status_message`, tambah `bio`, `role`, `system_role`, `metadata`, `is_verified`, `is_private_account`, `external_user_id`, `active_device_id`). `AuthTokenResponse` tidak punya `expires_in` (dihapus) dan kini memuat `has_password`, `google_linked`, `google_email`, `google_link_required_by`, `google_link_frozen`. `GET /api/auth/me` memakai `MeResponse` (field User sejajar + `account_suspended`). `LoginRequest`/`RegisterRequest`: `device_name`, `public_key`, `key_version` tidak dibaca kode (dihapus); tambah `platform`, `confirm_override`, `kick_device_id` (skema `DeviceFields`), respons 403 suspend dan 409 `DeviceLimitConflict`. Profil: `status` → `status_message` + `bio`, `role`, `metadata`, `is_private_account`. Kunci publik: `key_version` di body PUT tidak dibaca (diganti `device_id`); reset butuh `password` atau `google_id_token`. Logout menerima `device_id` opsional. **Ditambahkan:** `DELETE /api/auth/me` (hapus akun), `/api/auth/me/google` (POST/PUT/DELETE), `/api/auth/google`, `/google/register`, `/google/link`, `GET /api/auth/credentials`, alias `/api/users/public-key[/reset]` (path `$ref`). Spek kini 92 path; semua `$ref` terselesaikan.
- **Tahap 2, domain pesan & percakapan (21 Nov 2026, dicocokkan dengan `chat_handler.go` dan `router.go`):** skema `Message` dan `Conversation` di spek **fiktif** (field seperti `sender_id`, `created_at`, `participants`, `is_group` tidak ada); ditulis ulang dari `store.StoredMessage` (`from_id`, `timestamp`, `reactions`/`mentions`/`deleted_for_users` berupa string JSON) dan `store.ConversationItem` (`title`, `peer_*`, `is_pinned`, `unread_count`). Ditambah `PinnedMessage`, `UserSummary`. Hampir semua operasi diperbaiki: edit memakai `new_content` (alias `content`) dan membalas `{success, message_id, new_content, is_edited, edited_at}`, bukan `Message`; hapus memakai `delete_for_everyone`/`type` dan `POST /api/messages` adalah alias hapus; forward memakai `target_room_ids` (1-5) + `plaintext_content` dan membalas `{messages[]}`; pin/unpin memakai `conversation_id` (alias `room_id`) + `duration_hours`; pinned/search membalas objek `{success, pinned|messages, count}`, bukan array; receipt satu `message_id` (bukan `message_ids[]`); `POST /api/conversations` memakai `target_user_id` dan membalas `{room_id}`; clear/pin/unpin percakapan memakai `conversation_id`/`id`; `DELETE /api/conversations`; `/api/users/profile` memakai `id`/`username` (bukan `user_id`); `GET /api/auth/public-key` memakai `id`/`username` dan tidak mengembalikan `key_version`. **Ditambahkan:** `/api/messages/edit`, `/api/messages/delete`. `/api/chat/messages` ternyata bukan rute (hanya di tes), dicoret dari daftar celah. Spek kini 94 path.
- **Tahap 2, domain media (21 Nov 2026, `media_handler.go`):** `MediaUploadResponse` fiktif (`id`, `filename`, `hash_sha256`) diganti `url`, `file_name`, `file_size`, `media_type`, `mime_type`; upload tidak menerima `room_id`, menerima `?purpose=feed|video`, menjawab 410 di driver R2 (wajib unggah langsung). `POST /api/media/ack` memakai `message_id` (bukan `media_id`) dan membalas `{status: acknowledged, media_status}`. `GET /api/config` membalas bendera dan batas media (bukan `max_upload_size`/`allowed_types`) dan tidak butuh token. **Ditambahkan:** `POST /api/media/signed-upload-url` (tiket unggah langsung + tiket thumbnail video). `GET /api/auth/public-key` ditandai publik (`security: []`). Spek kini 95 path.
- **Tahap 2, domain koneksi (21 Nov 2026, `connection_handler.go`, `connection/entity.go`):** sebelumnya tidak ada sama sekali. **Ditambahkan:** `POST /api/connections/request` (201 `UserConnection`), `POST /respond` (`accept|decline`), `GET /friends` (kursor), `GET /pending?direction=`, `GET /status/{userId}` (`can_message`, `can_call`, blokir dua arah), `POST /block` dan `DELETE /block/{userId}` (30/jam), `DELETE /api/connections/{userId}` (unfriend); skema `UserConnection`, `FriendItem`, `PendingRequestItem`; tag `Connections`. `/api/connections` tanpa sub-path menjawab 404 (bukan endpoint). Spek kini 103 path.
- **Urutan audit yang tersisa:** grup (skema 25 operasi yang sudah ada), Star, undangan, tautan pendek, notifikasi, Feed, laporan, moderasi admin, `/api/calls/ice-servers`, `/api/forums/mine`, game, AI Memory, B2B `v1`, transfer akun.
- **Pelajaran:** saat menulis spek, AI sendiri sempat membuat `description` berisi `": "` tanpa kutip (jenis bug yang sama dengan `295068ba`); tertangkap karena validasi PyYAML dijalankan sebelum commit. Tes Go hanya memeriksa kedua salinan sama, **belum** memeriksa YAML valid (butuh dependensi YAML Go).
- **Temuan kode, DIPERBAIKI 21 Nov 2026 (**dideploy pengguna 21 Nov 2026 ±02.42 WIB (`c5b0f23`)**):** 27 galat di `chat_handler.go` disusun dengan penggabungan string (`` `{"error":"`+err.Error()+`"}` ``), sehingga pesan galat bertanda kutip atau garis miring terbalik menghasilkan JSON tidak valid. Kini lewat `writeChatError` (`json.Encoder`, `Content-Type: application/json`; dulu `text/plain` dari `http.Error`). Status HTTP dan teks pesan tidak berubah; klien mobile membaca body sebagai teks lalu `JSON.parse`, jadi tidak terdampak. Tes: `TestWriteChatError_EscapesMessage`; `go test ./...` lolos (SQLite). Pola ini tidak ditemukan di berkas handler lain.

### Daftar menjadi Creator dan daftar pembelian admin, persiapan membuka Star untuk umum (15 Nov 2026, di `dev`, belum dideploy)

- **Tujuan:** keputusan pengguna 15 Nov 2026 membuka pembelian Star untuk semua pengguna; grup berbayar tetap khusus mitra kreator, tetapi pengguna bisa mendaftar dan admin perlu tahu siapa yang mendaftar. Aturan: `docs/domains/STARS_WALLET.md` 6a.
- **Perubahan:** tabel `creator_applications` (indeks unik parsial satu `pending` per pengguna); `store/creator_applications.go` (status, ajukan dengan jeda 7 hari setelah ditolak, daftar, putuskan; setujui = `setCreatorTx` dalam transaksi yang sama); `SetCreator` dipecah menjadi `setCreatorTx`, dan memberi hak manual menutup permohonan `pending` sebagai disetujui; `GET|POST /api/me/stars/creator-application` (butuh `PAID_GROUPS_ENABLED`, POST 5/jam per pengguna); admin `GET /api/admin/stars/creator-applications`, `POST …/{id}/decide`, `GET /api/admin/stars/purchases` (semua pengguna, ringkasan, tanpa token mentah); `notify.KindCreatorApplication` (tanpa data pengguna, tautan `/admin/stars`, tidak ikut kuota laporan biasa); `StarsHandler.SetNotifier` di `app/wire.go`; `creator_applications` dihapus saat akun dihapus (`account_eraser.go`).
- **Tes:** `store/creator_applications_test.go` (siklus hidup lengkap termasuk jeda, putuskan dua kali, dicabut lalu ajukan lagi; hak manual menutup pending; daftar pembelian admin dengan filter uji/voided dan ringkasan), `api/creator_application_handler_test.go` (404 saat grup berbayar mati, kode status 201/400/409/429 + `Retry-After`, notifikasi, admin 403/404/409), `notify/notify_test.go` (tautan dan tanpa throttling).
- **Bukti:** `go test ./...` lolos (SQLite); `./internal/store ./internal/api` lolos di Postgres 16 sementara. **Dideploy pengguna 15 Nov 2026** (`295068ba`, log startup bersih). **Terbukti 15 Nov 2026:** alur nyata dari HP (GET/POST `creator-application` 200/201, admin `decide` 200, status berubah di aplikasi; rincian `progress/MOBILE.md`). Tabel `creator_applications` terbukti ada secara tidak langsung (POST 201); query langsung ke DB tidak dilakukan. **Belum dilihat AI:** pesan Telegram (tidak ada galat `[Notify]` di log).

### Pembelian Star lewat Google Play, Wuzz Chat V2 Tahap 2b (14 Nov 2026, di `main`, DIDEPLOY 14 Nov 2026, *terbukti* 15 Nov 2026, sakelar mati)

- **Uji nyata 14-15 Nov 2026 (*terbukti*):** dengan sakelar dinyalakan sementara: log `⭐ Star aktif (… pembelian Play: true)`; `POST /api/me/stars/purchases 200` untuk pembelian disetujui dan tertunda-lalu-disetujui; konsumsi berhasil (paket sama bisa dibeli ulang); sapuan per jam `⭐ [PlayBilling] sapuan: 0 dikonsumsi, 1 dibalik (voided)` membalik 500 Star; pembayaran akses grup setelah beli Star `POST /api/invites/{token}/purchase 200`. Rincian `docs/plans/backlog/STARS_PLAY_BILLING.md` 12d. Sakelar dimatikan lagi 15 Nov 2026.
- **Jebakan:** `STARS_PLAY_BILLING` harus ada sebagai baris di `.env` VPS; tanpa baris itu `/packages` 404 walau `STARS_ENABLED=true`.

- **Tujuan:** menjual Star lewat Play Billing (desain disetujui pengguna 14 Nov 2026: `docs/plans/backlog/STARS_PLAY_BILLING.md`; aturan: `docs/domains/STARS_WALLET.md` aturan 14-15). Dikerjakan paralel dengan Tahap 0; rilis menunggu gerbang `STARS_STAGE0.md`.
- **Perubahan:** paket baru `internal/playbilling` (token service account jwt-bearer dengan cache; klien Play Developer API: `productsv2` get, `products.consume`, `voidedpurchases.list`; layanan verifikasi + kredit + sapuan); tabel `play_purchases` (PK hash token) dan `star_debts`; `store/stars_play.go` (kredit idempoten per token, tolak token akun lain, pelunasan utang `debt_repay`, pembalikan `reversal` sampai saldo 0 + utang, cursor voided di `star_settings`); `PurchaseAccess` menolak 402 `stars_debt` saat berutang; dompet memuat `debt`; endpoint `GET /api/me/stars/packages`, `POST /api/me/stars/purchases` (30/jam per pengguna), admin `play_purchases` dan `/debtors`; `worker/play_billing_worker.go` (per jam); sakelar `STARS_PLAY_BILLING`, `PLAY_PACKAGE_NAME`, `PLAY_SERVICE_ACCOUNT_FILE`.
- **Celah yang ditemukan tes dan ditutup:** token yang sudah dikreditkan bila dikirim ulang dengan `product_id` lain dijawab "credited" (tanpa Star tambahan); kini 400 `product_mismatch`.
- **Tes:** `store/stars_play_test.go` (pemetaan produk; kredit idempoten dan kepemilikan; void dengan saldo cukup, dengan utang, blokir belanja, pelunasan penuh dan sebagian; cursor; 8 kredit bersamaan token sama = tepat 1), `playbilling/client_test.go` (pertukaran dan cache token, parsing `productsv2`, 404/500, consume, voided + halaman), `playbilling/service_test.go` (alur kredit, pending lalu purchased, akun/produk tidak cocok, dibatalkan, konsumsi gagal lalu disapu, voided sekali, cursor), `api/stars_play_handler_test.go` (404 saat mati, kode status, token tidak bocor ke admin).
- **Bukti:** *tes saja*. `go test ./...` lolos (SQLite); `./internal/store ./internal/api ./internal/playbilling` lolos di Postgres 16 sementara.
- **Tambahan 14 Nov 2026:** `PLAY_SERVICE_ACCOUNT_JSON` (JSON satu baris, seperti `FCM_CREDENTIALS`) karena kontainer produksi tidak me-mount berkas; tes `TestParseServiceAccountJSON`.
- **Belum:** deploy (aman: sakelar mati, migrasi hanya menambah tabel), web admin, mobile, persiapan Play Console/Google Cloud, uji nyata dengan penguji lisensi (termasuk nama parameter halaman voided).

### Star & grup privat berbayar, Wuzz Chat V2 Tahap 2a (14 Nov 2026, di `dev`, belum dideploy, sakelar mati)

- **Tujuan:** pondasi Star tanpa Play Billing (keputusan pengguna 14 Nov 2026; Tahap 0 belum, angka sementara). Desain: `docs/plans/backlog/STARS_PAID_GROUPS.md`; aturan: `docs/domains/STARS_WALLET.md`.
- **Perubahan:** tabel `star_settings`, `star_wallets` (`CHECK balance >= 0`), `star_ledger` (append-only, `idempotency_key` unik), `creator_earnings` (uang + snapshot tarif), `paid_group_creators`, `paid_groups`, `paid_group_access` (`store/sql.go`); `store.StarStore` (`store/stars.go`): pengaturan, dompet, kredit uji, refund, mitra kreator, grup berbayar, bayar akses; integrasi tautan undangan mode `paid` (`InviteLinkStore.SetStarStore`; pratinjau harga + saldo; `join` approval 402); `GroupService.SetPaidGroupChecker` (grup berbayar tidak bisa publik); `api/stars_handler.go` + rute di `group_handler.go`, `group_invite_handler.go`, `app/router.go`; sakelar `STARS_ENABLED`, `PAID_GROUPS_ENABLED`, `STARS_TEST_GRANTS` (`config.go`, `.env.example`); penghapus akun menghapus `paid_groups` grup yang dihapus dan **mempertahankan** catatan keuangan (K1).
- **Celah yang ditemukan dan ditutup sebelum commit:** dua pembayaran bersamaan ke grup yang sama dengan kunci idempoten berbeda bisa memotong saldo dua kali. Kini keanggotaan disisipkan lebih dulu sebagai kunci; terbukti di Postgres (8 permintaan bersamaan = sekali potong, diulang 10x).
- **Tes:** `store/stars_test.go` (pengaturan + rumus bagian kreator 100 Star = Rp6.800 dari Rp10.000; kredit uji idempoten; aturan K2/K3, mitra dicabut, reset tautan; bayar: saldo kurang, harga berubah, tanpa kunci, idempoten, sudah anggota, masa tahan pending → tersedia, refund sekali, keanggotaan tetap, dikeluarkan = bayar lagi; pembayaran bersamaan + invarian `balance = SUM(ledger)`), `api/stars_handler_test.go` (sakelar mati = 404, admin saja, alur HTTP lengkap, kredit uji ikut sakelar, PATCH publik 409).
- **Bukti:** *tes saja*. `go vet ./...` dan `go test ./...` lolos di SQLite dan Postgres 16 sementara. Di SQLite sebagian transaksi bersamaan ditolak `SQLITE_BUSY` (keterbatasan lama: `busy_timeout` hanya terpasang di satu koneksi pool); tes menerima itu di SQLite dan menuntut hasil tepat di Postgres.
- **Belum:** deploy (aman: semua sakelar mati, migrasi hanya menambah tabel), `/admin` web, mobile, Play Billing (2b), uji di produksi. **Jangan menyalakan sakelar untuk pengguna** sebelum Tahap 0 dan deklarasi Play.

### Teks notifikasi push sistem lewat FCM (14 Nov 2026, di `dev`, belum dideploy)

- **Masalah (terbukti di HP saat uji undangan):** notifikasi permohonan bergabung (grup dan forum) dan status permohonan tampil "Pesan baru diterima", karena FCM data-only tidak membawa teks.
- **Perubahan:** `push.buildFCMData` (dipisah dari `FCMv1PushProvider.Send`) menambah `notif_text` = Body hanya untuk push tanpa kunci `encrypted_content`; push pesan chat tidak terpengaruh. Pasangan mobile: `notificationBackgroundTask.ts` membaca `notif_text`.
- **Tes:** `push/fcm_test.go` `TestBuildFCMData_NotifTextOnlyForSystemPush` (sistem dapat teks; chat, juga media dengan `encrypted_content` kosong, tidak; tidak ada kunci `title`/`body`). *tes saja*.
- **Perlu deploy backend** (tugas pengguna) dan build APK. Aman untuk APK lama (kunci baru diabaikan; tetap "Pesan baru diterima").

### Tautan undangan grup privat, Wuzz Chat V2 Tahap 1 (14 Nov 2026, di `main`, DIDEPLOY 14 Nov 2026)

- **Tujuan:** non-anggota bisa masuk grup utama privat lewat tautan undangan yang bisa dicabut, dengan persetujuan admin. Desain dan keputusan D1-D5 (disetujui pengguna 14 Nov 2026): `docs/plans/backlog/PRIVATE_GROUP_INVITES.md`. Aturan: `docs/domains/GROUP_FORUM.md` aturan 9. Tanpa uang (Star/Play Billing = Tahap 2, belum).
- **Perubahan:** tabel `group_invite_links` (indeks unik token dan satu-aktif-per-grup parsial) dan kolom `conversation_join_requests.invite_link_id` (auto-migrasi Postgres dan SQLite, `store/sql.go`); `store.InviteLinkStore`; `group.InviteService` (notifikasi WS/push ke admin dan pemohon); `GroupService.SetInviteRevoker` (grup dijadikan publik mencabut tautan); `api/group_invite_handler.go` (`/api/groups/{grp_id}/invite-link`, `/api/invites/{token}[/join|/request]`, `join-requests` dan `action` untuk `grp_`); laju per pengguna di `app/router.go` (ajukan 10/jam, baca 60/jam); perakitan di `app/wire.go`. Penghapus akun ikut menghapus tautan grup yang dihapus (`account_eraser.go`).
- **Perbaikan K3:** `POST /api/links` untuk grup utama privat kini hanya creator/admin (403 `admin_only`); sebelumnya aturan ini hanya di UI.
- **Bug lama ditemukan dan diperbaiki:** pola validasi kode pendek (`IsShortCode`, juga `mobile/src/api/links.ts` dan `frontend/app/OpenInAppLanding.tsx`) menolak huruf `i` padahal alfabet pembuat kode memuatnya, jadi ±13% kode pendek tidak pernah bisa dibuka (backend 404). Ini akar `TestShortLinkHandler_CreateAndResolve` yang flaky (kini lolos 40/40). Tes regresi: `store/short_code_alphabet_test.go`.
- **Tes lama diperbaiki:** `store/forum_extend_test.go` memakai placeholder `?` mentah sehingga 4 tes gagal di Postgres (bukan bug produksi); kini lewat `rebindPG`.
- **Berkas tes:** `store/invite_links_test.go` (admin saja, satu aktif + konkurensi, reset, grup publik, alur ajukan/setujui/tolak, jeda 24 jam, batal, batas 500, beda tenant, dikeluarkan lalu mengajukan lagi), `api/group_invite_handler_test.go` (HTTP end-to-end + notifikasi + K3), `store/short_code_alphabet_test.go`.
- **Bukti:** *tes saja*. `go vet ./...` dan `go test ./...` lolos penuh di SQLite dan di Postgres 16 sementara (`PG_TEST_ADMIN_DSN`). `npx tsc --noEmit` (mobile) dan `npm run build` (frontend) lolos untuk perubahan regex. **Dideploy** pengguna 14 Nov 2026; terlihat dari luar: `GET /api/invites/{token}` dan `/api/groups/{id}/invite-link` tanpa token menjawab 401 (rute terpasang). **Belum:** alur nyata di produksi (buat tautan, ajukan, setujui), log startup migrasi belum dilihat AI.
- Deploy backend (dilakukan pengguna 14 Nov 2026; migrasi otomatis, tanpa env baru). Aman sebelum APK baru: endpoint baru tidak dipakai APK lama; satu-satunya perubahan perilaku untuk APK lama adalah anggota biasa grup privat tidak lagi mendapat kode pendek (APK jatuh ke tautan panjang, yang memang tidak membuka akses). Deploy frontend menghidupkan kode pendek ber-`i` di landing web.

### Pelepasan media pesan dihapus & avatar grup diganti; hasil laporan bucket (5 Nov 2026)

- **Hasil `cmd/orphanreport` di produksi (dijalankan pengguna, *terbukti*):** 20 objek di bucket, 13 dipakai (1,5 MiB), 1 diantre hapus, 1 terlalu baru, 5 kandidat yatim (2,3 MiB; 16-25 Okt 2026, semua sebelum langkah 1-2). Tanda tangan `ListObjectsV2` diterima R2 asli dan kredensial server punya izin list. Keputusan: sapu bucket otomatis tidak dibangun.
- **Temuan dari kode:** `DeleteMessage(deleteForEveryone)` (`store/sql.go`) dan jalur moderasi mengosongkan `media_url` tanpa menghapus berkas, sehingga berkasnya yatim (dugaan sumber sebagian dari 5 kandidat, belum dibuktikan).
- **Perubahan:** `messaging.MessageService.SetMediaReleaser` (melepas URL lama pada hapus-untuk-semua-orang; hapus-untuk-saya tidak), `group.GroupService.SetMediaReleaser` (melepas avatar lama pada `UpdateGroupInfo`), dirakit di `app/wire.go`. Memakai `store.MediaReleaser` yang sama (hanya URL milik R2 dan tidak dirujuk tempat lain).
- **Berkas tes:** `messaging/service_test.go` (`..._ReleasesMedia`), `group/service_test.go` (`..._ReleasesReplacedAvatar`).
- **Bukti:** *tes saja*. `go test ./...` lolos kecuali `TestShortLinkHandler_CreateAndResolve` yang flaky sejak sebelumnya. **Dideploy** (dikonfirmasi pengguna 14 Nov 2026). **Belum:** dicoba di produksi (hapus pesan untuk semua orang, ganti avatar grup; lihat `docs/plans/backlog/README.md` bagian 2b).
- **Belum dicakup:** pesan dan postingan yang dihapus moderator (bukti laporan).
- Sudah dideploy pengguna. Tanpa env baru.


### Alat laporan berkas yatim bucket R2 (5 Nov 2026, A3 langkah 3 tahap laporan)

- **Tujuan:** mengukur apakah sapu bucket layak dan apakah pemeriksaan rujukan lengkap, tanpa menghapus apa pun.
- **Perubahan:** `storage.R2Storage.ListObjects` + `KeyFromURL` (`storage/r2_list.go`), `presignParams.Query` (`storage/sigv4.go`), paket `internal/orphanreport` (`LoadReferences`, `Analyze`, `Report.Write`), perintah `cmd/orphanreport` (flag `-csv`, `-min-age-hours`, `-prefix`, `-max-objects`, `-sample`, `-db-driver`, `-db`). Tidak membaca `.env`, tidak ada kode hapus, DB dibuka READ ONLY (Postgres), CSV berizin 0600.
- **Berkas tes:** `storage/r2_list_test.go`, `orphanreport/report_test.go`.
- **Bukti:** *tes saja* + uji ujung-ke-ujung binari dengan server R2 palsu lokal dan SQLite sementara (kategori, CSV, izin berkas). **Terbukti kemudian (5 Nov 2026):** dijalankan pengguna terhadap bucket dan DB produksi, tanda tangan `ListObjectsV2` diterima R2 asli (hasil di entri berikutnya di atas).
- **Tanpa deploy:** alat dijalankan manual, tidak mengubah server.


### Penyapu unggahan yatim lewat tiket (5 Nov 2026, A3 langkah 2)

- **Masalah:** unggahan langsung ke R2 yang tak pernah dipakai (post dibatalkan, aplikasi ditutup) tidak terlihat server, jadi tidak ada yang membersihkannya.
- **Perubahan:** tabel `upload_tickets` (`store/sql.go`); `store.UploadTicketStore.Record` dipanggil `MediaHandler.CreateSignedUploadURL` (`SetUploadTicketRecorder`); `store.UploadOrphanSweeper` (mode `off|dry|true`, umur minimum ≥ 24 jam) dipasang ke `PurgeWorker.SetSweeper` dan dijalankan di `runCycle`; env `UPLOAD_ORPHAN_SWEEP`, `UPLOAD_ORPHAN_MIN_AGE_HOURS` (`config.go`, `.env.example`). Perakitan di `app/wire.go` hanya bila storage punya `OwnsURL` (R2).
- **Berkas:** `store/upload_tickets.go`, `store/sql.go`, `api/media_handler.go`, `storage/purge_worker.go`, `shared/config/config.go`, `app/wire.go`; tes: `store/upload_tickets_test.go`, `api/media_ticket_record_test.go`.
- **Bukti:** *tes saja*. Tes penyapu (true/dry/off/nilai tak dikenal, umur minimum, tiket terpakai/asing/baru) dan pencatatan tiket lolos di SQLite dan Postgres 16 sementara; `go test ./...` lolos. **Dideploy** (5 Nov 2026). **Belum:** penyapuan nyata di bucket produksi, log `[UploadSweep]`.
- **Temuan terpisah (akar ditemukan 14 Nov 2026: pola kode menolak huruf `i`; lihat entri 14 Nov):** `TestShortLinkHandler_CreateAndResolve` (`api/short_link_handler_test.go`) flaky sejak sebelum perubahan ini (gagal 5 dari 20 kali pada kode asli: pratinjau grup publik `nil`); lolos pada suite penuh. Belum diselidiki.
- Sudah dideploy pengguna. Sakelar baru mati secara bawaan; urutan pengaktifan di `docs/OPERATIONS.md`.


### Pelepasan media saat hapus postingan Feed / ganti foto profil (5 Nov 2026, A3 sebagian)

- **Masalah:** `FeedService.DeletePost` hanya menghapus baris DB; berkas lampiran tetap di R2 selamanya. Mengganti `avatar_url` juga membiarkan berkas lama. Hanya hapus akun yang membersihkan (lewat `media_purge_queue`).
- **Perubahan:** `store.MediaReleaser` (`store/media_release.go`) mengantrekan URL ke `media_purge_queue` bila (a) dimiliki storage (`R2Storage.OwnsURL`) dan (b) tidak dirujuk `messages.media_url`/`users.avatar_url`/`conversations.avatar_url`/`feed_posts.media_urls`. Dipasang di `FeedService.DeletePost` (`SetMediaReleaser`) dan `AuthHandler.UpdateProfile` (`SetMediaReleaser`), dirakit di `app/wire.go` hanya bila driver storage punya `OwnsURL` (R2). Best-effort, galat hanya dicatat.
- **Berkas:** `store/media_release.go`, `feed/service.go`, `api/auth_handler.go`, `storage/r2_storage.go`, `app/wire.go`; tes: `store/media_release_test.go`, `feed/service_test.go`, `api/auth_profile_avatar_release_test.go`, `storage/r2_storage_test.go`.
- **Bukti:** *tes saja*. `go test ./...` lolos; tes releaser juga lolos di Postgres 16 sementara (`PG_TEST_ADMIN_DSN`). **Dideploy** (5 Nov 2026). **Terbukti:** log `[MediaRelease] Berkas diantrekan` saat postingan Feed dihapus (5 Nov 2026). **Belum:** penghapusan nyata di bucket R2 produksi (status terbaru: `docs/plans/backlog/README.md` bagian 2b).
- **Belum dicakup:** avatar grup, postingan yang dihapus moderator, unggahan tak terpakai, yatim lama (lihat `FEED_UPLOAD_HARDENING.md` A3).
- Sudah dideploy pengguna. Tanpa env baru.


### Ringkasan 19-28 Oktober 2026 (disusun 28 Okt saat merapikan dokumen)

- **Monetisasi forum:** batas Free/Pro, kuota ringkasan AI, `/admin/plans`, grandfather Pro, Perpanjang forum (`POST /api/groups/{id}/subgroups/{subId}/extend`, kolom `conversations.extended_days`). Sakelar `FORUM_LIMITS_ENABLED` dan `MEMORY_QUOTA_ENABLED` menyala di produksi.
- **Wuzz Grid:** paket `internal/game` (solver, generator, streak), tabel `game_*`, `GAME_ENABLED`, `GAME_REMINDER_TIME`, moderasi papan publik (`/api/admin/users/{id}/game-board`), hapus akun menghapus data game. API: `docs/BACKEND_API.md` bagian 3.13.
- Semua tercantum sudah dideploy pengguna ke produksi. Sakelar dan tenggat: `docs/OPERATIONS.md`.


### Tautan pendek grup/forum (28 Oktober 2026)

- Kolom `conversations.short_code VARCHAR(16)` + indeks unik `uq_conv_short_code` (migrasi otomatis Postgres dan SQLite). Kode dibuat malas di `store.ShortLinkStore.GetOrCreate` (UPDATE bersyarat anti-balapan, ulang bila tabrakan); tidak ada backfill grup lama. Endpoint: `POST /api/links` (JWT, anggota) dan `GET /api/links/{code}` (publik, 60/menit per IP). Detail: `docs/BACKEND_API.md` #35b, `docs/domains/GROUP_FORUM.md` aturan 8, kedua `openapi.yaml`.
- Mobile: `linksApi`, Bagikan Grup memakai tautan pendek (gagal → tautan panjang), `handleDeepLink` menerjemahkan kode. Web: `OpenInAppLanding` menerjemahkan kode di server.
- Bukti: **tes saja** — `TestShortLinkHandler_CreateAndResolve` (idempoten, non-anggota 403, 404, bentuk salah), `go test ./...` lulus, `npm run build` frontend lulus, `npx tsc --noEmit` mobile bersih. **Belum teruji** di produksi/HP: Bagikan Grup → buka tautan pendek di HP lain (terpasang dan belum), landing web saat web dijeda, App Links `/g/<kode>` (intent filter sudah mencakup prefix `/g`, belum dibuktikan).
- Sakelar `SHORT_LINKS_ENABLED` (28 Okt 2026, default mati): **terbukti di HP** bahwa APK lama membuka obrolan kosong "Obrolan" untuk link pendek, sedangkan APK baru benar. `POST /api/links` kini 503 `short_links_disabled` saat sakelar mati (mobile jatuh ke tautan panjang), Resolve tetap aktif. Bukti sakelar: **tes saja** (`TestShortLinkHandler_CreateDisabledStillResolves`, `go test` lulus); belum dicoba di produksi. Perlu deploy backend; **untuk memakai tautan pendek sakelar harus dinyalakan** (`SHORT_LINKS_ENABLED=true` di env VPS + restart) setelah build mobile baru beredar.
- Pratinjau landing (28 Okt 2026): `GET /api/links/{code}` menyertakan `preview` {title, avatar_url} hanya untuk grup utama publik; landing web (`OpenInAppLanding`) menampilkan nama dan avatar grup. Bukti: **tes saja** (`TestShortLinkHandler_CreateAndResolve` memeriksa grup privat tidak bocor dan grup publik berpratinjau; `npm run build` lulus); tampilan landing **belum dilihat** di browser. Catatan privasi: nama/avatar grup publik kini dapat dilihat tanpa login oleh pemegang kode (sebelumnya butuh login lewat pencarian). Perlu deploy backend + frontend.
- Audit keamanan/performa khusus fitur ini (28 Okt 2026, tinjauan kode): ruang kode 54^8 ≈ 7×10^13 + 60 permintaan/menit per IP membuat tebakan tidak praktis; Resolve hanya mengembalikan ID dan semua endpoint grup tetap menegakkan tenant, keanggotaan, dan 403 grup privat; kode hanya bisa dibuat anggota; input divalidasi regex sebelum query dan sebelum fetch server web (tanpa SSRF/SQL injection). Performa: Resolve memakai indeks unik `uq_conv_short_code` (satu baris), pembuatan kode sekali per grup, migrasi ADD COLUMN nullable tanpa default tidak mengunci tabel. **Bug ditemukan dan diperbaiki**: fetch server Next.js ke `/api/links/{code}` tidak membawa IP pengunjung sehingga semua pengunjung landing berbagi satu jatah 60/menit; kini `X-Forwarded-For` diteruskan. Catatan: `GetClientIP` memercayai header IP (perilaku proyek yang sudah ada), jadi rate limit bisa dilewati dengan memalsukan header; tidak berdampak praktis di sini karena ruang kode sangat besar. Belum diuji di Postgres nyata (tes memakai SQLite).
- Perlu: deploy backend (`ssh deploy@<VPS_IP> ./deploy-chat.sh`, migrasi kolom otomatis), deploy frontend, dan build APK baru (tanpa itu, APK lama tidak mengenali kode pendek dan masih membagikan tautan panjang). Dikerjakan pengguna.


### Forum Completion Loop — daftar forum berakhir (18 Oktober 2026)

- Endpoint subgroups kini mengembalikan forum aktif dan berakhir; status arsip tetap dikecualikan. Nama internal `GetActiveSubGroups` dipertahankan untuk kompatibilitas. Gerbang membership induk tetap berlaku; query mencocokkan tenant forum, induk, dan viewer. Membuka riwayat tetap memerlukan otorisasi forum yang sudah ada.
- Regresi lifecycle store memastikan forum expired tetap terdaftar dengan sisa waktu 0 dan metadata membership, anggota tetap berhak membaca, outsider ditolak, dan child lintas tenant tidak bocor. Tes WS baru memastikan join/history forum berakhir berhasil untuk anggota tetapi kirim baru ditolak dan tidak tersimpan; outsider tidak menerima history. Tes forward terkunci yang sudah ada tetap dipertahankan.
- `go test -v ./...` lulus (tes live provider dengan kredensial tidak tersedia tetap SKIP sesuai suite). Tidak mengubah gate whitelist, worker, push dedup, atau aturan edit/hapus/reaksi.
- Status setelah uji APK 1.39.1 build 70: daftar dari backend yang dipakai APK sudah menampilkan forum berakhir dan Buka Riwayat berhasil. Hash deployment VPS tidak diperiksa langsung. Deploy selanjutnya sepenuhnya dilakukan pengguna; AI hanya menginformasikan bila diperlukan.


### Pencabutan perangkat untuk menu Perangkat Tertaut (18 Oktober 2026)

- `RemoveDevice` memvalidasi kepemilikan sebelum mencabut seluruh sesi perangkat target; sesi wajib berhasil dicabut sebelum perangkat dinonaktifkan. Error pencabutan kini menghasilkan HTTP 500 (503 bila session store tidak tersedia), bukan sukses palsu. Jalur kick WebSocket tetap dipakai.
- Tes integrasi memastikan dua token target tidak dapat mengakses endpoint terproteksi, token pemanggil tetap valid, dan kegagalan revoke mempertahankan target dalam daftar tanpa kick. Seluruh tes backend lulus. Operasi revoke/deactivate belum atomik; penonaktifan gagal setelah revoke dapat diulang.
- Belum deploy. Perlu `ssh deploy@<VPS_IP> ./deploy-chat.sh` setelah izin pengguna; uji dua perangkat nyata masih terbuka.
- `go test -race ./...` lulus pada pengulangan; percobaan pertama mengalami timeout konteks 5 detik di `TestTenantServiceFlow` saat paket berjalan bersamaan, tanpa laporan data race. Tidak ada perubahan kode tenant.

Dokumen ini mencatat seluruh riwayat pengerjaan, status kapabilitas, dan rencana pengembangan pada layer **Backend (Golang)**.

---

## 📊 Status Ringkasan
- **Arsitektur**: Modular Monolith Domain-Driven Design (Fase 1 s/d 6 SELESAI ✅)
- **Post-Audit Hardening**: Milestones 1–3 SELESAI ✅
- **Real-Time Engine**: WebSocket Hub $O(M)$ membership cache + Redis Pub/Sub multi-node sync SELESAI ✅
- **Push Notification Engine**: Pluggable Provider (FCM v1 Silent Data-Only + VAPID Web Push) SELESAI ✅
- **Multi-Device Routing**: Targeted room history socket delivery & trusted device public key protection SELESAI ✅
- **Status Deployment**: Live di VPS (`https://chat-api.wuzzhub.id`, nginx + `deploy-chat.sh`)

---

## 🏆 Riwayat Fitur & Milestone yang Telah Selesai

### 1. Transformasi Modular Monolith DDD (Track B Fase 1–6)
- [x] **Fase 1: Pemisahan GroupStore**: Mengekstrak `SQLGroupStore` mandiri dari `SQLUserStore` dan memutus ketergantungan domain group.
- [x] **Fase 2: Application Service Auth & Identitas**: Mengekstrak `AuthService` (`internal/authz/service.go`) untuk use case login, register, password change, dan batas kuota 2 perangkat.
- [x] **Fase 3: Application Service Messaging & Hub Decoupling**: Domain `internal/messaging/` dengan `MessageService` untuk operasi pesan dan decoupling WebSocket via interface otorisasi room.
- [x] **Fase 4: Group & Forum Service**: Domain `internal/group/` dengan `GroupService` & `ForumService`, migrasi `SubGroupTTLWorker` (auto-purge batch).
- [x] **Fase 5: Memory Engine Generalization**: Abstraksi `ContextSource` di domain `internal/memory/` dan decoupling dari skema obrolan konkret.
- [x] **Fase 6: Slim Main & Centralized Config**: Sentralisasi konfigurasi di `internal/shared/config/`, container orkestrasi `internal/app/wire.go`, modular router `internal/app/router.go`, dan perampingan `main.go` (55 baris).

### 2. Post-Audit Hardening (Milestones 1–3)
- [x] **Milestone 1: Zero-Risk Handler Cleanup**: Menghapus sisa fallback store lama di seluruh controller API (-599 baris), menjadikan handler 100% tipis (*thin transport*).
- [x] **Milestone 2: Realtime Ingestion Decoupling**: Memutus akses langsung WebSocket Hub ke SQL via interface `RealtimeMessageManager`.
- [x] **Milestone 3: Mobile Gateway Readiness**: Menangani header `X-Device-Platform` (`web`, `android`, `ios`), integrasi `PushProvider` dengan perutean otomatis token FCM v1 dan URL VAPID Web Push.

### 3. Skalabilitas & Stabilitas Multi-Device (Terbaru)
- [x] **Targeted WebSocket Room History Routing (`internal/ws/hub.go`, `client.go`)**:
  - Mengalirkan paket riwayat obrolan (`sendRoomHistory`) langsung ke soket perangkat yang meminta (`c.send`), bukan disebar acak ke seluruh soket user.
  - Memastikan skenario multi-device (Laptop Web & HP React Native aktif bersamaan) menerima riwayat lengkap di HP tanpa paket tersasar ke laptop.
- [x] **Proteksi Penimpaan Kunci Publik E2EE (`internal/store/user_store.go`)**:
  - Validasi kunci identik diperbolehkan (reconnect/trusted device).
  - Jika kunci berbeda dan ada perangkat aktif, server menolak dengan HTTP 409 (`ErrKeyConflict`) untuk melindungi dari pembajakan kunci sepihak.
- [x] **Multi-Node Cluster Session Kick via Redis**:
  - Event `session_kick` dan `device_kick` disinkronkan lintas node backend dengan perlindungan Anti-Echo loop node UUID.
- [x] **In-Memory Message Idempotency**:
  - Deduplikasi pesan (TTL 2 menit) berpresisi nanodetik (`UnixNano()`) untuk menangkal duplicate resend dari perangkat seluler.

### 4. Login dengan Google, fase 1 backend (6 Okt 2026, belum dideploy)
- [x] Verifier ID token Google, `SQLOAuthStore` atomik, link token, `AuthService` Google, endpoint `/api/auth/google*`, re-auth Google untuk hapus akun dan reset kunci. Nonaktif sampai `GOOGLE_OAUTH_CLIENT_IDS` diisi. Rencana dan sisa pekerjaan: `docs/plans/backlog/GOOGLE_LOGIN.md`.

### 5. Monetisasi forum, Fase 2: entitlement & batas forum aktif (20 Okt 2026, lokal, belum dideploy)
- [x] Paket `internal/entitlement` (Free: 1 forum aktif, 7 hari; Pro: 5 forum aktif, 7/30 hari), tabel `user_entitlements` + `entitlement_events` (DDL inline `store/sql.go`), `SQLEntitlementStore`.
- [x] Batas ditegakkan di dalam transaksi `SQLGroupStore.CreateSubGroupWithContext` (advisory lock per user di Postgres, mutex di SQLite). Forum aktif = `status active` dan belum lewat `expires_at`. Hanya tenant `default`; tenant B2B tidak dibatasi.
- [x] **Mati secara default**: aktif hanya dengan env `FORUM_LIMITS_ENABLED=true`. Tanpa env ini perilaku pembuatan forum tidak berubah.
- [x] `GET /api/me/entitlement`; admin `GET/POST /api/admin/entitlements` (khusus `wuzz_admin`, ada riwayat). Penolakan: HTTP 403 dengan `code` `forum_limit_reached` / `duration_not_in_plan`.
- [x] **Fase 3 kuota AI (20 Okt 2026, lokal)**: Free 2 / Pro 20 ringkasan per bulan kalender (UTC), dimiliki pembuat forum, dihitung dari `forum_memory_jobs` (job gagal permanen tidak dihitung). Dicek di `GatedMemoryStore.CreateJob` (satu titik untuk TTL worker dan akhiri manual) lewat `SQLEntitlementStore.CheckMemoryJobQuota`; whitelist `MEMORY_ENABLED_GROUPS` tetap lebih dulu. Mati secara default: `MEMORY_QUOTA_ENABLED=true`. Galat database pada cek kuota = job tetap dibuat (fail-open). Respons `.../expire` kini membawa `memory` (`queued`/`quota_exceeded`/`not_queued`) dan pesan jujur; `/api/me/entitlement` memuat blok `ai`.
- [x] **Aksi grandfather (20 Okt 2026, lokal)**: `POST /api/admin/entitlements/grandfather` (khusus `wuzz_admin`, tenant `default`). Memberi Pro sementara (default 60 hari, `source=grandfather`) kepada admin/pembuat grup induk dan pembuat forum yang belum punya baris entitlement apa pun (akun yang diberi manual atau sengaja dicabut dilewati). Aman: tanpa `confirm` hanya pratinjau; penerapan wajib `confirm:true` + `expected_eligible` = jumlah pratinjau (selain itu 409, tidak menulis). Idempotent; ada riwayat di `entitlement_events`. Tidak dijalankan otomatis oleh migrasi.
- [x] **Forum berakhir tanpa ringkasan karena kuota habis kini dijelaskan (21 Okt 2026, lokal)**: saat `GatedMemoryStore.CreateJob` menolak karena kuota, dicatat satu baris `forum_memory_jobs` berstatus `SKIPPED` (`last_error=quota_exceeded`, `is_terminal_fail=true` agar tidak dihitung sebagai pemakaian dan tidak pernah diantre). `GET /api/forums/mine` memberi `memory_state: "quota_exceeded"` hanya bila AI Memory aktif untuk grup (tanpa detail paket); klien lama mengabaikan nilai ini. Percobaan ulang tetap dilaporkan sebagai kuota, bukan galat UNIQUE.
- [x] **Perbaikan wiring jalur "akhiri forum manual" (21 Okt 2026, lokal; ditemukan saat uji lokal terhadap server sungguhan)**: `NewMemoryHandler` menerima `memoryStore` mentah dan `GroupHandler.SetMemoryHandler` menimpa store job milik `ForumService` dengan store mentah itu, sehingga `POST .../subgroups/{id}/expire` melewati gerbang `MEMORY_ENABLED_GROUPS`, sakelar `MEMORY_WORKER_ENABLED=false`, **dan** kuota AI (jalur TTL worker tidak terdampak). Akibat lama: job QUEUED yang tidak pernah diproses (worker menyaring grup non-whitelist, jadi tidak ada teks yang dikirim ke LLM) dan pesan "antrean memori dibuat" yang keliru. `app/wire.go` kini memberi MemoryHandler store ber-gerbang (`jobStore`, atau gerbang tertutup bila AI dimatikan). Tes regresi dengan wiring utuh: `internal/app/memory_quota_wiring_test.go`. Tes tingkat paket tidak menangkap ini karena merakit objeknya sendiri.
- [x] **Durasi forum disatukan (21 Okt 2026, lokal)**: `ForumService.validDurations` menerima `1h`…`3d` padahal `SQLGroupStore` hanya menerima 7 atau 30 hari (durasi pendek selalu 400, teks galat menjanjikan pilihan yang tidak ada). Kini satu fungsi `store.SubGroupDurationDays` dipakai service dan store; teks galat menyebut `7_days`/`30_days` saja. OpenAPI `CreateSubgroupRequest` (sebelumnya `name` + `ttl_minutes`, salah total) diganti sesuai handler (`title`, `description`, `duration`, `is_public`). Dokumen domain dan `.env.example` disinkronkan (dua sakelar paket).
- [x] **Suite backend kini lulus penuh di PostgreSQL (21 Okt 2026, lokal)**: tes lama `TestForumLifecycleJoinsIsolationAndReviewUpdates` gagal di Postgres sejak sebelum monetisasi karena helper `exec` memakai placeholder `?` mentah (Postgres butuh `$n`); kini lewat `rebindPG`. Dua helper kembar di paket tes (`rebindPG` dan `rebindForTest`) disatukan menjadi `rebindPG`. Hasil: `PG_TEST_ADMIN_DSN=... go test ./...` lulus di seluruh paket.
- [x] **Perpanjang masa aktif forum (24 Okt 2026, di `main`, backend dideploy user)**: `POST /api/groups/{id}/subgroups/{subId}/extend` body `{"days":1..3}`. Hanya pembuat forum (`conversations.created_by`) berpaket Pro; maksimal 30 hari total per forum (kolom baru `conversations.extended_days`, auto-migrasi Postgres dan SQLite); forum `expired` atau lewat `expires_at` ditolak dan tidak ada jalur aktifkan ulang (sengaja). Gerbang Pro mengikuti `FORUM_LIMITS_ENABLED` dan hanya tenant `default`. Satu transaksi (`SELECT ... FOR UPDATE` di Postgres) plus UPDATE bersyarat. Kode: `store.ExtendSubGroup` (`sql_group_store_extend.go`), `ForumService.ExtendSubGroup`, `entitlement.ForumExtend*` dan `Limits.CanExtendForum`. `extended_days` ikut di daftar topik. Pesan sistem `subgroup_extended`. Tes: `internal/store/forum_extend_test.go` (10 tes, termasuk konkurensi). **Terbukti di produksi lewat HP (24 Okt)**: Pro diterima (+3 hari, sisa 27), Free ditolak `extend_pro_required`, pesan sistem muncul di chat grup. Batas 30 hari dan penolakan bukan-pembuat hanya terbukti lewat tes otomatis. Rincian: `docs/domains/GROUP_FORUM.md`.
- [x] **Dokumen kontrak REST AI Memory dikoreksi (21 Okt 2026)**: tabel di `docs/domains/AI_MEMORY.md` bagian 4 ditulis ulang dari `api/memory_handler.go`, `api/group_handler.go`, dan `app/router.go`. Rute yang tidak pernah ada dihapus (`POST /api/memory/jobs`, `.../drafts/{id}/action`, `GET /api/memory/approved`); rute nyata ditambahkan (`approve`, `approve-with-changes`, `reject`, `PATCH .../artifacts/{id}`, `DELETE .../journey`, `GET /api/groups/{id}/memories`, `GET /api/memories/{id}`). Dicatat juga bahwa job dibuat otomatis (bukan lewat REST) dan bahwa pemeriksaan whitelist berlaku per metode HTTP.
- [x] **Gerbang whitelist kini mencakup `DELETE .../drafts/{id}/journey` (21 Okt 2026, lokal)**: pengecualian gerbang di `RouteMemoryRequest` dikunci pada metode `DELETE`, sehingga membuang Journey Lite (penyuntingan draf) lolos walau grup di luar whitelist. Kini pengecualian hanya untuk penghapusan draf utuh (`DELETE` + rute dua segmen). Terbukti dengan tes yang gagal pada kondisi lama ("expected 403, got 200"); layar tinjau klien hanya muncul untuk grup yang diizinkan, jadi alur sah tidak terdampak. Dampak sebelum perbaikan rendah (butuh admin grup, draf `DRAFT`, tanpa panggilan AI). Perlu deploy backend untuk berlaku.
- UI admin web untuk memberi paket: `/admin/plans` (lihat docs/progress/FRONTEND.md). Rencana dan keputusan: `docs/plans/backlog/FORUM_MONETIZATION_PLAN.md`.

---

## 🎯 Fokus Berikutnya (What's Next)
- [ ] **Tenant Engine Milestone 1**: Migrasi skema aditif kolom `tenant_id` pada seluruh tabel dan implementasi middleware `X-Tenant-ID`.
