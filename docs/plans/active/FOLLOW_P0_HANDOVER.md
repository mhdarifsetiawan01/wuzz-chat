# P0 — Inventaris dan kontrak follow / privasi kontak

Tanggal: 24 Desember 2026. Branch `dev`, baseline `ae9f67c`.
Status: **LULUS LOKAL**. Audit kode, fixture dan baseline otomatis lokal; bukan bukti staging/produksi.
Hanya P0 dikerjakan. Tidak ada perubahan kode aplikasi, skema, konfigurasi fitur,
data produksi, commit, push, deploy, APK, atau rilis.

Dokumen ini menetapkan kontrak teknis untuk P1–P6 berdasarkan
[aturan produk](FOLLOW_RELATIONSHIPS_AND_CONTACT_PRIVACY.md) dan
[runbook](FOLLOW_IMPLEMENTATION_RUNBOOK.md). Kontrak berikut **belum tersedia di server**.
Domain lama tetap mendeskripsikan runtime lama sampai paket implementasinya berjalan.

## 1. Inventaris jalur aktual

Semua path pada tabel relatif terhadap root repo; nomor baris mengacu baseline di atas.

| Jalur | Bukti kode dan perilaku sekarang | Tindak lanjut paket |
|---|---|---|
| Wiring | `backend/internal/app/wire.go:394` membuat adapter SQL dan `MessageService`; `:646` membuat `ConnectionService` bila repo SQL tersedia; `:718` memberi hub room auth; `:796` memasang `PrivacyCallChecker`; `:815` memasang connection service ke ChatHandler. | P2–P4 wajib memasang satu sumber kebijakan untuk HTTP dan WS, termasuk mode tanpa penyimpanan SQL. |
| Membuka DM | `backend/internal/app/router.go:243` → `ChatHandler.StartDirectChat` (`backend/internal/api/chat_handler.go:171`) → `MessageService.StartDirectChat` → adapter → `SQLUserStore.GetOrCreateDirectConversationWithContext` (`backend/internal/store/user_store.go:844`). Guard HTTP membaca akun privat dan IsFriend; pembuatan room memeriksa tenant kedua user. Membuka room belum menyimpan pesan. | P3 memeriksa aturan pembuka tanpa membuka izin balasan. P4 memisahkan persiapan call dari guard DM ini. |
| Pesan WS | `backend/internal/ws/client.go:373` onMessage → room auth, validasi, dedup → `Hub.SaveMessageWithResult` (`backend/internal/ws/hub.go:209`) → `SQLMessageStore.SaveWithResult` (`backend/internal/store/sql.go:1237`). Setelah insert sukses, `SkipPersist=true`, broadcast, push dan receipt/ACK. | P3 enforcement final dan perubahan izin dalam transaksi insert; dedup lama berbasis ID saja harus diikat pada room/pengirim/tenant. |
| Persistensi generik hub | `backend/internal/ws/hub.go:1195` broadcast lokal lebih dahulu, lalu Save untuk TypeMessage tanpa SkipPersist, lalu push walaupun Save gagal. Caller pesan user saat ini adalah onMessage dan forward yang sudah persist dan memberi SkipPersist; event grup memakai jalur sistem. | P3 tutup jalur generik ini agar tidak menjadi bypass di caller baru. Audit ulang seluruh pemanggil BroadcastRoom. |
| Forward HTTP | `backend/internal/app/router.go:292` → `ChatHandler.ForwardMessage` (`backend/internal/api/chat_handler.go:565`) → service (`backend/internal/messaging/service.go:218`, membership sumber/target, maksimum 5 target, cek expired) → adapter (`backend/internal/messaging/infra/sql_repository.go:55`) → `SQLMessageStore.ForwardMessage` (`backend/internal/store/sql.go:2137`) → Save per target. Broadcast hanya setelah service memperoleh hasil. | P3 guard per target dalam persistensi. Saat ini bukan transaksi lintas target: error target belakangan dapat meninggalkan pesan terdahulu tersimpan tanpa broadcast. Tetapkan hasil atomik untuk satu request forward ke beberapa room atau respons parsial eksplisit sebelum implementasi; pilihan P0: **atomik seluruh target** (maksimal 5), urutan lock room terurut. |
| Adapter / kandidat gateway | `backend/internal/messaging/infra/sql_repository.go:31` SaveMessage dan Save meneruskan ke msgStore.Save; `backend/internal/messaging/service.go:493` SaveIncomingMessage hanya validasi bentuk. Pencarian caller produksi SaveIncomingMessage tidak menemukan pemanggil di repo ini. | P3 tetap lindungi store; jangan menyebut method service ini jalur WS aktif. |
| Typing | `backend/internal/ws/client.go:660` memakai rate limit dan room membership, lalu BroadcastRoom. Tidak mengevaluasi izin kontak penerima. | P3 gate typing DM tertutup, sebelum fanout. Receipt/edit/riwayat bukan pesan pembuka dan tidak mengubah izin. |
| Offer panggilan | `backend/internal/ws/client.go:742` onCallSignaling: prefix dm_, ukuran, membership, lalu IsCallAllowed hanya saat offer, sebelum BroadcastRoom. `backend/internal/connection/service.go:515` mengecek blokir dan privat/accepted; metadata allow_calls tidak dibaca. | P4 validasi tepat dua anggota, tenant, caller dan target valid; kegagalan lookup target sekarang di-skip (`:547`), dependency nil juga mengizinkan (`:516`). Ganti dengan penolakan kontak baru saat validasi gagal. |
| Push dan kluster | `backend/internal/ws/hub.go:1252` NotifyOfflineRecipients setelah jalur TypeMessage; `:1273` NotifyIncomingCall untuk offer; answer/end/reject memakai NotifyCallCancelled. Implementasi `backend/internal/push/push.go:647` mengirim undangan; FCM di `push/fcm.go`, web push di `push/webpush.go`. Redis memublikasikan sesudah fanout lokal/push. Filter wiring freeze/suspension bukan kebijakan follow. | P3/P4 penolakan harus terjadi sebelum BroadcastRoom/push/Redis, bukan hanya menyaring UI. |
| Pemulihan offer | `backend/internal/ws/client.go:361` onJoin mengirim `GetPendingStrippedOffer`; implementasi `backend/internal/ws/hub.go:1615` memvalidasi tenant, umur <60 detik dan receiver bukan caller dari activeCalls. | P4/P7 tinjau pending offer saat kebijakan berubah: jangan mengirim undangan ringing baru yang sudah tidak sah; jangan memutus call yang telah tersambung. |
| Block / unblock | Rute `backend/internal/app/router.go:560`, handler `backend/internal/api/connection_handler.go:260`, service `backend/internal/connection/service.go:286`: delete relasi lama lalu create blocked (pemblokir=requester), invalidasi friend cache; unblock hanya pemblokir, hapus baris. Bukan satu transaksi dengan follow/DM. `SQLUserStore.IsUserInConversation` (`backend/internal/store/user_store.go:1427`) menolak pihak receiver blokir, pemblokir tetap bisa baca; bukan guard send dua arah. | P2+P3 serialisasikan block–follow–send, hapus follow dua arah dan revoke dua izin DM atomik. Pertahankan akses riwayat pemblokir yang sah. Jangan mengandalkan membership untuk izin kirim. |
| Clear | DELETE `/api/conversations?id=…` atau alur `/api/conversations/clear` → handler `chat_handler.go:219` → service → `user_store.go:943`: update cleared_at milik aktor, cek RowsAffected. `user_store.go:1176` sudah menyembunyikan chat cleared tanpa pesan baru; history `sql.go:1705` berfilter waktu clear. | P3 gunakan perilaku ini, tambah sinkronisasi perangkat sendiri. Clear tidak mencabut izin; revoke endpoint terpisah. |
| Pengguna pertemanan lain | `backend/internal/game/infra/sql_repository.go:222` papan Teman membaca accepted lama; `:265` filter blokir dua arah, hide_from_social dan opt-out tetap berlaku. `backend/internal/store/account_eraser.go:267` menghapus user_connections dua arah; `:206`/`:256` bisa menghapus bukti pesan fisik. Pencarian router tidak menemukan endpoint ekspor data akun. | P1 account erasure user_follows dua arah; P2 papan Teman ke mutual, pertahankan filter; P5/P6 pemilih teman dan cache klien. Tidak menciptakan bukti yang sudah terhapus fisik. |

