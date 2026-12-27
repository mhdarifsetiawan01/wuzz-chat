# Rencana Backlog: Obrolan Suara di Dalam Grup (*Group Voice Room*)

> **Status:** `SELESAI DIIMPLEMENTASIKAN & DIAUDIT (27 Des 2026 — tes otomatis 100% PASS, menunggu deploy VPS/Vercel & uji perangkat)` · Arsip: [`../archived/27-12-2026-group-voice-room/HANDOVER.md`](../archived/27-12-2026-group-voice-room/HANDOVER.md)  
> **Disepakati dalam diskusi:** 27 Desember 2026 (Produk + Desain UI/UX + Guardrail Izin Android + DEC-V13 Mode Terkunci)  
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
| **Model Bicara (Terpisah Sejak Awal)** | **Mode Meeting (gaya Zoom):** semua peserta masuk dalam kondisi *muted* dan bebas unmute sendiri (Host punya *Mute All* & *Mute/Kick*). **Mode Podcast:** hanya Host & pembicara yang diizinkan yang dapat bicara; peserta lain jadi pendengar dan dapat menekan **Angkat Tangan (*Raise Hand*)**. Mode dipilih dari Menu Kipas saat membuat sesi dan **terkunci permanen sampai sesi berakhir** (tanpa live switch). | Mencegah spam loop Twirp LiveKit, kebingungan peserta, & desinkronisasi kartu chat/tiket berbayar. |
| **Cakupan Ruangan** | Khusus **Grup Induk (`grp_`)**, maksimal **1 ruang suara aktif per grup**, tidak bisa berjalan bersamaan dengan *Group Live Video* di grup yang sama. | Kolom target memakai `room_id` / `group_id` yang tidak mengunci keras ke `grp_`; pembukaan ke **Sub-group / Forum (`sub_`)** di masa depan cukup lewat *policy gate* di service layer. |
| **Hak Memulai & Moderasi** | Hanya **Owner grup** dan **Admin yang diberi izin** (`start_voice_room` / sejajar `start_live` di `group_permissions`). Moderasi Host/Admin: *Mute peserta*, *Mute All*, *Izinkan/Cabut hak bicara*, *Kick*, *Toggle Mode Podcast*, *Tutup sesi*. | Mendukung pendelegasian Co-Host di masa depan lewat kolom peran peserta (`host`, `co_host`, `speaker`, `listener`). |
| **Monetisasi Tiket Masuk** | Sejajar Group Live Streaming: **Gratis** atau **Berbayar Star** (pembelian tiket atomik via `star_wallets` / `star_ledger` / `creator_earnings`, 100% bagian kreator dikreditkan ke `creator_id` pemilik grup). | Kompatibel penuh dengan aturan `STARS_WALLET.md` (anti-utang `star_debts == 0`, `Idempotency-Key`, pencabutan akses jika Play purchase *voided*). |
| **Durasi Dasar & Paket Pro** | Dibaca dari paket aktif di `user_entitlements` (`free` vs `pro`) saat sesi mulai; angka **100% dinamis dari Web Admin** (default awal: **Free = 30 menit**, **Pro = 60 menit**; batas peserta aktif default **20 peserta** untuk Free & Pro, dapat dibedakan lewat admin). | Kebijakan penentuan paket (apakah cukup pemilik grup Pro atau tertinggi antara pemilik & Host) dikapsulasi dalam satu fungsi resolver `ResolveVoiceQuota(ctx, creatorID, hostID)`. |
| **Tambah Durasi dengan Star** | **V1 khusus Host / Owner grup** yang memimpin sesi. Semua angka dinamis di Web Admin (default: **+10 menit = 10 Star**, *hard cap* total sesi mis. **180 menit**). Transaksi masuk **100% pendapatan platform** (tanpa `creator_earnings`, sama seperti `live_paused_slot`). | Tabel log perpanjangan menyimpan `payer_user_id` terpisah dari `host_user_id`/`creator_id` + sakelar admin `voice_extend_allow_participants` (default `false` di V1) agar kelak **semua peserta bisa patungan/traktir Star** untuk menambah durasi tanpa migrasi tabel. |
| **Siklus Hidup Sesi** | Ringkas di V1: **`active` → `ended`** (saat Host menutup, waktu `scheduled_end_at` habis, atau ruangan kosong melewati grace period mis. 90–120 detik). Tanpa Pause 7 hari & tanpa Gift di V1. | Status sudah memakai enum extensible (`active`, `paused`, `ended`) + `ended_at NULL` selama belum berakhir + kontrak ID sesi siap menyambung ke **Jeda (*Pause*)** dan **Gift** di V2 tanpa *breaking change*. |
| **Pengalaman UI & Background** | **Layar utama Dark Studio (`#0B1120` / `#151F32`)** adaptif: Mode Meeting memakai **grid kartu gaya Zoom**; Mode Podcast otomatis memisah **2 zona (Pembicara di atas, Pendengar 4 kolom di bawah)** dengan *speaking ring* & antrean *Raise Hand*. Header grup memakai **1 tombol sesi ➔ Menu Kipas (*Radial Fan*) 3 ikon (`Live`, `Meeting`, `Podcast`)**. Di chat grup tampil **Sticky Top Banner + Kartu Undangan Interaktif** (berubah jadi arsip *"Sesi Berakhir"* saat selesai). Saat di-minimize, tampil **Global Top Push-Down Mini-Bar** di seluruh layar aplikasi untuk **Host & Peserta** + badge `AUDIO` di Home, dengan audio background via FGS `microphone`. | Mini-bar global ditempatkan di root layout app (`App.tsx`), role-aware (Host punya konfirmasi tutup/keluar, Pendengar Podcast tidak tampil tombol mic aktif), siap menampung kontrol cepat V2. |
| **Platform** | **Backend Go (`internal/voice/`) + Mobile Android + Web Admin (`/admin/voice` — menu sidebar terpisah di bawah Live Streaming)**. | Web klien ikut bicara (*join from browser*) opsional di fase terpisah karena `livekit-client` mendukung browser secara standar. |

