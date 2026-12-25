# P6 — API dan antarmuka web

**Status: LULUS LOKAL — 25 Desember 2026 (tes otomatis + browser dua akun fixture).** Branch `dev`, HEAD
`ae9f67c`. Dependensi P2/P3/P4 lulus lokal menurut serah terimanya. Hanya P6
dikerjakan; perubahan P0–P5 yang sudah ada dipertahankan. P7 belum dikerjakan.

Tidak ada commit, push, deploy, rilis, perubahan versi APK atau migrasi produksi.
`frontend/lib/follows.ts::FOLLOW_CONTACT_ENABLED=false` dan seluruh gate backend
checkout tetap tertutup. Gate bersama hanya dibuka dalam salinan source QA baru
di `/tmp/wuzz-follow-p6-qa`, memakai SQLite sintetis dan layanan loopback. Tidak
memakai sesi, akun, DB, env atau kredensial produksi.

## File dan perilaku

| File | Perubahan P6 |
|---|---|
| `frontend/lib/follows.ts` | Tipe P0–P4, request same-origin dengan token sesi tertangkap, abort + timeout 15 detik, 204, error/code/Retry-After, endpoint daftar tanpa parameter pemilik, cursor terkini dan dedup, korelasi room/ID offer. |
| `frontend/lib/followSnapshot.ts`, `useContactResource.ts` | Snapshot dalam memori per akun/token/target (tenant terikat sesi); cancel/revisi menolak hasil terlambat. Fokus, visibility/resume, online, reconnect, storage dan invalidasi mengambil ulang server. Blur/disconnect/lookup gagal membuang grant. Tidak menaruh grant atau daftar follow di storage persisten/teman. |
| `frontend/app/chat/FollowControls.tsx` | Follow/unfollow, follow back, cancel, review accept/decline dengan ID request, label mutual, angka/empat daftar hanya pemilik, cursor pagination, retry/error/empty state. Tiga kontrol privasi independen memakai PATCH parsial dan rollback optimistic. |
| `FollowDialog.tsx`, `follow.css` | Portal dan modal primitives/token web, dialog ARIA, fokus awal/trap Tab/Escape/restore fokus, ukuran responsif dan safe area, error panggilan yang terlihat juga tanpa room aktif. |
| `ContactProfileModal.tsx`, `ProfileModal.tsx` | Profil pengunjung hanya jumlah follower dan aksi hubungan/komunikasi. Profil sendiri membuka jumlah dan daftar pemilik serta privasi. Profil selalu mengambil data aktual; request target lama dibatalkan. |
| `Sidebar.tsx`, `StatusBar.tsx`, `ChatWindow.tsx`, `MemberListModal.tsx`, `app/u/[username]/page.tsx` | Hasil pencarian, header, pengirim pesan dan link `/u/…` menuju profil aktual; callback telepon diteruskan ke pemilik lifecycle call. `/u/…` diarahkan ke `/chat?profile=…` hanya di balik gate P6. |
| `DirectContactActions.tsx`, `page.tsx`, `MessageInput.tsx` | Clear sendiri dan revoke izin masuk terpisah, penjelasan/konfirmasi masing-masing; composer/typing dari status server. Fresh lookup sebelum kirim, draft dipertahankan bila verifikasi gagal. Penolakan ACK menghapus optimistic pending. |
| `page.tsx`, `lib/types.ts` | Konsumsi `contact_policy_changed`/`conversation_cleared`, persiapan call dari profil maupun header memakai `/api/calls/prepare`, ID offer serta penolakan policy yang cocok. Izin DM tidak diturunkan dari room/call/follow. |
| `lib/messageCache.ts`, `page.tsx` | Cutoff clear per tenant/akun/room dari timestamp server, monotonic dan tahan cold start; reader/writer menolak pesan lama. HTTP clear tidak menghapus dua kali setelah event server agar pesan lebih baru terjaga. Riwayat DM P6 memakai snapshot server penuh (jendela terakhir existing), tanpa delta/merge baris cache yang tidak ada pada hasil server. Cache hanya membantu dekripsi baris yang masih terlihat. Ini juga menutup clear saat perangkat lain offline atau event terlewat. Grup/legacy gate mati mempertahankan delta existing. |
| `frontend/next.config.ts` | `experimental.useTypeScriptCli=false` sesuai referensi lokal Next 16.3.5. Mengatasi kegagalan existing parsing `tsc --showConfig`; `npm run build` memakai compiler API dan tetap memeriksa seluruh tipe. Tidak memakai `ignoreBuildErrors`. |
| `frontend/scripts/test/follow-contact.cjs`, `follow-clear.cjs` | Kontrak API, capture sesi, late/cancel/error, cursor berganti/loop, error UI, prepare/offer; IndexedDB, watermark, late history/new arrival/cold reload serta isolasi akun/tenant. |
| `frontend/scripts/test/follow-p6-browser.mjs` | Chrome CDP dua konteks akun terisolasi, desktop 1280×900 dan mobile web 390×844, UI aktual + pemeriksaan server dan fault injection. Tidak merekam token, kunci, password atau isi frame. |
| `FOLLOW_P6_EVIDENCE/{prepare-qa,serve-qa,seed-pages}.py` | Menyalin source tanpa env/DB/key, membuka gate hanya di salinan, menjalankan backend/web/Chrome loopback dan menambah tiga follower sintetis tanpa login untuk pagination dua halaman. |