### Jalur panggilan klien yang harus tercakup P4–P6

- Mobile profil: `mobile/src/screens/UserProfileScreen.tsx:459` handleStartCall → guard privat + metadata friends → startDirectChat → CallContext.startCall.
- Mobile chat: `mobile/src/screens/ChatScreen.tsx:836` → startCall dengan room aktif.
- Mobile riwayat/callback dan pemilih kontak: `mobile/src/screens/CallsHistoryScreen.tsx:247` dan `:349` → startCall; room kosong di-resolve lewat startDirectChat oleh `mobile/src/context/CallContext.tsx:456`.
- Seluruh jalur itu berakhir di `CallContext.tsx:542` → `mobile/src/services/websocket.ts:454` sendCallOffer. Riwayat call disimpan lokal di `mobile/src/services/sqliteStorage.ts:980`, bukan bukti pesan server.
- Web chat: `frontend/app/chat/page.tsx:2140` mengirim call_offer dari room aktif melalui client WS; pemrosesan incoming di `:1569`. Tidak ditemukan pembacaan key metadata privasi lama di frontend. P6 perlu jalur prepare dari profil sesuai kontrak baru.
- P4 memasang gate final pada **semua offer**, termasuk callback dan soket yang sudah terkoneksi. P5 mengganti resolve room untuk call menjadi prepare; pemulihan ID room historis bukan pemberian izin DM.

