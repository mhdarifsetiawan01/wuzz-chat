# Implementation Summary — Konfirmasi Keluarkan Peserta Podcast & Meeting (Sementara vs Permanen)

- **Status**: `IN PROGRESS`
- **Date**: `30-12-2026`
- **Branch**: `dev`
- **Objectives**:
  1. Menambahkan dukungan kick **Sementara (`allow_rejoin: true`)** vs **Permanen (`allow_rejoin: false`)** pada backend Go dengan 0 perubahan schema DB dan 100% kompatibilitas APK lama.
  2. Membedakan notifikasi peserta yang dikeluarkan sementara (*masih bisa join lagi*) vs permanen (*tidak bisa join lagi di sesi ini*).
  3. Mengganti eksekusi kick langsung tanpa konfirmasi di `VoiceRoomScreen.tsx` dengan bottom sheet khusus `VoiceKickConfirmModal.tsx` (avatar peserta, kartu opsi **Sementara** + sub-teks kecil `Bisa join lagi`, kartu opsi **Permanen** + sub-teks kecil `Tidak bisa join lagi di sesi ini`, tombol **Batal**, Light & Dark WCAG AA, flush-bottom edge-to-edge, anti double-tap).
