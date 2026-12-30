# Decision Log — WS Room Leave & Background Idle Disconnect

## DEC-01 — Perluasan `TypeLeave` dengan `room` Opsional (100% Backward-Compatible)
- **Keputusan**: Menggunakan event yang sudah ada `TypeLeave` (`"leave"`): bila `msg.Room != ""` hanya memanggil `Hub.LeaveRoom(c, msg.Room)` tanpa menutup socket; bila `msg.Room == ""` tetap `c.conn.Close()`.
- **Alasan**: Tidak perlu menambah tipe event protokol baru yang membingungkan dan menjaga 100% kompatibilitas dengan Web serta APK versi sebelumnya.

## DEC-02 — Dual-Layer Protection untuk Call, Podcast, Meeting, & Live
- **Keputusan**: Semua operasi `leaveRoom` dan background idle disconnect wajib lolos fungsi terpusat `isAnyMediaSessionActive()` yang memeriksa `mediaSessionGuard.isCallActive()`, `mediaSessionGuard.isVoiceActive()`, `mediaSessionGuard.isLiveActive()`, dan `getActiveMediaOwner() !== null`.
- **Alasan**: Menjamin pengguna yang tidak sengaja menekan tombol Back sampai aplikasi masuk background (`moveTaskToBack`) saat sedang telepon, podcast, meeting, atau live streaming tidak pernah mengalami putus sinyal WebRTC maupun event room.

## DEC-03 — Dua Tahap Saat Masuk Background (`leaveRoom` t=0ms + Idle Disconnect t=5s)
- **Keputusan**: Saat `AppState` berubah ke `'background'` dan tidak ada sesi media aktif:
  1. Di `t = 0ms`, langsung kirim `{ type: 'leave', room: currentRoomId }` agar server segera mengeluarkan perangkat dari `onlineIDs` room sehingga FCM push (termasuk `@mention` personal menembus mute) aktif seketika.
  2. Di `t = 5000ms` (bila masih di `background` & tetap bebas media), tutup socket WS dengan flag `isBackgroundIdle = true` (tidak reconnect otomatis di background) agar hemat baterai HP, status online DM akurat, dan menghemat koneksi server VPS.
  3. Saat kembali ke `'active'`, timer dibatalkan, reconnect langsung dijalankan jika sempat tertutup, dan `ChatScreen` melakukan `joinRoom` ulang tanpa duplikasi.
- **Alasan**: Jeda 5 detik mencegah churn reconnect saat user hanya melirik panel notifikasi atau berpindah aplikasi sesaat, sementara `leaveRoom` instan di t=0ms memastikan push notifikasi tidak pernah tertinggal.

## DEC-04 — Detach Socket Instan pada Background Idle Close (Self-Review)
- **Keputusan**: Saat timer idle 5 detik memicu penutupan WS di background, `this.ws` langsung di-detach (`const closingWs = this.ws; this.ws = null; this.setState('disconnected'); closingWs.close(1000, 'BACKGROUND_IDLE')`).
- **Alasan**: Jika user kembali membuka aplikasi tepat 1ms setelah `close()` dipanggil sebelum TCP FIN selesai, `initSocket()` langsung membuat koneksi baru secara deterministik dan `onclose` socket lama otomatis diabaikan oleh guard `if (this.ws !== ws) return;`.

## DEC-05 — Remedi Audit Pass ke-2 (Wake `ensureConnected` & Resync Daftar Chat Saat Reconnect)
- **Temuan & Remedi**:
  1. **Incoming Call Wake (Major)**: `websocketClient.ensureConnected()` kini langsung membangunkan koneksi (`isBackgroundIdle = false` + `initSocket()`) jika socket sedang diparkir oleh background idle, sehingga penerimaan panggilan masuk dari FCM tidak pernah menunggu timeout 5 detik.
  2. **Home Sync on Resume (Major)**: `ConversationContext.tsx` kini memantau `websocketClient.onStateChange` dan menjalankan `refreshConversations(true)` saat transisi ke `'connected'` setelah reconnect dari background idle — sehingga pesan baru & badge `@angka` yang masuk saat aplikasi di background langsung sinkron otomatis di Daftar Chat tanpa perlu pull-to-refresh.
  3. **Clean Code (Minor)**: Menghapus method tidak terpakai `isMediaSessionKeepingSocketAlive` dari `websocket.ts`.