## 2. Preferensi historis dan pemetaan migrasi final

Sumber tulis: `backend/internal/api/auth_handler.go:449–505` menerima metadata mentah
dan pointer is_private_account. `backend/internal/store/user_store.go:557` mengganti
metadata bila hadir, maksimum 4 KB; tidak memvalidasi enum privacy. SetPrivateAccount
adalah write terpisah. `mobile/src/utils/profileDraft.ts:49` memakai everyone bila key
kosong, dan `:120` menulis kedua key saat simpan profil. Tipe legacy hanya everyone/friends.
`mobile/src/screens/UserProfileScreen.tsx:403`/`:475` menolak aksi profil jika key
persis friends dan status bukan accepted. Pengaturan ini guard UI profil, bukan guard
chat/CallContext/server secara menyeluruh. GetConnectionStatus (`connection/service.go:397`)
menurunkan can_message/can_call dari privat + accepted + blocked saja.

Pemetaan dilakukan **per field**, untuk akun pra-migrasi, tanpa menurunkan pembatas
yang sudah dipakai klien. Ini berbeda dari default akun baru.

| Akun historis | metadata.privacy per field | Hasil dm_privacy / call_privacy | Dasar |
|---|---|---|---|
| Privat | Semua kombinasi, termasuk everyone, friends, kosong, invalid | friends / friends | Pembatas privat server lama dominan. |
| Publik | Kedua field friends | friends / friends | Pilihan eksplisit dipakai guard profil mobile. |
| Publik | DM friends, call everyone / tidak ada | friends / everyone | Pertahankan pembatas masing-masing. |
| Publik | DM everyone / tidak ada, call friends | everyone / friends | Sama, independen. |
| Publik | Metadata hilang, `{}`, privacy null, key null/kosong | everyone / everyone | Tidak ada pembatas historis yang terbaca guard. |
| Publik | Enum tidak dikenal, salah kapitalisasi, tipe scalar invalid pada key | everyone untuk field itu; friends pada field lain tetap friends | Guard memakai equality friends, bukan truthiness. Hitung anomali; `nobody` legacy bukan enum yang didukung. |
| Publik | JSON metadata rusak / root atau objek privacy bertipe salah | friends / friends sementara; hitung sebagai karantina | Payload semacam ini tidak punya kontrak klien yang sah; jangan memakai fallback permisif tanpa validasi dataset. |
| **Akun baru** | Semua jalur signup/provisioning setelah aktivasi | **publik, everyone / friends** | Keputusan produk, bukan pemetaan akun lama. |

