# 💬 Domain: Messaging & Direct Chat (`MESSAGING_CHAT`)

## Referensi Feed Fase 1 · lokal

Share baru hanya memuat `wuzzchat://post/<id>`. WebSocket, edit dan forward SQL/memori mereduksi format lama yang diawali `📢 Postingan Komunitas oleh @` dan berakhir marker valid menjadi referensi. Ciphertext dan pesan biasa tidak diubah. Setiap penerima grup mengambil detail dengan JWT sendiri. [Aturan akses](COMMUNITY_FEED.md).

## Aturan DM setelah cutover P7

Izin membuka DM mengikuti pilihan penerima: Semua Orang, Hanya Teman, atau
Hanya Follower. Pesan awal yang berhasil membuka izin balas dua arah.
Menghapus pesan atau membersihkan riwayat untuk diri sendiri mempertahankan
izin tersebut. Aksi Akhiri Izin Membalas mengembalikan pemeriksaan ke kebijakan
penerima pada kiriman berikutnya. Guard DM, forward, dan revoke berlaku
lintas versi klien, termasuk saat recovery. Saat status izin masih dimuat,
Android build 88 menahan composer dan baru memperlihatkan penolakan setelah
mendapat keputusan server. [Bukti cutover dan rilis](../plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).


**Web follow P6 — lokal, gate tertutup (25 Desember 2026):** composer dan typing
DM memakai `can_send_dm` aktual. Fresh lookup gagal mempertahankan draft dan
menolak send. Clear sendiri dan revoke izin masuk mempunyai aksi/konfirmasi
terpisah. Event clear menyimpan cutoff timestamp server per tenant/akun/room;
HTTP sukses tidak mengulangi clear yang sudah diterapkan event. Guard revisi,
room dan sesi menolak hasil history/dekripsi terlambat. Saat gate P6 aktif, join
DM meminta jendela penuh server (50 pesan existing), tanpa delta atau perluasan
baris cache di luar hasil server; plaintext cache hanya membantu dekripsi pesan
yang masih visible. Ini menjaga clear lintas perangkat/offline tanpa bergantung
pada diterimanya event best effort. Grup dan gate mati mempertahankan jalur lama.
E2EE, edit/delete/receipt tetap memakai protokol existing. [Bukti dan batas P6](../plans/active/FOLLOW_P6_HANDOVER.md).

Dokumen ini adalah spesifikasi definitif untuk domain **Perpesanan Langsung (Direct Message 1-on-1), Tanda Terima, Fitur Pesan Modern, dan Kriptografi E2EE** pada Wuzz Chat.

---

## 📋 1. Aturan Bisnis & Invarian (*Business Invariants*)

1. **3-Stage Read Receipts**:
   - `🕒` (Pending / Antrean pengiriman lokal)
   - `✓` (`sent` — Diterima dan disimpan di server)
   - `✓✓` (`delivered` — Terkirim ke perangkat penerima yang online)
   - `✓✓` biru neon (`read` — Dibuka dan dilihat di jendela obrolan penerima)
2. **Aturan Edit Pesan**:
   - Pengeditan hanya diizinkan dalam rentang waktu **15 menit** sejak pesan dikirim (`PUT /api/messages/edit`).
   - Pesan yang diedit memiliki tanda visual `(diedit)` pada bubble obrolan.
3. **Aturan Hapus Pesan**:
   - **Hapus untuk Saya (*Delete for Me*)**: Kapan saja, hanya menyembunyikan pesan di perangkat pengguna sendiri.
   - **Hapus untuk Semua Orang (*Delete for Everyone*)**: Maksimal **1 menit** sejak pesan dikirim. Konten di server dan linimasa lawan bicara digantikan oleh placeholder `🚫 Pesan ini telah dihapus`. Berkas medianya ikut dijadwalkan dihapus dari storage (sejak 5 Nov 2026) lewat `media_purge_queue`, kecuali masih dirujuk tempat lain (mis. pesan yang meneruskannya); "Hapus untuk Saya" tidak menyentuh berkas. Detail: `MEDIA_LIFECYCLE.md`.
4. **Penyematan Pesan (*Pin Message*)**:
   - Maksimal **3 pesan disematkan** per ruang percakapan.
   - Menggunakan mekanisme FIFO: jika menyematkan pesan ke-4, pesan pin terlama otomatis dilepas (*unpinned*).
