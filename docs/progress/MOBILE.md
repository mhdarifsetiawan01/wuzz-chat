# 📱 Mobile Progress Log — Wuzz Chat

## Perbaikan audit lanjutan Feed Fase 1 · lokal

Pratinjau personal berbentuk teks. Feed membuang konten saat izin tidak pasti, memakai percobaan ulang terbatas, dan menampilkan tombol **Coba lagi** apabila permintaan gagal. Perubahan dependensi transitif mempertahankan versi aplikasi dan versi framework native. APK yang terpasang di RMX3506 berasal dari `3b0170cd`. Perubahan mobile di `2e2a3445` lulus tes lokal dan masih menunggu QA perangkat. [Bukti dan batas QA](../plans/active/SOCIAL_NETWORK_R2_QA.md#perbaikan-audit-lanjutan-fase-1).

## Audit mobile Feed Fase 1 setelah kembali Normal · 1 Januari 2027

Audit mencatat pratinjau personal memuat aset eksternal dan pemeriksaan akses berkala yang gagal dapat mengosongkan Feed sampai pengguna memuat ulang. QA ulang dua akun pada perangkat produksi masih terbuka. [Bukti, hasil tes dan batas](../plans/active/SOCIAL_NETWORK_R2_QA.md#audit-lanjutan-setelah-kembali-normal).

## APK Fase 1 · 1 Januari 2027

**Terbukti.** APK ARM64 dan ARM 32-bit `1.59.0 (95)` lulus verifikasi. Pembaruan di tempat ARM64 pada RMX3506 berhasil. [Bukti instalasi dan batas pengujian](../plans/active/SOCIAL_NETWORK_R2_QA.md#apk-fase-1-di-rmx3506). Tidak ada perubahan kode mobile.

## Perbaikan audit Fase 1 · 31 Desember 2026 · tes saja

`feedSession.ts` mempertahankan hasil tulis saat izin berubah. UI menunggu konfirmasi hapus dan menangani hasil terbit yang belum pasti. Pratinjau personal tidak memakai cache chat. SQLite membersihkan data sebelum membuat indeks. TypeScript dan 106 berkas uji lulus. Belum diuji pada dua perangkat. [QA R2](../plans/active/SOCIAL_NETWORK_R2_QA.md#audit-akhir-fase-1).

## Hapus Pengikut · 31 Desember 2026 · tes saja

Daftar Pengikut, API dan terjemahan ID/EN diperbarui. Tes dialog dengan mock dan TypeScript lulus. Tampilan dan pencabutan akses dua perangkat belum diuji.

## Privasi Feed Fase 1 · 31 Desember 2026 · tes saja

`feedSession`, `FeedContext` dan SQLite membersihkan konten pribadi saat izin berubah. Hanya Resmi disimpan di disk. `useFeedPost` memeriksa ulang kartu chat dan pembaca tanpa snapshot navigasi. Gambar memakai header sesi ke API, share hanya ID. Tes mencakup penolakan cache lama, pergantian sesi, mutasi dan pagination lambat. Belum diuji di HP. R1 ikut R2. [QA gabungan](../plans/active/SOCIAL_NETWORK_R2_QA.md).

## Fase 0 / R1 — isolasi tiga tab Feed Android (31 Desember 2026, dev)

- **Terbukti pada baseline**: RMX3506 dengan APK `1.58.1 (94)` menampilkan kartu pengumuman di Terbaru dan Jelajah setelah refresh Resmi. Waktu pengamatan dari rekaman ada di [catatan QA R1](../plans/active/SOCIAL_NETWORK_R1_QA.md).
- **Tes otomatis.** `FeedContext` dan `feedSession` mengikat cache, permintaan, pagination dan mutasi ke akun serta tab yang sesuai. `FeedScreen` mempertahankan daftar native per tab dan melepas media saat Resmi ditinggalkan. `feedApi` mendukung pembatalan, `sqliteStorage` mengganti cache halaman pertama secara transaksional, dan `CreatePostModal` mengabaikan penyelesaian lintas sesi. Typecheck dan 103/103 berkas tes lulus. Pemindai stabilitas menghasilkan 6 PASS, 1 WARN lama, 0 FAIL.
- **APK perbaikan pertama**: `1.59.0 (95)` terpasang di RMX3506. Tidak ada kartu lintas jenis tab yang terdeteksi saat uji online dan putus-sambung. Terbaru mempertahankan posisi gulir, Jelajah perlu perbaikan. **APK terbaru**: rebuild `1.59.0 (95)` lulus uji ulang transisi dan mempertahankan posisi gulir ketiga tab. **Terbukti pada MP4 aktif**: tidak ada track audio media aplikasi setelah berpindah dari Resmi ke Terbaru atau Jelajah. Saat kembali ke Resmi, tampil thumbnail dan tombol Putar. Pengumuman QA sudah dihapus. **Latensi terkontrol lulus** dengan tambahan 325 ms per arah di RMX3506. **Pagination perangkat lulus** dengan APK QA ukuran halaman 5. Terbaru memakai kursor dan Jelajah memakai offset 5. Keduanya memuat 5 + 3 kartu unik. Permintaan terlambat dibatalkan dan bisa diulang, posisi gulir bertahan, dan APK normal kembali terpasang. [Rincian](../plans/active/SOCIAL_NETWORK_R1_QA.md).

## Obrolan Suara di Dalam Grup (*Group Voice Room* V1) & Rilis Play Production `1.55.0 (90)` — 27 Desember 2026 (LIVE di Google Play Production)

- Menambah kontrak API `api/voice.ts`, util murni 0-RN `utils/voiceSession.ts` & `utils/activeMediaLock.ts` (mutual exclusion 3 arah Call ↔ Live ↔ Voice bersama `mediaSessionGuard`), guardrail izin mikrofon Android 11–16+ `services/voiceMediaPermissions.ts` (0 kamera, preflight wajib Host sebelum buat sesi, *graceful listen-only* tanpa crash `SecurityException` FGS Android 14+, dialog *Buka Pengaturan*, & `AppState` mid-session revocation), serta i18n ID/EN (`locales/{id,en}/voice.ts`).
- Menambah `context/VoiceRoomContext.tsx` (LiveKit audio-only, countdown, perpanjangan durasi Star live, sinkronisasi WS `activeByGroup`, cleanup otomatis pada disconnect tak terduga) dan komponen modular di `components/voice/`: `GroupHeaderFanMenu.tsx` (Menu Kipas 3 ikon `Live`/`Meeting`/`Podcast` dengan `useNativeDriver: true` & `useReduceMotion`), `VoiceBanner.tsx`, `VoiceCardBubble.tsx`, flush-bottom `CreateVoiceRoomModal.tsx` (mode terkunci sesuai pintu masuk Menu Kipas — DEC-V13), `VoiceTicketSheet.tsx`, `VoiceParticipantTile.tsx`, `VoiceRaiseHandSheet.tsx`, dan `GlobalVoiceMiniBar.tsx` (Global Top Push-Down Bar lintas seluruh layar untuk Host & Peserta).
- Menambah layar Dark Studio `screens/VoiceRoomScreen.tsx` (grid Zoom untuk Meeting, 2 zona Pembicara & Pendengar + antrean *Raise Hand* untuk Podcast, tombol *Izinkan Bicara* untuk peserta ter-mute di Meeting maupun Podcast, strip amber `+Durasi Star` saat ≤ 5 mnt, bottom dock kolom vertikal seragam dengan `numberOfLines={1} adjustsFontSizeToFit` anti potong `Mikrofon` + ikon `mute`/`mic`), foto profil asli peserta via `<Avatar />` di `VoiceParticipantTile.tsx`, ikon `mute`/`mic` di `GlobalVoiceMiniBar.tsx`, serta integrasi di `ChatScreen.tsx` (prop voice terisolasi hanya ke bubble `voice_room_card`), `MessageBubble.tsx`, `GroupSettingsScreen.tsx` (sakelar `start_voice_room`), `App.tsx`, dan `RecentChatsScreen.tsx`/`ChatListItem.tsx` (badge `AUDIO`).
- **Status verifikasi & rilis:** `npx tsc --noEmit` 0 error & **76/76** berkas unit test lulus; **terbukti di perangkat fisik `RMX3506` (`d1333e5`, User 0)**; AAB **`1.55.0 (90)`** sudah **LIVE di Google Play Production** (beserta poster Play Store `04-obrolan-suara.png` / `04-group-voice.png`), dan `MIN_MOBILE_BUILD=90` / `LATEST_MOBILE_BUILD=90` / `LATEST_MOBILE_VERSION=1.55.0` aktif di VPS (probe build `89` → `426`, build `90` → `200`). [Riwayat Play](../PLAY_STORE_MIGRATION.md#rilis-android-1550-90).

## Polish UI/UX gelembung chat di Android — 27 Desember 2026 (terbukti di `RMX3506`)

- Menambah `client_key?: string` non-persisten pada `Message` (`api/types.ts`) dan modul utilitas murni `utils/chatBubbleAnimation.ts` (`BUBBLE_ENTER_ANIMATION`, `STATUS_ICON_ANIMATION`, `SEND_BUTTON_ANIMATION`, `getStableMessageKey`, `resolveReconciledClientKey`, `createNewMessageAnimationTracker` berbatas FIFO 120 entri, 0 impor `react-native`).
- Mempertahankan `client_key` di `utils/optimisticMerge.ts`, `utils/messageStatus.ts` (`applyAckToMessages` & `applyReceiptToMessages`), dan `context/MessageContext.tsx` (`reconcileHistory`, indeks `existingMap` oleh `client_key`) agar `FlatList` tidak melakukan unmount/remount bubble saat `id` optimistik berganti `server_id` atau reconnect.
- Menambah singleton hook `hooks/useReduceMotion.ts` (1 listener global `AccessibilityInfo`) dan komponen `components/MessageStatusIcon.tsx` (micro-pop 160ms `useNativeDriver: true` saat status receipt berubah).
- Memasang entrance animation native-driver (`translateY`, `scale`, `opacity`, 1x saat mount, terpisah dari `panX` *swipe-to-reply*) di `components/MessageBubble.tsx`, *press feedback* + reveal tombol kirim dengan `sendCombinedScale` termemoisasi & auto-reset di `components/ChatInputBar.tsx`, serta wiring tracker pesan baru & `getStableMessageKey` di `screens/ChatScreen.tsx` (tanpa `LayoutAnimation`).
- **Status verifikasi:** **terbukti di perangkat fisik `RMX3506`** (APK QA `1.54.0 (89)` tanpa bump, grup `Test Share Group`: kirim 2 pesan beruntun tanpa kedip, scroll cepat naik-turun stabil, *swipe-to-reply* + kirim balasan normal, uji pesan masuk dari HP lain APK lama, **0 error / 0 warning native driver** di `logcat`; `npx tsc --noEmit` 0 error & **74/74** unit test lulus termasuk `chat-bubble-animation.test.js`).

## Ganti & hapus foto grup di Android — 27 Desember 2026 (terbukti di `RMX3506`)

- Menambah `purpose?: 'feed' | 'avatar'` pada `mediaApi.uploadMedia`, `remove_avatar` & helper avatar di `api/types.ts` / `api/groups.ts`, pure helpers `utils/groupAvatar.ts`, layanan kompresi/upload + cleanup temp `services/groupAvatarUpload.ts`, serta dukungan URI lokal `file://` / `content://` di `Avatar.tsx`.
- Menambah kunci i18n ID/EN (`locales/{id,en}/{chat,groups}.ts`) dan template pesan sistem `avatarUpdated` / `avatarRemoved` di `i18n/serverMessages.ts`.
- Menambah komponen flush-bottom `GroupAvatarPickerSheet.tsx` (`inlineOverlay` anti nested-Modal), integrasi *deferred upload* di `NewGroupScreen.tsx` dan `EditGroupInfoModal.tsx`, edit/lihat/hapus foto langsung di Hero Avatar `GroupInfoScreen.tsx` (patuh `edit_info` RBAC & `pending_deletion`), perbaikan bug *ghost avatar* di `ChatScreen.tsx`, serta patch in-memory WS `group_info_updated` di `ChatScreen.tsx` dan `ConversationContext.tsx`.
- Menambah sakelar UI **Izinkan Admin Ubah Info & Foto Grup (`edit_info`)** di `GroupSettingsScreen.tsx` + kunci i18n ID/EN.
- **Status verifikasi:** **terbukti penuh di perangkat fisik `RMX3506`** (APK QA `1.54.0 (89)`: buat grup berfoto, ganti/lihat/hapus foto, anti *ghost-avatar*, Member Biasa hanya bisa lihat foto fullscreen, Admin `edit_info=true` dapat ubah/hapus foto & pesan sistem ID/EN sinkron, serta mematikan sakelar `edit_info` di `GroupSettingsScreen` langsung menyembunyikan tombol Edit & badge kamera bagi Admin `@mastwofficial`, 0 error `logcat`; `npx tsc --noEmit` 0 error & `73/73` unit test lulus).

## Android build 88 — 26 Desember 2026

- Profil mengambil data identitas dan status Follow secara paralel ketika ID
  target tersedia. Aksi Follow, Pesan, dan Telepon menunggu keputusan server.
- Composer menunggu status izin sebelum menampilkan penolakan. Tiga kali
  pembukaan chat dan alur profil diuji di APK utama build 87 tanpa bump.
  TypeScript dan 70 tes unit lulus.
- AAB 1.53.1 (88) membawa Follow, popup Maintenance, izin kamera/mikrofon
  host dan tamu panggung Live, serta perbaikan chat/profil. Build aktif di Play Production dan menjadi batas minimum VPS.
  Probe build 87 mendapat HTTP 426 dan build 88 mendapat HTTP 200. [Riwayat Play](../PLAY_STORE_MIGRATION.md).

## Follow saat cutover dan popup pemeliharaan — 25 Desember 2026

Aplikasi membaca `follow_contact_enabled` dan `contact_policy_enforced` dari
`/api/config`. Alur pertemanan lama dipakai sebelum cutover. Saat aturan
Follow disegel, UI dan operasi kontak menggunakan jalur Follow, termasuk
saat backend masuk recovery. Izin pesan dan telepon tetap diperiksa server.

Satu popup global mendeteksi HTTP 503 dengan kode `MAINTENANCE_MODE`,
menunggu `Retry-After`, dan tertutup setelah pemeriksaan konfigurasi berhasil.
Kegagalan WebSocket biasa memicu pemeriksaan konfigurasi. Aplikasi menjaga
sesi dan tampilan di belakang popup. Respons 426 `UPGRADE_REQUIRED` dari
operasi pertemanan lama menyegarkan mode kontak; aturan versi minimum
`APP_UPDATE_REQUIRED` tetap membuka popup update.

Popup memakai judul ramah, ikon jam pasir, hitung mundur terpisah, dan
pesan singkat bahwa sesi dan draf tetap tersimpan. Salinan tersedia dalam
bahasa Indonesia dan Inggris. Tampilan terang dan gelap diverifikasi di
RMX3506 pada APK QA 1.52.0 (86) tanpa bump.

APK QA 1.52.0 (86) tanpa bump dipasang pada RMX3506. Satu APK berpindah
dari profil legacy ke Follow ketika fixture berubah, dan membuka DM
mutual dengan Telepon dibatasi. Pada simulasi 503, popup menghitung jeda
sesuai header, menutup otomatis setelah API sehat, dan draf DM tetap ada.
TypeScript, 70 tes unit mobile, build web, tes dan vet backend lulus.
Fixture lokal dihentikan. Catatan ini mendahului cutover dan AAB produksi.

## Izin siaran Live Host dan tamu panggung — 25 Desember 2026

Pembuatan dan pelanjutan live serta permintaan dan penerimaan undangan
panggung menunggu izin kamera dan mikrofon. Penonton tetap dapat bergabung
tanpa izin. Android menahan publikasi sampai layanan native berhasil
masuk foreground. Jika izin atau layanan gagal, ruang live menunjukkan
status dan aksi untuk mencoba mengaktifkan siaran kembali.

QA lokal memakai APK 1.51.0 (85), RMX3506 Android 11, dan backend dengan
media tiruan. Izin ditolak, pembukaan pengaturan, undangan yang tetap
tertunda sampai izin lengkap, dan layanan host/tamu aktif sudah diuji.
TypeScript, 69 tes unit mobile, build web, tes dan vet backend lulus.
Oppo Android 15 dan publikasi media LiveKit nyata masih perlu diuji.
[Rencana dan hasil verifikasi](../plans/backlog/LIVE_HOST_PERMISSIONS.md).

## Profil Follow ringkas — 25 Desember 2026

Profil sendiri menampilkan jumlah follower dan following yang membuka daftar,
serta tombol Privasi dan Permintaan. Profil pengunjung menampilkan jumlah
follower, status mutual, dan satu baris Ikuti, Pesan, serta Telepon sesuai izin
server. Opsi pengunjung dipindah ke menu, dengan QR di header. Bio dapat
diperluas di tempat. [Spesifikasi desain](../plans/active/FOLLOW_PROFILE_DESIGN.md).

APK terpisah **Wuzz Chat Preview 1.51.0 (85)** untuk ARM64 lulus verifikasi
tanda tangan, dipasang, dan dibuka di RMX3506 tanpa bump. Pengujian perangkat
membuka kedua daftar milik sendiri, profil privat pengunjung dengan Pesan
aktif dan Telepon nonaktif, serta menu pengunjung. TypeScript dan 68 berkas
tes unit lulus. Preview memakai fixture sintetis di loopback melalui ADB
reverse dengan jendela review 30 menit. Konfigurasi build reguler dipulihkan.

Setelah review di HP, layar Permintaan memakai header panah kembali dan dua
tab Masuk/Keluar. Aksi Terima/Tolak berada dalam satu baris pada kartu akun.
Daftar Koneksi memakai tab Follower/Following sendiri. Pesan saat daftar
kosong mengikuti tab yang dipilih.
APK Preview 1.51.0 (85) dibangun ulang dan dipasang di RMX3506. Kedua
tab kosong, daftar masuk berisi dua akun, serta persetujuan yang mengubah
satu permintaan menjadi follower terverifikasi di HP dengan fixture lokal.
TypeScript dan 68 berkas tes unit lulus.

Daftar Koneksi kemudian dipadatkan menjadi satu baris per pengguna, dengan
avatar 36 dp, identitas di kiri, dan tombol Mengikuti di kanan pada tab
Following. Aksi berhenti mengikuti dibuka dari tombol itu dan dikonfirmasi
sebelum dikirim. Tab Koneksi menggunakan garis aksen.
APK Preview 1.51.0 (85) terpasang kembali tanpa bump. Kedua tab, pembatalan
dialog, dan penghapusan arah Following dengan arah Follower tetap aktif
terverifikasi di HP. TypeScript dan 68 berkas tes unit lulus.

Editor Privasi diringkas menjadi satu kelompok Akun Privat, Pesan, dan
Telepon. Nilai Pesan dan Telepon ditampilkan di kanan. Panel pilihan
muncul saat baris diketuk, dan pengguna menyimpan perubahan lewat header.
APK Preview 1.51.0 (85) terpasang kembali tanpa bump. Pengujian pada RMX3506
memastikan editor menampilkan tiga baris, DM memiliki tiga pilihan, telepon
memiliki empat pilihan, dan masing-masing pengaturan baru berubah setelah
Simpan tanpa mengubah pengaturan lainnya. TypeScript dan 68 tes unit lulus.

## P7 — tindak lanjut QA terpasang, 25 Desember 2026

**LULUS perangkat lokal** memakai QA existing 1.51.0 (85) pada RMX3506 dan CLI
dengan fixture P7 baru di loopback 18085. Follow pending/approval/mutual, E2EE
dua arah, clear/cold start, revoke/history/restore, call saat DM tertutup dan
nobody ditolak sesudah prepare pada foreground/background/keyguard PASS. Restart
recovery menjaga keputusan dan menahan mutasi; kembali normal tanpa backfill.
Kode produk/versi APK tidak diubah; aplikasi utama 1.50.0 (84) tetap utuh.

Regresi backend 33 paket/762 metode dan build web 26 halaman PASS. Helper/report/
screenshot sintetis ada di [bukti perangkat P7](../plans/active/FOLLOW_P7_EVIDENCE/DEVICE_HANDOVER.md).
QA/CLI/backend/reverse sudah dihentikan/dibersihkan. **P7 tetap TERBLOKIR rilis /
NO-GO**: UI APK lama/dua HP, staging representatif, Redis/FCM/web push/proses mati/
audio tersambung dan rollout artifact belum terbukti. Jalur WS lokal tidak
menggantikan provider push. Berikutnya lanjutan P7; tanpa commit/push/deploy/rilis/
migrasi produksi.


## Follow dan privasi kontak — P5 (25 Desember 2026, `dev`)

**LULUS LOKAL — implementasi, tes otomatis dan dua akun HP + CLI pada fixture lokal.**
API follow/status/daftar/privacy/revoke/prepare, profil dan daftar pemilik,
editor tiga kontrol, composer dari server, dua aksi clear/revoke dan panggilan
terpisah DM tersedia lokal. Snapshot dibatasi tenant/akun/token/target, di-refresh
pada fokus/resume/realtime, tanpa grant dari SQLite teman. Clear memakai cutoff
cache lokal tahan cold start; penolakan call harus cocok ID offer/room.

`npx tsc --noEmit` PASS, `npm run test:unit` PASS 68/68 berkas. Regresi backend
PASS 32 paket; security scan PASS=10 WARN=1 FAIL=0. Web tsc/wrapper API TypeScript
PASS, build CLI masih gagal existing --showConfig. APK QA terpisah di RMX3506
lulus follow/daftar/privasi, DM E2EE dua arah, revoke/pemulihan, clear/cold start
dan call tanpa DM/reject sesudah privacy berubah. Busy profil setelah kembali
dari chat, route profil dari pencarian serta ringkasan/label privacy diperbaiki.
Build/install/smoke APK QA ARM64 PASS. **Belum FCM/audio tersambung, background,
dua HP, matriks APK lama/baru atau cutover**. Gate checkout tetap mati;
gate bersama hanya aktif dalam salinan QA loopback, tanpa data akun produksi.
Manifest, perintah, hasil, checklist tersisa dan paket berikutnya P6 ada di
[serah terima P5](../plans/active/FOLLOW_P5_HANDOVER.md). Tidak ada commit/push/
deploy VPS/rilis/migrasi produksi. P7 menunggu P6; VPS tidak diperlukan untuk uji ini.

## Badge role grup ID/EN (24 Des 2026, `dev`)

- `groupBubble` mengambil label English dari cache konfigurasi saat EN aktif di bubble grup dan Info Grup. Label utama dipakai untuk ID dan konfigurasi lama yang belum memiliki terjemahan. TypeScript dan 63/63 berkas uji lulus. **Terbukti di RMX3506:** APK lokal 84 hasil rebuild menampilkan badge `Owner` di bubble grup. Switch kembali ke ID dan Info Grup masih terbuka.

## Tindak lanjut uji Wave 1 ID/EN (24 Des 2026, `dev`, tes saja)

- `CallsHistoryScreen` memakai kamus ID/EN untuk judul, status pemuatan dan kosong, dialog riwayat, serta pemilih kontak. `ChatListItem` melokalkan label media bawaan yang masih dikirim sebagai string dalam `last_message`.
- Tindak lanjut pada `quotePreview`, `ChatInputBar`, `MessageBubble`, `PinnedMessagesBanner`, `SystemMessageRow`, dan `ChatListItem`: ringkasan balasan lama dan pesan sematan serta pesan sistem grup yang dikenali mengikuti ID/EN. `npx tsc --noEmit` dan `npm run test:unit` lulus (63/63 berkas uji, termasuk paritas 910 key).
- **Terbukti di HP RMX3506 (24 Des 2026):** APK arm64 hasil rebuild `1.49.0 (83)` berhasil dipasang, cold start lulus, dan uji panggilan, pratinjau foto, kotak balasan, pesan mute/unmute, serta rekap Live menunjukkan teks sesuai bahasa aktif. Logcat mencatat 0 crash. Uji lanjutan menunjukkan `Pinned Messages` dan `Photo` pada sematan foto serta balasan terkirim.
- **Terbukti di APK lokal 84 hasil rebuild:** dalam EN, kutipan balasan Semantic ke pesannya sendiri menampilkan `Semantic`, dan kutipan pesan sendiri dari akun di HP menampilkan `You`. Pengguna mengonfirmasi uji internal build `1.51.0 (85)`. Rincian ada di [progres Wave 1](../plans/archived/24-12-2026-wave1-international-readiness/IMPLEMENTATION_PROGRESS.md).

## Group Permissions & Moderation UI + Fix `groupsApi` (23 Des 2026, di `main` `0e79a91`, **terbukti di HP `RMX3506`**)

- **`src/api/{types,groups}.ts` & `src/utils/groupModeration.ts` *(baru)*:** perbaikan bug `updateGroupPermissions` (`PUT` → `PATCH`) & unwrap `{ permissions }`, penambahan `muteGroupMember`/`unmuteGroupMember`, serta utilitas murni (`MUTE_DURATION_OPTIONS`, `SLOW_MODE_OPTIONS`, `isMemberCurrentlyMuted`, `formatMuteRemaining`, `canModerateDeleteGroupMessage`).
- **`src/screens/GroupSettingsScreen.tsx` & `GroupInfoScreen.tsx`:** seksi **Izin Anggota Grup** (`send_messages`, `send_media`, `send_links`, bottom sheet **Mode Lambat**), seksi **Izin Moderasi Admin** (`mute_members`, `delete_messages` khusus Creator), lencana status bisu di daftar anggota, serta aksi **Bisukan / Lepas Bisukan** dengan bottom sheet flush-bottom pemilih durasi + alasan opsional.
- **`src/screens/ChatScreen.tsx` & `src/components/MessageActionSheet.tsx`:** sinkronisasi real-time event WS `group_permissions_updated`/`group_member_muted`/`group_member_unmuted`, banner & kunci input bar saat dibisukan (`grp_`/`sub_`) atau mode pengumuman (`grp_`), pembatasan lampiran saat `send_media=false`, countdown slow mode, serta tombol **Hapus untuk Semua (Admin)** tanpa batas 60 detik.
- **Bukti (*terbukti di HP fisik `RMX3506` ARM64 + live VPS `0e79a91`*):** APK `1.48.0 (82)` (`allowBackup="false"` terverifikasi lewat `aapt2` dengan `tools:replace="android:allowBackup"` di `AndroidManifest.xml` lokal) dipasang via `adb install -r`; uji `Test Share Group` (`send_links`, `Mode Lambat: 10 detik`, bisukan & lepas bisukan `@semantic` 15 menit + lencana amber, hapus pesan `@semantic` >60 dtk via `Hapus untuk Semua (Admin)`) lulus dengan **0 crash & 0 error logcat**; `npx tsc --noEmit` (0 error) & `npm run test:unit` (**60/60 berkas uji lulus**, termasuk `group-moderation.test.js`).

## Security Hardening Wave 3 (P2) — `MED-25`, `LOW-10`, `LOW-12` (23 Des 2026, di `main` `7833b8a`, **terbukti di HP `RMX3506`**)

- **`src/utils/linkUtils.ts` + 7 layar/komponen (`UpdateBanner`, `ForceUpdateModal`, `AgeConsentCheckbox`, `AccountSuspendedScreen`, `UserProfileScreen`, `GoogleOnboardingScreen`, `SettingsScreen`)**: menambah `isOfficialUpdateUrl`, `safeOpenOfficialUpdateUrl`, dan `safeOpenMailto`, serta memigrasikan seluruh `Linking.openURL` mentah (`security-scan.sh` kini `[PASS]`).
- **`src/utils/deepLink.ts` *(baru)* + `App.tsx`**: parser deep-link ketat memvalidasi scheme `wuzzchat:`/`https://chat.wuzzhub.id`, username regex, roomId regex, dan short code.
- **`app.json` + `android/app/src/main/AndroidManifest.xml` lokal**: menambah `"allowBackup": false` di `expo.android` dan menyinkronkan `android:allowBackup="false"` di `AndroidManifest.xml` lokal untuk build AAB rilis Play Console berikutnya (versi tetap `1.48.0 / build 82`).
- **Bukti (*terbukti di HP fisik `RMX3506` ARM64 + live VPS `7833b8a`*):** APK rilis `1.48.0 (82)` dipasang via `adb install -r` (SHA-256 cocok, kunci E2EE utuh); seluruh tab utama (`Obrolan`, `Grup Tes Privat`, DM E2EE `Semantic`, `Feed`, `Panggilan`, `Pengaturan`) & deep link `wuzzchat://u/semantic` berjalan mulus dengan **0 crash & 0 error logcat**; `npx tsc --noEmit` (0 error), `npm run test:unit` (**59/59 berkas uji lulus**, termasuk `deep-link.test.js`), `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**.

## Optimasi Gambar, Strip EXIF, Guard IDN, Penyatuan Link & Galeri Swipe Feed — Backlog 1.4 (23 Des 2026, di `main` `7e2a3f4`, **terbukti di HP `RMX3506`**)

- **Kompresi Gambar & Strip EXIF (`src/utils/imagePrepUtils.ts`, `src/services/imagePrep.ts`, `src/api/media.ts`, `CreatePostModal.tsx`, `ChatScreen.tsx`, `EditProfileModal.tsx`)**: memakai `Image.compress` dari `react-native-compressor@2.0.3` yang sudah terpasang (**0 dependency native baru**); profil `feed`/`chat` maks `1600×1600` JPEG q=`0.8`, profil `avatar` maks `640×640` JPEG q=`0.82`; `exif: false` eksplisit di `ImagePicker`; GIF dilewati; normalisasi nama file tanpa ekstensi untuk `?purpose=feed`; pembersihan file temporer di `finally`.
- **Guard Domain IDN/Punycode & Penyatuan Link (`src/utils/linkUtils.ts`, `src/components/MessageBubble.tsx`)**: menambah `extractHostname` & `isSuspiciousIdnUrl` (konfirmasi dialog sebelum membuka host `xn--` atau non-ASCII di browser) dan menyatukan `MessageBubble` ke `tokenizeLinks`.
- **Galeri Swipe Multi-Gambar (`src/components/MediaViewerModal.tsx`, `PostMedia.tsx`, `FeedScreen.tsx`, `PostReaderScreen.tsx`)**: props opsional *backward-compatible* `mediaUrls`/`initialIndex`, swipe horizontal saat tidak zoom, tombol panah kiri/kanan, dan indikator `1 / N` pada header.
- **Bukti (*terbukti di HP fisik `RMX3506` ARM64 + live VPS `7833b8a`*):** uji unggah 2 gambar sintetis `2000×1500` JPEG melalui `CreatePostModal` → kompresi (`A1`) + direct R2 upload + verifikasi magic-bytes R2 `POST /api/feed` (`B1`) + kuota harian (`B4`) sukses tampil di Feed; buka foto pertama di `MediaViewerModal` (`Foto 1 / 2` + panah `>`), swipe horizontal kiri berpindah mulus ke `Foto 2 / 2` + panah `<` (`C2`); hapus postingan uji sukses; **0 crash & 0 error logcat**; `npx tsc --noEmit` (0 error) & `npm run test:unit` (**59/59 berkas uji lulus**, termasuk `image-prep.test.js` & `link-utils.test.js`).

## Server-Driven UI Config Store & Dynamic Group Role Labels (21 Des 2026, di `main` `ad382fa`, **terbukti di HP**)

- `src/services/appConfigStore.ts` (baru), `App.tsx`, `src/utils/groupBubble.ts`, `src/components/MessageBubble.tsx`, `src/screens/ChatScreen.tsx`, `src/screens/GroupInfoScreen.tsx`: pusat store *server-driven UI config* (`GET /api/config`, hidrasi 0ms via `expo-file-system/legacy` tanpa batas 2 KB, throttle refresh 5 menit + `AppState` foreground + `AbortController` 10 dtk, forward-compatible menyimpan `raw` untuk tema chat/grup masa depan); default `creator` = `"Creator"`, dukungan penuh 7 varian warna WCAG AA (`amber|blue|purple|emerald|rose|slate|none`) di mode Terang & Gelap, tersinkron serentak antara bubble chat grup dan `GroupInfoScreen`.
- **Bukti (*terbukti di HP fisik `RMX3506` ARM64*):** APK rilis terpasang via `adb install -r` melawan live VPS, pengguna mengonfirmasi tampilan bubble grup, badge `Creator`, dan pembaruan label dari `/admin/roles` sesuai; `npx tsc --noEmit` (0 error) & `npm run test:unit` (**56/56 berkas uji lulus**).

## Redesign Tampilan Percakapan Grup Ala WhatsApp + Sentuhan WuzzChat (20 Des 2026, di `dev`, *tes saja*, butuh build baru)

- `src/utils/groupBubble.ts` (baru) + `scripts/test/group-bubble.test.js` (baru): utilitas murni pengelompokan pesan beruntun `≤ 5 menit` lintas hari/pesan sistem (`getClusterPosition`) dan pemetaan pil badge role dinamis (`getGroupRoleBadge`: `creator` → `Pembuat`, `admin` → `Admin`, `member` disembunyikan, role kustom masa depan otomatis terformat kapital rapi).
- `src/components/MessageBubble.tsx`, `src/screens/ChatScreen.tsx`, `src/components/Avatar.tsx`, `src/context/MessageContext.tsx`, `src/api/types.ts`: foto profil kiri-atas dengan ring aksen peran, spacer rata kiri pada pesan lanjutan beruntun, sudut bubble berklaster + jarak vertikal rapat, header nama berwarna + `VerifiedBadge` + pil role dinamis, ketuk foto/nama membuka `UserProfileScreen`, dukungan avatar `emoji:` & reset `hasImageError` saat `avatarUrl` berganti, serta penggabungan `parentGroupDetails`/`groupDetails` + metadata backend (`avatar_url`, `is_verified`, `sender_username`, `sender_role`). Chat 1-on-1 (DM) tidak diubah.
- **Bukti (*tes saja*, belum diuji di HP fisik):** `npx tsc --noEmit` (0 error) & `npm run test:unit` (**56/56 berkas uji lulus**, termasuk `group-bubble.test.js`, `bubble-palette-contrast.test.js`, `theme-palettes.test.js`).

## Hardening Chat 1-on-1, Calling WebRTC, Media & E2EE Klien — Fase 2 Batch M1–M3 (20 Des 2026, di `dev`, sebagian terbukti di HP)

- **Batch M1 (Chat 1-on-1 & Presence Real-Time)**:
  - `src/utils/messageStatus.ts` (baru), `src/utils/historyMerge.ts`, `src/api/types.ts`, `src/services/websocket.ts`, `src/context/MessageContext.tsx`, `src/screens/ChatScreen.tsx`, `src/screens/RecentChatsScreen.tsx`, `src/components/ChatListItem.tsx`, `src/components/MessageBubble.tsx`: perbaikan bug *"selalu online"* DM via `peer_online` + event WS `presence`/`room_users`; status pesan monotonik (`sending < sent < delivered < read`) + ACK timeout 15 dtk → `'failed'` dengan tombol kirim ulang (WCAG `colorErrorText`); guard zombie-socket + reconnect foreground; reset kunci room instan saat ganti chat; fail-closed E2EE saat kirim/edit; perbaikan hapus reaksi terakhir & voice note menunggu ACK server.
- **Batch M2 (Voice Calling & Anti-Regresi LiveKit)**:
  - `App.tsx`, `src/services/mediaSessionGuard.ts` (baru), `src/services/callAudioManager.ts`, `src/services/webrtcService.ts`, `src/services/notificationBackgroundTask.ts`, `src/services/notificationService.ts`, `src/utils/callLifecycle.ts`, `src/context/CallContext.tsx`, `src/context/LiveContext.tsx`, `src/components/ActiveCallOverlay.tsx`: `registerGlobals({ autoConfigureAudioSession: false })`, generasi `audioSessionGen` + `skipStopFgs` (mencegah cleanup lama mematikan `OngoingCallService` saat layar mati/redup), mutual exclusion Call ↔ Group Live, tolak push panggilan >65 dtk & ID notifikasi unik per panggilan, isolasi event WS per room aktif, timeout dering 45 dtk, pemulihan `OfferSDP` cold-start, teardown saat logout/`4001`, hapus SDP palsu `0.0.0.0`, dan `useSafeAreaInsets()` pada overlay.
- **Batch M3 (Media & E2EE Klien)**:
  - `src/api/media.ts`, `src/services/mediaCache.ts`, `src/components/MediaViewerModal.tsx`, `src/components/MessageBubble.tsx`: disk-streaming `uploadMedia` via `createUploadTask(..., BINARY_CONTENT)` + timeout 60/180 dtk & early abort pada `uploadVideo`; hapus target sebelum `moveAsync` (iOS); `expo-sharing` untuk share URI `file://` Android; kartu lampiran dokumen (`isDocument`) dengan unduh + buka/bagikan; nonaktifkan `LinkPreviewCard` pada DM/E2EE.
  - `src/services/crypto.ts`, `src/context/AuthContext.tsx`, `src/screens/ChatScreen.tsx`, `src/context/MessageContext.tsx`, `src/services/keyTransfer.ts`, `src/components/DeviceTransferModal.tsx`: `clearCryptoMemoryCaches()` nol-kan byte kunci AES di RAM saat logout/`4001`/reset/hapus akun/batal konflik; enkripsi `reply_to.content` di wire untuk DM E2EE & dekripsi riwayat/incoming; Zero-Knowledge Key Transfer split `sessionToken` (lookup server) + `wrappingKey` (client-only di `#k=<wrappingKey>` / `<token>.<k>`, kompatibel legacy).
- **Bukti**:
  - *Tes saja*: `npx tsc --noEmit` (0 error), `npm run test:unit` (**55/55 berkas uji lulus**, termasuk 3 suite baru `message-status.test.js`, `call-hardening.test.js`, `key-transfer-zk.test.js`).
  - *Terbukti di Realme `RMX3506` (`app-arm64-v8a-release.apk` via `adb install -r` + live VPS)*: presence DM `Offline ↔ Online` real-time, stabilitas header + keyboard, pesan & `reply_to.content` terenkripsi `e2ee:v1:...` di wire/DB, nol `LinkPreviewCard` di DM, kartu dokumen tampil & membuka Android `ChooserActivity`, panggilan suara WebRTC 46 detik (`2.196.960` frame, `underrun count: 0`, tetap bersuara saat layar redup dekat telinga, `OngoingCallService` berhenti bersih, 0 crash).
  - *Belum teruji di perangkat fisik*: panggilan dengan 2 HP sama-sama memakai APK baru (akan diuji lewat Play Internal Testing), panggilan ke-2 background fisik, mutual exclusion Group Live fisik, dan QR transfer `#k=` lintas perangkat fisik.

## Android Ongoing Call Foreground Service, Cold-Start Calling & Audit Live Device (13 Des 2026, di `dev`, terbukti di HP)

- **Native Android Ongoing Call Service (`com.wuzzchat.mobile.call`, 0 dependensi eksternal)**:
  - `plugins/android-call-service/{OngoingCallService,CallForegroundModule,CallForegroundPackage}.kt` + `plugins/withAndroidCallForegroundService.js` + `plugins/withAndroidPermissionCleanup.js` + `app.json` + sinkronisasi penuh ke `android/` lokal (`AndroidManifest.xml`, `MainApplication.kt`, `proguard-rules.pro`, `call/*.kt`).
  - Mengaktifkan `FOREGROUND_SERVICE` + `FOREGROUND_SERVICE_MICROPHONE` (`android:foregroundServiceType="microphone"`, `exported="false"`, `stopWithTask="true"`, `START_NOT_STICKY`), notifikasi ongoing call (`VISIBILITY_PRIVATE` + `publicVersion` generik di lock screen, chronometer native, tombol *Tutup Panggilan* ber-`FLAG_IMMUTABLE` + validasi `sessionToken`), `PARTIAL_WAKE_LOCK` (`setReferenceCounted(false)`, timeout 2 jam), `PROXIMITY_SCREEN_OFF_WAKE_LOCK` saat Earpiece (`RELEASE_FLAG_WAIT_FOR_NO_PROXIMITY`), serta `AudioManager.MODE_IN_COMMUNICATION` dengan prioritas Bluetooth/headset kabel. Tanpa `setShowWhenLocked` (lindungi chat E2EE di lock screen) dan tanpa `FLAG_KEEP_SCREEN_ON`.
  - **Catatan Play Console**: rilis berikutnya ke Play Store wajib melengkapi formulir deklarasi Foreground Service (`microphone`) (`docs/PLAY_STORE_MIGRATION.md` bagian 2.1b).
- **Perbaikan Cold-Start Incoming Call & Forensik Audio/Lifecycle**:
  - `src/services/notificationTarget.ts` & `src/services/webrtcService.ts`: perbaiki regresi commit `3fa080a` (`value(data.sdp)` memangkas `\r\n` akhir SDP RFC 4566 yang membuat panggilan masuk dari notifikasi saat aplikasi tertutup jatuh ke SDP dummy) dengan `rawNonEmpty(data.sdp)` + normalisasi CRLF di `extractRawSDP()`.
  - `src/context/CallContext.tsx` & `src/utils/callLifecycle.ts` & `src/services/callForegroundService.ts`: paralelkan `ensureConnected(6000)` + `createAnswer()` dengan `answerIceRef` (`OutgoingIceBuffer`) → `joinRoom` → `sendCallAnswer` → `answerIceRef.release()`, generation guard `fgsSessionGenRef`, otomatis *re-join* room saat WS reconnect, durasi anti-reset dari `mediaConnectedAt`, dan re-assert `MODE_IN_COMMUNICATION` 1x saat `mediaState === 'connected'`.
  - `src/services/callAudioManager.ts`: panggil `player.remove()` + `toneGeneration` guard untuk mencegah leak `AudioTrack`/ghost ringing, dan jalankan `stopOngoingCall()` di blok `finally` setelah `await setAudioModeAsync(...)` agar `FOR_COMMUNICATION` kembali `FORCE_NONE`.
  - `src/components/ActiveCallOverlay.tsx`: tombol Back Android tidak lagi memutus panggilan secara tidak sengaja.
- **Bukti (*terbukti* di Realme `RMX3506` profil `User 0` + log VPS read-only)**:
  - Otomatis: `npx tsc --noEmit` (0 error), `npm run test:unit` (**50/50 berkas uji lulus**, termasuk `call-lifecycle.test.js` & `notification-target.test.js`).
  - Live Device (`dumpsys` + `logcat`): IPC eksternal ditolak OS (`Requires permission not exported`), 0 PII di log native, 0 `FLAG_SHOW_WHEN_LOCKED`, 0 WakeLock leak, 0 zombie FGS, 0 AudioFocus leak, `FOR_COMMUNICATION = FORCE_NONE` pasca-panggilan, 2 panggilan cold-start dari notifikasi tersambung dalam ~1,6 detik (`verifyAudioConfig: PASS`, `underrun count: 0`, 0 `mode IN COMMUNICATION timeout`), serta tombol Back aman. Log VPS read-only mengonfirmasi 0 peringatan SDP > 3500 bytes.

## Redesign Profil, Pengaturan & Edit Profil Bergaya Telegram Modern (13 Des 2026, di `dev`, terbukti di HP)

- **Pola Desain Kanonik Baru (`mobile/DESIGN.md` bagian 9, `.agents/AGENTS.md`, `docs/context/MOBILE.md`, `PROMPT.md`)**:
  - `src/components/ui/ProfileHeroBackdrop.tsx` (baru): latar pendar radial halus berbasis `react-native-svg` (`RadialGradient` + `useId()`, 0 dependensi native baru, adaptif Light & Dark mode).
  - `src/components/icons/registry.ts`: tambah ikon vektor `qr`, `key`, `contrast`, serta ikon khusus media sosial `instagram`, `youtube`, `linkedin`, dan `tiktok`.
  - `src/utils/profileDraft.ts` (baru) + `scripts/test/profile-draft.test.js` (baru): helper murni untuk deteksi perubahan (*dirty check*), hitungan tautan sosial, ringkasan info tambahan & privasi, serta penyusun payload `PUT /api/users/profile` yang mempertahankan metadata tak dikenal.
- **Redesign `EditProfileModal.tsx`**: dari bottom-sheet form panjang menjadi editor layar penuh bertingkat bergaya Telegram (`Batal | Edit Profil | Simpan` di luar `KeyboardAvoidingView`):
  - Layar utama ringan: Foto Profil + badge kamera vektor, input inline *borderless* Nama Tampilan & Bio, `@username` (ketuk salin), serta pintu sub-halaman **Info & Tautan Sosial** dan **Privasi Interaksi**.
  - Mendukung `initialSection?: 'main' | 'extra' | 'privacy'` agar pintasan Privasi di Pengaturan & Profil Diri Sendiri langsung membuka sub-halaman privasi tanpa duplikasi logika API.
- **Redesign `UserProfileScreen.tsx`**: tambah `ProfileHeroBackdrop`, top bar transparan (`Edit` untuk diri sendiri / `QR` untuk kontak), 3 quick-action tiles pada profil diri sendiri (`Edit Profil`, `Bagikan`, `Privasi`), pil status `Akun Privat`, dan tautan sosial diubah menjadi chip pil ringkas (`socialChip`) berikon brand (`15dp` di squircle `24×24`).
- **Redesign `SettingsScreen.tsx`**: ganti kartu profil berkotak & seluruh emoji mentah menjadi hero profil lega (ketuk untuk buka *Profil Saya*), tombol `QR` & `Edit` di top bar, seluruh baris menu diseragamkan ke `GroupedSection`/`GroupedRow` berikon squircle vektor, hapus menu dobel, tambah pintasan langsung **Privasi Interaksi**, dan tetap mempertahankan baris **Saldo Star**.
- **Bukti (*terbukti*)**: `npx tsc --noEmit` (0 error), `npm run test:unit` (**49/49 berkas uji lulus**, termasuk `profile-draft.test.js` & `theme-palettes.test.js`), serta **terbukti** dipasang via ADB ke profil utama (`User 0`) Realme `RMX3506` (`app-arm64-v8a-release.apk`, tanpa bump versi) dan disetujui pengguna termasuk penyempurnaan ikon media sosial.

## Redesain UI/UX Mobile Bergaya Telegram & WhatsApp (13 Des 2026, di `dev`, siap build rilis `1.47.0`)

- **Design System Bersama (`src/components/ui/GroupedList.tsx`)**: `GroupedSection`, `GroupedRow`, `QuickActionBar`, `QuickActionTile` bertema dinamis Dark & Light tanpa border berat dan dengan *hairline divider* ber-indent sejajar teks.
- **Layar Baru (`src/screens/GroupSettingsScreen.tsx`, didaftarkan di `AppNavigator.tsx` & `navigation/types.ts`)**: layar khusus *Pengaturan & Izin Grup* memuat seksi **AKSES & MONETISASI** (`Grup Publik` + `@username`, `Perlu Persetujuan Admin` + keterangan escrow otomatis, `Grup Berbayar`, `Tautan Undangan`) dan seksi **ADMIN GRUP**.
- **Redesain `GroupInfoScreen.tsx`**: top bar transparan (Back & ikon Edit), hero header + ambient halo avatar 88px + metadata 1 baris + badge Star, 4 quick-action tiles, kartu **PENGELOLAAN GRUP** (baris navigasi ringkas + badge angka `Permohonan Bergabung`), tab **`Anggota | Media | Forum`** (+ pencarian anggota bila > 5), bottom sheet *flush bottom* untuk Grup Berbayar, Tautan Undangan, & Manajemen Anggota, serta auto-refresh `useFocusEffect`.
- **Redesain `UserProfileScreen.tsx`**: top bar bersih, hero avatar 96px + verified badge, 4 quick-action tiles (`Pesan` `#30AFFF`, `Telepon`, `Teman`, `Bagikan`), kartu info `@username` (ketuk untuk salin) + Bio/lokasi/website/tautan sosial, kartu `Enkripsi End-to-End` (perisai hijau + Safety Number), dan aksi destruktif lembut (`Blokir` / `Laporkan`).
- **Penyeragaman Komponen**: `GroupPreviewModal.tsx` (*flush bottom sheet* dengan drag handle, ringkasan 2 baris *Biaya Bergabung vs Saldo Star*, banner escrow, tombol CTA 52dp), `PaidGroupSection.tsx`, `InviteLinkSection.tsx`, `SettingsScreen.tsx`, dan `StarsScreen.tsx`.
- **Bukti**: `npx tsc --noEmit` (0 error), `npm run test:unit` (**48/48 berkas uji lulus** termasuk `theme-palettes.test.js` & `stars-api.test.js`), serta **terbukti** dipasang & disetujui pengguna di HP `Realme RMX3506` (`User 0`).

## Grup Berbayar Terbuka (Publik & Privat), Permission Grup, dan Star Escrow (12–13 Des 2026, di `dev`, butuh build baru)

- **API & Tipe (`src/api/{types,groups,invites,stars}.ts`)**: dukungan penuh `GET|PATCH /api/groups/{id}/permissions`, `POST /api/groups/{id}/purchase`, `POST|DELETE /api/groups/{id}/join-request`, 4 mode tautan undangan (`direct`, `approval`, `paid`, `paid_approval`), `held_stars` + daftar `escrows` di `StarWallet`, `disputed_stars` di `StarsReceived`, serta field kelayakan kreator (`can_enable`, `is_kyc`, `public_paid_enabled`).
- **Pengaturan Grup (`EditGroupInfoModal.tsx`, `PaidGroupSection.tsx`, `GroupInfoScreen.tsx`)**: pemisahan kontrol **Visibilitas** (Publik/Privat), saklar **Perlu Persetujuan Admin** (`require_approval`) untuk grup Publik maupun Privat, serta aktivasi **Grup Berbayar** untuk semua kreator yang lolos syarat (termasuk grup Publik saat `public_paid_groups_enabled=true`, indikator batas harga non-KYC vs KYC).
- **Alur Gabung & Escrow (`GroupPreviewModal.tsx`, `InviteScreen.tsx`, `NewChatScreen.tsx`, `JoinRequestsModal.tsx`)**: badge harga Star di hasil pencarian publik; pratinjau grup publik & undangan privat mendukung 4 skenario (langsung gratis, ajukan gratis, bayar & langsung masuk, bayar & tahan escrow dengan tombol batal + pengembalian Star); panel admin `JoinRequestsModal` menampilkan badge escrow Star tertahan & batas kedaluwarsa.
- **Dompet & Hapus Akun (`StarsScreen.tsx`, `DeleteAccountModal.tsx`)**: kartu **Star Tertahan (Escrow)** beserta daftar pengajuan aktif & batas waktu, label riwayat `escrow_hold`/`escrow_refund`, tampilan `disputed_stars`, dan peringatan saldo + escrow tertahan di modal Hapus Akun.
- **Bukti (*tes saja*)**: `npx tsc --noEmit` (0 error) & `npm run test:unit` (**48/48 berkas uji lulus**, termasuk perluasan `scripts/test/stars-api.test.js`). Uji nyata di HP akan dilakukan via APK lokal (`-PskipSmartBump`) setelah backend dideploy.

## Perbaikan gambar chat "Gagal Mengunduh Gambar" sesaat setelah diunggah (12 Des 2026, di `dev`, butuh build baru)

- **Gejala:** pengirim di chat (Grup, Forum, DM) melihat kartu `"Gagal Mengunduh Gambar — Ketuk untuk mencoba lagi"` segera setelah mengunggah gambar, padahal unggahan ke R2 sukses dan gambar tampil normal setelah keluar lalu masuk ulang ke chat.
- **Akar masalah:** (1) `ChatScreen.tsx` mengirim `base64: true` + `quality: 0.8` ke `ImagePicker` dan mengunggah `media.base64`; di Android (`CompressionImageExporter`), `asset.uri` di disk mempertahankan format asli + EXIF sedangkan `asset.base64` dikompresi ulang ke JPEG tanpa EXIF sehingga `file_size` hasil unggah ≠ ukuran salinan lokal `saveLocalFileToCache`, memicu `MediaDownloadError('incomplete')` di `mediaCache.downloadToCache`. (2) `optimisticMsg.media_url` masih memakai URI lokal `media.uri` meski `uploadedMediaUrl` sudah tersedia, sehingga `isLocalMediaUri` memblokir fallback/retry dari R2 sampai `reconcileHistory` berjalan saat masuk ulang chat. (3) `saveLocalFileToCache` sebelumnya tidak di-`await` sebelum render bubble optimistik.
- **Perbaikan:**
  - `src/screens/ChatScreen.tsx`: hapus `base64: true` pada kamera/galeri (kompresi `quality: 0.8` dan kompresi video `videoPrep.ts` tetap dipertahankan), unggah langsung dari `media.uri`, `await mediaCache.saveLocalFileToCache(...)` sebelum memasukkan pesan optimistik (dan di `handleSendAudio` sebelum beralih ke URL server), serta isi `optimisticMsg.media_url` dengan `uploadedMediaUrl || media.uri`.
  - `src/api/media.ts`: jalankan fallback `fetch(uri).blob()` sebelum meminta `/api/media/signed-upload-url` agar `file_size` selalu akurat di semua jalur baca dan tidak membuat tiket unggah yatim bila berkas gagal dibaca.
  - `scripts/test/media-cache-resilience.test.js`: tambah 2 kasus uji (pengirim memakai salinan lokal untuk URL remote dengan 0 unduhan ulang; pemulihan unduh dari server saat salinan lokal tidak cocok).
- **Bukti:** `npx tsc --noEmit` 0 error; `npm run test:unit` 48/48 berkas uji lulus (`media-cache-resilience.test.js` 19/19 kasus lulus).
- **Uji di HP (12 Des 2026, *terbukti*):** APK lokal 1.46.0 (build 78, `-PskipSmartBump`) dipasang via ADB pada Realme RMX3506 (User 0 & User 10); pengguna mengonfirmasi pengiriman/tampilan gambar di chat berhasil tanpa galat "Gagal Mengunduh Gambar". **Rilis 1.46.1 (build 79):** dibangun lewat `build-release.sh full` dan AAB diunggah ke Play Console 12 Des 2026 (menunggu review); `LATEST_MOBILE_BUILD=79`/`LATEST_MOBILE_VERSION=1.46.1`, `MIN_MOBILE_BUILD` tetap `78`.

## Daftar menjadi Creator dan Saldo Star dimuat ulang saat aplikasi aktif (15 Nov 2026, di `dev`, butuh build 78+)

- `StarsScreen`: kartu "Jadi Creator" (tampil bila `GET /api/me/stars/creator-application` tidak 404 dan pengguna belum Creator): tombol "Daftar menjadi Creator" membuka isian cerita grup (10-500 karakter, penghitung), lalu status "sedang ditinjau"; bila ditolak tampil catatan admin dan tanggal boleh mengajukan lagi. Galat 409/429 memuat ulang status. Layar memuat ulang saldo, Star diterima, dan status Creator setiap `AppState` kembali `active` (temuan `STARS_PLAY_BILLING.md` 12d).
- `api/stars.ts`: `getCreatorApplication`, `submitCreatorApplication`, `validateCreatorMessage`, `creatorApplyErrorMessage`.
- **Bukti:** `npx tsc --noEmit` lolos; `npm run test:unit` 48/48 (`stars-api.test.js` diperluas).
- **Uji di HP 15 Nov 2026 (*terbukti*; AI lewat adb, Realme RMX3506 profil 0, akun @mhdarifsetiawan; APK lokal hasil build pengguna 12.46, masih bertanda 1.45.0/77, tanda tangan sama dengan yang terpasang; backend produksi `295068ba`, keempat sakelar Star menyala):** akun Creator tidak melihat kartu "Jadi Creator"; setelah hak dicabut admin, kartu muncul; isian "tes" ditolak di aplikasi ("Tulis minimal 10 karakter", tanpa permintaan ke server); isian valid → `POST /api/me/stars/creator-application 201` dan status "sedang ditinjau (diajukan 15 Nov 2026, 13.10)"; admin menyetujui di `/admin/stars` (`POST …/decide 200`); Home lalu buka lagi → status dimuat ulang otomatis dan kartu hilang. Saldo Star dimuat ulang saat aplikasi aktif kembali (dua kali, terlihat di log). Modal Hapus Akun menampilkan "Saldo Star Anda: 150 Star … akan hangus" dengan centang, tombol hapus terkunci (hanya dibuka lalu Batal). **Belum dilihat AI:** pesan Telegram pendaftar (log tanpa galat `[Notify]`), kartu Pembelian Star di peramban.
- **Temuan uji, diperbaiki 15 Nov 2026 (*tes saja*, butuh build berikutnya):** (1) galat "Tulis minimal 10 karakter" tetap tampil setelah isian diperbaiki; kini hilang begitu pengguna mengetik. (2) `GET /api/me/stars/packages` dipanggil dua kali setiap layar dibuka (layar + `recoverStarPurchases`); kini pemulihan dipanggil setelah paket termuat dengan `{ packagesKnown: true }` tanpa memeriksa ulang (tes `star-billing.test.js`).
- **Data uji di produksi:** permohonan Creator @mhdarifsetiawan "tes UJI COBA dari adb, abaikan" (disetujui). Hak mitra akun itu sempat dicabut lalu pulih lewat persetujuan; akibatnya grup "Pasukan Gibran Bersatu" **tidak lagi berbayar** sampai diaktifkan ulang di Info Grup (mereset tautan undangan).

## Peringatan saldo Star di Hapus Akun, keputusan K9 (15 Nov 2026, di `dev`, butuh build baru)

- `DeleteAccountModal` memuat saldo Star setiap kali dibuka (`GET /api/me/stars`; 404 = fitur mati, tanpa bagian Star). Saldo > 0: kotak peringatan "Saldo Star Anda: N Star … akan hangus" dan centang "Saya mengerti …"; tombol hapus terkunci sampai dicentang. Bila fitur aktif, daftar yang dihapus menambah baris "Catatan transaksi Star tetap disimpan sampai 10 tahun". Galat jaringan saat memuat saldo tidak menahan penghapusan.
- **Bukti:** *tes saja* (`npx tsc --noEmit` lolos, `npm run test:unit` 48/48; tidak ada tes unit khusus modal). **Belum** dilihat di HP (butuh build baru dan sakelar `STARS_ENABLED` menyala sementara).

## Tambah Star lewat Google Play, V2 Tahap 2b (14 Nov 2026; build 1.45.0/77 di Internal testing; *terbukti* di HP 15 Nov 2026; tersembunyi selama `STARS_PLAY_BILLING` mati)

- **Uji nyata 14-15 Nov 2026 (*terbukti*):** APK 1.45.0 (77) via adb, profil utama Realme, akun Play penguji lisensi. Lolos: harga Play, beli + konsumsi, batal, kartu ditolak, tertunda lalu masuk otomatis, voided dibalik server (−500), dan dari HP kedua beli Star di halaman undangan berbayar lalu bayar dan masuk grup. Rincian: `docs/plans/backlog/STARS_PLAY_BILLING.md` 12d. Sakelar dimatikan lagi setelah uji.
- **Temuan (belum diperbaiki):** `StarsScreen` tidak memuat ulang saat aplikasi kembali dari latar belakang (hanya saat layar dibuka); saldo setelah voided baru terlihat setelah layar dibuka ulang.
- **Belum teruji di HP:** aplikasi dimatikan setelah bayar (pemulihan), akun Wuzz lain di perangkat yang sama, kartu utang Star.

- **Pustaka:** `expo-iap` 6.4.4 (`npx expo install`), plugin `app.json` dengan toko dipin ke Play; baris `openiapStore=play` ditambahkan ke `android/gradle.properties` lokal (folder di-gitignore, tidak di-prebuild ulang).
- **Alur:** `src/services/starBilling.ts`: paket + `account_id` dari server → `requestPurchase` dengan `obfuscatedAccountId` → hasil lewat listener → `POST /api/me/stars/purchases` → `finishTransaction(isConsumable)` hanya setelah server menjawab credited. Tertunda/202/akun lain/galat jaringan tidak diselesaikan. Pemulihan saat sesi terbentuk (tertunda 5 detik, modul dimuat malas) dan saat layar Saldo Star dibuka.
- **UI:** bagian "Tambah Star" di Saldo Star (paket + harga Play), kartu utang Star, label riwayat baru; layar undangan berbayar menampilkan "Tambah Star" saat saldo kurang (hanya bila penjualan aktif), menangani 402 `stars_debt`, dan menyegarkan saldo saat kembali dari Saldo Star.
- **Berkas:** `package.json`, `package-lock.json`, `app.json`, `src/services/starBilling.ts` (baru), `src/api/stars.ts`, `src/screens/StarsScreen.tsx`, `src/screens/InviteScreen.tsx`, `src/navigation/AppNavigator.tsx`, `App.tsx`, `scripts/test/star-billing.test.js` (baru), `scripts/test/stars-api.test.js`.
- **Bukti:** *tes saja* (`npx tsc --noEmit` lolos; `npm run test:unit` 48/48, termasuk `star-billing.test.js`: selesai hanya setelah kredit, tidak selesai saat akun lain/tertunda/jaringan, token sama tidak dikirim dua kali, pemulihan, 404 = mati).
- **Build dan instal (14 Nov 2026 18.43, APK lokal):** *terbukti* Gradle menerima `expo-iap` dengan `android/` lokal; APK memuat `BillingClient`, modul OpenIAP, dan izin `com.android.vending.BILLING`; aplikasi terbuka normal di HP uji tanpa crash dengan sakelar mati (Tambah Star tidak tampil).
- **Belum:** produk di Play Console, uji pembelian dengan penguji lisensi di track Internal testing, refund dari Order management (voided terbaca di server). **Gerbang Play:** build ini memuat library billing; perbarui Data Safety/deklarasi sebelum masuk track mana pun (`OPERATIONS.md`).

## Garis gestur menimpa tab bar dan kolom ketik (14 Nov 2026, di `dev`, butuh build baru)

- Dilaporkan pengguna ("bottom menu aneh"); dilihat di HP uji (Realme RMX3506, profil utama, navigasi gestur `navigation_mode=2`): HP melaporkan inset navigasi bawah hanya 2 px (±1 dp), jadi tab bar kapsul hanya berjarak minimum 8 dp dan garis gestur Android (±7 dp dari tepi) menimpa tepi bawah kapsul. Hal sama di kolom ketik `ChatInputBar`. Profil dengan navigasi 3 tombol (inset ±48 dp) tidak terdampak. Bukan regresi kode (jarak minimum 8 dp sudah ada sejak redesain kapsul).
- Perbaikan: jarak bawah minimum 16 dp di `src/navigation/MainTabNavigator.tsx` dan `src/components/ChatInputBar.tsx` (saat keyboard/emoji tertutup). HP yang melaporkan inset benar tidak berubah.
- Bukti: `npx tsc --noEmit` lolos; *terbukti* di HP 14 Nov 2026 17.08 (APK lokal build 17.07, profil utama navigasi gestur, tema gelap): tab bar dan kolom ketik kini berjarak jelas dari garis gestur. **Belum:** tema terang dan HP lain.

## Klien Star & grup privat berbayar, V2 Tahap 2a (14 Nov 2026, di `dev`, butuh build baru; semua tersembunyi selama sakelar server mati)

- **Saldo & Riwayat Star:** baris "Saldo Star" di Pengaturan (bagian "Star") hanya tampil bila `GET /api/me/stars` menjawab 200; dicek setiap kali tab Pengaturan fokus, 404 menyembunyikan baris, galat jaringan tidak mengubah keadaan terakhir. Layar `StarsScreen` (route `Stars`): saldo, ringkasan "Star diterima" per grup (mitra kreator saja; tersedia/diproses), Riwayat Star 50 entri dengan label netral, tarik-untuk-segarkan. Tidak ada tombol beli Star.
- **Undangan berbayar:** `InviteScreen` untuk pratinjau `mode: "paid"` menampilkan harga, Saldo Star, dan "Bayar N Star & Masuk" (konfirmasi dulu). Kirim `expected_price` + header `Idempotency-Key`; kunci disimpan per niat bayar dan dipakai ulang bila jawaban tidak pasti (timeout, 5xx, 429), dibuang setelah jawaban pasti. 402 `insufficient_stars` dan 409 `price_changed` memuat ulang pratinjau dengan pesan; 404 memuat ulang (tautan dicabut atau grup tak lagi berbayar). Saldo kurang: tombol nonaktif. `POST …/join` yang dijawab 402 `payment_required` memuat ulang pratinjau. Pengajuan approval yang masih menunggu tetap bisa dibatalkan dari layar berbayar.
- **Kreator:** kartu "Grup Berbayar" (`PaidGroupSection`) di Info Grup untuk role `creator` grup utama privat; tidak dirender bila `GET /api/groups/{id}/paid` 404 atau pemanggil bukan mitra kreator dan grup belum pernah berbayar. Sakelar aktif/nonaktif (konfirmasi, menjelaskan tautan direset), input harga dengan rentang dari server, tombol Simpan harga saat aktif. Mengubah status memuat ulang kartu Tautan Undangan (`refreshKey`); kartu dan pesan bagikan tautan menyesuaikan mode `paid`.
- **Berkas:** `src/api/stars.ts` (baru), `src/screens/StarsScreen.tsx` (baru), `src/components/PaidGroupSection.tsx` (baru), `src/api/invites.ts`, `src/screens/InviteScreen.tsx`, `src/components/InviteLinkSection.tsx`, `src/screens/GroupInfoScreen.tsx`, `src/screens/SettingsScreen.tsx`, `src/screens/index.ts`, `src/navigation/{types,AppNavigator}.tsx`, `scripts/test/stars-api.test.js` (baru), `scripts/test/_harness.js` (tiruan `randomUUID`).
- **Bukti:** *tes saja* (`npx tsc --noEmit` lolos; `npm run test:unit` 47/47, termasuk `stars-api.test.js`: jalur, header `Idempotency-Key`, normalisasi jawaban, penyembunyian 404, format angka).
- **Uji di HP nyata (14 Nov 2026 16.07-16.38, AI lewat adb, Realme RMX3506, APK lokal 1.44.0/76 berisi kode ini; backend produksi dengan `STARS_ENABLED`, `PAID_GROUPS_ENABLED`, `STARS_TEST_GRANTS` dinyalakan sementara lalu dimatikan lagi oleh pengguna):** *terbukti*: kreator (@semantic, tema gelap) melihat kartu Grup Berbayar, mengaktifkan dengan harga 10 (tautan direset ke mode paid); baris "Saldo Star · 0 Star" dan layar Saldo Star kosong; pembayar (@mastwofficial, tema terang) melihat 10 Star, saldo 0, tombol nonaktif (jeda penolakan approval tidak menghalangi mode paid); setelah kredit uji 100 dari `/admin/stars` layar tersegarkan saat aplikasi aktif lagi; konfirmasi lalu bayar → anggota, "Buka Grup" membuka chat (2 anggota, pesan sistem bergabung); riwayat −10 dan +100, saldo 90; buka tautan lagi = sudah anggota tanpa potongan; kreator melihat "Star diterima" 1 akses, 10 diproses, saldo kreator tetap 0; ubah harga ke 95 (tautan tidak berganti); anggota dikeluarkan lalu membuka tautan: 95 Star, saldo 90, tombol nonaktif; refund manual admin: saldo 100, entri "Star dikembalikan +10", "Star diterima" kreator kosong lagi, tombol bayar aktif; nonaktifkan berbayar: tautan berganti ke mode persetujuan, tautan berbayar lama "tidak berlaku", tautan baru tampil layar persetujuan (ditolak, jeda); sakelar dimatikan: baris Saldo Star hilang dari Pengaturan.
- **Temuan saat uji, DIPERBAIKI di kode 14 Nov 2026 (*tes saja*, butuh build):** (1) setelah bayar, layar undangan masih "1 anggota": kini pratinjau dimuat ulang diam-diam setelah pembayaran; (2) tinjauan kode: `load()` di jalur galat 402/409/404 (dan muat ulang AppState di tengah pembayaran) membatalkan controller aksi sehingga `finally` tidak membuka kunci tombol (tombol bisa terkunci dengan spinner); kini `isActing` selalu direset di `finally`.
- **Belum teruji di HP:** langkah A (sakelar mati sejak awal; sebagian tercakup oleh pengecekan setelah sakelar dimatikan), kartu Grup Berbayar hilang setelah sakelar dimatikan (hanya baris Pengaturan yang dicek), `price_changed` 409 (sulit dipicu manual karena pratinjau disegarkan saat aplikasi aktif), bayar saat koneksi putus, tema terang kartu kreator, dua perbaikan di atas.
- **Teramati:** setelah mengeluarkan anggota lalu berpindah profil Android, dialog "Sukses ... dikeluarkan dari grup" tampil di atas daftar obrolan, bukan di Info Grup. **Diselidiki dari kode 21 Nov 2026 (belum diuji ulang di HP): dugaan kuat bukan bug, tidak diubah.** `showAlert` (`src/services/dialog.ts`) menyimpan dialog di status modul global dan `AppDialogHost` dipasang sekali di root `App.tsx`, jadi dialog tidak terikat ke layar mana pun. Status navigasi tidak dipersistenkan (tidak ada `initialState`), sehingga bila tampilan root dipasang ulang saat profil Android berganti sementara proses JS tetap hidup, navigasi kembali ke beranda sedangkan dialog yang belum ditutup tetap tampil. Dampaknya hanya kosmetik (pesan sukses terlihat di beranda). Mengosongkan antrean dialog saat root dipasang ulang ditolak karena bisa membuang pesan galat yang penting.

## Perbaikan pola kode tautan pendek (14 Nov 2026, di `dev`, butuh build baru)

- `SHORT_CODE_PATTERN` di `src/api/links.ts` dulu menolak huruf `i` padahal server membuat kode dengan `i`; tautan pendek ber-`i` dianggap ID dan gagal dibuka. Pola kini `^[2-9a-km-np-zA-HJ-NP-Z]{8}$`. Bukti: *tes saja* (`npx tsc --noEmit` lolos; tes regresi alfabet di backend). **Belum:** build APK, uji membuka kode ber-`i` di HP. Rincian: `docs/progress/BACKEND.md` entri 14 Nov.

## Klien tautan undangan grup privat, V2 Tahap 1 (14 Nov 2026, di `dev`, butuh build baru)

- **Pengguna yang diundang:** tautan `https://chat.wuzzhub.id/join/<token>` atau `wuzzchat://join/<token>` membuka `InviteScreen` (route `Invite`): avatar, nama, jumlah anggota, lalu "Ajukan Bergabung". Status dari server: menunggu (dengan "Periksa Status" dan "Batalkan Permohonan"), ditolak (sisa jeda 24 jam), anggota ("Buka Grup" → chat). Status disegarkan saat aplikasi kembali aktif. Tautan dicabut/rusak: "Tautan undangan tidak berlaku". Setiap permintaan memakai AbortController; tombol dikunci selama permintaan; POST join idempoten sehingga aman diulang setelah timeout.
- **Admin/creator grup privat:** kartu "Tautan Undangan" di Info Grup (`InviteLinkSection`): Buat, Bagikan, Salin, Reset (konfirmasi), Matikan (konfirmasi), dan baris "Permohonan bergabung" dengan lencana jumlah menunggu yang membuka `JoinRequestsModal` (kini juga untuk `grp_`). Tombol "Bagikan" grup privat di baris aksi kini membagikan tautan undangan, bukan tautan `/g/`. Persetujuan memuat ulang daftar anggota tanpa menutup lembar permohonan. Permohonan yang sudah diproses admin lain (`request_processed`/`request_not_found`) dibuang dari daftar dengan pesan jelas.
- **Native:** intent filter App Links `pathPrefix: "/join"` di `app.json` dan di `android/app/src/main/AndroidManifest.xml` lokal (folder `android/` di-gitignore; lihat jebakan di `docs/context/MOBILE.md` F3).
- **Berkas:** `src/api/invites.ts`, `src/screens/InviteScreen.tsx`, `src/components/InviteLinkSection.tsx`, `src/components/JoinRequestsModal.tsx`, `src/screens/GroupInfoScreen.tsx`, `src/navigation/{types,AppNavigator}.tsx`, `App.tsx`, `app.json`.
- **Bukti:** *tes saja* (`npx tsc --noEmit` lolos). Belum ada tes unit mobile untuk alur ini.
- **Uji di HP nyata (14 Nov 2026, AI lewat adb, Realme RMX3506, dua profil Android = dua akun; backend produksi):** *terbukti*: kartu Tautan Undangan (tema gelap), Salin; tautan https `/join/...` membuka aplikasi (App Links terverifikasi); pratinjau, Ajukan, status menunggu; Batalkan lalu ajukan ulang; lencana jumlah permohonan, Setujui, daftar anggota bertambah tanpa menutup lembar; pemohon melihat grup di daftar obrolan dengan pesan sistem "bergabung lewat tautan undangan"; buka tautan saat sudah anggota lalu "Buka Grup"; anggota yang dikeluarkan bisa mengajukan lagi; Reset (tautan lama "tidak berlaku"); Tolak; Matikan tautan; cold start dari tautan setelah force-stop. Push permohonan ke admin *terbukti* sampai ke HP lain yang memakai APK Play (dilaporkan pengguna), dan di HP uji 3 notifikasi permohonan masuk ke profil admin tetapi baru tampil saat profil itu kembali aktif (02:15-02:16, untuk pengajuan 02:04-02:14): FCM ke profil Android yang sedang di latar belakang tertunda, bukan bug aplikasi. Judul tampil "Permohonan Bergabung Grup", isi "Pesan baru diterima" (bug di bawah).
- **Bug ditemukan saat uji (sudah ada sebelumnya), DIPERBAIKI di kode 14 Nov 2026:** notifikasi push sistem lewat FCM (permohonan grup dan forum, status permohonan) tampil "Pesan baru diterima" karena `push/fcm.go` hanya mengirim data tanpa teks (sengaja tanpa kunci `body`) dan `decryptNotificationPayload` jatuh ke teks bawaan. Terkonfirmasi pengguna 14 Nov 2026. Perbaikan: backend mengirim `notif_text` untuk push tanpa `encrypted_content`, mobile membacanya (`src/services/notificationBackgroundTask.ts`). Bukti: *tes saja* (`TestBuildFCMData_NotifTextOnlyForSystemPush`, `tsc`, `test:unit`). **Belum:** deploy backend, build APK, lihat teks benar di HP.
- **Teramati sekali, tidak bisa diulang:** tepat setelah berpindah profil Android, membuka tautan `/join/...` menampilkan daftar obrolan, bukan layar undangan; tiga percobaan ulang (cold start, dari layar utama, setelah tombol kembali) berhasil. Kemungkinan perilaku lama deep link (juga `/g/`, `/u/`) saat aktivitas dibuat ulang dalam proses yang masih hidup.
- **Layar pemohon setelah ditolak *terbukti* (14 Nov 2026 02:31, APK build 02:28):** tautan baru tetap menampilkan "Permohonan Anda sebelumnya ditolak admin. Anda bisa mengajukan lagi sekitar 24 jam lagi." tanpa tombol Ajukan (jeda dihitung dari penolakan, bukan per tautan).
- **Belum teruji di HP:** teks notifikasi `notif_text` (butuh akun yang bisa mengajukan; Ma Stw dalam jeda sampai ±02:16 15 Nov 2026), tema terang sisi admin, APK lama membuka `/join/...` di browser.
- **Daftar uji awal (sebelum uji 14 Nov):** (1) admin membuat, membagikan, menyalin, mereset, mematikan tautan; (2) tautan https `/join/...` membuka aplikasi (App Links terverifikasi untuk prefiks baru) dan `wuzzchat://join/...`; (3) akun lain mengajukan, admin menerima notifikasi dan menyetujui, grup muncul di daftar obrolan pemohon; (4) tolak lalu pratinjau menampilkan jeda; (5) batal; (6) token lama setelah reset; (7) tema gelap; (8) APK lama membuka `/join/...` di browser (gate web).
- **Keterbatasan diketahui:** notifikasi push permohonan (juga forum) hanya membawa `url`, bukan `room_id`, sehingga ketukannya hanya membuka aplikasi, tidak langsung ke grup/Info Grup. Halaman web `/join/<token>` belum ada (web dijeda; APK lama/pengguna tanpa aplikasi melihat gate unduh).

## Ringkasan 19-28 Oktober 2026 (disusun 28 Okt saat merapikan dokumen)

- **Rilis:** 1.40.0/71 (monetisasi forum), 1.41.0/72 (Perpanjang forum), 1.42.0/74 dan **1.43.0/75** (Wuzz Grid, pengingat, pemulihan jadwal alarm). **1.43.0/75 disetujui di Produksi Google Play 28 Okt 2026.** Build ditangani pengguna; arsip di `~/wuzz-releases/`.
- **Wuzz Grid (mobile):** kartu di atas Feed, `GameScreen`, papan skor Teman/Grup/Publik, pengingat harian lokal (alarm dijadwalkan 3 hari ke depan dan memeriksa jumlah alarm nyata untuk memulihkan diri). Kode: `src/{api/gameApi.ts, hooks/useGameToday.ts, screens/GameScreen.tsx, components/game/*, services/{gameStorage,gameReminder}.ts, utils/{gameBoard,gameReminder}.ts}`. Spesifikasi: `docs/domains/GAME_WUZZ_GRID.md`.
- **Forum:** batas Free/Pro di modal Buat Topik, label kuota di Forum Saya, tombol Perpanjang (server menolak non-Pro).
- Belum teruji di HP: notifikasi pengingat nyata, opsi sembunyikan dari akun lain, tema gelap kartu pengingat/papan skor. Daftar lengkap: `docs/plans/backlog/README.md`.


## Forum Completion Loop — Paket B (18 Oktober 2026)

- `GET /api/forums/mine` menambah `parent_role`, `memory_enabled`, `memory_state`, serta `memory_id`/`draft_id` opsional. Status diturunkan dari forum, job, draf, dan Memori; tidak ada migrasi/kolom baru. Satu query join dengan pasangan forum + grup + tenant, membership topik dan induk tetap wajib, batas 300 forum tetap berlaku.
- Lifecycle: aktif → `active`; non-whitelist → `ended`; job QUEUED/PROCESSING → `processing`; DRAFT → `under_review` bagi anggota atau `review_required` + ID draf bagi admin/creator **grup induk**; memori terbit → `published`; penolakan → `rejected` hanya bagi admin/creator; kegagalan → `failed`. Role topik tidak memberikan izin review. Data worker dan ID draf internal tidak diserialisasi.
- Mobile memakai satu snapshot Forum Saya dalam sesi untuk daftar, badge tombol Forum, dan pintasan Perlu Ditinjau. Hitungan hanya mencakup draf yang dapat ditinjau pada forum yang diikuti dalam respons terbatas tersebut, bukan seluruh antrean grup. Tidak ada angka/ID draf pending bagi anggota biasa.
- Pintasan review memakai validasi target Paket A; pintasan memori terbit memakai `memory_id` sehingga tidak bergantung pada halaman pertama arsip. Refresh terjadi saat fokus beranda, foreground, membuka sheet, selesai review/hapus, dan menutup arsip; tanpa polling tambahan. Respons yang dibatalkan/lebih lama serta snapshot sesi lain diabaikan; kegagalan refresh mengosongkan daftar/badge dengan opsi coba lagi agar pekerjaan lama tidak ditampilkan sebagai masih valid.
- Notifikasi/deduplikasi Paket A dan aturan pesan baru/forward/edit/hapus/reaksi tidak diubah. Paket C, pencarian arsip, Lihat Pesan Asli, dan pembukaan whitelist tidak dikerjakan.
- Batas verifikasi: belum diuji pada APK/perangkat nyata untuk Paket B, termasuk perpindahan role/grup lintas perangkat dan tema terang/gelap. Uji ketukan Memori nyata warm/background/cold start serta dedup Paket A tetap ditunda pengguna dan bukan blocker. Tidak membuat/mengubah data produksi, deploy, build APK/AAB, menaikkan versi/build, commit, merge, atau push.
- Penerapan memerlukan deploy backend dan APK baru oleh pengguna. Frontend hanya divalidasi build, tidak diubah.

- **Verifikasi otomatis Paket B:** backend `go test -v ./...` lulus; mobile `npx tsc --noEmit` lulus dan `npm run test:unit` 42/42 berkas lulus; frontend `npm run build` lulus. Tes baru mencakup matriks lifecycle/role/whitelist dan privasi JSON, join lintas tenant/grup, membership, perubahan setelah review, serta pembaruan badge dan pengabaian respons lama/dibatalkan. Endpoint diuji melalui HTTP recorder termasuk whitelist dan persetujuan menjadi `published` tanpa ID draf. Tes live provider tanpa kredensial tetap SKIP. Suite backend dan build frontend memakai izin di luar sandbox setelah pembatasan cache/proses pada percobaan awal. Tidak menguji PostgreSQL produksi atau APK baru.


### Verifikasi APK — Forum Completion Loop Paket A (18 Oktober 2026)

- HP ADB `2706294010BA1U6W` memakai APK **1.39.1 build 70**, dipasang pengguna. Sesi ini tidak menjalankan build APK, instalasi, deployment, commit, atau push.
- **Lulus:** Forum Saya menampilkan forum berakhir “Testing Memory AI”; ketuk baris membuka pesan lama. Info Grup “Tester WuzzChat” → Forum menampilkan forum yang sama dengan status Kedaluwarsa dan tombol **Buka Riwayat**; tombol berhasil membuka riwayat. Banner read-only tampil, input pesan dan perekaman suara `enabled=false` menurut UIAutomator.
- **Lulus:** Arsip Memori grup memuat memori terbit yang sudah ada; tab Perlu Ditinjau menampilkan “Tidak ada draf yang perlu ditinjau.” Tidak membuka atau mengubah keputusan review.
- **Lulus:** background/resume normal kembali ke aplikasi; cold start normal (`am force-stop` lalu `am start -W`, Android melaporkan `LaunchState: COLD`) mempertahankan sesi. Setelah cold start, Forum Saya → forum berakhir kembali memuat riwayat dan banner, input tetap `enabled=false`. Ini **bukan** pengujian cold start dari notifikasi.
- Tidak ada error ReactNativeJS/AndroidRuntime pada log error selama pemeriksaan. UIAutomator sempat gagal mendapat root sesudah transisi panel notifikasi; dump kembali normal setelah background/resume, tanpa error aplikasi pada log.
- **Ditunda atas keputusan pengguna; belum terverifikasi di perangkat dan bukan blocker Paket B:** ketukan `memory_draft_ready` warm/background/cold start, dedup ketukan, dan kasus akses dicabut/draf dihapus/ditinjau admin lain. Tidak ada notifikasi WuzzChat aktif atau draf pending pada akun ini, sehingga perlu notifikasi/draf uji untuk melengkapinya. Tidak memalsukan notifikasi atau membuat/mengakhiri/menghapus forum dan tidak mengirim/mengubah pesan. Pembukaan chat mengikuti perilaku receipt baca aplikasi yang sudah ada.
- Tidak mencoba kirim/forward sungguhan pada produksi; penolakan backend tetap dibuktikan suite otomatis Paket A. Tidak mengubah edit/hapus/reaksi. Konfirmasi pengakhiran tidak diuji ulang di HP karena tidak ada forum aktif dalam daftar akun dan tidak membuat forum baru.


### Forum Completion Loop — Paket A (18 Oktober 2026)

Catatan implementasi awal; status verifikasi/pemasangan terkini ada pada entri APK di atas.

- Daftar forum dalam grup/Info Grup memberi **Buka Riwayat** untuk anggota forum berakhir; Forum Saya tetap membuka forum lewat jalur yang sama. Non-anggota tidak diberi akses baru atau auto-join ke forum berakhir. Konfirmasi/sukses pengakhiran menjelaskan read-only dan riwayat tetap terbaca, dengan AI hanya disebut secara kondisional.
- Parser push menjadi union room/Memori. `memory_draft_ready` membawa grup/forum/draf ke GroupInfo → Arsip Memori → review ID yang tepat. Antrean menunggu `NavigationContainer.onReady`; cleanup sesi membuang target tertunda. Deduplikasi listener/cold-start dipertahankan.
- Grup harus `memory_enabled === true` dan viewer admin/creator. Draf diambil langsung berdasarkan ID (tidak bergantung halaman pertama), dicocokkan grup/forum, serta ditolak bila sudah diputuskan. HTTP 403/404/409 dijelaskan. Request grup/draf dibatalkan dan respons lama diabaikan saat tujuan ditutup/berubah.
- Validasi: `npx tsc --noEmit` lulus; **41/41** berkas unit mobile lulus, termasuk 5 kasus baru parser, antrean readiness/sesi, metadata pesan/panggilan, target campuran/status draf, dan deduplikasi listener/cold start. Build frontend lulus. Suite backend juga lulus; lihat log backend.
- Uji APK baru **belum dilakukan**: perangkat ADB terdeteksi, tetapi `assembleRelease` berhenti karena `WUZZ_KEYSTORE_PATH` belum tersedia di environment lokal. Tidak ada APK baru dipasang; warm/background/cold start di atas diuji dengan modul native tiruan, bukan push FCM nyata. Tidak membuat/mengakhiri/menyetujui/menghapus data produksi.
- Tidak deploy, commit, push, atau mengubah env produksi. Perubahan build 68 → 69 pada `mobile/app.json` muncul di luar edit sesi ini dan dipertahankan. Badge, `memory_state`, pencarian, dan Lihat Pesan Asli tidak dikerjakan. Edit/hapus/reaksi forum berakhir tetap mengikuti perilaku lama dan perlu keputusan lanjutan.


### Verifikasi produksi pencabutan perangkat & penghentian push (18 Oktober 2026)

- Uji dua HP pada v1.39.0 build 68 berhasil mengeluarkan perangkat lama dari menu Perangkat Tertaut. Setelah refresh/cold start, inventaris menyisakan perangkat aktif dan sesi HP pemanggil tetap berjalan.
- Uji push terkontrol memakai akun skrip `surotong` sebagai pengirim di grup publik bersama: pesan baseline diterima kedua HP. Setelah HP target dikeluarkan dan kedua aplikasi berada di background, pesan kedua hanya diterima HP aktif; HP target tidak menerima. Server memberi ACK untuk kedua pesan, lalu akun skrip keluar kembali dari grup.
- Cakupan yang belum dibuktikan langsung: request HTTP dan handshake WebSocket dari HP target setelah revoke, target yang sepenuhnya offline saat dikeluarkan, serta iOS. Audit akar penyebab inventaris awal tiga perangkat terhadap kuota dua juga tetap terbuka; data pengguna tidak dibersihkan otomatis.

### Perapian desain Perangkat Tertaut (18 Oktober 2026)

- Daftar dipadatkan, Perangkat Ini dipisahkan, ikon mengikuti platform, dan Keluarkan menjadi aksi teks samping dengan area sentuh 44 dp. Ringkasan jumlah aktual/Muat Ulang dan baris transfer kunci menggantikan tombol besar. Konfirmasi menjadi isi sheet tersendiri dengan tombol berdampingan.
- `colorErrorText` ditambahkan untuk teks destruktif yang terbaca pada tema terang/gelap; tes palet menguji kontras ≥ 4,5:1. Typecheck dan 40/40 berkas tes unit lulus; frontend/backend juga lulus.
- APK release berhasil dibangun dengan konfigurasi signing lokal, tanpa kenaikan versi untuk pemeriksaan (1.38.1 build 67), dan dipasang di HP Android 11. Tampilan terang/gelap, konfirmasi, Back dan Batal diperiksa; tema Terang awal dipulihkan. Tidak ada sesi perangkat yang dicabut.

### Verifikasi HP: Perangkat Tertaut (18 Oktober 2026)

- APK terpasang v1.38.1 build 67: daftar berhasil dimuat, Perangkat Ini ditandai tanpa tombol keluarkan, perangkat lain memiliki konfirmasi bernama target dengan tombol bahaya/Batal. Batal, Muat Ulang, pintasan transfer kunci pengirim (QR/countdown), Back dan buka ulang diperiksa. Log error ReactNativeJS/AndroidRuntime sejak awal pengujian kosong.
- Server mengembalikan 3 baris perangkat aktif meskipun UI menyebut kuota 2. Dua baris lain terakhir terlihat 9 dan 7 Oktober. Perlu audit inventaris/kuota; tidak menyimpulkan ketiganya online dan tidak mencabut sesi pengguna.
- Pengguna telah mengonfirmasi deployment backend dan pembaruan APK. Pengeluaran sungguhan/two-device revocation, kondisi offline, tema gelap, dan iOS belum diverifikasi pada HP.

### Perangkat Tertaut — tahap pertama (18 Oktober 2026)

- `LinkedDevicesModal`, API perangkat, dan controller ditambahkan: daftar aktif, identitas perangkat ini, konfirmasi keluarkan perangkat lain, retry/refresh, serta akses transfer kunci pengirim.
- Request terikat token pembuka dan dibatalkan saat modal ditutup; hasil sesi lama diabaikan. Operasi diserialkan tanpa sukses optimistis pada kegagalan jaringan.
- Typecheck dan 40/40 berkas tes unit mobile lulus; backend/build frontend lulus. Pemeriksaan race backend lulus pada pengulangan setelah timeout tes tenant pada percobaan pertama. Uji UI di HP, dua perangkat, tema gelap, dan iOS belum dilakukan. Belum dibangun APK baru atau deploy backend.

Dokumen ini mencatat seluruh riwayat pengerjaan, status kapabilitas, dan rencana pengembangan pada layer **Mobile App (React Native Expo)** di direktori `mobile/`.

---

## 📊 Status Ringkasan
- **Framework**: React Native + TypeScript (Expo SDK 52 Managed Workflow)
- **Status Build**: Standalone Release APK **SUCCESSFUL & TERUJI DI HP FISIK VIA USB** ✅
- **Kriptografi Client**: Native E2EE (NIST P-256 ECDH + AES-256-GCM) 100% Interoperabel dengan Web ✅
- **Panggilan Suara**: WebRTC 1-on-1 Voice Calling P2P + Audio Session Manager SELESAI ✅
- **Push Notification**: FCM v1 Silent Data-Only + Zero-Knowledge Client Background Decryption SELESAI ✅
- **Pola Keamanan**: Trusted Device Pattern di Android Keystore & Isolasi Kunci Multi-User SELESAI ✅

---

## 🏆 Riwayat Fitur & Milestone yang Telah Selesai

### 1. Fondasi Klien Mobile & Real-Time Chat (M-Mobile-1 s/d M-Mobile-3)
- [x] **M-Mobile-1: Auth Layer & Mobile Shell**: Login/Register, SecureStore, tema WhatsApp Aurora Dark Mode.
- [x] **M-Mobile-2: Chat Room & Realtime Messaging**: Fullscreen timeline, WebSocket connection state bar, sticky room header, centang status pengiriman 3-tahap (`🕒`, `✓`, `✓✓`, `✓✓` biru).
- [x] **M-Mobile-3: Contact Search & Start New Conversation**: Pencarian kontak debounced, FAB (+ Chat), inisiasi obrolan langsung (Direct Message).

### 2. Kriptografi E2EE, Media & Audio Messaging (M-Mobile-4 s/d M-Mobile-7)
- [x] **M-Mobile-4: E2EE Mobile Integration**: NIST P-256 ECDH + HKDF-SHA256 + AES-256-GCM, auto-dekripsi chat list snippet, interoperabilitas penuh dengan Web Crypto API.
- [x] **M-Mobile-5: Media Attachments & Sharing**: Kamera, galeri foto, staged image preview, modal fullscreen viewer, download file auto-ACK.
- [x] **M-Mobile-6: Quoted Reply & Swipe-to-Reply**: Gesture geser pesan untuk membalas (*swipe-to-reply*), banner kutipan di atas input bar, pill reaksi emoji cepat.
- [x] **M-Mobile-7: Voice Notes & Audio Messaging**: Perekaman suara WhatsApp-style (`expo-audio`), waveform scrubber dinamis 24-bar, playback speed toggle (1x / 1.5x / 2x), single active audio player.

### 3. Komunikasi Grup, Identitas & WebRTC Voice Calling (M-Mobile-8 s/d M-Mobile-8.12)
- [x] **M-Mobile-8: Group Chat, Sub-Groups & Mentions**: Dukungan room `grp_*` dan `sub_*`, bypass fail-closed pada pesan grup (server-relayed TLS), deterministic sender nickname color, penanganan mention `@username`.
- [x] **M-Mobile-8.5: Contact Profile & Verified Identity**: Safety Number 30-digit deterministic fingerprint, `ContactInfoModal`, centang biru `VerifiedBadge`, pure JS `QRCodeView`.
- [x] **M-Mobile-8.10: QR Code E2EE Device Transfer**: In-app live camera scanner (`CameraView`), atomic single-use consume di database server, pemindahan kunci antar-perangkat secara aman.
- [x] **M-Mobile-8.11 & 8.12: WebRTC 1-on-1 Voice Calling**: Signaling via WebSocket (`call_offer`, `call_answer`, `ice_candidate`), STUN/TURN, normalisasi SDP DTLS RFC compliance (`setup:actpass`), `IncomingCallModal` & `ActiveCallOverlay`, manajemen rute audio Loudspeaker vs Earpiece, vibration feedback.
- [x] **BUG FIX (30-Sep-2026): WebRTC "Halo-Halo Tanpa Suara" — 3 Root Cause Kritis Diperbaiki**:
  - **Fix A** (`notificationBackgroundTask.ts`): SDP offer kini selalu diteruskan ke notif lokal `call_incoming`. Sebelumnya `sdp` hilang → `createAnswer("")` → fallback SDP dummy → P2P audio gagal.
  - **Fix B** (`CallContext.tsx`): `joinRoom()` dipanggil **sebelum** `createAnswer()` agar ICE candidates dari caller tidak hilang selama WS reconnect di background.
  - **Fix C** (`CallContext.tsx` + `callAudioManager.ts`): `WebRTCAudioSession` kini menerima `onRemoteStream` callback → `activateRemoteAudioStream()` → remote audio track terhubung ke native audio output.

### 4. Zero-Knowledge Background Decryption & FCM v1 Push (Terbaru)
- [x] **Silent Data-Only Push**: Payload FCM v1 dikirim tanpa blok OS notification, memuat ciphertext dan public key pengirim dengan prioritas `HIGH`.
- [x] **Background Task Decryptor (`notificationBackgroundTask.ts`)**: Task `WUZZ_BACKGROUND_NOTIFICATION_DECRYPT` via `expo-task-manager` mengambil private key dari Keystore, menghitung secret ECDH di background HP saat layar mati/terkunci, mendekripsi pesan, dan memposting notifikasi lokal ke status bar Android.
- [x] **Penyimpanan Identitas Lokal**: Menyimpan `wuzz_current_user_id` di SecureStore agar task background non-React menemukan keypair yang tepat.

### 5. Trusted Device Pattern & Sinkronisasi Multi-Device (Terbaru)
- [x] **Trusted Device pada Normal Logout**: Kunci E2EE lokal tidak dihapus saat logout biasa. Login ulang di perangkat yang sama langsung masuk tanpa modal scan QR atau reset kunci berulang kali.
- [x] **Isolasi Multi-User**: Penyimpanan kunci privat & publik berawalan `wuzz_e2ee_priv_${userId}` dan `wuzz_e2ee_pub_${userId}` untuk mencegah konflik jika beberapa user bergantian login di HP yang sama.
- [x] **Deteksi User-Agent & Handshake Header**: Mengirim header `User-Agent: WuzzChat-Mobile/1.0 (Android; Mobile; React-Native)` dan parameter WebSocket `platform=android` sehingga perangkat terdeteksi dengan icon `📱` ramah di server dan panel web.
- [x] **Multi-Device Quota Override Confirmation**: Dialog konfirmasi ramah saat kuota 2 perangkat tercapai untuk menimpa (*override*) sesi lama.
- [x] **Keyboard Resilience**: Layout form login dan chat input bar terdorong secara mulus tanpa menutupi area ketik saat virtual keyboard Android muncul.

### 6. Desain Sistem & Spesifikasi Antarmuka Mobile (27 September 2026)
- [x] **M-Mobile-8.13: Mobile Design Specification (`mobile/DESIGN.md`)**:
  - Penetapan standar kanonikal antarmuka React Native berbasis tema *Aurora Glassmorphic Dark Mode* (`#090d16` base).
  - Skema warna JS object (`colors.ts`), token spacing, radius, dan multi-platform elevation & shadow.
  - Aturan tata letak *WhatsApp Single-Screen Flow* (Screen 1: HomeScreen ⇄ Screen 2: ChatScreen) dengan penanganan hardware back button & safe area insets.
  - Standar ergonomi sentuh (target sentuh minimal 44 × 44 dp), gestur swipe-to-reply, dan virtual keyboard resilience (`softwareKeyboardLayoutMode: "resize"`).
  - Spesifikasi blueprint komponen utama: `MessageBubble`, `ChatInputBar`, `VoiceNotePlayer`, dan `BottomSheetCard`.
- [x] **M-Mobile-8.14: Penyelarasan Halaman Home (`RecentChatsScreen.tsx`) dengan `mobile/DESIGN.md` (27 September 2026)**:
  - Implementasi Debounced Search Bar (250ms) dengan fitur pencarian real-time pada nama obrolan, kontak, username partisipan, dan cuplikan pesan terakhir, dilengkapi tombol clear (✕).
  - Implementasi Filter Tabs (Pill Chips): "Semua", "Belum Dibaca" (dengan badge unread), dan "Grup" (dengan tag hitungan grup).
  - Penataan ulang Header menjadi lebih bersih dan ergonomis: tombol transfer perangkat (💻) dan notifikasi (🔔) dengan touch target min 40–44dp, serta penyederhanaan aksi profil pengguna via dialog akun & logout.
  - Integrasi dynamic safe area insets (`useSafeAreaInsets()`) pada header dan posisi FAB, serta proteksi padding bawah FlatList.
  - Contextual Empty States responsif terhadap pencarian dan filter aktif.

---

- [x] **M-Mobile-8.15: Conversation Global Context & SWR Cache Layer (27 September 2026)**:
  - Implementasi `ConversationContext.tsx` untuk mengelola state daftar percakapan global di memori aplikasi (`conversations`, `isLoading`, `isRefreshing`, `error`).
  - Pola Stale-While-Revalidate (SWR): render instan 0ms saat kembali dari `ChatScreen` ke `RecentChatsScreen` tanpa memunculkan spinner "Memuat obrolan...".
  - Logika dekripsi snippet E2EE on-the-fly (`decryptSnippet`) dan caching peer public key terpusat di dalam context.
  - Listener WebSocket `message` tersentralisasi di context untuk memicu `refreshConversations(true)` secara senyap di background.
  - Optimistic pinning update (`updateConversationPin`) dengan auto re-sorting dan rollback jika API gagal.
  - Integrasi `<ConversationProvider>` di `mobile/App.tsx` dan refactor `RecentChatsScreen.tsx` untuk mengonsumsi `useConversations()`.

---

- [x] **M-Mobile-8.16: Native Stack Navigation & Aurora Action Bottom Sheet (27 September 2026)**:
  - Migrasi seluruh stack navigasi mobile ke `@react-navigation/native-stack` (`createNativeStackNavigator`) di `mobile/src/navigation/`.
  - Arsitektur stack modular & scalable (`RootStackParamList`, `navigationRef`, `AppNavigator`) yang dinamis dan mudah diekstensikan dengan route baru.
  - Animasi transisi native 60fps (`slide_from_right`) dan native gesture swipe-to-back tanpa unmounting komponen.
  - Implementasi komponen reusable `BottomSheetModal` & `ActionMenuItem` (`mobile/src/components/BottomSheetModal.tsx`) dengan animasi smooth spring slide-up, swipe-down to dismiss (`PanResponder`), dan token styling Aurora Dark Mode.
  - Penyatuan header menu di `RecentChatsScreen.tsx`: tombol menu `⋮` & Avatar profil membuka Action Bottom Sheet (Buat Grup Baru, Tautkan Perangkat, Profil E2EE, Notifikasi, dan Keluar Akun).
  - Integrasi listener state navigasi otomatis untuk sinkronisasi `activeRoomId` ke push notification foreground suppression service.

- [x] **M-Mobile-8.17: Room Messages SWR Cache & Timeline In-Memory State + Reverse Infinite Scroll (27 September 2026)**:
  - Implementasi `MessageContext.tsx` untuk mengelola state pesan di memori global (`messagesByRoom: Record<string, Message[]>`).
  - Pola Stale-While-Revalidate (SWR): render instan 0ms saat user membuka ruang obrolan `ChatScreen` tanpa layar kosong / spinner blocking.
  - Listener WebSocket sentral (`message`, `history`, `ack`, `receipt`, `reaction`, `message_deleted`, `delete_message`, `message_edited`, `message_pinned`, `message_unpinned`) aktif di background.
  - Rekonsiliasi E2EE: menjaga teks plaintext yang sudah didekripsi sebelumnya saat sync riwayat baru tiba dari server (`DEC-015`).
  - Fitur **Load Older Messages / Reverse Infinite Scroll**:
    - Penarikan riwayat lama mundur via cursor timestamp (`before`) dan limit 50 pesan (`GET /api/messages`).
    - Deteksi otomatis saat user scroll mendekati atas (`contentOffset.y <= 40`) serta tombol manual `↑ Muat Pesan Terdahulu` di `ListHeaderComponent`.
    - Guard `isPrependingRef` pada `onContentSizeChange` untuk mencegah loncatan scroll ke bawah saat pesan lama disisipkan di atas.

- [x] **M-Mobile-8.19: Aurora Glassmorphic Bottom Tab Navigation & Multi-Tab Screens (27 September 2026)**:
  - Install `@react-navigation/bottom-tabs` v7.19.2.
  - Implementasi `MainTabNavigator.tsx` dengan custom Aurora Glassmorphic tab bar: glassmorphic `bgSurface`, `borderSubtle`, safe-area insets, active pill `tintAccent20`, label aktif `accentPrimary`, label non-aktif `textMuted`.
  - **Live Unread Badge** pada tab Obrolan terhubung ke `useConversations()` — badge real-time tanpa refresh.
  - Arsitektur **Stack-Over-Tab**: `MainTabs` sebagai root entry di `AppNavigator`. Screen `Chat`, `NewChat`, `NewGroup`, `GroupInfo` tetap di Root Stack — slide ATAS tab bar secara natural.
  - `CompositeNavigationProp` pada `ChatsTabScreen` agar tab screen bisa navigate ke Root Stack dengan type-safe.
  - Buat `CallsHistoryScreen.tsx`: riwayat panggilan WebRTC (masuk / keluar / tak terjawab), timestamp relatif, FAB inisiasi panggilan baru.
  - Buat `SettingsScreen.tsx`: avatar 56dp initials + online dot, nama + `@username`, badge E2EE Terenkripsi, menu Perangkat Tertaut, Kunci E2EE, Notifikasi, Keluar Akun (dengan konfirmasi aman).
  - Verifikasi: `npx tsc --noEmit` -> **0 errors** dan `./gradlew assembleRelease` -> **BUILD SUCCESSFUL**.

- [x] **Fix: E2EE Auto-Decryption on Key Availability in ConversationContext (27 September 2026)**:
  - Mengatasi masalah race condition tampilan preview pesan terkunci ("🔒 Pesan terenkripsi") saat cold start aplikasi mobile.
  - Menambahkan auto-reprocess hook di `ConversationContext.tsx` untuk mendekripsi ulang daftar obrolan lokal seketika kunci privat E2EE siap dari SecureStorage tanpa memerlukan reload/refresh manual.

- [x] **M-Mobile-8.18: Offline-First SQLite Storage, Anti-Blink Guard & Reverse Scroll Hardening (27 September 2026)**:
  - Implementasi persistent storage offline `sqliteStorage.ts` dengan WAL Mode (`PRAGMA journal_mode = WAL`) dan indeks performa tinggi.
  - Skema tabel lokal `local_conversations` dan `local_messages` terisolasi per `user_id`.
  - Cache-first hydration pada `ConversationContext.tsx` dan `MessageContext.tsx` untuk rendering instan (< 50ms) saat aplikasi dibuka setelah cold-start / di-kill dari background.
  - Anti-Blink Decryption Guard pada daftar obrolan lokal dan pemutus infinite re-render loop pada perangkat hasil transfer QR (`messagesByRoomRef`).
  - Normalisasi safe reaction (`normalizeReactions`) untuk mencegah fatal exception saat JSON string reactions diterima dari server.
  - WhatsApp-style floating scroll-to-bottom button (FAB) `↓` saat scroll > 300px dengan counter pesan baru dan guard posisi scroll (`maintainVisibleContentPosition`).
  - Verifikasi: `npx tsc --noEmit` -> 0 error, `go test ./...` -> 100% PASS, dan `./gradlew assembleRelease` -> BUILD SUCCESSFUL.

- [x] **M-Mobile-8.20: CallsHistoryScreen — Integrasi Riwayat Panggilan Real & Dialer (27 September 2026)**:
  - Implementasi tabel `local_call_logs` di SQLite lokal (`sqliteStorage.ts`) dengan indeks `(user_id, created_at DESC)` dan helper CRUD `saveCallRecord`, `getCallHistory`, `clearCallHistory`, `deleteCallRecord`, serta integrasi `clearUserCache(userId)`.
  - Integrasi otomatis lifecycle panggilan WebRTC di `CallContext.tsx`: pencatatan otomatis panggilan masuk (`incoming`), panggilan keluar (`outgoing`), dan tak terjawab (`missed`) dengan penghitungan durasi aktif dan Single-Invocation Guard (`loggedCallIdRef`).
  - Fitur Auto-Resolve Room ID pada `startCall` untuk panggilan langsung via `peerId` dengan membuat/mengambil `room_id` resmi via `startDirectChat(peerId)`.
  - Pembaruan UI `CallsHistoryScreen.tsx`: hapus mock data, integrasi real SQLite call history, pull-to-refresh (`RefreshControl`), empty state informatif, dialog konfirmasi panggilan balik, tombol callback 📞, dan aksi long-press hapus log panggilan.
  - FAB bulat membuka BottomSheetModal Dialer & Contact Picker dengan pencarian debounced `/api/users/search` dan daftar kontak obrolan aktif.
  - Perbaikan soft keyboard layout clamping pada `BottomSheetModal.tsx` (`paddingTop: insets.top + spacing.lg`, `maxHeight: '100%'`, `flexShrink: 1`) untuk mencegah overflow melewati status bar.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `./gradlew assembleRelease` -> **BUILD SUCCESSFUL**, dan instalasi sukses via `adb install -r`.

- [x] **M-Mobile-8.22: Instant 0ms Group Chat Rendering via SWR & SQLite Local Hydration (28 September 2026)**:
  - Mengeliminasi full-screen blocking spinner `isVerifyingGroup` saat membuka grup obrolan yang sudah dikenal keanggotaannya (`isKnownGroupMember`).
  - Linimasa obrolan grup kini langsung tampil seketika (0ms) dari memori dan database SQLite lokal (`hydrateRoomFromLocalDB`).
  - Menjalankan sinkronisasi `getGroupDetails` dan WebSocket `joinRoom` di latar belakang secara non-blocking.
  - Memperkuat ketahanan offline: jika jaringan lambat atau terputus, pengguna tetap bisa membaca riwayat pesan offline tanpa interupsi `Alert.alert` atau `onBack()`.
  - Proteksi otorisasi DEC-012 (Preview grup publik) dan DEC-013 (403 Forbidden Shield) tetap aktif 100% untuk link grup luar/unjoined.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors** dan `go test ./...` -> **100% PASS**.

- [x] **M-Mobile-8.21: SettingsScreen — Modals & Interactive Settings + Direct Call Activation (28 September 2026)**:
  - Menggantikan seluruh placeholder `Alert.alert('Fitur ini segera hadir')` di `SettingsScreen.tsx` dengan modal interaktif berstandar Aurora Glassmorphic Dark Mode:
    - **Perangkat Tertaut**: Terhubung langsung ke `DeviceTransferModal` (share QR, camera scan, dan token input manual).
    - **Kunci & Keamanan E2EE**: Implementasi `E2EEKeyModal.tsx` dengan hardware Keystore status, spesifikasi kriptografi, fingerprint 8-blok dengan salin clipboard, dan QR code identitas profil.
    - **Penyimpanan & Data**: Section baru dan modal `StorageSettingsModal.tsx` dengan kalkulasi kapasitas lokal SQLite dan media, serta tombol bersihkan cache pesan & media yang aman.
    - **Notifikasi & Suara**: Terhubung langsung ke `NotificationSettingsModal`.
    - **Edit Profil**: Implementasi `EditProfileModal.tsx` untuk mengubah Display Name via API `PUT /api/auth/profile` dan `updateCurrentUser` di `AuthContext`.
  - Menghubungkan tombol panggilan suara (📞) di `ContactInfoModal.tsx` langsung ke `useCall().startCall(...)` dengan room binding dari `ChatScreen.tsx`, mengeliminasi placeholder alert terakhir di aplikasi mobile.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `go test ./...` -> **100% PASS**, `./gradlew assembleRelease` -> **BUILD SUCCESSFUL**, dan instalasi sukses via `adb install -r`.
- [x] **M-Mobile-8.23: Audit & Perbaikan Fitur 'Cari Pesan dalam Obrolan' (In-Chat Search Hardening) (28 September 2026)**:
  - Mengubah arsitektur pencarian dari server-side REST API yang selalu gagal (karena database backend hanya menyimpan ciphertext E2EE) menjadi pencarian instan sisi klien (*0ms client-side in-memory search*) pada pesan terdekripsi `messages`, mendukung pencarian isi pesan (`m.content`) dan nama berkas (`m.file_name`).
  - Menstabilkan layout bilah pencarian: `searchNavCol` kini selalu terpasang dengan lebar tetap sehingga kotak input `TextInput` tidak bergeser saat mengetik, menghilangkan keyboard flicker, kursor melompat, dan dropped keystrokes pada Android.
  - Memperbaiki tombol panah navigasi pencarian `▲` dan `▼`:
    - Mengaktifkan tombol saat hasil pencarian = 1 (`disabled={searchResults.length === 0}`) sehingga pengguna tetap dapat melompat ke pesan yang dicari.
    - Menggunakan referensi sinkron `currentSearchIndexRef` dan `searchResultsRef` untuk mencegah stale closure saat tombol ditekan cepat berulang kali.
    - Menghilangkan race condition `onContentSizeChange` yang sebelumnya memicu `scrollToEnd()` dan menarik scroll kembali ke bawah saat tombol `▲` ditekan.
    - Mengimplementasikan 2-step retry pada `onScrollToIndexFailed` di FlatList dengan `info.averageItemLength` dan delay pengukuran untuk menjamin scroll tepat sasaran.
  - Integrasi listener tombol fisik Android `BackHandler` untuk menutup bilah pencarian sebelum keluar dari room obrolan.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `npm run build` -> **0 errors**, `./gradlew assembleRelease` -> **BUILD SUCCESSFUL**, dan instalasi sukses via `adb install -r`.

- [x] **M-Mobile-8.24: Modifikasi Identitas Aplikasi 'WuzzChat' & Android Adaptive Icons (28 September 2026)**:
  - Mengubah nama aplikasi saat terinstal di perangkat HP menjadi `WuzzChat` (tanpa spasi) secara konsisten pada `app.json` dan native Android `strings.xml`.
  - Mengadopsi ikon aplikasi resmi (latar belakang biru pekat `#0462E8`, double chat bubble putih berbentuk W, dan aksen petir kuning di tengah).
  - Skalasi presisi foreground adaptif di dalam safe zone 66dp (~61.1%) agar logo tidak terpotong oleh launcher bulat (Pixel) maupun squircle (Samsung OneUI).
  - Generate 6 asset bundle Expo di `mobile/assets/` (`icon.png`, `android-icon-*.png`, `favicon.png`, `splash-icon.png`) dan 25 file `.webp` native di `mobile/android/app/src/main/res/mipmap-*` (`mdpi`, `hdpi`, `xhdpi`, `xxhdpi`, `xxxhdpi`) serta `splashscreen_logo.png` di `drawable-*`.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `./gradlew assembleRelease` -> **BUILD SUCCESSFUL in 15s**, dan instalasi sukses via `adb install -r`.

- [x] **M-Mobile-8.25: Universal Mobile Keyboard Resilience & Multi-Android Version Support (28 September 2026)**:
  - Menyelesaikan masalah keyboard virtual yang menutupi tombol login di `LoginScreen` dan input pesan `ChatInputBar` di `ChatScreen` pada Android 15 & 16.
  - Mengimplementasikan listener insets native `WindowInsetsCompat.Type.ime()` di `MainActivity.kt` dengan guard versi OS `Build.VERSION.SDK_INT >= 35`.
  - Mempertahankan perilaku native `adjustResize` pada Android 10 (API 29) s/d Android 14 (API 34) untuk mencegah *double padding*.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `go test ./...` -> **100% PASS**, `npm run build` -> **0 errors**, `./gradlew assembleRelease` -> **BUILD SUCCESSFUL in 1m 18s**, dan instalasi sukses via `adb install -r`.

- [x] **M-Mobile-8.26: Optimasi Biner Release APK & AAB Android (R8, Resource Shrinking & ABI Splits) (28 September 2026)**:
  - Memangkas ukuran APK rilis secara drastis dari **151 MB** menjadi **47 MB (-68.8%)** untuk `app-arm64-v8a-release.apk` dan **35 MB (-76.8%)** untuk `app-armeabi-v7a-release.apk`.
  - Mengaktifkan R8 code minification (`android.enableMinifyInReleaseBuilds=true`) memangkas ukuran uncompressed DEX sebesar **58.6%** (dari 38.37 MB ke 15.89 MB) dan mengurangi multidex dari 4 ke 3 file.
  - Mengaktifkan resource shrinking (`android.enableShrinkResourcesInReleaseBuilds=true`) untuk membuang aset dan XML yang tidak terpakai.
  - Menerapkan ABI Splits terpisah untuk arsitektur fisik (`arm64-v8a` dan `armeabi-v7a`) serta membuang bloat library native emulator Intel x86/x86_64 (~74 MB).
  - Menambahkan keep-rules ProGuard untuk WebRTC, Expo Modules, dan JNI native methods.
- [x] **M-Mobile-8.27: Mobile Instant Unread Reset & Return-to-Home Sync (28 September 2026)**:
  - Menyelesaikan masalah unread badge yang tidak langsung hilang saat room obrolan dibuka atau saat pengguna kembali ke Home (`RecentChatsScreen`).
  - Menambahkan method `markConversationAsRead` dan `activeRoomId` guard di `ConversationContext.tsx` untuk 0ms optimistic reset.
  - Menambahkan fungsi persistensi `updateStoredConversationUnread` di `sqliteStorage.ts` dan fungsi REST fallback `updateReceipt` di `messages.ts`.
  - Mengintegrasikan `useFocusEffect` di `RecentChatsScreen.tsx` untuk background revalidation otomatis.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `npm run build` -> **0 errors**, `go test ./...` -> **100% PASS**.
- [x] **M-Mobile-8.28: Android Status Bar Notification Icon, Instant Decrypt & Anti-Loop Sync (28 September 2026)**:
  - Mengganti template logo default Expo pada Small Icon status bar dengan siluet resmi WuzzChat monokromatik (`mobile/assets/notification-icon.png` dan 5 varian native `drawable-*/notification_icon.png`).
  - Menyelaraskan warna aksen notifikasi (`notification_icon_color` & channel lights) menjadi `#0462E8` (biru WuzzChat).
  - Menyelesaikan bug pesan tertahan di status `Pesan terenkripsi (sedang menyinkronkan kunci...)` saat chat dibuka via notifikasi bar melalui fungsi `extractDMPeerId` yang menangani format multi-tenant `dm_<tenant>_<userA>_<userB>`.
  - Memperkaya `handleTargetNavigation` di `App.tsx` dan `extractTargetRoom` di `notificationService.ts` untuk menyertakan `peer_id` dan `peer_public_key` secara langsung.
  - Menyelesaikan bug auto-redirect looping saat menekan tombol `← Back` ke Home via `handledResponseIdentifiers` Set dan penggunaan `conversationsRef`/`userRef` di `App.tsx`.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `npm run build` -> **0 errors**, `go test ./...` -> **100% PASS**.

- [x] **M-Mobile-8.29: SQLite Storage Retention Cap, Cache Pruning & Auto-Vacuum (28 September 2026)**:
  - Mengonfigurasi `PRAGMA auto_vacuum = INCREMENTAL;` pada inisialisasi SQLite database dan eksekusi `PRAGMA incremental_vacuum;` (dengan fallback aman ke `VACUUM;`) untuk mengembalikan ruang disk kosong fisik ke OS Android/iOS.
  - Menerapkan batasan retensi lokal `MAX_LOCAL_MESSAGES_PER_ROOM = 500` dan query pruning efisien `pruneRoomMessages` di `mobile/src/services/sqliteStorage.ts`.
  - Mengintegrasikan pembersihan auto-pruning secara asinkron/non-blocking saat penyimpanan pesan batch (`saveStoredMessages`), hidrasi room obrolan dari SQLite (`hydrateRoomFromLocalDB`), serta sinkronisasi riwayat pesan di `MessageContext.tsx` tanpa memblokir UI thread dan menjaga reverse infinite scroll pagination.
  - Memperbarui `StorageSettingsModal.tsx` dengan kartu informasi kebijakan retensi 500 pesan per room dan memastikan tombol *"Bersihkan Cache Pesan"* menjalankan pembersihan dan incremental vacuum secara tuntas.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `npm run build` -> **0 errors**, `go test ./...` -> **100% PASS**.

---

- [x] **M-Mobile-8.30: Interactive Media Viewer (Pinch-to-Zoom) & Room Media Gallery (28 September 2026)**:
  - Mengembangkan komponen penampil media interaktif fullscreen `MediaViewerModal.tsx` dengan dukungan **Pinch-to-Zoom** (skala dinamis hingga 4x), **Pan 2D** mulus, **Double-Tap Zoom Toggle** (1x <-> 2.5x), **Swipe-Down to Dismiss** dengan spring back physics, **Cinematic Mode** (fade header/footer pada tap tunggal), serta lembar aksi native share (`Share.share`).
  - Mengintegrasikan pembukaan `MediaViewerModal` secara instan dari tap thumbnail gambar di `MessageBubble.tsx` dengan fallback visual graceful saat gambar masih diunduh atau gagal dimuat.
  - Mengimplementasikan query khusus `getRoomMediaMessages(userId, roomId, mediaType?)` di `mobile/src/services/sqliteStorage.ts` beserta penambahan indeks `idx_msg_user_room_media` untuk retrieval media dan berkas secara efisien terurut `created_at DESC`.
  - Mengembangkan modal galeri media percakapan `ChatMediaGalleryModal.tsx` dengan tab **Media (Foto & Video)** dalam format 3-column grid dan tab **Dokumen / Berkas** dalam format list informatif (nama berkas, ukuran, tanggal, dan aksi share).
  - Menyediakan akses terpadu ke galeri media percakapan dari tombol header obrolan `🖼️` di `ChatScreen.tsx`, kartu navigasi di profil kontak `ContactInfoModal.tsx`, dan kartu aksi di profil grup `GroupInfoScreen.tsx`.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `npm run build` -> **0 errors**, `go test ./...` -> **100% PASS**.

- [x] **M-Mobile-8.31: Fix Force Close on Document Tab in ChatMediaGalleryModal (numColumns Invariant Violation) (29 September 2026)**:
  - Menyelesaikan bug kritis *force close* saat tab **Dokumen** diklik ketika terdapat item dokumen lampiran (`fileList.length > 0`).
  - Mengidentifikasi akar masalah pada rekonsiliasi FlatList React Native: tab Media (3 kolom) dan Dokumen (1 kolom) berada di conditional slot JSX yang sama tanpa `key` unik, memicu fatal runtime error `Invariant Violation: Changing numColumns on the fly is not supported`.
  - Menambahkan key pembeda eksplisit `key="gallery-media-grid"` dan `key="gallery-files-list"` pada masing-masing FlatList agar React melakukan remounting bersih tanpa konflik kolom.
  - Memperkuat `keyExtractor` dengan fallback `media_${index}` dan `file_${index}` serta memvalidasi `formatFileSize` dan `formatDate` (handling `isNaN` sebelum `toLocaleDateString`).
  - Menjadikan seluruh card dokumen dapat disentuh (`TouchableOpacity`) untuk mempermudah pembagian dan pembukaan berkas.
- [x] **M-Mobile-8.32: Multi-Device WebRTC Calling & Call Reject Teardown Shield (30 September 2026)**:
  - Menyelesaikan bug pemutusan panggilan tak terduga saat akun penerima login di 2 perangkat: ketika User B mengangkat di Device 1 lalu Device 2 menolak/menutup panggilan, sesi panggilan Device 1 ikut terputus.
  - Memperbaiki filtering `broadcastLocal` di backend Go agar event `call_answer` tetap diteruskan ke perangkat sekunder Callee, sehingga Device 2 seketika berhenti berdering, membersihkan push notification (`notificationService.dismissNotification`), dan menutup modal panggilan masuk secara otomatis.
  - Menambahkan guard pada backend Go (`hub.go`): jika panggilan di suatu room sudah berstatus `"answered"`, backend mengabaikan sinyal `call_reject` terlambat dari perangkat sekunder sehingga sesi panggilan aktif tidak dihapus dan sinyal tolak tidak disebarkan ke anggota room.
  - Memperkuat listener `call_reject` pada mobile (`CallContext.tsx`) dan web frontend (`page.tsx`) dengan guard `if (current.status === 'connected') return;` untuk memproteksi panggilan yang sedang aktif terhubung dari sinyal penolakan terlambat.
  - Menambahkan automated unit test Go `TestHub_MultiDeviceCallRejectAfterAnswer` di `backend/internal/ws/hub_test.go`.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `npm run build` -> **0 errors**, `go test ./...` -> **100% PASS**.
- [x] **M-Mobile-8.33: Fix Unmount on Auth Error to Preserve Device Limit Modal & Login State (30 September 2026)**:
  - Mengatasi bug kritis di mana dialog modal batas kuota perangkat (`DeviceLimitModal` HTTP 409) dan pesan error kredensial tidak muncul saat login gagal di mobile.
  - Mengidentifikasi akar masalah: fungsi `login()` dan `register()` di `mobile/src/context/AuthContext.tsx` memanggil `setIsLoading(true)` pada context global. Hal ini menyebabkan `App.tsx` merender splash screen dan meng-unmount `LoginScreen`.
  - Ketika server merespons dengan HTTP 409 (`DEVICE_LIMIT_REACHED`) atau 401, `setIsLoading(false)` dipanggil di blok `finally`, menyebabkan `App.tsx` me-mount komponen `LoginScreen` baru dari awal dengan state bersih (`isDeviceLimitModalOpen: false`, input kosong), sehingga dialog popup tidak pernah muncul.
  - Memperbaiki `AuthContext.tsx` dengan menghapus mutasi `setIsLoading` global di dalam `login()` dan `register()`, membatasi `isLoading` hanya untuk proses pemeriksaan sesi awal (*cold start*). `LoginScreen` dan `RegisterScreen` mengelola status loading tombol secara lokal tanpa memicu unmount tree.
  - Re-bundle & compile ulang release APK (`./gradlew assembleRelease`) dan instalasi langsung ke perangkat Android fisik via `adb install -r`.
- [x] **M-Mobile-8.34: Fix WebRTC Call Log Resolution, Callback Dialer & Consecutive Grouping (30 September 2026)**:
  - Menyelesaikan bug panggilan tidak masuk saat dipanggil balik dari tab **Panggilan / Log Panggilan** (`CallsHistoryScreen.tsx`):
    - Memperbaiki `handleVoiceCall` di `ChatScreen.tsx` yang sebelumnya menggunakan fallback `conversation.id` (Room ID) untuk `peerId`, sehingga catatan riwayat panggilan menyimpan Room ID alih-alih User ID kontak yang sah.
    - Menambahkan kolom `room_id TEXT` pada skema tabel SQLite `local_call_logs` dan `LocalCallRecord` di `sqliteStorage.ts` dengan migrasi otomatis non-destruktif (`ALTER TABLE local_call_logs ADD COLUMN room_id TEXT`).
    - Menyimpan `room_id: session.room` pada `recordCallLog` dan menambahkan proteksi `ensureConnected(4000)` serta pendaftaran `websocketClient.joinRoom(targetRoomId)` pada `startCall` di `CallContext.tsx`.
    - Memperbaiki `handleInitiateCall` di `CallsHistoryScreen.tsx` agar mencari `conversations` yang ada untuk mendapatkan `room_id` dan `peer_id` kontak yang valid, dilengkapi *backward-compatible recovery* jika log lama mencatat Room ID.
  - Implementasi *Consecutive Call Grouping* (agregasi panggilan beruntun bergaya WhatsApp):
    - Mengelompokkan panggilan beruntun ke/dari kontak yang sama dengan tipe yang sama menjadi 1 baris di UI dengan badge counter (misal: `Budi Santoso (5)`), menampilkan timestamp dan durasi terkini.
    - Aksi hapus log (long press) membersihkan seluruh entri terkait dalam grup tersebut.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `go test ./...` -> **100% PASS**, `npm run build` -> **0 errors**, dan `./gradlew assembleRelease` -> **BUILD SUCCESSFUL**.
- [x] **M-Mobile-8.35: Virtual Keyboard Resilience, Sticky Header Isolation & Modal Soft-Input Standardization (Android 11–16+ & iOS) (30 September 2026)**:
  - Menyelesaikan dua bug kritis tampilan saat keyboard virtual terbuka di perangkat Android lama (Android 11) dan Android baru (Android 16 API 36):
    1. **Android 11 Header Push-Up**: Pada layar obrolan (`ChatScreen.tsx`), header sebelumnya berada di dalam `KeyboardAvoidingView` sehingga saat keyboard muncul dengan mode soft-input bawaan, seluruh header terdorong naik dan hilang dari layar. Diperbaiki dengan mengisolasi header sticky di luar KAV.
    2. **Android 16 Modal Form Covered**: Pada form buat postingan (`CreatePostModal.tsx`) dan modal-modal lain, arsitektur edge-to-edge Android 16 mengabaikan resize pada sub-window modal jika KAV menggunakan `behavior={undefined}`. Diperbaiki dengan menstandarisasi KAV modal ke `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}`.
  - Menstandarisasi konfigurasi window soft input mode:
    - Mengganti `android:windowSoftInputMode="adjustPan"` menjadi `adjustResize` di `mobile/android/app/src/main/AndroidManifest.xml`.
    - Menambahkan `"softwareKeyboardLayoutMode": "resize"` di `mobile/app.json`.
  - Menerapkan standardisasi `behavior='height'` pada seluruh dialog modal ber-input (`PostCommentsModal.tsx`, `CreateSubGroupModal.tsx`, `EditProfileModal.tsx`, `KeyConflictModal.tsx`).
  - Mengkodifikasikan aturan baku ini ke dalam Single Source of Truth sistem desain di [mobile/DESIGN.md](../../mobile/DESIGN.md) dan aturan workspace agen di [.agents/AGENTS.md](../../.agents/AGENTS.md).
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `npm run build` -> **0 errors**.
- [x] **BUG FIX (30-Sep-2026): Kontras Teks Tombol Sekunder Modal & Bottom Sheet EditProfileModal Mepet Bawah**:
  - **Button Secondary Contrast** (`mobile/src/components/Button.tsx`): Menyetel `getTextColor()` untuk `variant === 'secondary'` ke `colors.textPrimary` (`#0f172a`), menyelesaikan masalah teks tidak terbaca (putih di atas putih) pada `KeyConflictModal` (Reset Kunci Baru, Batal/Keluar), `EditProfileModal` (Batal), `E2EEKeyModal`, dan `StorageSettingsModal`.
  - **EditProfileModal Bottom Sheet Flush** (`mobile/src/components/EditProfileModal.tsx`): Menambahkan `statusBarTranslucent` pada Modal, menjadikan KAV sebagai overlay wrapper utama (`flex: 1, justifyContent: 'flex-end'`) dengan backdrop transparan, mengunci kartu modal agar menempel rapat di tepi bawah layar (`bottom: 0`) dengan safe-area padding `Math.max(insets.bottom, spacing.lg)`, dan `formScroll: { flexShrink: 1 }`.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `npm run build` -> **0 errors**, `go test ./...` -> **100% PASS**.

---

### Milestone M-Mobile-9.1: Fondasi Profil & Identitas Publik Mobile Fleksibel & Multi-Tenant (SELESAI - 30/09/2026)
- **Status**: ✅ **Selesai (Completed & Verified)**.
- **Implementasi**:
  - Backend: Kolom `bio`, `role`, dan `metadata JSONB/TEXT` di `users` dengan auto-migration non-destruktif. Struct `User` dan query `UserStore` mendukung pembacaan dan update metadata fleksibel dengan isolasi `tenant_id`. Endpoint `PUT /api/auth/profile` diperbarui untuk menerima field profil publik.
  - Mobile Contracts & Image Picker: Perluasan tipe `User`, `SocialLinks`, `UserPrivacySettings`, `UserMetadata`, serta integrasi `expo-image-picker` di mobile untuk upload avatar native via `mediaApi.uploadMedia()`.
  - Modular UI (`UserProfileScreen.tsx`): Komponen layar profil publik modular dengan Avatar 96px, `VerifiedBadge`, role, bio, kartu lokasi & website, grid medsos interaktif (IG, YT, LinkedIn, TikTok), kartu E2EE fingerprint, dan action button pesan/panggilan berbasis policy privasi.
  - Form Pengeditan Profil (`EditProfileModal.tsx` & `SettingsScreen.tsx`): Form lengkap dengan preview avatar, indikator upload, validasi karakter bio, link sosmed, dan konfigurasi privasi DM/panggilan.
- **Verifikasi**: `npx tsc --noEmit` -> **0 errors**, `go test ./...` -> **100% PASS**, `npm run build` -> **0 errors**.

---

### Milestone M-Mobile-9.2: Spesifikasi Domain, Skema DB & Backend Go Engine (SELESAI - 30/09/2026)
- **Status**: ✅ **Selesai (Completed & Verified)**.
- **Implementasi**:
  - Penyusunan spesifikasi domain DDD lengkap di [`docs/domains/COMMUNITY_FEED.md`](../domains/COMMUNITY_FEED.md).
  - Skema tabel relasional `feed_posts`, `feed_likes`, `feed_comments` dengan isolasi `tenant_id` dan indexing performa tinggi.
  - REST API Go di `backend/internal/api/`: `GET /api/feed`, `POST /api/feed`, `POST /api/feed/:id/like`, `GET /api/feed/:id/comments`, `POST /api/feed/:id/comments`, `DELETE /api/feed/:id`.
  - Kontrol otorisasi & moderasi: pemilik asli atau staf dengan peran `wuzz_admin` / `wuzz_moderator`.
- **Verifikasi**: `go test ./...` -> **100% PASS**.

---

### Milestone M-Mobile-9.3: Integrasi Real Mobile UI, Interaksi & Viral Share Loop (SELESAI - 30/09/2026)
- **Status**: ✅ **Selesai (Completed & Verified)**.
- **Implementasi**:
  - Arsitektur Dual Tab & SWR Cache: Migrasi `FeedScreen.tsx` dari mock statis ke SWR Context Layer (`FeedContext.tsx`) & persistensi SQLite lokal (`local_feed_posts`) dengan rolling window auto-pruning cap (max 50 posts per tab, < 200 KB) untuk cold-start render instan (< 50ms). Tab ganda: "⏱️ Terbaru" (kursor waktu) & "🎲 Jelajah" (deterministic discovery).
  - Pembuat Postingan (`CreatePostModal.tsx`): FAB `+` dengan live 1.000 char counter, pemilih media kamera/galeri native terintegrasi upload REST, serta kontrol admin (`is_pinned`, `post_type`).
  - Interaksi Instan (Optimistic UI): Animasi ketuk Like hati 0ms dengan atomic rollback jika server gagal, serta bottom sheet `PostCommentsModal.tsx` untuk membaca dan mengirim komentar dengan sinkronisasi counter live.
  - Mekanisme Viral Loop (`SharePostToChatModal.tsx`): Meneruskan postingan langsung ke 1–5 ruang obrolan (DM atau Grup) melalui WebSocket dengan preview pesan berformat `[FEED_POST]`.
- **Verifikasi**: `npx tsc --noEmit` -> **0 errors**, `npm run build` -> **0 errors**.

---

- [x] **BUG FIX (30-Sep-2026): Like Race Condition & Komentar Infinite Scroll**:
  - **Rapid-Tap Like Guard** (`FeedContext.tsx`): Menambahkan `likeInFlightRef` per-post lock dan functional updater `setPosts(prev => ...)` untuk mencegah race condition tap cepat dan rollback ke state yang salah.
  - **Komentar Infinite Scroll** (`PostCommentsModal.tsx`): Menambahkan pagination berbasis kursor waktu (`before`), `hasMore`, dan `isLoadingMoreRef` pada `FlatList.onEndReached`.
  - Verifikasi: `npx tsc --noEmit` -> **0 errors**, `npm run build` -> **0 errors**.

---

- [x] **BUG FIX (01-Okt-2026): Universal Android Keyboard Resilience & Input Clipping on Android < 16**:
  - **Root Cause**: `MainActivity.kt` & `withAndroidEdgeToEdgeKeyboard.js` membatasi listener insets IME hanya untuk `Build.VERSION.SDK_INT >= 35`. Pada Android < 16 (Android 11–14), listener tidak aktif dan native `adjustResize` tidak jalan karena layout edge-to-edge. Ditambah `KeyboardAvoidingView` di `ChatScreen.tsx` menggunakan `behavior='height'` yang under-calculated sebesar `insets.top` (~35dp), memotong bagian bawah `ChatInputBar`.
  - **Fix**:
    1. Mengaktifkan `ViewCompat.setOnApplyWindowInsetsListener` secara universal untuk seluruh versi Android di `MainActivity.kt` dan Expo plugin `withAndroidEdgeToEdgeKeyboard.js`.
    2. Menstandardisasi `KeyboardAvoidingView` di `ChatScreen.tsx` menjadi `behavior={Platform.OS === 'ios' ? 'padding' : undefined}` agar tidak berkonflik dengan native window insets pada Android.
    3. Menyelaraskan referensi panduan desain di `mobile/DESIGN.md`.
  - **Verifikasi**: `npx tsc --noEmit` -> **0 errors**, `npm run build` -> **0 errors**, `go test ./...` -> **100% PASS**.

---

- [x] **BUG FIX (01-Okt-2026): Presisi Layout Android 16 (Edge-to-Edge Navigation Clearance) & Dynamic Versioning Pengaturan**:
  - **Root Cause**:
    1. **Android 16 Enforced Edge-to-Edge**: Pada Android 15 & 16 (API 35+), edge-to-edge dipaksakan oleh sistem sehingga `insets.bottom` bertambah (~24-48dp) menampung gesture/3-button navigation bar. Pada `SettingsScreen.tsx`, `scrollContent` hanya menggunakan fixed `paddingBottom: 32dp` (tanpa `insets.bottom`), menyebabkan footer ("WuzzChat · End-to-End" & versi) terhimpit tepat di atas bottom tab bar.
    2. **Tab Bar Active Dot Drift**: `activeDot` pada `MainTabNavigator.tsx` menggunakan `position: 'absolute', bottom: -4` dari `tabItem`, sehingga saat tab bar bertambah tinggi di Android 16, titik biru bergeser jauh ke bawah menjauhi label "Pengaturan".
    3. **Hardcoded Version**: String versi di `SettingsScreen.tsx` sebelumnya tertulis statis `v1.0.0 · Aurora Build`, mengabaikan nomor rilis dinamis di `app.json` (`1.1.1`).
  - **Fix**:
    1. Menambahkan dynamic bottom padding pada `ScrollView` `SettingsScreen.tsx`: `paddingBottom: Math.max(insets.bottom + 88, 100)` agar konsisten dengan `RecentChatsScreen` dan `FeedScreen`.
    2. Mengintegrasikan `getAppVersionInfo()` dari `src/utils/appVersion.ts` sehingga versi dan nomor build diambil secara otomatis dari metadata Expo/app.json (`v1.1.1 (Build 3) · Aurora Build`).
    3. Memperbaiki kontras teks footer dan menghapus `opacity: 0.6` yang menyebabkan teks pudar/sulit dibaca pada latar terang.
    4. Mengunci `activeDot` pada `MainTabNavigator.tsx` tepat di bawah label teks (`marginTop: 3`) dengan layout stabil tanpa lonjakan antar tab.
    5. Menghadirkan modal **Tentang WuzzChat** (`AboutWuzzChatModal.tsx`) di bawah section *Preferensi & Info* yang memuat misi WuzzChat (*"mengubah percakapan menjadi pengetahuan yang dapat dicari, dipahami, dan diingat kembali"*), pilar arsitektur (E2EE, Memory, Kinerja), serta menyelaraskan footer branding menjadi: `WuzzChat — Mengubah percakapan menjadi pengetahuan`.
  - **Verifikasi**: `npx tsc --noEmit` -> **0 errors**, `npm run build` -> **0 errors**, `go test ./...` -> **100% PASS**.

---

- [x] **FITUR (01-Okt-2026): Pratinjau Tautan Web (Link Preview Card) & Auto-Linking Teks Aman di Mobile**:
  - **Latar Belakang**: Tautan URL yang dikirim di percakapan (personal maupun grup) sebelumnya hanya dirender sebagai string biasa (tidak bisa diklik), dan belum ada kartu pratinjau thumbnail/judul OpenGraph di aplikasi mobile.
  - **Implementasi**:
    1. **Auto-Linking & Sanitasi Tautan (`mobile/src/utils/linkUtils.ts`)**:
       - Mengurai teks konten pesan menggunakan `URL_REGEX` pendeteksi URL `http/https`, `www.`, serta nama domain umum (`.id`, `.com`, `.net`, dll.).
       - Menghilangkan tanda baca trailing (`.,;:!?()[]"'`) dari URL yang berada di dalam kalimat.
       - Membuka tautan eksternal via `safeOpenUrl` langsung ke browser HP menggunakan `Linking.openURL(targetUrl)` di dalam blok `try...catch` aman (membypass gate `canOpenURL` yang bermasalah di Android 11–16+ karena package visibility).
       - Memperbarui intent queries `<action android:name="android.intent.action.VIEW"/>` untuk skema `http` dan `https` di `AndroidManifest.xml`.
       - Menjaga kontras WCAG AA tajam (`#e0f2fe` di gelembung pengirim, `#38bdf8` di gelembung lawan bicara).
    2. **Komponen Kartu Pratinjau (`mobile/src/components/LinkPreviewCard.tsx`)**:
       - Kartu visual yang menampilkan thumbnail OpenGraph/oEmbed, favicon/globe badge, nama host domain, judul web, dan deskripsi singkat.
       - Disertai skeleton loader dan penanganan silent error fallback.
       - Mengikuti pola standar WhatsApp/Telegram: maksimal 1 kartu preview per pesan untuk URL pertama (`extractFirstUrl`).
    3. **In-Memory Cache Ber-TTL 1 Jam (`mobile/src/api/linkPreview.ts`)**:
       - Menyimpan hasil scrape di RAM (kapasitas 100 entri) dengan masa berlaku (TTL) 1 Jam (`CACHE_TTL_MS = 3600000`) untuk menjamin scrolling FlatList tetap 60 FPS instan tanpa query berulang, namun otomatis mengambil data terbaru saat cache kedaluwarsa.
       - Timeout request dibatasi maksimal 8 detik dengan `AbortController`.
  - **Verifikasi**: `npx tsc --noEmit` -> **0 error**, `go test -v ./internal/api -run TestLinkPreview` -> **100% PASS**, Build APK Release & install via ADB terbukti sukses.

---

- [x] **FITUR (03-Okt-2026): Sistem Ikon Vektor Wuzz (`Icon`, `IconText`) menggantikan emoji UI di Mobile**:
  - **Latar Belakang**: Ikon UI (tab bawah, tombol, badge, label) memakai emoji yang tampilannya berbeda antar vendor/versi Android dan tidak bisa diwarnai. Tujuannya membangun gaya dan branding ikon Wuzz sendiri (outline tipis, ujung membulat).
  - **Implementasi**:
    1. **Registry (`mobile/src/components/icons/registry.ts`)**: satu-satunya tempat ikon didefinisikan (path `d` pada kanvas 24×24, ~85 ikon). Mendukung varian `filled` (aktif) dan flag `solid`. Nama ikon otomatis menjadi tipe `IconName`.
    2. **`Icon` (`mobile/src/components/Icon.tsx`)**: render via `react-native-svg` (dependency baru `15.15.4`), garis 1.75 (aktif 2.1), warna lewat prop `color`/token `colors`.
    3. **`IconText` (`mobile/src/components/IconText.tsx`)**: teks dengan ikon di depan. Emoji di awal string dipetakan ke ikon lewat `EMOJI_TO_ICON` (termasuk komposit `👥➕`, `👤❌`), jadi string data (`'🔒 Pesan terenkripsi'`) tidak diubah. Ukuran/warna ikon mengikuti `fontSize`/`color` style teks; properti layout dipindah ke wadah.
    4. **Pemasangan**: tab bawah (`MainTabNavigator.tsx`), header/input bar/bubble chat, daftar obrolan, ± 29 file tombol `✕`/`←`, dan ± 200 elemen `<Text>` berawalan emoji di ± 50 file. Ikon `chat` didesain ulang (gelembung persegi dengan ekor tegas + tiga titik) setelah uji di perangkat menunjukkan placeholder lama terlihat kosong.
  - **Sengaja masih emoji**: picker & reaksi (`constants/emojis.ts`, 👍), avatar hewan, notifikasi push/teks yang dibagikan, titik status 🟢🔴🟡, dan emoji dekoratif (🧠 🚀 🧪 📭 🤝 🎲 🔢).
  - **Catatan**: semua path di registry masih **placeholder**; diganti bertahap dengan SVG gambar sendiri (`registry.ts` hanya butuh path `d`). `react-native-svg` modul native → butuh build APK ulang.
  - **Verifikasi**: `npx tsc --noEmit` -> **0 error**; build APK release & uji tampilan di perangkat oleh pengguna.

---

- [x] **PERBAIKAN (05-Okt-2026): Layar "Kunci & Keamanan E2EE" — hapus QR Identitas, sidik jari jadi SHA-256 sungguhan**:
  - **Latar Belakang**: kartu "Kode QR Identitas" (`E2EEKeyModal.tsx`) memuat `{type:'wuzz_identity',...}` yang tidak dibaca komponen mana pun; pemindai `SafetyNumberModal` hanya menerima format `wuzz-safety://<A>/<B>/<30 digit>` atau 30 digit. Memindainya menghasilkan "Format QR Tidak Dikenal". Nomor keamanan bersifat per-pasangan sehingga satu QR identitas tidak bisa dibandingkan. Selain itu "Sidik Jari Kunci Publik" dikomentari SHA-256 padahal hash 32-bit (`hash*31`) yang dipecah menjadi 8 kelompok (hanya 32 bit informasi).
  - **Perubahan**: kartu QR dihapus (beserta style dan state terkait); sidik jari kini `SHA-256(publicKeyJWK)` via `@noble/hashes` (sudah dipakai `generateSafetyNumber`), tampil 16 kelompok hex × 4 baris (`formatKeyFingerprint`). Teks kartu mengarahkan ke **Nomor Keamanan di info kontak** untuk verifikasi per kontak (QR yang berfungsi ada di tab QR modal itu).
  - **Temuan susulan (jalur verifikasi tak terjangkau)**: `ContactInfoModal` (tombol "Pindai / Cocokkan Kode Keamanan") hanya dibuka bila `onOpenUserProfile` tidak dikirim, padahal `AppNavigator` selalu mengirimnya (header chat membuka `UserProfileScreen`). Jadi verifikasi Nomor Keamanan/QR tidak bisa dibuka dari aplikasi. **Perbaikan**: `UserProfileScreen` (profil orang lain) kini punya kartu "Nomor Keamanan" (status Terverifikasi/E2EE Aktif, nomor 30 digit, tombol "Verifikasi Nomor Keamanan") yang membuka `SafetyNumberModal`; kartu tampil setelah kunci publik kedua pihak tersedia (`user.public_key` atau `getUserPublicKey`). `ContactInfoModal` dihapus beserta ekspor dan pemakaiannya di `ChatScreen`. **Warna**: style kartu/tombol semula disalin dari tema gelap (`bgOverlay` = scrim hitam transparan, `colorCyanNeon`) sehingga teks tak terbaca di tema terang (terlihat di RMX3506). Diganti token tema terang (`tintAccent10/30`, `textPrimary`, `accentPrimary` + `textOnAccent`) di `UserProfileScreen`, dan `SafetyNumberModal` (latar kartu `bgSurface`, angka `textPrimary`, tombol pindai solid).
  - **Temuan susulan 2 (QR tidak pernah bisa dipindai)**: uji di 2 HP (Semantic memindai Alice) — kamera terbuka 40 dtk tanpa error, tetapi tidak ada QR yang terbaca. Dekode screenshot QR di layar dengan jsQR gagal, sedangkan QR kontrol dari pustaka `qrcode` (ukuran sama, 41×41) terbaca. Penyebab: generator QR buatan sendiri (`services/qrCodeService.ts`) menghasilkan QR **tidak valid** di semua versi (versi 1 "HELLO" pun gagal; blok Reed-Solomon V4–V5 tidak di-interleave; payload > kapasitas V5 dipotong diam-diam). Dampak juga ke QR transfer kunci E2EE (`DeviceTransferModal`). **Perbaikan**: `generateQRMatrix` kini membungkus `qrcode-generator@2.0.4` (JS murni, tanpa native; antarmuka tetap `boolean[][]`), diuji dekode jsQR di panjang 10–600 karakter dan UTF-8. **Catatan**: versi pertama perbaikan ini (`qrcode.stringToBytesFuncs['UTF-8']`) membuat aplikasi **crash saat dibuka** (`TypeError: Cannot read property 'UTF-8' of undefined`) karena Metro memakai build ESM (`qrcode.mjs`) yang tidak punya properti itu, sedangkan uji node memakai build CJS. Kini teks diubah ke byte UTF-8 secara eksplisit di `generateQRMatrix` tanpa properti global pustaka, dan diuji di build CJS **dan** ESM. Payload QR Nomor Keamanan dipersingkat menjadi `wuzz-safety://<30 digit>` (33×33; QR lama berisi ID tetap terbaca).
  - **Dampak**: nilai sidik jari yang tampil berubah (format dan panjang); tidak memengaruhi enkripsi, kunci, maupun nomor keamanan.
  - **Verifikasi**: `npx tsc --noEmit` -> **0 error**; keluaran `formatKeyFingerprint` dicocokkan dengan `node:crypto` SHA-256 (identik). Belum diuji tampilan di perangkat (perlu build APK).

---

### Milestone Kepatuhan Play Store: Hapus Akun, Laporan & Blokir, Halaman Legal (SELESAI - 05/10/2026, belum di-commit)
- Backend: `DELETE /api/auth/me` (transaksi tunggal `SQLAccountEraser`), `content_reports` + `/api/reports`, `POST/DELETE /api/connections/block` dengan penegakan di `IsUserInConversation` (DM). Tes: `auth_delete_account_test.go`, `report_handler_test.go`, `connection_block_test.go`.
- Frontend web: `/privacy`, `/terms`, `/delete-account` (server component, kelas `.legal-*` di `globals.css`, dikecualikan dari gate).
- Mobile: `DeleteAccountModal`, `ReportModal`, menu Legal & Hapus Akun di Pengaturan, Laporkan di pesan/postingan/komentar, Blokir/Laporkan di profil.
- **Perlu deploy backend** (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) dan rebuild frontend; mobile butuh build baru.

## Fokus Berikutnya (What's Next)

- **Alat moderasi laporan (halaman web moderator)** — rencana lengkap di `docs/plans/archived/28-10-2026-backlog-selesai/MODERATION_TOOL.md` (backend: penangguhan akun + audit + endpoint admin; frontend: `/admin/reports`; SOP). Dicatat 5 Okt 2026, belum dikerjakan.
- [x] **Milestone M-Mobile-9: Community Social Feed & User Acquisition Engine (Model B)**:

  - [x] **Tahap 1 (M-Mobile-9.1)**: Fondasi Profil & Identitas Publik Mobile (`bio`, `role`, `metadata` JSONB di `users`, upload avatar kamera/galeri mobile, `UserProfileScreen.tsx`).
  - [x] **Tahap 2 (M-Mobile-9.2)**: Spesifikasi Domain, Skema DB & Backend Go Engine (`docs/domains/COMMUNITY_FEED.md`, `feed_posts`, `feed_likes`, `feed_comments`, REST API `/api/feed`).
  - [x] **Tahap 3 (M-Mobile-9.3)**: Integrasi Real Mobile UI, Interaksi & Viral Share Loop (`FeedScreen.tsx` SWR cache, FAB Create Post, Likes/Comments, Share to Chat).
- [x] Video player fullscreen mobile (`expo-video`), diimplementasikan 16 Okt 2026; lihat entri video di bawah untuk cakupan pengujian.
- [ ] Pengujian build native iOS via Xcode / CocoaPods & APNs background decryptor.
- [ ] WebRTC 1-on-1 Video Calling (P2P Video track via `RTCView`).



- [x] **Migrasi ikon emoji ke ikon vektor** (selesai 03-Okt-2026, lihat entri di atas).
- [ ] **Ikon Wuzz final**: ganti path placeholder di `icons/registry.ts` dengan SVG gambar sendiri (prioritas: tab bawah, `lock`, `check`/`checkDouble`, lencana verified), putuskan ketebalan garis, dan ganti titik status 🟢🔴🟡 dengan lingkaran berwarna.
- [x] **Login Google, fase 2 mobile (kode, 6-Okt-2026, belum dijalankan di perangkat)**: library `react-native-nitro-google-signin` (Credential Manager), `services/googleAuth.ts`, `GoogleOnboardingScreen`, tombol di `LoginScreen`, item Pengaturan, re-auth Google di `DeleteAccountModal`/`KeyConflictModal`. Nonaktif sampai `GOOGLE_AUTH_CONFIG.WEB_CLIENT_ID` diisi. Detail: `docs/plans/backlog/GOOGLE_LOGIN.md` bagian 9.
- [x] **Login Google fase 3 (kode, 6-Okt-2026, belum dibuild)**: banner pengumuman penautan dengan hitung mundur (`GoogleLinkBannerLayout`, `googleLinkDeadline.ts`, `useLinkGoogle`); aktif hanya bila server mengirim `google_link_required_by` (env `GOOGLE_LINK_DEADLINE`).
- [x] **Login Google fase 4 klien (kode, 6-Okt-2026, belum dibuild)**: `GoogleLinkRequiredScreen` untuk akun beku, sinyal `linkFrozen.ts`, penanganan 403/WS 4003, perlindungan kunci E2EE saat beku. Aktif hanya bila server menyalakan `GOOGLE_LINK_FREEZE`.

### AI Memory di Mobile (12 Oktober 2026) — UI selesai, belum diuji di perangkat
- [x] **Arsip Memori & Review Admin**: tombol "Memori" di `GroupInfoScreen` membuka `MemoryArchiveModal` (satu `BottomSheetModal` dengan tumpukan tampilan internal): daftar arsip terverifikasi + paginasi, detail (`MemoryDetailView`: ringkasan, keputusan, kutipan bukti, Journey Lite), dan untuk admin/creator tab "Perlu Ditinjau" → `MemoryReviewView` (sunting butir, hapus Journey Lite, setujui/setujui dengan suntingan, tolak dengan alasan). Kode: `mobile/src/api/memory.ts`, `mobile/src/components/memory/`.
- Memakai endpoint backend yang sudah ada (tanpa perubahan backend). Produksi masih `MEMORY_WORKER_ENABLED=false`, jadi arsip kosong sampai worker diaktifkan (urutan: lihat `docs/domains/AI_MEMORY.md`).
- **Whitelist & hapus (12 Okt 2026, di `dev`, belum dideploy):** tombol "Memori" hanya tampil bila `memory_enabled` dari server bernilai true (env `MEMORY_ENABLED_GROUPS`, lihat `docs/domains/AI_MEMORY.md`). Admin/creator dapat menghapus memori (di tampilan detail) dan draf ("Hapus draf" di tampilan review). Backend: `store/memory_gate.go`, `store/memory_store_delete.go`, `DELETE /api/memories/{id}` dan `DELETE /api/memory/drafts/{id}`.
- **Akhiri topik dari mobile (13 Okt 2026):** `SubGroupListModal` kini punya tombol "Akhiri Topik Sekarang" (admin/creator, topik aktif, dengan konfirmasi) yang memanggil `POST /api/groups/{id}/subgroups/{subId}/expire` (`subgroupsApi.expireSubGroup`). Sebelumnya hanya web yang bisa; ini memicu pembuatan job AI Memory bila grup masuk `MEMORY_ENABLED_GROUPS`.
- **Perpanjang masa aktif topik (24 Okt 2026, build 1.41.0/72):** `SubGroupListModal` punya tombol "Perpanjang Masa Aktif" untuk pembuat forum pada topik aktif; dialog menawarkan +1 sampai +3 hari sesuai sisa jatah 30 hari (`extendChoices` di `utils/entitlement.ts`), memanggil `subgroupsApi.extendSubGroup`. Tombol tampil juga untuk akun Free (klien tidak tahu paket); server menolak dengan pesan "hanya untuk paket Pro". Terbukti di HP (Pro diterima, Free ditolak, hitung mundur 7 menjadi 10 hari). Belum diuji di HP: batas 30 hari, iOS.
- **Penguncian topik saat diakhiri (13 Okt 2026):** server sudah menolak kirim lewat WebSocket begitu `expires_at` terlewat (gerbang fail-closed); `ForwardMessage` kini juga menolak topik tujuan yang sudah berakhir (`ErrTargetRoomExpired`, HTTP 403, semua-atau-tidak-sama-sekali). Mobile `ChatScreen`: banner dan input terkunci seketika saat ack error / pesan `ERROR:` "kedaluwarsa" diterima, dan detail topik aktif disegarkan tiap 30 dtk agar penguncian oleh admin terlihat tanpa harus mencoba mengirim. Catatan: event `subgroup_expired` disiarkan ke ruang grup INDUK, bukan ruang topik, sehingga anggota yang sedang di dalam topik tidak menerimanya; itu sebabnya dipakai ack dan polling.
- **Daftar arsip lebih informatif + perbaikan kontrak (13 Okt 2026):** judul baris = nama topik forum (14 Okt 2026: sebelumnya kalimat pertama ringkasan AI, dibalik karena bug judul "Forum Diskusi" sudah diperbaiki), ringkasan AI dua baris di bawahnya, titik "Baru" untuk memori belum dibaca (`has_viewed`), penyetuju (`approved_by_name`, kini diisi backend dari anggota grup) dan lencana "Disunting". Bug yang ikut diperbaiki: `decisions_count` (bukan `decision_count`), `artifact_count` tidak ada di respons draf, dan **judul selalu "Forum Diskusi"**: `ForumContextSource` memanggil `GetGroupDetails(topikID, "")` yang untuk subgrup selalu ditolak gerbang keanggotaan induk (`ErrUnauthorizedGroup`) lalu jatuh ke judul cadangan. Perbaikan: `GroupStore.GetGroupSummary` (metadata tanpa pemeriksaan akses pemanggil, hanya internal) dipakai di `GetContextMeta`, `GetMessages`, dan `GetAuthorizedViewers`; efek samping positif: pemeriksaan tenant di dua fungsi terakhir kini benar-benar berlaku untuk subgrup.
- Belum ada: notifikasi push mobile untuk draf siap ditinjau (backend `NotifyMemoryEvent` baru Web Push), lompat ke pesan asal dari kutipan bukti.

### Bubble Forum, Tahap 1 (13 Oktober 2026) — kode selesai, belum diuji di perangkat
- [x] **Bubble Forum di beranda** (`components/forum/ForumBubble.tsx`, di atas FAB obrolan di `RecentChatsScreen`): membuka sheet "Buat forum baru". Grup yang bisa dipilih hanya yang user kelola (admin/creator) lewat `ForumGroupPicker`; satu grup langsung dipakai. Anggota biasa melihat pesan "Hanya admin grup yang bisa membuat forum" + jalur "Buat grup baru"; tanpa grup, langsung "Buat grup baru". Setelah grup dibuat (`NewGroup` param `thenCreateForum`, sinyal `services/forumCreateIntent.ts`), beranda membuka form forum untuk grup itu. Setelah forum terbuat, user langsung masuk ke chat topik. `CreateSubGroupModal` kini punya prop `showMemoryHint` (keterangan AI Memory, tampil bila `memory_enabled` dari server).
- Tanpa perubahan backend. Multi-tenant: daftar grup dari percakapan user (server memfilter tenant), klien tidak mengirim tenant.
- **Berikutnya:** Tahap 2 "Forum saya" (Aktif/Tidak aktif, filter Semua/Admin/Anggota, ikon peran) + endpoint agregat backend; Tahap 3 buka whitelist. Rencana lengkap: `docs/plans/backlog/FORUM_BUBBLE.md`.

### Bubble Forum, Tahap 2 (13 Oktober 2026) — "Forum saya", kode selesai, belum diuji di perangkat, backend belum dideploy
- [x] **Endpoint `GET /api/forums/mine`** (JWT): forum tempat user menjadi anggota topik, aktif dan berakhir. Respons `{success, forums[]}` dengan `my_role` per topik, `is_active` (ditentukan server dari status + `expires_at`), `parent_title`, `member_count`, `remaining_seconds`, `has_approved_memory`. Kode: `store/sql_group_store_forums.go` (`GetUserForumsWithContext`), `group.ForumService.GetUserForums`, `api.GroupHandler.GetMyForums`, rute di `app/router.go`. Maks 300 baris; aktif lebih dulu.
- **Multi-tenant:** forum dan grup induk wajib satu tenant dengan request (tenant dari `context`, tenant `default` memakai tenant asli user seperti daftar obrolan); keanggotaan dicek di topik DAN grup induk. Tes `store/user_forums_test.go` mencakup lintas tenant (ID user dicampur), mantan anggota grup induk, dan bendera memori. Tes dijalankan di SQLite; varian Postgres belum dijalankan (butuh DSN pgtest).
- [x] **Mobile:** `MyForumsView` (Aktif / Tidak aktif, filter Semua / Admin / Anggota dengan creator digabung ke Admin, ikon peran: bintang terisi = pembuat, bintang garis = admin, anggota tanpa ikon), cache per akun + penyegaran latar, pintas "Memori" untuk topik berakhir yang memorinya sudah disetujui (membuka `MemoryArchiveModal`). Pilihan "Forum saya" di sheet `ForumBubble`.
- **Perlu deploy backend** (`ssh wuzz-vps ./deploy-chat.sh`, setelah merge ke `main`) sebelum "Forum saya" berfungsi; tanpa itu daftar menampilkan "Gagal memuat forum".
- **Perbaikan setelah uji HP (13-14 Okt 2026):** pemilih grup Bubble Forum membaca peran dari field `role` (daftar obrolan server mengirim `role`, bukan `my_role`); warna bubble disamakan dengan FAB obrolan; tombol "Memori" di "Forum saya" kini langsung membuka detail memori topik itu (`MemoryArchiveModal` prop `initialForumId`; bila memorinya tak ada di halaman pertama, tetap di daftar arsip). Diamati: tombol kembali dari chat topik jatuh ke chat grup induk, bukan ke beranda (perilaku navigasi topik yang lama; belum diubah).
- **Dialog hapus memori (14 Okt 2026):** teks diperjelas (nama topik, berlaku untuk semua anggota grup, ringkasan/keputusan/bukti ikut hilang, percakapan topik tidak terhapus, tidak bisa dibatalkan). Tombol "Hapus Memori" hanya untuk admin/creator GRUP INDUK (mobile `canDelete={isAdmin}`, backend `authorizeDelete`).
- **Belum teruji di perangkat:** pesan "Hanya admin grup yang bisa membuat forum" untuk anggota biasa dan jalur "Buat grup baru" untuk akun tanpa grup (akun uji utama admin/creator di semua grupnya; butuh akun non-admin dengan APK baru), serta filter Admin/Anggota dengan lebih dari satu forum.
- **Tombol kembali topik dari Bubble Forum (14 Okt 2026):** rute `Chat` punya param `fromForumBubble`; `ChatScreen` prop `backToOrigin` membuat panah kembali di header topik langsung `onBack()` (kembali ke beranda) alih-alih ke chat grup induk. Berlaku untuk topik yang dibuka dari "Forum saya" dan topik yang baru dibuat lewat bubble. Jalur lain (Info Grup, daftar forum, chat grup) tidak berubah: panah header tetap ke grup induk; ketuk judul/breadcrumb topik tetap ke grup induk. Belum diuji di perangkat.

### Kirim Video di Chat, Tahap 1-2 (16 Oktober 2026) — kode selesai di `dev`, belum diuji di perangkat, backend belum dideploy
- Rencana lengkap: `docs/plans/backlog/VIDEO_MESSAGE_R2.md`. Keputusan: video ke **Cloudflare R2**, unggah **langsung dari HP** lewat URL presigned, **tanpa fallback upload lewat VPS** (gagal = galat + coba lagi), batas **60 detik / 25 MB**, retensi media tetap 1 hari.
- **Backend (Tahap 1):** driver `r2` (`storage/r2_storage.go`, penanda tangan SigV4 buatan sendiri diuji dengan vektor resmi AWS), fail-closed bila env R2 kurang, `/api/media/upload` mengembalikan 410 untuk driver R2, `?purpose=video` pada `signed-upload-url` (ekstensi mp4/mov/m4v/webm, batas `MAX_VIDEO_UPLOAD_MB`, `file_size` dan `thumb_size` wajib; `Content-Length` ikut ditandatangani), `/api/config` menyajikan `max_video_size_mb` dan `max_video_duration_seconds`. Thumbnail tidak disimpan di database: kuncinya diturunkan dari kunci video (`<uuid>.mp4` menjadi `<uuid>.thumb.jpg`), `PurgeWorker` menghapusnya bersama video.
- **Mobile (Tahap 2):** `services/videoPrep.ts` (validasi durasi, kompres `react-native-compressor`, coba ulang dengan bitrate rendah bila > 25 MB, thumbnail `expo-video-thumbnails` ≤ 512 KB), `mediaApi.uploadVideo` (unggah berbasis berkas dengan progres, bukan memuat ke memori), pilihan "Video" (rekam) dan galeri foto+video di lembar Lampirkan, banner "Menyiapkan video…" dan progres unggah di `ChatInputBar`. **Fallback VPS dihapus** dari `mediaApi.uploadMedia` (semua jenis media). Dependensi baru: `expo-video`, `expo-video-thumbnails`, `react-native-compressor` (modul native: **butuh build APK baru**).
- **Dampak dev lokal:** driver `local` tidak mendukung signed upload, jadi unggah media dari app tidak jalan di server lokal tanpa Supabase/R2.
- **Tahap 3 (tampilan dan pemutaran, 16 Okt 2026):** `VideoMessageCard` (thumbnail dari URL turunan `<kunci>.thumb.jpg`, tombol putar, ukuran berkas; video tidak dimuat sampai diketuk), `VideoPlayerModal` (expo-video, layar penuh, pemutar dibuat hanya saat modal terbuka), `utils/videoMedia.ts` (`isVideoMessage` memprioritaskan `media_type` agar `.webm` audio tidak dianggap video). Video penerima di-cache lokal dan di-ACK saat pertama dibuka. Galeri media menampilkan thumbnail video dan membuka pemutar. Teks "🎥 Video" di kutipan balasan, daftar obrolan, dan dialog teruskan (snippet backend dan notifikasi latar belakang sudah ada sebelumnya). Durasi tidak ditampilkan di bubble (tidak disimpan di server). Pesan video yang baru kita kirim memakai pratinjau lokal (`local_thumb_uri`). Kompilasi Android (`:app:compileDebugKotlin`) lolos dengan modul baru.
- **Belum ada (Tahap 4):** sisi web.
- **Uji di produksi (16 Okt 2026, sebagian):** R2 siap (bucket `wuzzchat`, domain publik `media.wuzzhub.id`, CORS untuk `https://chat.wuzzhub.id`, Cache Rule **Bypass cache** untuk hostname itu supaya video yang dihapus tidak tersisa di CDN). `go run ./cmd/r2check` (mode langsung) lulus semua terhadap R2 nyata: tanda tangan SigV4 diterima, ukuran dan `Content-Type` yang berbeda dari tiket ditolak 403, baca publik + Range 206, CORS dan preflight, hapus. Backend dideploy dari `main` (`0dfa5bb`), `STORAGE_DRIVER=r2`, `/api/config` memuat batas video. Dicatat: env VPS sempat salah (`R2_ACCOUNT_ID` tanpa `=` langsung, dan `R2_TOKEN_VALUE` yang tidak dipakai kode ikut tersimpan; yang terakhir dihapus).
- **Uji di HP (RMX3506, APK 1.37.0/63, akun `mhdarifsetiawan`, grup uji 1 anggota):** video 70 dtk ditolak ("Video terlalu panjang. Durasi maksimal 60 detik."); video 6 dtk 2,3 MB dikompres menjadi 1,5 MB dengan thumbnail dan durasi; terkirim (bubble dengan thumbnail, tombol putar, chip ukuran, centang); pemutar layar penuh berjalan; daftar obrolan menampilkan "Anda: 🎥 Video". Dari laptop: objek `<uuid>.mp4` (1.532.037 byte, H.264+AAC 1280x720 6 dtk) dan `<uuid>.thumb.jpg` ada di `media.wuzzhub.id`, `Content-Type` benar, Range 206, `cf-cache-status: DYNAMIC`.
- **Belum diuji:** pemutaran dari R2 oleh penerima tanpa salinan lokal (pemutaran di HP pengirim memakai salinan lokal), opsi "Video" (rekam kamera), video besar yang butuh kompresi agresif, unggah terputus di tengah (harus galat + coba lagi tanpa fallback), penghapusan video dan thumbnail oleh `PurgeWorker` (objek uji dihapus ±1 hari setelah pengiriman), dan seluruh sisi web (ditunda; fokus mobile). Jangan memakai "Bersihkan Cache" di Pengaturan untuk menguji jalur jarak jauh: itu tidak menghapus "Media Chat Tersimpan" (salinan lokal permanen) dan foto lama yang sudah kedaluwarsa di server tidak bisa dipulihkan.

- **Perapian penyimpanan video (16 Okt 2026, di `dev`, belum dideploy):** (1) kunci video R2 berawalan `video/` (`storage.VideoKeyPrefix`; thumbnail mewarisi) agar lifecycle rule R2 untuk awalan `video/` bisa menjadi jaring pengaman berkas yatim tanpa menyentuh avatar/Feed; `r2check` menambah pemeriksaan awalan. (2) `PurgeWorker` kini memasukkan berkas yang gagal dihapus ke `media_purge_queue` (`MediaPurgeQueue.Enqueue`, dicoba ulang dengan jeda 1, 2, 4... jam, maks 10 kali) alih-alih membiarkannya yatim; galat hapus thumbnail ikut dihitung; bila antrean gagal pesan tidak ditandai `expired`. Tes: `purge_retry_test.go`, `TestR2Storage_VideoKeysUseVideoPrefix`. Jalur PostgreSQL untuk `Enqueue` memakai sintaks `ON CONFLICT DO NOTHING` yang sama dengan penghapus akun, belum dijalankan di Postgres uji. **Perlu setelah deploy:** pasang lifecycle rule `video/` (hapus setelah 3 hari) di dashboard R2.
- **Video penerima diunduh sekali (16 Okt 2026, di `dev`, belum dibuild/diuji di HP):** sebelumnya mengetuk video memutarnya dari R2 sekaligus mengunduh seluruh berkasnya ke cache lokal (data seluler terpakai dua kali). Kini ketukan pertama (belum ada salinan lokal) mengunduh SEKALI dengan progres di kartu (ikon panah bawah, lalu lingkaran persen), menyimpannya ke cache persisten, lalu memutar berkas lokal; ACK dikirim setelah tersimpan. `mediaCache.downloadToCache`: ditulis ke `.part` dan dipindah ke nama akhir hanya bila status 200 dan ukuran sama dengan `file_size` pesan, jadi unduhan terputus atau jawaban galat (404 berkas kedaluwarsa) tidak pernah tersimpan sebagai media rusak; dua ketukan bersamaan berbagi satu unduhan; galat: "Video Kedaluwarsa" (404/403/410) atau "Gagal Mengunduh Video" (ketuk lagi untuk mencoba). Pengirim dan video yang sudah tersimpan langsung diputar lokal. Galeri media masih memutar dari jaringan tanpa menyimpan (tidak ada unduhan ganda). Tes: `scripts/test/video-download.test.js` (7 skenario; harness mendapat tiruan `expo-file-system/legacy`), `npm run test:unit` 29/29, `npx tsc --noEmit` bersih. **Catatan uji:** jalur unduh hanya bisa diuji oleh penerima tanpa salinan lokal (perangkat/akun lain); "Bersihkan Cache Pesan/Gambar" tidak menghapus "Media Chat Tersimpan". Berkas `.part` sisa karena aplikasi dimatikan paksa saat mengunduh dihapus pada unduhan berikutnya untuk pesan yang sama, tetapi belum ada pembersih untuk pesan yang tak pernah dibuka lagi.
- **Perbaikan thumbnail video (16 Okt 2026, ditemukan saat uji HP, di `dev`, belum dibuild):** bubble video milik pengirim menjadi kotak gelap setelah chat dibuka ulang, dan penerima akan kehilangan thumbnail begitu video selesai diunduh. Penyebab ganda: (1) `MessageContext.appendMessage` mempertahankan `media_url` LOKAL pesan optimistik saat jawaban server tiba, padahal thumbnail diturunkan dari URL jarak jauh; (2) kartu video menurunkan thumbnail dari `effectiveMediaUrl`, yang berubah menjadi path lokal setelah berkas ter-cache. Perbaikan: `utils/optimisticMerge.ts` (video memakai `media_url` server dan mempertahankan `local_thumb_uri`; gambar/audio tetap seperti semula) dan `VideoMessageCard` menerima `remoteUrl={message.media_url}` untuk menurunkan thumbnail. Tes: `scripts/test/optimistic-merge.test.js`; `npm run test:unit` 30/30; `tsc` bersih. Pesan video yang sudah tersimpan dengan `media_url` lokal (sebelum perbaikan) tetap tanpa thumbnail sampai kedaluwarsa.
### Hapus untuk Saya: cache pesan lokal (17 Oktober 2026) — di `dev`, diuji buka ulang pada APK 1.38.0/64

- Ditemukan dua jalur penyebab pesan terhapus muncul sesaat ketika chat dibuka: `ChatScreen.handleDeleteMessage` hanya menyaring memori tanpa memanggil penghapus SQLite, dan rekonsiliasi riwayat hanya melakukan UPSERT sehingga baris yang hilang dari server tertinggal di disk.
- Setelah REST hapus berhasil, mobile memanggil `removeMessage` (untuk saya) atau `updateMessage` (placeholder untuk semua). Kegagalan REST tetap mengembalikan tampilan optimistik. `saveStoredMessages` menerima jendela riwayat otoritatif opsional: hapus baris yang tidak ada dalam jendela tersebut dan simpan hasil rekonsiliasi dalam satu transaksi; halaman lebih lama dipertahankan, riwayat kosong membersihkan pesan terkonfirmasi. Antrean debounce pembaruan ikut membuang pesan yang dihapus oleh rekonsiliasi. Pagination/pembaruan biasa tidak melakukan penghapusan ini.
- Regresi `sqlite-storage.test.js`: pembersihan baris di luar hidrasi 50 pesan, cold start setelah pembersihan, riwayat kosong, isolasi akun/room, pembaruan satu pesan, dan pemulihan tanda tangan baris. `npm run test:unit`: 30/30; `npx tsc --noEmit`: lulus. Frontend `npm run build` dan backend `go test -v ./...` lulus di luar sandbox (uji live yang membutuhkan kredensial tetap dilewati).
- HP RMX3506 terhubung dan chat Semantic dibuka. APK terpasang masih 1.37.0/63 (rilis, `run-as` ditolak Android), jadi database privat tidak dibaca dan perbaikan belum diverifikasi lewat APK di perangkat. Tidak menghapus pesan pengguna selama investigasi. Cache lama dibersihkan saat riwayat server berikutnya direkonsiliasi; baris di luar jendela server tidak dapat disimpulkan terhapus.

- **Verifikasi APK baru di HP (17 Okt 2026):** RMX3506 terpasang 1.38.0/64. Chat Semantic dibuka, lalu aplikasi dimatikan paksa dan dibuka lagi dua kali. Rekaman pembukaan 10 dan 8 detik diperiksa (termasuk sampel 12 fps di awal pembukaan pertama): pesan gambar tambahan yang sebelumnya muncul di bagian terbaru tidak terlihat muncul lalu hilang; tampilan pesan stabil setelah hidrasi. Tidak mengirim atau menghapus pesan pengguna; alur penghapusan pesan baru belum diuji langsung. Verifikasi ini bersifat pengamatan UI, bukan pembacaan database privat APK rilis.

- **Uji kirim-hapus nyata atas izin pengguna (17 Okt 2026, RMX3506, APK 1.38.0/64):** kirim gambar uji biru ke Semantic (20:48 WIB, centang terkirim), pilih **Hapus untuk Saya**: bubble hilang; setelah force-stop, mulai ulang aplikasi, dan buka chat sambil direkam 8 detik, gambar tidak muncul kembali. Kirim gambar uji ungu kedua (20:50 WIB, centang terkirim), pilih **Hapus untuk Semua Orang** saat dialog masih menunjukkan sisa waktu 50 detik: bubble berubah menjadi **Pesan ini telah dihapus**; setelah force-stop dan buka chat ulang sambil direkam 8 detik, placeholder bertahan dan gambar tidak terlihat muncul kembali. Kedua rekaman diperiksa lewat sampel 4 fps. Hanya dua pesan uji baru yang dihapus; pesan pengguna sebelumnya tidak disentuh. Pengamatan dilakukan di HP pengirim; tampilan perangkat Semantic belum diverifikasi. Tidak ada perubahan kode tambahan.

### Video galeri memakai cache yang sama dengan bubble (17 Oktober 2026)

- `ChatMediaGalleryModal` memakai `mediaCache.downloadToCache` untuk video yang belum tersimpan: progres persen di thumbnail, validasi unduhan lengkap memakai `file_size`, lalu putar lokal. Salinan lokal dan pekerjaan unduhan dibagi dengan bubble; tidak ada fallback streaming ketika unduh gagal.
- ACK video penerima dikirim hanya setelah berkas lokal tersedia. Galat membedakan kedaluwarsa dan kegagalan jaringan; ketuk ulang untuk mencoba lagi. Pengaman ketukan ganda dan permintaan usang mencegah pemutar muncul setelah galeri ditutup atau akun/room berubah. Transfer yang sudah berjalan boleh selesai ke cache setelah galeri ditutup.
- Pemeriksaan: mobile `npm run test:unit` 30/30 berkas lulus (termasuk tujuh skenario unduh video), `npx tsc --noEmit` lulus; frontend `npm run build` lulus di luar sandbox (percobaan sandbox gagal membaca keluaran TypeScript); backend `go test -v ./...` lulus. Belum dibuild atau diuji langsung di HP untuk perubahan galeri ini. Thumbnail persisten dan deduplikasi ACK lintas pembukaan tetap backlog terpisah.

### Penyatuan cache lampiran & penanganan kegagalan (17 Oktober 2026)

- Gambar chat memakai `CachedChatImage` di bubble dan galeri: otomatis unduh ke salinan persisten, baru decode lokal. Voice note/video diunduh saat diputar; dokumen saat diketuk lalu dibagikan sebagai berkas dengan `expo-sharing`. Tidak ada pemutar/penampil remote yang bersamaan mengunduh salinan kedua. Avatar, Feed dan thumbnail video tetap memakai jalur sebelumnya.
- `mediaCache` menjadi satu pengunduh file native: pekerjaan/progres bersama, 3 transfer + 48 antrean, timeout idle 45 dtk/total 10 menit, hard cap 100 MiB, pemeriksaan ruang kosong (cadangan 8 MiB), `.part` + HTTP/ukuran/Content-Length lalu pindah nama; salinan pengirim juga divalidasi. Berkas yang gagal tidak diregister; ketuk untuk mencoba lagi, tanpa loop retry otomatis. URL awal dibatasi ke penyimpanan yang didukung, tanpa bearer; URI lokal dari pesan tidak bisa membuka berkas privat lain. Sumber picker/recorder memerlukan pendaftaran dari handler kirim.
- Pembatalan: unmount melepas pelanggan; pelanggan terakhir membatalkan transfer/antrean. Keluar sesi membatalkan pekerjaan lama dan membersihkan indeks memori, mempertahankan media lengkap. Sisa `.part` dari proses mati dibersihkan pada transfer pertama. Cache memori/pencatatan ACK dibatasi.
- ACK terpusat (`mediaReceipt.ts`) hanya bila salinan lokal lengkap tersedia; deduplikasi pekerjaan/sukses per akun dalam sesi, retry setelah gagal, lewati status `downloaded`, pengirim dan grup/forum (ACK no-op). Voice note tidak lagi ACK saat mount. `audioManager` menjaga audio dari ketukan terakhir menang meski transfer sebelumnya selesai belakangan; tampilan lama tidak memutar setelah unmount.
- Keputusan ini menukar waktu tunggu pemutaran pertama dan ruang lokal dengan salinan offline yang tidak bergantung pada retensi server. Tidak menambah E2EE/enkripsi media atau hash konten tepercaya. Batas keamanan, sumber resmi dan kebijakan lengkap: `docs/SECURITY_AND_PERFORMANCE.md`, `docs/context/MOBILE.md`, `docs/MOBILE_INTEGRATION_GUIDE.md`.
- Verifikasi: `npm run test:unit` 33/33 berkas lulus, termasuk 17 skenario baru ketahanan/keamanan cache, tes ACK dan urutan pemutaran audio; `npx tsc --noEmit` lulus; `:app:compileDebugKotlin` dengan `expo-sharing` lulus; frontend `npm run build` dan backend `go test -v ./...` lulus. Build frontend/kompilasi native dilakukan di luar sandbox karena akses tool/cache dibatasi. Belum dibuild APK rilis atau diuji langsung di HP/iOS untuk perubahan ini; modul `expo-sharing` memerlukan APK baru.

- **Pemeriksaan APK pengguna di HP (17 Okt 2026, RMX3506, 1.38.0/65):** `lastUpdateTime` 22:05:07; `SharingFileProvider` terdaftar. Aplikasi membuka beranda tanpa crash/galat React Native yang teramati. Video 733 KB di Semantic diputar dari bubble dan galeri; dibuka ulang dari bubble ketika Wi-Fi/data dimatikan, `Active default network: none`, frame video tetap tampil. Empat gambar di galeri Tester WuzzChat tampil; satu dibuka fullscreen saat offline dengan status jaringan default `none`. Wi-Fi dan data seluler dipulihkan ke nilai awal `1`.
- **Batas uji HP:** beberapa gambar lama di Semantic menampilkan kegagalan unduh; pengguna menjelaskan kemungkinan berkas memang sudah hilang. Tidak disimpulkan sebagai regresi maupun dibuktikan respons 404. Belum menguji unduhan baru pada penerima tanpa cache, interupsi/retry transfer nyata, voice note baru, dan berbagi dokumen (tab Dokumen di dua galeri yang diperiksa kosong). Tidak mengirim/menghapus pesan, membagikan berkas, membersihkan cache, atau membaca database privat aplikasi. Tidak ada perubahan kode. Log native memuat PiP tidak didukung Activity, sementara pemutaran fullscreen tetap bekerja; konfigurasi PiP belum diubah. Bukti tangkapan layar disimpan sementara di `/tmp/wuzz-media-*.png`.

- **Uji media baru dari Semantic (17 Okt 2026, RMX3506, APK 1.38.0/65, sekitar 22:43–22:50 WIB):** tiga pesan baru terlihat belum dibuka di beranda (badge 3). Gambar 22:43 tampil otomatis ketika chat dibuka. Video 22:42 berukuran 2,7 MB masih berikon unduh. Voice note 22:43 baru diputar sesudah video, indikator 0:01/0:07 dan Android AudioTrack pada PID 11784 berstatus `started`; di galeri berkas audio tercatat 121,4 KB.
- **Kegagalan awal transfer & retry nyata:** data seluler dimatikan, video diketuk lalu Wi-Fi diputus 150 ms kemudian. Rekaman diperiksa 10 fps: progres yang tertangkap masih 0% (belum membuktikan pemutusan setelah sejumlah byte diterima); native mencatat `Software caused connection abort`, UI menampilkan "Gagal Mengunduh Video". Setelah koneksi kembali `VALIDATED`, tutup dialog dan ketuk ulang: video berhasil diunduh serta diputar. Pengujian berkas terpotong setelah progres nonzero masih mengandalkan unit test; tidak menghapus cache untuk memaksakan uji.
- **Persistensi dan offline:** aplikasi di-force-stop lalu dimulai ulang (PID baru 24740; startup dilakukan online). Setelah jaringan dimatikan, chat dibuka ulang: gambar tampil dan dapat dibuka fullscreen, video diputar, voice note diputar. Percobaan ulang voice note dan video galeri dilakukan setelah `Active default network: none` dipastikan sebelum ketukan. Video galeri benar-benar diputar; pemeriksaan lanjutan menemukan voice note replay hanya mengubah UI tanpa memulai AudioTrack lagi (lihat perbaikan di bawah). Galeri memuat gambar/video baru dan video yang sama berhasil diputar offline melalui galeri. Ini memverifikasi pembacaan salinan persisten setelah restart proses, bukan pengujian seluruh bootstrap aplikasi dalam keadaan offline.
- **Integrasi berbagi:** voice note muncul di tab Dokumen (1). Tombol berbagi membuka share sheet Android dengan berkas lokal `.m4a`; pemilih dibatalkan tanpa memilih aplikasi/penerima. Dokumen PDF/Office belum diuji. Catatan UI kecil pada APK 65: selama share sheet terbuka, label di belakangnya masih "Mengunduh 0%" walau berkas sudah tersedia; berbagi memakai berkas lokal dan tidak terblokir. Label diperbaiki di kode pada akhir sesi (lihat di bawah).
- Wi-Fi dan data seluler dipulihkan ke nilai awal `1`. Tidak mengirim/menghapus pesan atau menghapus cache/media pengguna. Rekaman pengujian dipindahkan ke `/tmp/wuzz-new-*.mp4` dan salinan rekaman/dump sementara yang dibuat untuk uji dibersihkan dari HP; screenshot bukti di `/tmp/wuzz-new-*.png`. Langkah perangkat di atas dilakukan pada APK 65; perbaikan kode setelah temuan uji dijelaskan di bawah. Tidak mengukur jumlah request R2/ACK secara langsung atau membaca database privat APK rilis.

- **Temuan replay voice note & perbaikan kode (17 Okt 2026):** voice note pertama benar-benar diputar (termasuk sekali sesudah restart proses). Pada ketukan replay setelah selesai, UI menjadi jeda/0:00 tetapi log Android PID 24740 hanya meminta audio focus tanpa memulai kembali AudioTrack 13063, yang telah berhenti. Penyebab: posisi native masih di akhir sementara UI direset ke 0; `player.play()` tidak memundurkan audio. `services/audioPlayback.ts` (`playOrReplayAudio`) kini menunggu `seekTo(0)` saat `didJustFinish` atau posisi native >= durasi, lalu memeriksa ulang intent/unmount sebelum `play()`. Pause/resume biasa mempertahankan posisi. Dipakai `AudioPlayerBubble`; uji regresi `audio-playback.test.js` mencakup replay, pause/resume, urutan seek/play, pembatalan dan kegagalan seek. Dasar: [contoh Replay resmi Expo Audio](https://docs.expo.dev/versions/v57.0.0/sdk/audio/).
- **Perapian status berbagi:** `ChatMediaGalleryModal` menghapus status "Mengunduh" begitu berkas lokal tersedia, sebelum membuka pemilih berbagi, sehingga latar tidak lagi tertulis 0% saat share sheet sudah terbuka.
- **Validasi perbaikan:** mobile unit 34/34 berkas lulus, TypeScript lulus, frontend build lulus, backend `go test -v ./...` lulus. Kode tetap di `dev`, belum di-commit. APK 65 yang terpasang pada 22:05 belum memuat dua perbaikan akhir ini; build ulang dengan nomor versi sama terpasang 23:06 dan diverifikasi di bawah. Belum menguji seek/replay perbaikan ini di perangkat iOS.

- **Verifikasi build ulang pengguna (17 Okt 2026, 23:09–23:12 WIB):** RMX3506 tetap versi 1.38.0/65, tetapi `lastUpdateTime` berubah menjadi 23:06:55 (PID 28488). Voice note Semantic 7 detik berhasil diputar sampai selesai dan direplay berulang. Android mencatat AudioTrack 13087 dan 13095 `started` lalu `stopped`, berbeda dari kegagalan replay sebelumnya. Replay berikutnya (13103) dijeda pada UI 0:02/0:07 lalu dilanjutkan; track yang sama mencatat `started → paused → started → stopped`, tanpa rewind saat resume.
- **Replay offline terverifikasi:** Wi-Fi/data dimatikan dan `Active default network: none` dipastikan sebelum ketukan. Dua replay berikutnya menunjukkan progres 0:02/0:07 dan masing-masing AudioTrack 13111/13119 `started → stopped`. Tidak perlu unduhan baru untuk memutar ulang salinan lokal. Wi-Fi dan data dipulihkan ke nilai awal `1`.
- **Status berbagi terverifikasi:** tab Dokumen membuka share sheet Android untuk salinan lokal `.m4a`; nama/ukuran berkas tetap tampil di latar tanpa label "Mengunduh 0%". Pemilih dibatalkan tanpa membagikan berkas. Tidak ditemukan galat pada log warning/error aplikasi yang difilter selama uji. Tidak mengubah kode aplikasi/backend, mengirim/menghapus pesan, atau membersihkan cache pengguna; screenshot uji di `/tmp/wuzz-replay-*.png`, dua salinan screenshot sementara milik pengujian di HP sudah dihapus. Batas yang tersisa: iOS, PDF/Office, serta pemutusan transfer setelah progres nonzero belum diuji di perangkat; jumlah request R2/ACK belum diukur.


### Verifikasi HP Paket B — 18 Oktober 2026, sekitar 23:14–23:17 WIB

- Pengguna menyatakan backend sudah dideploy dan APK dibuild/dipasang. ADB: RMX3506, `versionName=1.39.1`, `versionCode=70`, `lastUpdateTime=2026-10-18 23:13:56`. Nomor versi sama dengan pengujian Paket A, tetapi waktu pemasangan dan tampilan baru membuktikan APK diperbarui; hash deployment VPS tidak diperiksa.
- Forum Saya memuat satu forum berakhir, “Testing Memory AI” di “Tester WuzzChat”, dengan label **Memori tersedia** dan tombol **Lihat Memori**. Ketukan membuka **Detail Memori** forum yang tepat, menampilkan ringkasan, penyetuju, dan keputusan.
- Beranda/sheet Forum tidak menampilkan badge atau bagian pekerjaan review. Tab Perlu Ditinjau di Arsip Memori menampilkan **Tidak ada draf yang perlu ditinjau**. Background/resume normal diikuti pembukaan sheet Forum berhasil. Log `ReactNativeJS:E` / `AndroidRuntime:E` sejak 23:14 tidak memuat error yang teramati.
- **Belum terverifikasi di perangkat:** badge >0, pintasan draf dan perubahan badge setelah approve/reject/delete, status processing/failed/rejected/non-whitelist, akun anggota biasa/pergantian akun/role, tema gelap, serta iOS. Bukti otomatis sebelumnya tetap berlaku, tetapi tidak menggantikan uji perangkat tersebut. Ketukan notifikasi Memori nyata warm/background/cold start dan dedup Paket A tetap ditunda pengguna; resume normal bukan pengujian notifikasi.
- Tidak membuat forum/job/draf, mengakhiri forum, menyunting/menyetujui/menolak/menghapus review, mengirim pesan, atau mengubah konfigurasi produksi. Membuka detail memakai jalur baca aplikasi biasa (yang dapat mencatat view event). Tidak deploy/build ulang atau mengubah versi. Screenshot lokal: `/tmp/wuzz-b-forums.png`, `/tmp/wuzz-b-memory-detail.png`; dump UI sementara milik pengujian di HP sudah dihapus. Catatan verifikasi ini belum di-commit/push.

### Paket C — Verifikasi bukti, 19 Oktober 2026 (lokal, belum di perangkat)

Detail/review Memori kini memiliki **Lihat Pesan Asli**: membuka forum yang sesuai, mengambil jendela history berdasarkan ID, scroll dan highlight sementara. History sumber memakai endpoint lama dengan parameter `message_id`, pemeriksaan tenant + membership forum/induk + pasangan room/message + privasi penghapusan/cutoff. Kutipan tersimpan tetap tersedia sebagai audit bila sumber tidak dapat dibaca. Tidak memberikan akses forum baru.

Mobile/web memakai jendela sementara di luar cache history terbaru, request berbatas 15 detik, cancellation dan proteksi hasil terlambat/pergantian sesi/target. Istilah pengakhiran dan lifecycle web disamakan; gate whitelist serta navigasi/notifikasi A dan badge/cache B dipertahankan. Tidak ada retry/polling otomatis tambahan.

Otomatis: backend `go test -v ./...` lulus; mobile typecheck lulus dan unit **43/43 berkas**; tes terarah web sumber/lifecycle lulus; frontend build lulus. **Belum**: uji scroll/highlight Android/iOS, browser interaktif, E2E detail/review nyata, PostgreSQL produksi. Notifikasi nyata A tetap ditunda; verifikasi HP B yang sudah tercatat tidak mencakup badge >0 dan review. Tidak membuat/mengubah data produksi, deploy, build APK/AAB, mengubah versi/env/signing, commit, merge, atau push. Pengguna perlu deploy dan build APK baru; data produksi baru untuk E2E hanya setelah instruksi khusus.

Rincian audit dan matriks tes: [Forum Completion Loop Paket C](../plans/archived/28-10-2026-backlog-selesai/FORUM_COMPLETION_LOOP.md#paket-c--implementasi-lokal-19-oktober-2026).

### Verifikasi HP Paket C — 19 Oktober 2026, sekitar 00:59–01:03 WIB

- Pengguna menyatakan backend sudah dideploy dan APK dibuild/dipasang ulang. ADB mendeteksi RMX3506, `versionName=1.39.1`, `versionCode=70`, `lastUpdateTime=2026-10-19 00:58:11`. Versi sama, tetapi waktu pemasangan dan tombol/alur sumber baru menunjukkan APK diperbarui. Hash deployment VPS tidak diperiksa; pengujian memakai backend yang diakses aplikasi biasa.
- Alur baca **Forum → Forum Saya → Lihat Memori → Detail Memori** berhasil untuk “Testing Memory AI” di “Tester WuzzChat”. Lifecycle **Memori tersedia** tetap tampil. Bukti “buat uji coba memory AI” membuka forum yang benar, menampilkan konteks dan pesan sumber yang cocok, lalu highlight biru sementara terlihat pada screenshot dan hilang sesudahnya. **Kembali ke Pesan Terbaru** menghilangkan mode konteks dan menampilkan riwayat terbaru, termasuk pesan terakhir “Coba akhiri forum nya”.
- Bukti kedua, pesan Semantic “Oke, berarti versi terbaru ini nanti di up di internal tester dulu ya?”, juga membuka sumber yang cocok. Rekaman layar menunjukkan perpindahan/pemuatan, scroll dan highlight sementara pada bubble yang benar, lalu highlight hilang. Dua ketukan berurutan pada tombol bukti diikuti satu Back kembali ke beranda; tidak teramati layar Chat ganda pada percobaan ini. Tidak mengukur jumlah request atau membuktikan seluruh kondisi race dari percobaan tunggal ini.
- Banner **Forum telah berakhir. Riwayat diskusi tetap dapat dibaca.** tampil; dump UI mengonfirmasi input teks dan rekaman suara `enabled=false` pada forum yang sudah termuat. Tidak mencoba kirim/forward/edit/hapus/reaksi di produksi. Background/resume normal saat konteks sumber kedua terbuka mempertahankan forum dan konteks. Ini bukan uji notifikasi.
- Log `ReactNativeJS:E` dan `AndroidRuntime:E` sejak 00:59 tidak memuat error aplikasi yang teramati. Rekaman/screenshot tersimpan lokal di `/tmp/wuzz-c-*`; dua video dan satu dump UI sementara yang dibuat untuk uji sudah dihapus dari HP. Aplikasi ditinggalkan di beranda.
- **Belum diuji di perangkat:** bukti dari review draf, sumber hilang/terhapus/tidak berhak, pergantian akun/tenant/role, timeout/offline/pembatalan saat respons tertunda, sumber jauh di luar history terbaru, tema gelap, iOS, serta browser web. Forum uji yang ada berisi history pendek, sehingga percobaan ini tidak membuktikan batas jendela 41 pesan pada PostgreSQL atau membandingkan perilaku endpoint dengan backend versi lama. Cakupan keamanan/timeout tersebut tetap didukung tes otomatis lokal sebelumnya, bukan dianggap lulus dari uji HP ini. Notifikasi nyata Paket A tetap ditunda; badge >0 dan review Paket B tetap belum teruji di HP.
- Tidak membuat forum/job/draf, mengirim/menghapus pesan, atau mengubah review/data bisnis produksi. Membaca detail dapat mencatat view event; membuka chat dapat memperbarui read receipt sesuai perilaku aplikasi biasa. Tidak deploy, build APK/AAB, mengubah versi/env/signing, commit, merge, atau push. Sesi ini hanya verifikasi perangkat dan dokumentasi; suite otomatis implementasi sebelumnya tidak dijalankan ulang karena tidak ada perubahan kode.

### Monetisasi forum, Fase 4 (20 Oktober 2026) — kode selesai di `dev`, belum diuji di HP, belum ada APK
- `CreateSubGroupModal` memuat `GET /api/me/entitlement` (best-effort): info "Forum aktif x dari y", opsi 1 Bulan dikunci ("Tersedia di paket Pro") dan tombol buat dinonaktifkan bila jatah habis, serta kuota ringkasan AI di keterangan AI Memory. Semua hanya tampil bila server menyatakan batas ditegakkan (`limits_enforced` / `ai.enforced`); server tetap penentu (kode `forum_limit_reached` / `duration_not_in_plan` menyegarkan jatah).
- Akhiri topik manual kini menampilkan hasil sebenarnya (`memory`: queued / quota_exceeded / not_queued) lewat `utils/entitlement.ts`. Teks netral, tanpa ajakan membayar.
- Tes: `npx tsc --noEmit` lulus, `npm run test:unit` 44/44 (termasuk `entitlement-ui.test.js`). Belum diuji di perangkat; tidak ada build APK/AAB atau perubahan versi.
- (21 Okt 2026) Forum Saya menampilkan **"Ringkasan tidak dibuat (kuota habis)"** untuk forum berakhir yang ringkasannya dilewati karena kuota (`memory_state: quota_exceeded`, semua anggota, hanya bila AI Memory aktif untuk grup). Tes: `tsc` lulus, `test:unit` 44/44. Belum diuji di HP.
