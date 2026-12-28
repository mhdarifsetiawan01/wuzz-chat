# Implementation Plan — Official WuzzChat Announcements Tab & Admin CMS

> **Panduan Eksekusi untuk Model Pelaksana:**
> Kerjakan berurutan dari **Task 1 sampai Task 9**. Setiap task dibatasi **2–5 file** agar fokus, mudah diuji, dan tidak merusak bagian lain. Jalankan perintah verifikasi di setiap **Checkpoint** sebelum lanjut ke task berikutnya.

---

## Kontrak Data Inti (Single Source of Truth)

### 1. Schema JSON `feed_posts.metadata` untuk `post_type = "announcement"`
Disimpan di kolom `feed_posts.metadata` eksisting (**tanpa `ALTER TABLE`**), batas keras ukuran JSON: **maks 16.384 byte (16 KB)**.

```json
{
  "version": 1,
  "title": "WuzzChat v1.56 — Tab Resmi & Obrolan Suara",
  "category": "release",
  "comments_enabled": true,
  "cta": {
    "label": "Update Aplikasi",
    "url": "https://play.google.com/store/apps/details?id=com.wuzzchat.mobile"
  },
  "media_kind": "youtube",
  "video_url": "",
  "video_thumb_url": "",
  "youtube_id": "dQw4w9WgXcQ",
  "push_sent_at": "2026-12-28T07:00:00Z",
  "edited_by": "u_admin_uuid",
  "edited_by_username": "semantic"
}
```

**Aturan Validasi Server (WAJIB ditegakkan di backend, JANGAN hanya di client):**
- `category`: allowlist ketat `release` | `event` | `maintenance` | `info` (default `info`).
- `title`: opsional, trim, strip karakter kontrol (`< 0x20` dan `0x7f`), maks **140 rune**.
- `content`: wajib tidak kosong, strip karakter kontrol kecuali `\n`, untuk `announcement` maks **4.000 rune** (untuk `standard` tetap **1.000 rune**).
- `comments_enabled`: boolean (default `true` bila tidak diset). **Wajib dicek di `FeedService.CreateComment`!**
- `cta`: opsional. Jika diisi, `label` wajib (1–40 rune) dan `url` wajib valid `https://` (`url.Parse`, `Scheme == "https"`, `Host != ""`, `User == nil`, maks 1024 byte, tolak `http:`, `javascript:`, `data:`, `file:`, `intent:`).
- `media_kind`: allowlist ketat `none` | `images` | `video` | `youtube` (saling eksklusif):
  - `none`: `media_urls` kosong, `video_url=""`, `youtube_id=""`.
  - `images`: `media_urls` berisi 1..4 URL gambar R2 terverifikasi magic bytes (`VerifyFeedImage`); `video_url=""`, `youtube_id=""`.
  - `video`: `media_urls` kosong, `youtube_id=""`, `video_url` wajib URL R2/lokal berekstensi `.mp4`/`.webm`/`.mov` dan lulus `VerifyFeedVideo` (magic bytes ISO BMFF `ftyp` atau WebM `1A 45 DF A3`), `video_thumb_url` opsional (R2 gambar terverifikasi).
  - `youtube`: `media_urls` kosong, `video_url=""`, input `youtube_url` / `youtube_id` diparse ketat dari host allowlist (`youtube.com`, `www.youtube.com`, `m.youtube.com`, `youtu.be`, `music.youtube.com`) menjadi ID **11 karakter** regex `^[A-Za-z0-9_-]{11}$`. Hanya `youtube_id` yang disimpan!

### 2. Identitas Publik vs Audit Internal
- **Di Database (`feed_posts.user_id`)**: Tetap menyimpan UUID asli `wuzz_admin` pembuat (dan `metadata.edited_by` menyimpan pengedit terakhir).
- **Di Endpoint Publik (`/api/feed*`)**: Setiap post dengan `post_type == "announcement"` WAJIB melewati `MaskOfficialAuthor(post)`:
  - `post.UserID = "wuzzchat_official"`
  - `post.Author = FeedAuthor{ID: "wuzzchat_official", Username: "wuzzchat", DisplayName: "WuzzChat Official", AvatarURL: "", Role: "wuzz_official", IsVerified: true}`
  - **Hasil keamanan:** UUID, username, nama, dan avatar pribadi admin TIDAK pernah bocor ke klien publik!
- **Di Endpoint Admin (`/api/admin/announcements*`)**: Mengembalikan `AdminAnnouncementItem` berisi `post` (tampilan publik) + `created_by: { id, username, display_name }` + `edited_by_username`.