---

## 2.5 Desain UI/UX Final (Disetujui 27 Desember 2026)

1. **Header Chat Grup — Menu Kipas (*Radial Fan*) 3 Ikon:**
   - Menggantikan ikon Live tunggal di header grup induk (`grp_`) dengan **1 tombol sesi** (*broadcast*) agar judul grup tetap lega di HP kecil.
   - Saat ditekan, tombol berubah halus menjadi `×` dan memunculkan **3 tombol melingkar berpola kipas** (*spring animation*, `useNativeDriver: true`, backdrop scrim):
     - **Live** (merah `#EF4444`) ➔ membuka `CreateLiveModal`.
     - **Meeting** (biru `#30AFFF`) ➔ membuka `CreateVoiceRoomModal` dengan **Mode Rapat** terpilih otomatis.
     - **Podcast** (ungu `#7C3AED`) ➔ membuka `CreateVoiceRoomModal` dengan **Mode Podcast** terpilih otomatis.
   - Daftar ikon tersaring otomatis berdasarkan izin peran (`start_live` / `start_voice_room`) dan sakelar fitur Admin; tombol kipas bersembunyi saat sesi Live/Voice aktif di grup.
2. **Form Mulai Sesi (`CreateVoiceRoomModal` — Flush Bottom Sheet):**
   - Mematuhi standar *flush-bottom* (`statusBarTranslucent`, safe-area bottom clearance, KAV `behavior="height"` di Android).
   - Mode (`Meeting` / `Podcast`) sudah terpilih otomatis dari Menu Kipas (masih bisa diubah sebelum mulai), input judul, toggle `Gratis` vs `Berbayar Star`, serta kotak ringkasan kuota otomatis dari Paket (`Free`/`Pro`) & pengaturan Web Admin.
