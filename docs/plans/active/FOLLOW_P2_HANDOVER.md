# P2 — Domain follow, review privat, profil dan blokir

Tanggal: 24 Desember 2026. Branch `dev`, baseline `ae9f67c`.
Status: **LULUS LOKAL — tes saja**, SQLite dan PostgreSQL 16 sintetis.
Dependensi P0/P1 lulus lokal dan dipertahankan. Hanya P2 dikerjakan; P3–P7 belum.
Workspace sudah berisi perubahan P0/P1 belum commit pada awal sesi; perubahan
tersebut dipertahankan. Tidak ada commit, push, deploy, rilis, APK, atau migrasi produksi.

## File dan kontrak yang berubah

Path relatif root repo:

| File | Perubahan P2 |
|---|---|
| `backend/internal/connection/follow.go` | Model Relationship, ContactPrivacy/Patch, FollowPage/Item, Counts; layanan follow/review/status/privacy/list, cursor berscope dan notifier sesudah commit. |
| `backend/internal/connection/infra/follow_repository.go` | Transaksi bertenant untuk mutasi/status/privacy, review kondisional ID aktif, query daftar/counter tanpa N+1, kuota durable dan cooldown. |
| `backend/internal/shared/contactpolicy/rules.go` | Evaluator murni everyone/friends/followers/nobody, sumber bersama untuk P3/P4 tanpa import cycle connection→store. |
| `backend/internal/store/contact_lock.go` | `LockContactUsers(ctx,tx,driver,tenant,ids...)`: ID unik diurutkan sebelum lock/read. PostgreSQL row lock, SQLite write lock sebelum snapshot read. |
| `backend/internal/store/follow_contact_schema.go` | DDL aditif P2 `follow_attempts` dan indeks actor/waktu; ledger dan semantik backfill P1 tetap. |
| `backend/internal/store/account_eraser.go` | Lock akun sebelum snapshot/penghapusan; hapus history kuota actor. Pembersihan dua arah follow/arsip P1 dipertahankan. |
| `backend/internal/connection/service.go`, `infra/sql_repository.go` | Block/unblock SQL legacy memakai layanan/transaksi P2. Update/reset/unfriend legacy dikondisikan agar tidak mengganti atau menghapus blokir yang menang balapan. |
| `backend/internal/api/follow_handler.go` | Handler baru, parsing ketat, enum/null/unknown validation, kode error stabil, transport throttle, proyeksi counter hanya pemilik. |
| `backend/internal/api/{auth_handler,chat_handler,connection_handler}.go` | Integrasi counter profil/Me, toggle privat legacy memakai layanan saat gate aktif, galat block/unblock SQL disanitasi. |
| `backend/internal/app/{router,wire}.go` | Rute exact/prefix eksplisit, JWT, gate tertutup, notifier bertenant melalui hub/broker. |
| `backend/internal/ws/message.go` | Field wire opsional `target_user_id` untuk invalidasi kontak. Tidak mengubah signaling/persistensi pesan. |
| `backend/internal/game/infra/sql_repository.go` | Constructor `NewFollowSQLRepository` memilih mutual; filter block dan hide_from_social dipertahankan; join user juga bertenant. Constructor legacy tetap dipakai aplikasi. |
| `backend/internal/connection/follow_integration_test.go`, `backend/internal/game/board_test.go` | Transisi, privasi, owner/tenant, kuota/cursor, balapan, rollback, erasure, HTTP/profil dan papan mutual. |
| `docs/BACKEND_API.md`, `docs/openapi.yaml`, `backend/internal/api/openapi.yaml` | Sembilan operasi baru pada tujuh path, schema/payload/error serta counter bersyarat; dua OpenAPI identik. |

Dokumen sinkron: `PROMPT.md`, domain `USER_CONNECTIONS.md` dan
`PROFILE_IDENTITY.md`, arsitektur, konteks backend, progres umum/backend,
status produk, roadmap, operasi, indeks aktif, rencana produk dan runbook ini.
Rencana monetisasi ditinjau: P2 tidak menambah hak Free/Pro, hadiah, ledger uang,
kapasitas forum/AI/media, audiens feed, lokasi atau iklan. `follow_attempts`
hanya history kuota anti-spam, bukan ledger monetisasi.

