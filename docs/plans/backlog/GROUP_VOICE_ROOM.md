# Rencana Backlog: Obrolan Suara di Dalam Grup (*Group Voice Room*)

> **Status:** `DRAF SPESIFIKASI — SIAP PERENCANAAN IMPLEMENTASI` (belum ada kode; menunggu perintah eksplisit pengguna untuk mulai eksekusi)  
> **Disepakati dalam diskusi:** 27 Desember 2026  
> **Tenant Scope:** Eksklusif tenant `'default'` (sejajar dengan Group Live Streaming & Stars).  
> **Rujukan Terkait:** [`../../domains/GROUP_LIVE_STREAMING.md`](../../domains/GROUP_LIVE_STREAMING.md), [`../../domains/STARS_WALLET.md`](../../domains/STARS_WALLET.md), [`../../domains/WEBRTC_CALLING.md`](../../domains/WEBRTC_CALLING.md), [`../../domains/GROUP_FORUM.md`](../../domains/GROUP_FORUM.md), [`LIVE_HOST_PERMISSIONS.md`](LIVE_HOST_PERMISSIONS.md), [`ADS_AND_REWARDS_PLAN.md`](ADS_AND_REWARDS_PLAN.md).

---

## 1. Tujuan & Nilai Produk

Menghadirkan **ruang obrolan suara (*audio-only*) di dalam grup** bergaya rapat Zoom yang secara fleksibel juga bisa diubah menjadi format **Podcast / Talkshow Audio** tanpa memutus sambungan.

Keunggulan strategis di Wuzz Chat:
- **Infrastruktur siap pakai:** Memanfaatkan **LiveKit Cloud (`wuzz-chat-live`)**, `LiveKitProvider` (`backend/internal/live/livekit_provider.go`), SDK `@livekit/react-native` + `livekit-client`, serta **Android Foreground Service `microphone`** yang sudah disetujui Google Play Console sejak rilis `81 (1.47.1)` — **0 dependensi native baru dan 0 deklarasi izin Play Console baru**.
- **Monetisasi & nilai tambah Paket Pro:**
  - Mendukung mode **Gratis** maupun **Berbayar Star** (tiket masuk, sejajar dengan Group Live Streaming).
  - Memberi benefit nyata bagi pengguna **Paket Pro** (`user_entitlements`, mis. durasi dasar 60 menit vs Free 30 menit).
  - Mendukung **Tambah Durasi dengan Star** (mis. +10 menit / 10 Star, 100% pendapatan platform) untuk menutup langsung biaya menit media LiveKit Cloud.

---

## 2. Keputusan Produk & Preferensi Final (Hasil Diskusi 27 Des 2026)

