# Implementation Summary — Voice Room V2 & Paket PRO Self-Service

> **Tanggal Dibuat:** 28 Des 2026
> **Status:** 🟡 Menunggu Persetujuan Rencana (*Plan Approval Gate*)
> **Branch:** `dev`

## Ringkasan Eksekutif
Pekerjaan ini mentransformasi fitur Obrolan Suara WuzzChat agar hemat biaya dan ramah penggunaan jangka panjang ala WhatsApp, sekaligus membuka monetisasi mandiri **Paket PRO (Rp 30.000 / 300 Star per 30 hari)**:

1. **Infrastruktur Hybrid LiveKit:** Memisahkan `VOICE_LIVEKIT_*` (Self-Host LiveKit single-node di VPS Jakarta, cap `1 vCPU / 512 MiB`, tanpa Redis, anti-bentrok `coturn:3478`) dari `LIVEKIT_*` (Live Video tetap di LiveKit Cloud).
2. **Mekanisme Hemat 3 Pilar:**
   - **Standby / Lazy LiveKit:** Saat peserta `≤ 1` (0 atau 1 orang), **tidak ada koneksi LiveKit** (0 CPU media, 0 bandwidth, hemat baterai). LiveKit otomatis dibangunkan (`voice_media_wake`) begitu peserta ke-2 gabung, dan ditidurkan kembali (`voice_media_sleep`) setelah grace period saat turun ke `≤ 1`.
   - **Anti-Zombie:** Jika peserta `≥ 2` namun seluruhnya hening/mute selama ambang batas dinamis (bawaan 25 menit), klien menampilkan prompt 60 detik *"Masih di obrolan?"* lalu mengeluarkan peserta idle otomatis.
   - **Opus Speech + DTX:** Publish mikrofon memakai preset speech hemat (~24 kbps) + Discontinuous Transmission.
3. **Aturan Durasi, Kuota & Izin Baru:**
   - **Terikat murni ke akun pembuat (`host_user_id`)** (konsisten dengan Forum Pro).
   - **User Free:** Kuota akumulasi **60 menit/hari** (reset `00:00 WIB`), Meeting maks **8 peserta**, Podcast maks **15 peserta** (maks **3 pembicara**). Batas Free per grup bersifat dinamis ON/OFF di `/admin/voice` (bawaan awal **OFF / bebas gantian**).
   - **User PRO:** Durasi hingga **24 jam/sesi** (Meeting & Podcast PRO gratis boleh idle 0–1 orang hingga 24 jam; sesi **Berbayar Star** tetap auto-tutup jika 0 orang 20 menit), Meeting maks **25 peserta**, Podcast maks **50 peserta** (maks **8 pembicara**).
   - **Upgrade di Tengah Sesi:** Upgrade ke PRO sebelum menit ke-60 langsung memperpanjang sesi aktif menjadi **24 jam tanpa putus** (menggantikan perpanjangan eceran Star per sesi).
   - **Izin Membuat Obrolan Suara (Default ON untuk Meeting & Podcast):** Semua anggota grup secara bawaan boleh memulai **Meeting & Podcast gratis** (`member_permissions.start_voice_room = true`) agar fitur langsung ditemukan user; Owner/Admin bisa mematikannya di Pengaturan Grup. **Hanya Live Streaming** yang default OFF (khusus Owner/Admin), dan **Sesi Berbayar Star (`is_paid: true`)** tetap **khusus Owner/Admin**.
4. **Paket PRO Dual-Payment (30 Hari):**
   - Harga awal **300 Star / Rp 30.000 per 30 hari** (dinamis dari `/admin/plans`).
   - Pembayaran lewat **saldo Star langsung** atau **One-Time Product Google Play (`star_pro_30d`)** memakai jalur `PlayBillingService` eksisting + auto-revoke saat refund/voided.

## Peta Fase & Progress
| Fase | Fokus | Jumlah Task | Status |
| :--- | :--- | :---: | :---: |
| **Phase 1** | Hybrid LiveKit Backend, Voice V2 Rules, Standby/Anti-Zombie & VPS Ops Templates | 4 Task (T1–T4) | `[ ]` Pending Approval |
| **Phase 2** | Paket PRO Dual-Payment (Star + Play `star_pro_30d`), Mid-Session Upgrade & Admin API | 3 Task (T5–T7) | `[ ]` Pending Approval |
| **Phase 3** | Web Admin Console (`/admin/voice` V2 & `/admin/plans` PRO Commerce) | 2 Task (T8–T9) | `[ ]` Pending Approval |
| **Phase 4** | Mobile Standby/Opus DTX/Anti-Zombie, Member Meeting Permission & PRO Checkout UI | 4 Task (T10–T13) | `[ ]` Pending Approval |
| **Total** | | **13 Task Atomic** | **0 / 13 Selesai** |
