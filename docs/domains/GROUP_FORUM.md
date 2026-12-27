# 👥 Domain: Group Chat & Forum Topics (`GROUP_FORUM`)

Dokumen ini adalah spesifikasi definitif untuk domain **Obrolan Grup, Forum Topik Diskusi, RBAC, dan Siklus TTL** pada Wuzz Chat.

---

## 📋 1. Aturan Bisnis & Invarian (*Business Invariants*)

1. **Format Identitas Ruang**:
   - Grup Induk: Berawalan `grp_` (`grp_<UUIDv4>`).
   - Forum Topik: Berawalan `sub_` (`sub_<UUIDv4>`) dengan relasi `parent_id` menunjuk ke grup induk.
2. **Peran & Akses RBAC (Role-Based Access Control)**:
   - `creator`: Pemilik grup. Dapat mengubah info grup, menambah anggota,
     mengangkat admin, **mengalihkan kepemilikan secara atomik**
     (`POST /api/groups/{id}/transfer-ownership`; penerima langsung menjadi
     `creator` dan pemilik lama otomatis menjadi `admin`), serta **menjadwalkan
     penghapusan grup** (`DELETE /api/groups/{id}`, soft-delete 7 hari
     berstatus `pending_deletion` dengan pemulihan lewat
     `POST /api/groups/{id}/restore`). Kedua aksi ditolak (`409`) bila masih
     ada sesi Live `live`/`paused`; transfer mematikan `paid_groups` dan
     mengembalikan escrow `held`; hapus grup ditolak (`409
     pending_creator_earnings`) selama masih ada `creator_earnings` berstatus
     `pending`/`disputed` (masa tahan 14 hari), lalu mematikan `paid_groups`,
     mengembalikan escrow `held`, dan mencabut tautan undangan.
   - **Keluar sebagai pemilik (`grp_`):** `RemoveGroupMember` berjalan atomik
     dalam transaksi dengan kunci baris `conversations` (`FOR UPDATE` di
     Postgres) tanpa mengabaikan galat query, dan **selalu menolak *self-leave*
     `creator` pada grup induk (`grp_`)** dengan `409 creator_must_transfer`
     (jika masih ada anggota lain) atau `409 creator_must_delete` (jika
     satu-satunya anggota). Pembuat forum topik (`sub_`) tetap boleh keluar
     dari forumnya. Saat **menghapus akun**, jalur terpisah di
     `account_eraser.go` tetap mewariskan atau membubarkan grup.
   - **Soft-delete 7 hari & purge permanen (`GroupPurgeWorker`):** selama
     `status = 'pending_deletion'`, grup induk dan seluruh forum `sub_`
     anaknya terkunci (*read-only* di WS/forward), disembunyikan dari
     pencarian publik dan tautan pendek/undangan, serta menolak join/mutasi/Live
     baru; anggota biasa tetap boleh keluar. Setelah `purge_after` (7 hari)
     lewat, `GroupPurgeWorker` melakukan *re-check* atomik, menghapus data
     non-keuangan (`grp_`, `sub_`, pesan, memori, izin, tautan), melepas media
     R2 lewat `MediaReleaser`, dan **mempertahankan 100%** catatan keuangan
     Star, riwayat `live_sessions`, serta tabel audit append-only
     `group_ownership_audit`.
   - `admin`: Mengatur anggota, menyetujui izin gabung, dan **membuat forum topik baru**.
   - `member`: Anggota biasa. Tombol "Buat Topik Baru" **disembunyikan** bagi member biasa.
3. **Kontrol Akses Topik Forum (Terbuka vs Privat)**:
   - 🌐 **Terbuka (`is_public = true`)**: Seluruh anggota grup induk dapat langsung bergabung (`join`).
   - 🔒 **Privat (`is_public = false`)**: Wajib mengajukan izin gabung (`join-request`), ditinjau oleh Admin.
