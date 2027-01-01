# 📱 Mobile Domain Context Primer — Wuzz Chat

## Hapus Pengikut · Fase 1 lokal

`FollowListScreen` menampilkan Hapus untuk pengikut accepted dengan `follow_id`. Konfirmasi memanggil `followsApi.removeFollower` pada sesi yang membuka daftar. `invalidateContacts` menyegarkan data.

## Follow dan Maintenance di Android

`/api/config` mengarahkan alur legacy atau Follow dari konfigurasi server.
Saat recovery, `contact_policy_enforced` tetap mengarahkan ke alur Follow.
Profil yang memiliki ID target mengambil identitas dan status relasi secara
paralel. Chat menunggu respons izin sebelum menampilkan penolakan. Popup
Maintenance memakai status terpusat dan mengulang probe dengan sesi bila ada.
[Panduan integrasi](../MOBILE_INTEGRATION_GUIDE.md).

Bagian P5 berikut adalah catatan implementasi sebelum cutover.

## Follow/privasi kontak P5 — lokal, gate tertutup (25 Desember 2026)

`api/follows.ts` adalah kontrak follow/contact untuk mode baru.
`hooks/useFollowResource.ts` + `utils/followState.ts` mengelola snapshot per
identitas tenant/akun/token/target, cancellation dan refresh fokus/resume/WS.
`components/follow/` menyediakan aksi profil, error/retry, editor privasi dan
clear/revoke; `FollowListScreen` hanya memuat daftar pemilik lewat JWT.
Navigation/profil/chat/pengaturan/pencarian memakai gate
`FOLLOW_CONTACT_ENABLED=false` di `api/config.ts`. Gate harus dikoordinasikan P7,
bukan diaktifkan hanya agar endpoint baru dapat dipanggil.

`ConnectionContext` tidak lagi memberi can_message/can_call dari cache teman.
CallContext mode baru memakai prepare untuk setiap attempt dan mencocokkan reject
berkode dengan ID offer/room. `ConversationContext`/`MessageContext` menangani
conversation_cleared; SQLite `local_room_clears(user_id,room_id,cleared_at)`
menyimpan cutoff cache pesan default-tenant existing, dibandingkan nanodetik,
untuk mencegah queued history mengembalikan data tersembunyi. Lookup status follow
tidak disimpan di SQLite. `profileDraft` mode baru menghilangkan field privasi
legacy dari payload profil tanpa membuang metadata lainnya.

**P5 LULUS LOKAL**: typecheck/68 berkas unit dan dua akun HP RMX3506 + CLI
pada fixture lokal, APK `com.wuzzchat.mobile.p5qa` terpisah, backend loopback
18085. Follow/privasi/daftar, DM dua arah, revoke/pemulihan, clear/cold start dan
reject call terverifikasi. Busy profil setelah navigasi diperbaiki. Belum
FCM/audio tersambung/background, dua HP atau cutover. APK utama/sesi produksi
tidak diubah; gate checkout tetap false. P6 berikutnya, P7 menunggu P6.
[Manifest, perintah dan bukti](../plans/active/FOLLOW_P5_HANDOVER.md).

Dokumen ini adalah acuan konteks utama untuk pengembangan aplikasi mobile (**React Native / Android & iOS**) di direktori `mobile/`.

---

## 🛠️ 1. Tech Stack & Environment
- **Framework**: React Native + TypeScript (Expo Managed Workflow & Prebuild)
- **Runtime Native**: Android (Gradle 8+, JDK 17) & iOS (CocoaPods)
- **Secure Storage**: `expo-secure-store` (Android Hardware Keystore / iOS Keychain)
- **Kriptografi E2EE**: Pure JS / WebCrypto compatible (ECDH NIST P-256 + HKDF + AES-256-GCM)
- **Audio & Media**: `expo-audio`, `expo-file-system`, `expo-camera` (`CameraView`)
- **WebRTC**: React Native WebRTC (`react-native-webrtc`) untuk 1-on-1 Voice Calling
- **Notifikasi**: `expo-notifications`, `expo-task-manager`, Firebase Cloud Messaging (FCM v1)

---

## 🏛️ 2. Pola Arsitektur Kritis Klien Mobile

### A. Pola Trusted Device & Key Isolation (Penyimpanan Kunci E2EE)
- **Desain Perangkat Tertaut**: pisahkan perangkat ini dan perangkat lain, ikon `device`/`globe`/`laptop` mengikuti platform, aksi teks Keluarkan tetap bertarget sentuh ≥44 dp. Konfirmasi mengganti isi sheet dengan Batal/Keluarkan berdampingan; Back/X dari konfirmasi kembali ke daftar. Ringkasan menampilkan jumlah aktual, bukan klaim jumlah maksimal, dan Muat Ulang berupa aksi kecil. Teks destruktif kecil memakai `colorErrorText`, tautan memakai `colorInfoText` supaya terbaca pada kedua tema. Perubahan presentasi tidak mengubah controller, API, atau kebijakan kuota.
- **Perangkat Tertaut (18 Oktober 2026)**: Pengaturan membuka `LinkedDevicesModal` untuk inventaris perangkat aktif dari `GET /api/auth/devices`; `devices.id` adalah identitas stabil yang dicocokkan dengan `DeviceContext.deviceId`, bukan ID sesi. Perangkat ini tanpa tombol keluarkan. `DELETE /api/auth/devices/{deviceId}` membawa `X-Device-ID`; request memakai token sesi saat modal dibuka. Controller membatasi satu operasi, mempertahankan baris saat gagal/timeout, serta membatalkan request dan mengabaikan hasil terlambat saat modal ditutup atau akun/token berubah. Konfirmasi ada di sheet yang sama; aksi tidak mereset kunci akun. Transfer kunci tetap menu terpisah dan dapat dibuka dari sheet bila E2EE siap. Aktivitas memakai `last_seen_at` yang tersedia dari backend, bukan indikator online real-time.
- **Normal Logout**: Kunci E2EE lokal **TIDAK DIHAPUS** dari SecureStore saat user menekan logout biasa (`clearSession`). Data lokal akun di SQLite (pesan plaintext, percakapan, log panggilan, teman, feed) **DIHAPUS** lewat `clearUserCache` + `clearFeedPosts` dan kembali dari server saat login. Berkas media di `wuzzchat_media` **DIPERTAHANKAN**: sering satu-satunya salinan (server menghapus berkas fisik setelah ACK) dan jalurnya deterministik dari id pesan. Semua jalur keluar sesi memakai helper `clearLocalAccountData` (`AuthContext.tsx`): logout biasa, sesi digantikan (kunci E2EE ikut dihapus), token 401 saat start, dan batal konflik kunci (kunci basi dihapus). Pesan yang tertinggal tidak mungkin dibaca pihak lain tanpa akses ke SQLite aplikasi, tetapi plaintext tidak boleh bertahan setelah sesi berakhir.
- **Login Kembali**: Saat user yang sama login kembali di HP tersebut, aplikasi memverifikasi kunci ke server via `PUT /api/users/public-key`. Jika cocok (HTTP 200), aplikasi langsung masuk ke beranda obrolan tanpa modal scan QR atau reset kunci berulang kali.
- **Isolasi Multi-User**: Kunci disimpan per pengguna dengan prefix unik:
  - Private Key: `wuzz_e2ee_priv_${userId}`
  - Public Key: `wuzz_e2ee_pub_${userId}`
  Mencegah tumpang tindih kunci jika beberapa user bergantian login di HP yang sama.
