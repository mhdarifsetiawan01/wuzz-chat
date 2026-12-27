# Rencana Backlog: Polish UI/UX Gelembung Chat Saat Pesan Dikirim (*Mobile Only*)

> **Status:** `SELESAI & TERBUKTI DI HP FISIK RMX3506 (27 Des 2026)` — Arsip implementasi: [`../archived/27-12-2026-chat-bubble-animation/HANDOVER.md`](../archived/27-12-2026-chat-bubble-animation/HANDOVER.md)  
> **Disepakati dalam diskusi:** 27 Desember 2026  
> **Cakupan Platform:** **Mobile Android** (`mobile/`) saja. Web (`frontend/`) sengaja dikecualikan dari V1 karena bukan prioritas harian pengguna.  
> **Rujukan Terkait:** `mobile/src/components/MessageBubble.tsx`, `mobile/src/screens/ChatScreen.tsx`, `mobile/src/theme/bubblePalette.ts`.

---

## 1. Masalah Saat Ini (Hasil Inspeksi Kode)

Berdasarkan pemeriksaan langsung di kode `mobile/`:
1. **Belum ada animasi masuk (*entrance animation*):** Di `mobile/src/components/MessageBubble.tsx`, `Animated` saat ini hanya dipakai untuk *swipe-to-reply* (`panX`). Saat pesan baru ditambahkan ke `FlatList inverted`, gelembung langsung muncul mendadak (*snap-in*), terasa kaku dan kurang hidup.
2. **Potensi kedip (*flicker / remount*) saat ACK server:** Di `mobile/src/screens/ChatScreen.tsx`, `messageKeyExtractor` memakai `item.id`. Ketika pesan optimistik dibuat dengan ID sementara (`temp_...`) lalu diperbarui menjadi ID permanen dari server saat ACK diterima, React melakukan *unmount + remount* seluruh komponen `MessageBubble` — membuat transisi status (`jam → centang`) terasa patah dan akan memicu animasi ulang jika tidak diperbaiki.

---

## 2. Keputusan Produk & Preferensi Final (Hasil Diskusi 27 Des 2026)

| Aspek | Keputusan |
|---|---|
| **Gaya Gerak (*Motion Feel*)** | **Halus ala Telegram modern, tetap ringan 60fps:** gelembung baru masuk dari bawah (`translateY` ~16–20dp → `0`) + sedikit membesar (`scale 0.94 → 1.0`) + `opacity 0 → 1` menggunakan `Animated.spring` / timing lembut (~200–240ms, tanpa pantulan berlebihan / *overshoot* ekstrem), disertai pergeseran naik yang mulus untuk pesan-pesan di atasnya. |
| **Stabilitas Tanpa Kedip** | Menambahkan **kunci lokal stabil** (mis. `clientKey` / `localId`) yang dipertahankan sejak pesan optimistik dibuat hingga ACK server mengganti `id`, sehingga `MessageBubble` **tidak pernah unmount/remount** saat status berubah dari `sending` → `sent` → `delivered` → `read`. |
| **Micro-Interaction Ringan** | Transisi halus pada ikon status pesan (`clock` → `check` → `checkDouble`) dan *press feedback* lembut pada tombol kirim (`scale` halus saat ditekan). |
| **Pesan yang Dianimasikan** | Berlaku untuk **pesan baru yang kita kirim** (teks, balasan/quote, foto, video, voice note) **dan pesan masuk real-time** saat pengguna sedang berada di dasar obrolan. |
| **Guard Performa & Aksesibilitas** | **DILARANG** memicu animasi saat baru membuka ruang obrolan, saat memuat riwayat lama (*load older*), atau saat *scroll* naik-turun (`FlatList` view recycling). Wajib menghormati pengaturan sistem **Reduce Motion** (`AccessibilityInfo.isReduceMotionEnabled()`). |
| **Identitas Visual** | Bentuk, warna, palet tema gelap/terang, dan tata letak gelembung Wuzz Chat saat ini **dipertahankan** (tidak merombak desain fisik bubble). |
| **Cakupan Platform** | **Mobile (Android) saja.** Web (`frontend/app/chat/MessageBubble.tsx`) tidak diubah di V1. |

