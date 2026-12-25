# P4 — Kebijakan telepon dan persiapan panggilan dari profil

**Status: LULUS LOKAL — tes saja, 25 Desember 2026.** Branch `dev`, baseline
`ae9f67c`. Dependensi P2 lulus lokal; perubahan awal P0–P3 dipertahankan.
Hanya P4 dikerjakan. P5–P7 belum. Tidak ada commit, push, deploy, rilis, APK,
migrasi produksi atau aktivasi fitur.

## File dan kontrak

Path kode relatif terhadap root repo:

| File | Perubahan P4 |
| --- | --- |
| `backend/internal/connection/call_policy.go` | CallRepository, CallService.Prepare dan IsCallAllowed; sanitasi kode error, tenant eksplisit, larangan self-call. |
| `backend/internal/connection/infra/call_policy.go` | Prepare/otorisasi SQL atomik, lock akun lalu room, validasi live user/tenant/direct/pasangan; evaluator call terpisah DM. |
| `backend/internal/connection/service.go` | PrivacyCallChecker.ConfigureContactPolicy(service,enabled), startup-only; legacy tetap dipakai saat false. Nil service saat enabled gagal tertutup. |
| `backend/internal/api/call_handler.go` | POST prepare, gate, JWT, batas body 1024 byte, validasi field, limit tenant/akun dan no-store. |
| `backend/internal/ws/call_policy.go` | Guard offer di hub, timeout lookup 5 detik, call_reject hanya ke soket pemrakarsa. |
| `backend/internal/ws/client.go`, `hub.go` | Pindah enforcement offer ke BroadcastRoom sebelum seluruh side effect; kegagalan keanggotaan offer memberi NOT_FOUND yang dapat ditangani caller. |
| `backend/internal/app/wire.go`, `router.go` | Rute exact prepare dan DI CallService/handler; Ready=false, ConfigureContactPolicy(service,false). Rute ICE tidak tertimpa. |
| `backend/internal/connection/call_policy_integration_test.go`, `call_policy_http_test.go` | Matriks, isolasi, prepare/recheck, rollback, race, gate, HTTP, tenant non-default dan ID room panjang pada SQLite/PostgreSQL. |
| `backend/internal/ws/call_policy_test.go` | Dua perangkat penerima, tenant lain, spy push/broker, producer raw, perubahan sesudah prepare, SDP dan lifecycle sesi. SQLite/PostgreSQL. |
| `backend/internal/app/call_policy_routes_test.go` | JWT, gate handler nil dan rute ICE existing. |
| `docs/BACKEND_API.md`, kedua OpenAPI | Endpoint prepare, error dan kontrak penolakan offer. OpenAPI identik. |

Dokumen tersinkron: domain `WEBRTC_CALLING`/`USER_CONNECTIONS`, konteks backend,
`SECURITY_AND_PERFORMANCE`, `OPERATIONS`, progres umum/backend, status produk,
roadmap, primer `PROMPT.md`, indeks/rencana aktif/runbook dan handover ini.
Tidak ada skema baru, perubahan audio, kode klien web/mobile atau kuota monetisasi.

## Aturan otorisasi dan transaksi

1. **Empat aturan penerima.** `everyone` menerima semua akun sah yang tidak
   blocked; `friends` memerlukan mutual accepted; `followers` memerlukan
   accepted dari caller ke penerima; `nobody` menolak semua panggilan masuk.
   Pending dan reverse-only tidak memenuhi followers. Blokir dua arah menang
   atas semua aturan. NULL/enum invalid dan error DB gagal tertutup.
2. **Independen.** Toggle akun privat, DM privacy, reply_permission dan pengaturan
   masuk caller tidak menentukan hak call. Pemilik nobody dapat menelepon target
   yang mengizinkan. DM allowed tidak memberi izin call; DM revoked tidak
   menghalangi call yang diizinkan target. Bahkan NULL kolom DM tidak dipakai
   sebagai sumber izin call.
3. **Prepare.** Transaksi mengunci akun unik leksikografis via LockContactUsers,
   memvalidasi kedua akun/tenant/tombstone lalu memeriksa call policy. Pakai room
   direct dua anggota existing, atau insert conversation+anggota secara atomik
   dengan ID deterministik SQLUserStore (termasuk fallback hash panjang).
   Anggota baru tetap unopened. Tidak menyentuh izin existing, clear, history,
   follow atau pesan; tidak mengirim undangan/push. Benturan ID dengan room
   malformed/tenant/type/pasangan lain ditolak tanpa menambah anggota.
4. **Offer.** Discovery DB hanya mengambil calon peer untuk lock. Transaksi
   mengunci akun sebelum lock room, memvalidasi ulang tenant, type direct, tepat
   dua anggota, caller dan peer hidup, lalu memeriksa block/follow/call_privacy.
   Peer tidak dihitung dari ID room atau cache hubungan klien/hub.
