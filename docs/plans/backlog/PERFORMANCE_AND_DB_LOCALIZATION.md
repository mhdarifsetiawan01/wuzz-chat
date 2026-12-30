# Rencana Backlog: Kolokasi Database (VPS/Singapore) & Optimasi Kecepatan Menyeluruh

> **Status:** Backlog baru (30 Des 2026) — **belum boleh dieksekusi** tanpa instruksi eksplisit pengguna.
> **Prasyarat selesai:** Optimasi hot-path WebSocket & DM Contact Policy tahap 1 (`c1408ea`, live di VPS 30 Des 2026 — arsip [`../archived/30-12-2026-ws-send-latency-opt/HANDOVER.md`](../archived/30-12-2026-ws-send-latency-opt/HANDOVER.md)).

---

## 1. Baseline Empiris Produksi (30 Des 2026 — Pasca `c1408ea`)

Pengukuran langsung pada perangkat fisik Android (`RMX3506`) dan log live container `wuzz-backend`:

| Metrik / Endpoint | Baseline Aktual (`c1408ea`) | Akar Penyebab Utama |
| :--- | :---: | :--- |
| **Network RTT HP ⇄ VPS** | **172 – 198 ms** | Normal (batas fisik jaringan seluler/ISP). |
| **1× SQL Round-Trip VPS ⇄ Supabase Seoul (`GET /health`)** | **169 – 173 ms** | Jarak lintas region: VPS (SEA) ⇄ Supabase `ap-northeast-2` (Seoul). |
| **Kirim pesan DM (🕒 ➔ ✓)** | **1,20 – 1,25 dtk** *(turun dari 1,7–3,1 dtk)* | `6 round-trip SQL × 170 ms` (~1,02 dtk) + `180 ms` HP⇄VPS. `onTyping` blocking sudah **0 ms**. |
| **`GET /api/follows/status/:id`** | **1.495 – 1.731 ms** | ~9–10 SQL round-trip berurutan ke Seoul + dipanggil ulang setiap ACK/pesan. |
| **`POST /api/messages/receipt`** | **500 – 660 ms** | ~3–4 SQL round-trip ke Seoul. |
| **`GET /api/messages/pinned`** | **515 ms** | ~3 SQL round-trip ke Seoul. |
| **`GET /api/conversations`** | **339 – 517 ms** | ~2–3 SQL round-trip ke Seoul, dan kadang terpanggil 2–3× berdekatan saat kirim pesan. |

**Inti Masalah:** Selama PostgreSQL berada di Seoul (`~170 ms/RTT`), setiap tambahan 1 query SQL di endpoint apa pun langsung menambah **+170 ms** latensi yang dirasakan pengguna.

---

## 2. Track A — Infrastruktur: Kolokasi Database & Redis (Dampak Terbesar)

### A1. Migrasi PostgreSQL ke Satu VPS dengan Backend *(Self-Hosted PostgreSQL 16)*
- **Target Dampak:** RTT DB turun dari **170 ms ➔ 1–3 ms** (**~60–100× lebih cepat per query!**).
  - Kirim pesan DM: **1,20 dtk ➔ ~0,20 – 0,25 dtk** *(secepat WhatsApp instan)*.
  - `GET /api/follows/status/:id`: **1,7 dtk ➔ < 25 ms**.
  - `GET /api/conversations`: **500 ms ➔ < 15 ms**.
  - Buka chat / load history / group info / feed: seluruh aplikasi terasa instan.
