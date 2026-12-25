# P7 — Bukti APK QA existing + CLI, 25 Desember 2026

**Pengujian perangkat lokal LULUS. Status rilis tetap NO-GO.** Pengguna meminta
memakai QA yang sudah ada pada HP tercolok. Semua akun dan data yang dipakai
adalah fixture baru pada backend loopback P7, bukan akun/data produksi.

## Lingkungan dan file

- RMX3506, Android 11; satu perangkat fisik. APK QA existing
  `com.wuzzchat.mobile.p5qa` **1.51.0 (85)**, tanpa build/install ulang.
- Aplikasi utama tetap `com.wuzzchat.mobile` **1.50.0 (84)**. Hanya package/versi
  diperiksa. Tidak membuka atau mengganti sesi, konfigurasi maupun data aplikasi
  utama untuk mengarahkan trafik ke fixture.
- Bundle QA terpasang diperiksa untuk memastikan HTTP/WS lokal
  `127.0.0.1:18085`. Kode aplikasi utama mengarah ke produksi; APK lama tidak
  diarahkan ke fixture. Pengujian kontrak legacy di bawah memakai CLI, bukan
  bukti UI APK lama. Tidak mengubah TLS, routing produksi atau signature APK.
- Folder temporer P5 sudah tidak ada; fixture P7 dibangun ulang dari whitelist
  source Go/YAML/mod, tanpa `.env`, service account, DB atau kredensial produksi.
- `device-qa.py`: prepare/serve/serve --recovery, hanya `/tmp/wuzz-follow-p7-device`.
  `device-runner.go`: harness di salinan `backend/cmd/p7device`; app.New/config
  programatik, server loopback saja. Gate backend memakai seal P7 nyata, tidak
  mengganti Ready/enforcement ke true secara manual.
- `device-peer.py`: akun CLI `p7peer` dan `p7legacy` dengan device ID berbeda;
  token/kunci hanya dalam memori. Menggunakan library cryptography/websockets
  existing untuk interoperabilitas E2EE, tanpa mengganti protokol aplikasi.
- Akun HP `p7phone`, semuanya akun sintetis baru. Password/JWT fixture acak
  disimpan di `/tmp/.../private.json` mode 0600, tidak dicetak/disalin ke repo.
  Helper memanggil login dan registrasi public key normal; reset public key saat
  mengulang CLI hanya berlaku pada akun fixture dan membutuhkan passwordnya.

Fixture awal: 1 tenant, 3 akun, 1 accepted legacy, tanpa room/pesan. Writer app
belum berjalan. Harness menyiapkan skema, pause sebelum snapshot, tiga phase,
preflight source_unchanged=true / incomplete=0 / unmapped=0, lalu activate.
Legacy accepted menghasilkan dua arah follow sebelum pengujian UI dimulai.

## Hasil skenario

| Skenario | Hasil teramati |
|---|---|
| Login QA dan gate bersama | PASS. Akun fixture baru login pada APK existing; config true/true dan WS server mencatat perangkat QA tersambung. |
| Legacy accepted dan operasi ambigu | PASS CLI. GET friends akun historis hanya memproyeksikan mutual; POST request lama 426 UPGRADE_REQUIRED tanpa menambah follow. |
| Follow privat lewat profil HP | PASS. Ikuti → Diminta, counter tetap 0. Sesudah accept satu arah, Mengikuti/counter 1 tetapi Pesan dan Telepon masih enabled=false karena penerima memakai friends. [Pending](device-pending.png). |
| Mutual dan invalidasi realtime | PASS. CLI follow balik; profil HP menampilkan Teman/Saling mengikuti dan Pesan dapat membuka DM. [Mutual](device-mutual.png). |
| DM E2EE dua arah | PASS. P7_phone_to_cli terdekripsi di CLI; P7_cli_to_phone terdekripsi di HP; ACK ok. [Dua arah](device-dm.png). |
| Clear terpisah revoke dan cold start | PASS. Clear HP menyembunyikan dua pesan lama. Permission tetap allowed pada kedua anggota. Force-stop/start QA lalu pesan CLI baru membuat chat muncul; history HP hanya P7_after_clear_only. [Cold start](device-clear.png). |
| Privasi DM/call independen | PASS. HP menyimpan DM friends dan call everyone. Sesudah CLI unfollow: can_start_dm=false, can_send_dm=true karena pengecualian balas, can_call=true. |
| Prepare lalu privacy berubah | PASS. CLI prepare 200, HP mengubah call menjadi nobody, offer ditolak call_reject CONTACT_RESTRICTED dengan ID/room sesuai; HP tetap pada layar Settings tanpa overlay masuk. |
| Nobody saat QA background | PASS pada jalur WS lokal. Home/launcher menjadi Activity resumed; offer tetap ditolak pada server. Bukan pengiriman FCM background. |
| Nobody saat lockscreen | PASS pada jalur WS lokal. dumpsys menunjukkan keyguard showing=true; offer ditolak CONTACT_RESTRICTED. Sesudahnya layar dibangunkan dan kembali ke QA, showing=false. Bukan pengujian FCM membangunkan proses mati. |
| Revoke dari HP dan history | PASS. HP mengonfirmasi Akhiri izin membalas; status CLI can_send_dm=false. Pesan berikutnya ACK error CONTACT_RESTRICTED, tidak tampil/tersimpan; history HP tetap berisi pesan setelah clear. [History](device-revoke.png). |
| Restart recovery mempertahankan data | PASS. Backend dihentikan lalu source/binary/DB/JWT sama dijalankan --recovery. Snapshot privacy/follow/reply sama persis; config false/true. Reconnect HP/CLI berhasil. Follow dan PATCH privacy 503, send dan offer terlarang tetap ditolak. |
| Pengirim sah memulihkan izin di recovery | PASS. HP masih boleh mengirim ke peer yang izin masuknya allowed. P7_restore_from_phone memberi kembali izin masuk ke HP. Balasan CLI ACK ok dan terbaca. Call nobody tetap tersimpan. [Recovery](device-recovery.png). |
| Kembali normal tanpa backfill ulang | PASS. Restart tanpa recovery membuka PUT follow 200/DELETE 204. Status tetap memakai enum terbaru; nobody tidak berubah oleh restart atau follow baru. |
| Panggilan diizinkan meski DM ditutup | PASS signaling foreground. HP revoke lagi dan mengatur call everyone melalui UI; status can_start_dm=false/can_send_dm=false/can_call=true, prepare 200. Offer menampilkan overlay Panggilan Suara Masuk di QA. Tap Tolak mengirim call_reject ke CLI. [Overlay](device-incoming.png). Tidak menguji audio tersambung. |

