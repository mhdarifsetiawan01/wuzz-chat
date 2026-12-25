# P5 — API dan antarmuka mobile

**Status: LULUS LOKAL — implementasi, tes otomatis dan dua akun HP + CLI pada fixture lokal, 25 Desember 2026.**
Branch `dev`, HEAD `ae9f67c`. Dependensi P2/P3/P4 lulus lokal sesuai serah
terimanya. Hanya P5 dikerjakan; seluruh perubahan P0–P4 awal dipertahankan.
Bukti perangkat memakai APK QA terpisah dan backend lokal, sesuai arahan pengguna
satu akun di HP dan satu di CLI. Ini bukan TERBUKTI STAGING atau kesiapan rilis.
P6/P7 tidak dikerjakan. Tidak ada commit, push, deploy VPS, rilis,
aktivasi fitur utama, atau migrasi produksi.

## File dan kontrak yang berubah

Semua path kode relatif terhadap root repo.

| Berkas | Tanggung jawab |
| --- | --- |
| `mobile/src/api/follows.ts` | Tipe Relationship, ContactPrivacy, FollowItem/Page/Counts; follow, batal/unfollow, review, daftar pemilik, status, PATCH parsial, revoke dan prepare. PUT mengirim `{}`; DELETE follow/revoke menerima 204 tanpa menganggapnya Relationship. ID/cursor di-encode. |
| `mobile/src/api/config.ts`, `types.ts` | Gate klien `FOLLOW_CONTACT_ENABLED=false`; counter profil bersifat opsional, following hanya dari respons pemilik. |
| `mobile/src/api/users.ts`, `connections.ts`, `conversations.ts` | Opsi cancellation/auth sesi saat dibuka; block/unblock dipertahankan; clear mode baru memakai DELETE `/api/conversations?id=…`, mode lama tetap endpoint lama. |
| `mobile/src/utils/followState.ts`, `hooks/useFollowResource.ts` | Snapshot tampilan per tenant/akun/token/target, ordering, cancellation dan invalidasi; label arah follow, dedup halaman dan pencocokan penolakan call. |
| `mobile/src/components/follow/FollowFeedback.tsx`, `FollowProfileActions.tsx` | Error ID/EN, retry, jumlah, follow/back/requested/following, mutual, review profil, block/unblock serta aksi pesan/telepon dari status server. |
| `mobile/src/screens/FollowListScreen.tsx` | Empat daftar pemilik: follower, following, incoming/outgoing; paginasi cursor, profil, approve/decline, batal dan unfollow. |
| `mobile/src/components/follow/ContactPrivacyEditor.tsx`, `EditProfileModal.tsx`, `utils/profileDraft.ts` | Editor layar penuh untuk tiga kontrol independen; PATCH hanya field yang berubah. Simpan profil biasa dalam mode baru tidak menulis boolean privat atau metadata izin DM/call lama; metadata lain tetap dipertahankan. |
| `mobile/src/screens/UserProfileScreen.tsx`, `SettingsScreen.tsx`, `NewChatScreen.tsx`, `navigation/AppNavigator.tsx`, `navigation/types.ts` | Integrasi route aktual profil/daftar/pengaturan/pencarian. Respons profil/pencarian terlambat tidak mengganti target/sesi baru. Pengunjung tidak diberi tautan daftar, pemilik mendapat dua tautan jumlah. |
| `mobile/src/context/ConnectionContext.tsx` | Hapus fast path dan TTL dua menit yang memberi izin dari SQLite teman; status selalu dibaca server. Mode baru memproyeksikan field izin follow yang benar, tanpa inferensi privat/mutual. Mutasi legacy ambigu ditutup ketika gate klien baru aktif. |
| `mobile/src/screens/ChatScreen.tsx`, `components/follow/DMContactActions.tsx` | Composer, audio/lampiran/retry dan typing mengikuti snapshot server; edit existing tetap terpisah. Dua aksi chat dengan konfirmasi dan copy terpisah. Clear mengosongkan source window/kutipan/editor aktif. |
| `mobile/src/context/ConversationContext.tsx`, `MessageContext.tsx`, `services/sqliteStorage.ts` | Event `conversation_cleared` milik akun: invalidasi daftar/memori/antrean; cutoff lokal tahan cold start melindungi history dan galeri dari tulis ulang terlambat. Epoch menolak list yang mulai diambil sebelum clear. |
| `mobile/src/context/CallContext.tsx`, `services/websocket.ts`, `services/webrtcService.ts` | Setiap attempt baru mode follow, termasuk callback/room existing, memakai prepare terpisah DM. Offer mempunyai ID; penolakan berkode harus cocok room/ID/outgoing. Sesi connected mengabaikan reject terlambat; audio/lifecycle existing dipertahankan. |
| `mobile/src/i18n/locales/{id,en}/follows.ts`, kedua `index.ts` | 48 label/pesan baru dengan pasangan ID/EN, termasuk empty/loading/retry, kebijakan, konfirmasi dan alasan umum. |
| `mobile/scripts/test/follow-{api,state,lifecycle,clear-cache,profile-draft}.test.js` | Kontrak wire, state/hook asli, cache clear dan perlindungan payload profil. |