3. **Penemuan Sesi di Chat Grup (Dual Visibility — POV Member & POV Host):**
   - **Sticky Top Banner:** Menempel di bawah header chat grup (tetap terlihat walau chat di-scroll) dengan badge `MEETING`/`PODCAST`, judul, jumlah peserta & sisa waktu, serta tombol `Gabung` (atau `Tiket X Star`).
   - **Kartu Undangan di Timeline Chat (*In-Chat Voice Card*):** Dikirim otomatis oleh server saat sesi dimulai (sekaligus memicu *push notification*, *unread badge*, dan preview di Daftar Chat Home). Klik kartu langsung bergabung / membuka sheet tiket. Saat user sudah terhubung, tombol kartu berubah menjadi *"Kembali ke Ruang Suara"*. Saat sesi berakhir, **kartu yang sama otomatis berubah menjadi ringkasan arsip** (*"Sesi Berakhir · Durasi · Jumlah Peserta"*) tanpa tombol mati.
4. **Layar Utama Ruang Suara (`VoiceRoomScreen` — Dark Studio `#0B1120`):**
   - **Mode Meeting (POV Member & Host):** Grid kartu gelap (`#151F32`) 2 kolom gaya Zoom dengan *speaking ring* (`#10B981`/`#30AFFF`) dan indikator mic per peserta.
   - **Mode Podcast (2 Zona Adaptif):** Zona atas **Pembicara** (kartu panggung dengan *speaking ring*) + strip notifikasi **Antrean Angkat Tangan** (khusus Host dengan tombol `Kelola`) + zona bawah **Pendengar** (grid avatar 4 kolom ringkas dengan lencana tangan kuning bagi yang mengangkat tangan).
   - **Timer & Perpanjangan Star:** Strip amber muncul untuk Host saat sisa waktu ≤ 5 menit berisi countdown + tombol `+{step} mnt ({price} Star)` yang memperpanjang waktu live tanpa memutus audio.
   - **Dock Kontrol Bawah (Role-Aware):**
     - **Host:** `Speaker`, `Mic` (besar), `Mute All`, `Antrean` (dengan badge angka), `Tutup` (merah) + sakelar live `Meeting ⇄ Podcast` di bagian atas.
     - **Member (Meeting):** `Speaker`, `Unmute/Mic` (besar), `Chat Grup` (minimize langsung ke chat), `Keluar` (merah).
     - **Member (Podcast Listener):** Tombol tengah otomatis berubah menjadi `Angkat Tangan` sampai Host memberi izin bicara.
5. **Global Top Push-Down Mini-Bar (Lintas Seluruh Layar — Host & Peserta):**
   - Ditempatkan di root layout aplikasi tepat di bawah status bar secara *push-down* (mendorong header layar di bawahnya agar **0% menutupi** tombol `← Back`, judul, atau kolom ketik chat di Home, DM, maupun grup lain).
   - Mengetuk badan bar membuka kembali layar penuh Ruang Suara; tombol cepat menyesuaikan peran (**Host/Speaker/Meeting:** Mic + Keluar/Tutup dengan dialog konfirmasi khusus Host agar tidak tak sengaja membubarkan ruangan; **Pendengar Podcast:** Angkat Tangan / Kembali + Keluar).
   - Baris grup di Daftar Chat (Home) menampilkan badge `AUDIO` + ring warna pada avatar grup selama sesi berlangsung.
6. **Dashboard Web Admin (`/admin/voice`):**
   - Menu sidebar terpisah **"Obrolan Suara"** tepat di bawah menu Live Streaming untuk seluruh sakelar *fail-closed*, kuota durasi Free vs Pro, kapasitas peserta, tarif +durasi Star, serta monitoring & *force-end* sesi aktif.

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

### 3.2 Parameter Konfigurasi Dinamis di Web Admin (`/admin/voice` — Menu Sidebar Terpisah)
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