- **Prasyarat & Checklist Keamanan Wajib (Anti-Data-Loss):**
  1. **Audit Resource VPS:** Pastikan RAM & SSD VPS mencukupi untuk `wuzz-backend` + `wuzz-livekit-voice` + `wuzz-coturn` + `postgres:16-alpine` (setel `mem_limit`, `shared_buffers`, `effective_cache_size`, `work_mem`, `max_connections` terukur, serta monitoring disk di panel Status VPS).
  2. **Automated Encrypted Off-Site Backup (MANDATORY sebelum go-live):**
     - Cron `pg_dump --format=custom` harian (+ opsional WAL archiving) yang dienkripsi dan diunggah otomatis ke bucket Cloudflare R2 terpisah (`wuzzchat-db-backups`).
     - Retensi rolling (misal 7 harian + 4 mingguan) + uji `pg_restore` berkala untuk membuktikan backup valid.
  3. **Keamanan Jaringan:** PostgreSQL hanya bind ke `127.0.0.1` / Docker internal network (`wuzz-net`), **tidak pernah** ekspos port `5432` ke publik, pakai password acak kuat + `scram-sha-256`.
  4. **Prosedur Cutover Zero-Data-Loss:**
     - Aktifkan **Maintenance Penuh** (hentikan seluruh writer).
     - Ambil snapshot penuh `pg_dump --format=custom --no-owner --no-acl` dari Supabase.
     - Restore ke PostgreSQL lokal VPS (`pg_restore`), jalankan `ANALYZE`, dan verifikasi jumlah baris + integritas tabel inti (`users`, `conversations`, `conversation_members`, `messages`, `user_follows`, `user_connections`, `star_ledger`, `follow_contact_cutover`).
     - Ganti `DATABASE_URL` di `.env` VPS, jalankan `docker compose up -d`, verifikasi `GET /health` (< 5 ms), lalu lakukan smoke test akun uji sebelum membuka Maintenance.
     - Simpan database Supabase lama dalam mode *read-only / standby* selama minimal 7 hari sebagai jalur rollback cepat.

### A2. Alternatif Managed DB: Pindah Region Supabase ke Singapore (`ap-southeast-1`)
- Jika belum ingin mengelola backup/HA PostgreSQL sendiri di VPS, memindahkan proyek Supabase dari Seoul (`ap-northeast-2`) ke **Singapore (`ap-southeast-1`)** tetap memangkas RTT DB dari **170 ms ➔ ~2–15 ms** (kirim pesan turun ke **~0,25 – 0,35 dtk**) dengan prosedur cutover *dump & restore* yang sama.

### A3. Kolokasi Redis Lokal di VPS (`redis:7-alpine`)
- Saat ini backend terhubung ke **Upstash Cloud (`rediss://`)** padahal hanya berjalan 1 container `wuzz-backend` di VPS.
- Memindahkan Redis ke container lokal di VPS (jaringan internal Docker, `maxmemory` + `allkeys-lru` untuk cache) memangkas RTT Redis dari ~60–150 ms ➔ **< 1 ms**, menghilangkan risiko limit request harian Upstash, dan membuat fitur cache in-memory/Redis jauh lebih agresif. *(Jika kelak scale ke multi-VPS, tinggal arahkan kembali `REDIS_URL` ke Redis cluster privat di region yang sama.)*

---

## 3. Track B — Optimasi Kode Backend (Berlaku di Seoul Maupun VPS)

Dapat dikerjakan independen meskipun migrasi DB belum dilakukan:

### B1. Kompres `GET /api/follows/status/:id` (**1,7 dtk ➔ ~250–350 ms di Seoul / < 10 ms di VPS**)
- Endpoint ini saat ini menjadi request HTTP paling lambat di log produksi (`1.495–1.731 ms`), karena mengeksekusi ~9–10 query SQL berurutan (cek user, tenant, follow outgoing/incoming, block 2 arah, privasi DM/call, room DM, `reply_permission`).
- **Solusi:** Gabungkan menjadi **1–2 single read-only SQL query** (menggunakan pola CTE/subquery terindeks seperti yang telah terbukti berhasil pada `CanSendContactTyping` di `c1408ea`), sambil mempertahankan 100% semantik fail-closed P2/P3/P4.

### B2. Kompres `POST /api/messages/receipt` & `GET /api/messages/pinned` (**500–660 ms ➔ ~170–200 ms di Seoul**)
- Audit dan gabungkan pengecekan sesi/membership/operasi DB di kedua endpoint agar hanya memakan **1 SQL round-trip** per request.

### B3. Stored Procedure PostgreSQL `save_contact_message(...)` *(Opsional — Hanya Jika Tetap Lama di Supabase Seoul)*
- Jika migrasi DB ke VPS/Singapore ditunda dalam waktu lama, memindahkan logika atomik `saveSingleContactMessage` (`discovery + BEGIN + lock users + lock room + dup/block check + openContactDM + INSERT + COMMIT`) ke **1 PL/pgSQL function** di PostgreSQL akan memangkas **6 round-trip SQL ➔ 1 round-trip SQL**.
- Estimasi hasil bahkan saat DB masih di Seoul: pending kirim pesan DM turun dari **1,20 dtk ➔ ~0,35 dtk** (`1 × 170ms + 180ms`).
- *Trade-off:* Menambah kompleksitas maintenance dual-driver (PL/pgSQL untuk Postgres + Go fallback untuk SQLite). Jika Track A1/A2 jadi dilakukan, B3 **tidak lagi diperlukan**.