| Aspek | Keputusan V1 | Kesiapan Ekspansi (*Scalable / V2+*) |
|---|---|---|
| **Model Bicara (Dual-Mode)** | **Mode Rapat (default, gaya Zoom):** semua peserta masuk dalam kondisi *muted* dan bebas unmute sendiri. **Mode Podcast / Kunci Mic (sakelar Host):** hanya Host & pembicara yang diizinkan yang dapat bicara; peserta lain jadi pendengar dan dapat menekan **Angkat Tangan (*Raise Hand*)**. | Perpindahan mode memakai izin LiveKit `UpdateParticipantPermissions(canPublish)` secara live tanpa putus sambungan. |
| **Cakupan Ruangan** | Khusus **Grup Induk (`grp_`)**, maksimal **1 ruang suara aktif per grup**, tidak bisa berjalan bersamaan dengan *Group Live Video* di grup yang sama. | Kolom target memakai `room_id` / `group_id` yang tidak mengunci keras ke `grp_`; pembukaan ke **Sub-group / Forum (`sub_`)** di masa depan cukup lewat *policy gate* di service layer. |
| **Hak Memulai & Moderasi** | Hanya **Owner grup** dan **Admin yang diberi izin** (`start_voice_room` / sejajar `start_live` di `group_permissions`). Moderasi Host/Admin: *Mute peserta*, *Mute All*, *Izinkan/Cabut hak bicara*, *Kick*, *Toggle Mode Podcast*, *Tutup sesi*. | Mendukung pendelegasian Co-Host di masa depan lewat kolom peran peserta (`host`, `co_host`, `speaker`, `listener`). |
| **Monetisasi Tiket Masuk** | Sejajar Group Live Streaming: **Gratis** atau **Berbayar Star** (pembelian tiket atomik via `star_wallets` / `star_ledger` / `creator_earnings`, 100% bagian kreator dikreditkan ke `creator_id` pemilik grup). | Kompatibel penuh dengan aturan `STARS_WALLET.md` (anti-utang `star_debts == 0`, `Idempotency-Key`, pencabutan akses jika Play purchase *voided*). |
| **Durasi Dasar & Paket Pro** | Dibaca dari paket aktif di `user_entitlements` (`free` vs `pro`) saat sesi mulai; angka **100% dinamis dari Web Admin** (default awal: **Free = 30 menit**, **Pro = 60 menit**; batas peserta aktif default **20 peserta** untuk Free & Pro, dapat dibedakan lewat admin). | Kebijakan penentuan paket (apakah cukup pemilik grup Pro atau tertinggi antara pemilik & Host) dikapsulasi dalam satu fungsi resolver `ResolveVoiceQuota(ctx, creatorID, hostID)`. |
| **Tambah Durasi dengan Star** | **V1 khusus Host / Owner grup** yang memimpin sesi. Semua angka dinamis di Web Admin (default: **+10 menit = 10 Star**, *hard cap* total sesi mis. **180 menit**). Transaksi masuk **100% pendapatan platform** (tanpa `creator_earnings`, sama seperti `live_paused_slot`). | Tabel log perpanjangan menyimpan `payer_user_id` terpisah dari `host_user_id`/`creator_id` + sakelar admin `voice_extend_allow_participants` (default `false` di V1) agar kelak **semua peserta bisa patungan/traktir Star** untuk menambah durasi tanpa migrasi tabel. |
| **Siklus Hidup Sesi** | Ringkas di V1: **`active` → `ended`** (saat Host menutup, waktu `scheduled_end_at` habis, atau ruangan kosong melewati grace period mis. 90–120 detik). Tanpa Pause 7 hari & tanpa Gift di V1. | Status sudah memakai enum extensible (`active`, `paused`, `ended`) + `ended_at NULL` selama belum berakhir + kontrak ID sesi siap menyambung ke **Jeda (*Pause*)** dan **Gift** di V2 tanpa *breaking change*. |
| **Pengalaman UI & Background** | Layar ruang: **grid avatar gaya Zoom** dengan **cincin berdenyut (*speaking ring*)**, kontrol Mic / Speaker / Angkat Tangan / Mode Podcast / Tambah Waktu, serta banner gabung di atas chat grup. Saat di-minimize / *Back*, menjadi **floating mini-bar** di atas chat agar tetap bisa berkirim pesan (pakai chat grup biasa, tanpa live-chat ephemeral terpisah) dan tetap tersambung saat layar mati via FGS `microphone`. | Mini-bar global ditempatkan di root overlay app (sejajar `ActiveCallOverlay`), siap menampung tombol cepat tambahan di masa depan. |
| **Platform** | **Backend Go + Mobile Android + Web Admin (konfigurasi & monitoring)**. | Web klien ikut bicara (*join from browser*) opsional di fase terpisah karena `livekit-client` mendukung browser secara standar. |

---

## 3. Arsitektur & Mekanisme Teknis Tingkat Tinggi

### 3.1 Pilihan Struktur Domain Backend (Untuk Diputuskan Saat Fase Plan)
Saat masuk fase perencanaan aktif, terdapat dua opsi bersih yang sama-sama menjaga skalabilitas:
1. **Opsi 1 (Disarankan) — Modul Terpisah `backend/internal/voice/` Berbagi Media & Ledger:**
   - Memiliki tabel sendiri (`voice_rooms`, `voice_room_participants`, `voice_room_tickets`, `voice_room_extensions`, `voice_room_settings`) agar kode Live Video (`backend/internal/live/`) yang sudah stabil tidak tercampur regresi.
   - Menggunakan ulang `live.LiveMediaProvider` (`LiveKitProvider`), `entitlement`, dan `store/stars.go` (menambah konstanta `StarItemVoiceTicket = "voice_ticket"` dan `StarItemVoiceDurationExtend = "voice_duration_extend"`).
   - Webhook LiveKit di `/api/webhooks/livekit` merutekan berdasarkan prefix nama room LiveKit (mis. `live_<id>` ke `live.Service`, `voice_<id>` ke `voice.Service`).
2. **Opsi 2 — Unified Session di `backend/internal/live/` dengan `media_mode` (`video_live` | `voice_room`):**
   - Mengurangi duplikasi kode tiket/webhook, namun menuntut pengawalan ekstra ketat agar perubahan perilaku Voice Room (mode open-mic, extend durasi, tanpa pause) tidak mencederai invarian Live Video.

### 3.2 Parameter Konfigurasi Dinamis di Web Admin (`/admin/voice` atau Tab di `/admin/live`)
Seluruh sakelar *fail-closed* secara default dan dapat diubah tanpa restart VPS atau rilis APK:
- `voice_enabled` (bool, default `false`)
- `paid_voice_enabled` (bool, default `false`)
- `voice_extend_enabled` (bool, default `false`)
- `voice_extend_allow_participants` (bool, default `false` — disiapkan untuk fitur patungan Star V2+)
- `voice_free_base_duration_minutes` (int, default `30`, rentang `5..720`)
- `voice_pro_base_duration_minutes` (int, default `60`, rentang `5..720`)
- `voice_free_max_participants` (int, default `20`, rentang `2..200`)
- `voice_pro_max_participants` (int, default `20`, rentang `2..200`)
- `voice_extend_step_minutes` (int, default `10`, rentang `1..120`)
- `voice_extend_price_stars` (int, default `10`, rentang `1..10000`)
- `voice_max_total_duration_minutes` (int, default `180`, *hard cap* total durasi per sesi)
- `voice_empty_room_grace_seconds` (int, default `120` — auto-close jika ruangan kosong total)

