# Follower, Following, dan Privasi Komunikasi

**Status** — P0–P6 **LULUS LOKAL**. P7: implementasi dan simulasi SQLite/PostgreSQL lokal lulus; **TERBLOKIR pada verifikasi rilis / NO-GO** (25 Desember 2026). Seal persisten mengoordinasikan backend; gate UI checkout tetap mati. Belum staging representatif, matriks APK lama/baru dua HP, Redis/push nyata dan background/layar terkunci. Tidak ada aktivasi utama, commit, push, deploy, rilis atau migrasi produksi. [File, perintah, recovery, bukti dan pekerjaan tersisa P7](FOLLOW_P7_HANDOVER.md).

Untuk mengerjakan rencana ini per paket, gunakan [panduan eksekusi](FOLLOW_IMPLEMENTATION_RUNBOOK.md).

## 1. Hasil yang ingin dicapai

- Pengguna bisa mengikuti akun lain satu arah. Dua follow aktif yang berlawanan membentuk hubungan **Teman** atau mutual.
- Follow ke akun publik langsung aktif. Follow ke akun privat aktif setelah disetujui pemilik akun. Default akun baru adalah publik, DM **Semua Orang**, dan Telepon **Hanya Teman**.
- Pengguna mengatur siapa yang boleh memulai DM dan siapa yang boleh menelepon secara terpisah.
- Percakapan DM terbuka setelah pesan pertama berhasil disimpan. Kedua pihak bisa saling membalas. Setiap peserta bisa mengakhiri izin pesan masuk di sisinya sendiri.
- Pengunjung profil dapat melihat jumlah follower. Pemilik profil dapat melihat jumlah dan daftar Follower dan Following.
- Akun privat tetap memenuhi syarat untuk ditampilkan oleh Nearby. Rancangan ini tidak menambahkan Nearby, lokasi, izin perangkat, indikator jarak, perubahan audiens feed, atau filter feed berdasarkan follow.

## 2. Aturan follow dan akun privat

| Tindakan | Hasil |
|---|---|
| A follow B yang publik | A menjadi follower B langsung. |
| A follow B yang privat | Permintaan tercatat sebagai `pending`. Hanya pihak terkait yang melihat status permintaan. |
| B menerima permintaan A | Follow A → B menjadi `accepted`. Counter dan izin berbasis follower mulai berlaku. |
| B menolak, atau A membatalkan | Permintaan hilang dari antrean aktif. Penolakan memakai jeda kirim ulang sesuai kebijakan anti-spam. |
| B follow A | Arah B → A diproses dengan aturan akun A sendiri. |
| Kedua arah aktif | Keduanya menjadi Teman. Dua permintaan pending tetap menunggu persetujuan masing-masing. |
| A unfollow B | Arah A → B berakhir. Arah B → A tetap mengikuti statusnya sendiri. |
| B menghapus A dari daftar follower | Usulan kontrol pemilik akun. Arah A → B dihapus. Jika B privat, A perlu meminta persetujuan baru untuk mengikuti lagi. |
| B mengubah visibilitas akun | Usulan untuk rilis pertama. Follow aktif dipertahankan. Permintaan yang sudah antre tetap memerlukan keputusan eksplisit. Follow baru langsung aktif ketika B publik. |
| Salah satu pihak memblokir | Tolak follow, persetujuan, DM baru, dan panggilan dari kedua arah. Hapus follow dan permintaan di kedua arah. Unblock memungkinkan tindakan baru sesuai kebijakan saat itu. |

Status Teman dihitung dari dua follow aktif. Daftar, jumlah, serta evaluasi izin memakai tenant yang sama dan relasi yang aktif. Follow diri sendiri ditolak. Follower pada kebijakan komunikasi berarti **pengirim mengikuti penerima**.

## 3. Privasi komunikasi

### Izin untuk memulai