### 3. Pemisahan Tab & Indikator Unread Nol-Request-Ekstra
- `GET /api/feed?tab=latest` ➔ `WHERE tenant_id = ? AND post_type != 'announcement'`
- `GET /api/feed?tab=explore` ➔ `WHERE tenant_id = ? AND post_type != 'announcement'`
- `GET /api/feed?tab=official` ➔ `WHERE tenant_id = ? AND post_type = 'announcement'` (`ORDER BY is_pinned DESC, created_at DESC`)
- `FeedTimelineResponse` menambah field opsional `latest_official_at?: string` (RFC3339Nano dari `MAX(created_at)` post `announcement`, menggunakan composite index baru). Mobile membandingkan dengan timestamp lokal tersimpan di `mobile/src/services/sqliteStorage.ts` (key `feed_official_seen_at_<userId>`) — 0 request tambahan & 100% kompatibel dengan APK lama.

---

## Rincian Tugas Atomik

### Task 1 — Backend Domain: `official.go`, Masking Author, Validation & Comment Lock
- **Estimasi**: 4 file
- **Target Files**:
  1. `backend/internal/feed/official.go` *(BARU)*
  2. `backend/internal/feed/entity.go`
  3. `backend/internal/feed/repository.go`
  4. `backend/internal/feed/service.go`
- **Spesifikasi Exact**:
  - Di `entity.go`:
    - Tambah error sentinel:
      - `ErrCommentsDisabled = errors.New("komentar dinonaktifkan untuk pengumuman ini")`
      - `ErrInvalidOfficialPayload = errors.New("payload pengumuman resmi tidak valid")`
      - `ErrInvalidVideoURL = errors.New("lampiran video tidak valid: hanya MP4/WebM/MOV yang diizinkan")`
      - `ErrInvalidYouTubeURL = errors.New("tautan YouTube tidak valid")`
    - Tambah konstanta `SystemRoleWuzzOfficial = "wuzz_official"`, `OfficialAuthorID = "wuzzchat_official"`, `OfficialAuthorUsername = "wuzzchat"`, `OfficialAuthorDisplayName = "WuzzChat Official"`.
    - Tambah field opsional `LatestOfficialAt string` (`json:"latest_official_at,omitempty"`) di `FeedTimelineResponse`.
  - Di `official.go` *(BARU)*:
    - Definisikan struct:
      ```go
      type OfficialCTA struct {
          Label string `json:"label"`
          URL   string `json:"url"`
      }
      type OfficialPostMetadata struct {
          Version          int          `json:"version"`
          Title            string       `json:"title,omitempty"`
          Category         string       `json:"category"` // release|event|maintenance|info
          CommentsEnabled  bool         `json:"comments_enabled"`
          CTA              *OfficialCTA `json:"cta,omitempty"`
          MediaKind        string       `json:"media_kind"` // none|images|video|youtube
          VideoURL         string       `json:"video_url,omitempty"`
          VideoThumbURL    string       `json:"video_thumb_url,omitempty"`
          YouTubeID        string       `json:"youtube_id,omitempty"`
          PushSentAt       string       `json:"push_sent_at,omitempty"`
          EditedBy         string       `json:"edited_by,omitempty"`
          EditedByUsername string       `json:"edited_by_username,omitempty"`
      }
      type UpsertOfficialInput struct {
          Title           string       `json:"title"`
          Category        string       `json:"category"`
          Content         string       `json:"content"`
          IsPinned        bool         `json:"is_pinned"`
          CommentsEnabled *bool        `json:"comments_enabled,omitempty"`
          CTA             *OfficialCTA `json:"cta,omitempty"`
          MediaKind       string       `json:"media_kind"`
          MediaURLs       []string     `json:"media_urls,omitempty"`
          VideoURL        string       `json:"video_url,omitempty"`
          VideoThumbURL   string       `json:"video_thumb_url,omitempty"`
          YouTubeURL      string       `json:"youtube_url,omitempty"`
          YouTubeID       string       `json:"youtube_id,omitempty"`
          SendPush        bool         `json:"send_push,omitempty"`
      }
      ```
    - Implementasikan fungsi murni:
      - `ExtractYouTubeID(raw string) (string, bool)` (dukung `youtu.be/<id>`, `youtube.com/watch?v=<id>`, `youtube.com/shorts/<id>`, `youtube.com/embed/<id>`, atau ID 11-char langsung; tolak host lain/karakter ilegal).
      - `ValidateOfficialCTA(cta *OfficialCTA) (*OfficialCTA, error)` (ketat `https://`, non-empty host, `User == nil`, label 1..40 rune).
      - `ParseOfficialMetadata(raw json.RawMessage) OfficialPostMetadata` (default aman: `Category: "info"`, `CommentsEnabled: true`, `MediaKind: "none"`).
      - `MaskOfficialAuthor(post *FeedPost)` (timpa `UserID` & `Author` menjadi `"WuzzChat Official"` saat `post.PostType == PostTypeAnnouncement`).
      - `CollectPostMediaURLs(post *FeedPost) []string` (kumpulkan `MediaURLs` + `VideoURL` + `VideoThumbURL` dari metadata agar `MediaReleaser` melepas video/thumb saat edit/hapus!).
  - Di `repository.go`:
    - Tambah method di `FeedRepository`:
      - `UpdatePost(ctx context.Context, post *FeedPost) error`
      - `LatestOfficialPostAt(ctx context.Context, tenantID string) (time.Time, error)`
  - Di `service.go`:
    - Tambah optional interface `FeedVideoVerifier`:
      ```go
      type FeedVideoVerifier interface {
          VerifyFeedVideo(ctx context.Context, mediaURL string) (valid bool, err error)
      }
      ```
      dan `SetVideoVerifier(v FeedVideoVerifier)`.
    - Di `GetPostByID` dan `ListTimeline`: panggil `MaskOfficialAuthor(p)` untuk setiap post `announcement`; di `ListTimeline` isi `LatestOfficialAt` dari `s.repo.LatestOfficialPostAt(ctx, tenantID)`.
    - Di `CreateComment`: ambil post via `s.repo.GetPostByID`; jika `post.PostType == PostTypeAnnouncement` dan `!ParseOfficialMetadata(post.Metadata).CommentsEnabled`, kembalikan `ErrCommentsDisabled`.
    - Tambah method khusus admin di `FeedService`:
      - `CreateOfficialPost(ctx, tenantID, adminUserID, adminUsername string, in UpsertOfficialInput) (*FeedPost, error)`
      - `UpdateOfficialPost(ctx, tenantID, postID, adminUserID, adminUsername string, in UpsertOfficialInput) (*FeedPost, error)` (validasi post ada & `PostType == PostTypeAnnouncement`; lepas media lama yang sudah tidak dipakai lewat `s.releaser.Release(...)` setelah update berhasil!)
      - `SetOfficialPin(ctx, tenantID, postID, adminUserID, adminUsername string, pinned bool) (*FeedPost, error)`
      - `MarkOfficialPushSent(ctx, tenantID, postID string, sentAt time.Time) error`
      - `ListOfficialAdmin(ctx, tenantID, beforeStr string, limit int) (*FeedTimelineResponse, error)` (mengembalikan post **tanpa** masking `UserID`/`Author` sehingga admin melihat siapa pembuatnya).
    - Di `DeletePost`: gunakan `CollectPostMediaURLs(post)` saat memanggil `s.releaser.Release(...)` agar video MP4 + thumbnail ikut dibersihkan saat pengumuman dihapus.
    - Di `CreatePost` (jalur publik `/api/feed`): pastikan `callerSystemRole != SystemRoleWuzzAdmin` tetap hanya bisa `standard` (1.000 rune, gambar saja).
