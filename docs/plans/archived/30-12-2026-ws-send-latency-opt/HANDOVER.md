# Handover & Turnkey Execution Guide — Optimasi Latensi Pengiriman Pesan WebSocket Backend

> Dokumen ini dirancang agar model standar/lower-tier dapat langsung mengeksekusi rencana dari Task 1 sampai selesai tanpa menebak kontrak atau terjebak gotcha.

---

## 1. Urutan Eksekusi (Copy-Pasteable)

Pastikan berada di branch `dev` (`git branch --show-current` ➔ `dev`), lalu eksekusi berurutan:

1. **Task 1**: Edit `backend/internal/store/dm_contact_policy.go` (`CanSendContactTyping` 1-query read-only + `isTombstoneContactUser`), buat `backend/internal/store/dm_contact_policy_perf_test.go`.
   - Verifikasi: `cd backend && go test -v -run "TestCanSendContactTyping" ./internal/store/... && go test -v -run "TestDMContactSocketEnforcement" ./internal/ws/...`
2. **Task 2**: Edit `backend/internal/ws/contact_policy.go` (`dmContactPolicyEnabled`), `backend/internal/ws/client.go` (`typingInFlight atomic.Bool`, `dispatchTypingAsync`, `handleMessageWithMode`, skip `isAuthorizedForRoom` ganda di `onTyping` DM), buat `backend/internal/ws/typing_nonblocking_test.go`.
   - Verifikasi: `cd backend && go test -race -v -run "TestTyping|TestDMContact|TestHub_Typing|TestB3" ./internal/ws/...`
3. **Checkpoint 1**: `cd backend && go test -race -count=1 ./internal/store/... ./internal/ws/...`
4. **Task 3**: Edit `backend/internal/store/contact_lock.go` (batch `IN (...) ORDER BY id FOR UPDATE` untuk Postgres), `backend/internal/store/dm_contact_policy.go` (`lockAndValidateContactUsers`, 1-query `readContactRoom` dengan `FOR UPDATE OF c`, fold cek duplikat+block single-message DM, short-circuit `openContactDM`), lengkapi `backend/internal/store/dm_contact_policy_perf_test.go`.
   - Verifikasi: `cd backend && go test -race -v ./internal/store/... && go test -race -v -run "TestDMContact|TestChatHandlerForward" ./internal/ws/... ./internal/api/... ./internal/app/...`
5. **Task 4**: Edit `backend/internal/ws/client.go` (skip `IsConversationExpired` untuk `dm_` dan skip `isAuthorizedForRoom` ganda saat `dmContactPolicyEnabled()` pada `dm_`), tambah spy test di `backend/internal/ws/typing_nonblocking_test.go`.
   - Verifikasi: `cd backend && go test -race -v -run "TestDMContact|TestForumReadOnly|TestHub_Tenant|TestB3|TestTyping" ./internal/ws/...`
6. **Task 5**: Edit `backend/internal/ws/client.go` (kirim `SafeSend(TypeReceipt)` + `sendAck` sebelum `BroadcastRoom`), `backend/internal/ws/hub.go` (`SetAsyncBrokerPublish` bounded worker pool), `backend/internal/app/wire.go` (`hub.SetAsyncBrokerPublish(true)`), buat `backend/internal/ws/hub_cluster_perf_test.go`.
   - Verifikasi: `cd backend && go test -race -v -run "TestHub_Cluster|TestAsyncBroker|TestDMContact|TestAck" ./internal/ws/...`
7. **Checkpoint Final**:
   ```bash
   cd backend && go vet ./... && go test -race -count=1 ./internal/store/... ./internal/ws/... ./internal/app/... && go test -count=1 ./...
   ```

---

## 2. Daftar Gotcha & Jebakan Kritis (WAJIB DIBACA SEBELUM KODING)

1. **PostgreSQL `FOR UPDATE` + `LEFT JOIN`**:
   - ❌ SALAH: `SELECT ... FROM conversations c LEFT JOIN conversation_members cm ... FOR UPDATE` ➔ **ERROR di PostgreSQL**: `FOR UPDATE cannot be applied to the nullable side of an outer join`! (SQLite TIDAK menjalankan `FOR UPDATE`, jadi bug ini tidak akan muncul di unit test SQLite!)
   - ✅ BENAR: Selalu tulis `FOR UPDATE OF c` dan buat unit test yang memverifikasi string SQL `postgres` secara eksplisit!
2. **Jangan Ubah `c.onTyping` Menjadi Async untuk Pemanggil Langsung**:
   - `dm_contact_policy_test.go`, `hub_typing_tenant_test.go`, `scalability_optimizations_test.go`, dan `b3_chat_stability_test.go` memanggil `a.onTyping(...)` langsung lalu mengecek `len(b.send)` pada baris berikutnya.
   - Async dispatch (`dispatchTypingAsync`) **HANYA** boleh dipanggil dari jalur `ReadPump()`.
3. **Struct Literal `&Client{...}` di Unit Test**:
   - Beberapa test membuat `&Client{...}` tanpa memanggil `NewClient(...)`. Oleh karena itu gunakan `atomic.Bool` (zero-value safe), **JANGAN** gunakan channel yang harus di-`make(...)` di `NewClient`.
4. **Urutan Cek Duplikat ID vs Revoke di `saveContactMessages`**:
   - Di `TestDMContactSocketEnforcement`: setelah `b` revoke, jika `a` mengirim `ID: "first"` (milik `b`), hasil WAJIB `ErrMessageScope` (`MESSAGE_SCOPE_CONFLICT`), bukan `ErrContactRestricted`. Jika `b` retry `ID: "first"`, hasil WAJIB `inserted=false, err=nil` dan `reply_permission` tetap `'revoked'` (tidak boleh dibuka lagi oleh `openContactDM`).
   - Pastikan pengecekan `(existingRoom, existingSender)` selalu dieksekusi **sebelum** `allowContactDM` dan `openContactDM`.
5. **Default `Hub.asyncBrokerPublish` Harus `false`**:
   - `TestDMContactSocketEnforcement` langsung membaca `calls := bs.calls.Load()` setelah `b.onMessage(...)` kembali. Jika async publish aktif secara default di `NewHub`, test tersebut akan flaky. Aktifkan `hub.SetAsyncBrokerPublish(true)` hanya di `backend/internal/app/wire.go` (dan eksplisit di test baru `hub_cluster_perf_test.go`).
6. **JANGAN Sentuh Test `TestHub_LiveRedisClusterSync`**:
   - Test tersebut terkoneksi ke Upstash live (otomatis `t.Skipf` bila sandbox tanpa internet); jangan ubah test tersebut.
7. **Peringatan Deployment VPS**:
   - Setelah implementasi selesai dan lolos seluruh test, **WAJIB** tampilkan peringatan deploy backend VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) dan **DILARANG** menjalankan deploy atau `git commit`/`git push` sebelum user memberi persetujuan eksplisit.

---

## 3. Baseline & Target Verifikasi Pasca-Deploy (Opsional Atas Izin User)

Setelah user menyetujui implementasi & deploy ke VPS, pengukuran ulang dapat dilakukan di HP (`RMX3506`, chat *Semantic*):
- Baseline sebelum optimasi: **~1.7 dtk** (tanpa ketik) / **~3.0 – 3.1 dtk** (ketik ➔ kirim).
- Target setelah optimasi: **~0.55 – 0.75 dtk** (konsisten di kedua skenario).