4. **Siklus Hidup & TTL Otomatis (*SubGroupTTLWorker*)**:
   - Pilihan masa aktif topik: **7 hari** (default) atau **30 hari**. Daftar nilai yang diterima hanya ada di satu tempat, `store.SubGroupDurationDays` (`7_days`/`7d`/`1_week`/`week`, `30_days`/`30d`/`1_month`/`month`, kosong = 7 hari); service dan store memakainya bersama. Selain itu HTTP 400 (`ErrSubGroupDurationInvalid`). Sebelum 21 Okt 2026 service menerima `1h`…`3d` tetapi store selalu menolaknya; sudah disatukan.
   - **Perpanjang masa aktif (24 Okt 2026)**: `POST /api/groups/{id}/subgroups/{sub_id}/extend` body `{"days": 1..3}`. Hanya **pembuat forum** (`conversations.created_by`) yang berpaket **Pro**; 1 sampai 3 hari per perpanjangan, **total maksimal 30 hari per forum** (kolom `conversations.extended_days`, ikut dikirim sebagai `extended_days` di daftar topik). Forum yang sudah `expired` atau lewat `expires_at` **tidak dapat diperpanjang dan tidak ada jalur aktifkan ulang** (sengaja; bisa ditambah kelak). Gerbang Pro mengikuti `FORUM_LIMITS_ENABLED` dan hanya di tenant `default` (sama seperti batas forum); aturan 1..3 hari dan 30 hari selalu berlaku. Pemeriksaan dan UPDATE bersyarat dalam satu transaksi (`SELECT ... FOR UPDATE` di Postgres), aman terhadap permintaan bersamaan. Galat memakai `code`: `invalid_days` 400, `extend_pro_required`/`extend_not_creator`/`forbidden` 403, `not_found` 404, `forum_expired`/`extend_limit_reached` 409. Pesan sistem grup `subgroup_extended`. Kode: `store.ExtendSubGroup`, `ForumService.ExtendSubGroup`, konstanta `entitlement.ForumExtend*` dan `Limits.CanExtendForum`. Perpanjangan tidak mengubah hitungan forum aktif maupun kuota AI.
   - Background worker (`15m ticker`) mengeksekusi kedaluwarsa massal atomic (`ExpireSubGroupsBatch`).
   - **Fail-Closed Read-Only Lock**: Saat `status = 'expired'`, input pesan terkunci (*disabled*) dan soket menolak pengiriman pesan baru, tetapi riwayat chat tetap terbaca (*persistent read*).
5. **Mode Pratinjau Grup Publik (Anti-Accidental Join)**:
   - Membuka tautan grup publik atau hasil pencarian memunculkan bottom sheet / modal konfirmasi pratinjau (`GroupPreviewModal.tsx`), bukan langsung auto-join.
6. **Gerbang Otorisasi Tautan Privat (Authorization Shield)**:
   - Non-anggota yang membuka link grup privat ditolak di gerbang HTTP 403 dan disajikan layar proteksi (*Private Group Shield*), tidak diizinkan masuk ke ruang obrolan kosong.
   - Satu-satunya jalan masuk non-anggota ke grup privat selain ditambahkan admin adalah **tautan undangan** (aturan 9). Tautan `/g/...` dan kode pendek tidak pernah memberi akses.
8. **Tautan Pendek (28 Okt 2026)**:
   - Tautan bagikan memakai kode acak 8 karakter (`conversations.short_code`, indeks unik), mis. `chat.wuzzhub.id/g/Ab3xK9qz` dan `/sub/Ab3xK9qz`. Kode dibuat malas oleh `POST /api/links` (hanya anggota; untuk **grup utama privat hanya creator/admin**, selain itu 403 `code: admin_only`, ditegakkan server sejak 14 Nov 2026), tidak pernah berganti, dan diterjemahkan publik oleh `GET /api/links/{code}` (akses ruang tetap lewat gerbang 403 di atas). Untuk **grup utama publik** respons menyertakan `preview` (nama + avatar) yang dipakai landing web; grup privat dan forum tidak pernah mengeluarkan metadata tanpa login. Landing menampilkan avatar hanya bila `https://`, path relatif, atau `emoji:`; selain itu inisial.
   - Tautan panjang `/g/grp_<uuid>` dan `wuzzchat://g/...` tetap diterima (kompatibilitas tautan lama). Klien membedakan kode pendek dari ID lewat pola `^[2-9a-km-np-zA-HJ-NP-Z]{8}$` (ID selalu berawalan `grp_/sub_/dm_`).
   - **Sakelar rollout `SHORT_LINKS_ENABLED` (default mati)**: APK lama menganggap kode pendek sebagai ID DM dan membuka obrolan kosong (terbukti di HP, 28 Okt 2026), jadi pembuatan kode ditahan sampai build baru beredar luas. Resolve tetap aktif. Lihat `docs/OPERATIONS.md`.
   - Kode: `store.ShortLinkStore`, `api.ShortLinkHandler`, `mobile/src/api/links.ts`, `frontend/app/OpenInAppLanding.tsx`. Slug kustom sengaja ditunda (kandidat fitur Pro; cek `ADS_AND_REWARDS_PLAN.md` dulu).
   - **Jebakan (diperbaiki 14 Nov 2026):** alfabet pembuat kode memuat huruf kecil `i`, tetapi pola validasi di backend, web, dan mobile dulu `a-hj-k` (menolak `i`). Kode yang mengandung `i` (±13% kode) tidak bisa diterjemahkan: backend menjawab 404 dan klien menganggapnya ID. Kini polanya `a-km-n`; tes `TestCodePatternsAcceptWholeAlphabet` memeriksa setiap huruf alfabet. Kode lama yang mengandung `i` hidup lagi setelah backend dan frontend dideploy; mobile butuh build baru.
