# Decision Log — Grup Mention Presisi & Mute Notifikasi per Percakapan

## DEC-01 — Tabel Terindeks `message_mentions` untuk Tracking Presisi O(1)
- **Keputusan**: Membuat tabel khusus `message_mentions (room_id, message_id, user_id, mention_kind, created_at, read_at)` dengan indeks `(user_id, room_id, read_at, created_at)`.
- **Alasan**: Menghindari full-table scan kolom JSON `messages.mentions` setiap kali `GET /api/conversations` dipanggil, mendukung penghapusan penanda `@` secara presisi hanya ketika pesan benar-benar terlihat di layar, dan langsung menyediakan daftar `message_id` terurut untuk tombol melayang `@`.

## DEC-02 — Token Sentinel `"all"` + Cooldown 30 Detik untuk `@all`
- **Keputusan**: Seluruh anggota grup (`grp_*`) boleh mengirim `@all` (diwakili token `"all"` dalam `msg.Mentions`). Server mengekspansi penerima ke seluruh anggota aktif saat pesan dikirim (dikecualikan pengirim), tetapi tetap menyimpan `"all"` di JSON `messages.mentions` dan menerapkan cooldown 30 detik per `(roomID, senderID)` dengan kode error `MENTION_ALL_COOLDOWN`.
- **Alasan**: Mengikuti keputusan produk bahwa semua anggota boleh pakai `@all` (moderasi spam tetap lewat mute/kick admin), mencegah bloat JSON pada grup besar, mencegah anggota baru mewarisi `@all` lama, dan melindungi server push dari banjir spam.

## DEC-03 — Kolom Terpisah `conversation_members.notify_muted`
- **Keputusan**: Menambah kolom aditif `notify_muted` (`BOOLEAN DEFAULT FALSE` di Postgres, `INTEGER DEFAULT 0` di SQLite) pada `conversation_members` alih-alih memakai ulang `muted_until`.
- **Alasan**: `conversation_members.muted_until`, `muted_by`, dan `mute_reason` sudah dipakai oleh sistem **moderasi admin** (melarang member mengirim pesan). Pemisahan total mencegah bug silang antara moderasi grup dan preferensi notifikasi pribadi, serta otomatis mendukung Grup maupun DM sekaligus.

## DEC-04 — Filter Push Notification Gaya WhatsApp
- **Keputusan**: Saat `notify_muted == true` untuk seorang penerima:
  - Pesan reguler → push notification bar HP **dilewati**.
  - `@all` → push notification bar HP **dilewati**.
  - `@mention` personal (UUID user ada di daftar direct mention) → push notification bar HP **tetap dikirim** (`is_mention: true`, `mention_kind: "direct"`).
  - Di dalam aplikasi WuzzChat, badge `@angka` di Daftar Chat dan tombol `@` di dalam grup **tetap menampilkan** keduanya (`direct` + `all`).
- **Alasan**: Sesuai preferensi eksplisit pengguna agar grup ramai bisa dibisukan tanpa melewatkan panggilan personal yang mendesak.

## DEC-05 — Optional Store Interfaces & Query `around_message_id` Terpisah
- **Keputusan**: Mengekspos operasi mention & notify mute lewat interface opsional sempit (`MentionStore`, `NotifyMuteStore`, `RoomMessageContextReader`) serta menambah query param `around_message_id` pada `GET /api/messages`.
- **Alasan**: Mempertahankan 100% kompatibilitas seluruh mock unit test lama di `api/` dan `messaging/`, dan tidak menyentuh kontrak ketat `GetMessageContext` yang khusus dipakai fitur Memori Forum (`sub_*`).

## DEC-06 — Skip Agregasi Sub-Grup/Forum (`sub_*`) pada Tahap Ini
- **Keputusan**: Fitur badge `@angka`, `@all`, dan tombol jump `@` difokuskan pada Grup reguler (`grp_*`), sedangkan mute notifikasi mendukung Grup (`grp_*`) dan DM (`dm_*`). Agregasi mention dari sub-grup (`sub_*`) ke grup induk ditunda ke iterasi terpisah.
- **Alasan**: Mengurangi kompleksitas hierarki parent-child topik sesuai arahan pengguna agar iterasi pertama cepat matang dan stabil.

