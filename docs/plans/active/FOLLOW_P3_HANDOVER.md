# P3 — DM, pencabutan izin, dan clear sendiri

Tanggal: 24–25 Desember 2026. Branch `dev`, baseline `ae9f67c`.
Status: **LULUS LOKAL — tes saja**, SQLite dan PostgreSQL 16 sintetis.
Dependensi P0–P2 lulus lokal dan seluruh perubahan awalnya dipertahankan.
Hanya P3 dikerjakan; P4–P7 belum. Tidak ada commit, push, deploy, rilis, APK,
atau migrasi produksi. Gate aplikasi tetap tertutup.

## File dan kontrak

Path relatif root repo:

| File | Perubahan P3 |
|---|---|
| `backend/internal/store/dm_contact_policy.go` | Validasi tenant/room/anggota hidup, lock akun dan room terurut, evaluasi DM shared, insert + izin atomik, revoke, clear, typing dan invalidasi sesudah commit. |
| `backend/internal/store/sql.go` | Save/SaveWithResult memakai transaksi P3 saat aktif; insert reusable dengan retry scope; forward batch atomik, tenant eksplisit dan dedup room. Event server tidak memberi izin. |
| `backend/internal/store/store.go` | TenantID internal pada StoredMessage, tidak menerima field JSON dari klien. |
| `backend/internal/store/memory.go` | Duplikat juga memvalidasi room dan pengirim; sejalan dengan SQL setelah cache fast path dihapus. |
| `backend/internal/store/user_store.go` | Pencarian DM existing mensyaratkan tepat dua anggota, atau satu untuk self-chat; memperbaiki self-chat yang dapat memilih room dengan peer. |
| `backend/internal/messaging/contact_policy.go`, `service.go`, `infra/sql_repository.go` | Repository opsional untuk staged cutover; operasi revoke/clear via service; forwarding dan SaveIncomingMessage meneruskan tenant dari konteks tepercaya. |
| `backend/internal/ws/{client,hub,message,contact_policy}.go` | Hapus ACK dari cache ID tanpa scope; tenant ke store; typing segar; code ACK error; field event clear; fallback BroadcastRoom menyimpan sebelum fanout/push/broker dan berhenti pada error/duplikat. |
| `backend/internal/api/chat_contact_policy.go`, `chat_handler.go` | Dispatch suffix revoke, auth/tenant dari sesi, error generik, clear tetap aksi terpisah, forward dengan tenant, guard start DM memakai status follow ketika gate aktif. |
| `backend/internal/app/{wire,router}.go` | Route prefix tambahan tanpa menimpa clear/pin/unpin, notifier NotifyUsers bertenant/broker, ConfigureDMContactPolicy(false,…). |
| `backend/internal/connection/dm_contact_{integration,http}_test.go` | SQLite/PostgreSQL: lifecycle, history, tenant, policy, rollback, forward, HTTP, send–revoke–block dan retry. |
| `backend/internal/ws/dm_contact_policy_test.go` | Socket terkoneksi, typing, retry lintas sender, opaque payload, penolakan sebelum fanout/broker/push, fallback DB failure. |
| `backend/internal/app/dm_contact_routes_test.go` | JWT/gate suffix, unknown route dan rute clear/pin/unpin existing. |
| `docs/BACKEND_API.md`, `docs/openapi.yaml`, `backend/internal/api/openapi.yaml` | Endpoint revoke, clear/event, error dan atomisitas forward. Dua OpenAPI wajib identik. |

Dokumen sinkron: `docs/domains/MESSAGING_CHAT.md`,
`docs/domains/USER_CONNECTIONS.md`, `docs/context/BACKEND.md`,
`docs/ARCHITECTURE.md` (peta implementasi; tanpa DDL baru), `docs/OPERATIONS.md`,
`docs/PROGRESS.md`, `docs/progress/BACKEND.md`, `docs/PROJECT_STATE.md`,
`docs/ROADMAP.md`, `docs/plans/active/README.md`,
`docs/plans/active/FOLLOW_RELATIONSHIPS_AND_CONTACT_PRIVACY.md`,
`docs/plans/active/FOLLOW_IMPLEMENTATION_RUNBOOK.md`, `PROMPT.md`, serta
API/kedua OpenAPI dan handover ini. Rencana monetisasi
ditinjau: tidak mengubah Free/Pro, kuota berbayar, hadiah, ledger, iklan/feed,
Nearby atau lokasi. Tidak ada kode klien web/mobile atau skema baru di P3.

