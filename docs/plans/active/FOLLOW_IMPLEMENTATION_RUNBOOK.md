# Panduan Eksekusi Follow dan Privasi Komunikasi

**Status** — P0–P6 **LULUS LOKAL**. P7: implementasi dan simulasi SQLite/PostgreSQL lokal lulus; **TERBLOKIR pada verifikasi rilis / NO-GO** (25 Desember 2026). Seal persisten mengoordinasikan backend; gate UI checkout tetap mati. Belum staging representatif, matriks APK lama/baru dua HP, Redis/push nyata dan background/layar terkunci. Tidak ada aktivasi utama, commit, push, deploy, rilis atau migrasi produksi. [File, perintah, recovery, bukti dan pekerjaan tersisa P7](FOLLOW_P7_HANDOVER.md).

Baca [rencana produk dan arsitektur](FOLLOW_RELATIONSHIPS_AND_CONTACT_PRIVACY.md) untuk aturan yang disepakati. Dokumen ini memecah pekerjaan, menentukan kontrak awal, dan menyediakan kriteria selesai per paket.

## Cara menjalankan

1. Mulai dari instruksi siap salin di bawah. Jalankan **satu paket per sesi**. Paket berikutnya membaca serah terima paket yang menjadi dependensinya.
2. Baca [PROMPT.md](../../../PROMPT.md), instruksi direktori yang berlaku, dan bagian domain yang relevan. Gunakan skill `wuzz-chat-security` untuk paket yang menyentuh otorisasi, pengiriman pesan, atau panggilan.
3. Kerjakan di `dev` atau feature branch. Periksa `git status --short` di awal dan akhir. Pertahankan perubahan pengguna dan keluar dari folder kerja dengan build sementara sudah dihentikan.
4. Di akhir sesi, isi satu baris status dan catatan serah terima di dokumen ini. Catat file, kontrak yang berubah, perintah verifikasi, hasil, dan pekerjaan yang masih terbuka. Gunakan **LULUS LOKAL**, **TERBLOKIR**, atau **TERBUKTI STAGING**, sesuai bukti. Jangan menandai paket selesai dari pemeriksaan kode saja.
5. Jika dependensi rusak, kerjakan bagian paket yang independen dan laporkan penghalang yang konkret. Minta keputusan produk hanya bila temuan mengubah perilaku yang telah disepakati atau menimbulkan risiko memperluas akses lama.
6. Tidak perlu menunggu izin untuk membuat perubahan lokal yang diminta ketika masing-masing paket ditugaskan. Ikuti `PROMPT.md` untuk commit, push, deploy, APK, migrasi produksi, dan dokumentasi.

### Instruksi siap salin ke model pelaksana

```text
Baca PROMPT.md, docs/plans/active/FOLLOW_RELATIONSHIPS_AND_CONTACT_PRIVACY.md,
dan docs/plans/active/FOLLOW_IMPLEMENTATION_RUNBOOK.md.

Kerjakan hanya paket [P0] beserta verifikasi dan dokumentasi paketnya.
Ubah [P0] menjadi ID paket lain hanya jika dependensinya sudah lulus.
Jadikan aturan produk dan kontrak panduan sebagai acuan. Kerjakan kode
di dev atau feature branch jika paket meminta implementasi.
Jangan commit, push, deploy, membuat rilis, atau menjalankan migrasi produksi.
Sebelum selesai, perbarui status dan catatan serah terima dengan file,
perintah tes, hasil, pekerjaan tersisa, dan paket berikutnya.
```

### Urutan paket

| ID | Cakupan | Dependensi | Status terakhir |
|---|---|---|---|
| P0 | Inventaris, kontrak, dan data historis | — | LULUS LOKAL — [bukti dan kontrak](FOLLOW_P0_HANDOVER.md) |
| P1 | Skema, model penyimpanan, dan backfill | P0 | LULUS LOKAL — [bukti dan recovery](FOLLOW_P1_HANDOVER.md) |
| P2 | Domain follow, blokir, status, dan endpoint | P1 | LULUS LOKAL — [kontrak, tes dan gate](FOLLOW_P2_HANDOVER.md) |
| P3 | Kebijakan DM dan dua tindakan terpisah | P2 | LULUS LOKAL — [kontrak, race test dan batas verifikasi](FOLLOW_P3_HANDOVER.md) |
| P4 | Kebijakan telepon dan jalur panggilan dari profil | P2 | LULUS LOKAL — [kontrak, tes dan gate](FOLLOW_P4_HANDOVER.md) |
| P5 | API dan antarmuka mobile | P2, P3, P4 | LULUS LOKAL — typecheck/68 berkas unit, APK QA + dua akun HP/CLI fixture lokal; [hasil dan batas](FOLLOW_P5_HANDOVER.md) |
| P6 | API dan antarmuka web | P2, P3, P4 | LULUS LOKAL — build/typecheck, 7 unit/9 cache, 18 skenario browser dua akun; [bukti dan batas](FOLLOW_P6_HANDOVER.md) |
| P7 | Kompatibilitas, simulasi cutover, verifikasi rilis | P1–P6 | TERBLOKIR verifikasi rilis — simulasi lokal lulus; [NO-GO dan sisa P7](FOLLOW_P7_HANDOVER.md) |

## Kontrak yang dipakai antar paket

**Hasil P0:** detail payload, error, paginasi, proyeksi legacy, pemetaan privasi dan
strategi checkpoint ditetapkan di [serah terima P0](FOLLOW_P0_HANDOVER.md).
Tabel ringkas di bawah dibaca bersama kontrak tersebut. Endpoint P2, revoke DM P3 dan prepare/enforcement call P4 tersedia lokal dengan gate tertutup.
P1 menetapkan skema dan API store migrasi pada [serah terima P1](FOLLOW_P1_HANDOVER.md).
`reply_permission` adalah nama kolom final izin masuk. P7 menggantikan gate tetap P2 dengan seal `follow_contact_cutover`; tanpa seal backend tetap legacy, paused menolak startup, active menegakkan follow/DM/call/kompatibilitas bersama. Recovery tidak mematikan enforcement. Lihat serah terima P7 untuk protokol offline dan batas bukti.

### Penyimpanan dan evaluasi

