# Decision Log — Konfirmasi Keluarkan Peserta Voice Room (Sementara vs Permanen)

## DEC-01: Zero-Migration `allow_rejoin` via Variadic Optional Param
- **Date**: 30-12-2026
- **Decision**: Gunakan parameter variadic `allowRejoin ...bool` di `VoiceStore.KickParticipant` & `Service.KickParticipant` serta field JSON opsional `allow_rejoin` di endpoint `/kick` (default `false`).
- **Rationale**: 0 perubahan skema database, 100% kompatibel dengan APK lama maupun seluruh caller/test Go lama, tiket berbayar tetap terjaga pada kick sementara, dan speaker podcast yang di-kick sementara turun menjadi `listener` saat rejoin.

## DEC-02: Custom Flush-Bottom Sheet `VoiceKickConfirmModal` (Bukan `Alert.alert`)
- **Date**: 30-12-2026
- **Decision**: Gunakan komponen bottom sheet khusus ber-kartu opsi (ikon `exit` amber untuk **Sementara** + sub-teks kecil `Bisa join lagi`, ikon `ban` merah untuk **Permanen** + sub-teks kecil `Tidak bisa join lagi di sesi ini`, dan tombol sekunder **Batal**) dengan conditional mount agar memenuhi standar Fabric, Light/Dark WCAG AA, dan permintaan tipografi pengguna.

## DEC-03: Audit Remediation (Meeting Rejoin Role Restore, Unicast Kick Alert via `NotifyUser`, & Modal `ScrollView`)
- **Date**: 30-12-2026
- **Decision**:
  1. Di `JoinRoom` (`backend/internal/voice/service.go`), pulihkan `role = speaker` dan `canSpeak = true` saat peserta rejoin mode **Meeting** pasca kick sementara (tetap mempertahankan `isMutedByHost`).
  2. Di `BroadcastVoiceEvent` (`backend/internal/ws/voice_broadcast.go`), kirim `EventVoiceKicked` via `hub.NotifyUser(ev.TargetUserID, msg)` agar target tetap menerima alert sementara/permanen walau sedang me-minimize ruang suara di layar chat lain.
  3. Di `VoiceKickConfirmModal.tsx`, bungkus opsi dengan `ScrollView` (`flexShrink: 1`) dan bersihkan state `submittingMode` sebelum `onClose()`.