9. **Tautan Undangan Grup Privat (V2 Tahap 1, 14 Nov 2026; backend dideploy, mobile terbukti di HP, landing web dideploy)**:
   - Hanya untuk grup utama privat (`grp_`, `is_public = false`). Tabel `group_invite_links`: token acak 16 karakter (alfabet tautan pendek), **paling banyak satu aktif per grup** (indeks unik parsial `WHERE revoked_at IS NULL`). Reset = cabut + buat baru dalam satu transaksi; riwayat tautan disimpan. Hanya creator/admin yang bisa melihat, membuat, mereset, atau mematikan; tautan milik grup (tetap aktif bila pembuatnya turun peran).
   - Tautan publik: `https://chat.wuzzhub.id/join/<token>` dan `wuzzchat://join/<token>` (prefiks baru agar APK lama tidak mencegatnya).
   - Mode tautan undangan (diperluas 12 Des 2026): `direct` (privat gratis, `require_approval=false`), `approval` (privat gratis, `require_approval=true`), `paid` (privat berbayar, `require_approval=false`), dan `paid_approval` (privat berbayar, `require_approval=true`, memakai Star Escrow). Aturan lengkap: `docs/domains/STARS_WALLET.md`.
10. **Permission Grup Induk & Moderasi Anggota (`group_permissions`, 12 Des & diperluas 23 Des 2026)**:
    - Tiga kontrol independen pada grup utama (`grp_`): **Visibilitas** (`conversations.is_public`, hanya menentukan apakah grup muncul di pencarian publik `/g/...` vs tersembunyi `/join/<token>`), **Persetujuan Admin** (`group_permissions.require_approval`, berlaku untuk Publik maupun Privat), dan **Berbayar** (`paid_groups.enabled`).
    - Tabel `group_permissions` menyimpan `require_approval` (bool), `member_permissions` (JSON extensible: `send_messages`, `send_media`, `send_links`, `slow_mode_seconds` dengan allowlist `0|10|30|60|300`, `invite_members`, `pin_messages`), dan `default_admin_permissions` (JSON extensible: `approve_join_requests`, `invite_members`, `remove_members`, `edit_info`, `create_forum`, `pin_messages`, `mute_members`, `delete_messages`, `sell_paid_media`, `start_live`), ditambah override per admin di `conversation_members.admin_permissions`.
    - **Pembisuan Member (`conversation_members.muted_until`, `muted_by`, `mute_reason`)**: durasi `15m`, `1h`, `24h`, `7d`, `permanent` (sentinel `9999-12-31T23:59:59Z`), dan unmute. Hirarki fail-closed: Creator boleh mute Admin & Member; Admin berizin `mute_members` hanya boleh mute Member. **Berlaku di grup induk (`grp_`) DAN seluruh Forum Topik (`sub_`) di bawahnya.** Sebaliknya, `send_messages`/`send_media`/`send_links`/`slow_mode_seconds` **hanya berlaku di grup induk (`grp_`)** agar Forum Topik tetap dapat dipakai berdiskusi saat grup induk ber-mode pengumuman.
    - **Hapus Pesan oleh Moderator Grup (`delete_messages`)**: Creator boleh menghapus pesan Admin & Member; Admin berizin `delete_messages` hanya boleh menghapus pesan Member (di `grp_` & `sub_`, tanpa batas 60 detik, dilarang untuk pesan sistem & DM). Teks diganti `"🚫 Pesan ini dihapus oleh Admin"`, media R2 dilepas lewat `MediaReleaser`, dan event `message_deleted` disiarkan real-time.
    - Endpoint: `GET|PATCH /api/groups/{id}/permissions`, `PATCH /api/groups/{id}/members/{uid}/permissions`, `POST|DELETE /api/groups/{id}/members/{uid}/mute`, serta `POST|DELETE /api/groups/{id}/join-request` dan `POST /api/groups/{id}/purchase` untuk grup publik yang memerlukan persetujuan dan/atau berbayar.
    - Event WS real-time: `group_permissions_updated`, `group_member_muted`, `group_member_unmuted` (plus pesan sistem grup).
    - Lokalisasi pesan sistem di mobile berjalan saat ditampilkan di linimasa dan pratinjau obrolan. Klien hanya memakai pemetaan untuk pesan yang dikenali sebagai sistem dari tipe `system` atau ID pengirim `server`, lalu mencocokkan format lama yang diketahui, termasuk mute/unmute, perubahan keanggotaan, role, info grup, forum, dan rekap Live. Format yang tidak dikenali memakai teks asli server.
   - Pratinjau (`GET /api/invites/{token}`) **wajib login**: nama, avatar, jumlah anggota, `my_status` (`member`/`pending`/`rejected`/`none`), `retry_after_seconds` saat dalam jeda. Tanpa deskripsi dan daftar anggota. Token tak dikenal, dicabut, grup sudah publik, atau beda tenant semuanya 404 `invite_not_found` yang sama.
   - Pengajuan (`POST /api/invites/{token}/join`) idempoten: anggota = 200 `member`, pending = 202 tanpa notifikasi ulang. Ditolak kurang dari **24 jam** lalu = 429 `rejoin_cooldown` + `Retry-After`. Pengajuan lama (ditolak/dibatalkan/disetujui lalu keluar atau dikeluarkan) diaktifkan lagi pada baris yang sama. Maksimal **500** pending per grup (429 `too_many_pending`). Batal sendiri: `DELETE /api/invites/{token}/request` (juga lewat tautan yang sudah dicabut).
   - Pengajuan menunggu **tetap ada** saat tautan direset/dimatikan; admin yang memutuskan. Grup dijadikan publik mencabut tautan aktif (`GroupService.SetInviteRevoker`); store juga selalu menolak token grup publik.
   - Persetujuan memakai endpoint `join-requests` yang sama dengan forum (dirutekan menurut prefiks `grp_`), dalam satu transaksi dengan UPDATE bersyarat `status = 'pending'` (dua admin tidak bisa memproses ganda: 409 `request_processed`). Pesan sistem `group_member_joined` ("X bergabung lewat tautan undangan.").
   - Notifikasi: pengajuan baru ke creator/admin (WS `join_request` + push tag `join-request-<grp_id>`, sehingga beruntun menumpuk jadi satu); keputusan ke pemohon (tag `join-response-<grp_id>`).
   - Laju per pengguna: ajukan 10/jam, pratinjau/batal 60/jam.
   - Anggota baru tetap melihat seluruh riwayat (keputusan D4); riwayat hanya dipotong `cleared_at`.
   - Web: `frontend/app/join/[token]/page.tsx`, dikecualikan dari gate web dijeda. Hanya "Buka di Aplikasi" (`wuzzchat://join/<token>`) dan unduh; **tanpa pratinjau dan tanpa memanggil backend** (tidak membocorkan nama grup dan tidak membedakan token berlaku/tidak), `noindex` dan `Referrer-Policy: no-referrer` (token tidak bocor ke Play Store). Tidak dialihkan ke web chat walau web dibuka lagi, karena undangan hanya diproses di aplikasi. Token berbentuk salah: "Tautan undangan tidak valid".
   - Mobile: `InviteScreen` (dibuka dari `/join/<token>`), kartu `InviteLinkSection` di Info Grup untuk admin, `JoinRequestsModal` untuk `grp_`. Tombol "Bagikan" grup privat membagikan tautan undangan, bukan `/g/`.
   - Kode: `store.InviteLinkStore` (`store/invite_links.go`), `group.InviteService`, `api/group_invite_handler.go`, rute `/api/invites/` di `app/router.go`; mobile `src/api/invites.ts`. Desain: `docs/plans/backlog/PRIVATE_GROUP_INVITES.md`.
