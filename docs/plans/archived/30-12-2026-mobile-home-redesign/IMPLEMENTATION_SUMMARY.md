# Implementation Summary — Home Screen Redesign (Mockup Fidelity)

- **Status:** `PLANNED — WAITING FOR USER APPROVAL`
- **Target Branch:** `dev` (versi tetap `1.56.0 (91)`, siap build AAB `1.57.0 (92)` setelah selesai)
- **Scope:** `mobile/` only (0 backend changes, 0 web frontend changes, 0 new dependencies)
- **Referensi Mockup:** `mockup/redesign-wuzzchat-home-light.jpg` & `mockup/redesign-wuzzchat-home-dark.jpg`

## Ringkasan Milestone (5 Task Atomik · 2 Phase)

| Phase | Tasks | Fokus Utama | Status |
| :--- | :--- | :--- | :--- |
| **Phase 1: Pure Logic, Bottom Bar Scrim & Forum Header** | Task 1, Task 2, Task 3 | Modul murni `homeTray.ts` + test (`activeVoice` + `favorites`, auto-collapse saat kosong); upgrade `MainTabNavigator.tsx` (kapsul frosted `0.96` + SVG bottom fade scrim); tambah `placement="header"` di `ForumBubble.tsx` | `[ ]` |
| **Phase 2: ChatListItem, RecentChatsScreen & Final Gate** | Task 4, Task 5 | Redesign `ChatListItem.tsx` (unread badge kanan bawah, indented hairline divider, hapus tag `[Grup]` berulang, pill sesi aktif `🎧/🎙️`); redesign `RecentChatsScreen.tsx` (glow atas halus, header + Forum, search pill, tray Aktif & Favorit, filter pill matang, 1 FAB compose vektor); lulus penuh `tsc`, `npm run test:unit`, `stability-scan.sh`, `security-scan.sh` | `[ ]` |

## Keputusan Inti
- **DEC-HM01:** Pindahkan tombol **Forum** ke pojok kanan atas Header (`ForumBubble placement="header"`) agar kanan bawah hanya memiliki **1 FAB utama (Chat Baru)** dengan ikon vektor `edit` bersih (Opsi 5B).
- **DEC-HM02:** Sembunyikan area `KONTAK FAVORIT` saat belum ada favorit maupun sesi aktif (0 ruang mati); tampilkan **Tray Horizontal Aktif & Favorit** (Podcast ring ungu, Meeting ring hijau, lalu favorit) saat ada item.
- **DEC-HM03:** Pindahkan **Unread Badge** ke kanan bawah `ChatListItem` sejajar preview pesan, gunakan **indented hairline divider** (`marginLeft: 86`), hapus kotak tag `[Grup]` berulang, dan tampilkan pill sesi aktif (`🎧 N` / `🎙️ N`).
- **DEC-HM04:** Naikkan opasitas kapsul `AuroraTabBar` ke `0.96` dan tambahkan **SVG bottom fade scrim** di bawah kapsul agar teks tidak tembus kapsul maupun bertabrakan dengan tombol navigasi Android `< □ ≡`.