- **Konflik Kunci (HTTP 409)**: Jika akun login di perangkat baru yang belum memiliki kunci, tampilkan dialog konfirmasi reset (`KeyConflictModal`) atau arahkan untuk scan QR transfer kunci dari perangkat lama. Dialog WAJIB memperingatkan di kedua langkahnya (pilihan dan konfirmasi kata sandi) bahwa reset membuat semua pesan sebelumnya, termasuk yang dikirim sendiri, permanen tak terbaca dengan kunci baru (kejadian nyata 2 Okt 2026); tombol konfirmasi final bergaya `danger`.
- **Peran transfer kunci (18 Oktober 2026)**: menu **Transfer Kunci ke Perangkat Lain** di Pengaturan/Obrolan hanya pengirim (`ready` + keypair). Penerima dibuka dari konflik setelah login (`conflict` tanpa keypair), hanya Pindai QR/Input Kode. AuthContext menerima kode transfer, melakukan consume/dekripsi tanpa penyimpanan di service, lalu menyimpan sekali melalui importer yang memeriksa identitas sesi/status dan pembatalan. Perangkat `ready` tidak boleh mengimpor. Penulisan/penghapusan keypair diserialkan di SecureStore, dengan rollback penulisan parsial/gagal/dibatalkan agar reset dan cleanup tidak saling menimpa. Ini pembatasan klien mobile; kontrak API tidak berubah.

- **Kunci AES Room Tidak Diturunkan Ulang Tiap Cold Start (`roomKeyStore.ts`)**: Derivasi ECDH P-256 murni JS memakan ±120 ms per room di Hermes (terukur di perangkat) dan memblokir thread JS; 4 DM = ±480 ms beku saat startup. Semua pemanggil di jalur UI wajib memakai `await ensureRoomAESKey(userId, privateKeyHex, peerPublicKeyJWK, roomId)`, yang urutannya: cache memori → kunci turunan di SecureStore (`wuzz_e2ee_aes_<userId>_<roomId>`) → baru derivasi, diserialkan satu per satu dengan jeda 16 ms lalu disimpan. Entri tersimpan divalidasi sidik jari SHA-256 (kunci privat + kunci publik peer + roomId) dan checksum kunci, jadi kunci yang berganti atau byte rusak otomatis jatuh ke derivasi ulang. Entri dihapus bersama kunci E2EE (`deleteE2EEKeyPair`, atau `setE2EEKeyPair` dengan kunci privat berbeda). `getOrDeriveRoomAESKey` tetap sinkron dan aman dipanggil setelah `ensureRoomAESKey` (kena cache memori). Konsekuensi keamanan yang disetujui: kunci simetris room ikut tersimpan di Keystore perangkat, kelas perlindungan sama dengan kunci privat. Log `[roomKeyStore] ECDH ...` (warn) hanya muncul saat derivasi benar-benar terjadi.

- **Tampilan Pesan E2EE yang Tidak Bisa Dibuka (`utils/undecryptable.ts`)**: Bila kunci E2EE berubah (reset kunci, pasang ulang tanpa memindahkan kunci, atau peer ganti kunci), semua pesan lama, termasuk yang dikirim sendiri, gagal diverifikasi AES-GCM dan ditandai teks `🔒 Pesan terenkripsi (kunci tidak cocok)` (di pratinjau: `🔒 Pesan terenkripsi`). Teks penanda itu SENGAJA tetap tersimpan apa adanya di SQLite; `isUndecryptablePlaceholder` (pencocokan persis) hanya mengenalinya saat render: bubble satu baris "Pesan tidak dapat dibuka" + ikon info (ketuk → penjelasan), pratinjau daftar chat menampilkan `🔒 Pesan tidak dapat dibuka`. Dibedakan dari kasus sementara (`e2ee:` mentah / `decrypt_failed` = kunci belum siap), yang tetap berteks "sedang menyinkronkan kunci". Keterbatasan: karena penanda tersimpan sebagai isi pesan dan DEC-015 mempertahankan isi non-terenkripsi, pesan itu tidak dicoba didekripsi ulang walau kunci lama kelak dipulihkan; fitur "kunci lama" harus menangani ini (mis. simpan ciphertext asli atau hapus cache pesan).

### B. Push Notifikasi: Zero-Knowledge Background Decryption
- **Handoff berikutnya:** Paket B (lifecycle Forum Saya + badge/pintasan review) sesuai rencana. Uji notifikasi Memori nyata warm/background/cold start ditunda atas keputusan pengguna; tidak ada notifikasi aktif/draf pending saat pemeriksaan. Uji baca/read-only, Arsip Memori, dan startup normal lulus; ini tidak membuktikan ketukan notifikasi. Jangan build APK/AAB, deploy, atau menaikkan versi/build number; cukup informasikan kebutuhan kepada pengguna.

- **Forum Completion Loop Paket A (18 Oktober 2026, commit 3fa080a; APK pengguna 1.39.1 build 70)**: `notificationTarget.ts` memisahkan target room dan `memory_draft_ready`; App menampung ketukan sampai navigator siap (`onReady`) dan membuang antrean saat sesi berganti. GroupInfo menerima `openMemoryDraftId`/`memoryForumId`, memverifikasi `memory_enabled` + admin/creator, lalu Arsip Memori memuat draf per ID serta mencocokkan grup/forum/status sebelum review. HTTP 403/404/409 ditangani. Native response listener dan cold-start berbagi deduplikasi identifier. Forum berakhir di daftar grup memiliki Buka Riwayat untuk anggota forum; tidak membuka join atau akses baru.