## Perilaku dan protokol transaksi

1. Discovery di luar transaksi hanya memperoleh ID akun/room untuk urutan lock.
   Akun unik diurutkan melalui `store.LockContactUsers`, lalu room diurutkan dan
   di-lock pada PostgreSQL. SQLite mengambil writer lock sebelum snapshot read.
   Transaksi membaca ulang dan membandingkan tenant, tipe dan membership; akun
   hilang/tombstone, anggota asing, room tidak sah atau berubah ditolak.
2. Untuk pesan baru, blokir diperiksa sebelum izin masuk penerima. `allowed`
   melewati aturan pembuka; `unopened|revoked` memakai enum DM terkini dan
   evaluator `shared/contactpolicy.Allows`. Follower berarti pengirim mengikuti
   penerima accepted; pending tidak cukup. Preferensi NULL/invalid gagal tertutup.
3. Room baru tanpa bukti pesan anggota dan kedua izin unopened membuka dua arah
   bersama insert pertama. Event server tidak menjadi bukti dan tidak membuka.
   Pesan anggota historis, termasuk deleted/hidden, mencegah perlakuan room baru.
   Room dengan keputusan atau bukti historis hanya membuka izin masuk pengirim;
   pesan ke penerima revoked yang lolos aturan tidak memulihkan izin penerima.
4. Retry ID/room/pengirim yang sudah tersimpan, setelah validasi tenant/anggota,
   tidak mengevaluasi ulang sebagai kontak baru dan tidak memulihkan izin,
   menerbitkan event, broadcast atau push. Benturan scope → MESSAGE_SCOPE_CONFLICT.
   Cache TTL WS tidak dapat memberi ACK sendiri. Ini juga memperketat scope
   duplikat SQL/memory ketika gate belum aktif.
5. Forward aktif mengumpulkan seluruh room tujuan dan sumber dalam transaksi
   yang sama. Sumber harus masih terlihat menurut clear/deletion pemanggil.
   Satu tujuan gagal berarti seluruh insert/izin rollback; tidak ada broadcast
   parsial. Room tujuan berulang hanya sekali. Adapter membawa tenant sesi;
   pemanggil store internal lama yang tidak membawa tenant memakai tenant akun
   aktor, lalu tetap memvalidasi semua room/anggota. Actor ID pada API internal
   harus berasal dari identitas tepercaya, bukan payload pengguna.
6. Revoke hanya izin masuk aktor dalam DM valid dua anggota; tidak berlaku pada
   grup/self-chat. Retry revoked idempoten tanpa event tambahan. Pesan baru sah
   dari pemilik yang mencabut dapat memulihkannya; retry pesan lama tidak bisa.
   Block P2 tetap revoke dua arah dalam transaksi yang memakai lock akun sama.
7. Clear aktif hanya memperbarui cutoff pemilik. List/history existing memakai
   cutoff tersebut. Pesan aktif mendapat waktu persistensi server setelah lock,
   sehingga send yang diserialisasi setelah clear terlihat walau timestamp input
   lama. Waktu wire WS tetap waktu server saat penerimaan; cutoff/history memakai
   waktu persistensi DB. Event clear membawa cutoff otoritatif.
8. Typing hanya bila izin masuk peer allowed (dan tidak blocked); aturan pembuka
   saja belum cukup. Check dilakukan segar sebelum fanout, tanpa mengubah izin.
   Ini event best effort; tidak ada jaminan menarik paket ephemeral yang sudah
   lolos check sebelum mutasi berikutnya. Grup mempertahankan perilaku existing.
9. Insert/revoke/clear menginvalidasi sesudah commit. Pembukaan dua arah
   mendeduplikasi invalidasi per penerima/room. Revoke/open mengirim
   contact_policy_changed kepada kedua pihak dengan peer relatif; clear mengirim
   conversation_cleared + room + cleared_at hanya perangkat pemilik.
   NotifyUsers existing membawa tenant dan broker. Tidak ada outbox/push baru.
10. Fallback Hub yang belum memakai SkipPersist harus sukses menyimpan sebelum
    fanout lokal, publish broker atau push. Save gagal/duplikat tidak meneruskan.
    WS/forward yang sudah commit tetap memakai SkipPersist internal.

