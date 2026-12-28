# AI Context — Official WuzzChat Announcements Tab & Admin CMS

- **Repository**: `wuzz-chat` (monorepo: `backend/` Go, `frontend/` Next.js Web Admin, `mobile/` Expo React Native Android)
- **Active Branch**: `dev` (**STRICT**: dilarang bekerja atau commit di `main`!)
- **Target Execution Model**: Dirancang khusus agar dapat dieksekusi tuntas tanpa menebak oleh model standar/menengah (seperti **Gemini Hydrogen Medium**) di sesi baru.
- **Confirmed Product Intent**:
  1. Memisahkan Feed Mobile menjadi **3 tab**: `Terbaru` (`latest`, khusus user), `Jelajah` (`explore`, khusus user), dan `Resmi` (`official`, khusus pengumuman resmi WuzzChat) dengan titik indikator unread ringan berbasis timestamp lokal (`latest_official_at` di response timeline — 0 ekstra request).
  2. Setiap pengumuman resmi tampil atas nama brand **"WuzzChat Official"** (logo resmi lokal + badge official; mengetuknya tidak membuka profil/DM pribadi admin), sementara pembuat & pengedit terakhir (`wuzz_admin`) tetap tercatat di DB & audit internal.
  3. Web Admin Dashboard baru **`/admin/announcements`** (khusus `wuzz_admin` pada tenant `'default'`) dengan **CRUD lengkap** (Buat, Edit, Pin/Unpin, Hapus), **4 preset template** (*Release*, *Event*, *Maintenance*, *Bebas*) + **live preview**, judul opsional, tag kategori, teks kaya ringan (bold/italic/bullet/nomor/paragraf/emoji tanpa raw HTML), tombol CTA `https://` opsional, sakelar **Izinkan Komentar** (divalidasi server-side), opsi **Kirim Push FCM** (default OFF, max 1x per postingan + batch worker pool), dan media dinamis (**maks 4 gambar**, **upload 1 video MP4/WebM ke R2**, atau **embed 1 link YouTube**).
  4. Mobile Android memutar video MP4 inline (`expo-video`, sudah terpasang) dan embed YouTube memakai *lazy thumbnail facade* yang saat diketuk **langsung diputar di dalam WuzzChat** via `react-native-webview` (terkunci ketat ke `youtube-nocookie.com/embed/<id>`).
- **Critical Architecture & Security Constraints**:
  - **ZERO SQL `ALTER TABLE`**: Gunakan tabel `feed_posts` eksisting (`post_type='announcement'`, `is_pinned`, `metadata` JSON `<= 16 KB`, `updated_at`), cukup tambah 1 index aditif `idx_feed_posts_tenant_type_created`.
  - **Push Recipient Filter Guard**: `backend/internal/push/recipient_filter_test.go` memaksa SETIAP panggilan `GetPushSubscriptionsForRecipients(...)` di `push.go` membungkus argumen dengan `s.allowedRecipients(...)`. JANGAN pernah melanggar aturan ini!
  - **Media Isolation**: Postingan user reguler (`standard`) tetap maks 1.000 karakter & maks 4 gambar saja (tanpa video/YouTube/markdown). Media lama saat Edit/Delete wajib dilepas lewat `MediaReleaser`.
  - **No Raw HTML / XSS**: Baik Web Admin Preview maupun Mobile render teks kaya menggunakan parser token AST murni (TIDAK boleh `dangerouslySetInnerHTML` atau `innerHTML`).
  - **Play Console Compliance**: `react-native-webview` tidak menambah permission sensitif Android; jangan ubah `AndroidManifest.xml` permission berbahaya.
- **Out-of-Scope / Do Not Touch**:
  - Jangan buat layar Feed publik di `frontend/` (Web App tidak punya Feed publik; `frontend/` hanya Web Admin `/admin/announcements`).
  - Jangan tambah *scheduled publish* otomatis atau multi-persona selain `"WuzzChat Official"`.
  - Jangan ubah `docs/plans/active/FOLLOW_*`, fitur Voice Room, Live Streaming, atau Star Billing.
  - Jangan jalankan `git commit`, `git push`, atau deploy VPS/Vercel sebelum persetujuan tertulis user.