| Pilihan penerima | Tersedia untuk DM | Tersedia untuk telepon | Syarat pengirim |
|---|---|---|---|
| Semua Orang | Ya | Ya | Pengguna valid dalam tenant yang sama dan lolos pemeriksaan blokir. |
| Hanya Teman | Ya | Ya | Kedua arah follow aktif. |
| Hanya Follower | Ya | Ya | Pengirim mengikuti penerima dan follow sudah aktif. |
| Tidak Satupun | Opsi tidak tersedia | Ya | Seluruh percobaan panggilan masuk ditolak. |

Pengaturan publik atau privat mengatur persetujuan follow. Contohnya, pemilik akun privat yang memilih DM **Semua Orang** dapat menerima DM dari orang yang permintaan follow-nya masih pending.

### Siklus percakapan DM

1. **DM baru**. Pengirim harus memenuhi aturan DM penerima. Setelah pesan pertama yang sah tersimpan, buka izin membalas kedua arah dalam transaksi yang sama, sebelum broadcast, push, dan ACK sukses. Room kosong, unggah lampiran saja, panggilan, dan event sistem belum membuka izin.
2. **Hapus chat untuk saya**. Berlaku per akun dan disinkronkan ke perangkat pemilik. Sembunyikan chat dan riwayat lama untuk pemilik tindakan. Pesan baru yang sah memunculkan chat kembali tanpa menampilkan riwayat lama yang disembunyikan. Izin membalas dan riwayat lawan bicara dipertahankan.
3. **Akhiri izin membalas**. Berlaku per penerima dalam DM tersebut. Jika B mengakhirinya, setiap pesan A → B kembali mengikuti aturan DM B. Aksi itu mempertahankan riwayat serta izin arah B → A. Perubahan aturan privasi dan follow tetap dievaluasi untuk arah yang izinnya sudah diakhiri.
4. **Membuka izin kembali**. Jika B kemudian mengirim pesan baru yang sah ke A, B memberi A izin membalas kembali. Pesan A → B yang lolos aturan kontak B dapat diterima, sementara keputusan B untuk mengakhiri izin tetap berlaku sampai B sendiri mengirim pesan. Retry pesan lama tidak membuka kembali izin.
5. **Diblokir**. Tolak komunikasi sebelum memeriksa izin lain dan cabut kedua arah dalam transaksi blokir. Setelah unblock, pesan berikutnya memakai aturan DM terbaru.

