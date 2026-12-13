# Handover — Mobile Ongoing Call Foreground Service & Resilience

- **Status**: Semua kode + 4 perbaikan forensik live device selesai & lulus test otomatis; menunggu pengujian APK terbaru & konfirmasi "selesai" dari pengguna.
- **Bukti Verifikasi (*terbukti* di HP Realme RMX3506 & Log VPS Read-Only)**:
  - `OngoingCallService` FGS `microphone`, `exported=false` (IPC ditolak OS), `VISIBILITY_PRIVATE` + public version generik, 0 PII di logcat, 0 `FLAG_SHOW_WHEN_LOCKED`, 0 WakeLock leak di seluruh siklus panggilan, `0 underruns` WebRTC audio selama ~36 detik, Back button guard lulus, 0 `AudioTrack` leak di `AudioFlinger`, dan `setSpeakerphoneOn(false)` (`FORCE_NONE`) kembali bersih pasca-panggilan.
  - Log VPS read-only (`docker logs --since 1h wuzz-backend`): 0 peringatan SDP Offer > 3500 bytes; FCM `call_incoming` sukses terkirim utuh.
- **Bukti Verifikasi Otomatis (*tes saja* untuk perbaikan SDP CRLF cold-start)**:
  - `cd mobile && npx tsc --noEmit` → 0 errors (PASS)
  - `cd mobile && npm run test:unit` → 50/50 berkas uji lulus (termasuk `notification-target.test.js` & `call-lifecycle.test.js`).
- **Belum Teruji di Perangkat (*belum*)**:
  - Uji panggilan cold-start (angkat dari notifikasi saat aplikasi tertutup) setelah perbaikan `notificationTarget.ts` & `extractRawSDP()` di-rebuild ke APK.
- **Catatan Play Console**:
  - Rilis berikutnya memerlukan pengisian formulir deklarasi Foreground Service (`microphone`) di Google Play Console sebelum promosi ke Produksi.
