# P1 — Skema, backfill, dan isolasi follow / privasi kontak

Tanggal: 24 Desember 2026. Branch `dev`, baseline `ae9f67c`.
Status: **LULUS LOKAL (tes saja)**. Cakupan hanya P1, berdasarkan
[kontrak P0](FOLLOW_P0_HANDOVER.md). Semua data uji sintetis dan lokal.
Tidak ada commit, push, deploy, rilis, APK, atau migrasi produksi.

## File dan kontrak penyimpanan

| File | Perubahan |
|---|---|
| `backend/internal/store/follow_contact_schema.go` | DDL aditif transaksional; model `UserFollow`, `FollowStatus`, `ContactPrivacy`, `ReplyPermission`; entry point `PrepareFollowContactMigration`. |
| `backend/internal/store/follow_contact_backfill.go` | Snapshot scope, ledger berversi, batch per tenant, pemetaan privasi, relasi dan bukti DM. |
| `backend/internal/store/follow_contact_backfill_test.go` | Fixture pra-P1 dan DB baru, SQLite/PostgreSQL, rollback/restart/rerun, konkurensi, anomali dan account erasure. |
| `backend/internal/store/sql.go` | Startup menyiapkan skema P1 saja; **tidak** memanggil backfill. Kegagalan DDL P1 dikembalikan ke pemanggil. |
| `backend/internal/store/user_store.go`, `oauth_store.go` | Signup password/tanpa password, external provisioning, dan OAuth baru menulis publik + `everyone/friends` secara eksplisit. Akun existing tidak ditimpa. |
| `backend/internal/store/account_eraser.go` | Menghapus follow dan arsip relasi pada kedua arah di transaksi penghapusan akun yang sama. |
| `backend/cmd/follow-contact-migrate/main.go` | Runner eksplisit `schema` / `backfill`. Tidak memuat `.env`, tidak menjalankan job startup lain, tidak mengaktifkan kebijakan. |

Skema yang tersedia setelah startup/prepare:

- `users.dm_privacy`: nullable, tanpa default, CHECK `everyone|friends|followers`.
  `users.call_privacy`: nullable, tanpa default, CHECK tambahan `nobody`.
  NULL menandai akun lama yang belum dipetakan, bukan izin permisif. Gunakan
  `is_private_account` existing. Semua writer akun baru aplikasi menulis nilai
  eksplisit; insert SQL di luar aplikasi tanpa enum tetap dianggap legacy.
- `conversation_members.reply_permission`: NOT NULL DEFAULT `unopened`, CHECK
  `unopened|allowed|revoked`. Hanya izin **masuk** ke anggota tersebut. Terpisah
  dari `cleared_at`; startup tidak membuka izin dari keberadaan room.
- `user_follows`: ID arah/request unik, tenant, follower, followee, status, waktu
  historis; UNIQUE `(tenant_id,follower_id,followee_id)` dan CHECK bukan diri sendiri.
  Indeks masuk/keluar `(tenant_id,owner,status,created_at DESC,id DESC)`.
  Composite FK kedua akun ke `users(tenant_id,id)`, ON DELETE CASCADE. SQLite
  menegakkan FK ketika `PRAGMA foreign_keys=ON` per koneksi; runner mengaktifkannya
  pada satu koneksi. P2 tetap wajib memvalidasi tenant sendiri dan tidak boleh
  bergantung pada PRAGMA startup backend yang belum menyetel FK per pool connection.
- `follow_legacy_archive`: salinan valid pending/declined lama, dengan ID dan waktu
  historis. Tidak menjadi follow atau antrean approval. Blokir tetap di
  `user_connections`; tidak ada permintaan follow yang dibuat oleh migrasi.
- `data_migrations`: PK `(version,tenant_id,phase)`, `cursor_id`, `total`,
  `processed`, `stats` JSON teks, `completed_at`.
- `follow_contact_work`: snapshot ID immutable per versi/tenant/phase. Hanya ID
  objek; tidak menyalin metadata, isi/ciphertext pesan, atau lokasi. ID checkpoint
  tetap tersedia untuk konsistensi rerun, sebagaimana ID revokasi token existing;
  tidak ada endpoint publik untuk ledger/work.
- Indeks `messages(room_id,from_id)` untuk lookup bukti dengan EXISTS. Tidak
  mengubah payload pesan, penanda penghapusan, clear, atau riwayat.

Dokumen yang disinkronkan: `PROMPT.md`, `docs/domains/USER_CONNECTIONS.md`,
`docs/ARCHITECTURE.md`, `docs/context/BACKEND.md`, `docs/OPERATIONS.md`,
`docs/PROJECT_STATE.md`, `docs/ROADMAP.md`, `docs/PROGRESS.md`,
`docs/progress/BACKEND.md`, `docs/plans/active/README.md`, rencana produk,
runbook, dan serah terima P1 ini. Perubahan P0 yang sudah ada dipertahankan;
serah terima/fixture P0 tidak diedit.

