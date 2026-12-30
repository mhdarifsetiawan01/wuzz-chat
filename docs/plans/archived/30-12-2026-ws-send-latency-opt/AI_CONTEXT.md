# AI Context — Optimasi Latensi Pengiriman Pesan WebSocket Backend

> **Status**: Active Plan (Menunggu Persetujuan User sebelum eksekusi)
> **Branch Kerja**: `dev` (DILARANG bekerja/commit di `main`)
> **Scope**: `backend/` ONLY (Go) — **ZERO perubahan** di `mobile/`, `frontend/`, dan **ZERO perubahan skema/migrasi DB**.

---

## 1. Masalah & Bukti Empiris (Baseline 30-12-2026)

Hasil audit langsung pada perangkat fisik Android (`RMX3506`, percakapan DM dengan *Semantic*, backend live `wss://chat-api.wuzzhub.id/ws`):

| Skenario | Baseline Aktual | Analisis |
| :--- | :--- | :--- |
| TCP RTT HP ⇄ VPS (`chat-api.wuzzhub.id:443`) | **172 – 198 ms** | Normal. 1 pesan WebSocket seharusnya selesai ~250–400 ms. |
| Kirim teks DM *tanpa* baru mengetik (`test_audit_1`) | **~1.6 – 1.7 detik** (🕒 ➔ ✓) | **17 round-trip SQL berurutan** ke PostgreSQL Seoul (`aws-0-ap-northeast-2.pooler.supabase.com`, ~75–90 ms/RTT) + **1 Redis TLS `PUBLISH` sinkron** ke Upstash sebelum `TypeReceipt`/`TypeAck`. |
| Ketik teks lalu langsung tap Kirim (`test_audit_2`) | **~3.0 – 3.1 detik** (🕒 ➔ ✓) | `ReadPump` memproses `onTyping` secara sinkron (`CanSendContactTyping` membuka transaksi `FOR UPDATE` + **12 round-trip SQL** + `isAuthorizedForRoom` + Redis Publish = ~1.2–1.5 dtk), memblokir `onMessage` di belakangnya (*head-of-line blocking*). |

**Penyebab Regresi ("Makin Lambat")**: Commit `41e3e2b` (25-12-2026, Follow & DM Contact Policy P0–P7) mengaktifkan `dmContactPolicy` pada `SaveWithResult` dan `CanSendContactTyping`, yang menambah transaksi multi-query + lock `FOR UPDATE` pada setiap pesan dan setiap event `typing`.

---

## 2. Batas Repository & Lingkungan

- **Workspace Root**: `<workspace-root>` (monorepo `wuzz-chat`)
- **Target Package**:
  - `backend/internal/store` (`dm_contact_policy.go`, `contact_lock.go`, `follow_contact_backfill.go`)
  - `backend/internal/ws` (`client.go`, `hub.go`, `contact_policy.go`)
  - `backend/internal/app` (`wire.go`)
- **Dual-Driver Constraint**: Seluruh SQL **WAJIB** lulus untuk **SQLite** (unit test default via `modernc.org/sqlite`) DAN **PostgreSQL** (produksi Supabase via `github.com/lib/pq`, rebind `$1, $2, ...`).
- **Schema Verified (Rule 4.7 — DILARANG mengubah kolom/tabel)**:
  - `users(id, tenant_id, username, password_hash, dm_privacy, call_privacy, ...)` — unique index `uq_users_tenant_id(tenant_id, id)`
  - `conversations(id, tenant_id, type, parent_id, expires_at, status, ...)` — PK `id`
  - `conversation_members(conversation_id, user_id, reply_permission, cleared_at, ...)` — PK `(conversation_id, user_id)`, index `idx_conv_members_conv(conversation_id)`
  - `user_connections(id, tenant_id, requester_id, receiver_id, status, ...)` — unique index `uq_canonical_connection`
  - `user_follows(id, tenant_id, follower_id, followee_id, status, ...)` — unique `(tenant_id, follower_id, followee_id)`
  - `messages(id, room_id, from_id, ...)` — PK `id`, index `idx_messages_room_sender(room_id, from_id)`

---

## 3. Invarian Keamanan & Konkurensi (TIDAK BOLEH DILANGGAR)

1. **Deadlock-Free Lock Ordering (P2/P3/P4)**: Di dalam transaksi tulis (`saveContactMessages`, `RevokeReplyPermission`, `ClearOwnConversation`, `follow_repository.go`), lock `users` (`ORDER BY id FOR UPDATE`) **WAJIB** diambil **SEBELUM** lock `conversations` (`FOR UPDATE`).
2. **Fresh Fail-Closed Policy Enforcement**: Tidak boleh menggunakan cache TTL tanpa invalidasi untuk `reply_permission` atau status `blocked`. Begitu user melakukan `RevokeReplyPermission` atau `block`, pesan & typing berikutnya **WAJIB** langsung ditolak (dibuktikan oleh `TestDMContactSocketEnforcement`).
3. **Message ID Scope & Idempotency**:
   - Pengirim lain (`a`) mengirim ulang `msg.ID` milik `b` ➔ WAJIB mengembalikan `ErrMessageScope` (`MESSAGE_SCOPE_CONFLICT`), bahkan jika `b` sudah revoke.
   - Pengirim asli (`b`) melakukan retry `msg.ID` yang sudah tersimpan ➔ WAJIB idempoten (`inserted=false, err=nil`), TIDAK boleh re-broadcast, TIDAK boleh push ulang, dan TIDAK boleh mengubah `reply_permission` dari `'revoked'` kembali ke `'allowed'`.
4. **Never Trust Room ID Prefix for Persistence Authority**: Di dalam `saveContactMessages`, otoritas room (direct vs group, tenant, daftar anggota) tetap dibaca dari tabel `conversations` + `conversation_members` di dalam transaksi, bukan dari string prefix `roomID`.
5. **Deterministik pada Unit Test**:
   - Pemanggilan langsung `c.onTyping(...)` di unit test (`dm_contact_policy_test.go`, `hub_typing_tenant_test.go`, `scalability_optimizations_test.go`, `b3_chat_stability_test.go`) WAJIB tetap sinkron.
   - `Hub` tanpa `SetAsyncBrokerPublish(true)` WAJIB tetap memanggil `broker.Publish` secara sinkron agar spy di `TestDMContactSocketEnforcement` (`bs.calls.Load()`) dan `TestHub_ClusterSync` tidak pernah flaky.

---

## 4. Do-Not-Touch List

- ❌ `mobile/` — Tidak ada perubahan client mobile.
- ❌ `frontend/` — Tidak ada perubahan client web.
- ❌ `backend/internal/store/sql.go` (bagian `CREATE TABLE` / migrasi) & `backend/internal/store/follow_contact_schema.go` — Tidak ada perubahan skema/migrasi DB.
- ❌ `backend/internal/connection/infra/follow_repository.go` — Jangan ubah protokol lock order P2.
- ❌ `backend/internal/push/push.go` — `NotifyOfflineRecipients` sudah berjalan di goroutine terisolasi.
- ❌ Deployment ke VPS (`ssh deploy@...`) — DILARANG dijalankan tanpa izin tertulis eksplisit dari user.
