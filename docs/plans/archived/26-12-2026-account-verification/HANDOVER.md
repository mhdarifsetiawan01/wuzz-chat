# Turnkey Handover — Sistem Verifikasi Akun (`is_verified`)

> Dokumen ini memungkinkan model standar / lower-tier (Medium / Flash) mengeksekusi seluruh fitur dari Task 1 sampai Task 11 di sesi baru secara langsung tanpa menebak arsitektur atau terjebak di *edge case* codebase.

---

## 1. Status & Cara Mulai (Copy-Paste untuk Sesi Eksekusi)

- **Status saat ini:** Spesifikasi (`VERIFICATION_SPEC.md`), Mockup UI/UX (`VERIFICATION_UI_MOCKUPS.md`), dan Rencana 11 Task (`IMPLEMENTATION_PLAN.md`) **siap ditinjau pengguna**. **Belum ada kode yang ditulis.**
- **Branch kerja:** pastikan `git branch --show-current` adalah `dev` sebelum menyentuh file apa pun.
- **Urutan eksekusi ketat:**
  1. Jalankan **Phase 1**: Task 1 (`BE-1`) → Task 2 (`BE-2`) → Task 3 (`BE-3`) → **Checkpoint 1**.
  2. Jalankan **Phase 2**: Task 4 (`BE-4`) → Task 5 (`BE-5`) → Task 6 (`BE-6`) → **Checkpoint 2**.
  3. Jalankan **Phase 3**: Task 7 (`WEB-1`) → Task 8 (`WEB-2`) → **Checkpoint 3**.
  4. Jalankan **Phase 4**: Task 9 (`MOB-1`) → Task 10 (`MOB-2`) → Task 11 (`MOB-3`) → **Checkpoint 4**.
  5. Perbarui `IMPLEMENTATION_PROGRESS.md` setiap menyelesaikan 1 task (`[x]`).
  6. **STOP** setelah Checkpoint 4 — laporkan perubahan + bukti semua tes otomatis + peringatan deploy VPS & Play Console SKU, lalu tunggu konfirmasi **"selesai"** dari pengguna sebelum commit/arsip.

---

## 2. Daftar Jebakan Codebase (*Gotchas*) — WAJIB BACA sebelum Coding!

1. **Jebakan #1 — `UpdateProfile` saat ini TIDAK punya field `username`!**
   - Di `backend/internal/api/auth_handler.go` (`UpdateProfileRequest`), field yang ada hanyalah `display_name`, `status_message`, `avatar_url`, `bio`, `role`, `metadata`, `is_private_account`.
   - Hook Profile Lock di `UpdateProfile` harus membandingkan `prev.DisplayName != updatedUser.DisplayName`, tetapi fungsi store `OnProfileIdentityChanged(ctx, userID, prevDisplayName, newDisplayName, prevUsername, newUsername)` tetap menerima parameter `username` agar siap otomatis jika fitur ganti username ditambahkan kelak.
2. **Jebakan #2 — `VoidPlayPurchaseDetailed` tidak punya baris `creator_earnings` untuk `verified_badge`!**
   - Di `backend/internal/store/stars_play.go`, Lapis 3 & 4 eksisting hanya mengiterasi `creator_earnings` (karena grup berbayar & tiket Live menghasilkan pendapatan kreator).
   - Verifikasi akun adalah **pembelian ke platform** (0 baris `creator_earnings`). Oleh karena itu:
     - **Lapis 1** (saat `star_escrows` di-`voided_cancel`): cek bila `item_type == "verified_badge"`, update `verification_applications` (`id = item_id`) menjadi `status = 'cancelled'`, `review_note = 'buyer_play_voided'`.
     - **Lapis 4** (saat `short > 0`): cek langsung `account_verifications` dengan `user_id = p.UserID AND status = 'active' AND source = 'paid_star'` → cabut ke `status = 'revoked'`, `revoke_reason = 'buyer_play_voided'`, `users.is_verified = false`, insert audit log, dan isi `VoidPlayResult.RevokedVerificationUserID`.
3. **Jebakan #3 — `PlayProductStars` saat ini hanya mengenali `star_<angka>`!**
   - Di `backend/internal/store/stars_play.go` baris 43, `PlayProductStars` hanya melakukan `strconv.Atoi` setelah prefix `star_`.
   - SKU seperti `star_verified_30d` akan **ditolak** jika kamu tidak memperluasnya dengan helper `PlayProductStarsWithExtras(productID, extras)` yang disuntikkan nilai `verified_play_product_id` → `verified_play_product_stars` dari `VerificationStore.GetSettings()`.
