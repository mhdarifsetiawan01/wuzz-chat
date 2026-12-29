# Backlog: AI Bot di Dalam Grup (Kuis, Teka-Teki & Chat Otomatis)

> **Status:** 🔮 **BACKLOG / BELUM DIKERJAKAN** (dicatat 29 Des 2026 atas arahan pengguna — jangan dieksekusi sebelum diminta eksplisit).

## 1. Ringkasan Kebutuhan Awal (Terkonfirmasi 29 Des 2026)

Pengguna berencana menambahkan **AI Bot di dalam Grup** yang dapat mengirim pesan secara acak/berkala sesuai instruksi yang ditetapkan, sehingga grup terasa lebih hidup dan interaktif:
- **Contoh Use Case:** Mengirim kuis, teka-teki (*riddle*), trivia, pemantik obrolan, atau pesan sesuai karakter/instruksi yang dikonfigurasi.
- **Konsep Utama:** Berperan seperti bot grup (identitas jelas sebagai AI/Bot, bukan menyamar sebagai pengguna asli) yang berjalan sesuai instruksi (*custom prompt*/preset) di grup yang mengaktifkannya.

## 2. Pertanyaan Lanjutan yang Masih Perlu Dikonfirmasi (Sebelum Spek/Plan)

Saat fitur ini dibuka kembali, konfirmasi minimal poin berikut melalui `interview-me`:

1. **Pemicu Pengiriman Pesan Bot:**
   - **Terjadwal / Acak:** Misal kirim setiap X jam atau saat grup sepi (*idle*) selama N menit/jam?
   - **Interaktif / On-Demand:** Bisa dipanggil juga dengan command/mention (misal `@bot kuis` atau `/tebak`) serta apakah AI boleh membalas jawaban peserta secara otomatis?
2. **Hak Pengaturan di Grup:**
   - Hanya **Pemilik & Admin Grup** yang bisa mengaktifkan/mengatur instruksi AI Bot, serta apakah ada sakelar global & pengaturan kuota di **Dashboard Admin**?
3. **Kontrol Biaya & Akses Tier:**
   - Mengingat pemanggilan LLM memiliki biaya token, apakah fitur ini khusus grup/pembuat berstatus **Paket PRO** (atau ada kuota gratis terbatas per hari/minggu untuk grup Free)?
4. **Mekanisme Kuis / Teka-Teki:**
   - Cukup AI melempar pertanyaan lalu memberi kunci/penjelasan di balasan berikutnya, atau perlu sistem **skor/poin** sederhana di grup?
5. **Privasi & Keamanan Prompt:**
   - Batasan konteks pesan grup yang boleh dibaca bot (misal hanya balasan yang me-mention/reply bot, bukan seluruh histori chat) serta proteksi *prompt injection* dari input instruksi admin/anggota.

## 3. Catatan Teknis Awal (Untuk Referensi Desain Nanti)

- **Identitas & Skema Pesan:** Bot perlu identitas pengirim khusus (misal `is_bot: true` / badge `BOT` / `AI`) dan rate-limit ketat per grup agar tidak spam saat server lambat atau worker restart.
- **Eksekusi Background Worker:** Worker penjadwalan di backend Go perlu idempotent (anti-duplikat kirim jika ada retry/restart), memiliki batas timeout eksplisit ke API LLM, dan fail-closed jika kuota habis atau fitur dimatikan dari `/admin`.