5. **Penerusan Pesan (*Forward Message*)**:
   - Dapat diteruskan ke 1 hingga 5 ruang obrolan sekaligus (`POST /api/messages/forward`).
   - Menampilkan label `↪ Diteruskan` jika `is_forwarded: true`.
6. **Pratinjau Media di Daftar Obrolan Mobile**:
   - Saat `last_message` berupa string, klien mencocokkan label bawaan server untuk foto, pesan suara, video, dan berkas tanpa nama secara persis lalu menampilkannya dalam bahasa aktif. Caption dan nama berkas dengan teks tambahan tetap ditampilkan apa adanya.
   - Saat `last_message` berupa objek, klien menggunakan metadata media dan kamus lokal untuk membentuk label pratinjau.
   - Kotak balasan dan spanduk pesan sematan memakai `quotePreviewText` dengan bahasa aktif. Riwayat balasan yang hanya menyimpan ringkasan teks dikenali dari label media dan postingan yang persis sama dengan label bawaan. Format penyimpanan dan enkripsi balasan tetap menggunakan kontrak yang sudah ada.
   - Pada label kutipan, nilai lama `Anda` merujuk pada pengirim balasan. Klien menampilkan `Anda`/`You` bagi akun pengirim dan nama pengirim balasan bagi pembaca lain jika nama tersebut tersedia.

---

## 🔐 2. Standar Kriptografi End-to-End Encryption (E2EE)

- **Algoritma**: **ECDH NIST P-256 + HKDF-SHA256 + AES-256-GCM** (NIST RFC Cryptography).
- **Format Wire**: Pesan 1-on-1 dikirim dalam format terenkripsi:
  `e2ee:v1:<base64_iv>:<base64_ciphertext>:<base64_tag>`
- **Zero-Knowledge Backend**: Server hanya bertindak sebagai *relay*; server tidak memiliki private key dan tidak pernah dapat membaca plaintext percakapan 1-on-1.
- **Safety Number Fingerprint 30-Digit**: Fingerprint numerik deterministik berbasis SHA-256 dari gabungan public key kedua pengguna, dibagi dalam format `XXXXX-XXXXX-XXXXX-XXXXX-XXXXX-XXXXX` untuk verifikasi visual atau via QR scan.
- **Migrasi Kunci via QR Code**: Pemindahan identitas E2EE antar-perangkat menggunakan bundle terenkripsi AES-256-GCM (PBKDF2 256-bit) via QR ephemeral (TTL 5 menit) dan single-use consume atomic di database.

---

## 🏛️ 3. Model Backend DDD (`backend/internal/messaging/`)

```text
backend/internal/messaging/
├── entity.go         # Message, Conversation, ConversationMember, PinnedMessage
├── repository.go     # Interface MessageRepository
├── service.go        # MessageService (Send, Edit, Delete, Forward, Pin, History)
└── infra/            # SQL Message Repository Adapter
```

---

## 🗄️ 4. Skema Basis Data

- `conversations`: `id` (PK, UUID), `type` (`direct`/`group`), `created_at`, `updated_at`.
- `conversation_members`: `conversation_id`, `user_id`, `is_pinned`, `cleared_at`.
- `messages`: `id` (PK, UUID), `conversation_id`, `sender_id`, `content`, `type`, `is_deleted`, `is_forwarded`, `reply_to_id`, `created_at`.
- `message_receipts`: `message_id`, `user_id`, `status` (`delivered`/`read`), `updated_at`.

---

## 🔌 5. Kontrak API & Event Real-Time

### A. REST Endpoints
| Method | Endpoint | Keterangan |
|---|---|---|
| `GET` | `/api/conversations` | Daftar obrolan aktif + pesan terakhir + unread badge |
| `GET` | `/api/messages/history` | Riwayat obrolan (mendukung checkpoint `since`) |
| `PUT` | `/api/messages/edit` | Mengedit pesan dalam batas 15 menit |
| `POST` | `/api/messages/delete` | Menghapus pesan (*for_me* / *for_everyone*) |
| `POST` | `/api/messages/forward` | Meneruskan pesan ke 1–5 room |
| `POST` | `/api/messages/pin` / `unpin` | Menyematkan / melepas pin pesan |
| `GET` | `/api/messages/search` | Mencari teks pesan dalam obrolan aktif |

### B. Event WebSocket
- `chat_message`: Pengiriman dan penerimaan pesan baru.
- `delivery_receipt`: Pembaruan status pengiriman (`delivered` / `read`).
- `message_edited`: Siaran perubahan teks pesan.
- `message_deleted`: Siaran penarikan pesan.
- `message_pinned` / `message_unpinned`: Siaran perubahan status semat.

