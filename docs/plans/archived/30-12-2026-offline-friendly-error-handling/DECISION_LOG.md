# Decision Log — Offline & User-Friendly Error Handling Hardening

## DEC-ERR-01: Dual-Layer Protection (Sanitize at Transport + Defense-in-Depth Helper at UI)
- **Keputusan**: Menyanitasi error di gerbang utama (`apiClient`, `media.ts`, `apiRequest`, `follows.ts`) **DAN** menyediakan helper `getUserErrorMessage` / `getWebErrorMessage` untuk seluruh screen/modal/SDK.
- **Alasan**: Menghilangkan ~35+ kebocoran `apiClient` secara instan sambil menutup semua jalur non-`apiClient` (LiveKit, WebRTC, ExoPlayer, `expo-iap`, `WebView`, `expo-audio`, `expo-notifications`) dengan satu kontrak terpusat.

## DEC-ERR-02: `ApiError` Mengisi `.detail` dan `.message` dengan Pesan Ramah
- **Keputusan**: Tambahkan field opsional `message?: string` pada `ApiError` yang diset identik dengan `detail` hasil sanitasi.
- **Alasan**: Di mobile terdapat dua pola lama (`err?.detail` dan `err?.message`). Mengisi keduanya membuat seluruh kode legacy tetap aman dan tidak kehilangan pesan validasi backend yang memang layak dibaca user (seperti `"Password salah"` atau `"Username sudah digunakan"`).

## DEC-ERR-03: Pisahkan `callerAborted` (`REQUEST_ABORTED`) vs `timedOut` (`408`)
- **Keputusan**: Di `mobile/src/api/client.ts`, bedakan apakah abort dipicu timer timeout internal atau `options.signal` (user keluar dari layar).
- **Alasan**: Mencegah pesan palsu *"Permintaan habis waktu"* muncul hanya karena navigasi antar layar, sambil tetap men-reject promise agar `api-cancellation.test.js` dan guard `controller.signal.aborted` tetap bekerja identik.

## DEC-ERR-04: Pertahankan Kontrak Error Code Backend, Tutup Kebocoran `err.Error()` SQL/Internal
- **Keputusan**: Di `backend/internal/api/`, jangan ubah field `code`/`error` sentinel yang sudah dipakai alur bisnis (`DEVICE_LIMIT_REACHED`, `KEY_ALREADY_REGISTERED`, `FOLLOW_*`). Bungkus semua catch-all `err.Error()` dengan `safePublicError(err, fallback)` yang mencatat error asli ke server log dan mengembalikan pesan ramah ke client.
- **Alasan**: Nol breaking change terhadap APK lama maupun test suite backend yang sudah ada, namun menutup 100% kebocoran `pq:` / `sql:` / `context deadline exceeded`.

## DEC-ERR-05: Offline State Bersih + Tombol "Coba Lagi" di `GroupInfoScreen` & `GroupSettingsScreen`
- **Keputusan**: Saat `group === null` dan gagal muat awal karena offline/server, tampilkan kartu offline state yang bersih beserta tombol **"Coba lagi"** alih-alih merender placeholder `"Grup · 0 anggota"` atau form pengaturan yang seluruh switchnya mati.
- **Alasan**: Menghilangkan kebingungan user yang mengira grupnya hilang/kosong ketika internet terputus.

## DEC-ERR-06: Hasil Audit 5-Sumbu & Remediasi 22 Temuan
- **Strict Native SDK Allowlist (`getNativeSdkErrorMessage`)**: Jalur SDK native (LiveKit, R2 PUT, Play Billing, `expo-audio`) tidak pernah mengeluarkan pesan validasi bisnis dari backend; kini hanya memetakan offline/timeout/cancel dan selalu kembali ke fallback ramah (mencegah kebocoran `javax.net.ssl.*`, IPv4 R2, `Billing client not ready`, `Prepare failed`).
- **HTTP 429 Passthrough & Tight Regex**: Pesan kuota/cooldown spesifik backend pada HTTP 429 tetap ditampilkan; regex `offline`/`timeout` dipersempit ke frasa jaringan/timeout teknis agar pesan bisnis seperti `"Pengguna sedang offline"` tidak salah tertimpa.
- **HTTP 500 Always-Fallback & Safe Logging di Backend**: Semua HTTP 500 memakai `logAndFallback500` (0% refleksi `err.Error()`), dengan `sanitizeLogLine` (strip `\r\n`, cap 512 byte) untuk mencegah CRLF log forging & bloat disk VPS.
- **Abort Safety**: `GroupPreviewModal`, `JoinRequestsModal`, `SubGroupListModal`, `CreateSubGroupModal` mengandalkan `timeoutMs` 15s bawaan `apiClient` + `isAbortedByCaller` sehingga pesan idempotensi timeout pembayaran Star tetap akurat.