5. **Batas keputusan.** Otorisasi transaksi adalah titik keputusan offer baru;
   mutasi privasi/follow/block/erasure memakai lock akun P2 yang sama. Setelah
   sukses, hub baru membuat activeCalls, fanout lokal, menjadwalkan push existing
   dan memublikasikan broker. Ini juga menutup producer BroadcastRoom langsung.
   Perubahan yang commit sebelum pemeriksaan akan ditegakkan, termasuk antara
   prepare dan offer; perubahan setelah offer diterima tidak menarik paket/push
   yang sudah dijadwalkan. Tidak ada outbox atau jaminan pembatalan notifikasi
   yang telah diterima provider/perangkat.
6. **Penolakan.** Call_reject langsung ke soket pemrakarsa, ID dan room dari
   offer; code umum tanpa detail privacy/block. Tidak lewat BroadcastRoom,
   sehingga tidak membentuk/mengganti sesi, SDP pending, fanout, broker, push
   incoming ataupun cancellation untuk penerima. Lookup gagal juga ditolak.
7. **Lifecycle existing.** Answer/ICE/end dan identitas sesi dipertahankan;
   perubahan pengaturan tidak memutus offer yang sudah diterima atau sesi
   answered. Penolakan offer berikutnya tidak menimpa sesi lama. Pemulihan SDP
   cold-start tetap replay offer sesi existing, bukan otorisasi call baru.
   Penyimpanan activeCalls tetap node-local seperti sebelum P4.

## API untuk P5/P6

```http
POST /api/calls/prepare
Authorization: Bearer <session>
Content-Type: application/json

{"target_user_id":"B"}
```

Sukses `200 {"room_id":"dm_…"}`, `Cache-Control: no-store`. Klien memakai room
ini untuk alur signaling existing, dan tetap menangani penolakan offer.
Jangan memanggil StartDirectChat sebagai prasyarat call dari profil dan jangan
memproyeksikan call dari can_send_dm/cache teman. UI implementasi menjadi P5/P6.

| Status | Kode/perilaku |
| --- | --- |
| 400 | INVALID_ARGUMENT: JSON/field/target tidak sah, self, body >1024 byte atau dokumen tambahan. |
| 401 | Sesi wajib. |
| 403 | CONTACT_RESTRICTED, alasan umum `Kontak tidak tersedia`. |
| 404 | NOT_FOUND: akun hilang/tombstone/lintas tenant atau benturan room invalid. |
| 405 | Allow: POST. |
| 429 | RATE_LIMITED + Retry-After; default wiring 20/menit per tenant/akun. |
| 503 | CONTACT_POLICY_UNAVAILABLE: gate, NULL atau kegagalan lookup/transaksi. |

Penolakan offer baru (hanya socket caller):

```json
{"id":"offer-id","type":"call_reject","room":"dm_…","from":"server","code":"CONTACT_RESTRICTED","content":"Kontak tidak tersedia"}
```

Kode lain `NOT_FOUND` dan `CONTACT_POLICY_UNAVAILABLE`. Tenant dan timestamp
server tetap ada pada wire. Limit signaling existing 30/5 detik per koneksi.

## Verifikasi yang dapat diulang

Dari `backend/`:

```bash
GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...
PG_TEST_ADMIN_DSN='postgres://bms-del112@127.0.0.1:54329/postgres?sslmode=disable' GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -race -v ./internal/connection ./internal/ws ./internal/app ./internal/store -run 'Test(CallContact|DMContact|Follow|ContactPolicy|MapLegacyContact)' -count=1
```

- Suite backend penuh PASS, 32 paket bertes. Groq live/Redis integration SKIP;
  suite penuh tanpa DSN men-skip PG opsional, ditutup race suite dengan DSN lokal.
- Race suite PASS, 4 paket / 30 metode: 10 metode baru P4 dan regresi P1–P3.
  Tujuh metode domain/HTTP P4 dan satu metode socket dijalankan masing-masing
  SQLite/PostgreSQL; gate checker/router SQLite/tanpa DB tambahan.
- Matriks 4 aturan × 5 hubungan (none/pending/reverse/follower/mutual), akun
  privat, caller nobody, DM blocked/allowed/revoked/NULL, prepare tanpa hak DM,
  perubahan sesudah prepare, blokir dua arah, tenant/nonmember/type/self/
  three-member/tombstone/NULL/error DB, tenant non-default, fallback hash panjang,
  prepare serentak, rollback insert dan 8 race offer–privacy + 8 offer–block
  per driver. HTTP mencakup JWT/gate/JSON/ukuran/field/rate/status umum.
- Socket: penolakan tidak menjangkau kedua perangkat target, tenant lain,
  broker, atau dispatcher push; producer raw juga diperiksa. Sukses mempertahankan
  ID/SDP, pemulihan stripped SDP, answer/ICE dan sesi answered saat privacy berubah.
  Ini spy dispatcher existing, bukan pengiriman FCM/web push/Redis nyata.