Dokumen sinkron: runbook/rencana/indeks aktif, handover ini, domain koneksi,
profil, DM dan panggilan; konteks/progres mobile, progres umum, mobile integration
guide, arsitektur cache lokal, security, status produk/roadmap dan `PROMPT.md`.
Tidak ada perubahan backend, REST/WS backend, kedua OpenAPI, skema server,
operasi deploy, kuota monetisasi atau audio baru pada P5. Perubahan backend yang
terlihat di worktree adalah milik P0–P4 awal.

## Perilaku dan batas implementasi

1. **Gate tetap tertutup.** `FOLLOW_CONTACT_ENABLED=false` di klien dan semua
   gate backend P2/P3/P4 tetap seperti awal. Tidak memakai fallback ke legacy
   setelah error API baru. Membuka gate tunggal tidak menjadi prosedur uji/rilis.
2. **Snapshot bukan hak permanen.** Data baru ada di memori resource yang
   beridentitas tenant + akun + token + target. Perpindahan identitas langsung
   menyembunyikan snapshot lama. Fokus, resume, reconnect, invalidasi lokal dan
   `contact_policy_changed` mengambil ulang data; background/disconnect membuang
   grant. Respons lama/abort tidak membuka composer. Tidak menyimpan izin kontak
   di tabel SQLite teman. Cache teman legacy tetap untuk tampilan/pemilih mutual;
   proyeksi endpoint legacy pasca-cutover tetap kewajiban P7.
3. **Mutasi.** Tombol/spinner dikunci selama request tanpa menebak status kontak
   atau menaikkan izin secara optimistis, sehingga tidak ada rollback grant.
   Sukses maupun timeout/error memicu rekonsiliasi. Request ID review tidak
   diganti dengan target ID. Sesi mutasi dipin; callback layar lama diperiksa
   sebelum request dan sebelum navigasi. Daftar mengambil pemilik dari JWT,
   tanpa parameter user/owner, dan mengabaikan halaman dari tab/sesi lama.
4. **DM.** Profil/pencarian memeriksa izin server sebelum startDirectChat;
   composer memakai `can_send_dm`. Kirim lampiran memeriksa lagi sesudah await
   upload; error WS/ACK dan invalidasi menyegarkan snapshot. Backend P3 tetap
   otoritas terakhir. Group/self-chat dan edit pesan existing dipertahankan.
5. **Dua aksi.** Clear menghapus tampilan/riwayat pemilik; revoke hanya mencabut
   izin masuk pemilik dan tidak menghapus history. Dialog menjelaskan bahwa
   pesan baru pemilik dapat membuka izin membalas kembali. Clear tidak melakukan
   revoke. Event clear tidak membocorkan riwayat ke lawan bicara.
