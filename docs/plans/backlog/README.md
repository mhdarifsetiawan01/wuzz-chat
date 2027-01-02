# Backlog Wuzz Chat — Indeks dan Sisa Pekerjaan

> Diperbarui 31 Des 2026. Serah terima 21 Nov ada di bagian 0a dan sesi 14–15 Nov di bagian 0. Sumber kebenaran sisa pekerjaan untuk sesi AI mana pun. Berkas selesai ada di `../archived/28-10-2026-backlog-selesai/`. Aturan kerja ada di `PROMPT.md`; runbook operasional di `docs/OPERATIONS.md`.
> **Kerjakan hanya yang diminta pengguna.** Memiliki item di sini bukan izin implementasi.

## Prioritas Feed dan profil sosial — 1 Jan 2027

- [x] Aktivasi awal Fase 1 dengan `3b0170cd` dan migrasi lulus. Lima gambar terverifikasi pada R2 privat dan URL publik lama sudah dicabut. [Bukti aktivasi](../active/SOCIAL_NETWORK_R2_QA.md#kesiapan-vps-dan-migrasi).
- [ ] [Backend perbaikan audit lanjutan Fase 1](../active/SOCIAL_NETWORK_R2_QA.md#deploy-backend-perbaikan--1-januari-2027) telah terpasang dan smoke test publik lulus. Lengkapi QA dua akun pada perangkat, verifikasi CMS yang tayang, dan periksa sampel dashboard penyimpanan.

- [x] [Perbaikan audit sebelum aktivasi Fase 1](../active/SOCIAL_NETWORK_R2_QA.md#audit-akhir-fase-1) lulus lokal. Verifikasi perangkat dan laporan web tetap di gerbang QA R2.

- [ ] WuzzChat Social Network. Fase 2 selesai, backend `0531ad8d` aktif dan APK QA build 96 lulus smoke test profil. AAB R2 `1.61.0 (97)` disetujui Play Console dan VPS mengumumkan `1.61.0 (97)` (`MIN_MOBILE_BUILD=93`). Verifikasi web/CMS dan klien Play lama masih terbuka. [Master Plan](../active/SOCIAL_NETWORK_MASTER_PLAN.md) · [QA R2](../active/SOCIAL_NETWORK_R2_QA.md).

- [x] Backup awal, backup final, dan [uji pemulihan arsip asli](../../OPERATIONS.md#backup-lokal-feed-sebelum-migrasi) lulus. Operator mengonfirmasi salinan final terenkripsi tersimpan terpisah.
- [ ] Uji header cache origin pada respons Feed dan gambar yang diizinkan saat QA. Periksa binding R2 di environment Worker lain bila ada.

## Tinjauan token R2 Semantic Academy

- [ ] **Ditunda atas keputusan pengguna, 31 Des 2026.** Token build `semantic-academy-web` masih memiliki izin `Workers R2 Storage — Edit` untuk seluruh akun, termasuk bucket privat WuzzChat. Pengguna menerima risiko ini sementara. Peninjauan tidak menghalangi Fase 1 atau migrasi media. Saat pengguna membuka kembali tugas ini, periksa binding dan kebutuhan R2 pada proses build serta deploy Semantic Academy sebelum menyesuaikan izin. Belum ada perubahan token.

## Proteksi Paket PRO Permanen (Lifetime) dari Pembelian Ulang

- [ ] **Dicatat 2 Jan 2027 (ditunda sesuai arahan pengguna).** Pada `backend/internal/store/pro_store.go` (`PurchaseProWithStars`), pembelian Paket PRO mandiri saat ini menjalankan `ON CONFLICT (tenant_id, user_id) DO UPDATE` yang menimpa `valid_until` dan `source`. Jika pengguna yang sudah diberi Pro permanen manual dari `/admin/plans` (`days = 0`, `valid_until = NULL`, `source = 'manual'`) tidak sengaja membeli Paket PRO lagi di aplikasi (Star/Play), status permanennya bisa tertimpa menjadi durasi 30 hari. Rencana perbaikan: tambahkan guard di backend (tolak pembelian jika `plan = 'pro' AND status = 'active' AND valid_until IS NULL`) dan tampilkan status "Pro Permanen" tanpa tombol beli di mobile.

## Selesai terbaru — Obrolan suara grup, polish gelembung chat, identitas akun & foto grup

### Obrolan suara di dalam grup (Audio-Only Voice Room — Meeting & Podcast)

- [x] **Selesai & diaudit 2 pass di `dev` (27 Des 2026 — tes otomatis 100% PASS, menunggu deploy VPS/Vercel & uji perangkat):** Ruang obrolan suara *audio-only* di Grup Induk (`grp_`) berbasis LiveKit Cloud (`canPublishSources: ["microphone"]` JWT & `"MICROPHONE"` Twirp) & FGS `microphone` (**0 dep native baru, 0 izin Play baru**). Header grup **Menu Kipas 3 ikon (`Live`, `Meeting`, `Podcast`)**, mode **Meeting** (grid Zoom) & **Podcast** (2 zona Pembicara/Pendengar + Angkat Tangan) terkunci sejak sesi dibuat (DEC-V13), **Sticky Top Banner + In-Chat Voice Card** auto-arsip, **Global Top Push-Down Mini-Bar** lintas layar untuk Host & Peserta, badge `AUDIO` di Home, monetisasi **Gratis / Berbayar Star** + kuota **Paket Pro** + **Tambah Durasi Star** (100% platform), Web Admin **`/admin/voice`** terpisah, dan guardrail izin mikrofon Android 11–16+ anti *force close*. Verifikasi: `go vet && go test -count=1 ./...` PASS, `frontend next build` (32/32) + `admin-voice.cjs` PASS, `mobile tsc` + `76/76` unit test PASS, `security-scan.sh` `PASS=10 WARN=1 FAIL=0`. Spesifikasi: [`GROUP_VOICE_ROOM.md`](GROUP_VOICE_ROOM.md) · Arsip: [`../archived/27-12-2026-group-voice-room/HANDOVER.md`](../archived/27-12-2026-group-voice-room/HANDOVER.md).

### Polish UI/UX gelembung chat saat pesan dikirim (*Mobile Only*)

- [x] **Selesai & terbukti di HP fisik `RMX3506` (27 Des 2026):** Memperhalus keluarnya gelembung chat baru di **Mobile Android** saja (Web dikecualikan) dengan animasi native driver ringan (*slide-up + subtle scale + fade*, ~200–240ms, hormati *Reduce Motion* via singleton `useReduceMotion`), perbaikan *stable local key* (`client_key`: `temp_id → server_id` di `optimisticMerge`, `messageStatus`, dan `MessageContext.reconcileHistory`) agar tidak berkedip saat ACK/reconnect, komponen `MessageStatusIcon` (micro-pop 160ms), *press feedback* tombol kirim di `ChatInputBar`, serta tracker pesan baru berbatas FIFO di `ChatScreen` (tanpa re-animasi saat buka riwayat/scroll, 0 error `logcat`, `74/74` unit test lulus). Spesifikasi: [`CHAT_BUBBLE_ANIMATION.md`](CHAT_BUBBLE_ANIMATION.md) · Arsip: [`../archived/27-12-2026-chat-bubble-animation/HANDOVER.md`](../archived/27-12-2026-chat-bubble-animation/HANDOVER.md).

## Selesai terbaru — Identitas akun dan foto grup

### Pengajuan akun terverifikasi

- [x] Rancang dan implementasi pengajuan dari aplikasi (`VerificationScreen`, `VerificationApplyModal`), integrasi Star Escrow + SKU Play `star_verified_30d` (**Active** di Play Console 4 negara, harga final 500 Star / 30 hari), Profile Lock Opsi A, serta peninjauan, delegasi & bypass manual step-up password di Dashboard Admin (`/admin/verifications`) pada `main` (`6c60453`, **terbukti live di VPS, Vercel & HP fisik `RMX3506`**; menunggu build & publish AAB `1.54.0 (89)` oleh pengguna). Arsip: [`../archived/26-12-2026-account-verification/HANDOVER.md`](../archived/26-12-2026-account-verification/HANDOVER.md).

### Ganti foto grup

- [x] Implementasi unggah, ganti, lihat, dan hapus foto grup di backend (`2994ec0`) dan Android (**27 Des 2026, terbukti live di VPS & perangkat fisik `RMX3506`**).
- **Yang sudah dikerjakan:** backend `purpose=avatar` (maks 5 MB, `avatarImageMIMEs`, magic bytes, `R2GroupAvatarVerifier`, `GetTicketOwner`), `PATCH /api/groups/{id}` (`remove_avatar: true`, avatar-only, `edit_info` RBAC, `MediaReleaser`, WS `group_info_updated`), serta UI Android (`GroupAvatarPickerSheet`, *deferred upload* di `NewGroupScreen` & `EditGroupInfoModal`, Hero Avatar di `GroupInfoScreen`, sakelar UI `edit_info` di `GroupSettingsScreen`, anti *ghost-avatar* & real-time sync di `ChatScreen` & `ConversationContext`). Arsip: [`../archived/27-12-2026-group-avatar-android/HANDOVER.md`](../archived/27-12-2026-group-avatar-android/HANDOVER.md).

### Hapus grup, transfer kepemilikan, dan keluar dari grup

- [x] Rancang & implementasi aksi **Hapus Grup** (soft-delete 7 hari + `GroupPurgeWorker` + `POST /api/groups/{id}/restore`), **Transfer Kepemilikan** atomik (`POST /api/groups/{id}/transfer-ownership`, pemilik lama → `admin`), dan alur pemilik keluar di mobile (**backend & web terbukti live di VPS/Vercel `49fa754`**, **mobile terbukti di HP fisik `RMX3506` pada APK QA `com.wuzzchat.mobile.p5qa`**; mobile masuk rilis APK/AAB Play berikutnya).
- **Aturan final yang diterapkan:** blokir hapus/transfer bila ada Live aktif/`paused`; transfer mematikan `paid_groups` & mengembalikan escrow `held`; hapus grup menolak (`409 pending_creator_earnings`) selama masih ada `creator_earnings` `pending`/`disputed` 14 hari; semua aksi mencatat `group_ownership_audit`; pemilik tunggal yang menekan Keluar diarahkan ke konfirmasi Hapus Grup.

### Bug grup yatim tanpa pemilik

- [x] Perbaiki alur keluar pemilik terakhir (`RemoveGroupMember` transaksional + `FOR UPDATE`, anti-swallow error, fail-closed `409 creator_must_transfer`/`creator_must_delete` khusus `grp_`) + tes regresi SQLite & PostgreSQL 16 (**terbukti live di VPS `49fa754`**).
- [x] Siapkan audit baca saja di Dashboard Admin (`/admin/orphan-groups`, `GET /api/admin/orphan-groups`, 1 query CTE terindeks dalam transaksi `READ ONLY`, Admin Utama saja, ekspor CSV/JSON) memisahkan grup 0 anggota vs grup masih beranggota + kandidat pewaris (**terbukti live di VPS & Vercel `49fa754`**, latensi `601ms–982ms`, `CPU 0.00%`, `RAM 8.24 MiB`).
- [ ] **Tindak lanjut kandidat produksi (ditunda sesuai arahan pengguna 26 Des 2026):** hasil audit nyata di `/admin/orphan-groups` menemukan **3 grup di Kategori 1 (0 anggota)** dan **0 grup di Kategori 2 (masih beranggota)**. Pembahasan pembersihan 3 grup kosong Kategori 1 ditunda untuk sesi mendatang (wajib tinjau sangkutan data + *re-check* atomik sebelum eksekusi).

## Wave 1 International Readiness — Verifikasi dan rilis

Production `1.51.0 (85)` sudah tayang di Google Play sejak 24 Desember 2026. Indonesia, Malaysia, Singapura, dan Thailand tercantum sebagai negara target.

- [ ] Verifikasi pemasangan, listing Inggris, serta ketersediaan dan harga Star dari akun Play di tiga negara baru.

[Handover Wave 1](../archived/24-12-2026-wave1-international-readiness/HANDOVER.md) · [Paket listing](../../play-store/WAVE1_SEA_LISTING.md)

## 0a. Serah terima sesi 21 Nov 2026 (BACA DULU)

**Keadaan:** `main` = `c5b0f23` **dideploy** 21 Nov ±02.42 WIB (cek pasca-deploy bersih). `dev` di depan `main` dengan commit dokumen saja (belum di-push). Build 1.46.0 (78) tayang di Produksi; `MIN_MOBILE_BUILD` dan `LATEST_MOBILE_*` = 78/1.46.0.

**Selesai sesi ini:**
- Star Tahap 0: harga final D1-D2 (Rp100/Star, paket 50/100/500, toko 15%, platform 20%, tahan 14 hari, grup 10-1.000 Star; `group_price_max`=1000 diterapkan). PPN 11% ditambahkan di atas harga oleh Google (bukti Order management). Tiket dukungan Play **9-6163000041569** dibuat (jawaban AI Play positif, tunggu staf). Draf perjanjian mitra kreator (E3) dan brief konsultan (C1-C6): Claude Docs pengguna + salinan `stars/CREATOR_AGREEMENT_DRAFT.md`, `stars/CONSULTANT_BRIEF.md`. Rincian `STARS_STAGE0.md`.
- Backend (dideploy): OpenAPI YAML yang rusak sejak 15 Nov diperbaiki, dua salinan disatukan + `TestOpenAPISpecCopiesInSync`; audit OpenAPI domain auth, pesan, media, koneksi; galat JSON `chat_handler.go` di-escape; receipt dibatasi room (REST/WS/push); ACK media gagal-tertutup. Rincian `docs/progress/BACKEND.md` entri 21 Nov.
- Dokumen: 119 tautan `file:///` diganti relatif, rujukan mati diperbaiki. Bucket R2 diukur ulang: tidak ada berkas yatim baru sejak 5 Nov (bagian 2b #12).

**Mulai di sini (berurutan, kerjakan hanya yang diminta):**
1. Uji di HP (butuh adb): receipt/ACK nyata setelah deploy (cek log), teks notifikasi `notif_text`, dua perbaikan `InviteScreen`, pemulihan pembelian Star setelah aplikasi dimatikan.
2. Audit OpenAPI lanjutan mulai domain grup (urutan di `docs/progress/BACKEND.md`); opsional tambah dependensi `gopkg.in/yaml.v3` agar tes memvalidasi YAML (perlu persetujuan pengguna).
3. Pengguna: rekening bank Play (A2), kirim brief + draf perjanjian ke konsultan, trader status UE, cek manual 6 kandidat berkas yatim (2b #11), tunggu jawaban tiket Play.

**Jebakan sesi ini:** jaringan laptop memblokir DNS Supabase/`wuzzhub.id` (cara kerja di `OPERATIONS.md`); deskripsi YAML berisi `": "` wajib dikutip; dialog "Sukses" setelah ganti profil Android diduga bukan bug (`progress/MOBILE.md`).

## 0. Serah terima sesi 14-15 Nov 2026

**Mulai di sini (sesi berikutnya):**
1. ~~Cek status build 77~~ Build 77 **disetujui dan di-Publish 15 Nov 2026** (tayang di Produksi). **Build 1.46.0 (78) disetujui Google dan tayang di Produksi** (dilaporkan pengguna 21 Nov 2026); pengguna menaikkan `MIN_MOBILE_BUILD=78` di env produksi. `LATEST_MOBILE_BUILD`/`LATEST_MOBILE_VERSION` juga 78/1.46.0.
2. **Keputusan 15 Nov 2026: buka pembelian Star untuk umum tanpa menunggu gerbang Tahap 0 B/C** (risiko diterima; `STARS_STAGE0.md` bagian 4). Grup berbayar tetap khusus mitra kreator, dengan tombol "Daftar menjadi Creator". Kodenya (Creator, daftar pembelian admin, Saldo Star dimuat ulang saat aktif) di `dev`, *tes saja*.
3. **Keadaan 15 Nov 2026 ±13.05 WIB: keempat sakelar Star MENYALA di produksi** (termasuk `STARS_PLAY_BILLING` dan `STARS_TEST_GRANTS`; keputusan pengguna, dibiarkan dengan sengaja), mendahului urutan di `docs/OPERATIONS.md`. Backend+frontend `295068ba` sudah dideploy dan alur Creator *terbukti* di HP. Masih belum: rekening bank (harga final diputuskan 21 Nov 2026, `STARS_STAGE0.md` bagian D), build 1.46.0 (78) **tayang di Produksi** dan `MIN_MOBILE_BUILD=78` (21 Nov 2026, laporan pengguna; `LATEST_MOBILE_*` juga 78/1.46.0). **Pembelian Star uang nyata pertama terbukti** hari itu (tidak di-refund), (`STARS_TEST_GRANTS` dikosongkan pengguna 15 Nov 2026). Grup "Pasukan Gibran Bersatu" tidak lagi berbayar setelah uji (aktifkan ulang bila perlu).
4. Sisa Tahap 0 tetap dikerjakan setelah live: pertanyaan dukungan Play (Lampiran B), konsultasi C1-C3, trader status UE, perjanjian mitra kreator (E3, wajib sebelum menyetujui kreator selain pemilik; **draf ada sejak 21 Nov 2026**, tautan di `STARS_STAGE0.md` bagian E, belum final).

**Fokus terakhir: Wuzz Chat V2** (Fase 15 `docs/ROADMAP.md`). Semua kode di bawah sudah di `main` dan di-push; isi `dev` sama dengan `main`. Untuk keadaan terkini pakai `git log origin/main`, bukan hash di catatan ini.

**Tahap 1, tautan undangan grup privat: LIVE.** Backend dan landing web `/join` sudah dideploy; mobile teruji di HP (dua profil Android). Rincian: `PRIVATE_GROUP_INVITES.md`, `docs/domains/GROUP_FORUM.md` aturan 9, `docs/progress/MOBILE.md`.
- Build **1.45.0 (77)** di **Internal testing** sejak 14 Nov 2026 (memuat undangan, teks notifikasi `notif_text`, perbaikan kode pendek huruf `i`, Star 2a/2b, perbaikan garis gestur). **Dikirim ke Produksi 15 Nov 2026 ±04.10 WIB, disetujui Google dan di-Publish pengguna 15 Nov 2026 (tayang).**
- Belum dilihat di HP: **teks notifikasi baru** (`notif_text`). Ma Stw bisa mengajukan lagi ke "Grup Tes Privat" setelah ±02:30 15 Nov 2026 (jeda penolakan). Tautan aktif grup itu sekarang mode persetujuan (lihat Info Grup). Catat hasilnya di `docs/progress/MOBILE.md`.

**Tahap 2a, Star & grup privat berbayar (tanpa Play Billing): SELESAI dan *terbukti* di HP 14 Nov 2026; semua sakelar MATI di produksi.** Desain `STARS_PAID_GROUPS.md`, aturan `docs/domains/STARS_WALLET.md`.
- Backend + `/admin/stars` (web) + mobile sudah di `main`; backend dan frontend 2a **sudah dideploy**. Uji HP 16.07-16.38 dengan `STARS_ENABLED`, `PAID_GROUPS_ENABLED`, `STARS_TEST_GRANTS` dinyalakan sementara lalu dikosongkan lagi oleh pengguna (dicek: baris Saldo Star hilang). Rincian per langkah, temuan, dan yang belum teruji: `docs/progress/MOBILE.md`.
- **Sudah di APK lokal terpasang (build 14 Nov 17.07), belum dilihat di HP:** dua perbaikan `InviteScreen` (jumlah anggota dimuat ulang setelah bayar; tombol tidak lagi terkunci setelah galat 402/409/404). Lihat sekilas saat uji Star berikutnya.
- **Perbaikan lain sesi ini, *terbukti* di HP:** garis gestur Android tidak lagi menimpa tab bar dan kolom ketik (jarak bawah minimum 16 dp; HP Realme melaporkan inset bawah ±1 dp). Rincian `docs/progress/MOBILE.md`.
- **Data uji yang tertinggal di produksi (sengaja, tidak dihapus):** @semantic berstatus mitra kreator aktif; "Grup Tes Privat" punya baris `paid_groups` nonaktif (harga 95); @mastwofficial bersaldo **100 Star dari `test_grant`** (riwayat: kredit uji +100, akses −10, refund +10). Buku besar append-only: bila perlu dinolkan, pakai entri koreksi admin, jangan hapus baris.
- **Tahap 0 DIMULAI 14 Nov 2026** (sisi pengguna): daftar kerja dan gerbang di `STARS_STAGE0.md`. Keputusan: jual atas nama pribadi dulu (akun developer personal; jenis profil pembayaran tidak bisa diubah setelah dibuat). Tahap 2b (Play Billing) baru setelah gerbang bagian 4 dokumen itu lengkap. Angka masih sementara (Rp100/Star, platform 20%, potongan toko 15%, masa tahan 14 hari).
- **Tahap 2b (pembelian Star lewat Play): SELESAI, dideploy, dan *terbukti* dengan pembelian uji nyata 14-15 Nov 2026; keempat sakelar MATI lagi (dicek di `.env` VPS 15 Nov ±01.10 WIB).** Hasil per kasus: `STARS_PLAY_BILLING.md` 12d (beli, konsumsi, batal, ditolak, tertunda, voided dibalik, beli Star lalu bayar grup dari HP kedua).
  - Play Console: build **1.45.0 (77)** ber-billing ada di **Internal testing** saja. **Gerbang Play `PLAY_STORE_LISTING.md` 2.6 butir (1)-(4) SELESAI 15 Nov 2026** (teks Star tayang, Data Safety dipublikasikan, IARC pembelian digital Ya dikirim, Financial features tetap "tidak ada"), jadi build ini secara Play boleh dipromosikan dengan sakelar Star tetap mati. Menyalakan Star untuk pengguna tetap menunggu `STARS_STAGE0.md` bagian 4. IARC sudah dipublikasikan; **build 77 tayang di Produksi 15 Nov 2026** (disetujui, di-Publish). Selama build 77 di Produksi, **jangan menyalakan `STARS_PLAY_BILLING`** (pengguna nyata akan ditagih). Build 77 **belum** memuat peringatan saldo Star di modal Hapus Akun (`c856e35` masuk setelah bump versi): sebelum Star dinyalakan untuk pengguna, rilis build 78+. **Build 1.46.0 (78) tayang di Produksi, `MIN_MOBILE_BUILD=78` (21 Nov 2026)** (memuat peringatan itu dan "Daftar menjadi Creator").
  - Temuan 15 Nov: Data Safety yang tayang sejak 8 Okt kurang 4 kategori (Pesan, Aktivitas aplikasi, App info, ID perangkat); sudah dilengkapi. Trader status UE tingkat aplikasi masih kosong (dilewati di quick checks).
  - Produk `star_50`/`star_100`/`star_500` aktif (hanya Indonesia, harga sementara). Penguji lisensi: daftar `Penguji Star` (hanya akun pemilik); jangan centang daftar "Internal Test".
  - Berikutnya (hanya bila diminta): ~~web admin daftar pembelian/utang, Saldo Star memuat ulang saat aplikasi kembali aktif~~ (di `dev` 15 Nov 2026), uji yang tersisa (pemulihan setelah aplikasi dimatikan, akun lain di perangkat yang sama, utang, halaman kedua voided), trader status UE tingkat aplikasi, kirim pertanyaan dukungan Play (`STARS_STAGE0.md` Lampiran B). Teks Star `/privacy` `/terms` `/delete-account` sudah tayang 15 Nov 2026.
- **Data uji Star di produksi (sengaja dibiarkan):** @mhdarifsetiawan mitra kreator aktif, saldo **150 Star dari pembelian uji Play** (gratis, penguji lisensi), pemilik grup "Pasukan Gibran Bersatu" (berbayar 50 Star, anggota @semantic yang membayar 10 dan @vanyzter yang membayar 50; pendapatan kreator 60 "diproses"). @vanyzter juga punya pembelian uji Play. Data uji 2a di bawah tetap.
- **Jangan menyalakan sakelar Star untuk pengguna** sebelum Tahap 0 dan deklarasi Play selesai. Sakelar berlaku global (bukan per akun). Selama `STARS_PLAY_BILLING` menyala, pengguna build 77 yang **bukan** penguji lisensi ditagih uang sungguhan.

**Pelajaran sesi ini (jebakan):**
- Periksa `git branch --show-current` tepat sebelum commit; branch sempat berpindah ke `main` di tengah sesi.
- Ubah env backend VPS di `~/wuzz-chat/backend/.env` lalu `docker compose up -d` (bukan `restart`). Endpoint Star tanpa token menjawab 401 baik sakelar nyala maupun mati; cek lewat aplikasi atau `docker compose exec ... env`.
- Uji HP lewat adb dengan dua profil Android (user 0 = @semantic, user 10 = @mastwofficial): **kedua profil terkunci** setiap kali dipindah (`am switch-user`); pengguna harus membuka, dan tangkapan layar layar kunci kosong. Kelompokkan langkah per profil agar perpindahan sedikit. FCM ke profil di latar belakang tertunda sampai profil aktif.
- Memicu penyegaran AppState: `input keyevent HOME` lalu `am start --user <n> -a android.intent.action.MAIN -c android.intent.category.LAUNCHER -n com.wuzzchat.mobile/.MainActivity` (`monkey --user` tidak membuka aplikasi). Deep link: `am start --user <n> -a android.intent.action.VIEW -d https://chat.wuzzhub.id/join/<token> com.wuzzchat.mobile`.
- Sebelum `adb install -r` APK lokal, bandingkan sidik SHA-256 penanda tangan (`apksigner verify --print-certs`) dengan APK terpasang (`adb pull` dari `pm path`); beda tanda tangan berarti jangan uninstall (kunci E2EE hilang). Satu install memperbarui semua profil.
- Hindari mengendalikan Chrome di HP pengguna untuk uji web (tab pribadi dan lembar kata sandi tersimpan muncul); pakai Chrome headless di laptop dengan profil sementara.
- Uji backend lokal tanpa menyentuh produksi: jalankan binari dari folder yang tidak berisi `.env` (`.env` lokal = produksi), `DATABASE_URL=sqlite://...`; rewrite `/api` frontend terkunci ke `localhost:8080` saat build.
- SQLite: `busy_timeout` hanya terpasang di satu koneksi pool, jadi tulis bersamaan bisa `SQLITE_BUSY`; uji konkurensi di Postgres (`PG_TEST_ADMIN_DSN`, kontainer `postgres:16-alpine` port 54329).
- Dialog "Sukses" tampil di atas daftar obrolan setelah mengeluarkan anggota lalu berpindah profil Android: diselidiki 21 Nov 2026, dugaan kuat bukan bug (dialog global + navigasi kembali ke beranda saat root dipasang ulang); tidak diubah. Rincian `docs/progress/MOBILE.md`.
- Uji Play Billing: penguji lisensi boleh memakai APK sideload (nama paket sama), tapi Play baru mengenal produk setelah satu build ber-billing diunggah ke track mana pun. Kartu uji ada di dialog Play (approves, declines, slow approve/decline, approves then charges back). Voided baru terbaca pada sapuan per jam berikutnya (jam ke-n sejak backend dinyalakan).
- Saat mengendalikan HP lewat adb, ambil tangkapan layar sebelum setiap ketukan: pengguna bisa sedang memakai HP yang sama, dan ketukan yang meleset bisa membuka aplikasi lain (sempat membuka aplikasi Pesan).
- Di kolom harga Grup Berbayar, ketukan pertama pada "Simpan" saat keyboard terbuka hanya menutup keyboard; ketuk sekali lagi dan pastikan `PUT /api/groups/{id}/paid` muncul di log.

## 1. Berkas aktif

| Berkas | Status | Catatan |
|---|---|---|
| [`PERFORMANCE_AND_DB_LOCALIZATION.md`](PERFORMANCE_AND_DB_LOCALIZATION.md) | **Backlog baru (30 Des 2026), belum dimulai** | Peta jalan lanjutan kecepatan aplikasi pasca optimasi WS `c1408ea` (1,7–3,1 dtk ➔ 1,2 dtk): **kolokasi PostgreSQL di VPS (+ backup R2 terenkripsi) / Supabase Singapore** (target kirim chat **~0,2–0,3 dtk**), kolokasi Redis lokal, kompresi `GET /api/follows/status` (1,7 dtk ➔ 1 query), throttle `revalidate()` & coalescing `GET /api/conversations` di mobile, delta `joinRoom(since)`, serta opsi PL/pgSQL jika bertahan di Seoul. |
| [`UI_UX_REDESIGN.md`](UI_UX_REDESIGN.md) | **Tahap 1–4 SELESAI & diaudit (29 Des 2026); Tahap 5 backlog** | Standar desain **Tinted Glass & Soft Depth** (*Light & Dark Mode*) selesai diterapkan pada **Chat Grup/DM, Profil, & Info Grup** (`78/78` unit test PASS, arsip [`29-12-2026-mobile-tinted-glass-redesign`](../archived/29-12-2026-mobile-tinted-glass-redesign/HANDOVER.md)). Sisa Tahap 5: Home/Daftar Chat, Feed, Settings, dll. |
| [`STICKERS_FREE_PREMIUM.md`](STICKERS_FREE_PREMIUM.md) | **v1 SELESAI & lulus audit 3-pass di `dev` (3 Jan 2027); fase lanjutan backlog** | Fitur **Sticker Chat v1** (statis `WebP`/`PNG`, **Gratis** & **Eksklusif PRO**, Mobile + Admin Web `/admin/stickers` + Backend R2/WS/REST) selesai & diarsipkan ke [`../archived/03-01-2027-stickers-free-pro/HANDOVER.md`](../archived/03-01-2027-stickers-free-pro/HANDOVER.md). Fase lanjutan (animasi, audio, kreator/Stars, Web Chat) tetap di backlog. |
| [`GROUP_AI_BOT.md`](GROUP_AI_BOT.md) | **Backlog baru (29 Des 2026), belum dimulai** | **AI Bot di Dalam Grup** yang bisa mengirim chat acak/terjadwal sesuai instruksi (kuis, teka-teki, pemantik obrolan). Detail pemicu, kontrol biaya LLM, dan privasi menunggu sesi diskusi lanjutan. |
| [`NOTIFICATION_DIRECT_REPLY.md`](NOTIFICATION_DIRECT_REPLY.md) | **Backlog baru (28 Des 2026), belum dimulai** | Balas chat langsung dari bar notifikasi (*Direct/Inline Reply*) + tombol **Tandai Dibaca** (*Mark as Read*) untuk **DM & Grup**. Interview lanjutan & desain teknis (background E2EE, Android `RemoteInput`, REST send path) menunggu giliran prioritas. |
| [`GROUP_VOICE_ROOM.md`](GROUP_VOICE_ROOM.md) | **Draf spesifikasi disepakati (27 Des 2026), belum dieksekusi** | Obrolan suara grup *audio-only* (Mode Rapat Zoom ⇄ Mode Podcast), LiveKit + FGS `microphone` eksisting, Gratis/Berbayar Star, benefit durasi Paket Pro, tambah durasi pakai Star (V1 Host/Owner, dinamis dari admin), arsitektur *scalable* untuk Pause/Gift/Forum/patungan Star. |
| [`CHAT_BUBBLE_ANIMATION.md`](CHAT_BUBBLE_ANIMATION.md) | **SELESAI & *terbukti* di HP fisik `RMX3506` (27 Des 2026)** | Polish animasi gelembung chat baru di **Mobile Android** saja (`useNativeDriver`, anti-kedip *stable local key* `client_key`, `MessageStatusIcon`, tombol kirim `ChatInputBar`, singleton `useReduceMotion`, `74/74` unit test lulus). Arsip: [`../archived/27-12-2026-chat-bubble-animation/HANDOVER.md`](../archived/27-12-2026-chat-bubble-animation/HANDOVER.md). |
| [`LIVE_HOST_PERMISSIONS.md`](LIVE_HOST_PERMISSIONS.md) | **Masuk AAB 1.53.1 (88), QA Android 15 terbuka** | Periksa izin sebelum host mulai/lanjutkan live dan sebelum tamu naik panggung. Layanan Android mengonfirmasi keberhasilan sebelum media diaktifkan. |
| [`ADS_AND_REWARDS_PLAN.md`](ADS_AND_REWARDS_PLAN.md) | Draf. **Belum boleh dieksekusi** | Akun AdMob sudah dibuat dan `app-ads.txt` tayang (28 Okt); SDK iklan baru setelah perintah eksplisit. Setiap fitur baru wajib dicek terhadap rencana ini. |
| [`FORUM_MONETIZATION_PLAN.md`](FORUM_MONETIZATION_PLAN.md) + [`_BACKLOG.md`](FORUM_MONETIZATION_BACKLOG.md) | Live (Free/Pro, Perpanjang forum) | Tenggat 1 Nov dan ±20 Des 2026; bug B1-B10, fitur F1-F8, keputusan produk di berkas backlog. |
| [`GOOGLE_LOGIN.md`](GOOGLE_LOGIN.md) | Fase 1-4 live, fase 5 ditunda | Pembekuan otomatis 30 Okt 2026 23:59:59 WIB. |
| [`VIDEO_MESSAGE_R2.md`](VIDEO_MESSAGE_R2.md) | Tahap 1-4 selesai, web ditunda | Cek bagian 6 (thumbnail lokal dan ACK sekali) sebelum menganggapnya terbuka. |
| [`FORUM_BUBBLE.md`](FORUM_BUBBLE.md) | Tahap 1-2 selesai, tahap 3 ditunda | Tahap 3 butuh desain per-tenant untuk AI Memory. |
| [`MOBILE_LINKED_DEVICES.md`](MOBILE_LINKED_DEVICES.md) | Selesai kecuali audit | Audit akar penyebab inventaris lama/kuota dan target yang sepenuhnya offline masih terbuka. |
| [`FEED_UPLOAD_HARDENING.md`](FEED_UPLOAD_HARDENING.md) | **Fase 1–4 SELESAI & *terbukti* di VPS + HP fisik `RMX3506` (23 Des 2026)** | `A1`/`A4` (kompresi `react-native-compressor`, 0 dep native baru), `B1` (verifikasi magic-bytes R2 `POST /api/feed`), `B2` (blok `.apk` dinamis **1A**), `B4` (kuota harian dinamis `/admin/uploads` **2A**), `B6`, `C1`, `C2` (galeri swipe `1/2 ↔ 2/2` terbukti di HP), `C7`, `C8` selesai; item ditunda: `A2`, `B3`, `B5`, `C3–C5`. |
| [`PRIVATE_GROUP_INVITES.md`](PRIVATE_GROUP_INVITES.md) | **LIVE.** Backend dan landing `/join` dideploy 14 Nov 2026; mobile *terbukti* di HP 14 Nov 2026 dan tayang di build 77 (Produksi 15 Nov 2026). Belum dilihat: teks notifikasi `notif_text` | Wuzz Chat V2 Tahap 1: tautan undangan grup privat yang bisa dicabut + persetujuan admin. Tanpa uang; Star/grup berbayar menyusul (Fase 15). |
| [`STARS_PAID_GROUPS.md`](STARS_PAID_GROUPS.md) | Disetujui 14 Nov 2026. **Tahap 2a dan 2b selesai, dideploy, *terbukti*** (sakelar mati). 15 Nov: diputuskan dibuka untuk umum; "Daftar menjadi Creator" di `dev` | Wuzz Chat V2 Tahap 2: Star (hanya dibelanjakan) dan grup privat berbayar. 2a tanpa Play dulu; 2b Play Billing setelah merchant aktif. Tahap 0 belum; semua sakelar mati. |
| [`STARS_PLAY_BILLING.md`](STARS_PLAY_BILLING.md) | Disetujui 14 Nov 2026. **Backend dideploy, mobile di build 77 (Produksi 15 Nov 2026), *terbukti* dengan pembelian uji** (sakelar mati); web admin daftar pembelian/utang di `dev` (15 Nov); menyalakan: urutan di `OPERATIONS.md` | Star Tahap 2b: produk Play, pembelian mobile (`expo-iap`), verifikasi dan konsumsi di server, voided/utang, sakelar `STARS_PLAY_BILLING`. Kode boleh paralel dengan Tahap 0; rilis menunggu gerbang. |
| [`STARS_STAGE0.md`](STARS_STAGE0.md) | Dimulai 14 Nov 2026 (tanpa kode) | Tahap 0 Star: profil pembayaran Play (individu), pertanyaan ke dukungan Play, konsultasi hukum/pajak, keputusan harga, dokumen pengguna, deklarasi Play; gerbang sebelum Tahap 2b. |
| [`CLIENT_CLONE_PLAN.md`](CLIENT_CLONE_PLAN.md) | Draf diperbarui 30 Nov 2026 (belum dikerjakan; sesi dan repo lain) | Kloning aplikasi klien (khusus mobile, tanpa web chat, tanpa E2EE dulu/Opsi A, tanpa panggilan suara, Login Google-only mobile + password khusus `/admin`, semua media R2, grup privat & berbayar Star). Berjalan penuh tanpa Play Console (APK lokal + Star mode `mock`); Play Console masuk fase lanjutan F–G. |
| [`b2b-widget/README.md`](b2b-widget/README.md) | Diskusi, ditunda | Prasyarat audit tenant T1-T6 sudah selesai. |

## 2. Sisa dari rencana yang sudah diarsipkan

**Exclusive Group Live Streaming V1 (diarsipkan 23 Des 2026 ke `../archived/23-12-2026-group-live-streaming/`):**
- [Pemeriksaan izin kamera/mikrofon untuk siaran live](LIVE_HOST_PERMISSIONS.md) sudah diterapkan dan diuji pada Android 11. Verifikasi Oppo Android 15 masih diperlukan.
- Fase 0.1–0.2 (LiveKit Cloud `wuzz-chat-live`, webhook produksi, SDK mobile, FGS `camera`/`microphone` disetujui di Play Console rilis `81 / 1.47.1`), Fase 1–5, audit & hardening Security/Perf (16 Des 2026), keep-awake (`3c60410`), dan audit mutual exclusion M2 (`f36feec`) telah selesai.
- Sisa di sisi pengguna: uji silang 2 HP (*mutual exclusion* Call ↔ Live pada build `1.48.0 (82)+`) dan keputusan menyalakan `live_enabled=true` permanen di `/admin/live`.

**Wuzz Grid (ditutup pengguna 28 Okt 2026; tidak dikejar kecuali dibuka lagi):**
- Belum teruji di HP: notifikasi pengingat benar-benar muncul dan ketukannya membuka game; opsi "sembunyikan dari teman dan grup" dilihat dari akun lain; lencana pembeku saat streak 0; tema gelap kartu pengingat dan papan skor.
- Akun uji sengaja dibiarkan: `@mhdarifsetiawan` (`hide_from_social` ON, pengingat ON, papan publik OFF) dan `@vanyzter` (papan publik ON). Laporan uji "LAPORAN UJI ... abaikan" di `/admin/reports` perlu ditutup pengguna.
- Cara uji pengingat: setelah tengah malam, ubah `GAME_REMINDER_TIME` di env VPS ke sekitar 5 menit ke depan, restart backend, buka aplikasi sekali, tunggu, lalu kembalikan ke `19:00`.

**Moderasi (live):** pencarian laporan per pengguna, UI banding, saluran email, "Tangguhkan lewat username" di Kelola Moderator, notifikasi Telegram dipindah ke grup. Catatan moderator tidak dihapus otomatis (jangan isi data pribadi).

**Token/sesi (live):** konfirmasi log produksi `POST /api/auth/refresh 200` dari aplikasi (UA `WuzzChat-Mobile/<versi>`); cara cek di `docs/OPERATIONS.md`.

**Performa mobile (tuntas):** B3 (opsional, butuh keputusan keamanan) dan D6 (ukur hanya bila riwayat panjang terasa lambat).

**Forum Completion Loop (selesai):** uji notifikasi `memory_draft_ready` nyata (warm/background/cold start) dan dedup ketukan; kasus akses dicabut atau draf dihapus/ditinjau admin lain; pencarian arsip; "Lihat Pesan Asli"; membuka whitelist AI Memory.

## 2b. Belum teruji: pelepasan media & penyapu unggahan yatim (5 Nov 2026)

Kode ada di `main` (`78cfd04`, `bf913a0`, `770f38a`). Deploy backend oleh pengguna: `78cfd04` dan `bf913a0` **sudah** (5 Nov 2026); `770f38a` **sudah** (dikonfirmasi pengguna 14 Nov 2026). Rincian teknis: `docs/domains/MEDIA_LIFECYCLE.md`, `docs/progress/BACKEND.md`, `FEED_UPLOAD_HARDENING.md` (A3). Legenda: **terbukti** = dilihat di produksi; **tes saja** = hanya tes otomatis; **belum** = belum dicoba.

| # | Hal | Status | Cara memverifikasi |
|---|---|---|---|
| 1 | Hapus postingan Feed mengantrekan lampiran | **terbukti** (log `[MediaRelease] Berkas diantrekan`, 5 Nov 2026 19:05 waktu server) | - |
| 2 | Berkas dari #1 benar-benar hilang dari R2 | **belum** (menunggu pengguna) | Buka `https://media.wuzzhub.id/902d11b9-59c9-4593-adfc-f0dd0369d6fb.jpg` (jendela penyamaran / Ctrl+Shift+R); harus 404. Log: `[PurgeWorker] Antrean berkas yatim: 1 terhapus`. Siklus `PurgeWorker` jatuh di menit :52 waktu server, jatuh tempo 1 jam setelah diantrekan |
| 3 | Ganti foto profil melepas foto lama | tes saja | Ganti avatar akun uji, cari `[MediaRelease]` di log, cek link foto lama setelah ±2 jam. Catatan: foto dari login Google bukan milik R2 dan sengaja diabaikan (belum dicoba) |
| 4 | Tiket unggah tercatat di `upload_tickets` | **belum** (sudah dideploy, belum dilihat; saat dicek tepat setelah deploy belum ada tiket) | Unggah media dari HP, lalu di DB: `SELECT COUNT(*), MIN(created_at) FROM upload_tickets;` (akses DB oleh pengguna). Tidak ada baris log sukses; hanya `[UploadTicket] Gagal` bila galat |
| 5 | Penyapu unggahan yatim, mode `dry` | **belum** (`UPLOAD_ORPHAN_SWEEP` kosong = mati) | Tunggu ≥ 4 hari sejak deploy `bf913a0` agar ada tiket matang, set `dry`, `docker compose up -d`, baca log `[UploadSweep]`, cocokkan contoh yatim dengan bucket |
| 6 | Penyapu mode `true` (penghapusan nyata) | **belum**, jangan sebelum #5 bersih | Hanya setelah `dry` tidak menandai berkas yang masih dipakai |
| 7 | Hapus pesan untuk semua orang melepas lampiran | tes saja (sudah dideploy, belum dicoba di produksi) | Kirim gambar ke grup uji, hapus untuk semua orang dalam 60 detik, cari `[MediaRelease]`, cek link ±2 jam kemudian (404) |
| 8 | Kasus tepi #7 | **belum** | (a) pesan yang sudah diteruskan: berkas harus tetap ada; (b) "hapus untuk saya": berkas harus tetap ada; (c) media DM E2EE; (d) video: thumbnail ikut hilang |
| 9 | Ganti avatar grup melepas avatar lama | tes saja (sudah dideploy, belum dicoba di produksi) | Ganti avatar grup uji (foto, bukan emoji), cari `[MediaRelease]`, cek link lama |
| 10 | `cmd/orphanreport` | **terbukti** (dijalankan pengguna di produksi 5 Nov 2026: 20 objek, 5 kandidat yatim 2,3 MiB) | - |
| 11 | Keenam kandidat yatim dicek manual (lima 16-25 Okt + `7e7d2121…jpg` 4 Nov) | **belum** | Buka link tiap kunci; bila ada yang ternyata masih tampil di aplikasi, pemeriksaan rujukan tidak lengkap (kabari AI), lalu boleh dihapus dari dashboard R2 bila memang yatim |
| 12 | Ukur ulang bucket | **selesai 21 Nov 2026** (AI menjalankan biner `orphanreport` hasil kompilasi silang di VPS dengan `.env` VPS, atas persetujuan pengguna, karena DNS jaringan laptop memblokir Supabase): 15 objek, 9 dipakai (3,4 MiB), 0 diantre, 0 terlalu baru, **6 kandidat yatim (2,4 MiB)**: lima kandidat 16-25 Okt yang sama + `7e7d2121-1c18-4404-9890-3951d27b7f69.jpg` (4 Nov 07.56, kemungkinan berstatus "terlalu baru" pada 5 Nov). **Tidak ada kandidat baru sejak perbaikan dideploy 5 Nov**, jadi A3 dianggap selesai; antrean hapus kosong. Daftar: `~deploy/kandidat.csv` di VPS (hapus setelah #11) | - |

**Sengaja tidak dicakup:** pesan dan postingan yang dihapus moderator (bukti laporan ditahan 90 hari; keputusan terpisah), media lama Supabase (bukan milik R2, tidak disentuh), dan sapu bucket otomatis (diputuskan tidak dibangun karena nilainya kecil). **Batas yang diketahui:** pemeriksaan rujukan dilakukan saat berkas dilepas, bukan saat dihapus fisik, jadi rujukan baru dalam jeda 1 jam tidak terdeteksi.

**Temuan terpisah, SELESAI 14 Nov 2026:** `TestShortLinkHandler_CreateAndResolve` flaky karena pola validasi kode pendek menolak huruf `i` (±13% kode pendek produksi tidak bisa dibuka). Diperbaiki di backend, web, dan mobile (`docs/progress/BACKEND.md`, entri 14 Nov). Berlaku setelah deploy backend/frontend dan build APK baru.

## 3. Backlog lain yang belum dimulai (dari serah terima 7 Okt 2026)

- Hardening unggahan Feed (lihat berkas di atas).
- Login Google di web (moderator Google-only belum bisa masuk `/admin`).
- Fase 5 Google: hapus akun tidak aktif (ditunda sengaja; tinjau paling lambat kuartal 2 2027).
- Tutup `POST /api/auth/register` lama setelah klien baru tersebar; hapus kartu "Saya sudah punya akun" setelah masa transisi (`GOOGLE_LOGIN.md` bagian 14.1).
- Latensi kecil opsional: pemanasan cache tenant/peran/penangguhan saat startup. (`receipt` dan `media/ack` **diputuskan tidak dioptimasi 21 Nov 2026**, alasan di `SECURITY_AND_PERFORMANCE.md`; dua celah akses yang ditemukan di jalur itu sudah diperbaiki di `dev`.) Konteks: `docs/SECURITY_AND_PERFORMANCE.md`, bagian "Putaran kedua".
- Ide baru (5 Nov 2026), belum diputuskan: Star dan grup privat berbayar dengan pencairan ke kreator; benturan dengan Poin dicatat di `ADS_AND_REWARDS_PLAN.md` bagian 14. Tahap 1 (tautan undangan, tanpa uang) dikerjakan sejak 14 Nov 2026: `PRIVATE_GROUP_INVITES.md`. Tahap 0 (hukum, merchant, harga) di sisi pengguna.
- Ide ditunda: bubble chat AI atas memori (RAG), sinkron kontak (biaya OTP, izin `READ_CONTACTS`), multi-tenant B2B/widget, SVG ikon final (ikon mobile masih placeholder; pengguna menggambar sendiri).
- Dokumentasi: audit OpenAPI (B8) dan verifikasi dokumen domain (B9). Audit B8 grup dimulai dari lima operasi izin dan pembisuan pada tiga rute. Kelanjutan B8 mencakup operasi grup lain, lalu domain berikutnya sesuai urutan di [progres backend](../../progress/BACKEND.md). Status B8/B9 tercatat di [backlog forum](FORUM_MONETIZATION_BACKLOG.md).
- ~~Utang tautan dokumen~~ **SELESAI 21 Nov 2026:** 119 tautan `file:///home/...` di `PROGRESS.md`, `SECURITY_AND_PERFORMANCE.md`, `PROJECT_STATE.md`, `MOBILE_INTEGRATION_GUIDE.md` diganti tautan relatif (4 menunjuk berkas yang sudah pindah ke `backend/internal/shared/`); rujukan ke `ARCHITECTURE_AUDIT.md`, `GROUP_MEMORY_AI_SPEC.md`, `HEADLESS_INTEGRATION_GUIDE.md`, `MODULAR_MONOLITH_DDD.md` (dihapus 27 Sep, `b2f53ec`) diarahkan ke penggantinya di `docs/context/`/`docs/domains/`; jalur `frontend/`, `mobile/DESIGN.md`, `.agents/AGENTS.md` di `PROGRESS.md` diberi `../`. Pemeriksaan: 0 tautan relatif rusak di 73 berkas `.md` aktif (arsip `docs/plans/archived/` tidak diperiksa).