- **Acceptance Criteria**:
  - `ExtractYouTubeID` menolak `javascript:`, `http://evil.com`, ID 10/12 karakter, path traversal.
  - `CreateComment` mengembalikan `ErrCommentsDisabled` bila `comments_enabled: false`.
  - `MaskOfficialAuthor` memastikan tidak ada UUID/username/avatar admin di output `/api/feed`.
- **Verification**: `cd backend && go test ./internal/feed/...` (update `mockFeedRepository` di `service_test.go` untuk 2 method baru!).

---

### Task 2 — Backend SQL Repository, Composite Index & Video Magic-Byte Verifier
- **Estimasi**: 4 file
- **Target Files**:
  1. `backend/internal/store/sql.go`
  2. `backend/internal/feed/infra/sql_repository.go`
  3. `backend/internal/api/upload_security.go`
  4. `backend/internal/api/feed_media_verifier.go`
- **Spesifikasi Exact**:
  - Di `backend/internal/store/sql.go`:
    - Tambah 1 index aditif (SQLite & PostgreSQL, **tanpa `ALTER TABLE`**):
      `CREATE INDEX IF NOT EXISTS idx_feed_posts_tenant_type_created ON feed_posts(tenant_id, post_type, is_pinned DESC, created_at DESC);`
  - Di `backend/internal/feed/infra/sql_repository.go`:
    - Update `ListTimeline` untuk 3 tab (dukungan penuh SQLite `?` & PostgreSQL `$1`):
      - `tab == "explore"`: tambahkan `AND p.post_type != 'announcement'`.
      - `tab == "official"`: tambahkan `AND p.post_type = 'announcement'` (urut `ORDER BY p.is_pinned DESC, p.created_at DESC`, dukung cursor `before`).
      - Default (`tab == "latest"`): tambahkan `AND p.post_type != 'announcement'` (urut `ORDER BY p.is_pinned DESC, p.created_at DESC`, dukung cursor `before`).
      - *(Catatan penting untuk cursor pagination pada tab `official` dengan pinned posts: karena pinned posts umumnya < 5, saat `before` tidak kosong, pastikan `AND p.is_pinned = FALSE AND p.created_at < $3` agar pinned post di halaman 1 tidak terduplikasi di halaman 2!)*
    - Implementasikan `UpdatePost(ctx, post)` (update `content, media_urls, is_pinned, metadata, updated_at` dengan `WHERE tenant_id = ? AND id = ? AND post_type = 'announcement'`, cek `RowsAffected() == 0` ➔ `feed.ErrPostNotFound`).
    - Implementasikan `LatestOfficialPostAt(ctx, tenantID)` (`SELECT MAX(created_at) FROM feed_posts WHERE tenant_id = ? AND post_type = 'announcement'`, tangani `sql.NullTime` / string SQLite dengan aman).
  - Di `backend/internal/api/upload_security.go`:
    - Tambah fungsi `ValidateFeedVideoMagicBytes(ext string, head []byte) bool`:
      - Allowlist ekstensi: `.mp4`, `.mov`, `.webm`.
      - `.mp4` / `.mov`: cek `len(head) >= 12 && string(head[4:8]) == "ftyp"` (tolak brand gambar `heic`/`mif1`/`avif`).
      - `.webm`: cek `len(head) >= 4 && head[0] == 0x1A && head[1] == 0x45 && head[2] == 0xDF && head[3] == 0xA3`.
  - Di `backend/internal/api/feed_media_verifier.go`:
    - Tambah method `VerifyFeedVideo(ctx context.Context, mediaURL string) (bool, error)` pada `R2FeedMediaVerifier` (sama persis dengan `VerifyFeedImage`: cek `v.r2.OwnsURL`, baca 512 byte pertama, panggil `ValidateFeedVideoMagicBytes(ext, head)`).
