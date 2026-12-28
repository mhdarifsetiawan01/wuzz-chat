# Decision Log — Official WuzzChat Announcements Tab & Admin CMS

## DEC-OFA-001: Zero `ALTER TABLE` — Reuse `feed_posts` + Composite Index Aditif
- **Context**: Tabel `feed_posts` sudah memiliki `post_type`, `is_pinned`, `metadata` (JSON), dan `updated_at`.
- **Decision**: Simpan seluruh atribut kaya pengumuman resmi (`title`, `category`, `comments_enabled`, `cta`, `media_kind`, `video_url`, `video_thumb_url`, `youtube_id`, `push_sent_at`, `edited_by`) di `feed_posts.metadata` (batas keras 16 KB) dan tambahkan 1 composite index aditif `idx_feed_posts_tenant_type_created` untuk performa query per tab dan `MAX(created_at)`.
- **Consequence**: 0 risiko migrasi skema di produksi, 100% kompatibel dengan SQLite & PostgreSQL.

## DEC-OFA-002: Brand Persona Masking ("WuzzChat Official") di Layer Service
- **Context**: Menampilkan akun pribadi `wuzz_admin` (mis. `@semantic`) pada pengumuman resmi kurang fleksibel dan mengaitkan komunikasi resmi ke profil/DM pribadi.
- **Decision**: Simpan `user_id` admin asli di DB untuk audit internal, tetapi pada seluruh jalur baca publik (`/api/feed*`) jalankan `MaskOfficialAuthor(post)` agar output publik selalu `Author{ID: "wuzzchat_official", Username: "wuzzchat", DisplayName: "WuzzChat Official", Role: "wuzz_official", IsVerified: true}`. Jalur admin (`/api/admin/announcements`) tetap mengembalikan info `created_by` & `edited_by_username`.

## DEC-OFA-003: Media Dinamis (Gambar / Upload MP4 R2 / Embed YouTube) dengan Lazy Facade
- **Context**: Video MP4 di R2 berguna untuk klip pendek, sedangkan embed YouTube sangat menghemat storage R2, namun tetap harus bisa diputar langsung di dalam WuzzChat Android tanpa memberatkan scroll Feed.
- **Decision**: Hanya pengumuman resmi admin yang mendukung `media_kind: "video" | "youtube"` (postingan user reguler tetap gambar maks 4). Backend hanya menyimpan `youtube_id` (11 char ketat dari domain YouTube resmi) dan memverifikasi magic bytes MP4/WebM untuk video R2. Di Android, feed merender thumbnail statis + tombol Play (*lazy facade*) dan hanya mengaktifkan 1 `expo-video` atau 1 `react-native-webview` (`youtube-nocookie.com/embed/<id>` dengan `onShouldStartLoadWithRequest` allowlist ketat) saat user mengetuk Play.

## DEC-OFA-004: Safe Lightweight Markdown Tanpa Raw HTML
- **Context**: Pengumuman resmi butuh format interaktif (tebal, miring, subjudul, daftar poin/nomor, emoji) agar tidak kaku, tetapi raw HTML membuka celah XSS di Web Admin & WebView.
- **Decision**: Gunakan parser token AST ringan murni (`officialMarkdown.ts` di Web Admin & `officialAnnouncement.ts` di Mobile) yang merender elemen React / React Native asli — nol `dangerouslySetInnerHTML`.

## DEC-OFA-005: Bounded Broadcast FCM & Zero-Extra-Request Unread Dot
- **Context**: Broadcast FCM ke seluruh user berisiko spike memori/goroutine atau spam berulang saat edit, sementara titik indikator unread di tab `Resmi` tidak boleh menambah round-trip API saat membuka Feed.
- **Decision**: Broadcast push berjalan dalam batch 200 user × 16 worker paralel, wajib melewati `s.allowedRecipients(...)`, dibatasi 1x kirim per postingan (`push_sent_at`), dan default OFF. Untuk unread dot, `FeedTimelineResponse` menyertakan `latest_official_at` dari query terindeks agar mobile cukup membandingkannya dengan timestamp lokal per user.
