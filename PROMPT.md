# PROMPT.md — Master Context Primer & Domain Router

> 💡 **Panduan untuk AI Agent**: Dokumen ini adalah gerbang utama (*Master Router*) sesi kerja Wuzz Chat. AI **WAJIB** membaca dokumen ini terlebih dahulu, lalu langsung membuka **Domain Context Primer** di `docs/context/` yang sesuai dengan tugas yang diperintahkan pengguna sebelum mengeksekusi kode.

---

## 🎯 1. Identitas Proyek & Tech Stack Ringkas
- **Nama Proyek**: Wuzz Chat (Aplikasi chatting real-time kelas industri sekelas WhatsApp & Telegram).
- **Arsitektur**: Monorepo Headless Messaging & Memory Engine:
  - **Backend**: Golang 1.26+ (Modular Monolith DDD: `authz`, `messaging`, `group`, `memory`, `ws`, `push`).
  - **Web Frontend**: Next.js 16 (App Router) + React 19 + TypeScript + Vanilla CSS Design System.
  - **Mobile App**: React Native Expo (`mobile/`) + TypeScript + Android & iOS.
  - **Database & Cache**: PostgreSQL Supabase (Pooler) / SQLite WAL + Upstash Redis Pub/Sub.
- **Branch Kerja Utama**: `dev` *(DILARANG KERAS bekerja atau commit langsung di `main`)*.

---

## 🗺️ 2. Master Domain Router (Peta Acuan Konteks AI)

Sebelum mengeksekusi tugas, AI **HANYA PERLU MEMBACA** dokumen primer yang relevan di bawah ini. Untuk tugas yang menyentuh produksi, rilis, env, Play Console, atau tenggat, **baca juga [`docs/OPERATIONS.md`](docs/OPERATIONS.md)**; sisa pekerjaan ada di [`docs/plans/backlog/README.md`](docs/plans/backlog/README.md). Sumber kebenaran lintas sesi adalah dokumen di repo, bukan memori pribadi sesi AI:

| Kategori Tugas / Topik Fitur | Spesifikasi Domain (DDD) | Konteks Platform | Log Progres |
|---|---|---|---|
| **Autentikasi, JWT, Sesi & Perangkat** | 🔐 **[`docs/domains/AUTH_SESSION.md`](docs/domains/AUTH_SESSION.md)** | [`docs/context/BACKEND.md`](docs/context/BACKEND.md) | [`docs/progress/BACKEND.md`](docs/progress/BACKEND.md) |
| **Profil User, Avatar Studio & Verified** | 👤 **[`docs/domains/PROFILE_IDENTITY.md`](docs/domains/PROFILE_IDENTITY.md)** | [`docs/context/FRONTEND.md`](docs/context/FRONTEND.md) | [`docs/progress/FRONTEND.md`](docs/progress/FRONTEND.md) |
| **Direct Message, E2EE, Receipts, Edit/Del** | 💬 **[`docs/domains/MESSAGING_CHAT.md`](docs/domains/MESSAGING_CHAT.md)** | [`docs/context/BACKEND.md`](docs/context/BACKEND.md) | [`docs/progress/BACKEND.md`](docs/progress/BACKEND.md) |
| **Grup grp_, Forum Topik sub_, RBAC, TTL** | 👥 **[`docs/domains/GROUP_FORUM.md`](docs/domains/GROUP_FORUM.md)** | [`docs/context/BACKEND.md`](docs/context/BACKEND.md) | [`docs/progress/BACKEND.md`](docs/progress/BACKEND.md) |
| **Media Store-and-Forward, Voice Notes** | 📦 **[`docs/domains/MEDIA_LIFECYCLE.md`](docs/domains/MEDIA_LIFECYCLE.md)** | [`docs/context/BACKEND.md`](docs/context/BACKEND.md) | [`docs/progress/FRONTEND.md`](docs/progress/FRONTEND.md) |
| **WebRTC Voice Calling & P2P Audio** | 📞 **[`docs/domains/WEBRTC_CALLING.md`](docs/domains/WEBRTC_CALLING.md)** | [`docs/context/MOBILE.md`](docs/context/MOBILE.md) | [`docs/progress/MOBILE.md`](docs/progress/MOBILE.md) |
| **Group Memory AI, Worker, LLM M1-M7** | 🤖 **[`docs/domains/AI_MEMORY.md`](docs/domains/AI_MEMORY.md)** | [`docs/context/AI_MEMORY.md`](docs/context/AI_MEMORY.md) | [`docs/progress/AI_MEMORY.md`](docs/progress/AI_MEMORY.md) |
| **Multi-Tenancy Engine & Isolasi Data** | 🏢 **[`docs/domains/MULTI_TENANT.md`](docs/domains/MULTI_TENANT.md)** | [`docs/context/MULTI_TENANT.md`](docs/context/MULTI_TENANT.md) | [`docs/progress/MULTI_TENANT.md`](docs/progress/MULTI_TENANT.md) |
| **Game Harian Wuzz Grid, Streak & Papan Skor** | 🎮 **[`docs/domains/GAME_WUZZ_GRID.md`](docs/domains/GAME_WUZZ_GRID.md)** | [`docs/context/MOBILE.md`](docs/context/MOBILE.md) | [`docs/plans/backlog/README.md`](docs/plans/backlog/README.md) |
| **Linimasa/Feed Komunitas** | 📰 **[`docs/domains/COMMUNITY_FEED.md`](docs/domains/COMMUNITY_FEED.md)** | [`docs/context/FRONTEND.md`](docs/context/FRONTEND.md) | [`docs/plans/backlog/FEED_UPLOAD_HARDENING.md`](docs/plans/backlog/FEED_UPLOAD_HARDENING.md) |
| **Star, Dompet & Grup Privat Berbayar (V2)** | 💫 **[`docs/domains/STARS_WALLET.md`](docs/domains/STARS_WALLET.md)** | [`docs/context/BACKEND.md`](docs/context/BACKEND.md) | [`docs/progress/BACKEND.md`](docs/progress/BACKEND.md) |
| **Exclusive Group Live Streaming (V1)** | 🎥 **[`docs/domains/GROUP_LIVE_STREAMING.md`](docs/domains/GROUP_LIVE_STREAMING.md)** | [`docs/context/BACKEND.md`](docs/context/BACKEND.md) | [`docs/PROGRESS.md`](docs/PROGRESS.md) |
| **Koneksi/Pertemanan & Profil Privat** | 🤝 **[`docs/domains/USER_CONNECTIONS.md`](docs/domains/USER_CONNECTIONS.md)** | [`docs/context/BACKEND.md`](docs/context/BACKEND.md) | [`docs/progress/BACKEND.md`](docs/progress/BACKEND.md) |
| **Operasional: sakelar env, rilis, Play Console, AdMob, tenggat, jebakan** | ⚙️ **[`docs/OPERATIONS.md`](docs/OPERATIONS.md)** | [`docs/PROJECT_STATE.md`](docs/PROJECT_STATE.md) | [`docs/plans/backlog/README.md`](docs/plans/backlog/README.md) |
| **Push Notification & Kluster Sync** | 🔔 **[`docs/domains/NOTIFICATION_SYNC.md`](docs/domains/NOTIFICATION_SYNC.md)** | [`docs/context/BACKEND.md`](docs/context/BACKEND.md) | [`docs/progress/MOBILE.md`](docs/progress/MOBILE.md) |
| **Update Aplikasi Mobile, APK & Rilis Play Store** | 🚀 **[`docs/PLAY_STORE_MIGRATION.md`](docs/PLAY_STORE_MIGRATION.md)** | [`docs/context/MOBILE.md`](docs/context/MOBILE.md) | [`docs/progress/MOBILE.md`](docs/progress/MOBILE.md) |
| **Arsitektur Global & Skema DB** | 🏛️ **[`docs/context/ARCHITECTURE.md`](docs/context/ARCHITECTURE.md)** | — | [`docs/PROGRESS.md`](docs/PROGRESS.md) |

---

## 🛡️ 3. Aturan Wajib untuk AI (Mandatory Constraints)