- **Acceptance Criteria**:
  - `tab=latest` & `tab=explore` tidak lagi mengembalikan `announcement`.
  - `tab=official` hanya mengembalikan `announcement`, pinned di atas, tanpa duplikasi pada halaman berikutnya.
  - `VerifyFeedVideo` menolak file HTML/PNG yang diganti nama jadi `.mp4`.
- **Verification**: `cd backend && go test -v ./internal/feed/... ./internal/api/...`

---

### Task 3 — Backend Admin Announcements API, Bounded Broadcast Push & Wiring
- **Estimasi**: 5 file (+ 1 file test baru)
- **Target Files**:
  1. `backend/internal/store/user_store.go`
  2. `backend/internal/push/push.go`
  3. `backend/internal/api/admin_announcements_handler.go` *(BARU)*
  4. `backend/internal/api/feed_handler.go` (tangani `ErrCommentsDisabled` ➔ `403` di `createComment`)
  5. `backend/internal/app/wire.go` & `backend/internal/app/router.go`
  6. `backend/internal/api/admin_announcements_handler_test.go` *(BARU)*
- **Spesifikasi Exact**:
  - Di `backend/internal/store/user_store.go`:
    - Tambah method pada `SQLUserStore` (dan optional interface di `push.go` agar tidak mematahkan mock test lama!):
      `ListPushSubscriberUserIDs(tenantID string, limit, offset int) ([]string, error)`
      Query: `SELECT DISTINCT ps.user_id FROM push_subscriptions ps JOIN users u ON u.id = ps.user_id WHERE COALESCE(u.tenant_id, 'default') = ? ORDER BY ps.user_id ASC LIMIT ? OFFSET ?`
  - Di `backend/internal/push/push.go`:
    - Tambah method `BroadcastOfficialAnnouncement(tenantID, postID, title, body string)`:
      - Jalankan dalam goroutine dengan `recover()`.
      - Loop batch `limit = 200`, `offset = 0, 200, ...` (maks 50.000 safety cap) membaca via optional interface `ListPushSubscriberUserIDs`.
      - **WAJIB:** Panggil `us.GetPushSubscriptionsForRecipients(s.allowedRecipients(batch))` — **JANGAN lewati `s.allowedRecipients(...)`** (dikunci oleh `recipient_filter_test.go`!).
      - Kirim dengan bounded semaphore channel `sem := make(chan struct{}, 16)` (maks 16 worker paralel, timeout per batch 15 detik).
      - Payload FCM & Web Push:
        - `Title`: `"WuzzChat Official"` (atau `"📢 " + title` jika judul pendek)
        - `Body`: ringkasan maks 140 rune tanpa simbol markdown (`**`, `*`)
        - `Tag`: `"official-feed-" + postID`
        - `Data`: `{"type": "feed_official", "post_id": postID, "sender_nickname": "WuzzChat Official", "url": "/chat"}`
  - Di `backend/internal/api/admin_announcements_handler.go` *(BARU)*:
    - Guard ketat di pintu masuk (meniru `admin_voice_handler.go`):
      - `auth.GetUserFromContext` (401)
      - `claims.TenantID == "" || claims.TenantID == "default"` (404 untuk tenant non-default)
      - `store.IsAdmin(claims.SystemRole)` (403 untuk user biasa & `wuzz_moderator`)
      - `http.MaxBytesReader(w, r.Body, 64*1024)` pada semua body JSON.
    - Endpoint:
      - `GET /api/admin/announcements?before=&limit=`: daftar pengumuman resmi (termasuk info internal `created_by` & `edited_by_username`).
      - `POST /api/admin/announcements`: buat pengumuman baru. Jika `input.SendPush == true`, cek rate limit push (maks 5x/jam) lalu panggil `pushService.BroadcastOfficialAnnouncement` & tandai `push_sent_at`.
      - `PATCH` / `PUT /api/admin/announcements/{id}`: edit pengumuman (judul, kategori, konten, media, CTA, pin, comments_enabled). Jika `input.SendPush == true` dan `push_sent_at == ""` (belum pernah kirim push untuk post ini), kirim push sekali saja; jika sudah pernah dikirim, tolak resend duplikat (`409 push_already_sent`) atau abaikan aman.
      - `POST /api/admin/announcements/{id}/pin`: toggle pin cepat (`{ "is_pinned": boolean }`).
      - `DELETE /api/admin/announcements/{id}`: hapus pengumuman + lepas media R2.
  - Di `backend/internal/api/feed_handler.go`:
    - Di `createComment`: map `errors.Is(err, feed.ErrCommentsDisabled)` ➔ HTTP `403` (`"Komentar dinonaktifkan untuk pengumuman ini"`).
  - Di `backend/internal/app/wire.go` & `router.go`:
    - Pasang `feedService.SetVideoVerifier(feedVerifier)` saat R2 aktif.
    - Inisialisasi `app.AdminAnnouncementsHandler` dan daftarkan rute `/api/admin/announcements` dan `/api/admin/announcements/` di `router.go` dibungkus `auth.RequireJWT` + `withCORS` + rate limiter.
  - **Tests (`admin_announcements_handler_test.go`)**:
    - Uji 403 untuk `user` & `wuzz_moderator`, 404 untuk non-default tenant, 201 create (images, video, youtube), 200 edit & release old media, 200 pin/unpin, 200 delete, 403 comment saat `comments_enabled=false`, 400 untuk CTA `javascript:` / YouTube host palsu, serta verifikasi masking `"WuzzChat Official"` di `GET /api/feed?tab=official` dan pemisahan dari `tab=latest`.