API, OpenAPI, WS, DM/call enforcement, query Wuzz Grid dan antarmuka klien belum
berubah. Kolom baru belum dipakai runtime sebagai kebijakan kontak. Tidak ada
sakelar fitur baru; kesiapan skema dan ledger **bukan** aktivasi fitur.

## Prosedur dan batas snapshot

Versi: `follow_contact_v1`. Tiga phase: `users`, `relations`, `dm`.

1. Siapkan skema, kemudian verifikasi cadangan/fixture dan jumlah sumber. Untuk
   DB kosong gunakan inisialisasi backend normal terlebih dahulu. Runner hanya
   menambahkan skema P1 pada DB WuzzChat yang sudah memiliki tabel dasar.
2. **Hentikan writer legacy** yang dapat mengubah profil/privasi, relasi/blokir,
   membership/pesan/retensi DM, serta penghapusan akun selama snapshot dan backfill.
   Ini prasyarat operasional; P1 belum menambahkan gate runtime atau pause endpoint.
   Snapshot menyimpan **scope ID, bukan salinan nilai sumber**. Jangan menjalankan
   backfill di DB aktif yang sumbernya masih berubah. P7 harus menyediakan gate,
   menghitung delta sejak snapshot dan memverifikasi rekonsiliasi sebelum cutover.
3. `BeginFollowContactBackfill(ctx, tenant)` membuat snapshot seluruh akun tenant,
   seluruh relasi tenant, dan room direct tenant dalam satu transaksi. Tenant
   wajib ada. Begin ulang tidak mengubah snapshot atau me-reset phase.
4. `BackfillFollowContactBatch(ctx, tenant, phase, limit)` memproses 1–1000 ID
   terurut. Lock seluruh ledger tenant melalui write awal; PostgreSQL mengambil
   row lock dan SQLite mengambil writer lock. Inisialisasi PostgreSQL memakai
   advisory transaction lock per tenant, DDL memakai lock schema terpisah.
   Cursor, hasil batch dan statistik commit bersama. Run berurutan
   `users → relations → dm` sampai masing-masing `Completed=true`.
5. Selesai hanya ketika `processed + remaining == total`; marker `completed_at`
   disimpan pada commit terakhir. Angka ini merekonsiliasi cakupan kerja, bukan
   bukti cutover atau kebenaran data live. Tinjau statistik anomali dan hitungan
   relasi/arah/izin sebelum aktivasi. Worker kedua melanjutkan checkpoint yang sama.

Pemetaan akun mengikuti tabel P0 per field. Privat lama friends/friends; publik
mempertahankan equality `friends` yang valid; key kosong/invalid menjadi everyone
untuk field tersebut. JSON/container rusak dikarantina friends/friends. Gunakan
CAST metadata AS TEXT agar sumber TEXT maupun JSONB PostgreSQL bekerja. Pengisian
hanya NULL; pilihan yang sudah ada tidak ditimpa, termasuk pilihan satu field saja.

Accepted valid disalin menjadi dua arah dengan UUID berbeda dan timestamp
historis. Validasi kedua akun, tenant, bukan diri sendiri, dan bukan tombstone
account eraser. Pending/declined valid masuk arsip. Blokir dipertahankan dan tidak
menghasilkan follow. Anomali sumber lintas tenant, akun hilang/terhapus, dan status
tidak sah dihitung, tanpa membaca isi pesan.

DM harus bertipe direct, tepat dua anggota berbeda, kedua akun valid pada tenant
room. Pengirim anggota adalah bukti; event `server` dan pengirim asing hanya
dihitung sebagai `non_member_messages`. Pesan terhapus/hidden tetap menjadi bukti
selama baris dan pengirim masih ada. Bukti A membuka izin masuk ke A. Room tanpa
bukti tetap unopened. Self-chat, grup, orphan, dan mismatch tenant dikecualikan.
Izin allowed/revoked existing dipertahankan; pasangan blocked dipaksa revoked
kedua arah, termasuk bila sudah allowed, agar unblock kelak tidak memulihkannya.

Statistik `allowed|revoked|unopened` mengklasifikasikan hasil bukti per anggota;
`preserved_decisions` mencatat keputusan existing yang tidak ditimpa. Statistik
`accepted_pairs` dan `inserted_directions` membedakan pasangan sumber dari baris
baru. Kategori privasi dihitung untuk akun yang diisi, `already_set` untuk akun
dengan kedua enum sudah ada. Statistik tidak berisi user ID atau teks pesan.

