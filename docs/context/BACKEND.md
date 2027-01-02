# ⚙️ Backend Domain Context Primer — Wuzz Chat

## Hapus Pengikut · Fase 1

`FollowHandler` meneruskan Hapus Pengikut ke `FollowService.RemoveFollower`. Di `connection/infra/follow_repository.go`, `contactTx` memeriksa kedua akun lalu menghapus satu relasi masuk accepted sesuai ID dan tenant. WS hanya setelah commit.

## Feed Fase 1

`auth/middleware.go` menolak sesi yang tak dapat diverifikasi untuk jalur sensitif. `store/upload_tickets.go` mengembalikan hasil INSERT ke `api/media_handler.go`. POST di `api/link_preview.go` melewati cache bersama dan hanya mengembalikan metadata teks. `store/moderation_store.go` membatasi lampiran di detail laporan.

`feed/infra/sql_repository.go` memusatkan filter pembaca. `app/wire.go` mengikatnya ke seal P7 dan invalidasi Hub. `api/feed_private.go` memeriksa tiket dan melayani gambar melalui `storage/feed_private.go`. [Kontrak](../domains/COMMUNITY_FEED.md) · [Bukti deployment](../plans/active/SOCIAL_NETWORK_R2_QA.md#deploy-backend-perbaikan--1-januari-2027).

Alat lokal `cmd/feedinventory` menjalankan inventaris baca-saja secara bawaan. Subperintah [migrate](../OPERATIONS.md#migrasi-feed-ke-r2-privat) menyediakan `check` baca-saja untuk memeriksa gambar asli tanpa manifest serta tahap tulis eksplisit khusus operator, tanpa rute API atau perubahan skema.

[Backup lokal Feed](../OPERATIONS.md#backup-lokal-feed-sebelum-migrasi) memakai `ops/feed-backup.py` dan ekspor privat `cmd/feedinventory/backup.go`. Preflight dan create untuk operator. Rehearse memakai klaster sementara lokal, tanpa URL tujuan eksternal.

## Status penyimpanan

`api/storage_status_handler.go` memakai pemeriksaan sesi dan peran yang sama
dengan Status VPS. Snapshot Docker berasal dari kolektor host yang sama.
`storage/bucket_usage.go` mengumpulkan angka R2 secara terjadwal, sementara
`store/storage_status.go` membaca riwayat agregat dan kegagalan purge.

## Follow P7 dan Maintenance produksi

Runner `cmd/follow-contact-migrate` melakukan pause, preflight, dan activate.
Seal aktif mengalihkan follow, DM, call, profil dan game mutual. Recovery
menahan mutasi follow/privasi dan mempertahankan enforcement. Operasi lama
untuk request, respond, unfriend, dan pending menghasilkan 426. Pembahasan
gate di P2–P4 di bawah mencatat keadaan sebelum cutover. [Bukti cutover dan rilis](../plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).

`cmd/maintenance-control` dan Nginx menyediakan operasi Maintenance Penuh
secara independen. Backend membaca file kebijakan untuk Maintenance Fitur
dan memeriksa akses API, WebSocket, dan push.
[Runbook dashboard](../OPERATIONS.md#dashboard-maintenance).

Dokumen ini adalah acuan konteks utama untuk pengembangan, perbaikan bug, refactoring, dan penambahan fitur pada layer **Backend (Golang)**.

---

## 🛠️ 1. Tech Stack & Environment
- **Bahasa**: Golang (Go 1.26+)
- **Arsitektur**: Modular Monolith (Domain-Driven Design / Clean Architecture)
- **Database**: PostgreSQL (Supabase Pooler) dengan fallback SQLite (ModernC pure Go, WAL mode + Busy Timeout 5s)
- **Real-Time & Pub/Sub**: WebSocket (`gorilla/websocket`), Upstash Redis TLS (`rediss://...`) dengan In-Memory fallback broker
- **Push Notification**: FCM v1 (HTTP v1 API OAuth2 Google ADC) & W3C Web Push (VAPID RFC 8292 via `SherClockHolmes/webpush-go`)
- **Live Deployment**: VPS (Ubuntu 24.04, nginx reverse proxy + `deploy-chat.sh`) — `https://chat-api.wuzzhub.id`, WS: `wss://chat-api.wuzzhub.id/ws`

---

## 🏛️ 2. Struktur Modul Modular Monolith (`backend/internal/`)

```text
backend/
├── main.go                     # Slim entrypoint (55 baris, graceful shutdown)
└── internal/
    ├── app/
    │   ├── wire.go             # Dependency Injection & orchestrator container
    │   └── router.go           # Modular HTTP route registration
    ├── shared/config/          # Sentralisasi konfigurasi env & runtime
    ├── authz/                  # DOMAIN 1: Autentikasi & Identitas
    │   ├── entity.go           # User, Session, Device, Credentials
    │   ├── service.go          # Use cases login, register, password change, device limits
    │   ├── repository.go       # Interface AuthRepository
    │   └── worker/             # Background token/session cleanup
    ├── messaging/              # DOMAIN 2: Perpesanan & Chat Realtime
    │   ├── entity.go           # Message, Conversation, Receipt, Reaction
    │   ├── service.go          # Edit, delete, forward, pin/unpin, search, history
    │   ├── repository.go       # Interface MessageRepository
    │   └── infra/              # SQL Message Repository Adapter
    ├── group/                  # DOMAIN 3: Grup & Forum Topik
    │   ├── entity.go           # Group, SubGroup, JoinRequest, RBAC
    │   ├── service.go          # GroupService & ForumService
    │   ├── repository.go       # Interface GroupRepository
    │   └── worker/ttl_worker.go # SubGroupTTLWorker (auto-expire & auto-purge)
    ├── memory/                 # DOMAIN 4: Group Memory AI Engine
    │   ├── entity.go           # MemoryDraft, Artifact, Evidence
    │   ├── service.go          # MemoryService & Extraction Orchestrator
    │   ├── context_source.go   # Abstraksi ContextSource
    │   └── worker/             # PostgreSQL SKIP LOCKED Queue Worker
    ├── ws/                     # LAYER REAL-TIME: WebSocket Hub
    │   ├── hub.go              # Broadcast fanout O(M), membership cache, session kicks
    │   ├── client.go           # Read/Write pump, rate limiter, Targeted History Routing
    │   └── cluster.go          # Redis Pub/Sub cluster events (session_kick, device_kick)
    ├── push/                   # LAYER NOTIFIKASI: Pluggable Push Providers
    │   ├── push.go             # Interface PushProvider & Dispatcher
    │   ├── fcm.go              # FCMv1PushProvider (Silent Data-Only payload)
    │   └── webpush.go          # VAPIDWebPushProvider (RFC 8292)
    ├── api/                    # THIN TRANSPORT HANDLERS (HTTP Controllers)
    │   ├── auth_handler.go     # /api/auth/*
    │   ├── message_handler.go  # /api/messages/*, /api/conversations/*
    │   ├── group_handler.go    # /api/groups/*
    │   ├── memory_handler.go   # /api/memory/*
    │   └── media_handler.go    # /api/media/*, Store-and-Forward ACK
    └── store/                  # DATABASE ACCESS LAYER
        ├── sql.go              # DB init & idempotent non-destructive migrations
        ├── user_store.go       # SQLUserStore (Credential & device queries)
        ├── follow_contact_schema.go # Skema aditif P1, model dan entry point migrasi eksplisit
        ├── follow_contact_backfill.go # Snapshot/checkpoint follow_contact_v1 per tenant; belum enforcement
        └── sql_group_store.go  # SQLGroupStore (Legacy group access)
```

---

## 🔒 3. Aturan & Konvensi Wajib Backend

1. **Thin Transport Pattern**:
   - Handler di `backend/internal/api/` **HANYA** bertugas: parsing request JSON/param, validasi format, memanggil `Service`, dan serialisasi response JSON.
   - Dilarang menuliskan query SQL langsung di dalam file handler.
2. **Keamanan & Otorisasi**:
   - **Anti-BOLA/IDOR**: Validasi keanggotaan room (`isAuthorizedForRoom`) pada setiap request pesan atau frame WebSocket.
   - **Anti-SSRF**: Socket-level IP pinning pada scraper link preview (memblokir 14 subnet IP privat).
   - **Zero-Knowledge E2EE**: Server tidak pernah mendekripsi atau menyimpan plaintext pesan 1-on-1.
3. **Resilience & Jaringan Lambat**:
   - Berikan jeda flush minimal 500ms dan write deadline minimal 1000ms pada event pemutusan sesi (`SESSION_REPLACED`, Close Code 4001).
   - Deduplikasi pesan berbasis in-memory TTL 2 menit (`IsDuplicateAndRecord`) dengan presisi nanodetik.
4. **Targeted Multi-Device History Routing**:
   - Riwayat chat (`sendRoomHistory`) wajib dikirimkan langsung ke soket perangkat yang meminta (`c.send`), bukan disebar ke seluruh soket user untuk mencegah balapan antar-perangkat.

---

## Follow/privasi kontak P2 (lokal, belum cutover)

P4 menambahkan `connection/call_policy.go` (CallService/CallRepository),
`connection/infra/call_policy.go` (prepare/otorisasi transaksi), dan
`api/call_handler.go` (`POST /api/calls/prepare`). `PrivacyCallChecker` memilih
aturan baru lewat konfigurasi startup; `ws/call_policy.go` menegakkan offer di
`Hub.BroadcastRoom` sebelum state/fanout/push/broker. Room signaling tidak
membuka izin DM. Wire tetap `CallHandler.Ready=false` dan
`ConfigureContactPolicy(service,false)`, bersama gate DM/follow yang tertutup.
UI P5/P6 dan koordinasi cutover P7 belum dikerjakan.
[Kontrak, file dan verifikasi P4](../plans/active/FOLLOW_P4_HANDOVER.md).

`connection/follow.go` menyediakan layanan, model wire dan cursor; persistence
atomik di `connection/infra/follow_repository.go`; transport di
`api/follow_handler.go`. Evaluator murni bersama ada di
`shared/contactpolicy/rules.go`, tanpa dependency cycle ke store. P3 memakai
`store.LockContactUsers` sebelum membaca izin atau lock room/pesan. Status
hubungan membaca izin masuk penerima, tetapi tidak menggantikan enforcement.
`FollowService` mengirim notifier sesudah commit; wiring memakai NotifyUsers
bertenant dan broker existing. Rute, counter profil dan privacy baru tetap
`Ready=false` di wiring; jangan membuka gate sebelum P3/P4/P7. Game menyediakan
constructor follow terpisah untuk pengalihan sumber saat cutover. Detail dan
bukti: [serah terima P2](../plans/active/FOLLOW_P2_HANDOVER.md).

## 🧪 4. Testing & Verifikasi Backend

Follow/privasi kontak P1: runner `cmd/follow-contact-migrate` hanya menyiapkan
skema atau backfill eksplisit dari koneksi `FOLLOW_MIGRATION_DSN`; tidak memuat
konfigurasi produksi atau mengaktifkan fitur. Startup normal hanya menambah DDL.
Fixture dan prosedur pause/recovery SQLite/PostgreSQL ada di
[serah terima P1](../plans/active/FOLLOW_P1_HANDOVER.md).
Jalankan seluruh test suite dari root proyek:
```bash
cd backend && go test -v ./...
```
Pastikan seluruh unit & integration test lolos 100% tanpa race condition (`go test -race ./...`).

---

## ⚠️ 5. Peringatan Deployment Backend (VPS)
Setiap kali ada perubahan pada direktori `backend/`:
1. AI wajib menyertakan peringatan deployment ke pengguna dengan instruksi:
   ```bash
   ssh deploy@<VPS_IP> ./deploy-chat.sh
   ```
2. Eksekusi deployment hanya dilakukan setelah ada konfirmasi/persetujuan eksplisit dari pengguna.
3. Verifikasi ketersediaan server setelah deploy (status HTTP 200 OK).
4. Jika `ssh` ke port 22 timeout, kemungkinan jaringan (ISP/WiFi) memblokir port 22 keluar. sshd di VPS juga mendengarkan di port **2222**: `ssh -p 2222 deploy@<VPS_IP> ./deploy-chat.sh` (atau alias lokal di `~/.ssh/config`). Alternatif tanpa SSH: Web Console panel VPS, login `deploy`, jalankan `./deploy-chat.sh`.

## Forum Completion Loop — Paket B (18 Oktober 2026)

Lifecycle Forum Saya diturunkan di `sql_group_store_forums.go` dengan join job/draf/memori berfilter tenant + grup + forum. Handler memproyeksikan status melalui gate whitelist yang sama dengan detail grup. `parent_role` menjadi sumber izin review; ID draf internal tidak masuk JSON. Tetap satu query, membership ganda dan limit 300, tanpa migrasi.

Hasil tes dan batas verifikasi: [rencana Forum Completion Loop](../plans/archived/28-10-2026-backlog-selesai/FORUM_COMPLETION_LOOP.md). Paket B belum diuji di perangkat; uji notifikasi nyata Paket A tetap ditunda pengguna. Deploy/APK dilakukan pengguna; tidak ada perubahan versi atau data produksi.

## Forum Completion Loop — Paket C (19 Oktober 2026, lokal)

`GET /api/messages?room_id=sub_…&message_id=…` memperluas history untuk konteks sumber: maksimal 20 pesan sebelum/sesudah + anchor, berurutan waktu/ID. SQL memeriksa pasangan room/message, tenant user/forum/induk, membership forum dan induk, cutoff history viewer, serta penghapusan viewer/semua. Memori tidak memberikan akses tambahan ke forum privat. Forum berakhir tetap readable; aturan mutasi lama dipertahankan.

Detail/review Memori mobile/web menyediakan **Lihat Pesan Asli**, navigasi forum, scroll/highlight sementara, serta galat sumber tidak tersedia atau coba lagi manual untuk gangguan jaringan. Jendela konteks terpisah dari cache history terbaru; request dibatalkan saat target/sesi berganti dan hasil terlambat diabaikan. Web memakai lifecycle Forum Saya, istilah yang sama, dan gate `memory_enabled`; deep link/notifikasi A dan lifecycle/badge B dipertahankan.

Tes otomatis lulus; Paket C belum diuji di APK/browser interaktif/E2E atau PostgreSQL produksi. Deploy backend/frontend dan APK baru dilakukan pengguna. Rincian kontrak, tes, dan batas verifikasi: [rencana Forum Completion Loop](../plans/archived/28-10-2026-backlog-selesai/FORUM_COMPLETION_LOOP.md#paket-c--implementasi-lokal-19-oktober-2026). Catatan “Paket B belum diuji di perangkat” di entri historis sebelumnya sudah digantikan oleh hasil HP B pada akhir rencana; badge >0/review B dan notifikasi nyata A tetap belum terverifikasi.

## DM/clear/revoke P3 (lokal, gate tertutup)

`store/dm_contact_policy.go` menjadi guard transaksi Save/SaveWithResult dan
forward SQL aktif; memakai LockContactUsers P2 lalu lock room terurut. Aturan
murni tetap shared/contactpolicy. `messaging/contact_policy.go` + adapter SQL
menghubungkan revoke dan clear tanpa menambah SQL di handler. Endpoint suffix
`api/chat_contact_policy.go` dipasang pada `/api/conversations/`; clear/pin tetap
rute exact existing. Tenant WS berasal dari koneksi; forward/clear/revoke dari
sesi. Field StoredMessage.TenantID hanya internal, tidak menerima JSON klien.

Wiring memanggil ConfigureDMContactPolicy(false, notifier); P7 harus mengaktifkan
bersama gate follow/call/cutover setelah readiness. Notifier sesudah commit
mengirim contact_policy_changed atau conversation_cleared melalui NotifyUsers
bertenant. Fallback Hub menyimpan sebelum fanout dan tidak meneruskan error atau
duplikat; cache TTL bukan dasar ACK. Perbaikan ini dan scope duplikat berlaku
juga saat gate mati. Detail: [serah terima P3](../plans/active/FOLLOW_P3_HANDOVER.md).