- Tulis follow aktif satu baris per arah per tenant. Gunakan `accepted` untuk arah aktif, `pending` untuk permintaan privat, dan `declined` untuk cooldown jika diperlukan. Beri setiap permintaan baru identitas yang berbeda, termasuk setelah batal dan meminta ulang.
- Aturan DM `everyone | friends | followers`. Aturan telepon `everyone | friends | followers | nobody`. Default pendaftaran baru adalah publik, DM `everyone`, dan telepon `friends`. Blokir berlaku sebelum aturan lain.
- Gunakan status izin masuk pada baris anggota DM. `unopened` belum pernah memperoleh pengecualian DM, `allowed` boleh menerima balasan tanpa memeriksa aturan pembuka lagi, dan `revoked` mencabut pengecualian. Status tampilan riwayat tetap terpisah.
- DM baru yang benar-benar kosong dan lolos aturan penerima membuka kedua arah setelah pesan pertama berhasil dipersistensikan. Untuk chat historis satu arah dan percakapan yang sudah punya keputusan izin, pesan baru milik B hanya dapat memberi atau memulihkan izin **masuk ke B**. Pesan A yang masuk karena aturan B mengizinkannya tidak mengubah status `revoked` milik B. DM historis tanpa bukti pesan mulai dari pemeriksaan aturan penerima yang sama seperti DM baru. Pertahankan keputusan cabut izin pada ruang yang sudah pernah diblokir agar unblock tidak memulihkan izin lama.
- Backfill DM historis berdasarkan pengirim. Jika A pernah mengirim, buka izin masuk ke A supaya B bisa membalas. Bila B juga pernah mengirim, buka kedua arah. Retensi dan penanda penghapusan tidak dipakai untuk menghidupkan kembali riwayat. Jika bukti hilang, periksa aturan penerima pada pesan berikutnya.

### API untuk web dan mobile

Pertahankan nilai wire dalam bahasa Inggris. Gunakan label ID dan EN dari klien untuk tampilan. P0 boleh memilih URL alternatif yang lebih sesuai dengan router, dengan syarat mencatatnya untuk seluruh paket sebelum klien memakai kontrak tersebut.

| Operasi | Target kontrak |
|---|---|
| Follow, unfollow, batal | `PUT/DELETE /api/follows/{target_id}`. Balasan PUT berisi status directional dan ID permintaan bila pending. DELETE idempoten. |
| Review privat | `PATCH /api/follows/requests/{request_id}` dengan `decision: accept\|decline`. Hanya akun tujuan berhak memutuskan permintaan yang masih berlaku. |
| Daftar sendiri | `GET /api/follows/followers`, `GET /api/follows/following`, dan `GET /api/follows/requests?direction=incoming\|outgoing`. Respons paginasi berisi `items`, `next_cursor`, dan `has_more`. |
| Status hubungan | `GET /api/follows/status/{target_id}`. Kembalikan `outgoing_status`, `incoming_status`, `is_mutual`, `can_start_dm`, `can_send_dm`, dan `can_call` untuk pemanggil. Gunakan proyeksi blokir yang diizinkan. |
| Ringkasan profil | Tambahkan `follower_count` untuk pengunjung, serta `following_count` untuk respons milik sendiri. Endpoint daftar selalu mengambil pemilik dari sesi saat ini. |
| Pengaturan sendiri | Usulan `GET/PATCH /api/auth/me/contact-privacy` untuk `is_private_account`, `dm_privacy`, dan `call_privacy`. PATCH hanya menulis field yang hadir. Enum invalid ditolak. Profil lama tetap bisa menyimpan field profil yang sah. |
| Hapus chat sendiri | Pakai alur clear yang ada. Bila daftar belum menyembunyikan room yang sudah dibersihkan, tambahkan perilaku tampilan pada daftar sendiri dengan mengandalkan batas waktu clear server. |
| Akhiri izin membalas | `DELETE /api/conversations/{id}/reply-permission`. Cabut izin masuk milik pemanggil, perbarui status untuk kedua klien sesuai kewenangan, dan pertahankan riwayat. |
| Siapkan panggilan | Usulan `POST /api/calls/prepare` dengan `target_user_id`, mengembalikan `room_id` setelah validasi izin telepon. WS offer memeriksa ulang kebijakan. |

## P0 — Inventaris dan keputusan teknis yang memengaruhi migrasi

**Batas kerja** — Baca kode dan tulis hasil inventaris di catatan serah terima. Belum mengaktifkan aturan baru. Gunakan fixture atau data yang telah dianonimkan jika perlu menghitung contoh.

1. Telusuri titik masuk dari [router](../../../backend/internal/app/router.go), [wiring](../../../backend/internal/app/wire.go), [handler koneksi](../../../backend/internal/api/connection_handler.go), [handler chat](../../../backend/internal/api/chat_handler.go), dan [WS client](../../../backend/internal/ws/client.go). Catat alur pesan, forward, call offer, push, block, dan clear yang benar-benar dilalui.
2. Petakan penyimpanan preferensi lama dari [handler profil](../../../backend/internal/api/auth_handler.go), [profileDraft mobile](../../../mobile/src/utils/profileDraft.ts), dan penggunaannya di [profil mobile](../../../mobile/src/screens/UserProfileScreen.tsx). Bedakan metadata yang ditulis, guard UI yang membaca metadata, dan guard server yang saat ini memakai akun privat.
3. Gunakan pemetaan konservatif sebagai titik awal. Akun privat lama tetap menerima hanya Teman untuk DM dan telepon. Untuk akun publik, pertahankan nilai `friends` yang valid bila jalur klien lama yang didukung menggunakannya. Untuk akun publik tanpa pembatas historis, pertahankan `everyone`. Jika bukti menunjukkan perilaku produksi lain atau fitur memiliki sumber pengaturan lain, tulis tabel temuan dan eskalasi hanya keputusan yang dapat memperluas izin. Pisahkan pemetaan ini dari default akun baru yang telah disepakati.
4. Temukan cara migrasi satu kali yang cocok dengan inisialisasi skema saat ini. Audit format baris pesan untuk membedakan sistem, panggilan, dan user. Gunakan metadata pesan, tipe, atau identitas pengirim yang bisa diverifikasi tanpa membaca plaintext.
5. Tulis payload final yang dipakai P2–P6, daftar calling path aktual, status yang bisa diproyeksikan ke klien lama, serta daftar perubahan yang perlu feature gate atau cutover. Bila belum ada akses staging atau dataset representatif, tulis itu di catatan dan lanjutkan paket lokal berdasarkan fixture yang mewakili kasus.