Jika job putus/error: pertahankan gate nonaktif, pertahankan pause writer, perbaiki
penyebab, lalu jalankan **perintah backfill yang sama**. Batch gagal rollback total,
batch terdahulu tetap commit. Timeout runner 30 menit aman dilanjutkan. Jangan
menghapus ledger, work, marker atau menurunkan versi untuk mengulang. Mismatch
rekonsiliasi menghentikan commit batch; periksa scope sebelum tindakan recovery.
Jika writer sempat berjalan lagi, jangan menganggap rerun sebagai rekonsiliasi delta:
tahan cutover dan kerjakan prosedur P7. Setelah phase completed, rerun adalah
no-op permanen: unfollow, revoke, preferensi baru dan account erasure tidak diulang
dari data historis. Koreksi setelah completed memerlukan migrasi versi baru yang
ditinjau, bukan menghapus marker.

## Perintah lokal yang dapat diulang

Dari `backend/`, jalankan fixture implementasi SQLite (DB sementara otomatis):

```bash
GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./internal/store -run 'Test(FollowContact|MapLegacyContact)' -count=1
```

PostgreSQL lokal uji sesi ini dibuat tanpa membaca kredensial aplikasi:

```bash
/usr/lib/postgresql/16/bin/initdb -D /tmp/wuzz-follow-p1-pg -A trust --no-locale
/usr/lib/postgresql/16/bin/pg_ctl -D /tmp/wuzz-follow-p1-pg -l /tmp/wuzz-follow-p1-pg.log -o '-h 127.0.0.1 -p 54329 -k /tmp' start
```

`initdb` hanya untuk direktori baru; untuk ulangan gunakan direktori /tmp baru atau
cluster fixture yang sama. Dari `backend/`:

```bash
PG_TEST_ADMIN_DSN='postgres://bms-del112@127.0.0.1:54329/postgres?sslmode=disable' GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -race -v ./internal/store -run 'Test(FollowContact|MapLegacyContact)' -count=1
```

Ganti nama user lokal bila berbeda. Helper `pgtest` membuat database `wz_*` baru
per tes dan menghapusnya pada cleanup. Jangan arahkan DSN uji ke produksi.
Fixture PostgreSQL juga memakai bentuk metadata JSONB representatif skema lama.

Runner pada **salinan lokal/staging yang sudah diinisialisasi**, dari `backend/`:

```bash
FOLLOW_MIGRATION_DSN='/tmp/wuzz-follow-copy.db' go run ./cmd/follow-contact-migrate -driver sqlite -action schema
FOLLOW_MIGRATION_DSN='/tmp/wuzz-follow-copy.db' go run ./cmd/follow-contact-migrate -driver sqlite -action backfill -tenant default -batch 100
FOLLOW_MIGRATION_DSN="$FOLLOW_P1_LOCAL_PG_DSN" go run ./cmd/follow-contact-migrate -driver postgres -action schema
FOLLOW_MIGRATION_DSN="$FOLLOW_P1_LOCAL_PG_DSN" go run ./cmd/follow-contact-migrate -driver postgres -action backfill -tenant default -batch 100
```

Set variabel DSN PostgreSQL salinan uji melalui lingkungan lokal; jangan tulis
kredensial dalam dokumen/log. Terapkan pause writer sebelum `backfill`.
Runner mengeluarkan JSON agregat per batch. Jalankan tenant lain secara eksplisit.
Tidak ada action aktivasi atau migrasi otomatis seluruh tenant.

Verifikasi ledger pada koneksi DB salinan:

```sql
SELECT version, tenant_id, phase, total, processed, stats, completed_at
FROM data_migrations WHERE version='follow_contact_v1'
ORDER BY tenant_id, phase;
```

Sesudah pengujian, hentikan cluster:

```bash
/usr/lib/postgresql/16/bin/pg_ctl -D /tmp/wuzz-follow-p1-pg -m fast stop
```

## Hasil verifikasi dan serah terima

- `cd backend && GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...`:
  PASS 32 paket bertes pada kode akhir. Satu run sebelumnya dengan
  `PG_TEST_ADMIN_DSN='postgres://bms-del112@127.0.0.1:54329/postgres?sslmode=disable'`
  juga PASS 32 paket bertes. Groq live/Redis integration SKIP; run akhir tanpa
  PG_TEST_ADMIN_DSN melewati tes opsional PostgreSQL, yang diverifikasi terpisah.
- `cd backend && PG_TEST_ADMIN_DSN='postgres://bms-del112@127.0.0.1:54329/postgres?sslmode=disable' GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -race -v ./internal/store -run 'Test(FollowContact|MapLegacyContact)' -count=1`:
  PASS 5 metode (8 subtes DB + matriks pemetaan). Kedua engine menguji fresh,
  upgrade pra-P1, snapshot scope, tiga jalur signup, enum/tenant constraints,
  bukti DM termasuk marker hapus/clear, arsip, account erasure accepted/pending
  dan arsip kedua arah, batch gagal rollback, restart, dua worker, marker selesai,
  mismatch rekonsiliasi, kegagalan DDL transaksional dan phase kosong.