Tidak ada dataset representatif atau akses staging yang digunakan. Tabel adalah
keputusan lokal berbasis kode dan fixture, bukan distribusi data produksi. P1/P7
wajib melaporkan agregat kategori di atas; bila sumber lain ternyata pernah
menerapkan pembatas tambahan, tahan cutover kategori terkait. Keputusan yang
memperluas akses harus dibawa kembali ke pengguna. Bukti saat ini tidak memerlukan
perubahan aturan produk atau pengecualian DM historis.

## 3. Bukti pesan historis dan strategi P1

`backend/internal/store/sql.go:161` dan `store/store.go:34`: messages menyimpan room_id,
from_id, created_at, status, is_deleted, deleted_for_users, atribut media/forward;
**tidak ada kolom tipe event atau tenant_id pesan**. Join tenant lewat conversations
dan users; jangan mengambil tenant dari pola ID saja. Status sent/read bukan tipe pesan.
Event sistem grup (`backend/internal/ws/hub.go:794`) disimpan dengan from_id=server.
onCallSignaling tidak mempersistensikan signaling. Maka bukti yang dipilih:

1. Room type=direct, tepat dua anggota berbeda, kedua users ada dan tenant sama
   dengan room/job. Self-chat, grup, orphan, dan mismatch tenant dikecualikan dari
   backfill dua orang dan dihitung terpisah. Self-chat tetap jalur existing.
2. Baris messages.from_id harus ID salah satu anggota valid. Sistem `server` dan
   pengirim asing bukan bukti. Tidak membaca content, snippet, ciphertext, atau
   plaintext. Bila staging menemukan event sistem menggunakan ID user, karantina
   kategori itu sampai ada metadata pembeda yang dapat dibuktikan.
3. Untuk setiap pengirim A yang pernah ada, set izin **masuk ke A** allowed agar B
   dapat membalas A. Dua pengirim membuka dua arah. Tidak memfilter is_deleted,
   deleted_for_users atau cleared_at; semua marker itu mengatur tampilan saja.
   DeleteMessage (`sql.go:1971`) mempertahankan from_id meski isi diganti.
4. Room tanpa bukti: unopened kedua arah, periksa kebijakan penerima pada pesan
   berikutnya. Call-only/room kosong juga demikian. Bukti terhapus fisik tidak
   direkonstruksi. Pasangan blocked: revoked kedua arah, bukan unopened, agar
   unblock tidak memakai pengecualian first-message untuk memulihkan izin lama.

Inisialisasi sekarang ada di NewSQLMessageStore → migrate (`sql.go:26`, `:95`), DDL
umum dan ALTER bercabang Postgres/SQLite; banyak ALTER lama mengabaikan error.
Ada contoh marker sekali jalan `_migration_kyc_backfill_v1` pada star_settings
(`sql.go:1180`) tetapi error diabaikan dan domainnya tidak cocok untuk follow.

