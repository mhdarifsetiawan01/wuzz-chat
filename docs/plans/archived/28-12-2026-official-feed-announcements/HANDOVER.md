# Handover — Official WuzzChat Announcements Tab & Admin CMS

## Instruksi Mulai Cepat (Untuk Model Pelaksana di Sesi Baru)
1. **Verifikasi Branch Wajib**: Pastikan `git branch --show-current` adalah `dev` (JANGAN pernah bekerja di `main`).
2. **Baca Rencana Lengkap**: Baca [AI_CONTEXT.md](./AI_CONTEXT.md), [IMPLEMENTATION_PLAN.md](./IMPLEMENTATION_PLAN.md), dan [DECISION_LOG.md](./DECISION_LOG.md).
3. **Eksekusi Berurutan**: Kerjakan **Task 1 → Task 9** satu per satu. Tandai progres di [IMPLEMENTATION_PROGRESS.md](./IMPLEMENTATION_PROGRESS.md) setelah tiap task selesai dan lulus checkpoint.
4. **Hentikan Sebelum Commit/Deploy**: Setelah Task 9 lulus 100%, laporkan ringkasan + bukti testing + peringatan deploy VPS/Vercel + konfirmasi `"selesai"` kepada user. **JANGAN** `git commit`, `git push`, atau deploy sebelum izin eksplisit user.

---

## Gotchas & Jebakan Penting yang Sudah Ditemukan Saat Planning

1. **TRAP #1 — `recipient_filter_test.go` di Backend Push**:
   - File `backend/internal/push/recipient_filter_test.go` memindai source code `push.go` dan akan **GAGAL** jika ada satu pun pemanggilan `GetPushSubscriptionsForRecipients(...)` yang tidak membungkus argumennya dengan `s.allowedRecipients(...)`.
   - **Wajib tulis persis**: `us.GetPushSubscriptionsForRecipients(s.allowedRecipients(batch))`.

2. **TRAP #2 — Duplikasi Pinned Post Saat Cursor Pagination (`tab=official`)**:
   - Query `ORDER BY p.is_pinned DESC, p.created_at DESC` dengan `WHERE p.created_at < $before` bisa memunculkan ulang post yang di-pin jika post pin lebih lama dari cursor.
   - **Solusi**: Saat `before` tidak kosong (`!before.IsZero()`), tambahkan `AND p.is_pinned = FALSE AND p.created_at < ?` agar pinned post hanya muncul di halaman 1!

3. **TRAP #3 — Storage Lokal Timestamp Unread di Mobile**:
   - Cek apakah `@react-native-async-storage/async-storage` terpasang di `mobile/package.json` **SEBELUM** mengimpornya! Dari audit `mobile/package.json`, paket tersebut **TIDAK** terpasang — mobile memakai `expo-sqlite` (`mobile/src/services/sqliteStorage.ts`) atau `expo-secure-store` (`mobile/src/services/secureStorage.ts`).
   - **Solusi**: Simpan `last_seen_official_at` menggunakan helper ringan di `mobile/src/services/sqliteStorage.ts` (atau tabel/key `kv`/meta lokal yang sudah ada di `sqliteStorage.ts`) — JANGAN import `@react-native-async-storage/async-storage`!

4. **TRAP #4 — Mobile Unit Test Harness (`mobile/scripts/test/run-all.js`)**:
   - Semua test unit mobile berada di `mobile/scripts/test/*.test.js` dan dijalankan via `node scripts/test/run-all.js` memakai `loadFresh(['utils/...'])` dari `./_harness`.
   - Jaga fungsi yang diuji di `mobile/src/utils/officialAnnouncement.ts` **100% pure TypeScript tanpa import React Native / Expo native** agar dapat di-load langsung oleh `_harness.js`!

5. **TRAP #5 — `AdminShell.tsx` & `adminVerifications.ts` Route Access**:
   - Cek `canAccessAdminPath` di `frontend/lib/adminVerifications.ts` saat menambah rute `/admin/announcements` agar tidak memblokir `wuzz_admin` (dan tetap memblokir `wuzz_moderator` / reviewer non-admin!).

6. **TRAP #6 — `react-native-webview` & Expo SDK 57**:
   - Saat menambah `react-native-webview`, gunakan versi yang kompatibel dengan `react-native@0.86.3` / `expo@~57.0.25`. Bila lingkungan sandbox tanpa jaringan tidak bisa menjalankan `npm install`, laporkan secara transparan ke user atau gunakan `BypassSandbox: true` khusus perintah `npm install` jika diizinkan.