Screenshot hanya memuat akun/pesan sintetis. Tidak merekam token, password, kunci
privat, isi akun produksi atau notifikasi akun lain. Tidak ada perubahan kode
produk backend/web/mobile pada tindak lanjut ini; hanya tooling/bukti/dokumentasi.

## Perintah untuk mengulang

Prasyarat: Python existing dengan cryptography/websockets, toolchain Go existing,
ADB dan APK QA lokal yang origin-nya sudah diverifikasi. Prepare menolak menimpa
DB yang sudah ada. Jika mengulang dengan data baru, gunakan direktori fixture
baru yang ditinjau; jangan menghapus marker pada DB aktif untuk memaksa backfill.

```bash
python3 docs/plans/active/FOLLOW_P7_EVIDENCE/device-qa.py prepare
python3 docs/plans/active/FOLLOW_P7_EVIDENCE/device-qa.py serve
adb reverse tcp:18085 tcp:18085
adb shell am start -n com.wuzzchat.mobile.p5qa/com.wuzzchat.mobile.MainActivity
python3 -u docs/plans/active/FOLLOW_P7_EVIDENCE/device-peer.py
```

Login UI memakai akun fixture p7phone; ambil password melalui lingkungan lokal,
jangan masukkan ke output/log/dokumen. CLI menerima JSON lewat stdin, misalnya:

```json
{"op":"api","path":"/api/follows/requests?direction=incoming"}
{"op":"api","path":"/api/connections/friends","as":"p7legacy"}
{"op":"events","seconds":1}
```

Gunakan room/ID fixture yang dikembalikan server; tidak mengasumsikan UUID lama.
Operasi join/send/offer tersedia pada helper. Pada latihan recovery, hentikan
server dulu dengan `fuser -TERM -k 18085/tcp`, lalu jalankan `device-qa.py serve
--recovery`; CLI `{"op":"reconnect"}`. Kembali normal memakai `serve`, tanpa
prepare atau migrasi ulang. Kata sandi tidak dikirim dalam argumen tool publik.

Regresi setelah tes:

- `cd backend && GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...` PASS
  **33 paket / 762 metode**. Run ini tanpa PG_TEST_ADMIN_DSN; subtes PG opsional
  SKIP, bukti PG/race P7 awal tetap berlaku. Dua AI live juga SKIP.
- `cd frontend && npm run build` PASS tipe/prerender **26 halaman**.
- Go build harness di source copy PASS; syntax dua helper Python PASS.
- Kedua OpenAPI identik; `git diff --check` PASS. Tidak mengubah kode mobile,
  sehingga typecheck/68 unit yang lulus pada P7 sebelumnya tidak diulang.

Dokumen disinkronkan pada tindak lanjut: runbook/rencana/README aktif dan handover
P7/results.json; PROMPT, PROGRESS, progres BACKEND/MOBILE, PROJECT_STATE, ROADMAP,
MOBILE_INTEGRATION_GUIDE dan OPERATIONS. Domain/API/skema tidak berubah.

## Cleanup dan batas bukti

CLI quit; QA force-stop; `adb reverse --remove tcp:18085`; dump XML device
dihapus; backend fixture dihentikan lewat fuser. Versi APK utama 84 dan QA 85
diperiksa lagi dan tetap sama. Daemon ADB pengguna tidak dihentikan. Tidak ada
server/panggilan uji yang ditinggal. Log sementara berada di
`/tmp/wuzz-follow-p7-device/{server,recovery-server,restored-server,go-regression,web-build}.log`.

Yang masih terbuka: staging representatif/biaya DDL/durasi jeda/latensi, artifact
UI/rollout final, UI APK lama melawan backend P7, dua HP fisik, Redis lintas node,
FCM/web push nyata, proses mati dan panggilan/audio tersambung termasuk jalur
background/layar terkunci. QA P5 memakai Firebase dummy; local WS tidak menggantikan
bukti provider push. Bukti ini menambah kelulusan perangkat lokal, **tidak**
menggugurkan kriteria staging/versi bersama di runbook. Paket berikutnya tetap
lanjutan P7; belum ada deploy/commit/push/rilis/migrasi produksi.
