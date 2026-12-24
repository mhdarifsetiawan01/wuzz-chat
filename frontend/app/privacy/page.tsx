import type { Metadata } from 'next'
import LegalPage from '../_legal/LegalPage'
import { SUPPORT_EMAIL } from '@/lib/legal'

export const metadata: Metadata = {
  title: 'Kebijakan Privasi — Wuzz Chat',
  description: 'Data apa yang dikumpulkan Wuzz Chat, bagaimana digunakan, dan cara menghapusnya.',
}

export default function PrivacyPage() {
  return (
    <LegalPage title="Kebijakan Privasi" slug="privacy">
      <p>
        Kebijakan ini menjelaskan data yang diproses aplikasi dan layanan Wuzz Chat (&ldquo;kami&rdquo;), untuk apa data
        itu dipakai, dan pilihan yang Anda miliki. Dengan membuat akun, Anda menyetujui kebijakan ini.
      </p>

      <h2>1. Data yang kami kumpulkan</h2>
      <ul>
        <li><strong>Akun:</strong> username, nama tampilan, kata sandi (disimpan sebagai hash bcrypt, tidak pernah sebagai teks asli), foto profil, bio, dan pesan status yang Anda isi.</li>
        <li><strong>Pesan langsung (1-on-1):</strong> dienkripsi ujung-ke-ujung (E2EE). Server hanya menyimpan teks sandi; kunci privat berada di perangkat Anda dan tidak dapat kami baca.</li>
        <li><strong>Pesan grup, topik forum, dan Linimasa komunitas:</strong> disimpan di server dalam bentuk yang dapat dibaca agar dapat dikirim ke anggota, dicari, dan dimoderasi. Jangan membagikan rahasia di ruang ini.</li>
        <li><strong>Berkas media dalam pesan</strong> (foto, pesan suara, dokumen): disimpan sementara di penyimpanan server dan otomatis dihapus paling lama 1 hari setelah dikirim. <strong>Foto profil dan media postingan Linimasa</strong> disimpan selama akun Anda aktif.</li>
        <li><strong>Perangkat dan sesi:</strong> ID perangkat, nama dan platform perangkat, user agent, alamat IP, waktu aktif terakhir, serta token notifikasi push (Firebase Cloud Messaging).</li>
        <li><strong>Relasi sosial:</strong> daftar teman, permintaan pertemanan, dan pemblokiran.</li>
        <li><strong>Game harian Wuzz Grid:</strong> untuk tiap puzzle yang Anda mainkan kami menyimpan tanggal puzzle, waktu mulai dan selesai, durasi, jumlah jawaban yang salah, dan statusnya; jumlah hari berturut-turut (streak) beserta rekor dan pembeku streak; serta pengaturan Anda (zona waktu perangkat, pilihan tampil di papan publik, pilihan menyembunyikan hasil dari teman dan grup, dan pilihan pengingat). Zona waktu hanya dipakai untuk menentukan pergantian hari puzzle; kami tidak mengumpulkan lokasi Anda.</li>
        <li><strong>Papan skor:</strong> waktu penyelesaian Anda terlihat oleh teman Anda dan oleh anggota grup yang sama, bersama nama tampilan dan foto profil Anda, kecuali ada pemblokiran antara Anda dan orang itu. Anda dapat menyembunyikan hasil Anda dari papan teman dan grup lewat pilihan &ldquo;Sembunyikan hasil saya dari teman dan grup&rdquo; di bawah papan skor (bawaannya tampil; streak tidak terpengaruh). <strong>Papan publik bersifat pilihan dan mati secara bawaan.</strong> Bila Anda menyalakannya, pengguna aplikasi mana pun dapat melihat @username dan waktu Anda (nama tampilan dan foto profil tidak ditampilkan). Anda dapat mematikannya kapan saja di aplikasi. Staf moderasi dapat mengeluarkan akun dari papan publik dan mencatat alasannya.</li>
        <li><strong>Laporan kerusakan:</strong> bila aplikasi mengalami crash, data teknis dikirim otomatis ke Google Firebase Crashlytics: jenis dan model perangkat, versi Android dan aplikasi, jejak kesalahan, dan ID akun acak. Tidak ada isi pesan, nama pengguna, atau kata sandi yang disertakan.</li>
        <li><strong>Masuk dengan Google:</strong> bila Anda masuk atau menautkan akun Google, kami menyimpan pengenal akun Google Anda (ID unik) dan alamat email Google, semata-mata untuk mengenali akun Anda saat masuk dan menampilkan akun Google mana yang tertaut. Kami tidak membaca kontak, Drive, atau data Google lainnya, dan tidak menyimpan nama atau foto Google Anda.</li>
        <li><strong>Laporan dan moderasi:</strong> jika Anda melaporkan konten atau pengguna, kami menyimpan laporan itu beserta keterangan dan bukti yang Anda tulis. Tim moderasi mencatat tindakan yang diambil (misalnya konten dihapus atau akun ditangguhkan) beserta waktu dan alasannya.</li>
        <li><strong>Star dan grup berbayar</strong> (bila fitur ini tersedia untuk akun Anda): setiap perubahan saldo Star Anda (pembelian, pembayaran akses grup, tiket dan hadiah Siaran Langsung, slot jeda siaran, pengembalian, pembatalan, dan pelunasan), beserta waktu dan grup terkait; saldo Star dan utang Star bila ada; data pembelian dari Google Play (nomor pesanan Google, produk, jumlah Star, waktu, status, token pembelian, dan penanda pembelian uji); serta grup berbayar yang Anda bayar. Bila Anda mendaftar menjadi Creator, kami menyimpan isi permohonan Anda, statusnya, dan catatan keputusan dari tim kami; data permohonan ini dihapus saat akun dihapus. Bila Anda mitra kreator, kami juga menyimpan status kemitraan dan Star yang diterima grup berbayar maupun Siaran Langsung Anda beserta nilai rupiahnya. <strong>Kami tidak menerima atau menyimpan nomor kartu, rekening, atau metode pembayaran Anda</strong>; pembayaran diproses langsung oleh Google Play.</li>
        <li><strong>Siaran Langsung Grup (Live Streaming)</strong> (bila fitur ini tersedia untuk akun Anda): kami hanya menyimpan metadata sesi (judul, grup, Host, status aktif/jeda/selesai, durasi aktif, puncak jumlah penonton, daftar tiket, hadiah Star, dan tindakan moderasi ruang). <strong>Aliran video dan audio siaran langsung tidak direkam dan tidak disimpan di server kami.</strong> Komentar obrolan langsung (<em>live chat</em>) bersifat sementara (<em>ephemeral</em>) dan tidak disimpan ke riwayat obrolan grup.</li>
      </ul>
      <p>Saat ini kami tidak menampilkan iklan dan tidak menjual data. Kami tidak memakai SDK analitik perilaku atau pelacak iklan. Kami memakai Google Firebase Crashlytics untuk laporan kerusakan teknis dan Google ML Kit untuk memindai kode QR (lihat bagian 4). Bila nanti kami menambahkan iklan atau layanan analitik, kebijakan ini akan diperbarui sebelum fitur itu dirilis.</p>

      <h2>2. Izin perangkat</h2>
      <ul>
        <li><strong>Kamera:</strong> untuk memindai kode QR (pemindahan kunci E2EE dan tautan undangan dengan Google ML Kit di perangkat), mengambil foto atau video yang Anda pilih untuk dikirim, serta menyiarkan video saat Anda memulai atau bergabung ke panggung Siaran Langsung Grup (didukung layanan latar depan dengan notifikasi aktif yang langsung berhenti saat siaran dijeda atau diakhiri).</li>
        <li><strong>Mikrofon:</strong> untuk pesan suara, panggilan suara 1-on-1 (didukung layanan latar depan agar audio tetap tersambung saat layar mati), dan audio Siaran Langsung Grup.</li>
        <li><strong>Notifikasi:</strong> untuk memberi tahu pesan dan panggilan masuk, dan, bila Anda menyalakannya, pengingat harian Wuzz Grid. Pengingat dijadwalkan di perangkat Anda sendiri (bukan dikirim dari server) dan dapat dimatikan kapan saja.</li>
        <li><strong>Foto/berkas:</strong> hanya berkas yang Anda pilih sendiri untuk dikirim atau dijadikan foto profil.</li>
      </ul>

      <h2>3. Cara kami menggunakan data</h2>
      <ul>
        <li>Menjalankan layanan: autentikasi, mengirim pesan, panggilan, dan notifikasi.</li>
        <li>Stabilitas: memperbaiki crash dan kesalahan aplikasi berdasarkan laporan kerusakan teknis.</li>
        <li>Game dan papan skor: menghitung hasil dan streak Anda, menampilkan papan skor sesuai pilihan di atas, dan mencegah kecurangan (waktu penyelesaian dihitung oleh server, dan hasil yang mustahil cepat tidak dimasukkan ke papan skor).</li>
        <li>Star dan grup berbayar: memverifikasi pembelian ke Google Play, menambah dan mengurangi saldo, memberi akses grup berbayar, menangani pengembalian, pembatalan, dan sengketa, mencegah penipuan (misalnya pembelian yang dibatalkan atau dikembalikan dananya oleh Google), menghitung bagian mitra kreator, dan memenuhi kewajiban pencatatan keuangan dan pajak.</li>
        <li>Keamanan: membatasi jumlah perangkat, mencabut sesi, mencegah penyalahgunaan, dan menindaklanjuti laporan. Akun yang melanggar ketentuan dapat ditangguhkan; kami menyimpan tanggal dan alasan penangguhan, dan akun dapat dipulihkan bila penangguhan dibatalkan.</li>
        <li>Fitur AI Memory <strong>(uji terbatas)</strong>: fitur ini hanya aktif pada grup tertentu yang dipilih untuk pengujian dan belum tersedia untuk pengguna umum. Pada grup tersebut, teks pesan di <strong>topik forum</strong> yang berakhir atau ditutup dikirim ke layanan model bahasa (LLM) pihak ketiga (saat ini Groq) untuk menyusun ringkasan. Hasilnya hanya terbit ke arsip grup setelah disetujui admin grup, dan admin dapat menghapusnya kapan saja. Pesan langsung E2EE tidak pernah dibaca AI. Pada grup di luar uji terbatas ini, tidak ada teks pesan yang dikirim. Kami akan memperbarui kebijakan ini bila fitur dibuka lebih luas.</li>
      </ul>

      <h2>4. Pihak ketiga yang memproses data</h2>
      <ul>
        <li>Google (Masuk dengan Google): memverifikasi identitas Anda saat Anda memilih masuk dengan akun Google.</li>
        <li>Google Play: memproses pembayaran Star. Google menerima data pembayaran Anda langsung sesuai kebijakan Google; kami hanya menerima status pembelian (nomor pesanan, produk, status, dan pengenal akun WuzzChat yang disamarkan) untuk memverifikasi dan mencatatnya.</li>
        <li>Google Firebase Cloud Messaging: mengantar notifikasi push (menerima token perangkat dan isi notifikasi).</li>
        <li>Google Firebase Crashlytics: menerima laporan kerusakan teknis seperti dijelaskan di atas, semata-mata untuk memperbaiki aplikasi.</li>
        <li>Google ML Kit (pemindai kode QR): SDK Google yang memindai di perangkat Anda. SDK ini mengirim data teknis ke Google untuk diagnostik dan analitik penggunaan SDK: informasi perangkat (produsen, model, versi OS), nama paket dan versi aplikasi, pengenal per-instalasi yang tidak dimaksudkan mengidentifikasi Anda secara unik, serta metrik kinerja. Isi gambar kamera atau kode QR yang dipindai tidak termasuk dalam data itu menurut dokumentasi Google.</li>
        <li>Penyedia model bahasa (LLM) untuk fitur AI Memory (saat ini Groq): hanya menerima teks pesan dari topik forum pada grup yang mengikuti uji terbatas fitur tersebut, seperti dijelaskan di atas. Tidak menerima teks dari grup lain.</li>
        <li>Telegram: dipakai untuk pemberitahuan internal kepada tim moderasi bahwa ada laporan baru. Pesan hanya memuat jenis dan alasan laporan serta tautan ke halaman moderator; tidak memuat isi pesan, bukti, nama pengguna, atau data pribadi Anda.</li>
        <li>Penyedia infrastruktur media waktu nyata untuk Siaran Langsung Grup (saat ini LiveKit): meneruskan aliran audio dan video secara langsung (<em>ephemeral</em>) antar-anggota grup yang berwenang dan mengirim status koneksi peserta ke server kami; tidak merekam atau menyimpan video maupun audio siaran.</li>
        <li>Penyedia basis data kami (saat ini Supabase) dan penyimpanan berkas media (saat ini Cloudflare R2).</li>
        <li>Penyedia layanan Redis yang meneruskan pesan sementara antar-server dan tidak dipakai sebagai penyimpanan permanen (saat ini Upstash).</li>
        <li>Penyedia server (VPS) tempat aplikasi backend kami berjalan.</li>
      </ul>
      <p>Penyedia di atas hanya memproses data atas perintah kami. Kami dapat berganti penyedia, termasuk penyedia model bahasa dan pemindahan data ke server kami sendiri; daftar ini mencerminkan penyedia saat ini dan akan diperbarui, bersama tanggal berlaku, bila berubah. Kami dapat mengungkapkan data bila diwajibkan hukum yang berlaku.</p>
      <p><strong>Transfer data lintas negara:</strong> karena server kami dan penyedia infrastruktur pihak ketiga di atas (seperti Google/Firebase, Cloudflare, Supabase, Upstash, LiveKit, dan Groq) beroperasi di berbagai wilayah, data Anda dapat diproses dan disimpan di luar negara tempat tinggal Anda. Kami menerapkan perlindungan akses, enkripsi transmisi (HTTPS/WSS), dan langkah pengamanan standar untuk melindungi data tersebut sesuai hukum perlindungan data yang berlaku.</p>

      <h2>5. Penyimpanan dan penghapusan</h2>
      <ul>
        <li>Data disimpan selama akun Anda aktif.</li>
        <li>Anda dapat menghapus akun kapan saja di aplikasi: <strong>Pengaturan → Hapus Akun</strong>, atau lewat halaman <a href="/delete-account">Hapus Akun</a>.</li>
        <li>Saat akun dihapus, kami menghapus: profil, kata sandi, sesi dan perangkat, token push, kunci publik, relasi pertemanan, keanggotaan grup, pesan yang Anda kirim, postingan, komentar, dan suka Anda di Linimasa, serta data game Anda (percobaan puzzle, streak, pengaturan, dan catatan moderasi papan publik). Nama pengguna Anda dilepas dan dapat dipakai orang lain.</li>
        {/* Keputusan K1 + K10 (15 Nov 2026): catatan keuangan disimpan 10 tahun (kewajiban penyimpanan dokumen pajak, UU KUP Pasal 28). */}
        <li><strong>Catatan transaksi Star dikecualikan dari penghapusan.</strong> Riwayat Star, data pembelian Google Play, akses grup berbayar yang dibayar, utang Star, dan Star yang diterima mitra kreator tetap kami simpan setelah akun dihapus, hanya dengan ID akun internal (tanpa nama, foto, atau profil), <strong>sampai 10 tahun</strong> sesuai kewajiban penyimpanan dokumen pajak, lalu dihapus. Selama masa itu catatan hanya dipakai untuk kewajiban hukum dan pajak, sengketa atau pengembalian dana, dan pencegahan penipuan. Bila Anda memilih menghapus akun, saldo Star yang tersisa hangus; aplikasi menampilkan saldo Anda dan meminta konfirmasi sebelum akun dihapus.</li>
        <li>Pesan sandi yang sudah tersimpan di perangkat orang lain tidak dapat kami hapus. Berkas media Anda yang sedang menunggu penghapusan otomatis biasanya terhapus dalam waktu kurang dari satu hari. Salinan cadangan teknis untuk pemulihan bencana, baik yang kami kelola maupun yang dikelola penyedia infrastruktur, mengikuti siklus rotasinya dan tidak kami pakai untuk tujuan lain.</li>
        <li><strong>Laporan moderasi:</strong> teks bukti dan keterangan pelapor dihapus otomatis <strong>90 hari setelah laporan ditutup</strong>, kecuali ditahan karena dapat diteruskan ke pihak berwenang. Catatan tindakan moderator dan data dasar laporan (jenis, alasan, status, waktu) dapat disimpan seperlunya untuk keamanan dan penegakan aturan, termasuk setelah akun yang dilaporkan dihapus.</li>
      </ul>

      <h2>6. Keamanan</h2>
      <p>
        Koneksi memakai HTTPS/WSS, kata sandi di-hash, dan pesan langsung dienkripsi E2EE. Karena kunci enkripsi
        hanya ada di perangkat Anda, <strong>jika kunci hilang dan tidak ada perangkat lain, pesan langsung lama tidak dapat dipulihkan</strong>
        (termasuk oleh kami). Tidak ada sistem yang sepenuhnya aman; laporkan celah keamanan ke alamat kontak di bawah.
      </p>

      <h2>7. Hak Anda</h2>
      <p>
        Anda dapat melihat dan mengubah profil di aplikasi, memblokir pengguna, menghapus akun, dan meminta salinan atau
        penghapusan data lewat email di bawah. Kami menanggapi dalam waktu wajar.
      </p>

      <h2>8. Anak-anak</h2>
      <p>Wuzz Chat ditujukan untuk pengguna berusia minimal 13 tahun (atau usia minimum yang berlaku di negara Anda). Kami tidak dengan sengaja mengumpulkan data anak di bawah usia tersebut; hubungi kami agar akunnya dihapus. Tampil di papan publik Wuzz Grid adalah pilihan yang mati secara bawaan dan hanya menampilkan @username serta waktu.</p>

      <h2>9. Perubahan kebijakan</h2>
      <p>Perubahan material akan diumumkan di aplikasi atau halaman ini, dengan tanggal berlaku yang diperbarui.</p>

      <h2>10. Kontak</h2>
      <p>Pertanyaan privasi atau permintaan data: <a href={`mailto:${SUPPORT_EMAIL}`}>{SUPPORT_EMAIL}</a>.</p>
    </LegalPage>
  )
}