- **CHECKPOINT 1**:
  ```bash
  cd backend && go vet ./... && go test -count=1 ./internal/feed/... ./internal/push/... ./internal/api/...
  ```

---

### Task 4 — Web Admin Foundation: API Client, 4 Preset Template & Safe Markdown Parser
- **Estimasi**: 3 file
- **Target Files**:
  1. `frontend/lib/officialMarkdown.ts` *(BARU)*
  2. `frontend/lib/adminAnnouncements.ts` *(BARU)*
  3. `frontend/scripts/test/admin-announcements.cjs` *(BARU)*
- **Spesifikasi Exact**:
  - Di `frontend/lib/officialMarkdown.ts`:
    - Pure tokenizer yang mengubah string teks kaya ringan menjadi array blok terstruktur:
      - `heading` (baris diawali `## ` atau `### `)
      - `bullet` (baris diawali `- ` atau `• `)
      - `numbered` (baris diawali `1. `, `2. `, dst.)
      - `paragraph`
      - Inline spans di dalam tiap blok: `text`, `bold` (`**...**`), `italic` (`*...*`).
    - **ZERO HTML parsing / ZERO `dangerouslySetInnerHTML`** — 100% aman dari XSS!
    - Tambah `extractYouTubeId(raw: string): string | null` (identik dengan aturan backend) dan `stripMarkdownForSnippet(raw: string): string`.
  - Di `frontend/lib/adminAnnouncements.ts`:
    - Tipe `OfficialCategory = 'release' | 'event' | 'maintenance' | 'info'`, `OfficialMediaKind = 'none' | 'images' | 'video' | 'youtube'`, `AdminAnnouncementItem`, `UpsertAnnouncementPayload`.
    - `ANNOUNCEMENT_TEMPLATES` (4 preset siap klik):
      1. `release`: Rilis Versi Baru (judul, *Apa yang Baru*, *Perbaikan*, CTA Update)
      2. `event`: Event & Komunitas (judul, jadwal/hadiah, cara ikut, CTA Daftar)
      3. `maintenance`: Pemeliharaan Sistem (waktu, dampak, estimasi selesai, `comments_enabled: false`)
      4. `info`: Pengumuman Bebas (kosong)
    - API helpers memakai `adminFetch`: `listAdminAnnouncements`, `createAdminAnnouncement`, `updateAdminAnnouncement`, `pinAdminAnnouncement`, `deleteAdminAnnouncement`.
    - Media upload helper `uploadAnnouncementMedia(file: File, kind: 'image' | 'video')`: memakai `/api/media/presign?purpose=feed` (gambar) atau `/api/media/presign?purpose=video` (video MP4/WebM) dengan token `getAdminToken()` + fallback `/api/media/upload`, progress callback, dan validasi ukuran client-side (gambar ≤ 10 MB, video ≤ 50 MB).
  - Unit test `frontend/scripts/test/admin-announcements.cjs`: uji tokenizer markdown (termasuk payload XSS `<script>alert(1)</script>` harus tetap teks literal), `extractYouTubeId` (valid & malicious URLs), dan ke-4 preset template.
- **Verification**: `cd frontend && node scripts/test/admin-announcements.cjs && npx tsc --noEmit`

---

