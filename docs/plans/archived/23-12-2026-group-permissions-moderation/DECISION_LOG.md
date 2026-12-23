# DECISION_LOG.md — Group Permissions & Moderation Suite

| ID | Tanggal | Keputusan | Alasan |
|---|---|---|---|
| **DEC-GP01** | 23 Des 2026 | Menempatkan izin grup & bisukan member pada domain `GROUP_FORUM` (`group_permissions` + `conversation_members`), bukan `appConfigStore`. | `appConfigStore` bersifat publik & global (cache 5 menit); izin grup adalah otorisasi per-grup/per-anggota yang wajib ditegakkan fail-closed di server. |
| **DEC-GP02** | 23 Des 2026 | Menyimpan mute permanen memakai sentinel UTC `9999-12-31T23:59:59Z` di kolom `muted_until` (bukan 2 kolom terpisah). | Satu sumber kebenaran untuk query `muted_until > NOW()`, mencegah desinkronisasi antara flag permanen dan timestamp kedaluwarsa. |
| **DEC-GP03** | 23 Des 2026 | `muted_until` & `delete_messages` berlaku di grup induk (`grp_`) **dan** Forum Topik (`sub_`), sedangkan `send_messages`/`send_media`/`send_links`/`slow_mode_seconds` hanya berlaku di `grp_`. | Mencegah member yang dibisukan kabur ke forum untuk spam, namun tetap membiarkan grup mode pengumuman memakai Forum Topik sebagai ruang diskusi aktif. |
| **DEC-GP04** | 23 Des 2026 | Hirarki moderasi ketat: Creator → Admin & Member; Admin berizin → Member saja (tanpa batas 60 detik untuk hapus pesan moderator). | Mencegah penyalahgunaan antar-admin dan menjaga kedaulatan Creator sebagai pemilik grup. |
| **DEC-GP05** | 23 Des 2026 | Field JSON baru (`send_links`, `mute_members`, `delete_messages`) default `true`; `slow_mode_seconds` default `0` dengan allowlist `{0,10,30,60,300}`. | 100% backward-compatible untuk seluruh grup lama di produksi tanpa perlu backfill DB. |
| **DEC-GP06** | 23 Des 2026 | Memperbaiki bug eksisting `mobile/src/api/groups.ts` (`PUT` → `PATCH` & unwrap `{permissions}`) dalam Task 5. | Backend `handleGroupPermissions` hanya menerima `PATCH` dan membungkus response di key `permissions`. |