- **Backend Silent Data-Only Push**: Server mengirim payload FCM v1 murni berupa data dictionary (`encrypted_content`, `sender_public_key`, `room_id`) tanpa blok OS notification.
- **Client Background Task (`notificationBackgroundTask.ts`)**:
  - Didaftarkan melalui `expo-task-manager` (`WUZZ_BACKGROUND_NOTIFICATION_DECRYPT`).
  - Saat push tiba saat aplikasi di-minimize/background, task otomatis mengambil private key dari Keystore, menghitung secret ECDH secara lokal, mendekripsi teks pesan, dan memposting notifikasi lokal ke status bar Android.
  - Server tidak pernah mengetahui isi teks yang ditampilkan di status bar.

### C. WebRTC 1-on-1 Voice Calling (`mobile/src/services/webrtcService.ts`, `CallContext.tsx`, `callForegroundService.ts`)
- **Signaling over WebSocket**: Menangani event `call_offer`, `call_answer`, `ice_candidate`, `call_reject`, `call_end`, `call_busy`. Cold-start `acceptCall()` menjalankan `ensureConnected(6000)` paralel dengan `createAnswer()` (kandidat ICE ditahan di `answerIceRef`) lalu mengeksekusi urut `joinRoom` → `sendCallAnswer` → `answerIceRef.release()`, dan otomatis *re-join* room panggilan bila WS reconnect di tengah panggilan.
- **SDP Sanitization (RFC 4566)**: `parseNotificationTarget()` mempertahankan trailing `\r\n` pada `data.sdp` (`rawNonEmpty`, tanpa `.trim()`), dan `extractRawSDP()` menormalisasi line-ending ke `\r\n` + memastikan trailing `\r\n` agar `libwebrtc` tidak menolak SDP dari push notification.
- **Android Ongoing Call Foreground Service (`mobile/plugins/withAndroidCallForegroundService.js`)**: Service native `com.wuzzchat.mobile.call.OngoingCallService` (`foregroundServiceType="microphone"`, `exported="false"`, `stopWithTask="true"`, `START_NOT_STICKY`, `VISIBILITY_PRIVATE` + `publicVersion` generik, `PARTIAL_WAKE_LOCK`, `PROXIMITY_SCREEN_OFF_WAKE_LOCK`, `AudioManager.MODE_IN_COMMUNICATION`, tanpa `setShowWhenLocked` dan tanpa `FLAG_KEEP_SCREEN_ON`). Perubahan native di `mobile/plugins/android-call-service/` wajib dijaga identik dengan `mobile/android/app/src/main/java/com/wuzzchat/mobile/call/` (dijaga tes `call-lifecycle.test.js`).
- **Audio Routing & Lifecycle**: `callAudioManager` melepas player nada dengan `player.remove()` + `toneGeneration` guard, menjalankan `stopOngoingCall()` di blok `finally` setelah `setAudioModeAsync(...)` agar `FOR_COMMUNICATION` kembali `FORCE_NONE`, serta re-assert `MODE_IN_COMMUNICATION` saat `mediaState === 'connected'`. Durasi panggilan dihitung dari `mediaConnectedAt` (`utils/callLifecycle.ts`).

### D. Single-Screen Navigation, Modal Architecture & Design Compliance
- **Hardware BackHandler**: Intersepsi tombol Back fisik Android untuk menutup modal, bottom sheet, atau kembali dari ruang obrolan ke daftar chat (`activeRoomId = ''`).
- **Keyboard Resilience**:
  - Android 15 (API 35) & Android 16 (API 36+): KAV pada seluruh modal dialog wajib `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}`.
  - Sticky header di layar obrolan wajib berada di luar KAV agar tidak terdorong naik saat keyboard muncul di Android lama.
- **Standar Sistem Desain & Kontras Mobile**:
  - Seluruh perancangan UI/UX wajib mematuhi token dan kaidah di [`mobile/DESIGN.md`](../../mobile/DESIGN.md), termasuk **Pola Desain Kanonik Telegram Modern (Bagian 9)** untuk setiap layar baru maupun redesign: `ProfileHeroBackdrop` (hero atmosfer + top bar transparan), `GroupedSection`/`GroupedRow` berikon squircle vektor (`<Icon />`, **0 emoji mentah** di UI chrome), `QuickActionBar`/`QuickActionTile`, chip ringkas untuk tautan sosial (`instagram`, `youtube`, `linkedin`, `tiktok`), serta editor layar penuh bertingkat dengan input *borderless inline* dan header di luar `KeyboardAvoidingView`.
  - **Tema Terang/Gelap**: warna dari `useTheme()` / `useThemedStyles(makeStyles)`, bukan `colors` statis; aturan lengkap di `mobile/DESIGN.md` bagian 8.
  - **Kontras Teks Tombol (Anti White-on-White)**: Tombol berlatar terang (`variant="secondary"`) wajib menggunakan teks gelap `colors.textPrimary` (`#0f172a`), dilarang menggunakan teks putih.
  - **Sheet baru WAJIB memakai `BottomSheetModal`** (`avoidKeyboard` bila ada input), bukan `<Modal>` + KAV sendiri; KAV/`paddingBottom` manual di `<Modal animationType="slide">` terbukti meninggalkan celah ±48 dp di atas keyboard (12 Okt 2026). Detail dan jebakan: `mobile/DESIGN.md` bagian B.1.
  - **Bottom Sheet Flush Alignment**: Seluruh modal tipe bottom sheet wajib menyertakan `statusBarTranslucent={true}`, KAV sebagai overlay terluar (`flex: 1, justifyContent: 'flex-end'`), backdrop `StyleSheet.absoluteFill`, kartu menempel rapat di dasar layar (`bottom: 0`) dengan padding aman `Math.max(insets.bottom, spacing.lg)`, dan form scrollable ber-`flexShrink: 1` (dilarang celah mengambang / floating gap).

### E. State Manajemen & Optimistic Cache Layer (Stale-While-Revalidate)
- **Conversation State Isolation**: Daftar percakapan dikelola secara global melalui `ConversationContext` (Milestone M-Mobile-8.15) dengan pola SWR. Data lokal di memori di-render seketika (0ms) saat user kembali dari ruang obrolan, mengeliminasi blocking spinner ("Memuat obrolan...").
- **WebSocket Centralized Ingestion**: Event `message` dari server diserap terpusat di context untuk memperbarui cuplikan pesan dan unread badge secara background.
- **Message Store Terpisah (`MessageContext` + `messageStore.ts`)**: Cache pesan per-room disimpan di store di luar React; context hanya membawa store dan aksi yang identitasnya stabil. Layar membaca data lewat `useRoomMessages(roomId)` (berlangganan hanya ke room itu, via `useSyncExternalStore`) dan memanggil aksi lewat `useMessageActions()` (tidak memicu render). Pesan masuk di room lain tidak lagi me-render ulang `ChatScreen`. Updater slice wajib mempertahankan referensi room yang tidak berubah. `useMessages()` lama sudah dihapus.