6. **Cache clear.** SQLite lokal menambah `local_room_clears(user_id,room_id,
   cleared_at)` dengan PK `(user_id,room_id)`. Startup memuat cutoff; compare
   RFC3339 mempertahankan nanodetik. Tulis/read pesan dan galeri menolak pesan
   sebelum/sama cutoff, event lama tidak menurunkan cutoff, logout membersihkannya.
   Ini cache pesan default-tenant existing, bukan penyimpanan follow lintas tenant.
   Event memasang barrier memori sebelum operasi disk, membuang antrean persist
   room, mengosongkan memory/source window, lalu meminta history server kembali.
   Waktu wire suatu pesan balapan bisa lebih tua dari waktu commit P3; saat
   terfilter, request history mengambil waktu persistensi server yang berwenang.
   Unit storage memakai tiruan SQLite; cold start APK juga diverifikasi pada
   perangkat dengan Expo SQLite (lihat bukti di bawah).
7. **Call.** Profil tidak membuka DM untuk menelepon. CallContext memakai prepare
   untuk profil, chat dan callback sebelum outgoing ringback/offer; error menghentikan
   attempt. Offer ber-ID, `call_reject` berkode dicocokkan hanya dengan attempt
   outgoing pada room yang sama. Reject untuk attempt lama tidak menutup attempt
   baru di room yang sama. Tidak ada generation/audio provider baru.
8. **Privasi.** Akun privat hanya mengatur approval follow. Opsi DM tiga enum,
   telepon empat enum; `nobody` hanya untuk call. Editor mengambil data server,
   PATCH parsial tidak mengirim kembali field yang tidak diedit. Mode lama tetap
   kompatibel selama gate klien false.

## Perintah dan hasil verifikasi

Dari `mobile/`:

```bash
npx tsc --noEmit
npm run test:unit
```

PASS typecheck dan **68/68 berkas unit**, termasuk lima berkas P5. Lifecycle test
menjalankan hook asli dengan scheduler React/navigation/AppState/WS tiruan:
focus/resume, invalidasi, urutan response, pindah profil/akun/tenant, pin token,
disconnect, gate mati dan cleanup unmount. Tes snapshot memisahkan izin DM/call,
gagal lookup membuang grant; API mengecek `{}`, 204, request ID, cursor, daftar
pemilik, PATCH parsial, prepare tanpa start DM dan propagation signal/auth.
Clear menguji dua pemilik pada room yang sama, queued save, cutoff nanodetik,
galeri, event lama, cold start dan logout. Draft profil menguji field legacy
tidak menimpa kebijakan baru, metadata lain utuh, mode lama tetap kompatibel.

Dari `backend/` (regresi dependensi, tidak mengubah backend):

```bash
GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...
```

PASS **32 paket bertes**. Groq live/Redis dan PostgreSQL opsional tanpa DSN tetap
SKIP seperti baseline; tidak menjalankan fixture PG baru atau migrasi P1.
Bukti SQLite/PG/race P2–P4 tetap ada di handover masing-masing, tidak diklaim
sebagai uji database ulang P5.

Dari root:

```bash
GOCACHE=/tmp/wuzz-follow-p0-go-cache bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
cmp docs/openapi.yaml backend/internal/api/openapi.yaml
git diff --check
```

Scan **PASS=10 WARN=1 FAIL=0**, termasuk go vet. WARN existing nama tracked
`mobile/google-services.json`; isi tidak dibaca. Govulncheck tidak terpasang.
OpenAPI dan whitespace PASS; kontrak backend tidak diubah P5.

Dari `frontend/`: `npx tsc --noEmit` PASS. `npm run build` gagal existing
`Could not parse output from TypeScript's --showConfig`. Wrapper API TypeScript
baseline P0/P4 tetap PASS tipe dan prerender **26 halaman**, tanpa skip error:

```bash
node <<'JS'
const path = require('path');
require(path.join(process.cwd(), 'node_modules/next/dist/server/config-shared')).defaultConfig.experimental.useTypeScriptCli = false;
process.argv = [process.argv[0], path.join(process.cwd(), 'node_modules/next/dist/bin/next'), 'build'];
require(path.join(process.cwd(), 'node_modules/next/dist/bin/next'));
JS
```

Log sementara: `/tmp/wuzz-follow-p5-mobile-tsc.log`,
`/tmp/wuzz-follow-p5-mobile-unit.log`, `/tmp/wuzz-follow-p5-go.log`,
`/tmp/wuzz-follow-p5-security.log`, `/tmp/wuzz-follow-p5-web-tsc.log`,
`/tmp/wuzz-follow-p5-web-build.log`, `/tmp/wuzz-follow-p5-web-api-build.log`.
Tes awal menemukan stub native AppState ditimpa pemasangan harness; urutan
pemasangan tiruan diperbaiki dan suite diulang. Typecheck sempat menemukan
filter clear terpasang pada reader conversation, lalu dipindahkan ke kedua
reader pesan. Ini kegagalan awal lokal yang diperbaiki, bukan hasil final.
ADB, build native/keyring dan server loopback memakai eskalasi sandbox yang
disetujui automatic approval review. Tidak ada penolakan review.

## Bukti HP + CLI — 25 Desember 2026

Status awal TERBLOKIR manual telah digantikan oleh hasil berikut. Pengguna
mengizinkan satu akun pada HP tercolok dan satu melalui CLI, serta VPS bila
diperlukan. VPS tidak diperlukan: backend SQLite baru hanya mendengarkan
`127.0.0.1:18085`, diakses HP melalui `adb reverse tcp:18085 tcp:18085`.
Gate P2/P3/P4 diaktifkan bersama hanya pada fixture ini. Tidak membaca `.env`
atau menghubungkan database, Redis, R2, FCM, billing maupun kredensial VPS.

`semantic` pada HP RMX3506 dan `mhdarifsetiawan` pada CLI adalah **identitas
fixture lokal baru**, bukan sesi/data akun produksi. Password hanya dimasukkan
melalui input tersembunyi; tidak disalin ke source/log/dokumentasi/argv.
JWT dan kunci privat CLI hanya dalam memori; SQLite menyimpan hash password
fixture sesuai mekanisme aplikasi. CLI memakai interoperabilitas E2EE existing.

APK `com.wuzzchat.mobile.p5qa` / **WuzzChat P5 QA 1.51.0 (85)**, ARM64,
dipasang berdampingan dengan produksi `com.wuzzchat.mobile` **1.50.0 (84)**.
Helper signing lokal/keyring dipakai pada salinan `/tmp`, dengan `skipSmartBump`.
Gate true, endpoint loopback, Firebase dummy dan push/crash collection mati
hanya pada salinan QA. Minification/resource shrinking QA dimatikan; ini
**bukan bukti build rilis R8 teroptimasi**. Percobaan R8 awal dihentikan sebelum
selesai. Build fungsional PASS 5m1s; rebuild perbaikan PASS 1m41s, 1m39s dan 1m44s,
masing-masing verifikasi APK, instalasi `Success` dan smoke proses PASS.