### Task 5 — Web Admin UI: Halaman `/admin/announcements` (Editor, Live Preview, List & Sidebar)
- **Estimasi**: 5 file
- **Target Files**:
  1. `frontend/app/admin/AdminShell.tsx` (tambah nav item `Pengumuman Resmi` di grup `Layanan & Monetisasi`, `adminOnly: true`, dan judul di `resolvePageTitle`)
  2. `frontend/app/admin/announcements/AnnouncementPreview.tsx` *(BARU)*
  3. `frontend/app/admin/announcements/AnnouncementEditor.tsx` *(BARU)*
  4. `frontend/app/admin/announcements/AnnouncementList.tsx` *(BARU)*
  5. `frontend/app/admin/announcements/page.tsx` *(BARU)*
- **Spesifikasi Exact**:
  - `AnnouncementPreview.tsx`:
    - Merender pratinjau kartu persis seperti tampilan user di Mobile: header `"WuzzChat Official"` + badge verifikasi + pill kategori (`Release` / `Event` / `Maintenance` / `Info`), judul tebal, teks dari `officialMarkdown.ts` (React nodes murni), grid gambar / `<video controls playsInline>` / `<iframe>` `youtube-nocookie.com/embed/<id>` (`sandbox="allow-scripts allow-same-origin allow-presentation"`), tombol CTA, serta badge status komentar (aktif/terkunci).
  - `AnnouncementEditor.tsx`:
    - Mode Buat Baru & Mode Edit (terisi otomatis dari item yang dipilih + tombol *Batal Edit*).
    - Baris 4 tombol preset Template (*Release*, *Event*, *Maintenance*, *Bebas*).
    - Toolbar format teks cepat di atas textarea: **B** (`**teks**`), *I* (`*teks*`), `• Daftar`, `1. Nomor`, `## Subjudul` + penghitung karakter (`0 / 4000`).
    - Pemilih media tab-radio (`Tanpa Media` | `Gambar (maks 4)` | `Upload Video MP4` | `Embed YouTube`) dengan pratinjau langsung dan tombol hapus media.
    - Input opsional CTA (`Label Tombol` + `URL https://...`).
    - Toggle: **Sematkan di Atas (Pin)**, **Izinkan Komentar** (default ON), dan **Kirim Push Notifikasi (FCM)** (default OFF; disabled jika sudah `push_sent_at` pada mode edit).
    - Layout 2 kolom di desktop (Editor kiri + Live Preview kanan) & bertumpuk rapi di mobile.
  - `AnnouncementList.tsx`:
    - Daftar pengumuman resmi dengan filter kategori, badge Pin, statistik Like & Komentar, info audit (`Dibuat oleh @...`, `Terakhir diedit oleh @...`), serta tombol aksi **Edit**, **Pin/Unpin**, dan **Hapus** (dengan dialog konfirmasi).
- **CHECKPOINT 2**:
  ```bash
  cd frontend && node scripts/test/admin-announcements.cjs && npx tsc --noEmit && npm run build
  ```

---

### Task 6 — Mobile Foundation: `react-native-webview`, Types, Pure Helpers & Unit Tests
- **Estimasi**: 5 file
- **Target Files**:
  1. `mobile/package.json` (tambah `react-native-webview` versi kompatibel Expo SDK 57 via `npx expo install react-native-webview` — JANGAN ubah permission sensitif)
  2. `mobile/src/api/types.ts` (ubah `FeedTabKey = 'latest' | 'explore' | 'official'`, tambah `latest_official_at?: string` di `FeedTimelineResponse`)
  3. `mobile/src/utils/officialAnnouncement.ts` *(BARU)*
  4. `mobile/src/services/notificationTarget.ts` (tambah target `{ type: 'feed_official', postId: string | null }` untuk `data.type === 'feed_official'`)
  5. `mobile/scripts/test/official-announcement.test.js` *(BARU)*
- **Spesifikasi Exact**:
  - Di `mobile/src/utils/officialAnnouncement.ts`:
    - `isOfficialPost(post)`: `post.post_type === 'announcement' || post.author?.role === 'wuzz_official'`.
    - `parseOfficialPostMetadata(metadata)`: kembalikan objek ter-normalisasi (`title`, `category`, `commentsEnabled`, `cta`, `mediaKind`, `videoUrl`, `videoThumbUrl`, `youtubeId`).
    - `parseRichAnnouncementBlocks(content)`: parser ringan identik dengan `officialMarkdown.ts` (heading, bullet, numbered, paragraph, bold, italic — murni teks, 0 HTML).
    - `buildYouTubeThumbnailUrl(youtubeId)`: validasi ulang `^[A-Za-z0-9_-]{11}$` ➔ `https://i.ytimg.com/vi/${id}/hqdefault.jpg`.
    - `buildYouTubeEmbedUrl(youtubeId)`: validasi ulang `^[A-Za-z0-9_-]{11}$` ➔ `https://www.youtube-nocookie.com/embed/${id}?autoplay=1&rel=0&modestbranding=1&playsinline=1`.
    - `isAllowedYouTubeWebViewUrl(url, youtubeId)`: hanya mengizinkan URL embed `youtube-nocookie.com` / `youtube.com` / `googlevideo.com` yang sah (blokir navigasi keluar ke domain acak/skema non-https!).
    - `hasUnreadOfficialAnnouncement(latestOfficialAt?: string, lastSeenAt?: string | null): boolean`.
  - Unit test `mobile/scripts/test/official-announcement.test.js`: uji seluruh fungsi murni di atas + cek `notification-target.test.js` tetap lulus & tambah kasus `feed_official`.
