# Decision Log — Optimasi Latensi Pengiriman Pesan WebSocket Backend

---

### DEC-PERF-001: Tetap Fresh Read-Only (1 SQL Query) untuk `CanSendContactTyping` Alih-Alih TTL Cache
- **Tanggal**: 30-12-2026
- **Konteks**: `CanSendContactTyping` sebelumnya membuka transaksi `FOR UPDATE` + 12 query SQL (~1.1–1.3 dtk ke Supabase Seoul) yang juga mengunci baris `users` dan `conversations` pada setiap event mengetik.
- **Keputusan**: Menggantinya dengan **1 single read-only SQL query** (tanpa `BEGIN`, `FOR UPDATE`, `COMMIT`), bukan cache TTL.
- **Alasan**:
  1. `TestDMContactSocketEnforcement` dan kontrak P3 mensyaratkan enforcement langsung (*fresh fail-closed*) begitu `RevokeReplyPermission` atau `block` terjadi — cache TTL tanpa invalidasi lintas-instance berisiko membocorkan typing setelah revoke/block.
  2. Event `typing` bersifat *ephemeral* (tidak menulis data apapun) sehingga tidak membutuhkan `FOR UPDATE` write lock.
  3. Dipadukan dengan *non-blocking coalesced dispatch* di `ReadPump`, latensi 1 query (~80 ms) tidak lagi memblokir `onMessage` sama sekali (0 ms dampak ke pengiriman pesan).

---

### DEC-PERF-002: Non-Blocking Typing Dispatch Hanya di Jalur `ReadPump` (Tetap Sinkron untuk Pemanggil Langsung `c.onTyping`)
- **Tanggal**: 30-12-2026
- **Konteks**: `ReadPump` menjalankan `c.handleMessage(msg)` secara sinkron; jika user mengetik lalu langsung kirim, `onTyping` memblokir `onMessage` (~1.3 dtk). Namun beberapa unit test (`dm_contact_policy_test.go`, `hub_typing_tenant_test.go`, `scalability_optimizations_test.go`, `b3_chat_stability_test.go`) memanggil `c.onTyping(...)` secara langsung lalu langsung mengecek `len(peer.send)`.
- **Keputusan**: Gunakan `typingInFlight atomic.Bool` pada `Client` dan jalankan `dispatchTypingAsync` **hanya** saat pesan masuk dari `ReadPump`; biarkan `c.onTyping(msg)` tetap sinkron.
- **Alasan**: Menghilangkan *head-of-line blocking* 100% di produksi, mencegah goroutine explosion (maks 1 goroutine typing/koneksi via `CompareAndSwap`), zero-value safe untuk `&Client{}` struct literal, dan menjaga 100% determinisme seluruh unit test yang ada.

---

### DEC-PERF-003: Pertahankan Lock Ordering `(users ORDER BY id FOR UPDATE) ➔ (conversations FOR UPDATE OF c)` di `saveContactMessages`
- **Tanggal**: 30-12-2026
- **Konteks**: `saveContactMessages` saat ini memakan 15 SQL round-trip karena discovery 2 query + loop `LockContactUsers` per user + 3× `validContactUser` + inside-TX `readContactRoom` 2 query + pre-insert dup check + `contactBlocked` + `SELECT COUNT(*)` di `openContactDM`.
- **Keputusan**:
  - Kompres menjadi **6 SQL round-trip** dengan menggabungkan lock+validasi user (`SELECT id, username, password_hash ... ORDER BY id FOR UPDATE`), 1-query room (`LEFT JOIN ... FOR UPDATE OF c`), folding cek duplikat+block ke query dalam transaksi, dan short-circuit `openContactDM` saat kedua pihak sudah `'allowed'`.
  - **TIDAK** menghilangkan discovery sebelum `BeginTx` dan **TIDAK** mempercayai prefix `roomID` untuk menentukan user ID yang dikunci.
- **Alasan**: Mencegah deadlock terhadap `follow_repository.go` (yang selalu mengunci `users` sebelum `conversations`) dan mencegah bypass jika `roomID` berbentuk hash `dm_<sha256>`. Penggunaan `FOR UPDATE OF c` mutlak diperlukan agar valid di PostgreSQL saat memakai `LEFT JOIN`.

---

### DEC-PERF-004: Reorder `TypeReceipt` + `TypeAck` Sebelum `BroadcastRoom` & Opt-In Bounded Async Broker Publish
- **Tanggal**: 30-12-2026
- **Konteks**: Di `client.go:onMessage`, `BroadcastRoom` (yang menjalankan `RedisBroker.Publish` ke Upstash secara sinkron) dipanggil **sebelum** `c.SafeSend(TypeReceipt)` dan `c.sendAck(...)`. Selain itu `TestDMContactSocketEnforcement` membaca `bs.calls.Load()` secara langsung setelah `onMessage` kembali.
- **Keputusan**:
  1. Kirim `TypeReceipt` & `TypeAck` ke pengirim segera setelah `SaveMessageWithResult` sukses commit ke DB, lalu panggil `BroadcastRoom`.
  2. Tambahkan `Hub.SetAsyncBrokerPublish(enabled bool)` dengan bounded worker pool (4 worker, buffer 1024) yang diaktifkan di `backend/internal/app/wire.go` untuk produksi, sedangkan default `NewHub` tetap sinkron.
- **Alasan**: Pengirim tidak lagi menunggu round-trip Upstash Redis untuk melihat centang ✓, `ReadPump` tidak terblokir oleh jitter Upstash, dan seluruh unit test existing dengan mock spy tetap 100% deterministik.