### F. Kebijakan Retensi Penyimpanan Lokal SQLite (Storage Retention & Pruning)
- **RAM vs Disk Separation**: Batas memori aktif `MAX_CACHED_MESSAGES_PER_ROOM = 500` dan hidrasi awal 50 pesan (`LIMIT 50`) mencegah lonjakan penggunaan RAM ponsel.
- **Capping & Auto-Pruning Disk (aktif)**: Maksimal `MAX_LOCAL_MESSAGES_PER_ROOM = 500` pesan terbaru per room di SQLite. Jalur tulis (`saveStoredMessages`) dan pembukaan room memakai histeresis (`PRUNE_SLACK = 50`): memangkas baru bila jumlah > 550, lalu kembali ke 500, supaya room penuh tidak menjalankan DELETE + vacuum di setiap pesan masuk. Pesan lebih lama diambil lewat pagination REST saat user scroll ke atas.
- **Maintenance saat startup**: `runStorageMaintenance(userId)` dipanggil `MessageContext` 8 detik setelah login (`requestIdleCallback`; `InteractionManager` deprecated di RN 0.86). Ia memangkas semua room yang melebihi cap (termasuk room lama yang tidak pernah dibuka lagi) lalu mengompaksi DB. Aman dipanggil berulang dan tidak pernah melempar error.
- **Isolasi Media Binary**: SQLite hanya menyimpan pointer string (`media_url` dan `local_media_uri`). File fisik (gambar, video, voice note) disimpan di filesystem cache terpisah dan tidak membebani ukuran database.
- **Vacuum: dua jebakan yang sudah ditangani** (jangan dikembalikan):
  1. `PRAGMA auto_vacuum = INCREMENTAL` pada DB yang tabelnya sudah ada TIDAK berefek tanpa `VACUUM` sekali. DB yang dibuat sebelum M-Mobile-8.29 tetap `auto_vacuum = NONE`, sehingga file tidak pernah menyusut. `compactDatabase` mendeteksi ini (`PRAGMA auto_vacuum` ≠ 2) dan menjalankan `PRAGMA auto_vacuum = INCREMENTAL; VACUUM;` satu kali; setelah itu jalur cepat `incremental_vacuum`.
  2. `PRAGMA incremental_vacuum` membebaskan satu halaman per langkah eksekusi. `db.runAsync` di expo-sqlite hanya melangkah SEKALI (hanya 1 halaman kembali); gunakan `db.execAsync` (sqlite3_exec, melangkah sampai selesai). Di jalur panas dipakai `incremental_vacuum(100)` agar lock tulis tidak ditahan lama.
- **Antrean Tulis SQLite (`exclusiveQueue.ts`)**: Semua fungsi TULIS di `sqliteStorage.ts` berjalan lewat `runExclusive` (FIFO, satu per satu) karena koneksi SQLite tunggal. `withTransactionAsync` di expo-sqlite tidak terisolasi: dua transaksi bersamaan menghasilkan `cannot start a transaction within a transaction` / `cannot rollback - no transaction is active`, dan pernyataan dari konteks lain bisa menyusup ke transaksi terbuka. Aturan: antrean TIDAK reentrant. Fungsi bergembok jangan `await` fungsi bergembok lain (deadlock); gunakan helper internal tanpa gembok (`sweepOversizedRooms`, `compactDatabase`). Fungsi baca tidak diantrekan.
- **Penulisan Pesan ke SQLite Hanya yang Berubah (`saveStoredMessages`)**: setiap pembukaan chat dulu memicu 4 rekonsiliasi riwayat identik (terukur di perangkat: `rows=50` empat kali per room), masing-masing menulis ulang seluruh jendela pesan; membuka 4 chat menumbuhkan database 360 KB → 2,08 MB. Penyebab berlapis: (1) `websocketClient.onStateChange` memanggil listener SEKETIKA dengan status saat ini, sehingga "percobaan ulang join" di `ChatScreen` selalu jalan walau join pertama berhasil (server mengirim `history` dua kali); (2) event `history` ditangani di `ChatScreen` DAN di listener terpusat `MessageContext`; (3) `reconcileHistory` menyimpan seluruh daftar tanpa membandingkan. Sekarang: `retried = joined`, `ChatScreen` tidak lagi merekonsiliasi (listener terpusat `MessageContext` satu-satunya), efek samping `saveStoredMessages` di luar updater state, dan `saveStoredMessages` melewati pesan yang tanda tangan kanoniknya (JSON berkunci terurut, hash 53-bit) sama dengan yang terakhir DITULIS atau DIMUAT (`getStoredMessages` mengisi tanda tangan). Tanda tangan dilupakan saat baris dihapus di luar jalur ini (pruning, `clearMessageCacheOnly`, `clearUserCache`); dicatat hanya setelah commit berhasil. Pesan yang memang berubah memakai UPSERT (`ON CONFLICT ... DO UPDATE`), bukan `INSERT OR REPLACE`, agar entri indeks tidak dihapus-sisip (sandbox: 80 KB vs 8 KB WAL per 50 baris). Catatan: `updateMessage` (receipt/reaksi/edit/pin via WebSocket) hanya mengubah memori dan tidak menyimpan ke SQLite; SQLite menyusul pada rekonsiliasi riwayat berikutnya.
- **Akuntansi Layar Penyimpanan (`StorageSettingsModal.tsx`)**: ukuran database dihitung dari FOLDER `documentDirectory/SQLite/` (db + `-wal` + `-shm`), bukan `PRAGMA page_count`, karena WAL pernah bertahan ±4 MB (12× ukuran database) tanpa terhitung. Tiga kategori terpisah: Database Lokal, Media Chat Tersimpan (`documentDirectory/wuzzchat_media`, via `mediaCache.getUsage()`; sering satu-satunya salinan karena server menghapus berkas setelah ACK, jadi TIDAK ikut dibersihkan), dan Cache Gambar & Berkas Sementara (`cacheDirectory`). Bar ringkasan menampilkan proporsi nyata ketiganya. `getInfoAsync` pada folder bersifat rekursif di Android.
- **WAL tidak boleh menggelembung**: `PRAGMA journal_size_limit = 1048576` saat init dan `wal_checkpoint(TRUNCATE)` pada setiap maintenance (bukan hanya saat kompaksi). Tanpa itu WAL tertahan di titik tertinggi (ambang auto-checkpoint 1000 halaman ≈ 4 MB) dan tidak pernah menyusut.
- **Pembersih Cache Gambar**: memakai `Image.clearDiskCache()` + `Image.clearMemoryCache()` (expo-image), lalu menghapus sisa isi `cacheDirectory` KECUALI `wuzz_*.wav` (nada dering/ringback) dan `image_manager_disk_cache` (folder Glide yang sedang dibuka). `callAudioManager` kini selalu memeriksa keberadaan nada di cache dan membuatnya ulang bila hilang (sebelumnya jalur diingat di memori sehingga nada dering diam setelah cache dibersihkan sampai app dimulai ulang). Isi `cacheDirectory` terukur di perangkat (4 Okt 2026): `image_manager_disk_cache` (expo-image), `image_cache` (Fresco), `http-cache`, `ImagePicker`, dua `.wav`, `WebView`.
- **Pembersih Cache Pesan**: tombol *"Bersihkan Cache Pesan"* dan *"Bersihkan Cache Gambar"* ada di `StorageSettingsModal` (M-Mobile-8.21). Pembersihan pesan memanggil `compactDatabase` sehingga ukuran file ikut turun.

