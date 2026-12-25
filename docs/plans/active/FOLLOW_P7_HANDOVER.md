# P7 — Kompatibilitas, simulasi cutover dan verifikasi rilis

## Status produksi dan rilis Android

**26 Desember 2026.** Follow dan aturan DM/telepon aktif di produksi. Backend
VPS sehat pada `fbfbf62`. AAB Android `1.53.1 (88)` dibangun dari `main`
`6c12c64`, tersedia di Internal Testing, dan diajukan ke Production dengan
rollout 100% untuk Indonesia, Malaysia, Singapura, dan Thailand. Pemeriksaan
terakhir di Console menunjukkan proses review dengan Managed publishing aktif.
Untuk pencatatan, persetujuan Google diasumsikan sesuai arahan pengguna.
Ketersediaan build 88 bagi pengguna umum masih perlu diverifikasi.

### Cutover 25 Desember

- Operator membuat dan memeriksa arsip backup online dan offline skema `public`
  di PostgreSQL Supabase. Maintenance Penuh Nginx aktif saat backend berhenti.
- Preflight pada seal `paused` mencatat satu tenant, 90 akun, 19 relasi, dan 68 DM.
  Seluruh fase selesai dengan `source_unchanged=true`, `incomplete_phases=0`,
  dan `unmapped_users=0`. Sumber mencatat 257 keanggotaan, 3.199 pesan, dan
  118 room.
- Backfill membuat 24 arah follow dari 12 pasangan pertemanan lama. Enam
  permintaan lama diarsipkan dan satu pasangan invalid dilewati. Hasil ledger
  DM mencatat 83 izin balas dan 31 arah yang belum terbuka. Sebelas room
  dilewati karena keanggotaan invalid dan pemeriksaan menemukan nol pesan
  dari nonanggota.
- Seal diaktifkan, backend dinyalakan kembali, dan flag Maintenance Penuh
  dilepas. Pemeriksaan produksi mengembalikan `follow_contact_enabled=true`
  dan `contact_policy_enforced=true`.

### Bukti perangkat dan operasional

- APK utama `com.wuzzchat.mobile` build 87 tanpa bump diuji di RMX3506 dengan
  backend produksi. Profil Semantic menampilkan 6 follower dan status Teman.
  Unfollow menurunkan angka ke 5 serta membatasi telepon. Setelah permintaan
  follow privat disetujui, angka kembali ke 6, status Teman pulih, dan aksi
  telepon tersedia. Panggilan nyata ke Semantic tersambung dalam uji sebelum
  aktivasi Follow dan Maintenance Fitur.