---

## 3. Mekanisme Teknis yang Direncanakan

1. **Zero Dependensi Native Baru:**
   - Seluruh animasi dijalankan memakai `Animated` bawaan React Native dengan **`useNativeDriver: true`** (transform `translateY`, `scale`, dan `opacity` berjalan di UI thread Android sehingga tetap 60fps meski JS thread sibuk dekripsi E2EE atau unggah media).
   - Untuk pergeseran halus item di atasnya saat pesan baru masuk, gunakan `LayoutAnimation` yang terkendali secara ketat (dibatasi hanya tepat saat *insert* pesan baru di index 0, bukan saat load history/scroll) atau evaluasi performa di Android 11–16 agar tidak bentrok dengan `FlatList inverted` + `maintainVisibleContentPosition`.
2. **Pelacakan ID Pesan Baru (*Anti Re-Animate Set*):**
   - `ChatScreen` memelihara `animatedMessageKeysRef` (`Set<string>`, dibatasi ukuran/dibersihkan saat pindah room) untuk menandai hanya pesan yang lahir **setelah** riwayat awal dimuat (baik pesan kirim optimistik maupun pesan masuk WS baru saat berada di dasar obrolan).
   - `MessageBubble` menerima prop `shouldAnimateEnter?: boolean` (atau mengecek sekali saat mount) dan menandai ID tersebut sudah selesai dianimasikan sehingga *scroll* menjauh lalu kembali ke bawah tidak pernah memutar ulang animasi.
3. **Stable Key untuk Transisi Optimistik → Server (`ChatScreen.tsx`):**
   - Simpan pemetaan atau field opsional non-persisten `clientKey?: string` pada tipe `Message` lokal di `mobile/src/api/types.ts`.
   - Saat pesan optimistik dibuat: `clientKey = tempId`. Saat ACK/WS mengganti pesan optimistik tersebut dengan data server, `clientKey` tetap disalin dari item lama.
   - `messageKeyExtractor = (item) => item.clientKey || item.id`.
   - Hasil: **0 remount, 0 kedip gambar/teks**, dan transisi ikon status berjalan mulus di dalam instance komponen yang sama.
4. **Kompatibilitas dengan Swipe-to-Reply & Keyboard:**
   - Transform animasi masuk (`translateY`, `scale`, `opacity`) dipisahkan rapi atau digabung tanpa mengganggu `panX` *swipe-to-reply* yang sudah ada di `MessageBubble.tsx`.
   - Tidak menyentuh struktur `KeyboardAvoidingView`, header isolasi, maupun safe-area inset bawah yang sudah lolos QA Android 11–16.

---

## 4. Kriteria Selesai (*Definition of Done*) & Verifikasi
- `npx tsc --noEmit` dan `npm run test:unit` lulus 100% (termasuk unit test baru untuk utilitas *stable key* & *new-message animation guard*).
- Uji di HP fisik Android (`RMX3506`):
  - Kirim pesan teks, balasan, gambar, dan voice note → keluar mulus dari bawah tanpa kaku dan tanpa kedip saat status berubah `jam → centang 1 → centang 2`.
  - Terima pesan real-time saat di dasar layar → muncul mulus.
  - Buka room dengan riwayat panjang, scroll cepat naik-turun, dan tekan *Muat Pesan Terdahulu* → **0 animasi palsu**, **0 frame drop**, dan posisi scroll tidak loncat.
  - Aktifkan *Reduce Motion / Hilangkan animasi* di pengaturan Android → pesan langsung tampil tanpa animasi gerak.

---

## 5. Batasan & Hal di Luar Cakupan (*Out of Scope*)
- Tidak mengubah bentuk fisik gelembung (tidak menambah ekor/*tail*, tidak mengubah palet warna atau tipografi).
- Tidak membuat animasi teks "terbang" dari dalam kotak `TextInput` ke dalam gelembung (kompleks, rentan glitch dengan IME keyboard Android).
- Tidak diterapkan pada Web (`frontend/app/chat/`).
- Tidak perlu menambah library animasi pihak ketiga seperti `react-native-reanimated`.