### B4. Cache Stat File `maintenance.Gate.Allows` di Hot-Path WebSocket
- Di `backend/internal/maintenance/state.go`, `Gate.Allows` melakukan `os.Stat` + pembacaan berkas policy pada **setiap frame** `ReadPump` dan `WritePump`.
- Tambahkan cache in-memory ringan ber-TTL **1–2 detik** (atomic snapshot) agar hot-path WebSocket bebas syscall disk berulang namun tetap merespons aktivasi Maintenance dalam ≤ 2 detik.

### B5. Optimasi `onJoin` Saat Membuka Ruang Chat
- Saat user membuka room, `onJoin` menjalankan `MarkUserMessagesAsDelivered`, `sendRoomHistory`, dan `MarkRoomMessagesAsRead` secara sekuensial di `ReadPump`.
- Pastikan `MarkUserMessagesAsDelivered` hanya dijalankan saat koneksi baru terhubung (bukan diulang di setiap perpindahan room jika sudah ditandai), dan kirim `history` lebih dulu sebelum update receipt agar daftar pesan muncul lebih cepat.

---

## 4. Track C — Optimasi Client Mobile & Web (Perceived Speed & Pengurangan Traffic Redundan)

### C1. Kurangi Panggilan Redundan `GET /api/follows/status/:id` di Mobile (`ChatScreen`)
- Log live VPS menunjukkan `GET /api/follows/status/:id` (1,5–1,7 dtk) terpanggil ulang **setiap kali pesan/ACK masuk** melalui `revalidate()`.
- Karena backend sudah memancarkan event WebSocket `contact_policy_changed` secara real-time saat ada mutasi block/revoke/privacy/follow, `revalidate()` pada `ack`/`message` dapat diberi **throttle/cooldown singkat** (misal 10–15 detik) sambil tetap melakukan refresh instan pada `contact_policy_changed`, `error`, `reconnect`, dan `AppState` foreground. Ini langsung memotong beban DB secara signifikan saat user sedang chatting intensif.

### C2. Coalescing `GET /api/conversations` Pasca Kirim Pesan
- Log live VPS menunjukkan 2–3 request `GET /api/conversations` (masing-masing 340–517 ms) terpanggil berdekatan dalam 1–2 detik setelah kirim pesan.
- Perkuat *in-flight request dedup* & cooldown di `ConversationContext`, serta perbarui `last_message` daftar obrolan secara optimistik dari state lokal tanpa memicu full refresh berulang.

### C3. Selalu Gunakan Delta Sync (`since`) Saat `joinRoom`
- Pastikan `ChatScreen` mengirim parameter `since` (timestamp pesan terakhir yang sudah tercache di SQLite lokal) pada `websocketClient.joinRoom(roomId, since)` agar server hanya mengambil pesan baru (delta) ketimbang 50 pesan penuh setiap kali user keluar-masuk chat.

---

## 5. Urutan Prioritas yang Direkomendasikan

| Prioritas | Item | Usaha | Dampak Kecepatan |
| :---: | :--- | :---: | :--- |
| **P0** | **A1 / A2** — Kolokasi PostgreSQL (VPS + backup R2 terenkripsi, atau Supabase Singapore) | Sedang | 🔥 **Masif (5–6× lebih cepat di seluruh app; kirim chat ~0,2–0,3 dtk)** |
| **P1** | **B1 + C1** — Kompres `GET /api/follows/status` (1 query) + throttle `revalidate()` di mobile | Kecil | 🔥 **Besar (potong beban DB & latensi 1,7 dtk ➔ < 30 ms)** |
| **P1** | **C2 + C3** — Coalesce `GET /api/conversations` + aktifkan delta `joinRoom(since)` | Kecil | **Menengah–Besar (buka chat & daftar chat jauh lebih ringan)** |
| **P2** | **A3** — Kolokasi Redis lokal di VPS | Kecil | **Menengah (cache < 1 ms & hemat kuota Upstash)** |
| **P2** | **B2 + B4 + B5** — Kompres receipt/pinned, cache stat maintenance, optimasi `onJoin` | Kecil | **Menengah (stabilitas & responsivitas saat traffic ramai)** |
| **Opsional** | **B3** — PL/pgSQL `save_contact_message` *(hanya jika DB batal pindah dari Seoul)* | Sedang | **Besar khusus kirim DM di Seoul (1,2 dtk ➔ ~0,35 dtk)** |
