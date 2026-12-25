# 📞 Domain: WebRTC Real-Time Calling (`WEBRTC_CALLING`)

## Kebijakan panggilan setelah cutover P7

Setiap panggilan baru mengikuti kebijakan penerima dan blokir. Pilihan
penerima adalah Semua Orang, Hanya Teman, Hanya Follower, atau Tidak Satupun.
`POST /api/calls/prepare` dapat menyiapkan jalur signaling ketika DM tertutup.
Guard di WebSocket memeriksa kembali offer dan mempertahankan aturan saat
recovery. APK lama yang membuka DM sebelum memanggil dapat perlu diperbarui.
[Bukti cutover dan rilis](../plans/active/FOLLOW_P7_HANDOVER.md#status-produksi-dan-rilis-android).

**Web P6 — lokal, gate tertutup (25 Desember 2026):** telepon dari header dan
semua profil kontak (termasuk pencarian dan link `/u/…`) memakai
`POST /api/calls/prepare` dengan target aktual, bukan pembukaan DM. Room hasil
prepare hanya dipakai signaling; tidak memberi hak composer. Caller menyertakan
ID offer; penolakan policy harus cocok dengan room/ID dan caller sebelum
mengakhiri ringing. Panggilan connected tetap dipertahankan. Galat prepare/offer
terlihat juga ketika profil dibuka tanpa room aktif. Tidak menambah engine audio.
[Bukti browser dua akun dan batas P6](../plans/active/FOLLOW_P6_HANDOVER.md).

Dokumen ini adalah spesifikasi definitif untuk domain **Panggilan Suara Real-Time P2P (1-on-1 Voice Calling) via WebRTC** pada Wuzz Chat.

## Privasi panggilan P4 — 25 Desember 2026, lokal dan gate tertutup

`POST /api/calls/prepare` menerima `{"target_user_id":"B"}` dan mengembalikan
`{"room_id":"dm_…"}`. `connection.CallService` dan repository SQL memvalidasi
tenant sesi, akun hidup, blokir dua arah, dan kebijakan **penerima** pada transaksi
dengan lock akun terurut P2 sebelum room. Empat aturan: `everyone`, `friends`
(mutual accepted), `followers` (caller → penerima accepted), dan `nobody`.
Pending/reverse-only tidak dihitung sebagai follower. Akun privat hanya mengatur
approval follow; DM/reply_permission dan pengaturan masuk caller tidak menentukan
izin panggilan keluar. NULL/lookup error gagal tertutup. Detail tes dan batas ada
di [serah terima P4](../plans/active/FOLLOW_P4_HANDOVER.md).

Prepare memakai room direct dua anggota yang sama dengan chat; pembuatan room
atomik meninggalkan `reply_permission=unopened` dan tidak menulis pesan/follow
atau mengundang penerima. Room existing mempertahankan izin, clear dan riwayat.
Tidak ada izin DM yang dibuka oleh offer/answer/ICE.

Setiap **offer baru**, termasuk callback dan producer `Hub.BroadcastRoom`,
memeriksa ulang kebijakan sebelum membuat/mengganti `activeCalls`, fanout lokal,
publikasi broker, atau antrean push existing. Pasangan diambil dari tipe, tenant,
dan keanggotaan room dalam DB, tidak dari pemecahan ID/cache teman. Perubahan
setelah prepare langsung memengaruhi offer berikutnya. Caller menerima
`call_reject` dengan ID offer, room dan `code=CONTACT_RESTRICTED|NOT_FOUND|
CONTACT_POLICY_UNAVAILABLE`; isinya umum, hanya ke soket pemrakarsa. Penolakan
tidak menimbulkan dering, FCM/web push, event undangan/batal, ataupun SDP pending
baru pada penerima.

Transaksi otorisasi adalah titik keputusan offer. Perubahan yang commit sebelum
pemeriksaan dipakai; mutasi serentak diserialkan lock akun. Perubahan setelah
offer diterima tidak menarik paket/pekerjaan push yang sudah dijadwalkan. Answer,
ICE, end, serta pemulihan SDP untuk sesi yang sudah diterima tetap mengikuti
identitas dan lifecycle existing; perubahan privasi tidak memutus sesi tersebut.
Tidak ada audio baru, outbox atau state sesi lintas node baru.

Wiring tetap `CallHandler.Ready=false` dan
`PrivacyCallChecker.ConfigureContactPolicy(service,false)`; belum aktivasi P4.
P7 harus mengganti gate call/DM/follow bersama setelah readiness, backfill/delta,
kompatibilitas dan rollback siap. Mobile P5 memakai prepare di CallContext untuk
semua attempt baru (profil/chat/callback), terpisah dari startDirectChat, dan
menangani call_reject berkode hanya bila ID offer/room/outgoing cocok. Reject lama
tidak menutup attempt baru atau sesi connected. Gate klien false; tes otomatis
lulus; APK QA RMX3506 + CLI membuktikan call profil saat DM ditolak dan
CONTACT_RESTRICTED sesudah policy berubah antara prepare/offer, tanpa overlay
incoming di HP. Fixture lokal saja; belum FCM/audio tersambung/background/Redis.
UI web tetap P6.
[Bukti dan batas P5](../plans/active/FOLLOW_P5_HANDOVER.md).

---

## 📋 1. Aturan Bisnis & Invarian (*Business Invariants*)

1. **P2P Audio Calling**:
   - Media audio ditransmisikan secara langsung *Peer-to-Peer* (P2P) antar-perangkat menggunakan WebRTC MediaStream tanpa melewati server utama (menjamin latensi ultra-rendah dan privasi).
2. **NAT & Firewall Traversal**:
   - Koneksi mengandalkan Google STUN server publik (`stun:stun.l.google.com:19302`) untuk pemetaan IP publik.
   - Dilengkapi fallback OpenRelay TURN server untuk menembus jaringan seluler bertipe *Symmetric NAT*.
3. **SDP Normalization & RFC Compliance**:
   - Klien seluler (Android/iOS) dan Web melakukan normalisasi atribut SDP DTLS fingerprint (`setup:actpass` pada penawar / `setup:active` pada penjawab) untuk mencegah kegagalan *handshake crypto negotiation* antar platform.
4. **Manajemen Rute Audio Seluler**:
   - Mendukung peralihan dinamis antara **Loudspeaker (Handsfree)** dan **Earpiece (Penerima Telinga)** menggunakan modul native audio.
5. **Nada Dering Prosedural**:
   - Nada panggil keluar (*ringback*) dan nada panggilan masuk (*ringtone*) dibangkitkan secara prosedural menggunakan Web Audio API / synthesizer audio lokal tanpa memerlukan aset berkas audio eksternal.
6. **Background & Cold-Start Call Push Notification (FCM v1)**:
   - Jika penerima tidak terhubung ke WebSocket (aplikasi di-background atau ditutup), backend otomatis memicu High-Priority Push Notification ke token FCM penerima (`type: "call_incoming"`).
   - Dilengkapi proteksi anti-spam (cooldown 5 detik per room), payload size guard (< 3500 bytes), serta sinyal pembatalan instan (`type: "call_cancelled"`).
7. **Multi-Device Signaling & Active Session Shielding (DEC-CALL-01 & DEC-CALL-02)**:
   - **Answer Delivery**: Event `call_answer` diteruskan ke seluruh perangkat sekunder Callee agar perangkat lain otomatis mematikan nada dering dan menutup modal panggilan masuk seketika saat panggilan dijawab di salah satu perangkat.
   - **Reject Shielding**: Ketika sesi panggilan di backend sudah berstatus `"answered"`, backend mengabaikan sinyal `call_reject` terlambat dan tidak menyebarkannya ke anggota room. Klien mobile dan web juga memproteksi status `connected` dari event `call_reject`.

---

## 📡 2. Protokol Signaling WebSocket

Signaling dijalankan melalui koneksi WebSocket yang sudah terotentikasi:

```mermaid
sequenceDiagram
    autonumber
    actor Caller as Penelepon (A)
    participant WS as WebSocket Hub (Go)
    actor Callee as Penerima (B)

    Caller->>WS: call_offer {sdp, room_id, caller_name}
    WS->>Callee: call_offer {sdp, room_id, caller_name}
    Note over Callee: Muncul IncomingCallModal & Berdering
    alt Menjawab Panggilan
        Callee->>WS: call_answer {sdp, room_id}
        WS->>Caller: call_answer {sdp, room_id}
        Note over Caller,Callee: Pertukaran ICE Candidate via WS
        Caller->>WS: ice_candidate {candidate, room_id}
        WS->>Callee: ice_candidate {candidate, room_id}
        Callee->>WS: ice_candidate {candidate, room_id}
        WS->>Caller: ice_candidate {candidate, room_id}
        Note over Caller,Callee: P2P Audio Streaming Aktif (WebRTC)
    else Menolak Panggilan
        Callee->>WS: call_reject {room_id, reason: "busy"/"declined"}
        WS->>Caller: call_reject {room_id}
    end
    Caller->>WS: call_end {room_id}
    WS->>Callee: call_end {room_id}
```

---

## 💻📱 3. Antarmuka Pengguna & Komponen (Web & Mobile)
- **Modal Panggilan Masuk**: `IncomingCallModal.tsx` dengan tema Aurora Dark Mode, avatar berkedip/pendar neon, serta tombol "Tolak" (merah) dan "Terima" (hijau).
- **Overlay Panggilan Aktif**: `ActiveCallOverlay.tsx` dengan live timer panggilan (mm:ss), toggle mute mikrofon, switch audio output, dan tombol tutup panggilan merah mengambang.

---

## 🌐 ICE/TURN & Status Media (5 Okt 2026)

1. **ICE servers dari backend**: `GET /api/calls/ice-servers` (JWT) mengembalikan STUN + TURN dengan kredensial sementara (TURN REST API: `username=<exp>:<userID>`, `credential=base64(HMAC-SHA1(TURN_SECRET, username))`, TTL `TURN_CREDENTIAL_TTL_SECONDS`, default 600). `TURN_SECRET` kosong = hanya STUN. Mobile (`fetchIceServers`, timeout 4 dtk) mengambilnya tiap panggilan dimulai/dijawab; gagal = STUN bawaan. TURN publik `openrelayproject` dihapus (tidak menghasilkan kandidat relay). Setup server: `docs/TURN_SETUP.md`.
2. **Status media jujur**: `CallSession.mediaState` (`connecting|connected|disconnected|failed`) berasal dari `RTCPeerConnection.connectionState`. Status sinyal `connected` (call_answer) hanya berarti dijawab; timer dan titik hijau baru muncul saat `mediaState==='connected'`. Bila media belum tersambung 25 dtk setelah dijawab → "Koneksi audio gagal". Belum ada ICE restart (butuh renegosiasi sinyal baru); dicatat sebagai pekerjaan lanjutan.
3. **Diagnosis**: panggilan "tersambung" tetapi sunyi = tidak ada media (diukur dari `/proc/net/dev`); WiFi dengan *client isolation* memaksa relay TURN.
4. **Skala & upgrade**: batas alokasi/bandwidth coturn, perkiraan kapasitas, pemantauan, uji beban, dan jalur upgrade (kuota -> TURN terpisah -> beberapa server -> TLS 443 -> TURN terkelola) ada di `docs/TURN_SETUP.md` bagian 6. Developer berikutnya: baca bagian itu **sebelum** jumlah pengguna naik.
5. **Pekerjaan lanjutan yang diketahui**: ICE restart (butuh renegosiasi sinyal baru yang tidak memicu `NotifyIncomingCall`/`call_busy`), pemantauan otomatis coturn. *(Foreground service mikrofon untuk panggilan saat layar mati sudah diimplementasikan dan terbukti 13 Des 2026 — lihat bagian di bawah.)*

### Foreground Service Panggilan Aktif & Cold-Start Incoming Call (13 Des 2026, *terbukti* di Realme RMX3506)
- **Android Ongoing Call Foreground Service (`com.wuzzchat.mobile.call.OngoingCallService`)**:
  - Didaftarkan melalui Expo Config Plugin `mobile/plugins/withAndroidCallForegroundService.js` (+ sumber Kotlin `mobile/plugins/android-call-service/` dan sinkronisasi lokal `mobile/android/app/src/main/java/com/wuzzchat/mobile/call/`), dengan izin `FOREGROUND_SERVICE` + `FOREGROUND_SERVICE_MICROPHONE` (izin yang tidak dipakai seperti `FOREGROUND_SERVICE_MEDIA_PLAYBACK` dan `SYSTEM_ALERT_WINDOW` tetap dihapus di `withAndroidPermissionCleanup.js`).
  - **Hardening Keamanan & Privasi**: `android:exported="false"` (IPC eksternal ditolak OS), `android:stopWithTask="true"` + `onTaskRemoved()` cleanup + `START_NOT_STICKY` (anti zombie *hot-mic*), verifikasi ulang izin `RECORD_AUDIO` di sisi native (*fail-closed*), notifikasi `VISIBILITY_PRIVATE` + `setPublicVersion` generik di lock screen, `PendingIntent.FLAG_IMMUTABLE` + validasi `sessionToken` anti stale hangup, 0 PII di `android.util.Log`, dan **tidak** mengaktifkan `setShowWhenLocked(true)` pada `MainActivity` (melindungi chat E2EE di balik layar kunci).
  - **Performa, Baterai & Audio**: `PARTIAL_WAKE_LOCK` (`setReferenceCounted(false)`, timeout pengaman 2 jam), `PROXIMITY_SCREEN_OFF_WAKE_LOCK` aktif otomatis pada mode Earpiece dan dilepas dengan `RELEASE_FLAG_WAIT_FOR_NO_PROXIMITY` pada mode Speaker/selesai, chronometer native (0 bridge call/detik), `AudioManager.MODE_IN_COMMUNICATION` pada Earpiece maupun Speaker (Android 12+ `setCommunicationDevice` memprioritaskan Bluetooth/headset kabel), serta tanpa `FLAG_KEEP_SCREEN_ON`.
  - **Catatan Play Console**: Rilis berikutnya yang memuat izin `FOREGROUND_SERVICE` + `FOREGROUND_SERVICE_MICROPHONE` wajib melengkapi formulir deklarasi Foreground Service (`microphone`) di Google Play Console sebelum promosi ke Produksi (`docs/PLAY_STORE_MIGRATION.md` bagian 2.1b).
- **Perbaikan Cold-Start Incoming Call & Stabilitas Sesi (`CallContext.tsx`, `callAudioManager.ts`, `notificationTarget.ts`, `webrtcService.ts`, `ActiveCallOverlay.tsx`)**:
  - **SDP RFC 4566 CRLF (regresi sejak `3fa080a`)**: `parseNotificationTarget()` kini mempertahankan akhiran `\r\n` (`rawNonEmpty(data.sdp)`, tanpa `.trim()`) dan `extractRawSDP()` menormalisasi line-ending ke `\r\n` + memastikan trailing `\r\n`. Sebelumnya `.trim()` membuat `setRemoteDescription` pada panggilan masuk dari notifikasi gagal dan jatuh ke SDP dummy.
  - **Urutan Cold-Start `acceptCall()`**: menjalankan `websocketClient.ensureConnected(6000)` secara paralel dengan `session.createAnswer()` (kandidat ICE penjawab ditampung `answerIceRef`), guard sesi aktif di setiap `await`, *fail-closed* bila WS gagal konek, lalu mengeksekusi urut `joinRoom` → `sendCallAnswer` → `answerIceRef.release()`.
  - **Anti Leak & Audio Hygiene**: `callAudioManager.stopAllCallTones()` memanggil `player.remove()` + `toneGeneration` guard; `endCallAudioSession()` menjalankan `stopOngoingCall()` di blok `finally` setelah `await setAudioModeAsync(...)` agar `FOR_COMMUNICATION` kembali bersih ke `FORCE_NONE`; `CallContext` me-re-assert `setNativeSpeakerphone(isSpeaker)` 1x saat transisi `mediaState === 'connected'`; otomatis *re-join* room saat WS bertransisi `non-connected → connected`; durasi dihitung dari `mediaConnectedAt` (tidak reset ke `00:00` saat media berkedip); tombol Back di `ActiveCallOverlay` tidak lagi memutus panggilan.
- **Bukti (*terbukti* 13 Des 2026 di Realme RMX3506 + log VPS read-only)**: 0 peringatan SDP > 3500 bytes di VPS; 2 panggilan cold-start dari notifikasi tersambung dalam ~1,6 detik (`verifyAudioConfig: PASS`, `underrun count: 0`, 0 `mode IN COMMUNICATION timeout`, 0 WakeLock leak, 0 zombie service, `FOR_COMMUNICATION = FORCE_NONE` pasca-panggilan, IPC `startservice` eksternal ditolak OS, tombol Back tidak memutus panggilan); `npx tsc --noEmit` 0 error & `npm run test:unit` 50/50 PASS.

### Sinyal ICE & room (penting; bug 5 Okt 2026)
- Server meneruskan `ice_candidate`/`call_*` **hanya ke anggota room yang sedang terhubung** (`Hub.BroadcastRoom`). **Penjawab baru masuk room saat menekan angkat** (`joinRoom` di `acceptCall`).
  Akibatnya kandidat ICE yang dikirim penelepon **selama telepon berdering hilang di server**. Kandidat relay TURN yang hilang membuat media gagal tersambung pada jaringan tanpa P2P (mis. WiFi dengan *client isolation*); karena waktunya acak, gejalanya **intermiten**.
- Perbaikan: `OutgoingIceBuffer` (`mobile/src/utils/iceCandidateBuffer.ts`) menahan kandidat penelepon sampai `call_answer` diterima lalu mengirim semuanya berurutan; `acceptCall` juga memberikan `earlyIceCandidatesRef` (kandidat yang tiba sebelum sesi ada) ke sesi (sebelumnya buffer itu hanya diisi, tak pernah dibaca).
- Diagnosis: aktifkan `verbose` coturn sementara. Pada panggilan sehat **kedua** username (penelepon dan penjawab) membuat `CREATE_PERMISSION ... success`; bila hanya satu sisi, sisi lain tidak menerima kandidat lawan.

### Status media: `MediaStateTracker` (5 Okt 2026)
`mobile/src/utils/mediaStateTracker.ts` (kelas murni, diuji dengan timer palsu di `media-state-tracker.test.js`) menggantikan logika timeout yang tersebar di `CallContext`:
`arm()` saat dijawab -> `connecting`; `onPeerState(raw)` memetakan `connectionState`; tidak tersambung dalam 25 dtk -> `failed`; media tersambung terlambat -> pulih ke `connected`; `reset()` per panggilan.
Perubahan status dicatat sebagai breadcrumb Crashlytics dan memicu pengambilan diagnostik (lihat `docs/CRASH_REPORTING.md` bagian 1b).

### Cara menguji panggilan antar dua HP (dan jebakannya)
Syarat: dua HP via adb di WiFi yang sama, aplikasi terbuka dan login, orang kedua mengangkat di HP penjawab. Ukur dengan `/proc/net/dev` (`wlan0`) dan log coturn `verbose` sementara
(`echo verbose >> ~/coturn/turnserver.conf`, restart, **matikan lagi**; verifikasi bagian 2 `TURN_SETUP.md`).
1. Lakukan **minimal 5 panggilan**, termasuk yang pertama setelah aplikasi dibuka, dan satu tepat setelah panggilan sebelumnya ditutup. Satu keberhasilan **tidak** membuktikan apa pun (bug sinyal ICE bersifat acak).
2. Bukti yang benar: pada **setiap** panggilan **kedua** username (penelepon dan penjawab) punya `CREATE_PERMISSION ... success` di log coturn, dan timer jalan di kedua HP.
3. Jebakan skrip uji (semuanya pernah terjadi): (a) simpan serial adb sebagai variabel terpisah, bukan string berspasi di dalam `for d in $A $B` (kata terpecah); (b) `awk` mencetak angka besar dalam notasi ilmiah/terpotong:
   pakai `printf "%.0f"`; (c) `pkill -f nama-skrip` ikut mematikan shell yang perintahnya memuat nama itu: matikan lewat PID; (d) **jangan membunuh skrip di tengah panggilan** lalu langsung memulai uji baru: panggilan lama yang masih terbuka mengacaukan hasil;
   (e) tunggu panggilan sebelumnya benar-benar ditutup sebelum menelepon lagi; (f) regex jam `\d\d:\d\d` bisa menangkap jam pesan di layar, baca teks di sekitar nama lawan bicara; (g) naikkan `screen_off_timeout` sementara dan kembalikan.

---

## 🛡️ 6. Hardening Panggilan, FCM & Pemulihan SDP Cold-Start (Batch B4, 20 Des 2026)

- **FCM Anti-Hapus Token Valid, Batas 3.5 KB & Android TTL 60 Detik (`push/fcm.go`):** error `INVALID_ARGUMENT` akibat ukuran payload (`>4096B`) tidak lagi mengembalikan `ErrSubscriptionExpired` (hanya 404/`UNREGISTERED`/token invalid yang menghapus token); `buildFCMData` memotong `sdp` / `encrypted_content` bila total data > 3.500 byte; push `call_incoming` dan `call_cancelled` menyertakan Android `ttl: "60s"`.
- **Pemulihan SDP Cold-Start (`ws/hub.go`, `ws/client.go`):** `ActiveCallState` menyimpan `OfferSDP` sementara (TTL 60 detik) dan `onJoin` mengirim ulang `call_offer` ke penerima bila SDP > 3.500 byte sebelumnya terpotong di FCM.
- **Proteksi 1-on-1, Blokir & Rate Limit Signaling (`ws/client.go`, `connection/service.go`):** `onCallSignaling` menolak grup/subgrup (`grp_*`/`sub_*`) dan dibatasi 30 sinyal/5 detik per koneksi; `PrivacyCallChecker.IsCallAllowed` memeriksa `StatusBlocked` dua arah pada **semua** akun (publik & privat) dalam 1 query `FindConnection` dan gagal-tertutup (*fail-closed*) saat error DB.
- **Pembersihan `activeCalls` & Optimasi Push (`ws/hub.go`, `push/push.go`):** disconnect perangkat terakhir pemanggil saat `ringing` langsung menghapus `activeCalls`, menyiarkan `call_end`, dan mengirim `NotifyCallCancelled`; `call_busy` ikut membersihkan `activeCalls`; `call_answer` pada panggilan yang sudah dibatalkan ditolak dengan `call_end`; `NotifyIncomingCall`/`NotifyCallCancelled` memakai 1 query `GetConversationMemberIDs`, membersihkan `lastCallPushTime` usang, dan tidak mengirim push batal ke perangkat pemanggil sendiri.
- **Hardening Klien Mobile & Anti-Regresi LiveKit (Fase 2 Batch M2, 20 Des 2026):**
  - `App.tsx` menjalankan `registerGlobals({ autoConfigureAudioSession: false })` agar LiveKit tidak membajak routing earpiece panggilan suara.
  - `callAudioManager.ts` memakai counter generasi `audioSessionGen` + opsi `skipStopFgs` dan `CallContext.startCall` men-`await cleanupCallSession({ skipStopFgs: true })` sebelum menyalakan `OngoingCallService` (mencegah race cleanup lama mematikan FGS `microphone` sehingga suara tetap jalan saat layar mati/redup).
  - Mutual exclusion antara Voice Call 1-on-1 dan Group Live ditegakkan via `services/mediaSessionGuard.ts` di `CallContext` & `LiveContext`.
  - Push panggilan >65 detik ditolak (`isIncomingCallPushStale`), ID notifikasi unik per panggilan (`call_<room>_<callId>`) + `buildNotificationResponseKey` agar panggilan ke-2 dari kontak sama tetap bisa diketuk, isolasi event WS per room aktif (`isCallEventForActiveRoom`), timeout dering 45 detik, dukungan pemulihan `OfferSDP` cold-start dari backend B4, teardown saat logout/`4001`, dan penghapusan SDP fallback palsu `0.0.0.0`.