- **Verification**: `cd mobile && npx tsc --noEmit && npm run test:unit`

---

### Task 7 — Mobile Modular Components: `RichAnnouncementText`, `OfficialMediaPlayer`, `OfficialPostCard`
- **Estimasi**: 4 file *(semua modular < 250 baris per file!)*
- **Target Files**:
  1. `mobile/src/components/feed/RichAnnouncementText.tsx` *(BARU)*
  2. `mobile/src/components/feed/OfficialMediaPlayer.tsx` *(BARU)*
  3. `mobile/src/components/feed/OfficialPostCard.tsx` *(BARU)*
  4. `mobile/src/i18n/locales/en/feed.ts` & `mobile/src/i18n/locales/id/feed.ts`
- **Spesifikasi Exact**:
  - `RichAnnouncementText.tsx`:
    - Merender hasil `parseRichAnnouncementBlocks(content)` dengan tipografi rapi (`lineHeight: 22`, heading bold, bullet indent, numbered list, inline bold/italic, mendukung `maxLines`/expand *"Baca selengkapnya"* jika panjang > 6 blok agar scroll Feed tetap nyaman!).
  - `OfficialMediaPlayer.tsx`:
    - Menerima `postId`, `mediaKind`, `mediaUrls`, `videoUrl`, `videoThumbUrl`, `youtubeId`, `isActivePlayer: boolean`, `onActivatePlayer: (postId: string) => void`.
    - **Case `images`**: render komponen `<PostMedia>` eksisting.
    - **Case `video` (MP4/WebM)**:
      - Jika `!isActivePlayer`: tampilkan thumbnail / placeholder gelap rasio 16:9 dengan tombol Play besar (hemat memori & 60fps saat scroll!).
      - Jika `isActivePlayer`: render `VideoView` dari `expo-video` (`nativeControls`, `contentFit="contain"`, auto-pause saat unmount / `isActivePlayer` menjadi `false`).
    - **Case `youtube`**:
      - Jika `!isActivePlayer`: tampilkan `<Image source={{ uri: buildYouTubeThumbnailUrl(youtubeId) }} />` rasio 16:9 + overlay tombol Play merah/aksen + badge kecil `YouTube` (0 WebView aktif saat scroll!).
      - Jika `isActivePlayer`: render `<WebView>` dengan `source={{ uri: buildYouTubeEmbedUrl(youtubeId) }}`, `allowsInlineMediaPlayback`, `allowsFullscreenVideo`, `mediaPlaybackRequiresUserAction={false}`, `javaScriptEnabled`, `domStorageEnabled`, `allowFileAccess={false}`, `allowUniversalAccessFromFileURLs={false}`, `mixedContentMode="never"`, `setSupportMultipleWindows={false}`, dan `onShouldStartLoadWithRequest` yang memvalidasi `isAllowedYouTubeWebViewUrl` (jika user klik link eksternal di dalam player, buka via `safeOpenUrl` atau blokir).
  - `OfficialPostCard.tsx`:
    - Header: Avatar logo resmi WuzzChat (`require('../../../assets/icon.png')` / `splash-icon.png`), nama **"WuzzChat Official"** + `<VerifiedBadge />`, timestamp, pill kategori warna aksen (`Release` biru, `Event` ungu, `Maintenance` amber, `Info` emerald) + badge Pin jika `is_pinned`. **TIDAK clickable** ke profil user dan tidak menampilkan tombol Report User/Post.
    - Judul tebal (jika ada), `<RichAnnouncementText />`, `<OfficialMediaPlayer />`, dan tombol CTA (jika `cta` valid ➔ ketuk memanggil `safeOpenUrl(cta.url)` — memenuhi aturan kontras WCAG 2.1 AA!).
    - Footer aksi: Like (aktif), Komentar (jika `commentsEnabled` tampil normal; jika `false` tampil label redup *"Komentar dinonaktifkan"* dengan ikon gembok/info), Share to Chat (aktif).
  - Tambah key i18n ID & EN di `locales/{id,en}/feed.ts` (`feed.tab.official`, `feed.official.name`, `feed.official.cat.*`, `feed.official.commentsDisabled`, `feed.official.readMore`, `feed.official.showLess`, `feed.official.emptyTitle`, `feed.official.emptySubtitle`).
- **Verification**: `cd mobile && npx tsc --noEmit`

---