| Skenario aktual | Hasil dan bukti |
| --- | --- |
| Follow privat melalui profil, accept/follow back/mutual | PASS. Pending tidak memberi DM; accept satu arah tetap DM ditolak; follow back membuat mutual dan mengaktifkan Pesan. [Profil mutual](FOLLOW_P5_EVIDENCE/profile-mutual.png). |
| Cancel/request baru dan decline | PASS. ID baru berbeda; approve ID lama 409 `FOLLOW_REQUEST_STALE` dan request baru tetap pending. Batal melalui daftar keluar menghapus arah pemohon saja; Tolak di daftar masuk mengosongkan daftar. |
| Profil sendiri/pengunjung dan daftar | PASS. Pemilik mempunyai dua tautan jumlah; pengunjung hanya jumlah follower tanpa tautan/following. Followers diperbarui realtime, empat tab dan empty state diuji. Cursor multi-halaman/retry diuji unit, belum volume perangkat. [Jumlah pemilik](FOLLOW_P5_EVIDENCE/owner-count-links.png). |
| Privasi independen | PASS. Pilihan DM tiga/call empat terlihat; simpan followers/nobody dan switch privat diverifikasi GET server, tanpa mengubah field lain. [EN gelap](FOLLOW_P5_EVIDENCE/privacy-en.png), [ID terang](FOLLOW_P5_EVIDENCE/privacy-id-light.png). |
| DM dua arah, revoke dan pemulihan | PASS. Pesan HP diterima CLI, pesan E2EE CLI terdekripsi di HP. Setelah kedua follow dihapus DM existing masih boleh. Revoke melalui HP: CLI ditolak `CONTACT_RESTRICTED` + ACK error, history utuh, arah HP tetap boleh. Pesan baru HP memulihkan izin CLI, pesan balasan ACK OK. |
| Clear terpisah revoke + cold start | PASS. Clear HP menghilangkan daftar/history tanpa mencabut izin. Pesan CLI sesudahnya muncul sendiri; force-stop/relaunch tetap hanya pesan baru. GET history HP 1, CLI 5: riwayat lawan tetap utuh. [Chat sesudah clear](FOLLOW_P5_EVIDENCE/chat-after-clear.png). |
| DM ditolak, call profil diizinkan | PASS. Pesan/composer terkunci; tombol Call memicu prepare 200 dan CLI menerima offer ber-ID. Reject peer mengakhiri panggilan; status DM sesudah call tetap false. [Profil pembatasan](FOLLOW_P5_EVIDENCE/profile-dm-denied-call-allowed.png). |
| Privacy berubah antara prepare dan offer | PASS. CLI prepare 200 ketika everyone; pemilik mengganti nobody sebelum offer. CLI mendapat `call_reject` `CONTACT_RESTRICTED` dengan ID/room cocok; HP tidak menampilkan incoming overlay. Ini bukti signaling foreground, bukan push/audio. |
| Navigasi profil → chat → kembali | PASS sesudah perbaikan busy cleanup; Pesan/Follow/Call kembali enabled. Ringkasan Settings baru juga diperiksa pada APK final. |

Perbaikan dari uji perangkat: pencarian yang DM-nya ditolak sekarang membuka
profil (long-press juga membuka profil); `FollowProfileActions` melepas busy
ketika request selesai walau fokus berpindah, dengan guard mounted;
Settings mode baru menghindari nilai privat AuthContext yang basi;
pill privat profil memakai terjemahan. Petunjuk menjelaskan persetujuan follow
berlaku bila akun privat aktif; label opsi pembaca layar juga memakai ID/EN.
Tidak mengubah audio provider.

Log final pada `/tmp/wuzz-follow-p5-device-qa/`:
`mobile-tsc-final.log`, `mobile-unit-final.log`, `backend-tests-final.log`,
`security-final.log`, `web-build-final.log`, `web-api-build-final.log`,
`apk-build-final-ui.log`, `apk-build-final-copy.log`. Typecheck PASS, unit **68/68**, backend **32 paket**,
security **10 PASS/1 WARN/0 FAIL**; build CLI web tetap gagal --showConfig,
wrapper memeriksa tipe dan prerender **26 halaman** PASS. File scaffold
`README.md`, `STATE.md`, `control.py`, `ui.py`, runner backend dan APK berada
di direktori temporer yang sama, bukan tooling produksi/artefak rilis.
Origin fixture mengizinkan loopback dan Origin web existing pada websocket
Android; CORS produk tidak diubah. Satu burst fixture SQLite sempat 503 busy,
retry 200; tidak diklaim sebagai uji beban atau kegagalan produksi.