Keputusan linear saat commit menentukan send yang beradu dengan revoke/block.
Pesan yang berhasil commit lebih dulu dapat selesai dikirim sesudah invalidasi;
mutasi berikutnya tidak menarik kembali pesan yang sudah sah tersimpan.
Lampiran/ciphertext/reply, edit, receipt, delete dan grup memakai kontrak existing,
dan tidak mendapat jalur pembukaan izin tambahan.

## API untuk paket klien

```text
DELETE /api/conversations/{id}/reply-permission  (tanpa body) -> 204
DELETE /api/conversations?id={id}                            -> 200 bentuk sukses lama
POST   /api/conversations/clear                             -> 200 bentuk sukses lama
```

Revoke tanpa sesi → 401, nonmember/tenant lain/missing/group/self/malformed →
404 NOT_FOUND, metode salah → 405, gate tertutup/gagal verifikasi → 503
CONTACT_POLICY_UNAVAILABLE. Riwayat tetap; field izin arah lain tetap.

```json
{"type":"contact_policy_changed","room":"dm_default_A_B","target_user_id":"B","tenant_id":"default"}
{"type":"conversation_cleared","room":"dm_default_A_B","cleared_at":"2026-12-25T00:00:00Z","tenant_id":"default"}
{"type":"ack","request_id":"request-1","status":"error","code":"CONTACT_RESTRICTED","content":"Kontak tidak tersedia"}
```

Code ACK store: CONTACT_RESTRICTED / NOT_FOUND / MESSAGE_SCOPE_CONFLICT /
CONTACT_POLICY_UNAVAILABLE. Guard room lama dapat menolak sebelum store.
Klien lama mengabaikan field/event baru; P5/P6 harus menangani invalidasi dan
rekonsiliasi saat fokus/resume. Keputusan server tidak bergantung cache klien.

## Verifikasi

Dari `backend/`:

```bash
GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...
PG_TEST_ADMIN_DSN='postgres://bms-del112@127.0.0.1:54329/postgres?sslmode=disable' GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -race -v ./internal/connection ./internal/ws ./internal/app ./internal/store -run 'Test(DMContact|Follow|ContactPolicy|MapLegacyContact)' -count=1
```

- Suite lengkap **PASS, 32 paket bertes**. Groq live/Redis integration SKIP;
  PostgreSQL opsional pada suite tanpa DSN dibuktikan lewat race suite terpisah.
- Race suite **PASS, 4 paket / 20 metode**: enam metode integration P3 pada
  connection masing-masing SQLite **dan** PostgreSQL; dua WS dan satu router
  P3; enam metode P2 (termasuk evaluator), serta lima metode regresi P1 store.
- Bukti mencakup first-message, private-everyone room tanpa hak DM dari room,
  pending/accepted followers, NULL fail-closed, historical one-way/deleted,
  owner restore versus retry, clear/list/history dan timestamp input lama,
  attachment dan server event, self/group, edit/receipt/delete tanpa perubahan
  izin, tenant/member/tombstone, HTTP gate dan suffix exact, scope conflict,
  rollback insert/revoke tanpa notifikasi, forward multiroom all-or-nothing,
  sumber clear, delapan balapan send–revoke dan delapan send–block per driver,
  serta dua retry serentak dengan tepat satu insert. Suite WS memakai spy
  dispatcher push dan broker; ini bukan pengiriman FCM/Redis/perangkat nyata.
- PostgreSQL 16 sintetis memakai `/tmp/wuzz-follow-p1-pg`, port 54329; database
  unik per tes dibuat/dihapus oleh pgtest. ProductionShape menyamakan metadata
  JSONB. Tidak memakai koneksi aplikasi/produksi. Cara memulai ulang cluster ada
  di [serah terima P1](FOLLOW_P1_HANDOVER.md).

Dari root:

```bash
GOCACHE=/tmp/wuzz-follow-p0-go-cache bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
cmp docs/openapi.yaml backend/internal/api/openapi.yaml
git diff --check
```