**Bukti selesai** — Tabel pemetaan privasi untuk privat/publik, metadata kosong, invalid, dan nilai `friends`. Daftar jalur tulis pesan atau signaling yang perlu enforcement. Perintah untuk mengulang audit. Kesepakatan kontrak antar paket di catatan serah terima.

## P1 — Skema, backfill, dan isolasi

**Batas file utama** — `backend/internal/store`, migrasi atau test fixture yang dipakai store. Rujuk [skema SQL](../../../backend/internal/store/sql.go), [user store](../../../backend/internal/store/user_store.go), dan [account eraser](../../../backend/internal/store/account_eraser.go).

1. Tambahkan tabel `user_follows`, kolom aturan kontak pengguna, dan satu kolom status izin masuk pada `conversation_members`. Gunakan strategi default akun lama versus akun baru yang dapat dibuktikan dengan fixture akun pra-migrasi. Sediakan indeks untuk lookup arah dan paginasi daftar kedua sisi.
2. Siapkan prosedur backfill berversi. Salin dua arah dari accepted lama yang valid, pertahankan blokir, dan arsipkan semantik pending/declined lama tanpa membuat permintaan baru. Backfill DM per pengirim sesuai keputusan. Gunakan checkpoint tahan-jalankan-ulang. Rerun setelah aktivasi tidak boleh menghidupkan follow yang dihapus, mengembalikan izin yang dicabut, atau menimpa preferensi.
3. Cakup penghapusan akun pada kedua arah. Verifikasi bahwa data legacy tidak berasal dari tenant berbeda dan catat anomali tanpa membocorkan isi pesan.
4. Berikan fixture dan cara menjalankan migrasi SQLite dan PostgreSQL. Pisahkan penambahan skema dari aktivasi feature gate. Tes lokal dapat memakai PostgreSQL uji yang tersedia, dan P7 memverifikasi satu kali lagi pada staging.

**Bukti selesai** — Fresh DB, DB upgrade, dan rerun lulus. Fixture berisi satu mutual, satu pending, satu blocked, chat kedua arah, chat satu arah dengan penanda hapus, chat kosong, dan dua tenant. Dokumen menyebut penanda migrasi dan tindakan saat job tidak tuntas.

## P2 — Follow, review privat, profil, dan blokir

**Batas file utama** — `backend/internal/connection`, `backend/internal/api`, `backend/internal/app`, query Wuzz Grid, kontrak API. Gunakan paginasi dan pembatas yang sesuai dari domain lama.

1. Implementasikan follow/unfollow, approve/decline, cancel, status, permintaan, daftar sendiri, serta jumlah profil. Gunakan query bertenant, kondisi request ID aktif, dan perubahan atomik agar approve dari notifikasi lama tidak menerima request baru. Jika blokir beradu dengan follow/approve, hasil akhir tidak boleh menyisakan follow aktif untuk pasangan terblokir.
2. Validasi status privat dari server. Pending tidak mendapat izin berbasis follower dan tidak menaikkan jumlah. Kebijakan saat profil berubah. Follow yang sudah aktif dipertahankan, dan permintaan lama tetap menunggu persetujuan. Uji dua permintaan silang menghasilkan mutual hanya setelah kedua arah aktif.
3. Pertahankan rute blokir dan unblock yang kompatibel. Blokir menghapus dua arah, termasuk pending. Unblock tidak memulihkan follow. Sambungkan pencabutan izin DM bersama P3 pada titik transaksi yang sama.
4. Implementasikan pengaturan kontak sendiri. Perubahan metadata lama tidak menimpa enum baru. Tunjukkan jumlah following dan daftar hanya pada sesi pemilik. Verifikasi filter mutual dan privacy opt-out pada [papan skor Wuzz Grid](../../../backend/internal/game/infra/sql_repository.go).
5. Perbarui `docs/BACKEND_API.md` dan kedua salinan OpenAPI untuk operasi yang sudah ada di paket ini. Usulan kontrol **Hapus follower** dan push follow publik tetap pilihan terpisah. Persetujuan privat dan visibilitas permintaan sudah termasuk cakupan wajib.

**Bukti selesai** — Tes paket `connection`, `api`, `game`, dan `store` relevan lulus. Uji daftar pemilik, isolasi tenant, pending, kuota, approve stale, dan block/unblock. Berikan contoh request dan response siap dipakai klien.

## P3 — DM, pencabutan izin, dan hapus chat sendiri

**Batas file utama** — `backend/internal/store`, `messaging`, `ws`, `api`, dan kontrak API. Koordinasikan dengan P2 agar hanya ada satu sumber aturan.

1. Temukan jalur persistensi yang digunakan nyata. WS `onMessage` memakai `SaveMessageWithResult`. Audit juga `SaveWithResult` dan `ForwardMessage` di [SQL message store](../../../backend/internal/store/sql.go), lalu telusuri handler dan adapter lain yang mencapai fungsi tersebut. Masukkan pemeriksaan ke jalur penyimpanan DM agar rute lain tidak melewatinya.
2. Dalam satu transaksi, validasi tenant dan room, membership, blokir, izin masuk penerima dan aturan pembuka, lalu simpan pesan baru serta perubahan izin. Perlakukan duplikat yang sudah tersimpan sebagai retry dengan scope pesan, room, dan pengirim yang benar. Jangan terbitkan push atau broadcast sebelum sukses. Uji persaingan send, revoke, block, dan retry, serta dampak forward ke beberapa room.
3. Implementasikan endpoint **Akhiri izin membalas** per akun per DM. Sinkronkan invalidasi composer pada perangkat terkait. Implementasikan **Hapus chat untuk saya** melalui state clear per akun. Uji pesan baru memunculkan chat tanpa menampilkan riwayat yang sudah dibersihkan.
4. Tolak typing yang dapat menjangkau penerima pada percakapan yang belum mengizinkan kontak. Pertahankan alur lampiran, enkripsi pesan, edit, receipt, riwayat, grup, dan ruang direct dengan konsep self-chat yang sudah ada.

**Bukti selesai** — Uji pesan gagal simpan, duplikat, first-message, chat historis satu arah, revoke per arah, restore oleh pesan pengguna yang mencabut, penghapusan pesan, dan blokir setelah socket terkoneksi. Dua klien tidak perlu memercayai state lokal untuk boleh mengirim.