Frontend existing menggunakan label Indonesia dan belum memiliki i18n umum; P6
mengikuti label tersebut. Tidak mengubah nilai enum Inggris pada wire. Tidak ada
endpoint/payload/backend runtime, skema, E2EE, audio, monetisasi atau kuota baru.
Dua salinan OpenAPI tetap identik dan tidak diedit P6.

## Dokumen yang disinkronkan

`PROMPT.md`, `docs/PROGRESS.md`, `docs/progress/FRONTEND.md`,
`docs/PROJECT_STATE.md`, `docs/ROADMAP.md`, `docs/context/FRONTEND.md`,
`docs/domains/{USER_CONNECTIONS,PROFILE_IDENTITY,MESSAGING_CHAT,WEBRTC_CALLING}.md`,
`docs/SECURITY_AND_PERFORMANCE.md`, `docs/OPERATIONS.md`, indeks rencana aktif,
runbook/aturan produk follow, serta serah terima dan bukti P6 ini. Dokumen API,
skema dan kode backend/mobile tidak diubah oleh P6; perubahan awal P0–P5 tetap ada.

## Verifikasi otomatis

Jalankan dari root kecuali tertulis direktori lain:

```bash
cd frontend
npx tsc --noEmit
npm run build
for test in scripts/test/*.cjs; do node "$test" || exit; done
npm run test:cache
```

```bash
cd backend
go test -v ./...
```

```bash
cd mobile
npx tsc --noEmit
npm run test:unit
```

```bash
bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
cmp docs/openapi.yaml backend/internal/api/openapi.yaml
git diff --check
```

Hasil otomatis: web typecheck/build (26 halaman) PASS, 7 berkas unit web dan
9 skenario cache PASS. Backend **32 paket PASS**; PostgreSQL dilewati karena
`PG_TEST_ADMIN_DSN` tidak diisi, dan dua tes AI live dilewati karena tidak ada
kunci provider. Ini bukan pengujian PostgreSQL ulang P6. Mobile regresi typecheck
+ **68/68 berkas unit PASS**, tanpa perubahan kode mobile. Scan defensif termasuk
`go vet ./...`: **10 PASS / 1 WARN / 0 FAIL**. WARN existing nama tracked
`mobile/google-services.json`; isi tidak dibaca. `govulncheck` belum terpasang.

Log lokal sementara: `/tmp/wuzz-p6-{tsc,build,unit,cache,go,security,mobile-tsc,mobile-unit}.log`.
Build salinan gate aktif: `/tmp/wuzz-p6-qa-build.log`.

## Ulangi browser dua akun lokal

```bash
python3 docs/plans/active/FOLLOW_P6_EVIDENCE/prepare-qa.py
(cd /tmp/wuzz-follow-p6-qa/backend && go build -o qa-server .)
(cd /tmp/wuzz-follow-p6-qa/frontend && npm run build)
python3 docs/plans/active/FOLLOW_P6_EVIDENCE/serve-qa.py
node frontend/scripts/test/follow-p6-browser.mjs
fuser -k 18086/tcp 3048/tcp 9228/tcp
```

Chrome memakai profil QA terpisah di `/tmp/wuzz-p6-chrome`. Backend mendengarkan
hanya `127.0.0.1:18086`, proxy web `127.0.0.1:3048`, CDP `127.0.0.1:9228`.
Helper memakai whitelist env dan secret JWT acak khusus fixture, bukan env repo.
Password dibuat acak dalam memori browser; dua akun `p6_alpha_*`/`p6_beta_*`
adalah akun SQLite baru. Tiga baris `p6_page_*` hanya data fixture non-login.
Batas halaman fixture 2; klien tetap meminta limit 50 sesuai kontrak, server
membatasi hasil. DSN SQLite memasang busy_timeout per koneksi.

