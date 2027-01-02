# 📦 Domain: Media & Attachment Lifecycle (`MEDIA_LIFECYCLE`)

## Gambar postingan pribadi Fase 1

Tiket Feed memerlukan satu INSERT baru yang berhasil. Galat dan konflik menahan URL PUT dan mengembalikan 503. Jalur unggah lain mempertahankan pencatatan best-effort. Log penerbitan tiket dan penyapuan tidak mencetak identitas, URL atau contoh kunci objek.

`purpose=feed` memakai bucket R2 privat terpisah. `public_url` pada tiket adalah handle internal `https://feed.invalid/<key>`. Pengecekan tiket mengikat pemilik, tenant dan tujuan. Penghapusan lewat releaser dan antrean purge mengenali handle ini. GET gambar terbatas pada indeks 0–3 dari post yang lolos pemeriksaan izin. Proxy Go memeriksa magic bytes lagi dan meneruskan stream tanpa menyimpan berkas di VPS. Tidak ada turunan publik. Gambar pengumuman memakai `purpose=official`. Migrasi produksi lima gambar dan pencabutan URL lama telah diverifikasi. [Bukti migrasi](../plans/active/SOCIAL_NETWORK_R2_QA.md#kesiapan-vps-dan-migrasi).

## Pemantauan penyimpanan oleh Admin Utama

Antrean membedakan penghapusan yang belum dicoba (`Schedule`) dari percobaan
ulang setelah galat (`Enqueue`). Entri lama dari pelepas media dapat memiliki
angka percobaan 1 walau sebelumnya baru dijadwalkan. Saat mencapai batas
percobaan, worker memindahkan kejadian ke `media_purge_failures` dalam transaksi
yang sama dengan penghapusan entri antrean. Catatan menyimpan ID kejadian acak,
kategori aman, waktu, dan jumlah percobaan. Riwayat 30 hari mulai terisi saat
fitur aktif. Kejadian lama dari log tidak diimpor, dan keberhasilan berikutnya
tidak menghapus riwayat kejadian sebelumnya.

Kolektor penggunaan R2 menghitung ukuran dan jumlah objek yang terlihat melalui
paginasi daftar objek secara berkala dari backend. Hanya agregat lengkap
disimpan. Hasil merupakan pengukuran objek yang terdaftar selama pemindaian,
sehingga dapat berbeda dari angka penagihan atau saat objek berubah di tengah
pemindaian. [Panduan operasional](../OPERATIONS.md#penyimpanan-di-dashboard-admin).

Dokumen ini adalah spesifikasi definitif untuk domain **Pengelolaan Berkas, Foto, Dokumen, Voice Notes, dan Siklus Hidup Media** pada Wuzz Chat.

---

## 📋 1. Aturan Bisnis & Invarian (*Business Invariants*)

1. **Satu retensi untuk semua media pesan (dikoreksi 7 Okt 2026)**:
   - `PurgeWorker` menghapus berkas media pesan yang lebih tua dari `MEDIA_RETENTION_DAYS` (bawaan kode `config.go`: **1 hari**; produksi: 1) dan menandai pesannya `'expired'`. Aturan ini **sama untuk 1-on-1 maupun grup/forum**: tidak ada TTL 7 hari khusus grup di kode. (`backend/.env.example` masih bernilai 7; nilai itu hanya contoh dan tidak dipakai bila env produksi diset.)
   - **ACK unduhan** (`POST /api/media/ack`, `AcknowledgeMediaDownload`): pada 1-on-1 hanya mengubah status pesan menjadi `'downloaded'`; berkas **tidak** dihapus saat itu, supaya perangkat kedua (multi-device) sempat mengunduh sebelum masa retensi habis. Pada grup/subgrup/forum ACK **DILARANG** menghapus berkas atau mengubah status (anggota lain masih perlu mengunduh). Pemeriksaan ganda ada di handler (`grp_`/`sub_` selalu `canDelete=false`).
   - Berkas tetap dapat diakses di perangkat yang telah mengunduh karena tersimpan di cache lokal (`IndexedDB` di Web / internal SQLite/filesystem di Mobile).
   - Penerima yang belum mengunduh sebelum retensi habis kehilangan berkasnya (status `'expired'`); ini disengaja untuk menekan biaya penyimpanan.
   - **Tidak ikut purge ini:** foto profil dan media postingan Linimasa (tidak terikat baris pesan); disimpan selama akun aktif dan dibersihkan saat akun dihapus (lihat antrean berkas yatim di bagian 2).
2. **Kompresi Gambar Sisi Klien & Hapus EXIF/GPS**:
   - **Web:** `imageCompressor.ts` (resolusi maks 1600px, format WebP kualitas 0.82).
   - **Mobile (23 Des 2026):** `mobile/src/services/imagePrep.ts` + `src/utils/imagePrepUtils.ts` memakai `Image.compress` dari `react-native-compressor@2.0.3` yang sudah terpasang (**0 dependency native baru**). Profil `feed`/`chat` maks `1600×1600` JPEG q=`0.8`, profil `avatar` maks `640×640` JPEG q=`0.82`; re-encode otomatis menghapus EXIF/GPS (`exif: false` eksplisit di `ImagePicker`). GIF dilewati agar animasi tetap utuh; normalisasi nama file tanpa ekstensi mencegah gagal `?purpose=feed`; file temporer dibersihkan di `finally`.
3. **Pesan Suara (*Voice Notes*)**:
   - Direkam via Web Audio API (`MediaRecorder`) di Web dan `expo-audio` di Mobile.
   - Menggunakan format audio efisien (`audio/webm` / `audio/m4a`).
   - Dirender dengan waveform dinamis 24-bar, scrubber posisi, dan opsi kecepatan putar (1x, 1.5x, 2x).

4. **Video chat (16 Okt 2026, kode di `dev`)**:
   - Video ≤ 60 detik dan ≤ 25 MB (`MAX_VIDEO_UPLOAD_MB`, `MAX_VIDEO_DURATION_SEC`), diunggah **langsung ke Cloudflare R2** lewat URL presigned (`POST /api/media/signed-upload-url?purpose=video`). Bila `STORAGE_DRIVER=r2`, `POST /api/media/upload` mengembalikan 410: **tidak ada fallback upload lewat VPS**.
   - Thumbnail JPEG (≤ 512 KB) tidak disimpan di database: URL-nya diturunkan dari `media_url` (`<kunci>.mp4` menjadi `<kunci>.thumb.jpg`; `storage.VideoThumbnailURL`, aturan sama di mobile dan web). `PurgeWorker` menghapus thumbnail bersama video.
   - **Awalan kunci (16 Okt 2026):** video di R2 berkunci `video/<uuid>.mp4` (atau `video/<tenant>/<uuid>.mp4`), thumbnail mewarisinya. Foto profil dan media Feed tidak berawalan ini (disimpan selama akun aktif). Awalan ini memungkinkan aturan lifecycle R2 khusus video sebagai jaring pengaman berkas yatim (unggahan yang tak pernah dikirim sebagai pesan, penghapusan moderasi yang hanya mengosongkan `media_url`): di dashboard R2, bucket, Settings, Object Lifecycle Rules, awalan `video/`, hapus setelah 3 hari. JANGAN memasang aturan tanpa awalan: foto profil dan media Feed ikut terhapus. Video lama berkunci tanpa awalan tidak tercakup aturan ini.
   - **Hapus gagal tidak lagi menjadi yatim:** bila `PurgeWorker` gagal menghapus berkas (video atau thumbnail), berkas dimasukkan ke `media_purge_queue` (`Enqueue`) dan dicoba ulang 1, 2, 4... jam hingga 10 kali. Bila antrean pun gagal, pesan tidak ditandai `expired` sehingga siklus berikutnya mencoba lagi.
   - Durasi tidak disimpan di server (dibaca pemutar). Rencana dan status: `docs/plans/backlog/VIDEO_MESSAGE_R2.md`.

---

## 🏛️ 2. Arsitektur Storage Driver (`backend/internal/storage/`)

- **Interface `StorageDriver`**: Abstraksi penyimpanan berkas (`Save`, `Delete`, `GetReader`, `GetURL`).
- **Implementasi Driver**:
  - `SupabaseStorageDriver`: Berkomunikasi dengan bucket S3 Supabase Storage.
  - `LocalStorageDriver`: Fallback penyimpanan disk lokal untuk development offline.
- **Background Purge Worker (`storage/purge_worker.go`)**:
  - Berjalan berkala (interval tetap 1 jam, `PurgeWorkerInterval` di `shared/config/config.go`, bukan env; sekali juga ±10 detik setelah server naik) untuk membersihkan berkas media pesan (DM dan grup) yang melewati `MEDIA_RETENTION_DAYS` (bawaan dan produksi 1 hari). Nilai `<= 0` menonaktifkan purge TTL, tetapi antrean berkas yatim di bawah tetap berjalan.
- **Antrean berkas yatim (`media_purge_queue`, `store/media_purge_queue.go`)**: hapus akun (`EraseUser`) menghapus baris pesan, sehingga berkas fisiknya tak terjangkau `GetExpiredMediaMessages`. Karena itu `EraseUser` memasukkan berkas milik user (lampiran pesan, lampiran grup yang ikut terhapus, `media_urls` postingan, `avatar_url`) ke tabel `media_purge_queue` dalam transaksi yang sama; `PurgeWorker.DrainQueue` menghapus berkas fisiknya tiap siklus (maks 100 berkas x 10 kelompok), antrean tetap jalan walau retensi diset permanen.
  - Gagal hapus: dicoba ulang dengan jeda 1, 2, 4 jam (maks 24 jam); setelah 10 kali dibuang dari antrean dan dicatat di log `❌ [PurgeWorker] Menyerah`.
  - Berkas yang masih dirujuk `messages.media_url` atau `users.avatar_url` milik orang lain tidak dihapus. Media feed tidak dicek rujukannya (diasumsikan tak dipakai ulang).
  - **Jangan** mengganti pengecekan rujukan menjadi per berkas: terukur 3 menit 7 detik untuk 5.000 berkas (100 ribu pesan), versi set-based 0,29 detik.
  - Berkas yatim dari akun yang dihapus sebelum fitur ini tidak ikut dibersihkan.
  - **Pelepasan saat postingan Feed dihapus dan foto profil diganti (5 Nov 2026, `store.MediaReleaser`, `store/media_release.go`)**: setelah `FeedService.DeletePost` sukses, lampiran `media_urls` postingan dilepas; setelah `PUT/POST` profil mengganti `avatar_url`, foto lama dilepas. Releaser memasukkan URL ke `media_purge_queue` (`Enqueue`, percobaan pertama 1 jam kemudian) dan `PurgeWorker.DrainQueue` yang menghapus. Aturan keselamatan: (1) hanya URL milik storage (`OwnsURL`, kini hanya `R2Storage` dengan awalan `R2_PUBLIC_BASE_URL`; driver lain = tanpa pelepasan; media lama Supabase tidak disentuh); (2) berkas yang masih dirujuk `messages.media_url`, `users.avatar_url`, `conversations.avatar_url`, atau `feed_posts.media_urls` (kecocokan substring, konservatif) TIDAK diantrekan, ini juga pagar terhadap klien yang mengisi `avatar_url` dengan URL berkas orang lain; (3) best-effort: galat hanya dicatat di log (`[MediaRelease]`), tidak menggagalkan hapus postingan/ganti avatar. **Juga dilepas (5 Nov 2026):** lampiran pesan yang "dihapus untuk semua orang" (`MessageService.DeleteMessage`; URL dibaca sebelum `media_url` dikosongkan oleh store, satu `GetMessageByID` tambahan hanya pada jalur ini) dan avatar grup yang diganti (`GroupService.UpdateGroupInfo`; avatar lama dibaca lewat `GetGroupSummary`, avatar `emoji:` disaring oleh `OwnsURL`). **Belum dicakup:** pesan dan postingan yang dihapus moderator lewat laporan (`SQLModerationStore.deleteContent`, sengaja: bukti laporan ditahan `REPORT_EVIDENCE_RETENTION_DAYS`), dan berkas yatim lama yang dibuat sebelum pelepasan ini. Pengecekan rujukan dilakukan saat pelepasan, bukan saat penghapusan fisik: rujukan baru yang muncul dalam jeda 1 jam tidak terdeteksi.
  - **Penyapu unggahan yatim (5 Nov 2026, `store/upload_tickets.go`)**: unggahan langsung ke R2 tidak terlihat server, jadi `POST /api/media/signed-upload-url` kini mencatat tiket (URL publik, tenant, user, `purpose`) ke tabel `upload_tickets` (wajib untuk Feed pribadi, best-effort untuk lainnya). `UploadOrphanSweeper` dipanggil `PurgeWorker.runCycle` tiap siklus (1 jam), sebelum `DrainQueue`: tiket lebih tua dari umur minimum (`UPLOAD_ORPHAN_MIN_AGE_HOURS`, bawaan 72, minimum 24) diperiksa dengan pemeriksaan rujukan yang sama dengan `MediaReleaser`; terpakai = tiket dibuang, URL bukan milik storage = tiket dibuang, tidak terpakai = `Enqueue` lalu tiket dibuang. Mode `UPLOAD_ORPHAN_SWEEP`: kosong/`off` (bawaan, tidak menyapu), `dry` (hanya log; tiket yatim dipertahankan sehingga log yang sama muncul tiap siklus; yang dibaca per siklus hanya 200 tiket tertua bila tak ada kemajuan, 1.000 bila ada), `true`. Galat membaca rujukan = tiket dipertahankan. Hanya tiket utama yang dicatat; thumbnail video ikut terhapus lewat `deleteWithThumbnail`. Jebakan: file yang diunggah lalu baru dirujuk setelah umur minimum (mis. pengiriman tertunda berhari-hari) akan terhapus; karena itu bawaan 72 jam dan klien mobile saat ini tidak punya antrean kirim offline. Tiket tumbuh tanpa batas selama sakelar mati (±150 byte per unggahan).
  - **Laporan berkas yatim bucket (5 Nov 2026, `cmd/orphanreport` + `internal/orphanreport`, hanya-baca)**: `R2Storage.ListObjects` (`ListObjectsV2` presigned; `presignParams.Query` baru untuk parameter query tambahan) mendaftar bucket; `orphanreport.LoadReferences` membaca `messages.media_url`, `users.avatar_url`, `conversations.avatar_url`, `feed_posts.media_urls`, `media_purge_queue`, dan `upload_tickets` (SELECT dalam transaksi READ ONLY di Postgres; thumbnail video diturunkan dari URL video); `Analyze` mengelompokkan tiap objek: dipakai, sudah diantre hapus, terlalu baru, bertiket, kandidat yatim. Tidak ada kode hapus. Cara menjalankan: `docs/OPERATIONS.md`.
  - **Catatan skala (ditunda, belum perlu):** produksi 1 node, penghapusan berkas berurutan. Bila antrean menumpuk, naikkan paralelisme `DrainQueue` (goroutine, disarankan diatur lewat env) atau batas/intervalnya. Bila node ditambah, `ClaimDue` perlu `FOR UPDATE SKIP LOCKED` + sewa lewat `next_attempt_at` (PostgreSQL) agar node tak mengambil berkas yang sama.

---

## 🔌 3. Kontrak REST API

| Method | Endpoint | Akses | Keterangan |
|---|---|---|---|
| `POST` | `/api/media/upload` | Terproteksi | Mengunggah file (Multipart form-data: `file`, `room_id`) |
| `POST` | `/api/media/ack` | Terproteksi | Mengonfirmasi unduhan selesai (memicu hapus fisik pada 1-on-1 DM) |
| `GET` | `/api/media/{id}` | Terproteksi | Mengambil file / streaming media |

---

## 💻📱 4. Antarmuka Pengguna (Web & Mobile)
- **Modal Lightbox**: Penampil gambar fullscreen interaktif dengan zoom dan download langsung.
- **Document Card**: Kartu pratinjau dokumen dengan badge ekstensi berwarna (PDF, DOCX, ZIP) dan tombol unduh.
- **Voice Note Bar**: Visualizer mikrofon dengan indikator timer dan tombol batal/kirim.

---

## 🛡️ 5. Hardening Keamanan Media & R2 (Batch B2, 20 Des 2026)

- **Penutupan Bypass Kuota 5 GB R2 (`api/media_handler.go`, `storage/r2_storage.go`):** `POST /api/media/signed-upload-url` dan `R2Storage.CreateSignedUploadURLSized` wajib menerima `file_size > 0` (*fail-closed*) sehingga header `content-length` selalu terkunci pada tanda tangan SigV4; ekstensi `.mp4`/`.mov`/`.m4v` (dan `.webm` non-audio) selalu mendapat awalan `video/` meski MIME `application/octet-stream`.
- **Anti-Stored XSS Origin R2 (`api/upload_security.go`, `api/media_handler.go`):** ekstensi `.svg`/`.svgz`/`.xml`/`.xsl`/`.xslt`/`.swf`/`.mht`/`.mhtml` diblokir dan `mime_type` divalidasi dengan daftar putih `isAllowedUploadMIME` berbasis `mime.ParseMediaType` (memblokir `text/html`, `image/svg+xml`, `application/xhtml+xml`, `*javascript*`, `*xml*`, serta injeksi CR/LF).
- **Proteksi Referensi pada `PurgeWorker.PurgeOnce` (`store/media_release.go`, `storage/purge_worker.go`, `app/wire.go`):** sebelum menghapus fisik objek R2 dari pesan kedaluwarsa, worker memanggil `IsReferencedElsewhere` (1 query memeriksa pesan aktif/forward lain, `users.avatar_url`, `conversations.avatar_url`, `feed_posts.media_urls` via `STRPOS`/`INSTR`, dan `OwnsURL`); memproses batch iteratif; gagal hapus saat `queue == nil` tidak menandai `expired`.
- **Proteksi Lainnya:** containment anti *path traversal* pada `LocalStorage.Delete`; penolakan *self-ACK* pengirim pada `POST /api/media/ack` (`ignored_sender`); penyaringan URL asing non-R2 (`OwnsURL`) serta proteksi `conversations.avatar_url` & `feed_posts.media_urls` pada `SQLAccountEraser`; `json.Marshal` pada bulk delete `SupabaseStorage`; serta pembersihan nama file mentah dari log server.
- **Hardening Klien Mobile (Fase 2 Batch M3, 20 Des 2026):**
  - `mobile/src/api/media.ts`: `uploadMedia` melakukan streaming langsung dari disk via `FileSystem.createUploadTask(..., BINARY_CONTENT)` + timeout 60 detik untuk berkas lokal `file://` (menghindari OOM RAM JS); `uploadVideo` menegakkan `signal?.aborted` dini + timeout 60 dtk (thumbnail) & 180 dtk (video).
  - `mobile/src/services/mediaCache.ts`: menghapus target file (`deleteAsync(..., { idempotent: true })`) sebelum `moveAsync` (anti-crash iOS saat file tujuan sudah ada).
  - `mobile/src/components/MediaViewerModal.tsx` & `MessageBubble.tsx`: menggunakan `expo-sharing` untuk berbagi URI lokal `file://` di Android (`FileProvider`) dan menambahkan kartu lampiran dokumen (`isDocument`) agar berkas non-gambar/video/audio tampil rapi dan dapat diunduh + dibuka via OS sheet.

---

## ⚙️ 6. Kuota Upload Harian & Blokir `.apk` Dinamis (Backlog 1.4, 23 Des 2026)

- **Tabel aditif `upload_settings` (`store/upload_settings.go`, `store/sql.go`):** baris tunggal `id = 1`, RAM cache TTL 30 dtk + instant invalidation saat diperbarui dari `/admin/uploads` (tanpa restart VPS):
  - `daily_quota_enabled` (default `true`), `daily_max_files` (default `100`, `0` = tanpa batas), `daily_max_mb` (default `250`, `0` = tanpa batas), `exempt_admin` (default `true` — `wuzz_admin` bebas batas), `block_apk_uploads` (default `true` — menutup celah `application/octet-stream` juga).
- **Kolom aditif `upload_tickets.file_size` + indeks `(user_id, created_at)`:** digunakan untuk agregasi cepat pemakaian 24 jam terakhir per user (`GetUserUsageSince`) & statistik global (`/admin/uploads`). Saat kuota tercapai, `POST /api/media/signed-upload-url` maupun `POST /api/media/upload` mengembalikan `429 Too Many Requests` (`daily_upload_files_exceeded` / `daily_upload_bytes_exceeded`, `Retry-After: 3600`).
- **Admin API:** `GET` & `PUT /api/admin/upload-settings` khusus `wuzz_admin` (rate-limit 60/mnt, `MaxBytesReader` 4 KB).

---

## 🖼️ 7. Gerbang Unggah Foto Avatar (`purpose=avatar`)

- **Allowlist & Batas Ukuran Ketat:** `POST /api/media/signed-upload-url?purpose=avatar` dan `POST /api/media/upload?purpose=avatar` hanya menerima gambar statis (`.jpg`, `.jpeg`, `.png`, `.webp`, `.heic`, `.heif` — menolak `.gif`, `.svg`, `.apk`, `.pdf`), MIME statis allowlist (`avatarImageMIMEs`), ukuran maksimal **5 MB** (`min(5 MB, maxFileSizeMB)`), dan memvalidasi magic bytes via `ValidateAvatarImageMagicBytes` saat multipart upload maupun pasca-upload R2. Kuota upload harian tetap dikunci atomik (`lockUserQuota`).
- **Verifikasi Kepemilikan Tiket (`GetTicketOwner`):** `UploadTicketStore.GetTicketOwner(ctx, publicURL)` memeriksa `upload_tickets` berdasarkan PK `public_url` agar URL media DM/feed privat milik pengguna atau tenant lain tidak dapat dipasang sebagai foto grup (`R2GroupAvatarVerifier`). URL yang mengandung query string (`?`), fragment (`#`), double-slash (`//`), atau trailing slash (`/`) ditolak sebelum lookup tiket agar tidak dapat mem-bypass exact-match `public_url`.