7. **TRAP #7 — Kompatibilitas SQLite & PostgreSQL di `sql_repository.go`**:
   - Ingat perbedaan placeholder (`$1, $2` di Postgres vs `?` di SQLite) dan perbedaan urutan argumen di `sql_repository.go` (di SQLite `LEFT JOIN feed_likes ... l.user_id = ?` berada SEBELUM `WHERE p.tenant_id = ?`!). Selalu cek urutan argumen dengan cermat dan tulis tes SQLite!

---

## Referensi Visual (Mockup UI)
Gunakan 3 mockup retina berikut sebagai acuan desain visual (Mobile Dark Mode & Web Admin):
- `mockup/feed-resmi-android.png` — Tampilan utama tab `Resmi` Mobile (persona `WuzzChat Official`, pin & badge kategori, teks kaya bullet/bold, YouTube thumbnail facade, tombol CTA).
- `mockup/feed-resmi-alur-android.png` — Perbandingan alur tab `Terbaru` (titik unread di tab `Resmi`) & tab `Resmi` (video YouTube diputar inline + kartu komentar terkunci).
- `mockup/feed-resmi-admin-web.png` — Dashboard Web Admin `/admin/announcements` (4 template cepat, toolbar markdown, 4 pilihan media termasuk YouTube embed, live preview, dan daftar Edit/Pin/Hapus).

---

## Ringkasan Perintah Verifikasi
```bash
# Checkpoint 1 (Backend)
cd backend && go vet ./... && go test -count=1 ./internal/feed/... ./internal/push/... ./internal/api/...

# Checkpoint 2 (Web Admin)
cd frontend && node scripts/test/admin-announcements.cjs && npx tsc --noEmit && npm run build

# Checkpoint 3 (Mobile)
cd mobile && npx tsc --noEmit && npm run test:unit

# Final Gate (Task 9)
cd backend && go vet ./... && go test -count=1 ./...
bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh
```

## Status Audit & Remediasi Pasca-Implementasi (28 Des 2026)
Seluruh 9 temuan audit (1 Critical, 4 High, 4 Medium) telah diperbaiki dan diverifikasi ulang 100% PASS:
- **Security WebView YouTube:** `originWhitelist` ketat ke `youtube-nocookie.com`, `incognito`, `sharedCookiesEnabled={false}`, `thirdPartyCookiesEnabled={false}`, `domStorageEnabled={false}`, `geolocationEnabled={false}`, `allowFileAccess={false}`, `allowFileAccessFromFileURLs={false}`, `allowUniversalAccessFromFileURLs={false}`, `javaScriptCanOpenWindowsAutomatically={false}`, `mixedContentMode="never"`, tanpa bridge `onMessage`, exact pathname `/embed/<id>` + `Referer`/`origin` resmi, dan tanpa auto-popup browser dari dalam WebView.
- **Security Backend:** `MaskOfficialAuthor` membersihkan `edited_by`, `edited_by_username`, & `push_sent_at` dari metadata publik; `wuzz_moderator` diblokir menghapus `announcement` (`403`); `DeleteOfficialPost` menolak hapus post reguler (`404`); `ClaimOfficialPushSend` terserialisasi anti-TOCTOU + `GetOfficialAdminByID` O(1).
- **Performance & Cost (Skala Besar):** Direct-to-R2 video + thumbnail `<canvas>` dari Web Admin (menghindari batas 4.5 MB Vercel), keyset cursor broadcast push (`ListPushSubscriberUserIDsAfter`, O(N)), index `idx_feed_posts_tenant_type_latest`, `LatestOfficialPostAt` hanya di halaman 1 non-official, sentinel cursor `"unpinned"`, Web Admin pagination *Muat Lebih Banyak*, Mobile `FeedContext` anti-race + cap 150 post di memori, dan `FeedScreen` auto-pause saat video/YouTube keluar viewport (`onViewableItemsChanged`) + `useCallback` + `extraData`.
- **Verifikasi Penuh:** `go vet` & `go test -count=1 ./...` **PASS 100%**, `frontend` `admin-announcements.cjs` + `tsc` + `npm run build` **PASS (33/33 rute)**, `mobile` `tsc` + `npm run test:unit` **PASS (77/77 berkas uji)**, `security-scan.sh` **`PASS=10 WARN=1 FAIL=0`**.