## Perilaku dan titik integrasi paket berikutnya

- Publik → accepted; privat → pending. Dua pending silang tetap independen.
  Pergantian publik/privat mempertahankan accepted dan pending existing.
- Request baru memakai UUID baru setelah cancel atau cooldown. Review mengecek
  ulang tenant, aktor penerima, ID dan status pending sesudah lock. Request stale
  tidak dapat menyetujui penggantinya. Retry PUT accepted/pending tidak memakai
  kuota atau menerbitkan invalidasi ulang; review yang sudah selesai menjadi stale.
- Decline disimpan untuk cooldown. DELETE hanya menghapus accepted/pending,
  sehingga tidak menghapus keputusan decline. Kuota menit/hari menghitung follow
  baru, termasuk publik, dan tetap bertahan sesudah cancel/unfollow. Kuota pending
  penerima memakai transaksi/lock yang sama. Batas memakai konfigurasi CONNECTION_*
  existing, dengan default aman untuk nilai nonpositif.
- `follow_attempts(id,tenant_id,actor_id,created_at)` memakai composite FK actor,
  indeks `(tenant_id,actor_id,created_at)`, tanpa target/isi pesan. Follow baru
  membersihkan history actor >24 jam; account erasure juga membersihkannya.
- Blokir dipertahankan di `user_connections`. Block menghapus follow dua arah,
  termasuk pending, lalu revoke izin kedua anggota DM valid dalam satu commit.
  Pemblokir yang sama boleh retry; pihak lain tidak dapat mengambil alih block.
  Unblock hanya oleh pemilik dan tidak memulihkan follow/izin. Baris anggota
  direct harus tepat dua dengan kedua user dalam tenant yang telah divalidasi.
- **Urutan lock P3/P4:** mulai transaksi; lock akun unik leksikografis melalui
  `store.LockContactUsers`; validasi live user/tenant; baru baca/lock room/anggota/
  pesan dan kebijakan terkini. Pakai `shared/contactpolicy.Allows` untuk enum;
  validasi block sebelum pengecualian izin. P2 belum menulis pesan atau mengubah
  offer/typing. P3 harus menyatukan insert/revoke dengan protokol ini; P4 harus
  mengecek izin lagi tepat sebelum offer dan notifikasi.
- Status hubungan tidak memakai cache teman. Pending bukan follower. Teman
  memerlukan accepted dua arah. `can_send_dm` juga membaca izin masuk penerima
  yang allowed pada direct valid dua anggota, terpisah dari clear/history.
  Blokir pihak lain diproyeksikan none/false tanpa ID/alasan atau blocked_by_them.
  NULL preferensi legacy belum dipetakan membuat evaluasi gagal tertutup.
- Daftar selalu milik sesi; parameter owner_id/user_id ditolak. Cursor ber-scope
  tenant/pemilik/jenis/arah, seek created_at DESC,id DESC, limit+1. Counter hanya
  accepted, tanpa pasangan blocked atau user invalid/tombstone. Pengunjung hanya
  follower_count; following_count ada pada profil sendiri dan `/api/auth/me`.
- PATCH contact-privacy menolak null, enum/type invalid, field asing dan JSON
  tambahan sebelum menulis. Hanya field hadir ditulis. Metadata profil legacy
  tidak menimpa enum. Toggle privat tidak menghitung ulang preferensi kontak.
- Notifier dipanggil hanya setelah commit sukses. Wire
  `contact_policy_changed` berisi peer relatif terhadap penerima; perubahan
  preferensi sendiri menginvalidasi pemilik tanpa peer. Hub NotifyUsers membawa
  tenant dan memakai broker existing. Ini best effort, tanpa outbox/push follow
  baru; klien harus rekonsiliasi saat fokus/resume dan tindakan tetap divalidasi.

### Gate dan kompatibilitas

`app/wire.go` menetapkan `FollowHandler.Ready=false`. Tidak ada env baru untuk
mengaktifkan implementasi parsial. Rute follow/contact-privacy terdaftar tetapi
menjawab 503 CONTACT_POLICY_UNAVAILABLE bagi sesi valid, 401 tanpa sesi. Profil
tidak menampilkan count selama gate tertutup. Tes handler menginjeksi Ready=true
hanya pada fixture lokal, tanpa mengaktifkan aplikasi/produksi.