7. **Penyebutan Multi-User (@mentions)**:
   - Autocomplete popover `@username` dengan validasi fail-closed keanggotaan room di WebSocket Hub.
11. **Tampilan Percakapan Grup & Sub-Grup (Avatar Pengirim, Grouping Beruntun & Label Role Server-Driven, 20–21 Des 2026)**:
    - Pesan masuk di grup (`grp_`) dan forum (`sub_`) menampilkan foto profil pengirim di kiri-atas pesan pertama rangkaian (gaya WhatsApp + ring aksen peran khas WuzzChat), nama pengirim berwarna kontras WCAG AA, lencana `VerifiedBadge`, serta pil badge peran **server-driven** dari tabel `group_role_labels` (default `creator` → `Creator`, `admin` → `Admin`, `member` disembunyikan, dan role kustom masa depan otomatis tampil; dapat diedit langsung dari `/admin/roles` tanpa rebuild APK).
    - Kode izin RBAC (`creator`, `admin`, `member`) terpisah dari label tampilan (`display_label`, allowlist `badge_variant` WCAG AA: `amber|blue|purple|emerald|rose|slate|none`, `show_in_chat`, dan kolom `metadata` JSON untuk perluasan tema/ikon masa depan). Backend men-cache di RAM (TTL 5 menit + instant invalidation) dan mengekspos via `GET /api/config` (`config_version`, `group_role_labels`, 0 query DB per pesan); Mobile (`appConfigStore.ts` + `FileSystem` cache) & Web (`appConfigStore.ts` + `localStorage` cache) melakukan refresh ter-throttle 5 menit.
    - Kolom opsional `group_role_labels.display_label_en` menambah label English per role. Mobile memilihnya di bubble chat dan Info Grup ketika bahasa aktif EN, dengan `display_label` sebagai fallback. Web memakai `display_label`. Kedua label dapat diatur di `/admin/roles`, masing-masing maksimal 24 karakter yang terbaca. Rilis backend menambahkan kolom tanpa menulis ulang label yang tersimpan.
    - Pesan beruntun dari pengirim sama pada hari kalender yang sama dalam jendela `≤ 5 menit` dikelompokkan (*cluster*): foto profil dan header nama tidak diulang, bubble lanjutan sejajar rapi lewat spacer kiri, dan jarak vertikal merapat. Ketuk foto profil atau nama pengirim membuka profil user.
    - Backend memperkaya `StoredMessage`/`ws.Message` dengan field aditif opsional `avatar_url`, `is_verified`, `sender_username`, dan `sender_role` (sub-grup mewarisi role grup induk bila role sub-grup hanya `member`; percakapan `direct` mengosongkan `sender_role`). Chat 1-on-1 (DM) tidak berubah.

