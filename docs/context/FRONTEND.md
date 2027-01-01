# 💻 Frontend Domain Context Primer — Wuzz Chat

## Hapus Pengikut · Fase 1 lokal

Di `app/admin/reports/[id]/page.tsx`, tampilkan `content.note` bersama teks yang tersedia. Saring referensi internal `feed.invalid` juga jika backend lama masih mengirimkannya.

`OwnerList` di `app/chat/FollowControls.tsx` mengonfirmasi penghapusan dengan ID relasi dari daftar pemilik. `lib/follows.ts` mengirim DELETE. Sakelar Follow web tetap nonaktif.

## CMS Resmi · Fase 1 lokal

`lib/adminAnnouncements.ts` meminta gambar publik dengan `purpose=official`. Video tetap memakai `purpose=video`. `purpose=feed` dicadangkan bagi gambar postingan pribadi. Koordinasikan versi CMS dengan backend saat aktivasi.

## Penyimpanan di dashboard Admin

`app/admin/storage/page.tsx` memakai data opsional `feed` untuk riwayat bucket
privat dan penghitung agregat pengiriman gambar dari backend. Backend lama
tetap menampilkan panel Docker, bucket utama dan purge.

`app/admin/storage/page.tsx` menampilkan rincian Docker, pengukuran harian R2,
dan status purge untuk Admin Utama. Halaman memuat data saat dibuka dan saat
admin menekan Muat Ulang.

## Dashboard Maintenance produksi