Keputusan P1: tambahkan ledger migrasi khusus, misalnya `data_migrations` dengan
versi `follow_contact_v1`, tenant, phase, cursor dan completed_at; unique versi/tenant/phase.
DDL baru wajib melaporkan kegagalan. Simpan cursor dan batch atomik; serialize job
per tenant (lock row/advisory lock Postgres; transaksi write SQLite), jangan menandai
completed sebelum hitungan rekonsiliasi cocok. Rerun completed menjadi no-op.
Jangan menjalankan UPDATE backfill tanpa syarat pada setiap startup.

Pisahkan schema-ready, backfill-ready, dan activation. Tambahkan kolom lama nullable
lebih dahulu; jangan memakai DEFAULT call=friends untuk seluruh akun lama.
Snapshot populasi legacy sebelum writer baru dinyalakan; semua jalur pembuatan
akun baru menulis default eksplisit. Batch mengisi hanya populasi legacy yang belum
diproses; aktivasi baru setelah ledger lengkap dan delta mutasi lama direkonsiliasi.
Setelah cutover writer legacy tidak boleh mengubah data baru melalui rerun.
Accepted lama valid → dua accepted, waktu historis; blocked tetap, pending/declined
tetap arsip legacy, tidak diubah menjadi permintaan follow. P2 request baru memakai
UUID baru, bukan ResetRequest lama yang mempertahankan ID (`connection/infra/sql_repository.go:148`).
P1 memilih detail SQL/checkpoint dan mengujinya di kedua DB; P0 tidak menjalankan migrasi.

## 4. Kontrak final antar paket (belum diimplementasikan)

Semua endpoint ber-JWT; user/tenant diambil dari sesi. Resource lintas tenant / akun
hilang → 404. Blokir diperiksa lebih dahulu dari pengecualian DM. ID wire opaque,
timestamp RFC3339 UTC. Nilai status/enum Inggris, label ID/EN di klien.

`Relationship` untuk aktor A terhadap B:

```json
{"target_id":"B","outgoing_status":"pending","incoming_status":"none","outgoing_request_id":"req-new","is_mutual":false,"is_private_account":true,"blocked_by_me":false,"can_start_dm":false,"can_send_dm":false,"can_call":false}
```

- outgoing/incoming masing-masing `none | pending | accepted`; declined/cooldown
  diproyeksikan none. Request ID hanya hadir bagi arah pending yang melibatkan aktor;
  incoming memakai `incoming_request_id`. IDs lama yang stale tidak menerima request baru.
- Mutual berarti kedua arah accepted. Follower untuk kontak berarti A mengikuti B.
- can_start_dm = hasil kebijakan pembuka B tanpa pengecualian room; can_send_dm =
  hasil untuk A→B pada DM saat ini termasuk izin masuk B. Bila room belum ada,
  can_send_dm sama dengan can_start_dm. can_call independen dari keduanya.
- Blokir milik aktor boleh memakai blocked_by_me=true; blokir pihak lain diproyeksikan
  none, tanpa ID, mutual=false dan izin false dengan galat kontak umum. Jangan
  mengungkap blocked_by_them atau nilai dm/call privacy target pada API baru.
- Semua nilai izin dihitung ulang pada tindakan; lookup gagal tidak memberi izin.
  Self-follow ditolak; self-chat mengikuti jalur existing dan tidak membuat follow.