> **Catatan penamaan:** daftar di atas memakai nama konseptual. Nilai `type` yang sebenarnya di kabel ada di `backend/internal/ws/message.go` (mis. `message`, `receipt`, `typing`), dan itulah yang menjadi acuan kontrak.

### C. Kontrak Event `typing` (Indikator "Sedang Mengetik")

Event efemeral untuk memberi tahu anggota room bahwa seseorang sedang mengetik. Tidak disimpan di database, tidak ada ACK, dan **tidak ada event "berhenti mengetik"**: penerima sendiri yang memadamkan indikator (lihat aturan penerima). Berlaku sama untuk DM, grup, dan subgrup. Implementasi acuan: server `backend/internal/ws/client.go` (`onTyping`), klien mobile `mobile/src/hooks/usePeerTyping.ts` dan `mobile/src/utils/typingTracker.ts`, klien web `frontend/app/chat/page.tsx`.

**Klien → Server**

```json
{ "type": "typing", "room": "<room_id>" }
```

- Hanya `type` dan `room` yang dipakai. Field lain dibuang atau ditimpa server.
- `nickname` dari klien **diabaikan**; server memakai nickname koneksi.
- Server **tidak mengenal** `is_typing`. Jangan mengirim `typing` untuk menandakan "berhenti"; event itu tetap dianggap "sedang mengetik" oleh penerima.

**Server → Penerima**

```json
{
  "type": "typing",
  "from": "<user_id pengirim>",
  "room": "<room_id>",
  "nickname": "Alice",
  "tenant_id": "default",
  "timestamp": "2026-10-05T00:41:27Z"
}
```

`from`, `nickname`, `tenant_id`, dan `timestamp` selalu diisi server dari koneksi yang terautentikasi, tidak dari payload klien.

**Invarian server (ditegakkan di `ws.Client.onTyping` dan `ws.Hub.broadcastLocal`)**