- Hitungan fixture default: 7 akun legacy (privat 2, publik valid 3, enum invalid 1,
  karantina 1), 7 relasi (accepted valid 1 → 2 arah, pending 1 dan declined 1
  diarsipkan, blocked 1, invalid_pair 3), 9 DM (invalid membership 1, tenant/akun
  invalid 3). Lima DM valid menghasilkan klasifikasi bukti allowed 3, revoked 2,
  unopened 5; satu keputusan revoked existing dipertahankan. Dua baris pesan
  server/pengirim asing hanya dihitung, bukan bukti. Tenant kedua diproses terpisah.
- `cd backend && GOCACHE=/tmp/wuzz-follow-p0-go-cache go vet ./...`: PASS.
  Dari root, `GOCACHE=/tmp/wuzz-follow-p0-go-cache bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`:
  PASS=10 WARN=1 FAIL=0 termasuk vet. govulncheck tidak tersedia.
- `cd backend && GOCACHE=/tmp/wuzz-follow-p0-go-cache go build -o /tmp/wuzz-follow-p1-migrate ./cmd/follow-contact-migrate`:
  PASS. Smoke binary memakai `-driver sqlite|postgres -action schema`, lalu
  `-action backfill -tenant default -batch 1` dua kali pada salinan sintetis lokal:
  PASS, dua arah accepted, tiga phase completed dan DM satu arah. Fixture smoke
  sementara `/tmp/wuzz-follow-p1-cli-fixture.sql`; fixture lengkap yang permanen
  ada pada test Go. Bukan pengujian terhadap database aplikasi milik pengguna.
- Build web standar `cd frontend && npm run build`: gagal pada CLI TypeScript
  `Could not parse output from TypeScript's --showConfig` seperti P0. Workaround
  `node /tmp/wuzz-follow-p0-next-build.cjs` PASS pemeriksaan tipe dan prerender
  26 halaman tanpa mengabaikan error; isi wrapper ada di serah terima P0.
- `cmp docs/openapi.yaml backend/internal/api/openapi.yaml`: PASS.
  `git diff --check`: PASS. Tidak ada kode frontend/mobile diubah.
- Cleanup: database smoke PostgreSQL sintetis dihapus, cluster uji dihentikan
  dengan pg_ctl (`server stopped`; status berikutnya `no server running`).
  Tidak ada server Go/Next development dijalankan.
- Akses loopback PostgreSQL/httptest memerlukan eksekusi di luar sandbox dan
  disetujui auto-review. Tidak mengakses layanan atau data produksi.
- Log sementara: `/tmp/wuzz-follow-p1-go-full.log`,
  `/tmp/wuzz-follow-p1-go-final.log`, `/tmp/wuzz-follow-p1-race-final.log`,
  `/tmp/wuzz-follow-p1-pg-targeted.log`, `/tmp/wuzz-follow-p1-security.log`,
  `/tmp/wuzz-follow-p1-vet-final.log`, `/tmp/wuzz-follow-p1-web-build.log`,
  `/tmp/wuzz-follow-p1-web-api-build.log`. Hasil penting dipertahankan di sini;
  file /tmp bukan sumber dokumentasi permanen.

**Belum diverifikasi:** staging/dataset historis representatif, biaya DDL/index pada
volume produksi, distribusi privasi nyata, durasi pause, delta legacy, cutover dan
recovery staging, enforcement P2–P4, APK/browser dua akun, push, serta perangkat.
Tidak ada kode mobile yang diubah. Tidak ada kontrak API yang berubah sehingga
referensi API dan kedua salinan OpenAPI tidak perlu diedit.

**Paket berikutnya:** P2 pada penugasan terpisah; P1 lulus lokal. Gunakan ID baru setiap permintaan,
enum independen, arsip bukan permintaan aktif, serta dua indeks arah ini. P2/P3
wajib membuat block–follow–send/revoke atomik; lock batch migrasi bukan lock domain
runtime. P7 wajib menyediakan gate/pause writer dan rekonsiliasi delta; runner P1
tidak menyatakan siap aktivasi. Jangan melanjutkan P2 dalam sesi P1 ini.

Instruksi deployment backend yang diwajibkan repo untuk tahap rilis terpisah:
`ssh deploy@<VPS_IP> ./deploy-chat.sh`. **Tidak dieksekusi dan bukan instruksi
men-deploy P1 sekarang**; seluruh rangkaian fitur dan gate masih belum siap.