| Operasi | Request → response sukses |
|---|---|
| PUT `/api/follows/{target_id}` | Body `{}` → 200 Relationship. Publik accepted, privat pending + outgoing_request_id. Retry arah accepted/pending tidak membuat request/event baru. |
| DELETE `/api/follows/{target_id}` | Tanpa body → 204. Menghapus arah keluar accepted atau membatalkan pending, idempoten; arah balik tetap. Tidak menghapus blokir. |
| PATCH `/api/follows/requests/{request_id}` | `{"decision":"accept"}` atau decline → 200 Relationship dilihat reviewer terhadap requester. Hanya followee dan request aktif; stale → 409 `FOLLOW_REQUEST_STALE`. |
| GET `/api/follows/status/{target_id}` | 200 Relationship. Tidak ada pengaturan privat target di payload. |
| GET `/api/follows/followers`, `/following` | Query `cursor`, `limit` → 200 `{"items":[{"user":{"id":"A","username":"a","display_name":"A","avatar_url":"","is_verified":false},"status":"accepted","created_at":"2026-12-24T00:00:00Z"}],"next_cursor":null,"has_more":false}`. Pemilik selalu aktor, tanpa owner_id. |
| GET `/api/follows/requests?direction=incoming\|outgoing` | Wajib direction valid; cursor/limit sama. Items `{"request_id":"req-new","user":{…},"status":"pending","created_at":"…"}` dalam envelope sama. Hanya pending. |
| GET/PATCH `/api/auth/me/contact-privacy` | GET → `{"is_private_account":false,"dm_privacy":"everyone","call_privacy":"friends"}`. PATCH contoh `{"call_privacy":"nobody"}` → 200 objek lengkap aktual. Hanya field hadir ditulis; null/enum/field tidak dikenal ditolak 400; validasi seluruh body sebelum menulis. |
| Ringkasan profil existing | `GET /api/users/profile?id=…` menambah follower_count untuk pengunjung; profil sendiri dan `/api/auth/me` menambah follower_count + following_count. Following count dan daftar tidak ada pada profil pengunjung. |
| DELETE `/api/conversations/{id}/reply-permission` | Tanpa body → 204 idempoten; hanya anggota direct, revoke izin **masuk ke aktor**, pertahankan history dan izin arah lain. |
| POST `/api/calls/prepare` | `{"target_user_id":"B"}` → 200 `{"room_id":"dm_…"}`. Validasi call; room yang dibuat tidak memberi izin DM; offer memeriksa ulang. |
| Clear existing | Pertahankan DELETE `/api/conversations?id=…` → bentuk respons existing `{"success":true,"message":"…","id":"dm_…"}`. Jangan alihkan ke revoke. |

Daftar memakai cursor opaque ber-scope tenant/pemilik/jenis/direction, seek
`created_at DESC, id DESC` (ID arah/request unik untuk tie-breaker), fetch limit+1,
default/maksimum dari CONNECTION_PAGE_*. Empty items=[], next_cursor=null bila habis;
cursor invalid → 400. Perubahan status dapat mengubah keanggotaan daftar, klien
dedup ID dan refresh setelah mutasi. Counter hanya accepted dan pasangan tak blocked.
Daftar bukan endpoint pengunjung dan tidak menerima arbitrary user_id.

Error baru: `{"error":"Kontak tidak tersedia","code":"CONTACT_RESTRICTED"}`
(403; jangan membedakan blokir/privasi). 400 `INVALID_ARGUMENT`, 404 `NOT_FOUND`,
409 `FOLLOW_REQUEST_STALE`, 429 `RATE_LIMITED` dengan Retry-After, cooldown
429 `FOLLOW_COOLDOWN`, 503 `CONTACT_POLICY_UNAVAILABLE` untuk kegagalan verifikasi,
426 `UPGRADE_REQUIRED` untuk mutasi legacy ambigu sesudah aktivasi.
Payload invalid tidak boleh parsial tersimpan.

P2/P3 mengirim invalidasi WS baru `contact_policy_changed` sesudah commit kepada
perangkat aktor/pihak terkait saja: `{"type":"contact_policy_changed","target_user_id":"B"}`
(ID peer relatif terhadap penerima). Event tidak membawa nilai privasi atau alasan blokir;
klien memuat ulang status/profile/list. Perubahan privasi massal mengirim event tanpa
target_user_id ke perangkat pemilik; klien lain refresh saat fokus/resume dan tindakan
selalu divalidasi server. P3 clear memakai event `conversation_cleared` dengan room dan
cleared_at server, hanya perangkat pemilik. Tambahkan tipe baru di kedua klien;
klien lama dapat mengabaikannya. P4 penolakan offer mempertahankan call_reject
ke caller dengan ID offer/room dan code kontak umum; tidak fanout ke target.