---

## 🏛️ 2. Model Backend DDD (`backend/internal/group/`)

```text
backend/internal/group/
├── entity.go         # Group, SubGroup, GroupMember, JoinRequest
├── repository.go     # Interface GroupRepository
├── service.go        # GroupService & ForumService
├── worker/           # SubGroupTTLWorker (Background auto-expire batch)
└── infra/            # SQL Group Repository Adapter
```

---

## 🗄️ 3. Skema Basis Data

- `conversations`: Kolom `parent_id` (UUID), `title`, `group_username`, `is_public`, `expires_at`, `status` (`active`/`expired`), `ai_summary`.
- `conversation_members`: Kolom `role` (`creator`/`admin`/`member`), `admin_permissions` (JSON override per admin, opsional).
- `group_permissions`: `conversation_id` (PK), `require_approval`, `member_permissions` (JSON), `default_admin_permissions` (JSON), `updated_at`, `updated_by`.
- `conversation_join_requests`: `id`, `conversation_id`, `user_id`, `status` (`pending`/`approved`/`rejected`), `created_at`.

---

## 🔌 4. Kontrak REST API

| Method | Endpoint | Keterangan |
|---|---|---|
| `POST` | `/api/groups` | Membuat grup induk baru |
| `GET` | `/api/groups/search?q={query}` | Mencari grup publik |
| `GET` | `/api/groups/{id}` | Detail informasi grup (termasuk `status`, `deleted_at`, `purge_after` bila dijadwalkan dihapus) |
| `DELETE` | `/api/groups/{id}` | Jadwalkan hapus grup induk (`pending_deletion`, 7 hari pemulihan, wajib `confirm_title`, khusus `creator`) |
| `POST` | `/api/groups/{id}/transfer-ownership` | Alihkan kepemilikan grup induk secara atomik ke anggota aktif lain (pemilik lama → `admin`, khusus `creator`) |
| `POST` | `/api/groups/{id}/restore` | Batalkan jadwal hapus grup induk dalam masa pemulihan 7 hari (khusus `creator`) |
| `GET` | `/api/admin/orphan-groups` | Audit baca-saja grup induk (`grp_`) tanpa `creator` (dipisah 0 anggota vs beranggota, khusus Admin Utama) |
| `GET` | `/api/groups/{id}/members` | Daftar anggota grup & peran |
| `POST` | `/api/groups/{id}/join` | Bergabung ke grup publik terbuka gratis (menolak grup berbayar / `require_approval`) |
| `POST` | `/api/groups/{id}/purchase` | Bayar Star untuk masuk grup publik berbayar (langsung atau tahan escrow bila `require_approval=true`) |
| `GET` | `/api/groups/{id}/permissions` | Membaca `permissions` sebagai pengguna terautentikasi untuk grup publik atau sebagai anggota grup privat. Respons dapat memuat `my_role`, `my_mute`, dan `my_effective_admin_permissions` untuk Creator/Admin. |
| `PATCH` | `/api/groups/{id}/permissions` | Creator dapat mengubah semua kebijakan. Admin dengan izin efektif `edit_info` dapat mengubah `require_approval` dan `member_permissions`. Respons memuat `permissions` terbaru. |
| `PATCH` | `/api/groups/{id}/members/{uid}/permissions` | Creator mengatur override untuk Admin lewat `permissions`. Nilai `null` atau field yang dihilangkan mengembalikan izin bawaan grup. |
| `POST` / `DELETE` | `/api/groups/{id}/members/{uid}/mute` | Bisukan / lepas bisukan pada grup induk dan seluruh forum di bawahnya sesuai hierarki peran. `POST` mengembalikan `mute`. `DELETE` mengembalikan `success: true`. |
| `GET` | `/api/groups/{id}/subgroups` | Daftar forum aktif dan berakhir di grup induk |
| `POST` | `/api/groups/{id}/subgroups` | Membuat topik forum baru (Admin/Creator only) |
| `POST` | `/api/groups/{id}/subgroups/{sub_id}/extend` | Perpanjang masa aktif 1-3 hari (pembuat forum berpaket Pro, total maks 30 hari; forum expired tidak bisa) |
| `POST` | `/api/groups/{id}/subgroups/{sub_id}/expire` | Mengakhiri topik seketika (Admin/Creator grup induk). Respons memuat `memory`: `queued` / `quota_exceeded` / `not_queued` |
| `GET` | `/api/forums/mine` | Forum yang diikuti user (aktif dan berakhir) beserta `memory_state` |
| `GET` | `/api/me/entitlement` | Paket, jatah forum aktif, durasi yang diizinkan, dan kuota ringkasan AI milik pemanggil |
| `POST` / `DELETE` | `/api/groups/{id}/join-request` | Ajukan / batalkan izin gabung (`sub_` forum privat atau `grp_` grup publik `require_approval=true`; DELETE melepas escrow Star bila ada) |
| `GET` | `/api/groups/{id}/join-requests` | Daftar pengajuan izin (Admin only; `sub_` forum atau `grp_` grup privat) |
| `POST` | `/api/groups/{id}/join-requests/{req_id}/action` | Setujui / tolak pengajuan izin (`sub_` atau `grp_`) |
| `GET` / `POST` / `DELETE` | `/api/groups/{grp_id}/invite-link` | Lihat / buat atau reset / matikan tautan undangan grup privat (Admin/Creator) |
| `GET` | `/api/invites/{token}` | Pratinjau grup undangan (login) |
| `POST` | `/api/invites/{token}/join` | Ajukan gabung lewat tautan undangan |
| `DELETE` | `/api/invites/{token}/request` | Batalkan pengajuan sendiri |