### F1a. Lampiran chat: satu pengunduh, salinan offline (17 Oktober 2026)
- `mediaCache.downloadToCache` menjadi jalur tunggal gambar, voice note, video dan dokumen. `ensureMediaCached` hanya pembungkus kompatibilitas, melempar bila gagal (tidak mengembalikan URL remote). Gambar memakai `CachedChatImage`: unduh otomatis saat komponen tampil, baru decode lokal. Audio/video/dokumen diunduh saat diketuk. Galeri dan bubble berbagi pekerjaan serta progres.
- `mediaDownloadPolicy.ts`: maksimal 3 transfer native + 48 antrean, hard cap 100 MiB per berkas (batas upload video tetap 25 MB), idle 45 detik, total transfer 10 menit, cadangan disk 8 MiB. Berkas `.part` dipindah ke nama akhir hanya setelah HTTP 200, tidak kosong, dan sesuai `file_size` bila tersedia. Penyalinan sumber pengirim juga memakai berkas sementara.
- Unmount melepas pelanggan; transfer dibatalkan bila pelanggan terakhir meninggalkan tampilan. Keluar sesi membatalkan pekerjaan aktif/antrean melalui `clearLocalAccountData`; berkas lengkap tetap dipertahankan. Sisa `.part` dari proses yang mati dibersihkan sebelum transfer pertama. Kegagalan ditampilkan; retry manual, tanpa loop otomatis.
- Keamanan: URL unduh awal dibatasi ke HTTPS R2/API Wuzz dan Supabase Storage (HTTP loopback hanya `__DEV__`), tanpa header bearer ke storage. URI lokal dari pesan tidak diikuti: baca hanya berkas deterministik pesan di folder privat. Sumber picker/recorder sementara harus didaftarkan dari handler kirim lewat `registerLocalSource` (atau `saveLocalFileToCache`), tidak cukup hanya `sender_id` sendiri. Nama berkas tidak boleh keluar folder.
- `mediaReceipt.ts`: ACK hanya setelah salinan lengkap tersedia; deduplikasi saat berjalan/setelah sukses per akun (maks 2.000), retry bila sebelumnya gagal; lewati pengirim, `downloaded`, serta grup/forum karena ACK server no-op. `AudioPlayerBubble` tidak ACK saat mount. `audioManager` menjaga ketukan audio terakhir menang meski unduhan sebelumnya selesai belakangan. `audioPlayback.ts` (`playOrReplayAudio`) menunggu `seekTo(0)` sebelum memutar audio yang sudah selesai, dengan pemeriksaan ulang intent sesudah seek; pause/resume biasa tidak memundurkan posisi. Jangan hanya mereset jam UI: posisi native Expo Audio tetap di akhir setelah selesai.
- Dokumen dibagikan sebagai berkas lokal melalui `expo-sharing` (native module, APK baru diperlukan), bukan teks URL/file path. Thumbnail video, avatar dan gambar Feed masih memakai alur sebelumnya. Ini tidak menambahkan enkripsi media/E2EE atau digest konten; lihat batas keamanan di `docs/SECURITY_AND_PERFORMANCE.md`.
- **Jebakan `expo-image-picker` Android (`base64: true` vs `asset.uri`, 12 Des 2026)**: dengan `quality: 0.8`, `CompressionImageExporter` menulis `asset.uri` sesuai format asli + EXIF sedangkan `asset.base64` dikompresi ulang ke JPEG tanpa EXIF (ukuran byte berbeda). `ChatScreen.tsx` tidak lagi meminta `base64: true` (tetap `quality: 0.8`), mengunggah langsung dari `media.uri`, `await saveLocalFileToCache` sebelum render optimistik, dan memakai URL HTTPS hasil unggah pada `optimisticMsg.media_url` agar cache lokal langsung cocok dengan `expectedSize` dan tetap bisa fallback ke R2.

### F1b. Layar akun ditangguhkan
- `AccountSuspendedScreen` (+ `AccountSuspendedView` murni, teks `accountSuspendedCopy.ts`) menggantikan seluruh aplikasi bila moderator menangguhkan akun. Pemicu: HTTP 403 `ACCOUNT_SUSPENDED`, penutupan WebSocket **4004** (atau 4001 + alasan `ACCOUNT_SUSPENDED` dari server lama: WAJIB dicek sebelum cabang "sesi digantikan" yang menghapus kunci E2EE), dan flag `account_suspended` di `GET /api/auth/me`. `AuthContext.isAccountSuspended`; selama ditangguhkan `isAuthenticated=false` dan kunci E2EE lokal tidak disentuh. Aksi: ajukan banding (email), periksa status (`recheckAccountStatus`), keluar, hapus akun. Token tidak dicabut server saat penangguhan, jadi setelah dipulihkan aplikasi langsung berfungsi. Modul sinyal murni: `utils/accountSuspended.ts` (tes `account-suspended.test.js`). Alamat support satu sumber di `utils/supportContact.ts` (modul murni; `api/config.ts` mengekspor ulang) dan tertulis di pesan galat login yang ditolak karena penangguhan (`ACCOUNT_SUSPENDED_LOGIN_MESSAGE`).