## P4 — Panggilan independen dari DM

**Batas file utama** — `backend/internal/connection`, `ws`, `api`, `app`, dan kontrak API. Mulai dari `PrivacyCallChecker.IsCallAllowed` dan `onCallSignaling`.

1. Gunakan kebijakan telepon penerima dan blokir untuk setiap offer baru. Ambil pasangan dari room direct tervalidasi. Bila pemeriksaan gagal, hentikan offer sebelum dering atau push lintas perangkat dan beri pemanggil respons yang dapat ditangani.
2. Sediakan operasi persiapan panggilan untuk akun yang boleh menerima telepon walaupun DM dibatasi. Room direct yang disiapkan untuk signaling tidak memberi hak DM. Pemeriksaan kedua tetap terjadi pada offer.
3. Pertahankan identitas sesi dan alur signaling, pengaturan telepon keluar, serta panggilan yang sudah tersambung ketika pengaturan berubah. Tinjau integrasi notifikasi yang ada. Jangan menambah mekanisme audio baru.

**Bukti selesai** — Matriks empat opsi panggilan, lintas tenant, blokir, panggilan dari profil tanpa DM, perubahan privasi di antara prepare dan offer, dan tidak ada notifikasi ke penerima untuk panggilan yang ditolak.

## P5 — Mobile

**Batas file utama** — `mobile/src/api`, `context`, `screens`, `components`, `navigation`, `services/sqliteStorage.ts`, dan terjemahan. Ikuti [desain mobile](../../../mobile/DESIGN.md).

1. Tambahkan tipe dan API sesuai kontrak backend yang telah diverifikasi. Gantikan jalur `ConnectionContext` yang menghasilkan `can_message` dan `can_call` dari cache teman. Cache per akun dan tenant untuk display, lalu rekonsiliasi saat fokus, resume, dan sesudah mutasi.
2. Implementasikan profil pengunjung dengan jumlah follower dan status follow. Di profil sendiri, tampilkan dua angka yang membuka daftar pemilik. Bangun permintaan masuk/keluar, approve/decline, cancel, dan error sementara mengikuti komponen yang sudah ada.
3. Tambahkan tiga kontrol privasi. Pisahkan dua tindakan chat. Gunakan status aktual server untuk composer dan tombol telepon. Ganti jalur profil yang semula memanggil `startDirectChat` untuk telepon dengan persiapan panggilan.
4. Lengkapi label ID/EN, state kosong, jaringan lambat, stale response saat berpindah profil, dan rollback optimistic state. Jangan membuka composer atau panggilan dari dugaan UI.

**Bukti selesai** — `npx tsc --noEmit`, tes unit yang menyentuh perubahan, dan skenario manual dari dua akun. Uji resume chat setelah clear, follow privat lewat profil, dan penolakan panggilan.

## P6 — Web

**Batas file utama** — `frontend/app/chat`, profil dan pengaturan akun yang digunakan pengguna, `frontend/lib`, serta terjemahan jika tersedia. Baca `frontend/AGENTS.md`, desain web, dan referensi Next lokal yang diminta repo.

1. Gunakan kontrak yang sama dengan mobile. Ikuti jalur profil sendiri dan profil kontak terpasang, termasuk link dari pencarian. Tambahkan jumlah, daftar hanya pemilik, approve atau cancel, serta pengaturan DM dan telepon.
2. Implementasikan status hubungan dan dua aksi pada chat. Pisahkan pemuatan room untuk telepon dari hak kirim DM. Selaraskan label, fokus keyboard, aria, serta loading, empty state, dan error jaringan.
3. Gunakan token desain dan komponen dialog yang sudah ada. Uji route aktual yang digunakan pengguna dan data yang tampil pada dua akun.

**Bukti selesai** — `npm run build` dari frontend, skenario browser dua akun, serta cek daftar lokal dan server tidak membuka data Following milik pengunjung.

## P7 — Kompatibilitas, cutover, dan verifikasi

**Batas kerja** — Integrasi paket sebelumnya, tes, dokumen, dan simulasi staging jika telah tersedia dan diizinkan. Jalur produksi mengikuti aturan otorisasi repo.

1. Simulasikan database historis dan versi aplikasi bersama. Backend mengotorisasi semua versi dengan aturan yang sama. APK lama boleh memakai operasi aman yang dapat diproyeksikan ke kontrak lama. Operasi yang ambigu harus memberi status upgrade yang jelas tanpa menambah follow, membatalkan blokir, atau melonggarkan privasi.
2. Uji preflight skema, backfill, rekonsiliasi delta dan cutover. Pastikan rollback mempertahankan aturan keselamatan kontak. Jalankan staging dengan data sintetis atau data yang sudah dianonimkan. Catat hitungan agregat sebelum dan sesudah.
3. Jalankan `go test -v ./...` dan `go vet ./...` di backend, build web, verifikasi TypeScript mobile dan tes unit relevan, serta tes kedua salinan OpenAPI. Uji PostgreSQL dan SQLite, dua akun lintas perangkat, push terhadap offer yang ditolak, dan state aplikasi background/layar terkunci dengan APK lama serta APK baru.
4. Sinkronkan spesifikasi domain, dokumentasi API, skema, progres, status produk, dan panduan operasional bila ada gate atau prosedur cutover. Catat hasil sebagai lokal atau staging. Siapkan ringkasan kesiapan serta pendampingan operasional jika nanti pengguna meminta rilis.

**Bukti selesai** — Checklist staging berisi bukti per skenario, keputusan go/no-go dengan alasan teknis, dan recovery yang bisa dipraktikkan. Perubahan kode backend yang selesai dilaporkan dengan instruksi deploy yang disyaratkan `PROMPT.md`; eksekusi deploy mengikuti otorisasi terpisah.

## Format serah terima tiap paket

```text
Paket:
Status:
File dan kontrak yang berubah:
Perintah dan hasil verifikasi:
Belum diverifikasi:
Temuan yang memengaruhi paket berikutnya:
Paket berikutnya:
```

### Riwayat pelaksanaan

### P0 — 24 Desember 2026 (`dev`, baseline `ae9f67c`)