Pada `PATCH` kebijakan grup, field tingkat atas yang dihilangkan atau bernilai `null` mempertahankan pengaturan lama. Objek izin yang dikirim mengganti seluruh set. Flag di dalam objek yang dihilangkan bernilai `false`, dan `slow_mode_seconds` yang dihilangkan bernilai `0`.

---

## 💻📱 5. Antarmuka Pengguna (Web & Mobile)
- **Breadcrumb Header Interaktif**: `↖ [Nama Grup Induk] • Forum • X anggota` (tap untuk navigasi kembali).
- **Collapsible Action Menu (`⋮`)**: Icon-icon sekunder terlipat rapi di layar mobile agar judul room tidak terpotong.
- **Drawer Forum**: `SubGroupListDrawer.tsx` menampilkan daftar topik, badge sisa waktu TTL, dan panel peninjauan izin admin.

---

## 🧭 6. Backlog: Izin Gabung Grup Privat (`grp_`) via Tautan

**Status 14 Nov 2026: backend dan mobile SELESAI di kode (tes saja; mobile butuh build baru)** lewat tautan undangan (aturan 9, `docs/plans/backlog/PRIVATE_GROUP_INVITES.md`). Pengajuan tidak memakai `join-request` dengan ID grup, melainkan token tautan, agar ID `grp_` yang permanen tidak menjadi jalan masuk. Keputusan pratinjau: nama, avatar, jumlah anggota (D2). Sisa: lihat teks notifikasi baru di HP, rilis APK lewat Play. Catatan di bawah adalah keadaan sebelum 14 Nov.