P2 mendaftarkan rute baru secara eksplisit di ServeMux: exact `/api/follows/followers`,
`/following`, `/requests`, prefix `/requests/`, `/status/`, lalu `/api/follows/`;
P3 menambahkan dispatch suffix reply-permission tanpa menimpa clear/pin/unpin existing.
P0 mempertahankan seluruh URL runbook. Hapus follower dan push follow publik tetap
opsional di luar kontrak wajib; tidak diaktifkan lewat P0.

## 5. Kompatibilitas dan cutover

| Permukaan legacy | Proyeksi aman / perubahan yang wajib digerbangkan |
|---|---|
| Daftar Teman | Hanya mutual; papan Wuzz Grid dan pemilih Teman memakai sumber sama. |
| Status lama | Mutual → accepted. Pending tunggal → pending + direction + ID bila dapat direpresentasikan; follow accepted satu arah / pending silang → none pada model lama. can_message=can_send_dm, can_call memakai kebijakan server, tidak disimpulkan dari status. |
| Request/respond/unfriend lama | Sebelum cutover tetap legacy. Sesudah cutover tolak 426 untuk mutasi ambigu; jangan membuat arah balik/persetujuan baru secara implisit. P7 menguji UI APK lama menangani respons ini. |
| Block/unblock | Pertahankan URL/payload lama, evaluasi server baru dua arah. Unblock tidak mengembalikan follow/izin. Proyeksi status blocked lama hanya sejauh kontrak lama mengizinkan. |
| Update profil lama | Tetap menerima field profil sah. Setelah migrasi, metadata privacy tidak boleh menimpa kolom enum baru; is_private_account hanya mengubah persetujuan follow. Tidak menghitung ulang DM/call dari toggle privat. |
| Metadata untuk pembacaan lama | Bila masih diperlukan, proyeksikan everyone sebagai everyone dan friends/followers/nobody sebagai friends untuk UI lama. Ini hanya petunjuk UI; server tetap menolak nobody dan menerapkan followers yang tidak dapat diwakili legacy. Jangan menulis proyeksi kembali ke sumber preferensi. |
| Call lama yang memakai StartDirectChat | Tetap ditegakkan izin call pada offer; ketidakmampuan klien lama menyiapkan room saat DM tertutup memerlukan upgrade, bukan melonggarkan DM. |

Gate yang harus dibuat P1/P2/P7 (nama konfigurasi final ditulis saat implementasi):
schema-ready dan ledger-ready; writer legacy vs writer follow tunggal; aktivasi
kebijakan server serentak untuk semua versi; pengiklanan kapabilitas dan UI baru
melalui pola app config yang ada. Belum ada env follow yang diubah/ditambahkan P0.
Gunakan jeda singkat mutasi relasi saat delta final, bukan dual-write tanpa rekonsiliasi.
Gate UI tidak boleh mematikan penegakan nobody/revoked setelah cutover. Rollback
tetap menyimpan data baru dan menolak akses yang telah dicabut.

## 6. Verifikasi dan serah terima

Fixture `follow-p0-fixtures.py` memakai ID sintetis, tidak mengakses DB maupun mengimpor
aplikasi. Ini memverifikasi contoh pemetaan dan orientasi izin historis; **bukan tes
migrasi P1 atau enforcement P2–P4**. Tiga metode uji mencakup 13 baris privasi,
9 kasus DM termasuk tenant lain/orphan/self/group, dan marker penghapusan/clear.

Perintah audit ulang dari root (tanpa kredensial/data pesan):