- Popup Maintenance Penuh tampil dari HTTP 503, mengikuti `Retry-After` 60 detik,
  lalu tertutup otomatis ketika API kembali siap. Dashboard Maintenance dan
  controller VPS kemudian dipasang. Mode yang terverifikasi pada 26 Desember
  adalah **Maintenance Fitur**, dengan dua akun uji dalam whitelist. HP penguji
  dapat membuka chat melalui API dan WebSocket, sedangkan permintaan config
  umum mendapat HTTP 503 `MAINTENANCE_MODE`. Uji itu mencakup akses chat dan
  composer, dengan pengiriman pesan dan panggilan dalam mode ini masih terbuka.
  [Operasi Maintenance](../../OPERATIONS.md#dashboard-maintenance).
- APK 87 tanpa bump dari source build 88 memverifikasi bahwa banner penolakan
  sementara hilang pada tiga kali pembukaan chat. Profil yang dibuka dari
  header chat memakai satu permintaan profil dan mengambil status Follow
  secara paralel. TypeScript dan 70 tes unit mobile lulus.
- Bukti di bawah mengarsipkan simulasi pra-cutover. Uji FCM produksi,
  background atau layar terkunci, matriks lintas versi di dua HP dan recovery
  pada lingkungan representatif masih terbuka. Versi minimum menunggu
  konfirmasi bahwa build rilis tersedia di Google Play.

## Riwayat deploy dalam mode legacy — 25 Desember 2026

Sebelum cutover, backend `41e3e2b` berjalan sehat di VPS tanpa restart.
Maintenance manual mengembalikan HTTP 503 ketika aktif. Setelah flag
dilepas, HTTPS health kembali 200, rute terlindungi tanpa sesi memberi
401, dan kedua flag kontak masih false.

- APK utama `1.50.0 (84)` pada RMX3506 berhasil menyegarkan daftar chat dan
  menyambung media WebRTC saat panggilan uji ke Semantic.
- APK utama `1.51.0 (85)` dari build tanpa bump lulus pemasangan di tempat,
  cold start, dan pembacaan riwayat. Pengguna di HP penerima mengonfirmasi
  panggilan ulang tersambung. Otomasi UI pemanggil hanya menangkap proses
  panggil hingga kembali ke chat.
- Satu DM sintetis dikirim. Login ulang Google memberi HTTP 200 dan riwayat
  pada APK pengirim menampilkan kembali teks DM tersebut. Penerimaan pesan
  pada HP lawan belum dikonfirmasi.
- APK QA terpisah build 85 dengan gate Follow dipaksa aktif lulus cek versi,
  tanda tangan, dan kesamaan bundle antar-ABI. APK tersebut tidak dipasang.
  Uji APK utama memakai alur legacy karena server belum mengaktifkan Follow.

## Riwayat verifikasi lokal pra-cutover

Catatan di bawah berasal dari 25 Desember 2026 saat pekerjaan masih berada di
`dev` dan produksi belum diaktifkan. APK QA fixture pada RMX3506 bersama CLI
lulus uji follow, DM E2EE, clear dan revoke, kebijakan telepon, serta restart
recovery. [Bukti perangkat dan batasnya](FOLLOW_P7_EVIDENCE/DEVICE_HANDOVER.md).

## File dan kontrak

Path relatif root:

| File | Hasil P7 |
|---|---|
| `backend/internal/store/follow_contact_cutover.go` | Pause sebelum snapshot, fingerprint sumber, preflight dan seal aktivasi persisten. |
| `backend/internal/store/follow_contact_schema.go` | Tabel aditif `follow_contact_cutover`; satu baris global. |
| `backend/cmd/follow-contact-migrate/main.go` | Aksi schema/pause/backfill/preflight/activate, DSN eksplisit tanpa `.env`. |
| `backend/internal/connection/compatibility.go`, `service.go`, `follow.go` | Proyeksi legacy, satu writer follow dan recovery. |
| `backend/internal/connection/infra/compatibility.go` | Query mutual bertenant, filter blokir/tombstone, cursor timestamp + ID. |
| `backend/internal/api/connection_handler.go` | HTTP 426 pada request/respond/unfriend/pending legacy setelah seal. |
| `backend/internal/api/media_handler.go` | Kapabilitas kontak pada `/api/config`. |
| `backend/internal/app/wire.go` | Satu state untuk gate follow/profil/DM/call, compatibility dan Wuzz Grid mutual. |
| `backend/internal/shared/config/config.go` | `FOLLOW_CONTACT_RECOVERY`, default false; tidak mematikan enforcement. |
| `backend/internal/api/follow_handler.go`, `backend/internal/store/dm_contact_policy.go` | Komentar gate mengikuti P7. |
| `backend/internal/store/follow_contact_cutover_test.go` | Historis, pause/restart, ledger, delta, aktivasi, rerun dan agregat dua DB. |
| `backend/internal/connection/compatibility_test.go` | HTTP lama/domain baru, status, mutual/pending, pagination, tenant, blokir dan recovery DM/call. |
| `backend/internal/app/follow_cutover_wiring_test.go` | Startup paused ditolak, gate bersama, recovery dan kembali normal. |
| `backend/cmd/follow-contact-migrate/main_test.go` | Runner, argumen/offline, urutan aksi dan idempotensi dua DB. |
| Kedua OpenAPI | Identik; 426 dan dua kapabilitas `/api/config`. |
| `FOLLOW_P7_EVIDENCE/device-{qa.py,peer.py,runner.go}` | Harness localhost, CLI sintetis dan fixture dengan seal nyata; file/report/screenshot perangkat pada `DEVICE_HANDOVER.md`. Tidak mengubah kode produk. |

Dokumen disinkronkan: `PROMPT.md`; `docs/{ARCHITECTURE,BACKEND_API,OPERATIONS,SECURITY_AND_PERFORMANCE,MOBILE_INTEGRATION_GUIDE,PROGRESS,PROJECT_STATE,ROADMAP}.md`; `docs/context/BACKEND.md`; `docs/progress/BACKEND.md`; domain `USER_CONNECTIONS`, `MESSAGING_CHAT`, `WEBRTC_CALLING`, `PROFILE_IDENTITY`; README aktif, rencana produk, runbook, handover ini dan `FOLLOW_P7_EVIDENCE/results.json`. Handover/evidence P0–P6 tidak diubah.

P7 awal tidak mengubah kode web/mobile atau versi aplikasi. Android kemudian
beralih membaca mode kontak dari `/api/config` untuk rilis setelah build 86.
Gate web masih lokal. APK QA baru menguji mode lama dan mode Follow dengan
fixture terpisah yang memakai seal sesuai mode.

### Kompatibilitas

- Daftar Teman lama hanya mutual accepted, tanpa blokir/tombstone/lintas tenant.
  Bentuk `friends/has_more/next_cursor` dipertahankan. IsFriend melewati cache
  legacy setelah cutover. Game beralih ke `NewFollowSQLRepository` saat startup.
- Status lama: mutual → accepted; satu pending bila arah lain none → pending,
  direction dan ID aktif; accepted satu arah/pending silang → none.
  `can_message=can_send_dm`, `can_call` dari server. Proyeksi blokir tetap P0/P2.
- Request/respond/unfriend lama tidak membuat arah balik atau approval implisit.
  Rute tersebut dan daftar pending memberi 426 `UPGRADE_REQUIRED`, dengan pesan
  upgrade dan arsip permintaan lama. APK lama tidak dapat mereview follow melalui
  kontrak ID pertemanan lama. Block/unblock dan akses riwayat tetap tersedia.
- Metadata profil lama tidak menulis enum baru (P2). Toggle privat hanya mengatur
  approval follow. Call lama tetap diperiksa saat offer; bila DM tertutup dan
  APK hanya dapat membuat room lewat DM, perlu upgrade untuk menelepon.

### Seal dan recovery

`follow_contact_cutover`: `id=1`, `state=paused|active`, `source_digest`,
`paused_at`, `activated_at`. Tanpa baris = legacy. Startup membaca state sebelum
merakit handler/hub/worker. Paused atau kesalahan baca menolak startup. Active
mengaktifkan enforcement dan proyeksi bersama. Env tidak dapat mengembalikan
active menjadi legacy.

Pause harus mendahului snapshot P1 pertama. Snapshot lama tanpa baseline ditolak;
restore salinan pra-backfill saat offline atau siapkan versi migrasi baru yang
ditinjau. Jangan menghapus ledger untuk lolos. Pause ulang tidak mengganti
baseline. Resume memakai checkpoint yang sama.

Fingerprint meliputi tenant, ID/tenant/tombstone/privat/metadata pengguna, relasi
dan timestamp, identitas/type room, membership serta ID/room/pengirim pesan.
Password hanya indikator kosong, bukan nilai/hash password. Tidak membaca konten
atau ciphertext pesan maupun token. Digest disimpan di DB; laporan hanya agregat.
Enum baru dan reply permission adalah hasil migrasi, dikecualikan dari input.

Preflight saat paused memeriksa digest awal/akhir, tiga phase completed per tenant
(termasuk tenant kosong), processed=total=jumlah work, dan enum tidak null/invalid.
Activate menolak delta/incomplete/unmapped. Activate ulang pada active adalah
no-op. Preflight sesudah active bukan rekonsiliasi live; sumber memang bisa berubah.

Ini protokol **cutover offline tanpa dual-write**. Hentikan seluruh node backend,
worker, retensi, cron, provisioning dan writer SQL lain sebelum pause; putuskan
socket lama. `-offline` adalah pernyataan operator, bukan detektor proses atau
pagar terhadap binary lama yang masih berjalan. Penolakan startup berlaku pada
binary P7. Jika sumber berubah, tetap offline: pulihkan baseline atau tinjau
migrasi versi baru. Tidak menambal delta secara spekulatif. Jangan menjalankan
writer antara preflight/activate dan startup binary P7.

`FOLLOW_CONTACT_RECOVERY=true` pada binary P7 yang sama lalu restart menahan
follow/unfollow/review/PATCH privasi (503), termasuk toggle privat lewat profil.
Status/daftar, block/unblock, revoke, clear, DM dan call tetap memakai aturan
tersegel. Mematikan recovery membuka mutasi kembali tanpa migrasi. Jangan
mematikan enforcement, menghapus seal/ledger atau memakai binary pra-P7 sebagai
rollback. Jangan menimpa data aktif dengan backup lama.

`GET /api/config`: `follow_contact_enabled` true bila active dan bukan recovery;
`contact_policy_enforced` tetap true dalam recovery. Ini petunjuk UI, bukan grant;
cache publik existing maksimal 60 detik. Android membaca kedua field dan tetap
memakai UI Follow ketika enforcement masih aktif di recovery. Gate web tetap
terpisah. Artefak rilis dan uji kompatibilitas versi bersama tetap checkpoint.

## Prosedur fixture/staging yang diizinkan

Tidak dijalankan pada produksi. DB harus mempunyai skema dasar WuzzChat. Set
`FOLLOW_MIGRATION_DSN` melalui lingkungan lokal, tanpa menulis rahasia di log.
Dari backend, setelah seluruh writer berhenti dan backup salinan diverifikasi:

```bash
go build -o /tmp/wuzz-follow-p7-migrate ./cmd/follow-contact-migrate
/tmp/wuzz-follow-p7-migrate -driver sqlite -action schema
/tmp/wuzz-follow-p7-migrate -driver sqlite -action pause -offline
/tmp/wuzz-follow-p7-migrate -driver sqlite -action backfill -tenant default -batch 100 -offline
/tmp/wuzz-follow-p7-migrate -driver sqlite -action preflight
/tmp/wuzz-follow-p7-migrate -driver sqlite -action activate -offline
```

Ganti driver dengan postgres untuk salinan PostgreSQL. Backfill setiap tenant
secara eksplisit sebelum activate. Periksa anomali batch/ledger dan isi preflight,
bukan hanya exit code: membaca laporan incomplete/delta masih exit 0; activate
menolaknya. Setelah seal mulai semua node dengan binary P7 yang sama. Tidak ada
action reset atau resume-legacy. Prosedur runner ini menggantikan perintah P1.

## Bukti lokal

Go memakai `GOCACHE=/tmp/wuzz-follow-p0-go-cache`. PG fixture memakai
`PG_TEST_ADMIN_DSN=postgres://bms-del112@127.0.0.1:54329/postgres?sslmode=disable`,
cluster lokal trust sintetis. Perintah di backend kecuali disebutkan lain.

| Perintah | Hasil |
|---|---|
| `go test -v ./...` | PASS 33 paket / 762 metode; PostgreSQL fixture aktif; 2 Groq live SKIP. |
| `go test -race -v ./internal/store ./internal/connection ./internal/ws ./internal/app ./internal/game -run 'Test(FollowContactCutover\|FollowCompatibility\|CallContact\|DMContact\|Follow\|ContactPolicy\|MapLegacyContact\|Board_Follow)' -count=1` | PASS 5 paket, SQLite/PG; regresi P1–P4 dan game, termasuk push/broker spy. |
| `go test -race -v ./cmd/follow-contact-migrate ./internal/connection ./internal/app -run 'Test(FollowCutover\|FollowCompatibility)' -count=1` | PASS runner dua DB, old/new HTTP, cursor timestamp sama, wiring dan recovery. |
| `go test -race -v ./internal/store -run TestFollowContactCutover -count=1` | PASS kedua DB, agregat/delta/recovery final. |
| Scan skill security dari root, termasuk `go vet ./...` | 10 PASS / 1 WARN / 0 FAIL; govulncheck belum tersedia. |
| `frontend: npm run build` | PASS tipe dan 26 halaman. |
| `frontend: node scripts/test/*.cjs` (loop per berkas), `npm run test:cache` | PASS 7 berkas / 9 skenario cache. |
| `mobile: npx tsc --noEmit`, `npm run test:unit` | PASS 68/68 berkas. |
| `cmp docs/openapi.yaml backend/internal/api/openapi.yaml`, `git diff --check` | PASS. |

Fixture historis dua engine: 2 tenant, 9 akun (termasuk tombstone), 8 relasi,
11 room, 21 membership, 10 pesan tanpa plaintext. Sumber sebelum/sesudah tetap;
hasil: 4 arah follow accepted, 2 arsip pending/declined, 1 blokir tetap, permission
4 allowed / 2 revoked / 15 unopened. Enam phase completed, enum belum dipetakan 0.
Unfollow/revoke/nobody tetap setelah rerun. Delta status relasi dengan jumlah
baris tetap, metadata, pengirim pesan dan membership terdeteksi dan menahan seal.

HTTP legacy tetap dites lewat CLI, **bukan** bukti UI dua APK atau dua HP.
Tindak lanjut memakai APK QA existing 1.51.0 (85) pada satu RMX3506, CLI dan
fixture P7 baru. DM E2EE, clear/cold start, revoke/restore, call independen DM,
penolakan nobody saat foreground/background/keyguard, serta recovery/restart
terbukti lokal. Aplikasi utama 1.50.0 (84) tidak diubah/dipakai ke produksi untuk
tes ini. QA memakai Firebase dummy: spy P4 dan WS lokal bukan bukti FCM nyata.
[Bukti, file, perintah dan cleanup perangkat](FOLLOW_P7_EVIDENCE/DEVICE_HANDOVER.md).

Log sementara `/tmp/wuzz-follow-p7-{go-final,race,integration-final,cutover-final,security,web-build,web-unit,web-cache,mobile-types,mobile-unit}.log`;
ringkasan permanen di [results.json](FOLLOW_P7_EVIDENCE/results.json). Percobaan backend pertama dalam
sandbox gagal karena listener httptest ditolak; ulangan loopback di luar sandbox
disetujui auto-review. PG fixture 54329 dihentikan setelah tes. Tidak meninggalkan
server aplikasi berjalan.

## Simulasi lokal deploy dengan fitur mati — 25 Desember 2026

Uji backend P7 pada PostgreSQL 16.3 loopback dengan skema kode baseline
`ae9f67c` dan data sintetis. Fixture berisi 10.002 pengguna, 20.000 DM,
40.000 anggota room, 40.000 relasi lama, dan 500.000 pesan. Ukuran database
awal 264 MB. Ukur durasi `app.New`, termasuk koneksi dan inisialisasi skema,
dalam satu percobaan per kondisi di laptop. Angka bukan target waktu VPS.

| Kondisi | Hasil |
|---|---|
| Binary baseline, skema lama, tanpa lock uji | 123 ms. |
| Startup pertama P7, skema lama, tanpa lock uji | 531 ms. |
| Restart P7, skema sudah terpasang | 127 ms. |
| Startup pertama P7 saat transaksi lain menahan `ACCESS SHARE` pada `users` selama 3 detik | 3.450 ms. Teramati `Lock:relation`; startup selesai setelah lock dilepas. |

Setelah startup, kedua kapabilitas kontak bernilai false. Rute follow baru
mengembalikan 503. Tidak ada baris seal, follow hasil migrasi, atau akun lama
dengan enum kontak baru. Dua klien HTTP/WS lulus login, permintaan dan
persetujuan pertemanan lama, daftar Teman, ACK dan penerimaan DM, offer/reject
panggilan, serta penolakan DM dan offer sesudah blokir saat socket sudah aktif.
Pengujian memakai klien protokol, tanpa APK, media audio atau push nyata.

**Temuan skema baseline.** PostgreSQL kosong yang dibuat dari baseline lokal
menghasilkan `users.metadata` bertipe `text`. Query login PostgreSQL pada
baseline melalui jalur baca pengguna dan pada P7 memakai
`COALESCE(metadata, '{}'::jsonb)`, sehingga log mencatat
`COALESCE types text and jsonb cannot be matched`. Pada salinan fixture,
setelah menetapkan kolom sebagai `jsonb`, skenario lulus. Tipe kolom database VPS
belum diperiksa. Sebelum memutuskan deploy, verifikasi tipe kolom aktual dan
perkirakan jendela restart berdasarkan lock serta volume VPS.

Tidak ada perubahan kode, backfill, seal, atau koneksi produksi. Backend dan
PostgreSQL uji ditutup. Bukti ini memperkuat penilaian deploy dengan fitur
mati. Keputusan saat simulasi lokal masih **NO-GO**.

**Tindak lanjut kompatibilitas.** Default PostgreSQL baru sekarang JSONB.
Query pengguna mendukung kolom TEXT lama tanpa perubahan tipe saat startup.
Tes regresi memverifikasi kedua tipe. Ulang smoke test pada salinan fixture
500.000 pesan dengan metadata tetap TEXT lulus login, permintaan pertemanan
legacy, DM, signaling panggilan dan blokir, dengan seal masih kosong.
Pemeriksaan log VPS 24 jam mencatat dua login HTTP 200 dan tidak menemukan
pesan mismatch yang dicari. Pemeriksaan log tidak menetapkan tipe kolom
produksi. Akses langsung ke database produksi tidak dilakukan.

## Checklist staging pra-cutover dan cakupan verifikasi tersisa

| Skenario | Bukti lokal pra-cutover | Target verifikasi lanjutan |
|---|---|---|
| Historis, resume, tenant, delta dan seal | PASS SQLite/PG sintetis | Staging representatif, backup/restore, biaya DDL dan durasi pause. |
| Legacy/new, status, follow, daftar, clear/revoke, game | PASS otomatis; QA existing + CLI P7 kini lulus lokal, browser P6 historis | APK lama/baru bersama, respons 426 dan cache sesudah upgrade. |
| Penolakan DM/offer tanpa push | PASS transaksi/race/dispatcher spy; nobody ditolak pada HP foreground/background/keyguard lewat WS lokal | Redis lintas node dan FCM/web push nyata; dua HP, foreground/background/layar terkunci. |
| Recovery mempertahankan nobody/revoked/block | PASS runner/runtime; restart fixture dengan HP/CLI dan pemulihan pengirim sah kini lulus | Latihan staging pada binary P7, restart seluruh node dan matriks perangkat. |
| Volume dan observabilitas | Agregat fixture | Baseline latency/lock, error DM/call, antrean/anomali dan batas rollback dari staging. |

Kriteria yang dicatat sebelum cutover: delta 0, incomplete
phase 0, enum belum dipetakan 0, kebocoran tenant/grant terlarang 0. Latensi dan
durasi pause belum diukur; batas produksi belum ditetapkan tanpa staging.

Verifikasi lanjutan mencakup dua HP lintas versi, baseline produksi, dan
latihan recovery dengan lingkungan representatif. Artifact Android dan cakupan
rollout tercatat di bagian status produksi.

Instruksi deploy untuk penugasan rilis terpisah sesuai PROMPT.md:
`ssh deploy@<VPS_IP> ./deploy-chat.sh`. Perintah contoh untuk prosedur pra-cutover.