## DEC-07 — Isolasi Modul Mobile untuk Menghindari Bloat `ChatScreen.tsx`
- **Keputusan**: Memisahkan logika antrean mention & debounce ke `mobile/src/hooks/useUnreadMentions.ts` dan UI tombol melayang ke `mobile/src/components/MentionJumpButton.tsx`, serta menugaskan integrasi `ChatScreen.tsx` pada Task 10 tersendiri.
- **Alasan**: `ChatScreen.tsx` sudah >3.300 baris; pemisahan modul membuat unit test murni di Node berjalan cepat dan menjaga setiap task tetap kecil & aman dieksekusi model standar.

## DEC-08 — Stabilitas React Native Fabric & Kontras WCAG AA Light/Dark
- **Keputusan**: `onViewableItemsChanged` dan `viewabilityConfig` di `ChatScreen.tsx` dikunci dalam `useRef` stabil; seluruh token warna self-mention (amber), `@all` (biru lembut), dan muted unread badge (slate) diuji rasio kontras matematis `>= 4.5:1` di Light & Dark Mode.
- **Alasan**: Mencegah crash native Fabric (`Changing onViewableItemsChanged on the fly is not supported`) dan bug kontras teks-latar di kedua tema.

## DEC-09 — Remedi Self-Review 5-Sumbu (Keamanan, Cost, Race Server Lambat & Clean Code)
- **Temuan & Remedi**:
  1. **Security/Cost (Major)**: Batas keras `maxMentionsPerMessage = 50` di `backend/internal/ws/mentions.go` sebelum loop `IsUserInConversation` untuk mencegah amplifikasi query DB / DoS.
  2. **Security/Integrity (Major)**: `checkMemberExists` di `backend/internal/store/mentions_store.go` melakukan join `conversations` dengan guard `COALESCE(c.status, 'active') != 'deleted'` agar grup terhapus tidak bisa di-mute atau dibaca mention-nya.
  3. **Production Wiring (Critical caught during Task 2)**: Menambahkan validasi/persistensi mention di `client.go` (sebelum `SaveMessageWithResult` yang men-set `SkipPersist=true`) dan forwarding `MentionStore`/`RoomMessageContextReader` di `backend/internal/messaging/infra/sql_repository.go` agar identik antara unit test dan produksi (`wire.go`).
  4. **Slow Server Race (Major)**: `useUnreadMentions.ts` menyimpan `lastVisibleIdsRef` dan menggabungkan hasil fetch server lambat dengan mention live (`mergeFetchedAndLiveMentions`) sehingga pesan mention yang sudah terlihat di viewport sebelum fetch selesai langsung ditandai terbaca tanpa badge hantu.
  5. **Stability & Clean Code (Minor/Major)**: Timer highlight & scroll jump di `ChatScreen.tsx` dibersihkan pada unmount/tap ulang; seluruh nested ternary di `MessageBubble.tsx`, `notificationBackgroundTask.ts`, dan `messages.ts` diganti `if/else` bersih.

## DEC-10 — Remedi Audit Pass ke-2 (Skala Besar, Parsing `around_message_id`, & Ketahanan Jaringan)
- **Temuan & Remedi**:
  1. **Performance/Stability (Major)**: `GetNotifyMutedUserIDs` di `mentions_store.go` diubah dari klausul `IN (...)` dinamis menjadi query 1 parameter tetap (`WHERE conversation_id = $1 AND notify_muted = TRUE`) + interseksi in-memory. Kebal batas 999 bind parameter SQLite pada grup besar dan query plan PostgreSQL selalu ter-cache.
  2. **Security/Integrity (Major)**: `SetConversationNotifyMuted` kini memanggil `checkMemberExists` lebih dulu agar grup soft-deleted tidak dapat diubah preferensi mute-nya.
  3. **Cost/DoS (Minor)**: Batas `maxMentionsPerMessage` diperketat dari 50 menjadi 25 per pesan (mengingat `@all` tersedia untuk seluruh grup).
  4. **Correctness (Major)**: `messagesApi.getMessagesAround` kini memanggil `parseMentions(m.mentions)` agar pesan mention lama yang dilompati lewat tombol `@` tetap merender highlight 3-level dengan benar (sebelumnya masih berbentuk string JSON mentah).
  5. **Flaky Network & Race Safety (Major)**: `handleJumpToNextMention` menjaga guard `activeMentionRoomRef` saat pindah room di tengah fetch, menyembunyikan tombol `@` ketika mode `sourceWindow` aktif, dan hanya membersihkan ghost mention pada `404`/`403` (tidak menghapus antrean mention saat jaringan timeout/offline sementara).
