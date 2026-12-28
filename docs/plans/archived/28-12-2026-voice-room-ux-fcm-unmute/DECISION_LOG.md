# Decision Log — Voice Room UI/UX Polish & FCM Notification Fix

## DEC-VRP-001: Pola `SafeAreaInsetsContext.Provider` untuk `GlobalVoiceMiniBarLayout`
- **Context**: `GlobalVoiceMiniBar` dirender sebagai sibling di atas layar-layar utama di `App.tsx`, sehingga `insets.top` diaplikasikan dua kali (di mini bar dan di setiap screen di bawahnya), menciptakan celah kosong gelap ~45–55px.
- **Decision**: Mengubah `GlobalVoiceMiniBar` menjadi wrapper `GlobalVoiceMiniBarLayout` yang menyediakan `SafeAreaInsetsContext.Provider value={visible ? { ...insets, top: 0 } : insets}`, persis seperti pola eksisting `UpdateBannerLayout` dan `GoogleLinkBannerLayout`.
- **Consequence**: Semua banner dan layar di bawahnya (Home, ChatScreen, dll.) otomatis merapat mulus tanpa celah saat mini bar tampil, dan kembali normal saat mini bar disembunyikan.

## DEC-VRP-002: Backward-Compatible FCM Payload untuk `voice_room_card`
- **Context**: Saat Meeting/Podcast dimulai, `PersistAndBroadcastVoiceCard` mengirim pesan `From: "server"`, `Nickname: "Sistem"`, `MediaType: "voice_room_card"`. Akibatnya `NotifyOfflineRecipients` dan `notificationBackgroundTask.ts` jatuh ke cabang `default` dan menampilkan notifikasi **"Sistem: 📎 Mengirim lampiran"**.
- **Decision**:
  1. Resolve nama grup via `SetGroupTitleResolver` pada `push.Service` (di-wire ke `groupStore.GetGroupSummary` di `wire.go`) dan isi ke `Title` serta `Data["sender_nickname"]`.
  2. Format body menjadi `"🎙️ Meeting dimulai: <judul>"` / `"🎧 Podcast dimulai: <judul>"`, taruh di `Body` dan `Data["encrypted_content"]`, kosongkan `Data["media_type"]` pada payload push (sambil tetap menyertakan `event_type: "voice_room_started"` dan `voice_mode`), sehingga APK lama yang belum diupdate juga langsung menampilkan notifikasi bersih setelah VPS deploy.
  3. Di mobile `notificationBackgroundTask.ts`, tetap tangani `media_type === 'voice_room_card'` dan `event_type === 'voice_room_started'` secara eksplisit (defense-in-depth).

## DEC-VRP-003: Status Aktif Meeting/Podcast Gaya WhatsApp di Daftar Chat
- **Context**: Pill `AUDIO` di sebelah tag `Group` terasa generik, mempersempit ruang nama grup, dan tag `Group` ikut terpotong menjadi `Grou` pada nama grup panjang. Sementara `System: Meeting: ...` terlihat teknis.
- **Decision**: Hapus pill `AUDIO`, kunci `flexShrink: 0` pada tag `Group`, tampilkan status aktif berwarna aksen + jumlah peserta pada baris preview (`Meeting · N joined` emerald / `Podcast · N joined` ungu) menggunakan `activeVoiceByGroup[gid]` yang sudah tersedia di `RecentChatsScreen`, dan hilangkan prefix `System:` pada preview kartu arsip `voice_room_card`.

## DEC-VRP-004: `Unmute All` Host Toggle & Privacy-Safe Restore
- **Context**: `MuteAll` menetapkan `is_muted_by_host = TRUE` dan mencabut `canPublish` LiveKit untuk semua peserta non-host, namun tidak ada aksi `UnmuteAll` sehingga Host terjebak harus meng-unmute peserta satu per satu (dan di mode Meeting banner raise hand bahkan tidak tampil).
- **Decision**: Tambah endpoint `POST /api/voice-rooms/{id}/unmute-all` yang mencabut `is_muted_by_host` dan memulihkan `canPublish` LiveKit sesuai `computeCanPublish` (Meeting: semua speaker non-host; Podcast: hanya speaker berizin). Di mobile, tombol dock Host otomatis beralih `Mute All` ⇄ `Unmute All` ketika seluruh target peserta sedang dibisukan oleh host, dan `queueBanner` juga ditampilkan di mode Meeting saat `raisedCount > 0`. Mic lokal peserta tetap muted hingga peserta mengetuk Mic sendiri (menjaga privasi agar tidak *hot-mic* otomatis).