- **Status:** LULUS LOKAL, hanya inventaris/kontrak. P1 tidak dikerjakan.
- **File dan kontrak yang berubah:** `FOLLOW_P0_HANDOVER.md` memuat audit caller
  aktual, tabel privasi historis, bukti pesan tanpa plaintext, ledger migrasi yang
  perlu dibuat P1, payload final P2–P6, proyeksi legacy dan cutover. Fixture sintetis
  ada di `follow-p0-fixtures.py`. Status disinkronkan pada runbook ini, rencana
  produk, README aktif, `docs/domains/USER_CONNECTIONS.md`, `docs/PROGRESS.md`, dan
  `docs/progress/BACKEND.md`. Tidak ada perubahan API runtime/OpenAPI/skema.
- **Perintah dan hasil verifikasi:** `python3 docs/plans/active/follow-p0-fixtures.py -v`
  PASS 3 metode (13 baris privasi, 9 kasus DM, marker delete/clear);
  `cd backend && GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...` PASS
  32 paket bertes (Groq live dan Redis integration SKIP). Akses loopback tes
  di luar sandbox disetujui auto-review; cache default sebelumnya read-only.
  Dari root, `GOCACHE=/tmp/wuzz-follow-p0-go-cache bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`
  PASS=10 WARN=1 FAIL=0 termasuk go vet; govulncheck tidak tersedia.
  `cd frontend && npm run build` gagal pada CLI TypeScript `--showConfig`;
  `node /tmp/wuzz-follow-p0-next-build.cjs` dari frontend PASS type check dan
  prerender 26 halaman memakai API TypeScript, tanpa skip error. Isi wrapper dan
  lokasi log dicatat di serah terima. `cmp docs/openapi.yaml backend/internal/api/openapi.yaml`
  dan `git diff --check` PASS.
- **Belum diverifikasi:** staging, distribusi data historis, PostgreSQL representatif,
  APK/browser dua akun, push nyata, persaingan mutasi fitur baru, cutover/rollback.
  Fixture bukan tes implementasi migrasi maupun kebijakan fitur baru.
- **Temuan berikutnya:** publik dengan metadata friends harus dipertahankan per
  field; privat lama friends/friends berbeda dari default baru everyone/friends.
  Guard metadata hanya ada di profil mobile. Store belum menegakkan kebijakan
  kontak; forward multi-target dan hub generik harus dicakup P3. P4 harus mencakup
  callback riwayat serta pending offer. Clear sudah menyembunyikan room sesuai
  batas waktu server. Tidak ada keputusan produk yang perlu memperluas akses.
- **Paket berikutnya:** P1 (skema/model/backfill), setelah ditugaskan. Gunakan
  [kontrak dan keputusan P0](FOLLOW_P0_HANDOVER.md); jangan aktifkan fitur selama
  penambahan skema/backfill. Tidak ada commit, push, deploy, rilis, atau migrasi produksi.


### P1 — 24 Desember 2026 (`dev`, baseline `ae9f67c`)

- **Status:** LULUS LOKAL, tes saja pada SQLite dan PostgreSQL 16. Hanya P1;
  P2 tidak dikerjakan. Tidak ada aktivasi atau migrasi produksi.
- **File dan kontrak yang berubah:** `backend/internal/store/follow_contact_schema.go`,
  `follow_contact_backfill.go`, `follow_contact_backfill_test.go`, `sql.go`,
  `user_store.go`, `oauth_store.go`, `account_eraser.go`, dan
  `backend/cmd/follow-contact-migrate/main.go`. Skema arah follow, enum kontak,
  `reply_permission`, arsip legacy, snapshot dan ledger `follow_contact_v1`.
  Startup hanya DDL; writer signup/external/OAuth baru menulis publik +
  everyone/friends. Detail file, indeks, API store, prosedur pause dan recovery di
  [serah terima P1](FOLLOW_P1_HANDOVER.md). Dokumen sinkron: domain koneksi,
  arsitektur, konteks backend, progres umum/backend, status produk, roadmap,
  operasi, indeks/rencana aktif dan handover. Tidak ada kontrak API runtime baru.
- **Perintah dan hasil verifikasi:** dari backend,
  `GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...` PASS 32 paket bertes;
  satu run penuh dengan PG_TEST_ADMIN_DSN lokal juga PASS. Groq live/Redis
  integration SKIP; PostgreSQL optional pada run terakhir tanpa DSN diuji
  terpisah. Dengan `PG_TEST_ADMIN_DSN=postgres://bms-del112@127.0.0.1:54329/postgres?sslmode=disable`
  dan cache yang sama, `go test -race -v ./internal/store -run 'Test(FollowContact|MapLegacyContact)' -count=1`
  PASS 5 metode (8 subtes DB), termasuk schema failure/empty phase, rollback,
  dua worker, upgrade/fresh/rerun, isolasi, account erasure dua arah dan matriks
  privasi. `go vet ./...` PASS. Scan skill dari root PASS=10 WARN=1 FAIL=0;
  govulncheck tidak tersedia. Build binary runner dan smoke schema/backfill/rerun
  PASS kedua DB. `npm run build` gagal CLI TypeScript --showConfig; workaround
  `node /tmp/wuzz-follow-p0-next-build.cjs` PASS tipe dan prerender 26 halaman.
  `cmp docs/openapi.yaml backend/internal/api/openapi.yaml` dan `git diff --check`
  PASS. Tidak ada kode mobile berubah. Log dan cara ulang tersimpan di handover.
- **Belum diverifikasi:** staging, volume/data historis representatif, biaya DDL,
  pause writer/gate/delta/cutover/recovery P7, APK/browser dua akun, push nyata,
  enforcement DM/call baru dan persaingan mutasi domain runtime.
- **Temuan berikutnya:** snapshot menyimpan scope ID, bukan nilai sumber;
  backfill memerlukan pause writer legacy. Rerun completed adalah no-op permanen,
  jangan menghapus marker untuk rekonsiliasi delta. Arsip bukan approval baru.
  SQLite FK harus diaktifkan per koneksi; P2 wajib tetap memvalidasi tenant.
  `allowed|revoked|unopened` terpisah dari clear; block historis memaksa revoked
  kedua arah. Runner tidak menambahkan gate runtime atau aktivasi fitur.
- **Paket berikutnya:** P2 setelah penugasan terpisah. Tidak ada commit, push,
  deploy, rilis, atau migrasi produksi. PostgreSQL uji dihentikan setelah verifikasi.


### P2 — 24 Desember 2026 (`dev`, baseline `ae9f67c`)

