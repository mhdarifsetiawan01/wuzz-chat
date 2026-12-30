# Implementation Progress — Optimasi Latensi Pengiriman Pesan WebSocket Backend

> **Status**: ✅ Seluruh 5 Task + Full Verification Gate & Self-Review Selesai (Menunggu Konfirmasi "Selesai" dari User — BELUM commit/arsip/deploy).
> Legend: `[ ]` Pending · `[/]` In Progress · `[x]` Done

---

## Phase 1: Eliminasi Head-of-Line Blocking `onTyping` (Target Hemat: ~1.2–1.5 dtk)
- [x] **Task 1**: Kompres `CanSendContactTyping` dari 12 SQL + `FOR UPDATE` menjadi 1 read-only SQL query di `backend/internal/store/dm_contact_policy.go` + tambah unit test di `backend/internal/store/dm_contact_policy_perf_test.go`
- [x] **Task 2**: Non-blocking coalesced `TypeTyping` dispatch di `ReadPump` (`backend/internal/ws/client.go`, `backend/internal/ws/contact_policy.go`) + skip `isAuthorizedForRoom` ganda untuk DM policy aktif + tambah `backend/internal/ws/typing_nonblocking_test.go`
- [x] **Checkpoint 1**: `cd backend && go test -race -count=1 ./internal/store/... ./internal/ws/...`

## Phase 2: Kompresi SQL Round-Trip `saveContactMessages` & Pre-Save Gates (Target Hemat: ~0.9–1.0 dtk)
- [x] **Task 3**: Batch `LockContactUsers` (`backend/internal/store/contact_lock.go`), `lockAndValidateContactUsers`, 1-query `readContactRoom` (`FOR UPDATE OF c`), fold cek duplikat+block single-message DM, & short-circuit `openContactDM` di `backend/internal/store/dm_contact_policy.go` + test di `dm_contact_policy_perf_test.go`
- [x] **Task 4**: Skip `IsConversationExpired` untuk `dm_` dan skip `isAuthorizedForRoom` ganda saat `dmContactPolicy` aktif di `backend/internal/ws/client.go` + tambah verifikasi spy test

## Phase 3: Post-Commit ACK Instan & Bounded Async Redis Publish (Target Hemat: ~60–150 ms)
- [x] **Task 5**: Pindahkan `SafeSend(TypeReceipt)` & `sendAck` sebelum `BroadcastRoom` di `backend/internal/ws/client.go` + tambahkan `SetAsyncBrokerPublish` (bounded worker pool) di `backend/internal/ws/hub.go` + aktifkan di `backend/internal/app/wire.go` + tambah `backend/internal/ws/hub_cluster_perf_test.go`

## Phase 4: Verifikasi, Self-Review & Handover
- [x] **Gate 1**: `cd backend && go vet ./...` (0 warnings/errors)
- [x] **Gate 2**: `cd backend && go test -race -count=1 ./internal/store/... ./internal/ws/... ./internal/app/...` (100% PASS)
- [x] **Gate 3**: `cd backend && go test -count=1 ./...` (seluruh 28 paket backend 100% PASS)
- [x] **Gate 4**: Mandatory Self-Review + remediasi 1 temuan data race (`c.RoomID` snapshot di `dispatchTypingAsync` + `c.GetProfile()` di `onTyping`, re-verified `-race` 100% PASS)
- [x] **Gate 5**: Laporkan hasil + bukti test + peringatan deploy VPS ke user & tunggu konfirmasi "selesai" (NO commit/push/deploy otomatis)
