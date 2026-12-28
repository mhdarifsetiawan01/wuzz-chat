# Backlog: Balas Chat Langsung dari Bar Notifikasi (Direct Reply & Mark as Read)

> **Status:** 🔮 **BACKLOG / BELUM DIKERJAKAN** (dicatat 28 Des 2026 atas arahan pengguna — jangan dieksekusi sebelum diminta eksplisit).

## 1. Ringkasan Kebutuhan Awal (Terkonfirmasi 28 Des 2026)

Pengguna menginginkan notifikasi pesan chat di Mobile dapat ditindaklanjuti langsung dari *notification shade* (seperti WhatsApp/Telegram) tanpa harus membuka aplikasi:

- **Ruang Lingkup Chat:** Berlaku untuk **Chat Pribadi (DM)** dan **Grup**.
- **Tombol Aksi di Notifikasi (2 tombol):**
  1. **Balas (*Direct / Inline Reply*)** — mengetik & mengirim pesan balasan langsung dari bar notifikasi.
  2. **Tandai Dibaca (*Mark as Read*)** — menandai pesan sudah dibaca & mengirim read receipt tanpa membuka ruang obrolan.

## 2. Pertanyaan Lanjutan yang Masih Perlu Dikonfirmasi (Sebelum Spek/Plan)

Sesi `interview-me` baru sampai 1 pertanyaan ketika ditunda ke backlog. Saat fitur ini dibuka kembali, konfirmasi minimal poin berikut:

1. **Perilaku pasca-balas:** Apakah pengiriman wajib 100% senyap di background (tidak membuka app, notifikasi langsung update menampilkan *"Anda: ..."* dalam gaya `MessagingStyle`), atau boleh menutup notif setelah terkirim?
2. **Target Platform:** Android saja dulu, atau sekalian iOS (`UNTextInputNotificationAction`)?
3. **Skenario Gagal & Keamanan Lock Screen:**
   - Bagaimana perilaku saat offline / server lambat (timeout -> notif gagal + tombol coba lagi, atau antre ke SQLite outbox)?
   - Apakah Direct Reply diizinkan di *lock screen* sebelum perangkat dibuka, atau mengikuti pengaturan privasi OS?

## 3. Catatan Arsitektur Awal (Observasi Kode 28 Des 2026)

- **Notifikasi Mobile Saat Ini:** Menggunakan `expo-notifications` (`~57.0.21`) + `expo-task-manager` (`mobile/src/services/notificationBackgroundTask.ts`) dengan alur *data-only silent FCM push → dekripsi E2EE di background → tampilkan notifikasi lokal*.
- **Tantangan Teknis yang Harus Dirancang Nanti:**
  1. **Silent Background Execution (Android):** Perlu diverifikasi apakah `expo-notifications` `textInput` action cukup berjalan senyap saat app *killed*, atau memerlukan Android native `BroadcastReceiver` + `RemoteInput` + `NotificationCompat.MessagingStyle` (atau config plugin khusus / Headless JS) agar tidak membuka `MainActivity`.
  2. **Jalur Kirim Pesan di Background:** Saat ini pengiriman pesan chat utamanya lewat WebSocket; di background/app mati, perlu dievaluasi endpoint REST `POST /api/messages` (dengan auth JWT + validasi membership/block/mute grup) agar pengiriman instan, hemat baterai, dan tahan jaringan lambat (*timeout* eksplisit).
  3. **E2EE DM di Background:** Untuk chat DM terenkripsi, balasan dari background harus mengenkripsi teks menggunakan `roomKeyStore` / kunci E2EE lokal (`secureStorage`) + kunci publik lawan bicara sebelum dikirim ke backend, lalu menyimpan salinan pesan ke SQLite lokal (`sqliteStorage.ts`) agar timeline sinkron saat aplikasi dibuka.
  4. **Mark as Read:** Dapat memanfaatkan `POST /api/messages/receipt` yang sudah ada + pembatalan notifikasi grup/room terkait.