### 3.5 Guardrail Izin Runtime Android & Anti-Force-Close (WAJIB)
Untuk mencegah *force close* / `SecurityException` pada Android 11–16+ (khususnya penegakan ketat Android 14+ API 34+ pada `FOREGROUND_SERVICE_TYPE_MICROPHONE`), alur izin wajib dipisahkan dalam modul khusus `mobile/src/services/voiceMediaPermissions.ts` (mengikuti pola teruji `liveMediaPermissions.ts`):
- **0 Izin Kamera:** Ruang Suara **tidak pernah** meminta izin kamera (`Camera`); hanya membutuhkan izin mikrofon (`RECORD_AUDIO` via `expo-audio`).
- **Preflight Wajib Host Sebelum Membuat Sesi:** Saat Host menekan *"Mulai Meeting/Podcast"*, jalankan `requireVoiceMicPermission()` **sebelum** memanggil `POST /api/voice-rooms`, menyambung LiveKit, atau menyalakan Foreground Service. Jika ditolak sementara ➔ tampilkan alert informatif; jika ditolak permanen (`!canAskAgain`) ➔ tampilkan dialog dengan tombol **"Buka Pengaturan"** (`Linking.openSettings()`). Sesi di server **tidak dibuat** bila izin gagal (mencegah sesi hantu & crash).
- **Graceful Listen-Only untuk Peserta (*Zero Force-Close*):** Peserta yang bergabung ke Mode Podcast (atau Mode Meeting dalam kondisi awal *muted*) **tetap boleh masuk dan mendengarkan** meskipun izin mikrofon belum diberikan.
  - Aplikasi **DILARANG** memanggil `startForeground(..., FOREGROUND_SERVICE_TYPE_MICROPHONE)` atau `localParticipant.setMicrophoneEnabled(true)` sebelum `RECORD_AUDIO` benar-benar berstatus `granted` (mencegah crash `SecurityException` di Android 14+).
  - Saat peserta menekan tombol **`Unmute`** atau menerima izin bicara setelah *Raise Hand* disetujui, jalankan `requireVoiceMicPermission()` terlebih dahulu: jika ditolak, tampilkan dialog ramah / pintasan ke Pengaturan sambil **mempertahankan koneksi mendengarkan tetap hidup tanpa crash**.
- **FGS & Notifikasi Non-Fatal:** Pemanggilan FGS `microphone` dibungkus `try/catch` native + JS guard (sejajar `callForegroundService`) dan hanya dinyalakan setelah izin mikrofon terverifikasi. Izin `POST_NOTIFICATIONS` (Android 13+) bersifat opsional/non-blocking agar penolakan notifikasi tidak pernah menggagalkan sambungan audio.
- **Proteksi Pencabutan Izin di Tengah Sesi (*Mid-Session Revocation*):** Saat aplikasi kembali ke foreground (`AppState === 'active'`) atau sebelum re-publish mikrofon, verifikasi ulang `verifyVoiceMicPermission()`; jika user mencabut izin dari Pengaturan sistem, paksa state ke *muted*, hentikan FGS mikrofon dengan aman, dan tampilkan pesan lembut agar izin diaktifkan kembali.

---

## 4. Batasan & Hal di Luar Cakupan V1 (*Out of Scope*)
- Tidak ada kamera/video maupun *screen sharing*.
- Tidak ada fitur jeda (*pause*) 7 hari atau slot pause (tapi skema siap menampungnya di V2).
- Tidak ada Gift animasi di dalam ruang suara (tapi kontrak sesi & Star siap menampungnya di V2).
- Tidak ada live-chat ephemeral terpisah (pengguna memakai chat grup biasa sambil me-minimize mini-bar).
- Belum dibuka di Sub-group / Forum (`sub_`) dan belum ada antarmuka ikut bicara dari Web browser.
- Belum mendukung peserta biasa ikut patungan Star tambah durasi di V1 (disiapkan di skema & config untuk V2).