**Status sebelumnya**: Tombol "Bagikan Grup" mobile sudah ada (`GroupInfoScreen.tsx`; publik: semua anggota, privat: admin/creator). Non-anggota yang membuka tautan grup privat `grp_` mendapat 403 + `AuthorizationShield` (buntu, hanya disuruh minta admin menambahkan). `join-request` backend baru berlaku untuk `sub_`.

**Rencana (ditunda)**: non-anggota bisa **Ajukan Gabung** lalu disetujui admin.
- **Backend**: buka `join-request` untuk `grp_` (tenant sama); sesuaikan `join-requests` & `/action`; `GetGroupDetails` mengembalikan pratinjau minimal untuk non-anggota (bukan 403); satu pending per user + rate limit.
- **Mobile**: ganti `AuthorizationShield` dengan alur "Ajukan Gabung" (status menunggu/ditolak); admin meninjau di panel yang sudah ada.
- **Dokumen**: ubah aturan 6 di atas setelah diimplementasi.
- **Keputusan terbuka**: pratinjau privat menampilkan jumlah anggota & deskripsi, atau hanya nama + avatar?
- Deploy backend butuh izin eksplisit pengguna.

## Keputusan Paket A — Forum Completion Loop (18 Oktober 2026)

- Forum berakhir tetap tampil di daftar grup dan dapat dibuka anggota forum untuk membaca riwayat. Daftar tidak memberikan akses baru kepada non-anggota; join ke forum berakhir tetap ditolak. Forum Saya tetap memakai akses forum yang sudah ada.
- Pengiriman pesan baru melalui WS dan forward ke forum berakhir tetap ditolak backend. **Edit, hapus, dan reaksi dipertahankan sesuai perilaku yang ada**; perlu keputusan bisnis lanjutan sebelum memperluas pengunciannya. Istilah read-only pada sesi ini menjelaskan larangan pesan baru/forward, bukan perubahan seluruh operasi pesan lama.
- Paket A sudah di-commit ke dev, digabung ke main, dan main dipush. APK pengguna 1.39.1 build 70 lulus uji akses riwayat/read-only dari Forum Saya serta daftar forum di Info Grup. Uji notifikasi Memori nyata ditunda pengguna. Berikutnya Paket B; deploy dan build APK/AAB hanya dikerjakan pengguna.

## Forum Completion Loop — Paket B (18 Oktober 2026)

Forum Saya menambah lifecycle Memori melalui satu query join tenant/grup/forum, dengan membership topik dan induk serta batas 300 tetap berlaku. Izin review memakai `parent_role` admin/creator, bukan role forum. Badge mobile menghitung draf yang dapat ditinjau dalam daftar ini. Tidak mengubah aturan mutasi forum berakhir.

Hasil tes dan batas verifikasi: [rencana Forum Completion Loop](../plans/archived/28-10-2026-backlog-selesai/FORUM_COMPLETION_LOOP.md). Paket B belum diuji di perangkat; uji notifikasi nyata Paket A tetap ditunda pengguna. Deploy/APK dilakukan pengguna; tidak ada perubahan versi atau data produksi.

## Forum Completion Loop — Paket C (19 Oktober 2026, lokal)

`GET /api/messages?room_id=sub_…&message_id=…` memperluas history untuk konteks sumber: maksimal 20 pesan sebelum/sesudah + anchor, berurutan waktu/ID. SQL memeriksa pasangan room/message, tenant user/forum/induk, membership forum dan induk, cutoff history viewer, serta penghapusan viewer/semua. Memori tidak memberikan akses tambahan ke forum privat. Forum berakhir tetap readable; aturan mutasi lama dipertahankan.

Detail/review Memori mobile/web menyediakan **Lihat Pesan Asli**, navigasi forum, scroll/highlight sementara, serta galat sumber tidak tersedia atau coba lagi manual untuk gangguan jaringan. Jendela konteks terpisah dari cache history terbaru; request dibatalkan saat target/sesi berganti dan hasil terlambat diabaikan. Web memakai lifecycle Forum Saya, istilah yang sama, dan gate `memory_enabled`; deep link/notifikasi A dan lifecycle/badge B dipertahankan.

