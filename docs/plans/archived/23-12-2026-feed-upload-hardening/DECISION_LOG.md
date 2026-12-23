# Decision Log

- **DEC-UPLOAD-01 (23 Des 2026):** Gunakan `react-native-compressor@2.0.3` (`Image.compress`) yang sudah terpasang di `mobile/package.json` (bukan menambah `expo-image-manipulator`) agar 0 dependency native baru dan tidak mempengaruhi 16 KB ELF alignment.
- **DEC-UPLOAD-02 (23 Des 2026, Pilihan 1A):** Blokir file installer `.apk` secara bawaan (`block_apk_uploads = true`), termasuk celah `application/octet-stream`, tetapi simpan sebagai sakelar dinamis di tabel `upload_settings` agar admin dapat mengubahnya dari `/admin/uploads` tanpa redeploy.
- **DEC-UPLOAD-03 (23 Des 2026, Pilihan 2A):** Kuota upload harian per user (default `100` file / `250` MB per 24 jam, `wuzz_admin` dikecualikan) dikelola dinamis melalui tabel `upload_settings` (RAM cache TTL 30 dtk + instant invalidation) dan halaman Web Admin `/admin/uploads`. Nilai `0` atau toggle `daily_quota_enabled = false` berarti tanpa batas.
- **DEC-UPLOAD-04 (23 Des 2026):** Verifikasi magic-bytes pasca-upload pada `POST /api/feed` (`B1`) memakai presigned GET S3 ke endpoint R2 dengan header `Range: bytes=0-511` (timeout 3 dtk, maks 4 URL paralel) agar tidak bergantung CDN cache dan 0 relay upload VPS.
- **DEC-UPLOAD-05 (23 Des 2026):** C4 (`metadata` CTA sponsor) sengaja dikeluarkan dari cakupan agar tidak bertabrakan dengan `docs/plans/backlog/ADS_AND_REWARDS_PLAN.md`.