`/admin/maintenance` memakai controller VPS untuk mode Normal, Fitur, dan
Penuh. Pencarian akun mengisi daftar akun berdasarkan ID terverifikasi. Kunci
panel hanya berada di memori tab. Gate Follow web terpisah dan tetap tertutup.
[Runbook dashboard](../OPERATIONS.md#dashboard-maintenance).

Dokumen ini adalah acuan konteks utama untuk pengembangan, perbaikan UI/UX, refactoring komponen, dan penataan style pada layer **Web Frontend (Next.js)**.


## Follow dan privasi kontak P6 — 25 Desember 2026

Implementasi lokal memakai `lib/follows.ts`, `followSnapshot.ts` dan
`useContactResource.ts`, `app/chat/FollowControls.tsx`, `FollowDialog.tsx`,
`DirectContactActions.tsx` serta token `follow.css`. Jalur pengguna terpasang:
profil sidebar, header/pengirim chat, hasil pencarian, dan `/u/[username]` yang
mengarahkan ke `/chat?profile=…` ketika gate aktif. Grant/daftar tidak disimpan
persisten; snapshot per akun/token/target direkonsiliasi dari server. Riwayat DM
P6 memakai snapshot server penuh dan cutoff clear, tanpa menggabungkan baris
cache yang tidak visible. Gate `FOLLOW_CONTACT_ENABLED=false` di `lib/follows.ts`
menunggu aktivasi serentak P7. Label web mengikuti Indonesia existing (belum i18n
umum). [Serah terima, perintah dan batas](../plans/active/FOLLOW_P6_HANDOVER.md).

`next.config.ts` kini memakai opsi resmi `experimental.useTypeScriptCli=false`
karena jalur CLI Next 16.3.5 gagal parsing `tsc --showConfig` pada toolchain ini.
`npm run build` tetap menjalankan pemeriksaan tipe melalui compiler API, tanpa
`ignoreBuildErrors`; tidak perlu wrapper sementara lagi.

---

## 🛠️ 1. Tech Stack & Library
- **Framework**: Next.js 16 (App Router) + React 19 + TypeScript
- **Styling**: Vanilla CSS Design Tokens (Strictly NO Tailwind, NO ad-hoc utilities)
- **Kriptografi**: Web Crypto API native (ECDH NIST P-256 + HKDF-SHA256 + AES-256-GCM)
- **Penyimpanan Lokal**: IndexedDB (`wuzz_crypto_db` untuk kunci E2EE, `wuzzchat_msg_db` untuk cache pesan) & `localStorage`
- **Real-Time Client**: Custom WebSocket Client (`frontend/lib/ws-client.ts`) dengan FIFO Outbound Queue
- **Live Deployment**: Vercel (`https://chat.wuzzhub.id` & `https://wuzz-chat.vercel.app`)

---

## 🎨 2. Design System & Token Compliance (`frontend/DESIGN.md`)

Setiap perubahan tampilan **WAJIB** merujuk ke token di `frontend/app/globals.css` dan panduan `frontend/DESIGN.md`:

1. **Token-First Rules**:
   - Gunakan CSS variables: `var(--bg-primary)`, `var(--text-primary)`, `var(--color-accent)`, dll.
   - **DILARANG RAW HEX** di dalam file CSS maupun JSX (misal `#3b82f6` atau `#1e293b`).
   - **DILARANG LITERAL RGBA TINT**: Gunakan token resmi (misal `var(--tint-accent-10)`, `var(--tint-error-10)`).
2. **Unified Z-Index Scale (Anti Magic Number `99999`)**:
   - `var(--z-base)` (0), `var(--z-elevated)` (10), `var(--z-dropdown)` (100)
   - `var(--z-sticky)` (200), `var(--z-banner)` (300)
   - `var(--z-modal)` (1000) / `.z-modal`
   - `var(--z-modal-top)` (1100) / `.z-modal-top` (khusus nested modal seperti DeviceTransfer)
   - `var(--z-toast)` (2000) / `.z-toast`
3. **Unified Modal Primitives**:
   - Seluruh dialog / modal / drawer wajib menggunakan class:
     - Backdrop: `.modal-overlay`
     - Card: `.modal-card-unified`
     - Header: `.modal-header-unified` / Title: `.modal-title-unified`
     - Body: `.modal-body-unified`
     - Footer: `.modal-footer-unified`
   - Bungkus modal dengan `createPortal(..., document.body)` dari `react-dom` agar terbebas dari jebakan stacking context.
4. **Dynamic-Only Inline Styles**:
   - `style={{ ... }}` hanya diizinkan untuk nilai yang benar-benar dihitung dinamis saat runtime (misal persentase progress, warna avatar deterministik `avatarColor.ts`, koordinat drag). Nilai statis wajib menggunakan CSS class.

---

## 📱💻 3. Aturan Arsitektur Dual-Platform (Desktop & Mobile)

Aplikasi memiliki dua mode layout yang wajib berfungsi harmonis:
1. **Desktop / Laptop (Split 2-Column Mode)**:
   - Sidebar chat list dan Chat Window aktif berdampingan di satu layar.
   - Message append live ke timeline via `ADD_MESSAGE`.
2. **Mobile / Handphone (WhatsApp Single-Screen Flow)**:
   - Layar bergantian penuh: **Daftar Chat Fullscreen** ⇄ **Ruang Obrolan Fullscreen**.
   - Transisi via tombol `← Back` (`activeRoomId = ''`).
   - **Anti-Stale Guard**: Gunakan `lastHandledMsgIdRef` agar pesan lama tidak diproses ulang saat navigasi back.
   - **History State Sync**: Reset `state.messages` saat membuka room dan isi dari payload `SET_MESSAGES` server / IndexedDB.
   - **Dynamic Viewport Height**: Gunakan `100dvh` (fallback `100%`) dan `interactiveWidget: 'resizes-content'` pada viewport metadata.
   - **Safe Area Insets**: Wajib sertakan `env(safe-area-inset-bottom)` dan `env(safe-area-inset-top)` pada header/footer mobile.

---

## 📂 4. Peta File Utama Frontend

```text
frontend/
├── app/
│   ├── globals.css         # Single Source of Truth token & utility classes
│   ├── layout.tsx          # Root layout, viewport metadata, service worker init
│   ├── page.tsx            # Entry point chat & redirect logic
│   └── login/page.tsx      # Auth screen (Login/Register, device conflict handling)
├── components/
│   ├── ChatWindow.tsx      # Timeline obrolan, message grouping, quote preview
│   ├── MessageBubble.tsx   # Bubble chat, read receipts, sender color, reactions
│   ├── Sidebar.tsx         # Daftar percakapan, pin chats, search bar, unread badge
│   ├── StatusBar.tsx       # Top bar room, partner info, call button, forum breadcrumb
│   ├── MessageInput.tsx    # Precision chat pill, voice recorder, mention autocomplete
│   └── modals/             # Unified modals (Profile, Group, Transfer, Conflict)
└── lib/
    ├── ws-client.ts        # Client WebSocket dengan reconnect backoff & outbound queue
    ├── crypto.ts           # Web Crypto API NIST P-256 E2EE engine
    ├── messageCache.ts     # IndexedDB write-through message cache (Cache-First)
    └── emojis.ts           # Modular Unicode emoji catalog
```

---

## 🧪 5. Testing & Verifikasi Frontend
Jalankan kompilasi TypeScript dan Turbopack build dari root proyek:
```bash
cd frontend && npm run build
```
Pastikan kompilasi lulus 100% dengan 0 error TypeScript dan 0 lint warning. Tidak perlu live browser testing kecuali diminta eksplisit.

## Forum Completion Loop — Paket C (19 Oktober 2026, lokal)

`GET /api/messages?room_id=sub_…&message_id=…` memperluas history untuk konteks sumber: maksimal 20 pesan sebelum/sesudah + anchor, berurutan waktu/ID. SQL memeriksa pasangan room/message, tenant user/forum/induk, membership forum dan induk, cutoff history viewer, serta penghapusan viewer/semua. Memori tidak memberikan akses tambahan ke forum privat. Forum berakhir tetap readable; aturan mutasi lama dipertahankan.

Detail/review Memori mobile/web menyediakan **Lihat Pesan Asli**, navigasi forum, scroll/highlight sementara, serta galat sumber tidak tersedia atau coba lagi manual untuk gangguan jaringan. Jendela konteks terpisah dari cache history terbaru; request dibatalkan saat target/sesi berganti dan hasil terlambat diabaikan. Web memakai lifecycle Forum Saya, istilah yang sama, dan gate `memory_enabled`; deep link/notifikasi A dan lifecycle/badge B dipertahankan.

Tes otomatis lulus; Paket C belum diuji di APK/browser interaktif/E2E atau PostgreSQL produksi. Deploy backend/frontend dan APK baru dilakukan pengguna. Rincian kontrak, tes, dan batas verifikasi: [rencana Forum Completion Loop](../plans/archived/28-10-2026-backlog-selesai/FORUM_COMPLETION_LOOP.md#paket-c--implementasi-lokal-19-oktober-2026). Catatan “Paket B belum diuji di perangkat” di entri historis sebelumnya sudah digantikan oleh hasil HP B pada akhir rencana; badge >0/review B dan notifikasi nyata A tetap belum terverifikasi.