Scan **PASS=10 WARN=1 FAIL=0**, termasuk `go vet ./...`. WARN existing nama
tracked `mobile/google-services.json`; isinya tidak dibaca. govulncheck tidak
tersedia. OpenAPI identik, YAML unique keys dan **345 referensi lokal / 139 path
PASS** (pemeriksaan offline, bukan validator OpenAPI eksternal). Whitespace PASS.

Dari `frontend/`:

```bash
npx tsc --noEmit
npm run build
node /tmp/wuzz-follow-p0-next-build.cjs
```

TypeScript **PASS**. Build CLI standar **gagal** pada TypeScript --showConfig,
sama seperti P0–P2. Workaround API TypeScript P0 **PASS pemeriksaan tipe dan
prerender 26 halaman**, tanpa skip error. Reproduksi jika helper /tmp sudah hilang:

```bash
node <<'JS'
const path = require('path');
const root = process.cwd();
require(path.join(root, 'node_modules/next/dist/server/config-shared')).defaultConfig.experimental.useTypeScriptCli = false;
process.argv = [process.argv[0], path.join(root, 'node_modules/next/dist/bin/next'), 'build'];
require(path.join(root, 'node_modules/next/dist/bin/next'));
JS
```

Dari `mobile/` (regresi sesuai skill, tanpa mengubah kode mobile/P5):

```bash
npx tsc --noEmit
npm run test:unit
```

Keduanya **PASS**, tes unit **63/63 berkas**. Tidak ada build APK atau uji browser.

Percobaan regresi awal di sandbox gagal membuka loopback httptest/PostgreSQL;
ulangan di luar sandbox disetujui auto-review. Tes awal juga menemukan bug
pencarian self-chat existing dan dua masalah fixture (unblock sebelum ada block,
dan update tenant user yang masih direferensikan composite FK PostgreSQL).
Implementasi/fixture diperbaiki, lalu suite final diulang. Tidak ada penolakan
auto-review atau akses produksi.

Log akhir lokal: `/tmp/wuzz-follow-p3-go-verified.log`,
`/tmp/wuzz-follow-p3-race-verified.log`, `/tmp/wuzz-follow-p3-security-verified.log`,
`/tmp/wuzz-follow-p3-web-build.log`, `/tmp/wuzz-follow-p3-web-api-build.log`,
`/tmp/wuzz-follow-p3-web-tsc.log`, `/tmp/wuzz-follow-p3-mobile-tsc.log`,
`/tmp/wuzz-follow-p3-mobile-unit.log`. Fakta permanen ada di handover, bukan /tmp.

Cleanup: `pg_ctl -D /tmp/wuzz-follow-p1-pg -m fast stop` berhasil
(`server stopped`); pemeriksaan status memastikan `no server running`.
Database fixture dihapus oleh pgtest. Tidak ada server Go/Next development
dijalankan. Server httptest ditutup oleh cleanup tes. Branch akhir tetap dev,
HEAD ae9f67c, perubahan awal P0–P2 dan tambahan P3 belum commit.

## Gate, batas dan paket berikutnya

`FollowHandler.Ready=false` tetap; `ConfigureDMContactPolicy(false, notifier)`
baru juga eksplisit di wiring. P3 **bukan aktivasi fitur**. Jangan mengubah salah
satu gate saja: P7 bertanggung jawab atas schema/ledger readiness, pause writer,
delta historis, satu writer, kompatibilitas/proyeksi legacy, query game mutual,
kapabilitas dan cutover/rollback serentak. Jalur call/offer masih tugas P4.

Belum diverifikasi: staging/data historis dan volume akun ramai, biaya lock/query
plan, latensi kontensi PostgreSQL nyata, Redis/fanout lintas node nyata, perangkat
web/APK dua akun, composer klien, push/dering nyata, offer P4, readiness/delta dan
cutover/rollback P7. Event tidak memakai durable outbox. Build web CLI standar
masih terhalang masalah --showConfig yang telah dicatat P0–P2.

**Paket berikutnya P4**, setelah penugasan terpisah. P5/P6 masih menunggu P4.
Gunakan evaluator dan urutan lock P2/P3; persiapan room panggilan tidak boleh
menulis reply_permission. Pertahankan gate tertutup.

Instruksi deployment backend repo untuk tahap terpisah setelah cutover siap:
`ssh deploy@<VPS_IP> ./deploy-chat.sh`. Tidak dieksekusi; bukan instruksi deploy
implementasi parsial ini sekarang.