1. **Siklus Hidup Server**: Jika menjalankan server untuk pengujian sementara (Go/Next.js), AI **WAJIB mematikan port tersebut (`fuser -k <port>/tcp`)** sebelum mengakhiri respons.
2. **Proteksi Branch `main` & Larangan Auto-Push**:
   - Seluruh pekerjaan wajib di branch `dev` atau feature branch. Dilarang menyentuh `main`.
   - AI **DILARANG KERAS melakukan `git push`** ke remote manapun tanpa instruksi/persetujuan tertulis eksplisit terpisah dari pengguna.
3. **Konfirmasi Sebelum Commit**:
   - Dilarang `git commit` sebelum pengguna menyatakan **"selesai"**.
   - Setelah commit dev berhasil, tawarkan pilihan promosi: (A) merge ke `main` & push, (B) merge ke `main` lokal saja, atau (C) tetap di `dev`.
4. **Wajib Automated Testing Pasca-Tugas (No Live Browser Required)**:
   - Setiap tugas selesai, wajib jalankan automated test sebelum laporan:
     - Frontend: `npm run build` di `frontend/` (0 errors TypeScript & Turbopack).
     - Backend: `go test -v ./...` di `backend/` (100% PASS).
     - Mobile: `npx tsc --noEmit` di `mobile/` (jika mengubah kode mobile).
5. **Peringatan Deployment Backend**: Setiap perubahan kode di `backend/`, wajib sertakan instruksi deployment ke VPS: `ssh deploy@<VPS_IP> ./deploy-chat.sh`. AI **DILARANG KERAS** mengeksekusi deploy secara mandiri tanpa konfirmasi/izin eksplisit dari pengguna.
6. **Build APK uji tanpa bump dan rilis**:
   - Jika pengguna secara eksplisit meminta build APK uji tanpa bump, baca `docs/local/APK_BUILD_NO_BUMP.md`. Dari root repo, jalankan `./docs/local/build-apk-qa.py build` untuk build saja, atau `./docs/local/build-apk-qa.py build --install --smoke` jika pengguna juga meminta pemasangan dan uji buka aplikasi. Lanjutkan uji fitur sesuai skenario pengguna.
   - Helper dan panduannya lokal. Di laptop pengembangan, password signing sudah terdaftar di GNOME Keyring akun pengguna. Gunakan sesi desktop yang memiliki akses ke keyring. Jika helper atau keyring tidak tersedia, ikuti prosedur di [runbook](docs/OPERATIONS.md). Masukkan kredensial hanya melalui terminal lokal bila perlu mendaftar ulang.
   - Build rilis dengan bump, build AAB, perubahan signing, dan deploy tetap ditangani pengguna sesuai pembagian tugas di [runbook](docs/OPERATIONS.md). Pengujian perangkat mengikuti cakupan permintaan pengguna. `npm run build` frontend untuk validasi lokal tetap diperbolehkan.