| # | Aturan | Perilaku bila dilanggar |
|---|---|---|
| 1 | **Rate limit**: maksimal 3 event `typing` per 2 detik per koneksi | Kelebihannya dibuang diam-diam |
| 2 | **Otorisasi room**: pengirim harus anggota room (fail-closed) | Dibuang diam-diam, tercatat di log keamanan server |
| 3 | **Isolasi tenant**: tenant diambil dari koneksi (klaim JWT), bukan dari payload; event hanya diteruskan ke klien dengan tenant yang sama, walau ID room identik | `tenant_id` palsu dari klien ditimpa; tidak pernah bocor lintas tenant |
| 4 | **Tanpa pengiriman balik** ke koneksi pengirim | Perangkat lain milik pengguna yang sama **tetap menerima** (lihat aturan penerima #3) |
| 5 | Tidak disimpan di DB, tanpa ACK; bila cluster Redis aktif, tiap event juga di-publish ke broker agar node lain meneruskannya | — |
| 6 | **Tidak ada batas ukuran grup di server**: event diteruskan ke seluruh anggota room | Biaya penyiaran tumbuh seiring jumlah anggota, jadi klien yang membatasi (aturan pengirim #3) |

Tidak ada pesan error ke klien untuk pelanggaran #1 dan #2.

**Aturan pengirim (klien)**

1. **Throttle**: kirim paling banyak 1 event per 2 detik selama pengguna mengetik (web dan mobile: 2000 ms). Ini di bawah batas server 3 per 2 detik.
2. **Jangan kirim** saat teks kosong atau saat mengedit pesan lama.
3. **Batas grup**: mobile hanya mengirim bila percakapan adalah DM, atau grup dengan jumlah anggota **diketahui dan ≤ 30** (`TYPING_MAX_GROUP_MEMBERS`). Jumlah anggota belum diketahui = tidak mengirim. Alasan: satu orang mengetik menghasilkan sekitar 3–5 event per pesan, masing-masing diteruskan ke N−1 anggota (ditambah satu publish Redis), sehingga di grup besar beban penyiaran berlipat dan indikatornya pun hampir selalu menyala.

**Aturan penerima (klien)**

1. **Saring room**: tampilkan hanya bila `room` sama dengan room yang sedang dibuka.
2. **Kedaluwarsa sendiri**: anggap pengetik berhenti bila tidak ada event baru dalam 3 detik (mobile `TYPING_TTL_MS = 3000`; web 2,5 detik). Event baru dari orang yang sama memperpanjang waktu tanpa menggambar ulang.
3. **Abaikan event milik sendiri**: bila `from` sama dengan ID pengguna saat ini, buang event itu. Perangkat lain milik pengguna yang sama ikut menerima event typing-nya sendiri (terbukti di uji backend), dan tanpa penyaringan ini perangkat kedua menampilkan "sedang mengetik" untuk dirinya sendiri.
4. **Padam seketika** saat pesan (`message`) dari pengirim yang sama masuk di room itu.
5. **Kunci identitas pengetik**: `from` (ID pengguna). `nickname` hanya untuk tampilan karena tidak dijamin unik.
6. **Penerimaan tidak dibatasi** ukuran grup: event dari perangkat lama atau dari grup kecil tetap ditampilkan.
7. **Teks tampilan (mobile)**: DM "sedang mengetik"; grup "Alice sedang mengetik", "Alice dan Bob sedang mengetik", atau "N orang sedang mengetik" (3 orang atau lebih). Teks menggantikan subjudul header selama ada yang mengetik dan kembali ke subjudul semula saat padam.

**Multi-tenant**

- Perilaku server identik untuk semua tenant; tenant ditentukan server dari koneksi (`ws/handler.go`), sehingga klien tenant mana pun tidak perlu mengirim tenant.
- Klien non-resmi (B2B headless) wajib mengimplementasikan aturan pengirim dan penerima di atas sendiri, karena server hanya menegakkan invarian #1–#6.
- Saat ini belum ada pengaturan fitur per tenant: batas 30 anggota adalah konstanta klien. Rencana: pindahkan ke pengaturan tenant dan tegakkan di server (lewati penyiaran `typing` bila room melebihi batas) setelah registri tenant (Milestone 1) tersedia.

**Uji**

- Backend: `backend/internal/ws/hub_typing_tenant_test.go` (isolasi tenant, `tenant_id` palsu, jalur anggota percakapan, non-anggota, rate limit).
- Mobile: `mobile/scripts/test/typing-tracker.test.js` (kedaluwarsa, perpanjangan, padam saat pesan masuk, batas kirim, teks tampilan, kunci pengetik berbasis `from`, dan penyaringan event milik sendiri).

---

## 🛡️ 6. Hardening Keamanan Pesan, DM E2EE & AI Memory (Batch B1, 20 Des 2026)

- **Anti-Exfiltrasi AI Memory 4-Lapis (`group/service.go`, `store/sql_group_store.go`, `store/memory_store.go`, `group/infra/forum_context_source.go`, `api/group_handler.go`):** `ExpireSubGroupNow`, `InstantExpireSubGroupWithOutcome`, `CreateJob`, dan `ForumContextSource.GetMessages` sama-sama menolak room `dm_*`, grup induk (`parent_id == ""`), room berbendera `is_e2ee`, maupun subgrup milik grup/tenant lain secara *fail-closed*, serta menyaring seluruh pesan berawalan `e2ee:` sebelum dikirim ke pipeline AI.
- **Anti-IDOR Messaging & Eliminasi Double-Save (`messaging/service.go`, `api/chat_handler.go`, `ws/hub.go`, `store/sql.go`):**
  - `ForwardMessage` memverifikasi keanggotaan pengirim di room sumber terlebih dahulu, meneruskan `TenantID`, dan menandai pesan siaran `SkipPersist = true` sehingga `BroadcastRoom` tidak menyimpan ulang pesan ke Postgres (hemat 1 RTT DB per target room).
  - `DeleteMessage` menegakkan keanggotaan room untuk mode *for-me* maupun *for-everyone* serta memetakan `ErrNotFound` (`404`) & `ErrForbidden` (`403`) secara eksplisit di `ChatHandler`.
  - `ToggleReaction` mensyaratkan kecocokan `id` dan `room_id` di dalam transaksi atomik (`FOR UPDATE` di Postgres).
- **DM `is_e2ee = TRUE` & Pertahanan Moderasi (`store/user_store.go`, `store/sql.go`, `store/moderation_store.go`):** percakapan DM baru selalu dibuat dengan `is_e2ee = TRUE` + backfill idempoten di `autoMigrate`; moderasi menolak pembacaan maupun penghapusan pesan DM (`is_e2ee || type == 'direct' || dm_ || e2ee:`) sebagai pertahanan lapis kedua.

---

## ⚙️ 7. Stabilitas Chat 1-on-1, Receipts, Ghost Socket & Push (Batch B3, 20 Des 2026)

- **Persistensi DB Sebelum Broadcast/ACK (`ws/client.go`, `ws/hub.go`, `store/sql.go`, `store/memory.go`):** `onMessage` menyimpan pesan ke DB terlebih dahulu (`SaveWithResult`, timeout 5 detik + cek `RowsAffected()`) sebelum mencatat dedup, menyiarkan ke room, dan membalas `ACK ok`; jika DB gagal, klien mendapat `ACK error` dan retry aman dilakukan tanpa kehilangan pesan maupun duplikasi lintas-TTL.
- **Akurasi Delivery & Anti-Regresi Receipt (`store/sql.go`, `ws/client.go`, `ws/hub.go`):**
  - `MarkUserMessagesAsDelivered` dibatasi khusus percakapan anggota (`conversation_members`) sehingga tidak mengubah status pesan milik percakapan lain.
  - `isPeerOnline` membandingkan `peerC.ID != c.ID` (bukan `SessionKey`), mencegah pesan ke lawan offline ditandai `delivered` oleh pengirim sendiri.
  - `onReceipt` hanya menerima `delivered`/`read`, menolak *self-receipt* (`from_id != actorID`), dan mencegah regresi `read → delivered`; `sendRoomHistory` dikirim sebelum `MarkRoomMessagesAsRead`.
- **Anti-Ghost Socket & Anti-Stall Hub (`ws/hub.go`):** `Unregister` memverifikasi identitas pointer (`existing == c` & `devs[devKey] == c`) agar koneksi lama yang putus terlambat saat reconnect perangkat sama tidak mengusir koneksi baru; `getRoomMembers` selalu dipanggil di luar `h.mu.RLock()` dengan cache ber-TTL 5 menit (maks 5.000 entri).
- **Push, `GET /api/conversations` & Hardening Lainnya (`push/push.go`, `store/user_store.go`, `messaging/service.go`, `api/chat_handler.go`):** `NotifyOfflineRecipients` memakai 1 query `GetConversationMemberIDs` (menghapus N+1), menghormati `onlineUserIDs`, dan selalu memasker body DM; unread/last-message/search mengecualikan `deleted_for_users`/`is_deleted`/`server`; `reply_to.content` `e2ee:` tidak dipotong; rate limit `typing` dipisah dari pesan; `EditMessage` menegakkan batas 5.000 karakter, keanggotaan room, dan status forum belum kedaluwarsa.
- **Presence Real-Time DM (`peer_online` + Event WS `presence`, Batch B4, 20 Des 2026):** `GET /api/conversations` mengembalikan field aditif `peer_online` dari RAM `Hub.IsUserOnline(peerID, tenantID)` (**0 query DB**), dan `Hub.broadcastPresence` menyiarkan event `{type: "presence", from: userID, room, status: "online"|"offline"}` pada transisi 0→1 / 1→0 perangkat ke room DM aktif pada tenant yang sama (fondasi backend untuk perbaikan bug *"selalu online"* pada klien mobile).
- **Hardening Klien Mobile & Web DM E2EE (Fase 2 Batch M1 & M3, 20 Des 2026):**
  - **Presence & Status Monotonik Mobile (`ChatScreen.tsx`, `ChatListItem.tsx`, `MessageContext.tsx`, `utils/messageStatus.ts`, `websocket.ts`):** status online/offline DM bersumber dari `conversation.peer_online` + event WS `presence`/`room_users`; status pesan monotonik (`sending < sent < delivered < read`) dengan timeout ACK 15 dtk → `failed` + tombol kirim ulang; guard zombie-socket + reconnect foreground; reset `roomAESKeyRef`/`peerPublicKey` seketika saat ganti room.
  - **Privasi Wire E2EE Penuh (Mobile + Web):** `reply_to.content` dienkripsi `e2ee:v1:...` pada wire untuk DM E2EE (tetap plaintext di optimistic UI lokal dan didekripsi saat memuat riwayat/incoming); `LinkPreviewCard` dinonaktifkan pada percakapan DM/E2EE agar URL privat tidak pernah dikirim ke `/api/link-preview`; edit pesan DM di Web (`handleSaveEdit`) & Mobile bersifat *fail-closed* terenkripsi dan event WS `message_edited` langsung didekripsi di klien.

## Follow/privasi kontak P3 — implementasi lokal, gate tertutup (25 Des 2026)

`store/dm_contact_policy.go` menerapkan otorisasi terakhir di transaksi yang
menyimpan pesan. Konfigurasi startup `ConfigureDMContactPolicy(false, notifier)`
tetap mati di wiring; P7 mengaktifkan bersama gate lain setelah readiness dan
rekonsiliasi. Tidak ada env aktivasi parsial. Perbaikan scope duplikat, urutan
persistensi fallback Hub dan pencarian self-chat berlaku juga sebelum cutover.

- Discovery room hanya menentukan ID lock. Transaksi memakai akun unik terurut
  melalui `LockContactUsers`, lalu room terurut; baca ulang tenant, tipe, anggota,
  akun hidup, blokir, preferensi dan follow. DM harus tepat dua anggota berbeda;
  self-chat kanonik satu anggota dipertahankan tanpa mengubah reply permission.
- Blokir mendahului izin balas/aturan pembuka untuk pesan baru. `allowed` penerima
  memberi pengecualian; selain itu evaluator `shared/contactpolicy.Allows` membaca
  `everyone|friends|followers` terkini. NULL/aturan invalid gagal tertutup.
- DM kosong dengan dua `unopened` membuka dua arah bersama insert pertama.
  Histori pengirim anggota (termasuk pesan terhapus) mencegah pembukaan dua arah
  sebagai room baru. Pada histori satu arah atau keputusan existing, pesan baru
  hanya membuka izin masuk ke pengirim. `revoked` milik penerima tetap revoked
  walaupun pesan diterima lewat aturan pembuka. Pesan server tidak membuka izin;
  unggah saja, room kosong, typing, edit, receipt dan clear juga tidak membukanya.
- Duplikat dibatasi ID + room + pengirim, setelah validasi tenant/membership;
  retry valid tidak menulis izin, broadcast atau push. Benturan scope ditolak
  `MESSAGE_SCOPE_CONFLICT`. Cache ID WS tidak lagi memberi ACK sebelum store.
- Forward SQL aktif memvalidasi sumber yang masih terlihat, tenant, dan seluruh
  tujuan dalam satu transaksi. Satu tujuan ditolak/gagal menyebabkan rollback
  seluruh batch, termasuk perubahan izin; room tujuan ganda dideduplikasi.
  Konten/enkripsi dan referensi media mengikuti kontrak forward existing.
- `DELETE /api/conversations/{id}/reply-permission` → 204 idempoten, hanya DM dua
  anggota dan hanya izin masuk aktor menjadi revoked. Riwayat/clear/izin arah
  lain tetap. Invalidasi `contact_policy_changed` sesudah commit ke kedua pihak,
  memakai peer relatif penerima. Endpoint memberi 503 selama gate tertutup.
- Clear existing tetap respons sukses lama. Saat P3 aktif, cutoff server disimpan
  per pemilik, kemudian `conversation_cleared` dengan `room` dan `cleared_at`
  RFC3339 hanya ke perangkat pemilik melalui NotifyUsers bertenant/broker.
  List menyembunyikan room sampai pesan terlihat baru; history tetap memakai
  cutoff. Timestamp pesan aktif ditetapkan di dalam transaksi setelah lock agar
  pesan yang menang setelah clear terlihat, termasuk pada persaingan writer.
- Typing DM memerlukan izin masuk penerima `allowed`, selain membership/tenant
  dan lolos blokir. Aturan pembuka saja belum mengizinkan typing. Pemeriksaan
  segar sebelum fanout tidak menulis izin. Grup tetap memakai perilaku existing.
- Hub fallback `BroadcastRoom` menyimpan sebelum fanout lokal/broker/push, dan
  berhenti pada error atau duplikat. WS send/forward yang sudah commit memakai
  `SkipPersist` internal; flag ini tidak dapat dikirim klien lewat JSON.

Semua keputusan baru dibuktikan lewat tes lokal saja. Offer P4 tersedia lokal.
Mobile P5 memakai can_send_dm untuk composer, invalidasi pada event server/fokus/
resume, serta dua aksi clear/revoke terpisah. Cutoff SQLite milik pemilik menolak
history/galeri dan queued write sebelum clear, source window aktif ikut ditutup.
Gate klien false; tes otomatis dan APK QA RMX3506 + CLI fixture lokal lulus:
DM E2EE dua arah, revoke menolak peer tanpa menghapus history, pesan baru owner
memulihkan reply, clear/cold start menyisakan 1 pesan owner versus 5 di peer.
[Bukti P5](../plans/active/FOLLOW_P5_HANDOVER.md); UI P6 serta readiness P7 belum. Hasil, perintah dan batas verifikasi di
[serah terima P3](../plans/active/FOLLOW_P3_HANDOVER.md).