4. **Jebakan #4 — Delegasi non-staff di `AdminShell.tsx`!**
   - `frontend/lib/admin-api.ts` fungsi `isStaffToken(token)` hanya mengizinkan `wuzz_admin` dan `wuzz_moderator`.
   - Agar akun reguler yang ditunjuk `wuzz_admin` (tabel `verification_reviewers`) tetap bisa masuk ke `/admin/verifications`, `AdminShell.tsx` harus mengecek `GET /api/admin/verifications/access` jika `isStaffToken` false; bila `can_review === true`, tampilkan **hanya** menu `Verifikasi Akun` dan redirect dari `/admin` ke `/admin/verifications`.
5. **Jebakan #5 — Jaga akun existing `users.is_verified = true`!**
   - Jangan pernah menjalankan `UPDATE users SET is_verified = false` secara massal.
   - `GetEffectiveVerification` dan `GET /api/admin/verifications/active` harus memakai `LEFT JOIN` / cek `users.is_verified = true` agar akun lama tanpa baris `account_verifications` tetap dianggap aktif permanen (`source = 'free_manual'`, `verified_until = null`).
6. **Jebakan #6 — Dua salinan OpenAPI HARUS 100% identik!**
   - `docs/openapi.yaml` dan `backend/internal/api/openapi.yaml` dijaga tes `TestOpenAPISpecCopiesInSync`. Pastikan juga setiap nilai string YAML yang berisi `": "` diapit tanda kutip ganda `"..."`.
7. **Jebakan #7 — Mobile Keyboard & Design System (`mobile/DESIGN.md`)!**
   - `VerificationApplyModal` wajib memakai `presentationStyle="fullScreen"` + `statusBarTranslucent` dengan header **di luar** `KeyboardAvoidingView`, dan `KAV` memakai `behavior={Platform.OS === 'ios' ? 'padding' : 'height'}`.
   - Dilarang keras menaruh emoji mentah di ikon UI atau warna hex mentah; semua warna wajib dari `useTheme()`, semua teks wajib masuk `locales/id/verification.ts` dan `locales/en/verification.ts` (terverifikasi `i18n.test.js`).
8. **Jebakan #8 — Jangan sentuh file Follow P0–P7 di `docs/plans/active/`!**
   - File `FOLLOW_*.md` masih ada di `docs/plans/active/`. Biarkan utuh.
9. **Jebakan #9 — Manual Bypass by `@username` WAJIB Step-Up Password + Rate Limit Ketat!**
   - `POST /api/admin/verifications/manual` harus melewati rate limiter terpisah (`10 req / 15 menit` per admin & IP), memverifikasi `admin_password` langsung ke `actor.PasswordHash` (bcrypt, JANGAN pernah log password), mencatat `manual_grant_auth_failed` ke `verification_audit_logs` bila salah, menolak target yang ditangguhkan/terhapus, dan otomatis melepas escrow `pending_review` milik target bila ada. Dilarang diakses moderator maupun delegasi (`403`).
10. **Jebakan #10 — Guardrail `wuzz-chat-security` & Anti-$N+1$ Performa!**
    - **Anti-race:** wajib partial unique index `idx_verification_apps_one_pending_per_user` + `RowsAffected() == 1` pada `Approve`/`Reject`/`Cancel`/`Expire`.
    - **Anti-$N+1$:** `/applications` dan `/active` wajib **1 query SQL tunggal** (`limit` default 25, maks 100) + `escapeLike` + `ESCAPE '\'`.
    - **Zero overhead hot-path:** `GET /api/config` pakai TTL cache 30 dtk (`sync.RWMutex`), `UpdateProfile` hanya memanggil hook bila `prev.IsVerified && prev.DisplayName != updatedUser.DisplayName`.
    - **Client & IP safety:** catat IP via helper trusted-proxy `ClientIP(r)` (bukan `X-Forwarded-For` mentah), semua link di mobile lewat `safeOpenUrl()`, semua respons pakai `Cache-Control: private, no-store`, dan jalankan `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` (`FAIL=0`) sebelum Checkpoint 4.

---

## 3. Perintah Verifikasi Cepat (Copy-Paste)

```bash
# Backend (Phase 1 & 2)
cd backend && go vet ./... && go build ./... && go test -v ./...

# OpenAPI sync check
cd backend && go test -v ./internal/api -run TestOpenAPISpecCopiesInSync

# Web Admin (Phase 3)
cd frontend && npm run build && node scripts/test/admin-verifications.cjs

# Mobile (Phase 4)
cd mobile && npx tsc --noEmit && node scripts/test/run-all.js
```

---

## 4. Tindakan Operasional Pengguna Setelah Implementasi (Jangan Dikerjakan AI Tanpa Izin)
1. Deploy backend ke VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) dan frontend Web Admin ke Vercel.
2. Buat produk in-app consumable baru di Google Play Console sesuai `verified_play_product_id` (bawaan: `star_verified_30d`, harga sesuai 150 Star di ID/MY/SG/TH).
3. Uji lokal/staging dengan APK QA sebelum menyalakan sakelar `paid_registration_enabled = true` di `/admin/verifications`.