Perintah native pada **salinan QA yang telah disiapkan**, bukan checkout utama:

```bash
/usr/bin/python3 /tmp/wuzz-follow-p5-device-qa/docs/local/build-apk-qa.py build --install --smoke --serial <serial-HP>
# Gradle yang dipanggil helper dari mobile/android/:
./gradlew :app:assembleRelease -PskipSmartBump -PreactNativeArchitectures=arm64-v8a --no-daemon
# Jalur uji UI/CLI (password melalui getpass):
adb -s <serial-HP> reverse tcp:18085 tcp:18085
python3 /tmp/wuzz-follow-p5-device-qa/control.py
python3 /tmp/wuzz-follow-p5-device-qa/ui.py dump
```

Backend runner `backend/cmd/p5qa/main.go` di salinan memanggil konfigurasi
programatik tanpa `config.Load`; binary dijalankan dengan environment kosong
`env -i PATH=/usr/bin:/bin` dan allowlist CORS fixture di atas. Regenerasi key
JWT ketika restart mengharuskan login QA ulang. Jangan arahkan akun fixture
atau APK ini ke produksi. Screenshot bukti hanya memuat data sintetis QA.

## Verifikasi tersisa dan paket berikutnya

**Berikutnya P6**, setelah penugasan terpisah; dependensi P2/P3/P4 lulus.
P7 masih menunggu P6. P7 menangani proyeksi legacy mutual/pemilih Teman,
readiness/backfill/delta, kompatibilitas, staging/cutover/rollback dan gate
bersama. Batas bukti lokal P5: belum dua HP fisik, FCM/layar terkunci/background
call/audio tersambung, Redis lintas node, matriks Android 11/16, pergantian akun
nyata pada HP, kombinasi APK lama/baru atau kondisi jaringan lambat perangkat.
Kasus lifecycle/stale/pindah akun/retry sudah diuji unit, bukan klaim perangkat.
Pengaturan seluruh enum mempunyai tes domain P2–P4; tidak semua kombinasi
disimulasikan manual. Tidak ada rekomendasi aktivasi produksi dari hasil ini.

**Cleanup PASS:** CLI ditutup dengan `{"op":"quit"}`; backend dimatikan dengan
`fuser -TERM -k 18085/tcp`, proses selesai dan pemeriksaan `fuser`/`ss` tidak
menemukan listener 18085. USB reverse dihapus (`adb reverse --remove tcp:18085`),
dump `/sdcard/wuzz-p5-qa.xml` dihapus. APK QA terakhir di-force-stop sesudah
smoke; tetap terpasang, `stopped=true`, tanpa PID. Daemon ADB host milik pengguna
tidak dihentikan. Tidak ada Metro/Next dev/Go QA/fixture PG yang ditinggal.

Gate checkout tetap `FOLLOW_CONTACT_ENABLED=false`, `USE_LIVE_BACKEND=true`;
checksum `app.json`, `package.json`, `api/config.ts`, `android/app/build.gradle`
sama dengan awal sesi uji perangkat. Perbandingan source QA dengan checkout
hanya berbeda pada config loopback/gate, remote push dan crash collection yang
memang diisolasi. Versi, ID aplikasi utama dan signing repo tidak dibump/diubah
untuk fixture. ADB memverifikasi APK produksi tetap 1.50.0 (84), QA 1.51.0 (85).
`git diff --check` dan kesamaan kedua OpenAPI PASS, branch tetap `dev`, HEAD
`ae9f67c`. Perubahan P0–P4 awal tetap ada; tidak ada commit/push/deploy/rilis
atau migrasi produksi.