7. **Ketahanan Jaringan Lambat & Flaky Server**: Selalu asumsikan latensi 200–800ms+, soket putus, atau timeout. Terapkan `AbortController`, Optimistic UI, dan Write-Through local storage.
8. **Kepatuhan Design System**: Frontend web wajib mematuhi token CSS di `frontend/app/globals.css` dan panduan `frontend/DESIGN.md` (anti raw hex, anti magic z-index `99999`, unified modal primitives). Aplikasi mobile wajib mematuhi `mobile/DESIGN.md` termasuk **Pola Desain Kanonik Telegram Modern (Bagian 9)** untuk setiap layar baru/redesign (`ProfileHeroBackdrop`, `GroupedSection`/`GroupedRow`, 0 emoji mentah di ikon UI, editor layar penuh bertingkat, 100% token tema terang/gelap).
9. **Selaras dengan Rencana Monetisasi (keputusan 23 Oktober 2026)**: Sebelum mengerjakan fitur baru, periksa terhadap [`docs/plans/backlog/ADS_AND_REWARDS_PLAN.md`](docs/plans/backlog/ADS_AND_REWARDS_PLAN.md) (iklan AdMob, hadiah/poin, sponsor mitra, batas Free/Pro). Rencana itu **belum boleh dieksekusi** tanpa perintah eksplisit. Bila sebuah fitur bertabrakan dengannya, hentikan dan putuskan bersama pengguna: perbarui rencana atau sesuaikan fitur (lihat bagian 13 dokumen itu).
10. **Sinkron Dokumen = Bagian dari "Selesai" (keputusan 28 Oktober 2026)**: Dokumen di repo adalah satu-satunya sumber kebenaran lintas sesi dan lintas AI (memori pribadi sesi tidak dianggap sumber). **Sebuah tugas belum selesai sebelum dokumennya sinkron dengan keadaan proyek.** Sebelum melapor atau meminta pengguna menyatakan "selesai", AI wajib memperbarui dokumen yang terdampak, dan perubahan dokumen ikut dalam commit yang sama dengan kodenya:
   - **Spesifikasi domain** (`docs/domains/<DOMAIN>.md`): aturan bisnis/invarian, kontrak, perilaku, jebakan. Ini tempat utama; ubah di sini dulu.
   - **Konteks platform** (`docs/context/<BACKEND|FRONTEND|MOBILE>.md`) bila peta kode atau konvensi berubah.
   - **Log progres** (`docs/progress/<DOMAIN>.md`, dan `docs/PROGRESS.md` untuk ringkasan lintas domain): apa yang dikerjakan, berkas terdampak, bukti tes, serta yang **belum teruji**. Tandai fakta sebagai *terbukti* (dilihat/diuji di produksi atau perangkat), *tes saja* (hanya tes otomatis), atau *belum*. Jangan menulis "selesai" untuk yang belum diverifikasi.
   - **API dan skema**: `docs/BACKEND_API.md` dan **kedua** salinan OpenAPI (`docs/openapi.yaml`, `backend/internal/api/openapi.yaml`; harus identik, dijaga `TestOpenAPISpecCopiesInSync`) bila endpoint/payload berubah; `docs/ARCHITECTURE.md` bila tabel/indeks berubah.
   - **Status produk**: baris kapabilitas di `docs/PROJECT_STATE.md` (bagian 2) dan `docs/ROADMAP.md` bila fitur baru, berubah, atau selesai.
   - **Operasional**: `docs/OPERATIONS.md` bila ada env/sakelar baru, perubahan alur rilis/Play, tenggat, atau jebakan yang baru ditemukan.
   - **Backlog**: `docs/plans/backlog/README.md` dan header status berkas rencana terkait; bila rencana tuntas, pindahkan ke `docs/plans/archived/<tanggal>-<nama>/` dan perbaiki tautan silangnya.
   - Dokumen yang tidak terdampak tidak perlu disentuh, tetapi laporan akhir wajib menyebut **dokumen apa saja yang diperbarui** (atau alasan tidak ada yang perlu). Jangan menaruh rahasia (kata sandi, token, IP VPS) di dokumen yang di-commit.
11. **Handover Akhir Sesi (keputusan 16 Desember 2026)**: Setiap kali pengguna menyatakan ingin **mengakhiri sesi** (mis. *"akhiri sesi"*, *"sesi selesai"*, *"lanjut besok"*), AI **WAJIB** memperbarui bagian **`5. Status Terakhir & Rencana Kerja Sesi Berikutnya`** di bawah ini (dan `docs/PROGRESS.md` bila ada hal penting yang belum tercatat) berisi: status branch/rilis terkini, hal yang masih menunggu (*pending*), serta daftar rencana kerja sesi berikutnya yang disampaikan pengguna — agar besok bisa langsung dimulai dari sesi baru yang bersih tanpa kehilangan konteks.

---

## 🚀 4. Cara Menjalankan Aplikasi Secara Lokal

1. **Backend Go** (Port `8080`):
   ```bash
   cd backend && go run main.go
   ```
2. **Frontend Next.js** (Port `3047`):
   ```bash
   cd frontend && npm run dev
   ```
3. **Mobile React Native** (Metro Bundler):
   ```bash
   cd mobile && npx expo start
   ```

---