### 3.3 Mekanisme Tambah Durasi Tanpa Putus Sambungan
1. Sesi menyimpan `started_at`, `base_duration_minutes`, `extended_minutes`, dan `scheduled_end_at`.
2. Saat waktu tersisa ≤ 5 menit, UI menampilkan pengingat lembut kepada Host/Owner dengan tombol **"+{step} Menit ({price} Star)"**.
3. `POST /api/voice-rooms/{id}/extend` wajib membawa header `Idempotency-Key` (`1..100` karakter):
   - Validasi dalam transaksi DB dengan lock baris sesi (`FOR UPDATE` di Postgres) & lock dompet Star:
     - Sesi masih `status == 'active' && ended_at IS NULL`.
     - Pemanggil diizinkan (V1: `host_user_id` atau `creator_id`; V2 bila `voice_extend_allow_participants=true`: anggota aktif dalam sesi).
     - `base_duration_minutes + extended_minutes + step <= voice_max_total_duration_minutes`.
     - `ensureNoDebtTx` (`star_debts == 0`) & saldo mencukupi (`UPDATE star_wallets ... WHERE balance - price >= 0`).
   - Mencatat baris append-only di `star_ledger` (`item_type = 'voice_duration_extend'`, **0 baris `creator_earnings`** karena 100% platform) dan baris audit di `voice_room_extensions (id, room_id, payer_user_id, added_minutes, stars_spent, idempotency_key, created_at)`.
   - Memperbarui `extended_minutes += step` dan `scheduled_end_at += step`.
4. Backend menyiarkan event WebSocket `voice_room_extended` ke seluruh anggota grup; timer mundur di semua peserta langsung bertambah real-time **tanpa memutus koneksi audio LiveKit**.
5. `VoiceLifecycleWorker` menutup sesi otomatis saat `NOW() >= scheduled_end_at` atau ruangan kosong melebihi grace period, langsung memanggil `LiveKitProvider.DeleteRoom()` agar **0% kebocoran kuota menit LiveKit**, lalu mengirim kartu rekap sistem ke linimasa grup.

### 3.4 Keamanan, Kinerja, & Mutual Exclusion
- **Fail-Closed Membership & Anti-Hijack:** Token LiveKit hanya diterbitkan untuk anggota grup aktif (dan sudah bertiket bila berbayar) dengan `canPublish` dikunci oleh server sesuai mode (`open_mic` vs `moderated_podcast`) dan status moderasi peserta (kicked/muted).
- **Audio-Only Enforcement:** Grant JWT LiveKit secara eksplisit membatasi sumber publikasi hanya mikrofon (`canPublishSources: ["microphone"]`) sehingga klien yang dimodifikasi tidak bisa mempublikasikan video/screen-share ke ruang suara dan membakar bandwidth.
- **Mutual Exclusion 3 Arah (Perangkat & Grup):**
  - Level perangkat (Mobile): `CallContext` (1-on-1) ↔ `LiveContext` (Group Live Video) ↔ `VoiceRoomContext` (Group Voice Room) saling mengunci; tidak boleh dua sesi media/mikrofon aktif bersamaan.
  - Level grup (Backend): menolak membuat Voice Room jika grup memiliki Live Video `live`/`paused` aktif (dan sebaliknya) serta memblokir *Hapus Grup / Transfer Kepemilikan* selama Voice Room aktif.
- **Rate Limiting & Webhook Anti-Replay:** Rate limit per-user pada endpoint start/join/extend/raise-hand; webhook LiveKit menggunakan verifikasi SHA-256 + `exp` + anti-replay dedup yang sama dengan `live`.
- **Keselarasan dengan `ADS_AND_REWARDS_PLAN.md`:** Seluruh monetisasi memakai mata uang **Star** (bukan Poin reward), sehingga tidak bertabrakan dengan rencana Poin/Iklan yang masih draf.

---

## 4. Batasan & Hal di Luar Cakupan V1 (*Out of Scope*)
- Tidak ada kamera/video maupun *screen sharing*.
- Tidak ada fitur jeda (*pause*) 7 hari atau slot pause (tapi skema siap menampungnya di V2).
- Tidak ada Gift animasi di dalam ruang suara (tapi kontrak sesi & Star siap menampungnya di V2).
- Tidak ada live-chat ephemeral terpisah (pengguna memakai chat grup biasa sambil me-minimize mini-bar).
- Belum dibuka di Sub-group / Forum (`sub_`) dan belum ada antarmuka ikut bicara dari Web browser.
- Belum mendukung peserta biasa ikut patungan Star tambah durasi di V1 (disiapkan di skema & config untuk V2).