- **Status:** LULUS LOKAL, tes saja pada SQLite/PostgreSQL 16. Hanya P2;
  P3–P7 belum dikerjakan. Gate tetap tertutup; tidak ada aktivasi/migrasi produksi.
- **File dan kontrak yang berubah:** `connection/follow.go`,
  `connection/infra/follow_repository.go`, `shared/contactpolicy/rules.go`,
  `store/contact_lock.go`, DDL follow_attempts dan account erasure;
  service/repository legacy untuk transaksi block/unblock dan write kondisional;
  `api/follow_handler.go` serta auth/chat/connection handler; wiring/router,
  field event WS, query mutual game dan tesnya. Sembilan operasi baru pada tujuh
  path, owner-only lists/counts, preferensi kontak tervalidasi, request ID aktif,
  kuota durable, cooldown dan invalidasi sesudah commit. API dan kedua OpenAPI
  sinkron. Daftar file lengkap dan contoh klien di [serah terima P2](FOLLOW_P2_HANDOVER.md).
- **Perintah dan hasil verifikasi:** dari backend,
  `GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...` PASS 32 paket bertes.
  Dengan `PG_TEST_ADMIN_DSN=postgres://bms-del112@127.0.0.1:54329/postgres?sslmode=disable`
  dan cache yang sama,
  `go test -race -v ./internal/connection ./internal/game ./internal/store -run 'Test(Follow|ContactPolicy|MapLegacyContact|Board_Follow)' -count=1`
  PASS 3 paket / 12 metode, termasuk SQLite/PostgreSQL, stale/cancel, kuota,
  tenant/cursor/owner, transisi privat, no partial write, erasure dan rollback
  trigger, block–follow–approve dan regresi P1. Dari root scan skill PASS=10
  WARN=1 FAIL=0 termasuk go vet; govulncheck tidak tersedia. `npm run build`
  frontend gagal CLI --showConfig seperti P0/P1; wrapper API TypeScript existing
  PASS tipe dan prerender 26 halaman. Kedua OpenAPI identik, YAML unique keys /
  343 referensi lokal PASS, `git diff --check` PASS. Groq live/Redis integration
  SKIP pada suite penuh; PostgreSQL opsional diverifikasi lewat race suite.
- **Belum diverifikasi:** staging/data historis/volume dan query plan representatif,
  fanout Redis/perangkat nyata, push, browser/APK dua akun, enforcement P3/P4,
  readiness/pause/delta/cutover/rollback P7. Build CLI web standar masih gagal
  lingkungan. Tidak ada kode mobile/frontend berubah.
- **Temuan berikutnya:** gunakan lock akun berurutan sebelum lock room/pesan dan
  evaluator shared/contactpolicy agar tidak menduplikasi aturan. Block sudah
  revoke atomik; P3 harus memakai transaksi/protokol yang sama untuk send/revoke.
  Jangan membuka Ready=false sebelum P3/P4 dan cutover P7. P7 juga harus
  mengalihkan constructor game ke mutual serta proyeksi/penolakan legacy.
  Request arsip P1 bukan approval baru; marker completed tetap no-op.
- **Paket berikutnya:** P3, setelah penugasan terpisah (P4 juga memenuhi dependensi
  P2, belum dimulai). PostgreSQL sintetis dihentikan. Perubahan awal P0/P1
  dipertahankan; tidak ada commit, push, deploy, rilis atau migrasi produksi.


### P3 — 24–25 Desember 2026 (`dev`, baseline `ae9f67c`)

- **Status:** LULUS LOKAL, tes saja pada SQLite/PostgreSQL 16 sintetis. Hanya P3;
  P4–P7 belum dikerjakan. Gate follow dan DM tetap tertutup.
- **File dan kontrak:** guard transaksi `store/dm_contact_policy.go`, Save dan
  forward SQL, scope duplikat SQL/memory, self-chat lookup, adapter/service
  messaging, handler suffix revoke dan clear terpisah, client/Hub WS, wiring,
  tes integration/HTTP/router/WS; API dan kedua OpenAPI sinkron. Daftar lengkap,
  contoh klien dan keputusan transaksi di [serah terima P3](FOLLOW_P3_HANDOVER.md).
- **Verifikasi:** `GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...` PASS
  32 paket bertes. Dengan PG_TEST_ADMIN_DSN lokal dan cache sama,
  `go test -race -v ./internal/connection ./internal/ws ./internal/app ./internal/store -run 'Test(DMContact|Follow|ContactPolicy|MapLegacyContact)' -count=1`
  PASS 4 paket / 20 metode, termasuk SQLite/PostgreSQL, rollback, send–revoke,
  send–block, retry, clear, forward batch, gate dan regresi P1/P2. Scan keamanan
  PASS=10 WARN=1 FAIL=0 termasuk go vet; govulncheck tidak tersedia. TypeScript
  web/mobile dan 63/63 berkas unit mobile PASS. Build web CLI tetap gagal
  --showConfig; wrapper API TypeScript existing PASS tipe/prerender 26 halaman.
  OpenAPI identik, YAML unique keys/345 refs/139 path dan diff whitespace PASS.
- **Belum:** staging/data historis/volume/biaya lock representatif, Redis/FCM/
  perangkat nyata, composer P5/P6, call P4, readiness/pause/delta/cutover/rollback
  P7. Event best effort tanpa outbox. Tidak ada aktivasi atau migrasi produksi.
- **Temuan berikutnya:** ikuti lock akun terurut P2/P3 sebelum room, evaluator
  shared/contactpolicy, dan jangan membuka izin DM dari room signaling P4.
  Clear memakai cutoff; revoke hanya izin masuk aktor; retry tidak memulihkan.
  Perbaikan self-chat, scope duplikat dan fallback persist-before-fanout juga
  berlaku sebelum cutover. Build web CLI masih keterbatasan lingkungan existing.
- **Paket berikutnya:** P4 setelah penugasan terpisah; P5/P6 menunggu P4. Perubahan
  awal P0–P2 dipertahankan; tidak ada commit, push, deploy, rilis atau migrasi produksi.

### P4 — 25 Desember 2026 (`dev`, baseline `ae9f67c`)

- **Status:** LULUS LOKAL, tes saja pada SQLite/PostgreSQL 16 sintetis. Hanya P4;
  P5–P7 belum dikerjakan. Gate follow/DM/call tetap tertutup.