## 📌 5. Status Terakhir & Rencana Kerja Sesi Berikutnya (Session Handover)

- **Terakhir diperbarui:** 27 Desember 2026
- **Posisi Git & Produksi:**
  - **Obrolan Suara di Dalam Grup (*Group Voice Room* V1) & Rilis Play Production `1.55.0 (90)` (27 Des 2026 — **LIVE di VPS `d1333e5`, Vercel & Google Play Production**):** backend terpisah `internal/voice/` + 5 tabel aditif `voice_*` + LiveKit audio-only (`canPublishSources: ["microphone"]` JWT & `"MICROPHONE"` Twirp) + hotfix webhook `participant_joined`/`MarkParticipantConnected` anti *auto-close* 120 dtk + kuota Free/Pro (`user_entitlements`) + Star tiket & tambah durasi live 100% platform + mutual exclusion 2 arah (`live_sessions` ↔ `voice_rooms`) + In-Chat Voice Card auto-arsip; Web Admin `/admin/voice` live di Vercel; Mobile Android Menu Kipas 3 ikon (`Live`/`Meeting`/`Podcast`, ikon `broadcast`/`headphones`, mode terkunci sejak mulai — DEC-V13), Sticky Banner + In-Chat Card, layar Dark Studio `VoiceRoomScreen` (dock vertikal anti potong `Mikrofon`, ikon `mute`/`mic`, `<Avatar />` foto profil asli peserta), Global Top Push-Down Mini-Bar (Host & Peserta), badge `AUDIO` di Home, serta guardrail izin mikrofon Android 11–16+ (`voiceMediaPermissions.ts`). Verifikasi: `go vet && go test -count=1 ./...` PASS, `frontend next build` (32/32) + `admin-voice.cjs` PASS, `mobile tsc` + `76/76` unit test PASS, `security-scan.sh` `PASS=10 WARN=1 FAIL=0`, teruji di `RMX3506`. AAB **`1.55.0 (90)`** **LIVE di Google Play Production** (beserta poster Play Store baru `04-obrolan-suara.png` / `04-group-voice.png`), dan env VPS dikunci ke `MIN_MOBILE_BUILD=90`, `LATEST_MOBILE_BUILD=90`, `LATEST_MOBILE_VERSION=1.55.0` (terverifikasi probe `89` → `426`, `90` → `200`). Arsip di [27-12-2026-group-voice-room](docs/plans/archived/27-12-2026-group-voice-room/HANDOVER.md).
  - **Polish UI/UX Gelembung Chat di Android (27 Des 2026, **terbukti di HP fisik `RMX3506`**):** perbaikan animasi keluar gelembung chat khusus Mobile Android (`useNativeDriver: true`, *slide-up + subtle scale + fade*, terpisah dari *swipe-to-reply*), kunci lokal stabil `client_key` anti-kedip saat ACK/reconnect (`optimisticMerge`, `messageStatus`, `MessageContext.reconcileHistory`), `MessageStatusIcon` (micro-pop 160ms), *press feedback* tombol kirim `ChatInputBar`, tracker pesan baru FIFO di `ChatScreen`, serta singleton `useReduceMotion` (0 dep native baru, 0 perubahan backend/web, `74/74` unit test lulus, 0 error `logcat`). Arsip di [27-12-2026-chat-bubble-animation](docs/plans/archived/27-12-2026-chat-bubble-animation/HANDOVER.md).
  - **Ganti & Hapus Foto Grup di Android (`2994ec0`, **terbukti live di VPS & HP fisik `RMX3506`**):** gerbang unggah `purpose=avatar` (maks 5 MB, gambar statis allowlist + `avatarImageMIMEs` + magic bytes), `UploadTicketStore.GetTicketOwner` + `R2GroupAvatarVerifier` (tolak URL non-R2, query/fragment/double-slash bypass, cross-user/tenant, dan payload samaran), `PATCH /api/groups/{id}` (`remove_avatar: true` + mode avatar-only 100% *backward-compatible* dengan APK `88`/`89`), penegakan `edit_info` RBAC & `grp_`-only, pelepasan `MediaReleaser`, `MaxBytesReader` 256 KB + rate limit, WS `group_info_updated` (in-memory patch tanpa HTTP storm), serta UI mobile (`GroupAvatarPickerSheet` flush-bottom + `inlineOverlay`, *deferred upload* di `NewGroupScreen` & `EditGroupInfoModal`, Hero Avatar + `MediaViewerModal` di `GroupInfoScreen`, anti *ghost-avatar* di `ChatScreen`). **Terbukti di HP fisik `RMX3506`** (`1.54.0 (89)`, 2 profil Android: buat grup berfoto, ganti/lihat/hapus foto, anti *ghost-avatar*, Member Biasa hanya bisa lihat foto fullscreen, Admin `edit_info=true` dapat ubah/hapus foto & pesan sistem ID/EN sinkron, sakelar UI **Izinkan Admin Ubah Info & Foto Grup (`edit_info`)** di `GroupSettingsScreen.tsx` dimatikan → Admin `@mastwofficial` otomatis kehilangan tombol Edit & badge kamera, 0 error `logcat`). Arsip di [27-12-2026-group-avatar-android](docs/plans/archived/27-12-2026-group-avatar-android/HANDOVER.md).
  - **Sistem Verifikasi Akun (`is_verified`) — Dual-Track Scalable (26–27 Des 2026, di `main` `c66aa02`, **terbukti live di VPS `a8d46c0`, Vercel `6c60453`, Play Console & HP fisik `RMX3506`**):** 5 tabel aditif + partial indexes, Star Escrow (`item_type = 'verified_badge'`), SKU Play khusus **`star_verified_30d`** (**Active** di Play Console di 4 negara: IDR 50.000 / MYR 11.99 / SGD 3.98 / THB 99.00, harga final 500 Star / 30 hari), anti-fraud `VoidPlayPurchaseDetailed` Lapis 1 & 4, Profile Lock Opsi A, `VerificationWorker` (kedaluwarsa + pengingat H-3), Dashboard Admin `/admin/verifications` (4 tab modular + delegasi peninjau DB-backed + bypass manual step-up bcrypt & rate limit 10/15m + debounce 350ms), serta UI mobile Telegram Modern (`VerificationScreen`, `VerificationApplyModal`, pintu masuk dinamis Pilihan 2, dialog *Profile Lock*). **Terbukti live di VPS & `RMX3506`** (`lookup` & `manual` grant `@mywuzzpay`, `revoke` `@mollana`, `apply` escrow, delegasi `@mhdarifsetiawan` & tolak *self-review* `403`, approve `wuzz_admin` + push FCM sukses, perpanjangan instan `30 → 60 hari`, Profile Lock + *re-review* approve tanpa kehilangan sisa hari, 0 crash `logcat`). Arsip di [26-12-2026-account-verification](docs/plans/archived/26-12-2026-account-verification/HANDOVER.md). AAB **`1.54.0 (89)`** sudah dibangun & dikirim ke Play Console (menunggu persetujuan review).
  - **Backend dan dashboard produksi sebelumnya (`49fa754`):** perbaikan grup yatim, audit read-only `/admin/orphan-groups` 1 query CTE `601ms–982ms`, transfer kepemilikan atomik, soft-delete 7 hari + `GroupPurgeWorker`, dan `group_ownership_audit`; arsip di [26-12-2026-group-ownership-and-orphan-audit](docs/plans/archived/26-12-2026-group-ownership-and-orphan-audit/HANDOVER.md). Hasil audit produksi menemukan **3 grup kosong Kategori 1** dan **0 grup Kategori 2** (tindak lanjut ditunda). UI mobile masuk dalam rilis AAB produksi berikutnya (`1.54.0 (89)`). [Bukti deploy](docs/PROGRESS.md#perbaikan-grup-yatim-audit-dashboard-admin-transfer-kepemilikan--hapus-grup-26-des-2026).
  - **Follow P0–P7:** cutover awal berjalan pada `fbfbf62`. Seal aktif setelah backup online/offline dan preflight lulus. Konfigurasi publik masih menunjukkan Follow aktif pada backend terkini. Uji produksi dari APK utama mencakup unfollow, permintaan privat, persetujuan, perubahan jumlah follower dan akses telepon. [Bukti cutover dan rilis](docs/plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).
  - **Maintenance:** mode Normal setelah operator menutup Maintenance Fitur. Pemeriksaan akhir mengonfirmasi konfigurasi publik HTTP 200. Dashboard `/admin/maintenance` mengelola Normal, Maintenance Fitur dengan whitelist, dan Maintenance Penuh. Popup Android mengikuti status server. [Runbook Maintenance](docs/OPERATIONS.md#dashboard-maintenance).
  - **Status VPS dan Penyimpanan:** kedua panel tayang dengan akses baca saja khusus Admin Utama. Snapshot VPS memuat keempat kategori Docker. Backend sehat, GET tanpa sesi mendapat 401, POST mendapat 405, dan snapshot dimount baca saja. Cache build memiliki target 8 GB dengan pemangkasan per jam. [Runbook Status VPS dan Penyimpanan](docs/OPERATIONS.md#status-vps-di-dashboard-admin).
  - **Android:** AAB **`1.55.0 (90)`** **LIVE di Google Play Production** untuk Indonesia, Malaysia, Singapura, dan Thailand (membawa Obrolan Suara Grup V1, Foto Grup, Animasi Gelembung Chat, Verifikasi Akun, dan Transfer/Hapus Grup 7 hari; beserta poster Play Store `04-obrolan-suara.png` / `04-group-voice.png`). VPS memakai `MIN_MOBILE_BUILD=90`, `LATEST_MOBILE_BUILD=90`, dan `LATEST_MOBILE_VERSION=1.55.0` (`GET /health` `200`, probe `89` → `426`, `90` → `200`). [Riwayat rilis](docs/PLAY_STORE_MIGRATION.md).
  - **Wave 1 International Readiness (Singapura, Malaysia, Thailand):** empat halaman legal EN sudah tayang di produksi. Uji APK 83 mencakup sematan dan kutipan terkirim, dan APK 84 hasil rebuild memverifikasi label English `Owner` serta identitas pengirim kutipan. Pengguna mengonfirmasi uji internal AAB `1.51.0 (85)`. Harga tiga paket Star regional tersimpan di Play Console. Lihat [handover Wave 1](docs/plans/archived/24-12-2026-wave1-international-readiness/HANDOVER.md).
  - **Group Permissions & Moderation Suite (23 Des 2026, di `main` `0e79a91`, **terbukti live di VPS & HP fisik `RMX3506`**):** migrasi aditif `conversation_members.{muted_until,muted_by,mute_reason}`, `MemberPermissions.{send_links,slow_mode_seconds}` & `AdminPermissions.{mute_members,delete_messages}`, endpoint `POST|DELETE /api/groups/{id}/members/{uid}/mute`, enforcement WS `onMessage` & `EditMessage` (mute lintas `grp_`/`sub_`; izin member & slow mode khusus `grp_`), hapus pesan member oleh Creator/Admin tanpa batas 60 dtk + R2 `MediaReleaser`, fix `groupsApi` (`PUT`→`PATCH`), UI `GroupSettingsScreen`/`GroupInfoScreen`/`ChatScreen`/`MessageActionSheet`. **Terbukti di HP `RMX3506`** (toggle `send_links` & `Mode Lambat: 10 detik`, bisukan & lepas bisukan `@semantic` 15 mnt + lencana amber, hapus pesan member lewat batas 60 dtk, `android:allowBackup="false"` terverifikasi di APK, 0 crash/error logcat) dan **100% backward-compatible** dengan APK Play Store `1.47.1 (81)`.
  - **Exclusive Group Live Streaming (V1 — Fase 0.1–0.2 & Fase 1–5 + Hardening 16 Des + FGS Play Console disetujui di `81 / 1.47.1`):** **SELESAI & DIARSIPKAN** ke [`docs/plans/archived/23-12-2026-group-live-streaming/`](docs/plans/archived/23-12-2026-group-live-streaming/). Sisa sisi pengguna: uji silang 2 HP (*mutual exclusion* Call ↔ Live di AAB `1.48.0 (82)+`) dan keputusan menyalakan `live_enabled=true` permanen di `/admin/live`.
  - **Audit Keamanan & Stabilitas Menyeluruh (#1 Star Anti-Fraud, #2 Chat 1-on-1/Media/Calling B1–B4 & M1–M3, #3 E2EE Zero-Knowledge `#k=`):** **100% SELESAI** & live di `origin/main` + VPS.
  - **Security Hardening Wave 1–3 (`9e2674b`, `1ac77e1`, `a26eab6`, `7833b8a`) & Workspace Skill `wuzz-chat-security` (`1822d01`):** **100% SELESAI**, **terbukti live di VPS produksi** dan **terbukti di HP fisik `RMX3506` ARM64** (`security-scan.sh` `PASS=10 WARN=1 FAIL=0`; `android:allowBackup="false"` sudah disinkronkan di `mobile/android/app/src/main/AndroidManifest.xml` lokal).
  - **Feed Reader, Upload Hardening & Optimasi Gambar — Backlog 1.4 Fase 1–4 (`7e2a3f4`):** **100% SELESAI**, **terbukti live di VPS & HP fisik `RMX3506` ARM64** (`app-arm64-v8a-release.apk` `1.48.0 / 82`).
  - **Redesign Percakapan Grup Ala WhatsApp + Sentuhan WuzzChat (`38f5a0f`) & Fondasi Server-Driven UI Config + Manajemen Label Role Grup `/admin/roles` (`ad382fa`):** **100% SELESAI**, **terbukti live** di VPS produksi dan **terbukti di HP fisik `RMX3506` ARM64**.
  - **Baseline sebelum Wave 1:** Backend `go vet`/`go build`/`go test` PASS (OpenAPI valid, kedua salinan identik); `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**.
  - **Google Play Console (24 Desember 2026):** Wave 1 **`1.51.0 (85)` sudah tayang di Production**. Negara target adalah Indonesia, Malaysia, Singapura, dan Thailand.

### Langkah Lanjutan Berikutnya

1. **Monitoring pasca-rilis `1.55.0 (90)` (`MIN_MOBILE_BUILD=90`):** pantau log VPS & Crashlytics untuk adopsi **Obrolan Suara Grup** (Meeting & Podcast, webhook `voice_`, izin mikrofon Android 11–16+), pastikan `Harga Star = 500` & `Star per SKU Play = 500` di `/admin/verifications`, dan uji silang 2 HP (*mutual exclusion* Call ↔ Live ↔ Voice, Podcast Raise Hand & tiket/extend Star).
2. Tindak lanjut pembersihan 3 grup kosong Kategori 1 hasil audit `/admin/orphan-groups` tetap ditunda ([backlog grup yatim](docs/plans/backlog/README.md#bug-grup-yatim-tanpa-pemilik)).
3. Konfirmasi angka R2 dan riwayat purge dari sesi Admin Utama di **Sistem → Penyimpanan**. Dampak performa di VPS belum diukur.
4. **Verifikasi setelah Wave 1 tayang:** cek listing English, ketersediaan pemasangan, serta ketersediaan dan harga paket Star (termasuk `star_verified_30d`) dengan akun Google Play di tiga negara baru. Lihat [paket listing Wave 1](docs/play-store/WAVE1_SEA_LISTING.md).
5. **Uji silang 2 HP:** *mutual exclusion* Call ↔ Live ↔ Voice, panggilan layar mati, panggilan ke-2 di background, dan QR transfer `#k=`.
6. **Kandidat Task Sesi Berikutnya (pilih bersama pengguna):** perluasan Obrolan Suara V2 (jeda sesi, gift Star, dukungan di dalam Forum, patungan Star perpanjang durasi), perluasan `appConfigStore` (tema chat / tema grup / custom role per-grup), login Google di web (`/admin`), lanjutan audit OpenAPI (`B8`/`B9`), upgrade keamanan tautan Google Opsi 4B (`REQUIRE_PASSWORD_FOR_GOOGLE_LINK`), atau peningkatan `/admin/plans` (`F1–F3`).