PostgreSQL 16 fixture sintetis port **54329**, direktori `/tmp/wuzz-follow-p1-pg`;
pgtest membuat/menghapus DB unik per tes dan ProductionShape memakai metadata
JSONB. Tidak membaca kredensial/koneksi aplikasi. Perintah start ada di
[P1](FOLLOW_P1_HANDOVER.md#perintah-lokal-yang-dapat-diulang).

Dari root:

```bash
GOCACHE=/tmp/wuzz-follow-p0-go-cache bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
cmp docs/openapi.yaml backend/internal/api/openapi.yaml
git diff --check
```

Scan PASS=10 WARN=1 FAIL=0, termasuk go vet. WARN existing nama tracked
`mobile/google-services.json`; isi tidak dibaca. Govulncheck tidak terpasang.
YAML unique keys, 350 referensi lokal/140 path PASS secara offline; bukan validator
OpenAPI eksternal. Kedua salinan dan whitespace PASS.

Dari `frontend/`: `npx tsc --noEmit` PASS; `npm run build` masih gagal existing
`Could not parse output from TypeScript's --showConfig`. Wrapper API TypeScript
P0 di bawah PASS pemeriksaan tipe dan prerender 26 halaman, tanpa skip error:

```bash
node <<'JS'
const path = require('path');
const root = process.cwd();
require(path.join(root, 'node_modules/next/dist/server/config-shared')).defaultConfig.experimental.useTypeScriptCli = false;
process.argv = [process.argv[0], path.join(root, 'node_modules/next/dist/bin/next'), 'build'];
require(path.join(root, 'node_modules/next/dist/bin/next'));
JS
```

Dari `mobile/`: `npx tsc --noEmit` PASS; `npm run test:unit` PASS 63/63 berkas.
Regresi klien sesuai skill; tidak mengerjakan P5/P6 atau build APK/browser.

Tes awal di sandbox gagal socket httptest; ulangan luar sandbox diizinkan
auto-review. Fixture awal memakai keputusan review `approve` (kontraknya accept),
joined_at kosong, serta tiga probe perangkat melewati limit dua perangkat;
fixture diperbaiki. Ulangan suite penuh pertama bertepatan dengan pembaruan
OpenAPI sehingga embed lama berbeda dari dokumen saat tes; kedua salinan kemudian
disamakan dan suite final diulang. Tidak ada penolakan auto-review.

Log sementara: `/tmp/wuzz-follow-p4-go-final.log`,
`/tmp/wuzz-follow-p4-race-final.log`, `/tmp/wuzz-follow-p4-security.log`,
`/tmp/wuzz-follow-p4-web-build.log`, `/tmp/wuzz-follow-p4-web-api-build.log`,
`/tmp/wuzz-follow-p4-web-tsc.log`, `/tmp/wuzz-follow-p4-mobile-tsc.log`, dan
`/tmp/wuzz-follow-p4-mobile-unit.log`. Bukti permanen diringkas di dokumen ini.

## Gate, pekerjaan tersisa dan paket berikutnya

**Gate tetap tertutup.** Wire `CallHandler.Ready=false`,
`PrivacyCallChecker.ConfigureContactPolicy(service,false)`, P2 Ready=false,
dan P3 ConfigureDMContactPolicy(false,…). Jangan membuka satu gate sendiri.
P7 harus mengoordinasikan readiness data/backfill/delta, proyeksi legacy,
kompatibilitas sesi lama/baru, cutover dan rollback yang mempertahankan block/
revoked/nobody. P4 tidak mengubah preferensi pengguna atau menjalankan backfill.

Belum diuji: staging/data historis/volume dan latensi lock representatif, browser/
APK dua akun, FCM/web push/Redis sungguhan, audio di perangkat, dan lifecycle
lintas node. Notifikasi memakai dispatcher existing; tidak ada audio baru.

**Berikutnya P5**, setelah penugasan terpisah (P6 juga memenuhi dependensi P2–P4).
Gunakan prepare untuk call profil, status server sebagai otoritas, dan tangani
call_reject berserta code/ID/room. P5/P6 wajib memisahkan can_call dari izin DM
serta melakukan refresh saat fokus/resume/mutasi. P7 menunggu keduanya.

Referensi deploy backend hanya untuk otorisasi terpisah di masa depan:
`ssh deploy@<VPS_IP> ./deploy-chat.sh`. Tidak dijalankan dalam paket ini dan
belum menjadi rekomendasi cutover/rilis.

Cleanup: PostgreSQL fixture dihentikan setelah verifikasi dengan pg_ctl;
port 54329 dipastikan tidak mendengarkan. Tidak ada server development Go/Next
dijalankan; server httptest ditutup cleanup tes. Branch akhir tetap `dev`,
HEAD `ae9f67c`, seluruh perubahan P0–P4 belum commit.