Pisahkan state daftar/riwayat dari otorisasi per penerima agar perubahan kebijakan kelak bisa diterapkan tanpa mengubah riwayat. Hapus pesan untuk saya, hapus untuk semua orang, bersihkan chat, dan retensi tetap bekerja pada riwayat. [Penanda waktu clear per anggota](../../../backend/internal/store/user_store.go#L941)

Contoh penerimaan produk. B mengatur DM **Hanya Teman** lalu follow dan mengirim pesan pertama ke A yang menerima DM dari follower. A bisa membalas. Saat B menghapus chat untuk dirinya, A tetap bisa membalas. Jika B mengakhiri izin membalas, A belum bisa mengirim ke B selama keduanya belum Teman. Jika B sendiri mengirim lagi, A dapat membalas kembali.

### Siklus panggilan

- Setiap panggilan baru, termasuk callback dari riwayat panggilan, memakai pengaturan penerima saat offer diperiksa. Izin membalas DM dan izin panggilan dihitung terpisah.
- Panggilan yang ditolak tidak menghasilkan dering, FCM, push web, atau event undangan ke perangkat penerima. Pemanggil mendapat penolakan yang bisa ditangani UI.
- Pemilik pengaturan **Tidak Satupun** tetap dapat melakukan panggilan keluar sesuai izin target. Usulan rilis pertama adalah perubahan pengaturan berlaku pada offer baru dan tidak memutus panggilan yang sudah terhubung.
- Panggilan yang diizinkan dapat dimulai dari profil tanpa membuka izin membalas DM. Jika signaling memerlukan room, gunakan room direct yang sama dan validasi panggilan lewat jalur yang terpisah dari pembukaan DM.

## 4. Model penyimpanan

| Penyimpanan | Perubahan usulan |
|---|---|
| `user_follows` | Tabel baru dengan `tenant_id`, `follower_id`, `followee_id`, `status`, `created_at`, dan `updated_at`. Gunakan identitas permintaan atau versi unik untuk memastikan tombol Terima dari permintaan lama tidak menerima permintaan baru. |
| `users` | Tambahkan `dm_privacy` dengan nilai `everyone`, `friends`, `followers` dan `call_privacy` dengan tambahan `nobody`. Gunakan kembali `is_private_account`. |
| `conversation_members` | Usulan satu kolom status izin pesan masuk per anggota DM, misalnya `unopened`, `allowed`, dan `revoked`. Simpan terpisah dari `cleared_at`. Gunakan mekanisme clear yang sudah ada untuk tampilan chat per akun. |
| `user_connections` | Pertahankan struktur dan blokir lama. Data pertemanan historis tersedia selama transisi. Sesudah cutover, follow menjadi sumber untuk Teman. |
| `messages` | Pertahankan penyimpanan pesan dan ID room. Gunakan pesan historis sebagai bukti awal saat backfill DM lama. |

- Gunakan keunikan terarah `(tenant_id, follower_id, followee_id)` dan larangan follow diri sendiri. Validasi bahwa kedua akun berasal dari tenant yang sama pada operasi baca dan tulis. Tambahkan constraint yang dapat dipakai kedua DB bila skema mendukungnya.
- Usulkan indeks untuk daftar masuk dan keluar, masing-masing dengan tenant, pemilik daftar, status, timestamp, dan ID lawan sebagai tie-breaker. Gunakan cursor yang stabil dan batas halaman dari konfigurasi domain. Jangan hitung pending sebagai follower atau following.
- Untuk penolakan, evaluasi mempertahankan status `declined` dalam baris yang sama agar cooldown tahan restart dan tetap memakai satu tabel. Filter status itu dari daftar permintaan aktif dan jumlah.
- Hitung jumlah dan mutual dari data relasi. Gunakan query agregasi atau batch untuk proyeksi daftar. Ukur query plan dan biaya panggilan pada akun dengan banyak follower sebelum menambahkan penyimpanan counter.
- Tambahkan penghapusan follow dan permintaan ke alur account erasure pada kedua arah. Pertahankan pemeriksaan blokir untuk pembacaan dan komunikasi. Uji penghapusan akun di PostgreSQL dan SQLite.
- Pertahankan kompatibilitas query lama selama masa transisi. [Skema SQL](../../../backend/internal/store/sql.go) · [Account erasure](../../../backend/internal/store/account_eraser.go)

## 5. Backend dan kontrak API

### Otorisasi dan konsistensi data

- Tambahkan layanan kebijakan kontak pada domain `connection`. Ambil identitas aktor dan tenant dari sesi terautentikasi. Bedakan izin memulai DM, izin mengirim pada DM yang sudah terbuka, dan izin menelepon.
- Terapkan pemeriksaan final saat penyimpanan pesan direct. Tinjau WS `onMessage`, fungsi persistensi yang dipanggil WS, forward, serta endpoint HTTP atau gateway yang bisa membuat pesan direct. Terapkan hasil penolakan sebelum broadcast dan notifikasi.
- Validasi tenant, keanggotaan room, jenis direct, pasangan pengguna, dan pesan yang benar-benar baru. Edit, receipt, reaksi, riwayat, dan clear mengikuti kontrak yang ada. Pastikan event yang berfungsi sebagai kontak baru, seperti typing pada chat tertutup, tidak menjangkau penerima sebelum akses dibuka.
- Serialisasikan mutasi yang bersaing pada pasangan atau room yang sama, khususnya follow–block, approve–cancel, send–close, dan send–block. Gunakan lock atau operasi kondisional di database sesuai driver. Tetapkan urutan lock dan uji dampak di akun ramai. Periksa izin kembali dalam transaksi yang menentukan hasil.
- Status UI dapat dicache dengan invalidasi lintas perangkat. Keputusan pengiriman dan panggilan memakai status terkini dari backend. Gagal memvalidasi berarti operasi kontak baru ditolak dan dapat dicoba lagi.
- Pertahankan rate limit per aktor dan kuota permintaan privat. Gunakan pola konfigurasi `CONNECTION_*` yang ada bila semantiknya cocok. Event dan push follow bersifat idempoten, berisi data minimum, dan hanya diterbitkan setelah commit.
- Lacak semua pemakai pertemanan lama. Wuzz Grid membaca `user_connections` pada papan teman. Alihkan pemilihan lawan ke mutual dan pertahankan filter blokir dan opt-out papan skor. Audit ekspor data, notifikasi, serta layar pemilih kontak untuk semantik yang sama. [Query Wuzz Grid](../../../backend/internal/game/infra/sql_repository.go) · [WebSocket](../../../backend/internal/ws/client.go)

### Kontrak endpoint yang diusulkan

| Operasi | Endpoint atau perubahan yang diusulkan |
|---|---|
| Follow dan unfollow atau batal | `PUT /api/follows/{target_id}` dan `DELETE /api/follows/{target_id}`. Respons follow menyatakan pending atau accepted. |
| Terima atau tolak permintaan | `PATCH /api/follows/requests/{request_id}`. Hanya pemilik akun tujuan boleh memutuskan permintaan yang masih pending. |
| Daftar permintaan dan relasi sendiri | `GET /api/follows/requests?direction=incoming\|outgoing`, `GET /api/follows/followers`, dan `GET /api/follows/following`. Semua berhalaman. |
| Hapus follower sendiri jika disertakan | `DELETE /api/follows/followers/{user_id}`. Mutasi hanya berlaku pada arah ke akun pemanggil. |
| Ringkasan profil | Tambahkan jumlah follower pada respons profil yang boleh dilihat. Jumlah following dan tautan daftar tersedia untuk pemilik. |
| Status antara dua pengguna | Respons terautentikasi memuat status kedua arah, `is_mutual`, `can_start_dm`, `can_send_dm`, dan `can_call`. Kembalikan data yang diperlukan untuk tindakan pemanggil. Hitung ulang di server sebelum tindakan dijalankan. |
| Ubah privasi | Perluas endpoint profil pemilik dengan dua enum tervalidasi. Simpan hanya field yang diubah agar pembaruan dari klien lain tidak menimpa pilihan. |
| Akhiri izin membalas | Usulan `DELETE /api/conversations/{id}/reply-permission`, idempoten, hanya peserta DM dan hanya mengubah izin masuk pemanggil. Pakai operasi clear yang terpisah untuk **Hapus chat untuk saya**. Publikasikan invalidasi status setelah commit. |
| Siapkan panggilan | Gunakan operasi khusus untuk menemukan atau menyiapkan room bagi pasangan yang lolos izin menelepon. Ulangi pemeriksaan pada WS call offer. |

Gunakan kode error yang stabil untuk kebutuhan UI seperti permintaan stale, kontak dibatasi, dan versi aplikasi perlu diperbarui. Respons lintas tenant mengikuti perilaku resource tidak ditemukan. Gunakan pesan penolakan umum bila detail seperti blokir atau nilai privasi personal tidak perlu diungkap. Perbarui referensi API dan kedua salinan OpenAPI saat kontrak sudah diterapkan.

## 6. Web dan mobile

Tata letak yang disetujui untuk profil sendiri dan profil kontak ada di [desain profil Follow yang ringkas](FOLLOW_PROFILE_DESIGN.md).

| Permukaan | Hasil yang diharapkan |
|---|---|
| Profil orang lain | Jumlah **Follower** tanpa tautan daftar. Tombol **Ikuti**, **Diminta**, **Mengikuti**, atau **Ikuti Balik** sesuai status. Tanda **Teman** saat mutual. Gunakan izin server untuk aksi Pesan dan Telepon. |
| Profil saya | Jumlah **Follower** dan **Following** sebagai dua tautan. Tampilkan empty state, pencarian jika tersedia pada komponen yang dipakai, dan error jaringan yang dapat dicoba ulang. |
| Daftar saya | Tampilkan identitas akun, status relasi, dan opsi yang sah. Pisahkan tab atau tampilan **Follower**, **Following**, dan **Permintaan**. Counter permintaan terpisah dari follower. |
| Pengaturan privasi | Tiga kontrol independen untuk akun privat, penerima DM baru, dan penerima panggilan. Jelaskan bahwa akun privat perlu menyetujui follow, dan DM yang sudah terbuka bisa terus dibalas. |
| Chat lama dan aksi pengelolaan | Composer mengikuti `can_send_dm`. Tampilkan **Hapus chat untuk saya** dan **Akhiri izin membalas** sebagai dua tindakan. Sinkronkan tampilan dan izin yang berubah ke perangkat terkait. |
| Pencarian dan pemilih teman | Hormati akses DM dari server. Untuk permukaan yang memang memilih Teman, tampilkan mutual dan gunakan istilah yang konsisten. |

- Mobile mulai dari `UserProfileScreen`, `FriendsListScreen`, `NewChatScreen`, `ChatScreen`, pengaturan, `ConnectionContext`, API dan cache SQLite yang dipakai. Jangan turunkan `can_call` atau `can_send_dm` dari entri cache teman. Namespace cache per akun dan tenant serta segarkan pada sesi, perubahan follow, blokir, privasi, close, dan resume.
- Web mulai dari profil kontak, layar chat, pengaturan akun, API client, dan aksi panggilan. Pakai komponen dan token desain repo. Terapkan label Indonesia dan Inggris, aksesibilitas keyboard dan screen reader, serta state loading dan gagal.
- Optimistic UI cocok untuk feedback tombol. Jangan memberikan izin komunikasi secara optimistis. Timeout pada follow atau approve memicu rekonsiliasi dengan server, dan respons dari akun atau profil yang sudah berpindah harus diabaikan.
- Gunakan notifikasi permintaan dan persetujuan sesuai pola inbox yang sudah ada setelah audit infrastruktur. Skip push duplikat pada retry atau backfill. Kandidat notifikasi follow publik bisa ditentukan saat implementasi.

## 7. Migrasi data dan kompatibilitas

### Backfill

1. Tambahkan skema secara aditif pada PostgreSQL dan SQLite. Pastikan migrasi skema dapat dijalankan ulang dan kegagalan membuat status kesiapan terlihat sebelum cutover.
2. Salin tiap relasi lama `accepted` menjadi dua baris aktif, dengan tenant dan waktu historis. Verifikasi keberadaan kedua pengguna dan tangani anomali sebagai hitungan terpisah.
3. Pertahankan baris blokir. Jangan buat follow atau permintaan dari relasi `blocked`. Pertahankan `pending` dan `declined` lama sebagai riwayat transisi. Keduanya tidak muncul sebagai follow aktif atau permintaan baru. Pengguna bisa memulai follow baru sesuai status publik atau privat akun tujuan. Jelaskan perubahan tersebut di catatan rilis.
4. Pemetaan P0 berbasis kode dan fixture: privat lama `friends/friends`; publik mempertahankan `friends` yang valid pada masing-masing field metadata karena guard profil mobile memakainya, sedangkan field tanpa pembatas historis menjadi `everyone`. Struktur metadata rusak dikarantina secara konservatif. Ini berbeda dari default akun baru `everyone/friends`. Tabel lengkap beserta kategori invalid, bukti caller dan batas validasi ada di [serah terima P0 bagian 2](FOLLOW_P0_HANDOVER.md#2-preferensi-historis-dan-pemetaan-migrasi-final). Distribusi data representatif tetap harus diperiksa P1/P7 sebelum cutover. [Penyimpanan pengaturan profil mobile](../../../mobile/src/utils/profileDraft.ts)
5. **Migrasi izin DM historis dihitung per penerima.** Jika A pernah mengirim pesan ke B, B mendapat izin membalas A. Jika B juga pernah mengirim pesan, izin aktif di kedua arah. Jika hanya A yang pernah mengirim, pesan baru A → B mengikuti pengaturan DM B. Gunakan identitas pengirim pada baris pesan pengguna di DM 1-on-1 sebagai bukti, termasuk baris yang ditandai terhapus untuk semua orang atau tersembunyi oleh clear per anggota. Isi pesan tidak perlu diperiksa dan riwayat yang tersembunyi tetap tersembunyi. Keberadaan room, `cleared_at` saja, log panggilan, dan event sistem tidak cukup sebagai bukti. DM tanpa bukti pesan memakai aturan penerima pada pesan berikutnya. Pasangan yang diblokir tidak memperoleh izin dari backfill. [Perilaku penghapusan pesan](../../../backend/internal/store/sql.go#L1969)
6. Jalankan backfill dalam batch. Gunakan penanda versi migrasi atau checkpoint yang tahan restart. Pisahkan backfill dari penulisan fitur aktif agar pengulangan job tidak membuat lagi follow yang dihapus, mengembalikan izin membalas yang sudah diakhiri, atau menimpa preferensi baru. Bandingkan jumlah relasi accepted dengan jumlah arah yang disalin, blokir, akun per kategori privasi, dan DM yang lolos backfill.

### Rilis bertahap

- **Pra-cutover**. Terapkan skema dan kode kompatibilitas, uji di staging, jalankan backfill lalu rekonsiliasi delta mutasi lama sebelum mengaktifkan pembacaan baru. Gunakan sinkronisasi perubahan atau jeda singkat khusus mutasi relasi saat cutover sehingga hanya ada satu sumber tulis aktif.
- **Klien lama**. Pertahankan endpoint dan bentuk respons yang dipakai APK lama, selama hasilnya bisa diproyeksikan dengan aman. Daftar Teman lama dapat menampilkan mutual. Status lama yang tidak dapat mewakili follow satu arah atau `nobody` harus tetap ditolak pada server bila aksesnya tidak sah.
- **Tindakan lama yang ambigu**. Jangan terjemahkan permintaan atau unfriend lama secara diam-diam menjadi persetujuan follow arah balik dan jangan timpa pengaturan baru dari payload metadata klien lama. Gunakan jalur upgrade untuk mutasi yang tidak dapat dipetakan dengan aman. Pertahankan operasi blokir dan unblock yang kompatibel serta akses riwayat yang sah. Uji APK produksi yang dirujuk `PROMPT.md`, web, dan APK baru pada sesi yang berjalan bersamaan.
- **Aktivasi**. Backend menerapkan aturan kontak yang sama untuk semua versi klien. Gunakan kontrol rollout yang sesuai dengan konfigurasi repo untuk UI dan mutasi baru, serta komunikasi yang jelas pada klien lama. Pastikan link push, navigasi, dan data cache pulih setelah upgrade.
- **Rollback**. Hentikan perluasan rollout, sembunyikan UI atau tunda mutasi bila perlu, dan pertahankan data baru. Jangan rollback ke build yang mengabaikan penolakan aktif seperti `nobody`, blokir, atau izin membalas yang telah diakhiri. Siapkan remediasi server yang tetap menerapkan kebijakan terbaru sebelum cutover. Uji jalur recovery pada staging.
- **Pembersihan**. Tinjau penggunaan endpoint lama setelah periode kompatibilitas. Penghapusan data, indeks, atau endpoint lama merupakan keputusan terpisah setelah klien lama tidak lagi membutuhkannya.

## 8. Tahapan implementasi dan kriteria keluar

| Tahap | Cakupan | Kriteria keluar |
|---|---|---|
| 0. Inventaris dan keputusan teknis | Audit caller, aturan lama, data historis, kontrak dan desain UI. | Sumber data, pemetaan migrasi, perilaku legacy, dan keputusan edge case tercatat. |
| 1. Skema dan domain follow | Migrasi aditif, layanan, query jumlah, list, dan mutual. | Skema dan tes relasi lulus di dua DB. Follow dan blokir tidak bisa menghasilkan status aktif yang salah saat berlomba. |
| 2. Kebijakan kontak | Evaluasi izin pengirim terhadap pengaturan penerima, siklus DM, pemeriksaan saat penyimpanan, signaling, dan batas notifikasi. | Semua jalur pesan dan panggilan mematuhi kebijakan yang sama. Retry dan penghapusan pesan lulus. |
| 3. Mobile dan web | Profil, daftar, permintaan, pengaturan, chat, serta panggilan independen dari DM. | Alur dapat diikuti dari profil dan chat pada web serta mobile, dengan copy ID dan EN. |
| 4. Migrasi dan kompatibilitas | Backfill, data historis, Wuzz Grid, account erasure, dan dukungan klien lama. | Rekonsiliasi staging lulus, akses lama tetap aman, serta simulasi cutover dan recovery punya bukti. |
| 5. Validasi rilis | Suite penuh, uji lintas perangkat, observasi staging, dan dokumen. | Bukti tes tercatat dan pemilik produk dapat meninjau kesiapan rilis. Deploy dan rilis mengikuti otorisasi repo. |

## 9. Matriks verifikasi

| Uji | Hasil yang harus terlihat |
|---|---|
| Publik, privat, cancel, tolak, terima, unfollow | Transisi, dua arah follow, daftar, dan jumlah konsisten. |
| Dua permintaan privat bersamaan | Dua pending tetap pending. Mutual setelah keduanya aktif. |
| Approval dari akun lain atau notifikasi lama | Operasi ditolak atau tidak mengubah permintaan terbaru. |
| Default akun baru | Akun publik, DM Semua Orang, dan Telepon Hanya Teman. |
| Semua opsi DM dan Telepon pada kedua arah | Publik atau privat tidak menggantikan aturan kontak. Pending tidak memberi izin follower. |
| B mulai DM ke A lalu A membalas | Berhasil setelah pesan pertama tersimpan. Membuka room kosong atau gagal simpan belum memberi hak membalas. |
| Hapus pesan pertama, clear, atau hapus semua pesan | Izin membalas tetap ada. Hapus chat untuk saya hanya mengubah tampilan dan riwayat akun yang menjalankannya. |
| Akhiri izin membalas | Periksa aturan penerima hanya pada arah yang dicabut. Pesan masuk yang lolos aturan tidak memulihkan izin. Pesan baru yang sah dari pemilik izin memulihkannya. Perangkat kedua milik pemilik melihat perubahan yang sama. |
| Close dan pengiriman bersamaan, retry pesan lama | Hasil konsisten lintas instance. Retry identitas pesan lama tidak membuka ulang. |
| Blokir sebelum atau sesudah follow dan DM | Dua arah follow, komunikasi, dan undangan panggilan ditolak. Unblock tidak mengembalikan hak lama. |
| DM dibatasi dan panggilan diizinkan | Panggilan bisa berdering sesuai izin. Percakapan belum terbuka untuk pengirim yang tidak lolos kebijakan DM. |
| Penerima memilih Tidak Satupun | Offer tidak sampai, tanpa push atau dering. Uji app foreground, background, dan layar terkunci. Outgoing dari akun itu tetap bisa berjalan bila diizinkan target. |
| Profil sendiri, profil orang lain, URL daftar langsung | Hanya pemilik dapat mengakses dua daftar. Pengunjung melihat jumlah follower saja. |
| Tenant berbeda dan akun dihapus | Tidak ada counter, data follow, kontak, atau permintaan yang bocor lintas tenant. Follow akun terhapus dibersihkan. |
| Follow dalam volume tinggi | Cursor stabil saat timestamp sama, tidak ada N+1, dan query plan memakai indeks. |
| Migrasi DM historis | DM dua arah memberi izin kedua pihak. DM satu arah hanya memberi lawan bicara izin membalas pengirim lama. Uji juga pesan terhapus yang masih punya penanda, riwayat yang disembunyikan, room tanpa bukti pesan, dan pasangan terblokir. |
| Migrasi dan rerun | Teman lama tetap mutual, blokir tetap bekerja, dan perubahan izin setelah cutover tidak tertimpa. |
| Wuzz Grid, grup, feed, pesan E2EE | Papan Teman menampilkan mutual. Alur grup, audiens feed, dan penanganan pesan E2EE tetap mengikuti kontrak yang ada. |
| Jaringan putus dan lintas perangkat | Timeout dapat direkonsiliasi, notifikasi tidak ganda, dan UI memperbarui status pada perangkat lain. |

Jalankan uji integrasi terarah untuk `connection`, `store`, `messaging`, `ws`, dan `api`, serta uji race pada mutasi terkait. Sebelum rilis, jalankan `go test -v ./...`, `go vet ./...`, `npm run build` di frontend, dan `npx tsc --noEmit` serta tes unit relevan di mobile. Simulasikan cutover dengan PostgreSQL dan uji jalur SQLite. Verifikasi manual web dan dua HP yang mewakili APK lama serta APK baru, termasuk panggilan background dan layar terkunci.

Pantau jumlah kegagalan backfill, error izin internal, penolakan panggilan dan DM, antrean permintaan, serta latensi query. Gunakan agregat tanpa teks pesan, token, atau data lokasi. Baseline dan batas rollback ditetapkan dari staging sebelum aktivasi produksi.

## 10. Keputusan teknis yang masih perlu ditetapkan

- Pemetaan preferensi historis lokal sudah ditetapkan P0; verifikasi agregat data representatif sebelum cutover dan copy penjelasan arsip permintaan pertemanan lama masih terbuka.
- Apakah kontrol **Hapus follower** dan push follow publik masuk rilis pertama. Persetujuan follow privat dan tampilan daftar pemilik sudah termasuk cakupan.
- Copy penghapusan chat dan pencabutan izin per penerima, serta daftar aksi klien lama yang memerlukan upgrade.
- Cara rollout dan durasi kompatibilitas berdasarkan versi aktif. Jika ditemukan akun yang memiliki DM historis tanpa bukti pesan karena retensi lama, ukur jumlahnya sebelum menetapkan pengecualian.
- Format persetujuan lokasi, izin perangkat, siapa yang dapat tampil, dan data yang boleh diungkap Nearby dibahas dalam rencana tersendiri.

## 11. Sinkronisasi dokumentasi saat implementasi

Catat aturan final di `docs/domains/USER_CONNECTIONS.md`, `MESSAGING_CHAT.md`, `WEBRTC_CALLING.md`, serta `PROFILE_IDENTITY.md` sesuai dampak. Sinkronkan referensi API, kedua OpenAPI, arsitektur, peta platform, log progres, dan status produk. Tambahkan catatan operasi bila rilis memperkenalkan sakelar atau prosedur cutover. Rencana monetisasi telah ditinjau untuk cakupan ini. Fitur ini tidak menambah kuota Free/Pro, hadiah, pembayaran, atau penempatan iklan.