- **File dan kontrak:** `connection/call_policy.go`, `connection/infra/call_policy.go`,
  `api/call_handler.go`, `ws/call_policy.go`, integrasi checker/signaling/hub/
  wire/router, empat berkas tes P4. `POST /api/calls/prepare` membuat/memakai room
  signaling tanpa hak DM; setiap offer baru memeriksa empat opsi call penerima,
  block, live user, tenant/type/pasangan tepat sebelum state/fanout/broker/push.
  Penolakan call_reject hanya ke soket caller, dengan ID/room/code umum.
  Domain calling/koneksi, API/kedua OpenAPI, konteks backend, security, operasi,
  progres, status produk/roadmap, primer dan rencana aktif disinkronkan. Daftar
  lengkap/kontrak klien di [serah terima P4](FOLLOW_P4_HANDOVER.md).
- **Verifikasi:** `GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...` PASS
  32 paket/753 metode. Dengan PG_TEST_ADMIN_DSN fixture dan cache sama,
  `go test -race -v ./internal/connection ./internal/ws ./internal/app ./internal/store -run 'Test(CallContact|DMContact|Follow|ContactPolicy|MapLegacyContact)' -count=1`
  PASS 4 paket/30 metode. Bukti: matriks 4 aturan × 5 hubungan, caller nobody,
  perubahan setelah prepare, block, DM independen, isolasi/tombstone/error,
  prepare serentak/rollback, 8 race offer–privacy dan 8 offer–block per driver,
  HTTP/rate/gate, dua perangkat penerima, spy dispatcher push/broker, SDP dan
  lifecycle answered. Scan PASS=10 WARN=1 FAIL=0 (go vet termasuk); OpenAPI
  identik, unique keys/350 refs/140 path dan whitespace PASS. TypeScript
  web/mobile dan 63/63 unit mobile PASS. Build CLI web gagal existing --showConfig;
  wrapper API TypeScript PASS tipe/prerender 26 halaman.
- **Belum:** staging/data/latensi lock representatif, Redis/FCM/web push/perangkat
  nyata, UI P5/P6 dan readiness/delta/kompatibilitas/cutover/rollback P7. Push
  existing asinkron; tidak menarik pekerjaan dari offer yang sudah lolos.
  Lifecycle/state sesi tetap existing/node-local. Tidak ada audio/skema baru.
- **Paket berikutnya:** P5 setelah penugasan (P6 juga memenuhi dependensi P2–P4).
  Pakai prepare dari profil dan can_call server independen DM; tangani call_reject
  ber-ID/room/code dan refresh status saat fokus/resume/mutasi. Jangan membuka
  gate terpisah. Fixture PG 54329 dihentikan dan port bersih. Perubahan P0–P3
  dipertahankan; tanpa commit, push, deploy, rilis atau migrasi produksi.


### P5 — 25 Desember 2026 (`dev`, baseline `ae9f67c`)

- **Status:** LULUS LOKAL. Implementasi, tes otomatis dan skenario manual HP
  RMX3506 + CLI pada fixture lokal lulus. Hanya P5, tanpa aktivasi/produksi.
- **File/kontrak:** `mobile/src/api/follows.ts`, `hooks/useFollowResource.ts`,
  `utils/followState.ts`, komponen `follow/`, `FollowListScreen`, integrasi profil/
  chat/pengaturan/pencarian/navigation, `ConnectionContext`, `CallContext`,
  `ConversationContext`, `MessageContext`, WS dan SQLite lokal. Tiga kontrol
  privat/DM/call; dua tindakan clear/revoke; prepare call terpisah DM; cutoff
  cache lokal tahan cold start dan identitas offer. Label ID/EN dan lima berkas
  unit baru. Manifest, kontrak, dokumentasi sinkron serta batas lengkap di
  [serah terima P5](FOLLOW_P5_HANDOVER.md).
- **Perintah/hasil:** `cd mobile && npx tsc --noEmit` PASS dan `npm run test:unit`
  PASS 68/68 berkas. `cd backend && GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...`
  PASS 32 paket bertes, opsional live/Redis/PG SKIP. Scan security dari root
  dengan cache sama PASS=10 WARN=1 FAIL=0 termasuk go vet. Frontend tsc PASS;
  `npm run build` masih gagal existing CLI TypeScript --showConfig, wrapper API
  TypeScript P0/P4 PASS tipe/prerender 26 halaman. OpenAPI identik dan whitespace
  PASS. Tidak mengubah kode backend/web atau mengklaim uji ulang PG/race P2–P4.
- **Manual:** follow privat, accept/decline/cancel/stale ID, daftar pemilik,
  mutual, privasi, DM E2EE dua arah, revoke/pemulihan, clear/cold start,
  call tanpa DM dan reject sesudah privacy berubah PASS. ID/EN/terang/gelap
  diperiksa. Perbaikan busy profil, route pencarian dan label/ringkasan privacy
  dibuild ulang; APK QA ARM64 1.51.0 (85) install/smoke PASS.
- **Tersisa:** FCM/audio tersambung/background/layar terkunci, dua HP,
  Redis lintas node, matriks Android 11/16 dan APK lama/baru; ini batas bukti
  lokal untuk integrasi P7. Gate klien
  `FOLLOW_CONTACT_ENABLED=false` dan gate backend tetap tertutup.
- **Berikutnya:** P6 setelah penugasan terpisah (P2/P3/P4 lulus). P7 menunggu
  P6. Tanpa commit, push, deploy VPS, rilis atau migrasi
  produksi atau server uji yang ditinggal.


#### Tindak lanjut akun uji P5 — 25 Desember 2026