```bash
rg -n 'SaveMessageWithResult|onCallSignaling|onTyping|GetPendingStrippedOffer' backend/internal/ws
rg -n 'SaveIncomingMessage|ForwardMessage|SaveWithResult' backend/internal/{messaging,store}
rg -n 'allow_direct_messages|allow_calls' mobile/src frontend backend/internal --glob '!*.md' --glob '!*.yaml'
rg -n 'user_connections|IsPrivateAccount|ClearConversation' backend/internal/{connection,store,game,api,app} --glob '!config.go'
rg -n 'startCall\(|sendCallOffer|call_offer|startDirectChat' mobile/src frontend/app/chat/page.tsx
python3 docs/plans/active/follow-p0-fixtures.py -v
git diff --check
```

Hasil suite, file yang diperbarui, dan paket berikutnya dicatat di riwayat runbook.
Staging, Postgres historis representatif, distribusi preferensi, APK lama/baru,
dua perangkat, push nyata, cutover dan recovery belum diverifikasi. Semua tetap
syarat P1/P7 sebelum aktivasi; tidak menghalangi inventaris dan kontrak lokal P0.

Hasil 24 Desember 2026:

- `python3 docs/plans/active/follow-p0-fixtures.py -v`: PASS, 3 metode uji.
- Dari `backend/`: `GOCACHE=/tmp/wuzz-follow-p0-go-cache go test -v ./...`:
  PASS seluruh paket yang memiliki tes; tes live berkredensial yang tidak tersedia
  tetap SKIP, bukan bukti integrasi layanan eksternal. Log sesi
  `/tmp/wuzz-follow-p0-go-full.log`. Percobaan awal cache default gagal read-only;
  retry cache /tmp dalam sandbox gagal pada httptest listen loopback. Eksekusi
  terakhir di luar sandbox disetujui auto-review dan lulus.
- Dari root: `GOCACHE=/tmp/wuzz-follow-p0-go-cache bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh`:
  PASS=10 WARN=1 FAIL=0, termasuk `go vet ./...`. govulncheck tidak tersedia;
  tidak ada klaim audit CVE dependensi. Log `/tmp/wuzz-follow-p0-security-retry.log`.
- Dari `frontend/`: `npm run build` gagal pada mode CLI TypeScript bawaan
  (`Could not parse output from TypeScript's --showConfig`). Build ulang memakai
  API TypeScript lulus, termasuk type checking dan prerender. Tidak memakai
  ignoreBuildErrors dan tidak mengubah next.config.ts. Wrapper sementara
  `node /tmp/wuzz-follow-p0-next-build.cjs` dapat dibuat ulang dari isi berikut:

  ```js
  const path = require('path');
  const root = process.cwd();
  require(path.join(root, 'node_modules/next/dist/server/config-shared')).defaultConfig.experimental.useTypeScriptCli = false;
  process.argv = [process.argv[0], path.join(root, 'node_modules/next/dist/bin/next'), 'build'];
  require(path.join(root, 'node_modules/next/dist/bin/next'));
  ```

  Simpan sebagai file `.cjs` di /tmp lalu jalankan dari frontend, bukan `node -e`
  (opsi eval memicu ERR_WORKER_INVALID_EXEC_ARGV). Log lulus
  `/tmp/wuzz-follow-p0-web-api-build.log`. Wrapper ini hanya workaround validasi
  lokal; perbaikan toolchain berada di luar P0.
- `cmp docs/openapi.yaml backend/internal/api/openapi.yaml`: PASS, identik;
  keduanya tidak diubah karena belum ada endpoint runtime baru.
- `git diff --check`: PASS. Tidak ada server development yang dijalankan;
  proses build dan suite telah berakhir. Tidak ada perubahan mobile, sehingga
  pemeriksaan TypeScript mobile tidak diwajibkan untuk paket audit ini.

Log /tmp bersifat sementara; hasil penting dipertahankan di dokumen ini dan
perintah dapat diulang. P1 boleh dimulai setelah penugasan terpisah, dengan
kontrak ini sebagai dependensi P0 yang lulus lokal. Sesi ini tidak mengerjakan P1.
