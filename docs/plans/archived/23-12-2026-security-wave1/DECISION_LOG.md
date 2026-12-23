# Decision Log — Security Hardening Wave 1 (P0)

### DEC-W1-01 — Ekstraksi `internal/shared/netutil/ssrf.go`
- **Keputusan**: Pindahkan `ValidateIP`, `SafeDialContext`, dan `IsSafeHost` (plus CIDR IPv6 transisi/reserved) ke paket netral `backend/internal/shared/netutil/ssrf.go`.
- **Alasan**: Menghindari circular import antara `internal/api` (`link_preview.go`) dan `internal/push` (`push.go`), sekaligus menjadikan proteksi SSRF satu sumber kebenaran di seluruh backend.

### DEC-W1-02 — Hapus `userRevocationsCache` Tanpa TTL di `SQLTokenStore`
- **Keputusan**: Hapus jalur short-circuit `userRevocationsCache` di `CheckRevocation` dan `IsUserRevokedBefore`.
- **Alasan**: Pada PostgreSQL, `CheckRevocation` sudah mengeksekusi 1 query tunggal gabungan (`revoked_tokens` + `sessions` + `user_token_revocations`). Menghapus cache tanpa TTL menutup celah bypass pencabutan admin (`HIGH-06`) dengan **0 tambahan round-trip DB**.

### DEC-W1-03 — Guard `testing.Testing()` untuk Startup `JWT_SECRET`
- **Keputusan**: Di `config.Load()` / `app.New()`, `JWT_SECRET` wajib terisi, bukan placeholder lama, dan minimal 32 byte. Di `auth/jwt.go`, fallback hanya diizinkan saat `testing.Testing() == true` (Go 1.21+).
- **Alasan**: Memastikan deployment produksi/staging gagal secara *fail-closed* bila secret lupa disetel, tanpa merusak ratusan unit test Go yang berjalan terisolasi.

### DEC-W1-04 — Keputusan Kompatibilitas `HIGH-04` (`POST /api/auth/me/google`) *(DISETUJUI: Opsi 4A + Flag 4B)*
- **Keputusan**: Mengaktifkan **Opsi 4A** sekarang (`verifyOwnership` menolak `google_id_token` untuk akun yang memiliki password pada `ResetPublicKey`/`DeleteAccount`; `POST /api/auth/me/google` memverifikasi `password` jika dikirim, namun tetap menerima request tanpa `password` demi kompatibilitas APK Play `1.47.1`), sekaligus menanam sakelar env `REQUIRE_PASSWORD_FOR_GOOGLE_LINK=true` agar dapat langsung naik ke **Opsi 4B** tanpa ubah kode backend setelah UI mobile baru dirilis.
- **Alasan**: Menutup risiko eskalasi destruktif seketika sambil menjaga 100% kompatibilitas pengguna APK `1.47.1`.