### F2. Login dengan Google (Android; belum aktif sampai client ID diisi)
- **Library**: `react-native-nitro-google-signin` (Credential Manager) + `react-native-nitro-modules`, dipin exact. Hanya `services/googleAuth.ts` yang menyentuhnya; modul dimuat malas supaya build tanpa modul native tidak crash. Tombol Google hanya tampil bila `GOOGLE_AUTH_CONFIG.WEB_CLIENT_ID` (`api/config.ts`) terisi **dan** modul native ada (`isGoogleSignInAvailable()`).
- **Alur**: `loginWithGoogle()` (AuthContext) → `GOOGLE_NOT_LINKED` → `GoogleOnboardingScreen` (buat akun baru tanpa password, atau tautkan akun lama dengan username + password). ID token dipakai ulang untuk percobaan ulang (konflik 2 perangkat, `link_token` 5 menit yang habis) tanpa memunculkan pemilih akun lagi.
- **Akun tanpa password** (`user.has_password === false`): `DeleteAccountModal` dan `KeyConflictModal` meminta re-auth lewat pemilih akun Google (ID token baru, maks 5 menit di server) sebagai pengganti password; `deleteAccount`/`resetE2EEKeys` menerima `string | {password} | {googleIdToken}`.
- Langkah sesi bersama login/daftar/Google ada di `startSession` (AuthContext); jangan menggandakannya.
- **Pengumuman penautan (fase 3)**: `GoogleLinkBannerLayout` (membungkus `UpdateBannerLayout` di `App.tsx`) menampilkan banner bila `user.google_link_required_by` ada dan akun belum tertaut. Tingkat/teks/penunda dihitung `utils/googleLinkDeadline.ts` (murni, teruji); aksi "Hubungkan" lewat hook `useLinkGoogle` (dipakai juga Pengaturan). Tiga tingkat pertama bisa ditutup sementara (per akun), urgent/expired tidak.
- **Akun beku (fase 4)**: bila server membalas `google_link_frozen` (login//me) atau 403 `GOOGLE_LINK_REQUIRED` (API client) atau WebSocket menutup 4003 + alasan `GOOGLE_LINK_REQUIRED`, `AuthContext` mengubah `isAuthenticated` menjadi false dan `App.tsx` menampilkan `GoogleLinkRequiredScreen` (hubungkan Google / keluar / hapus akun). Sinyal global ada di `utils/linkFrozen.ts`. Selama beku E2EE/push/WS tidak diinisialisasi dan kunci lokal baru TIDAK boleh dibuat; setelah `linkGoogleToCurrentAccount` sukses state dikembalikan ke 'uninitialized' sehingga efek inisialisasi berjalan tepat sekali.
- **Tombol dan logo Google**: komponen di `src/components/google/` (logo resmi, `GoogleSignInButton`, `GoogleAccountChip`), warna merek dikurung di `src/theme/brand/google.ts`, tampilan global diatur di `googleUi.tsx` (ganti `buttonAppearance`/`renderLogo` untuk desain sendiri). Onboarding dipecah: `GoogleOnboardingView` (murni) + `GoogleOnboardingScreen` (logika) + `copy.ts` (teks). Lihat `mobile/DESIGN.md` bagian 7.
- Detail keputusan, bukti kompatibilitas, dan cara mengaktifkan: `docs/plans/backlog/GOOGLE_LOGIN.md` bagian 9.

### F3. Deep link dan intent filter (jebakan rilis)

- `handleDeepLink` di `App.tsx` urutannya: `/u/` (profil), `/join/<token>` (undangan grup privat → layar `Invite`), lalu `/g|sub|room/` (grup/forum, termasuk kode pendek).
- App Links `https://chat.wuzzhub.id/<prefix>` hanya membuka aplikasi untuk prefiks yang terdaftar: `/u`, `/g`, `/sub`, `/room`, `/join` (sejak 14 Nov 2026). Skema `wuzzchat://` menerima semua path.
- **Jebakan yang sama untuk `expo-iap` (Star Tahap 2b, 14 Nov 2026):** pin toko Play ada di plugin `app.json` dan **juga** baris `openiapStore=play` di `android/gradle.properties` lokal (tidak di-commit). Prebuild ulang menulisnya dari plugin.
- **Jebakan:** rilis memakai `mobile/android/` hasil `expo prebuild` yang di-gitignore dan **tidak** di-prebuild ulang oleh skrip rilis. Prefiks baru wajib ditambahkan di `app.json` (sumber kebenaran) **dan** di `android/app/src/main/AndroidManifest.xml` lokal, atau jalankan prebuild; kalau tidak, tautan https terbuka di browser.

### G. Community Social Feed & Viral Share Loop (Milestone M-Mobile-9)

- `services/feedSession.ts` memisahkan pembatalan pembacaan saat izin berubah dari pembatalan terbit dan hapus saat akun berganti. Kedua operasi tulis mengembalikan konfirmasi tanpa menyalurkan objek lama ke UI.
- `LinkPreviewCard` untuk postingan pribadi memakai `fetchPersonalPreview` tanpa cache melalui POST dan hanya merender teks. Pertahankan batas konkurensi bersama tiga permintaan dan pembatalan saat komponen dilepas.
- **Isolasi Feed Fase 1.** `FeedContext.tsx` mengikat `services/feedSession.ts` ke akun dan sesi. Hanya Resmi memakai disk (50 item). Dua tab lainnya menyimpan hingga 150 item per tab di memori, dibersihkan saat hak bisa berubah. Revalidasi berkala memeriksa ID bersamaan, tanpa isi postingan.
- Saat revalidasi gagal, sesi langsung membuang konten pribadi dan menjadwalkan pemuatan ulang terbatas untuk tab yang sedang terlihat. Timer dibatalkan saat fokus, tab, aplikasi atau akun berganti. Respons baru tetap perlu melewati pemeriksaan server.
- **Transisi daftar dan media**: `FeedScreen.tsx` mempertahankan FlatList terukur dan posisi gulir native per tab yang pernah dibuka dalam akun tersebut. Hanya daftar aktif yang terlihat dan menerima input. Tab tujuan yang masih kosong saat dimuat menampilkan skeleton. Pemutar inline dilepas saat meninggalkan Resmi. Like terkunci per ID selama permintaan aktif, dan penghapusan optimistis hanya menyembunyikan item selama permintaan berjalan.
- **Berbagi Feed.** `utils/feedShare.ts` mengirim referensi saja. `hooks/useFeedPost.ts` memeriksa sesi dan fokus untuk kartu chat dan pembaca. `utils/feedImage.ts` membatasi header JWT ke jalur gambar API, dengan cache gambar pribadi dimatikan. [Kontrak dan batas offline](../domains/COMMUNITY_FEED.md).

---

## 📂 3. Peta Direktori Klien Mobile (`mobile/`)

```text
mobile/
├── DESIGN.md                   # Standar resmi sistem desain mobile (Aurora Dark Mode)
├── App.tsx                     # Entrypoint, Navigation Container, Global Modals
├── app.json                    # Konfigurasi Expo & Android Permissions (Camera, Audio, Notifications)
├── google-services.json        # Kredensial client Firebase FCM Android
├── src/
│   ├── api/
│   │   ├── client.ts           # Axios REST client (User-Agent: WuzzChat-Mobile/1.0, X-Device-Platform: android)
│   │   ├── feed.ts             # API client untuk Community Social Feed
│   │   ├── invites.ts          # Tautan undangan grup privat (V2 Tahap 1): kelola tautan, pratinjau, ajukan, batal
│   │   ├── stars.ts            # Star & grup berbayar (V2 Tahap 2a/2b): dompet (+utang), Star diterima, harga grup, bayar akses (Idempotency-Key), paket & kirim pembelian Play; 404 = sembunyikan UI
│   │   ├── links.ts            # Tautan pendek grup/forum (pola kode menerima huruf `i` sejak 14 Nov 2026)
│   │   ├── messages.ts         # API client riwayat obrolan & direct chat
│   │   └── types.ts            # Type definitions API, User, Feed, & Error response
│   ├── context/
│   │   ├── AuthContext.tsx         # Session management, Trusted Device E2EE state, login/logout
│   │   ├── ConversationContext.tsx # Global conversations cache, SWR, unread counts (M-Mobile-8.15)
│   │   ├── MessageContext.tsx      # Provider + aksi stabil + hook useRoomMessages/useMessageActions
│   │   ├── messageStore.ts         # Store pesan per-room di luar React (subscribe/setSlice)
│   │   ├── FeedContext.tsx         # Community Social Feed SWR cache & like/comment sync
│   │   ├── CallContext.tsx         # WebRTC voice call peer connection & audio manager
│   │   └── DeviceContext.tsx       # Device identification & platform state
│   ├── navigation/
│   │   ├── AppNavigator.tsx        # Native Stack Navigator (slide_from_right)
│   │   └── MainTabNavigator.tsx    # Floating Pill Bottom Tab dengan indikator kapsul meluncur (Obrolan, Feed, Panggilan, Pengaturan)
│   ├── screens/
│   │   ├── LoginScreen.tsx         # Login UI & Multi-device override confirmation
│   │   ├── RegisterScreen.tsx      # Pendaftaran akun baru
│   │   ├── RecentChatsScreen.tsx   # Fullscreen chat list, debounced search, pill filters, FAB (+ Chat)
│   │   ├── ChatScreen.tsx          # Fullscreen active chat room, timeline, voice notes, attachments
│   │   ├── FeedScreen.tsx          # Community Social Feed timeline (Terbaru, Jelajah, Resmi)
│   │   ├── InviteScreen.tsx        # Undangan grup privat dari /join/<token>: pratinjau, Ajukan Bergabung, status menunggu/ditolak; mode paid: Bayar N Star & Masuk
│   │   ├── StarsScreen.tsx         # Saldo Star, Star diterima (mitra kreator), Riwayat Star (route Stars; pintu dari Pengaturan bila STARS_ENABLED)
│   │   ├── CallsHistoryScreen.tsx  # Riwayat panggilan WebRTC tersimpan di SQLite & dialer
│   │   ├── SettingsScreen.tsx      # Pengaturan akun, E2EE keys, perangkat tertaut, cache storage
│   │   └── UserProfileScreen.tsx   # Profil publik modular, avatar, bio, medsos, & E2EE fingerprint
│   ├── components/
│   │   ├── ChatInputBar.tsx        # Input teks, tombol mic voice note, panel media picker
│   │   ├── MessageBubble.tsx       # Bubble chat mobile, receipts centang, quote view
│   │   ├── InviteLinkSection.tsx   # Kartu "Tautan Undangan" di Info Grup (admin grup privat) + pintu ke JoinRequestsModal
│   │   ├── PaidGroupSection.tsx    # Kartu "Grup Berbayar" di Info Grup (creator grup privat yang mitra kreator; tersembunyi bila sakelar mati)
│   │   ├── JoinRequestsModal.tsx   # Tinjau permohonan bergabung forum privat (sub_) dan grup privat (grp_)
│   │   ├── CreatePostModal.tsx     # Modal buat postingan feed komunitas (teks, media, char counter)
│   │   ├── PostCommentsModal.tsx   # Modal thread komentar feed dengan cursor-based infinite scroll
│   │   ├── SharePostToChatModal.tsx# Modal bagikan postingan feed ke obrolan chat
│   │   ├── MediaViewerModal.tsx    # Penampil media fullscreen interaktif (pinch-to-zoom, pan 2D)
│   │   ├── IncomingCallModal.tsx   # Dialog panggilan masuk Aurora Dark Mode
│   │   └── ActiveCallOverlay.tsx   # Overlay panggilan aktif, mute mic, timer
│   └── services/
│       ├── websocket.ts            # WebSocket service dengan reconnect backoff deterministik
│       ├── webrtcService.ts        # WebRTC voice call peer connection & audio manager
│       ├── sqliteStorage.ts        # Persistensi lokal SQLite (WAL Mode) isolasi per user
│       ├── secureStorage.ts        # Wrapper hardware Keystore / Keychain
│       ├── notificationService.ts  # Registrasi token FCM & foreground handler
│       └── notificationBackgroundTask.ts # Zero-knowledge background push decryptor
```

---

## 🧪 4. Testing & Build Klien Mobile

1. **Typecheck & Linter**:
   ```bash
   cd mobile && npx tsc --noEmit
   ```
   **Uji unit logika (tanpa perangkat)**: `cd mobile && npm run test:unit` menjalankan `mobile/scripts/test/*.test.js` terhadap modul `src/` ASLI dengan modul native diganti tiruan dalam memori (`_harness.js`): penulisan pesan ke SQLite (`sqlite-storage`), kunci AES room (`room-key-store`), antrean tulis, store pesan, dan pengenal pesan terkunci. Jalankan setelah mengubah `sqliteStorage.ts`, `roomKeyStore.ts`, `crypto.ts`, `secureStorage.ts`, atau `messageStore.ts`. Skrip sandbox Python di `mobile/scripts/sandbox/` membuktikan perilaku SQLite (WAL, vacuum, biaya tulis).
2. **Build APK uji tanpa bump (ABI splits ~29 MB & ~26 MB)**:
   ```bash
   cd mobile/android && ./gradlew assembleRelease -PskipSmartBump -x :app:uploadCrashlyticsMappingFileRelease
   ```
   AI boleh menjalankan build ini jika pengguna memintanya secara eksplisit. Di laptop pengembangan, jalankan `./docs/local/build-apk-qa.py build` dari root repo agar signing memakai GNOME Keyring. Untuk build, instal, dan uji buka aplikasi, gunakan `./docs/local/build-apk-qa.py build --install --smoke`. Panduan signing lokal dan verifikasi versi ada di `docs/local/APK_BUILD_NO_BUMP.md`.
   *Output APK berlokasi di*: `mobile/android/app/build/outputs/apk/release/`
   - `app-arm64-v8a-release.apk` (29,2 MB — untuk 95%+ smartphone modern)
   - `app-armeabi-v7a-release.apk` (26,5 MB — cadangan HP lawas 32-bit)
   - Ukuran di atas (terukur 4 Okt 2026, v1.17.0 build 25) sudah memakai kompresi `.so`: plugin `withAndroidReleaseOptimization` mengompres pustaka native di dalam APK untuk `assembleRelease` (`useLegacyPackaging=true`, otomatis dari nama task). Tanpa kompresi: arm64 52,5 MB dan armeabi-v7a 39,5 MB (naik ±5 MB dari catatan lama 47/35 MB, kemungkinan besar karena `expo-image`; belum diverifikasi dengan APK pembanding).
   - Konsekuensi: HP mengekstrak `.so` saat instal, sehingga ruang terpakai arm64 ±65,9 MB (dibanding ±51,3 MB tanpa kompresi). Cold start tidak memburuk (median 911 ms vs 969 ms, `am start -W`, 5 kali; selisih kecil).
   - Rincian APK arm64 tanpa kompresi: pustaka native 38,2 MB (73%; terbesar `libjingle_peerconnection_so` WebRTC 11,4 MB, `libreactnative` 7,0 MB, `libbarhopper_v3` ML Kit 4,95 MB), dex 6,9 MB, bundle JS Hermes 3,1 MB. Lazy-load JS tidak mengecilkan APK karena porsinya ada di pustaka native.
   - Matikan kompresi dengan `-Pwuzz.compressNativeLibsInApk=false`. `bundleRelease` (AAB Play) tidak pernah dikompres: Play sudah mengompres unduhan dan `.so` mentah menjaga ruang terpakai di HP kecil. Gradle mencetak `📦 [Native libs] ...` saat konfigurasi sebagai konfirmasi. Berlaku setelah `expo prebuild`; `android/` hasil generate diabaikan git.
3. **Build Android App Bundle untuk Google Play Store (Single .aab; terukur 4 Okt 2026, v1.17.0 build 25: **52,4 MB** / 54.985.529 byte, arm64-v8a + armeabi-v7a)**:
   ```bash
   cd mobile/android && ./gradlew bundleRelease
   ```
   *Output AAB*: `mobile/android/app/build/outputs/bundle/release/app-release.aab`
   *Catatan pemeriksaan AAB (4 Okt 2026)*: berkas `.so` di dalam arsip AAB bertanda DEFLATED (52 berkas, 63,4 MB mentah → 27,5 MB di arsip); ini wajar dan BUKAN bukti kompresi aktif. Penanda yang benar adalah `BundleConfig.pb` (`UncompressNativeLibraries` aktif), yang membuat APK hasil Play menyimpan `.so` tanpa kompresi. Ukuran unduhan per perangkat baru bisa dipastikan lewat `bundletool` atau Play Console.
4. **Instalasi USB Debugging ke HP Fisik Modern**:
   ```bash
   adb install -r mobile/android/app/build/outputs/apk/release/app-arm64-v8a-release.apk
   ```

### Sistem Ikon (Wuzz Icon)
- Jangan memakai emoji untuk ikon UI baru. Pakai `<Icon name="..." />` (`mobile/src/components/Icon.tsx`) atau `<IconText icon="...">` untuk teks berikon.
- Semua ikon didefinisikan di `mobile/src/components/icons/registry.ts` (path `d`, kanvas 24×24, outline tipis, ujung membulat). Menambah/mengganti ikon cukup mengedit file ini.
- `IconText` juga memetakan emoji di awal string ke ikon (`EMOJI_TO_ICON`), berguna untuk string data. Emoji untuk picker, reaksi, dan notifikasi tetap emoji.


## Forum Completion Loop — Paket B (18 Oktober 2026)

`ForumBubble` memiliki snapshot Forum Saya per sesi yang dipakai daftar, badge, dan pintasan review; `forumLifecycle.ts` menjaga urutan response dan cancellation. Refresh pada fokus/foreground, membuka sheet dan setelah review/hapus/penutupan arsip; tanpa interval polling. Kegagalan menyembunyikan snapshot/badge sampai retry; token berbeda langsung menyembunyikan data lama. Review memakai target Paket A, memori terbit memakai ID langsung. Badge terbatas pada forum yang diikuti dalam respons 300 item.

Hasil tes dan batas verifikasi: [rencana Forum Completion Loop](../plans/archived/28-10-2026-backlog-selesai/FORUM_COMPLETION_LOOP.md). Paket B belum diuji di perangkat; uji notifikasi nyata Paket A tetap ditunda pengguna. Deploy/APK dilakukan pengguna; tidak ada perubahan versi atau data produksi.

## Forum Completion Loop — Paket C (19 Oktober 2026, lokal)

`GET /api/messages?room_id=sub_…&message_id=…` memperluas history untuk konteks sumber: maksimal 20 pesan sebelum/sesudah + anchor, berurutan waktu/ID. SQL memeriksa pasangan room/message, tenant user/forum/induk, membership forum dan induk, cutoff history viewer, serta penghapusan viewer/semua. Memori tidak memberikan akses tambahan ke forum privat. Forum berakhir tetap readable; aturan mutasi lama dipertahankan.

Detail/review Memori mobile/web menyediakan **Lihat Pesan Asli**, navigasi forum, scroll/highlight sementara, serta galat sumber tidak tersedia atau coba lagi manual untuk gangguan jaringan. Jendela konteks terpisah dari cache history terbaru; request dibatalkan saat target/sesi berganti dan hasil terlambat diabaikan. Web memakai lifecycle Forum Saya, istilah yang sama, dan gate `memory_enabled`; deep link/notifikasi A dan lifecycle/badge B dipertahankan.

Tes otomatis lulus; Paket C belum diuji di APK/browser interaktif/E2E atau PostgreSQL produksi. Deploy backend/frontend dan APK baru dilakukan pengguna. Rincian kontrak, tes, dan batas verifikasi: [rencana Forum Completion Loop](../plans/archived/28-10-2026-backlog-selesai/FORUM_COMPLETION_LOOP.md#paket-c--implementasi-lokal-19-oktober-2026). Catatan “Paket B belum diuji di perangkat” di entri historis sebelumnya sudah digantikan oleh hasil HP B pada akhir rencana; badge >0/review B dan notifikasi nyata A tetap belum terverifikasi.