Pengguna mengizinkan satu akun di HP dan satu di CLI serta VPS bila dibutuhkan.
VPS tidak diperlukan: dua identitas lokal baru memakai nama yang disediakan,
APK `com.wuzzchat.mobile.p5qa` dan backend loopback 18085 via USB reverse.
Kredensial tidak dicatat; data/sesi akun produksi dan APK utama 1.50.0 (84)
tidak diubah. Gate diaktifkan bersama hanya dalam salinan temporer QA.
Status awal terblokir manual telah digantikan bukti lulus lokal di
[hasil HP + CLI](FOLLOW_P5_HANDOVER.md#bukti-hp--cli--25-desember-2026).


### P6 — 25 Desember 2026 (`dev`, baseline `ae9f67c`)

- **Status:** LULUS LOKAL, otomatis dan browser dua akun fixture; hanya P6.
- **File/kontrak:** `frontend/lib/{follows,followSnapshot,useContactResource}.ts`,
  `app/chat/{FollowControls,FollowDialog,DirectContactActions}.tsx`, `follow.css`,
  profil/sidebar/header/pesan/member list/halaman chat, route `/u/…`,
  `MessageInput.tsx`, `messageCache.ts`, `types.ts`, `next.config.ts`, dua tes unit
  baru dan harness CDP. Kontrak P0–P4 dipakai tanpa perubahan backend/OpenAPI.
  Manifest lengkap serta helper fixture ada di [serah terima P6](FOLLOW_P6_HANDOVER.md).
- **Perintah/hasil:** `frontend: npx tsc --noEmit`, `npm run build` (26 halaman),
  7 berkas `scripts/test/*.cjs`, `npm run test:cache` (9 skenario), dan
  `node scripts/test/follow-p6-browser.mjs` (18 skenario) PASS. Backend
  `go test -v ./...`: 32 paket PASS (PG/AI live skip sesuai env). Scan termasuk
  `go vet`: 10 PASS/1 WARN/0 FAIL. Mobile regresi typecheck/68 berkas unit PASS.
  `cmp` OpenAPI dan `git diff --check` PASS.
- **Bukti/batas:** Chrome desktop/mobile viewport, follow/approval/cancel,
  owner-only counter/list/pagination, privacy rollback, DM E2EE/clear/reload/
  revoke, call tanpa DM dan privacy race sebelum offer. Belum browser fisik,
  Safari/Firefox, audio/push/background nyata, PostgreSQL ulang, versi APK
  bersama, dataset historis atau staging/cutover. Semua layanan QA dimatikan.
- **Temuan berikutnya:** build CLI --showConfig baseline kini memakai compiler
  API resmi (tetap typecheck penuh); DM P6 hanya memakai baris history visible
  server, tidak memperpanjangnya dengan cache lama. Gate klien dan backend
  checkout tetap tertutup. Helper membuka gate bersama hanya di source/DB QA.
- **Paket berikutnya:** P7 setelah penugasan terpisah; dependensi P1–P6 lulus
  lokal. P7 belum dikerjakan. Tanpa commit/push/deploy/rilis/migrasi produksi.


### P7 — 25 Desember 2026 (`dev`, baseline `ae9f67c`)

- **Status:** TERBLOKIR pada bukti rilis; implementasi dan simulasi lokal lulus. NO-GO.
- **File/kontrak:** store `follow_contact_cutover.go` + DDL, runner migrasi, connection compatibility/service/follow dan query mutual, handler legacy/config, config recovery, wiring bersama serta empat berkas tes. HTTP 426 pada operasi legacy ambigu; dua kapabilitas config. Manifest lengkap di [serah terima P7](FOLLOW_P7_HANDOVER.md). Kedua OpenAPI dan dokumentasi domain/operasi/status disinkronkan.
- **Perintah/hasil:** `go test -v ./...`, race SQLite/PG untuk migrasi/follow/DM/call/game, runner/compatibility/wiring dan cutover final PASS; scan termasuk go vet 10 PASS/1 WARN/0 FAIL. Frontend build 26 halaman, 7 unit/9 cache, mobile typecheck/68 berkas unit PASS. OpenAPI identik dan whitespace PASS. Bukti ringkas permanen di FOLLOW_P7_EVIDENCE.
- **Simulasi:** pause sebelum snapshot, startup tertahan, resume batch, digest sumber tetap dan ledger semua tenant, seal/idempotensi; delta status dengan jumlah sama/metadata/sender/membership ditolak. Hasil 4 arah accepted, 2 arsip, 1 blokir dan permission 4 allowed/2 revoked/15 unopened pada dua engine. Recovery mempertahankan nobody/revoked/block.
- **Tersisa:** staging/volume/DDL/pause/latensi representatif, artifact UI dan rollout versi bersama, dua HP APK lama/baru, Redis/FCM/web push/background/layar terkunci dan recovery staging. Satu RMX3506 tersedia; tidak ada instalasi APK. Gate UI tetap false; tidak ada seal aplikasi utama/produksi.
- **Paket berikutnya:** lanjut verifikasi P7 setelah prasarana tersedia/diizinkan; tidak ada P8. Tidak commit/push/deploy/rilis/migrasi produksi. Semua layanan fixture dihentikan.


#### Tindak lanjut P7 — QA existing + CLI (25 Desember 2026)

- Pengguna meminta memakai QA terpasang; **LULUS lokal perangkat**, bukan staging. APK `com.wuzzchat.mobile.p5qa` 1.51.0 (85) pada RMX3506 + dua akun CLI fixture; aplikasi utama 1.50.0 (84) dan sesi produksinya tidak diubah. Tidak build/install APK.
- File baru: `FOLLOW_P7_EVIDENCE/device-qa.py`, `device-runner.go`, `device-peer.py`, `DEVICE_HANDOVER.md` dan tujuh screenshot sintetis; results.json diperbarui. Source copy /tmp memakai app.New dan seal P7 nyata, tanpa `.env` atau DB produksi.
- PASS: follow pending/approval/mutual, E2EE dua arah, clear/cold start, revoke/history/restore; call independen DM dan penolakan nobody sesudah prepare pada foreground/background/keyguard; restart recovery menahan follow/privacy tetapi menjaga aturan, kemudian kembali normal tanpa rerun. Legacy mutual/426 teruji CLI; bukan UI APK lama.
- Regresi `go test -v ./...`: 33 paket/762 metode PASS (PG opsional SKIP pada run ini; bukti PG awal tetap). Frontend `npm run build`: 26 halaman PASS; Go build harness/Python syntax/OpenAPI/diff PASS.
- Tersisa P7: staging representatif, UI APK lama/dua HP, artifact/rollout, Redis/FCM/web push/proses mati/audio nyata dan matriks panggilan background/lockscreen. QA memakai Firebase dummy. **P7 tetap TERBLOKIR bukti rilis / NO-GO**.
- CLI/QA/backend dihentikan, reverse/dump device dibersihkan. [Perintah, hasil per kasus dan batas](FOLLOW_P7_EVIDENCE/DEVICE_HANDOVER.md). Tanpa commit/push/deploy/rilis/migrasi produksi.