**Hasil browser: 18/18 skenario PASS**, Chrome headless dua konteks terisolasi.
[Bukti hasil](FOLLOW_P6_EVIDENCE/results.json) dan [log ringkas](FOLLOW_P6_EVIDENCE/browser-results.txt).

| Skenario | Hasil |
|---|---|
| Pencarian → profil; follower count pengunjung tanpa Following | PASS; [desktop](FOLLOW_P6_EVIDENCE/profile-desktop.png). |
| Private follow/pending, persetujuan satu arah, follow back/mutual | PASS; status diverifikasi kembali melalui API kedua akun. |
| Privasi DM/call/visibilitas independen; pending tetap pending setelah visibilitas berubah | PASS; [kontrol mobile web](FOLLOW_P6_EVIDENCE/privacy-mobile.png). |
| PATCH gagal dan rollback, fresh status gagal dan draft tetap ada | PASS dengan fault injection 503, DB tidak menerima pesan dari send yang gagal. |
| DM terenkripsi dua browser, clear/pesan baru/reload, revoke/composer | PASS; riwayat lawan tetap ada, riwayat lama pemilik tidak muncul lagi. |
| Call dari profil ketika DM ditolak; privasi berubah setelah prepare | PASS; offer ditolak dengan error terlihat dan 0 undangan masuk baru. Mikrofon browser sintetis; bukan audio dua HP. |
| Daftar pemilik dua halaman ukuran 2, dedup, Tab trap/Escape nested | PASS; tiga akun non-login ditambahkan sebagai data pagination, selain dua akun browser. |
| `/u/…` → `/chat?profile=…`, request privat lalu cancel | PASS; [profil akhir](FOLLOW_P6_EVIDENCE/desktop.png), [mobile web akhir](FOLLOW_P6_EVIDENCE/mobile.png). |
| Upaya GET Following dengan owner_id/user_id pengunjung | PASS: ditolak atau tetap milik aktor; profil pengunjung tidak punya following_count. Probe negatif ini disengaja; seluruh request daftar dari UI tidak memilih pemilik lain. |

Port 18086/3048/9228 dihentikan sesudah verifikasi. Tidak ada layanan QA yang
ditinggalkan berjalan. Screenshot berisi identitas fixture, bukan akun produksi.

## Diagnosis dan batas

- Build standar awal gagal parsing `--showConfig` seperti baseline P0–P5.
  Opsi compiler API resmi kini menjadi konfigurasi repo dan build standar lulus.
- Harness awal diperbaiki pada selector, fokus textarea sebelum Enter, penantian
  kontrol selesai menyimpan, dan readiness server. Kegagalan ini tidak dianggap
  bukti kelulusan. SQL fixture awal memakai timestamp ISO dari Python yang
  berbeda dari format binding Go/SQLite; fixture disamakan agar cursor diuji
  pada format runtime. Cursor client juga mengambil rantai aktual setelah refresh.
- Fault injection mengungkap pesan galat mutasi string diformat ulang menjadi
  pesan generik. Formatter sekarang mempertahankan teks error; unit dan browser
  menguji rollback. SQLite fixture tanpa pragma per koneksi sempat memberi 503
  sementara; grant ditutup dan tersedia retry/fokus, tidak diproyeksikan accepted.
- Bukti ini lokal: belum staging/cutover, data historis representatif, PostgreSQL
  ulang, Safari/Firefox, mobile browser fisik/keyboard OS, audio nyata tersambung,
  push web/FCM/background/layar terkunci, atau kompatibilitas APK lama/baru.
- Riwayat DM P6 mengikuti jendela penuh server existing (50 pesan pada join),
  sehingga cache yang tidak tercantum tidak dipakai untuk memperpanjang timeline.
  Jangan mengembalikan merge cache tanpa bukti visibility/cutoff server. E2EE dan
  isi pesan tetap memakai implementasi existing.
- Invalidasi server best effort tanpa outbox; refresh fokus/resume/reconnect dan
  validasi final server tetap wajib. Screenshot/fixture bukan bukti akses produksi.

## Pekerjaan tersisa dan paket berikutnya

**Berikutnya P7 setelah penugasan terpisah**; dependensi P1–P6 telah lulus lokal.
P7 mengintegrasikan P1–P6: schema/ledger readiness, pause/delta/cutover/rollback,
satu writer, proyeksi legacy dan matriks versi/perangkat/database bersama.
Gate checkout mobile/web/backend tetap tertutup; helper fixture bukan prosedur
aktivasi produksi. Tidak ada pekerjaan implementasi P7 pada sesi ini.