Tes otomatis lulus; Paket C belum diuji di APK/browser interaktif/E2E atau PostgreSQL produksi. Deploy backend/frontend dan APK baru dilakukan pengguna. Rincian kontrak, tes, dan batas verifikasi: [rencana Forum Completion Loop](../plans/archived/28-10-2026-backlog-selesai/FORUM_COMPLETION_LOOP.md#paket-c--implementasi-lokal-19-oktober-2026). Catatan “Paket B belum diuji di perangkat” di entri historis sebelumnya sudah digantikan oleh hasil HP B pada akhir rencana; badge >0/review B dan notifikasi nyata A tetap belum terverifikasi.

## Paket & batas forum (monetisasi, 21 Oktober 2026)

Rencana lengkap, keputusan, dan hasil uji: [`docs/plans/backlog/FORUM_MONETIZATION_PLAN.md`](../plans/backlog/FORUM_MONETIZATION_PLAN.md).

- **Paket:** `free` (1 forum aktif, hanya 7 hari, 2 ringkasan AI/bulan) dan `pro` (5 forum aktif, 7 atau 30 hari, 20 ringkasan AI/bulan). Angka ada di `internal/entitlement/plan.go`; baris per user di tabel `user_entitlements` (`plan`, `status`, `valid_until`, `source` = `manual`/`grandfather`). Tanpa baris, dicabut, atau `valid_until` lewat = Gratis. Riwayat perubahan di `entitlement_events` (append-only).
- **Penegakan di backend, di dalam transaksi pembuatan forum** (`SQLGroupStore.CreateSubGroupWithContext` → `enforceForumLimit`): durasi harus termasuk paket dan jumlah forum aktif milik pembuat (`created_by`) belum mencapai batas. Postgres memakai advisory lock per `(tenant, user)`, SQLite memakai mutex proses. UI hanya informatif.
- **Forum aktif** = `status = 'active'` DAN belum lewat `expires_at` (jeda worker TTL ±15 menit tidak menahan pembuatan forum baru). Dihitung per pembuat di seluruh grup, bukan per grup.
- **Penolakan:** HTTP 403 dengan `code` `forum_limit_reached` (`plan`, `limit`, `active`) atau `duration_not_in_plan`. Teks pesan netral; tidak mengajak membayar.
- **Sakelar env (default MATI):** `FORUM_LIMITS_ENABLED=true` (batas forum + durasi) dan `MEMORY_QUOTA_ENABLED=true` (kuota AI, lihat [`AI_MEMORY.md`](AI_MEMORY.md)). Hanya tenant `default`.
- **Downgrade:** tidak menghapus apa pun. Forum aktif berjalan sampai selesai; hanya pembuatan baru dan ringkasan AI berikutnya yang mengikuti paket Gratis.
- **Admin (khusus `wuzz_admin`):** `GET/POST /api/admin/entitlements` (cari akun, beri Pro N hari, cabut) dan `POST /api/admin/entitlements/grandfather` (pratinjau lalu terapkan Pro sementara untuk admin/pembuat grup yang sudah ada; terapkan wajib `confirm` + `expected_eligible`). UI: `/admin/plans`.

---

## 🖼️ 7. Ganti & Hapus Foto Grup (`PATCH /api/groups/{id}`)

- **Kompatibilitas APK Lama:** Mengirim `avatar_url: ""` tanpa `remove_avatar: true` **wajib mempertahankan avatar lama** (`TestUpdateGroupInfoKeepsAvatarWhenOmitted`). Penghapusan foto hanya terjadi bila `remove_avatar: true` (ditolak `400 avatar_conflict` jika dikirim bersama `avatar_url` non-kosong).
- **Mode Avatar-Only:** `PATCH /api/groups/{id}` dengan `title` kosong, `description` tidak dikirim, `is_public == nil`, `group_username == nil`, dan (`avatar_url != ""` atau `remove_avatar: true`) hanya memperbarui `avatar_url` & `updated_at` tanpa menyentuh `title`/`description`.
- **RBAC & Ruang Lingkup:** Khusus grup induk (`grp_`); mutasi avatar pada forum `sub_` ditolak `400 avatar_main_group_only`. Creator selalu boleh; Admin wajib memiliki izin efektif `edit_info == true` (`403` jika dicabut). Grup `pending_deletion` ditolak `409`.
- **Keamanan & Pembersihan R2:** Saat R2 aktif, `R2GroupAvatarVerifier` memvalidasi origin R2 (`OwnsURL`), kepemilikan tiket `upload_tickets` (actor + tenant sama, `purpose` `"avatar"` atau `""`), dan 512 byte pertama magic bytes gambar statis. `MediaReleaser` melepas `oldAvatar` saat diganti maupun saat `remove_avatar: true`.
- **Real-Time Sync:** Avatar-only update mengirim pesan sistem `"<Actor> mengubah foto grup."` / `"<Actor> menghapus foto grup."` serta event WS terstruktur `group_info_updated` (`{ group_id, title, avatar_url }`) untuk patch in-memory klien tanpa HTTP storm.