### Task 8 — Mobile Integration: 3-Tab `FeedContext`, `FeedScreen`, `PostCommentsModal`, `PostReaderScreen`, `SharedPostCard` & Deep Link Notif
- **Estimasi**: 6 file (fokus integrasi tipis — semua UI berat sudah modular di Task 7!)
- **Target Files**:
  1. `mobile/src/context/FeedContext.tsx`
  2. `mobile/src/screens/FeedScreen.tsx`
  3. `mobile/src/components/PostCommentsModal.tsx`
  4. `mobile/src/screens/PostReaderScreen.tsx`
  5. `mobile/src/components/SharedPostCard.tsx`
  6. `mobile/App.tsx` (rute tap notifikasi `feed_official` ➔ navigasi ke tab Feed + `setActiveTab('official')`)
- **Spesifikasi Exact**:
  - `FeedContext.tsx`:
    - Dukung `activeTab === 'official'` (termasuk SQLite SWR cache per tab `official`, `loadMore` cursor pagination).
    - Expose `hasUnreadOfficial: boolean` & `markOfficialSeen: () => void`:
      - Simpan `lastSeenAt` per `userId` di `mobile/src/services/sqliteStorage.ts` (JANGAN import `@react-native-async-storage/async-storage` karena tidak terpasang di `mobile/package.json`!).
      - Saat `revalidateTimeline` menerima `latest_official_at`, hitung `hasUnreadOfficial = hasUnreadOfficialAnnouncement(...)`.
      - Saat `setActiveTab('official')` dipanggil, otomatis panggil `markOfficialSeen()` (titik langsung hilang!).
  - `FeedScreen.tsx`:
    - Tambah tab ke-3 `Resmi` (`official`) di `tabsContainer` lengkap dengan titik indikator kecil saat `hasUnreadOfficial && activeTab !== 'official'`.
    - Kelola state `activeMediaPostId: string | null` (hanya 1 video/YouTube aktif sekaligus; reset ke `null` saat pindah tab atau layar blur via `useFocusEffect`).
    - Di `renderItem`: jika `isOfficialPost(item)` render `<OfficialPostCard ... />`, else render kartu user biasa.
    - Di tab `official`: sembunyikan tombol `+ Create` (karena pengumuman resmi diterbitkan dari Web Admin Dashboard), tampilkan empty state khusus tab Resmi.
    - Di `CreatePostModal.tsx`: (opsional pembersihan ringan) tetap boleh dibiarkan atau sembunyikan opsi `announcement` agar admin konsisten menerbitkan dari Web Admin.
  - `PostCommentsModal.tsx`: jika `commentsEnabled === false` (prop dari `FeedPost`), sembunyikan input komentar dan tampilkan pesan *"Komentar dinonaktifkan untuk pengumuman ini"* (tetap bisa baca komentar lama jika sebelumnya pernah dibuka).
  - `PostReaderScreen.tsx` & `SharedPostCard.tsx`: kenali `isOfficialPost(post)` agar postingan resmi yang dibagikan ke chat tetap tampil sebagai **"WuzzChat Official"** lengkap dengan judul, markdown ringan, dan media/YouTube player!
- **CHECKPOINT 3**:
  ```bash
  cd mobile && npx tsc --noEmit && npm run test:unit
  ```

---

### Task 9 — Full End-to-End Automated Verification, Security Audit & Pre-Confirmation Self-Review
- **Checklist Verifikasi Wajib**:
  1. **Backend**:
     ```bash
     cd backend && go vet ./... && go test -count=1 ./...
     ```
  2. **Frontend Web Admin**:
     ```bash
     cd frontend && node scripts/test/admin-announcements.cjs && npx tsc --noEmit && npm run build
     ```
  3. **Mobile Android**:
     ```bash
     cd mobile && npx tsc --noEmit && npm run test:unit
     ```
  4. **WuzzChat Security Scan**:
     ```bash
     bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
     ```
  5. **Self-Review Audit**:
     - Pastikan 0 raw HTML / `dangerouslySetInnerHTML`.
     - Pastikan tidak ada kebocoran UUID/username admin di payload publik `/api/feed`.
     - Pastikan semua `GetPushSubscriptionsForRecipients` memakai `s.allowedRecipients(...)`.
     - Pastikan tidak ada perubahan skema/migrasi destruktif.
     - Pastikan tidak ada server background yang tertinggal berjalan (`fuser`).
     - Update `docs/plans/active/IMPLEMENTATION_PROGRESS.md` & `HANDOVER.md`, lalu laporkan hasil ke user dan **STOP** menunggu konfirmasi `"selesai"` (JANGAN commit, push, atau deploy sebelum izin!).

---

## Do-Not-Touch List
- Jangan jalankan `DROP TABLE`, `ALTER TABLE`, atau migrasi destruktif pada `feed_posts`.
- Jangan ubah `docs/plans/active/FOLLOW_*`.
- Jangan ubah fitur Voice Room (`backend/internal/voice/*`, `mobile/src/components/voice/*`), Live Streaming, atau Star Billing.
- Jangan buat layar Feed publik di `frontend/app/chat` atau rute publik Web App.
- Jangan jalankan `git commit`, `git push`, atau deploy VPS/Vercel sebelum izin tertulis user.