Block/unblock SQL sudah memakai transaksi baru saat gate tertutup, sambil
mempertahankan URL/payload dan bentuk sukses lama. Rute request/respond/unfriend,
daftar/status legacy, enforcement DM/call dan pemilihan constructor game masih
pra-cutover. **P7 wajib** menyediakan readiness schema/ledger, pause/delta, satu
writer, proyeksi mutual/status legacy, 426 untuk mutasi ambigu, pengiklanan
kapabilitas serta pengalihan constructor game. Gate bukan pengganti pekerjaan itu.
Jangan membuka gate atau menyediakan tombol aktivasi parsial sebelum P3/P4 siap.

Hapus follower dan push follow publik tetap tidak termasuk paket ini. Tidak ada
perubahan klien web/mobile; konsumsi event dan cache menjadi P5/P6.

## Contoh untuk klien

Contoh request/response lengkap, pagination dan proyeksi block ada di
[referensi API](../../BACKEND_API.md#follow-dan-privasi-kontak--kontrak-p2-lokal).

```text
PUT /api/follows/B                      {}                          -> 200 Relationship
PATCH /api/follows/requests/req-new     {"decision":"accept"}       -> 200 Relationship reviewer
DELETE /api/follows/B                                               -> 204
GET /api/follows/requests?direction=incoming&limit=20                 -> 200 FollowPage
GET /api/follows/followers                                          -> 200 FollowPage
GET /api/follows/following                                          -> 200 FollowPage
GET /api/follows/status/B                                           -> 200 Relationship
GET /api/auth/me/contact-privacy                                    -> 200 ContactPrivacy
PATCH /api/auth/me/contact-privacy     {"call_privacy":"nobody"}     -> 200 ContactPrivacy lengkap
```

Sukses di atas berlaku pada handler fixture/gate setelah cutover. Semua user dan
tenant diambil dari sesi. Kode baru: INVALID_ARGUMENT (400), CONTACT_RESTRICTED
(403, pesan umum), NOT_FOUND (404), FOLLOW_REQUEST_STALE (409),
RATE_LIMITED/FOLLOW_COOLDOWN (429 + Retry-After), CONTACT_POLICY_UNAVAILABLE
(503). Cooldown memakai sisa waktu; kuota harian memberi Retry-After konservatif
24 jam, pending dapat memerlukan review penerima. Throttle transport 120/menit
per aktor menolak sebelum query; error internal SQL tidak dibocorkan.

## Perintah dan hasil verifikasi

Dari `backend/`:

```bash
GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...
PG_TEST_ADMIN_DSN='postgres://bms-del112@127.0.0.1:54329/postgres?sslmode=disable' GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -race -v ./internal/connection ./internal/game ./internal/store -run 'Test(Follow|ContactPolicy|MapLegacyContact|Board_Follow)' -count=1
```

- Suite lengkap pada kode/OpenAPI akhir **PASS, 32 paket bertes**. Run tanpa DSN
  tidak menjalankan subtes PostgreSQL opsional; subtes itu diverifikasi terpisah
  oleh perintah kedua. Groq live dan Redis integration SKIP, bukan bukti layanan nyata.
- Race suite kedua **PASS, 3 paket / 12 metode**: 6 metode P2 connection, papan
  mutual game, serta 5 metode regresi P1 store. Lima metode integration P2 memakai
  subtes SQLite **dan** PostgreSQL; satu metode menguji matriks evaluator murni.
  Game PostgreSQL diuji di race suite; game SQLite juga lulus pada suite penuh.
- Bukti meliputi dua pending silang, toggle privat/publik, retry tanpa event
  ganda, stale approval, decline/cancel/cooldown, kuota pending/menit/hari,
  cursor timestamp sama dan scope tenant/pemilik/jenis, profil visitor/own/Me,
  PATCH invalid tanpa partial write, followers-only dan nobody, metadata legacy,
  HTTP gate/401/429, erasure, 12 balapan block–approve–follow per DB, 8 balapan
  cancel–approve per DB, serta kegagalan insert quota/revoke yang rollback total
  tanpa invalidasi. Regresi P1 juga tetap lulus termasuk checkpoint/rollback.
- PostgreSQL 16 sintetis memakai cluster `/tmp/wuzz-follow-p1-pg`, port 54329,
  database terpisah otomatis per tes melalui pgtest. Tidak memakai DSN aplikasi.
  Cara memulai ulang cluster ada di [serah terima P1](FOLLOW_P1_HANDOVER.md).

Dari root:

```bash
GOCACHE=/tmp/wuzz-follow-p0-go-cache bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
cmp docs/openapi.yaml backend/internal/api/openapi.yaml
git diff --check
```

Scan **PASS=10 WARN=1 FAIL=0**, termasuk `go vet ./...`. WARN existing untuk
nama `mobile/google-services.json` yang sudah tracked; isinya tidak dibaca.
govulncheck tidak tersedia. Kedua OpenAPI **identik**. YAML diperiksa offline
untuk kunci ganda dan 343 referensi lokal, **PASS, 138 path**; ini bukan validator
OpenAPI eksternal. Diff whitespace PASS.

Dari `frontend/`:

```bash
npm run build
node /tmp/wuzz-follow-p0-next-build.cjs
```

Build standar masih **gagal** pada CLI TypeScript `Could not parse output from
TypeScript's --showConfig`, sama dengan P0/P1. Workaround API TypeScript existing
**PASS** type check dan prerender 26 halaman tanpa skip error. Wrapper menetapkan
`defaultConfig.experimental.useTypeScriptCli=false` sebelum menjalankan Next build;
isinya dan cara reproduksi juga dicatat di handover P0. Tidak ada kode frontend
atau mobile diubah, sehingga verifikasi TypeScript mobile tidak diperlukan P2.

Tes HTTP awal di sandbox gagal membuka loopback; ulangan di luar sandbox
disetujui auto-review. Dua percobaan suite penuh sempat gagal sinkronisasi
OpenAPI karena dokumen masih berubah setelah binary tes dikompilasi. Setelah
kode dan kedua spec dibekukan, seluruh suite lulus. Log akhir:
`/tmp/wuzz-follow-p2-go-verified.log`, `/tmp/wuzz-follow-p2-pg-final.log`,
`/tmp/wuzz-follow-p2-security-verified.log`, `/tmp/wuzz-follow-p2-web-build.log`,
`/tmp/wuzz-follow-p2-web-api-build.log`. Fakta penting disimpan di dokumen ini;
log /tmp bukan sumber dokumentasi permanen.

Cleanup: pg_ctl fast stop berhasil (`server stopped`, status `no server running`).
Database fixture dihapus oleh pgtest. Tidak ada server Go/Next development
dijalankan; server httptest ditutup oleh cleanup tes.

## Belum diverifikasi dan paket berikutnya

Belum: staging/data historis representatif, volume/query plan/latensi akun ramai,
fanout WS lintas perangkat/Redis nyata, browser/APK dua akun, push/dering nyata,
enforcement insert/forward/typing/revoke P3 dan offer/prepare P4, delta legacy,
schema/ledger readiness dan simulasi cutover/rollback P7. Build web CLI standar
juga masih memerlukan perbaikan lingkungan terpisah; workaround lulus.

**Berikutnya P3**, setelah penugasan terpisah. P4 juga memenuhi dependensi P2,
tetapi tidak dimulai di sesi ini. Pertahankan gate tertutup. P3 harus memakai
lock akun/evaluator yang disediakan P2, memeriksa tenant/room/membership/block
di transaksi insert, dan membedakan clear dari revoke; jangan menambahkan
pengecualian izin dari keberadaan room. P7 bertanggung jawab atas aktivasi
serentak dan kompatibilitas legacy yang belum dialihkan.

Instruksi deployment backend yang diwajibkan repo untuk tahap terpisah:
`ssh deploy@<VPS_IP> ./deploy-chat.sh`. **Tidak dieksekusi dan bukan instruksi
untuk deploy P2 sekarang**; seluruh rangkaian enforcement/cutover belum siap.
