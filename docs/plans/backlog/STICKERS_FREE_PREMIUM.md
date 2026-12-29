# Backlog: Sticker Chat (Gratis & Premium)

> **Status:** 🔮 **BACKLOG / BELUM DIKERJAKAN** (dicatat 29 Des 2026 atas arahan pengguna — jangan dieksekusi sebelum diminta eksplisit).

## 1. Ringkasan Kebutuhan Awal (Terkonfirmasi 29 Des 2026)

Pengguna berencana menambahkan fitur **Sticker** di ruang obrolan dengan dua tier:
- **Sticker Gratis (*Free*):** Bisa langsung digunakan oleh semua pengguna.
- **Sticker Premium:** Sticker eksklusif berbayar / khusus tier tertentu untuk menambah daya tarik dan monetisasi.

## 2. Pertanyaan Lanjutan yang Masih Perlu Dikonfirmasi (Sebelum Spek/Plan)

Saat fitur ini dibuka kembali, konfirmasi minimal poin berikut melalui `interview-me`:

1. **Tipe & Format Sticker:**
   - Cukup sticker statis (`WebP`/`PNG`) dulu, atau langsung mendukung sticker animasi (`Animated WebP` / `Lottie JSON`)?
2. **Model Monetisasi Sticker Premium:**
   - Dibeli per-pack menggunakan **Star** (sekali beli permanen), otomatis terbuka untuk pengguna **Paket PRO**, atau kombinasi keduanya?
3. **Sumber Konten Sticker:**
   - Tahap awal hanya dikelola oleh **Admin Official** (upload pack dari Dashboard Admin), atau pengguna/kreator juga boleh membuat & menjual sticker pack?
4. **Ruang Lingkup Pengiriman:**
   - Bisa dikirim di **DM & Grup**, dan bagaimana tampilannya di gelembung chat (tanpa background bubble seperti WhatsApp/Telegram) serta di notifikasi push (`"Mengirim stiker"`)?

## 3. Catatan Teknis Awal (Untuk Referensi Desain Nanti)

- **Storage & Bandwidth:** Aset pack sticker sebaiknya disimpan di R2 (`media.wuzzhub.id`) dengan caching lokal di perangkat (`FileSystem` / `Image` cache) agar tidak boros kuota & tetap cepat saat koneksi lambat.
- **Backward Compatibility:** Klien aplikasi lama yang belum mendukung tipe pesan `sticker` perlu menerima fallback teks yang rapi (misal `[Stiker]`) agar tidak crash atau tampil kosong.
