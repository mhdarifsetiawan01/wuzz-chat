# Decision Log — Security Hardening Wave 3 (P2)

| ID | Keputusan | Alasan & Dampak | Status |
| :--- | :--- | :--- | :--- |
| `DEC-W3-01` | `CORS_ALLOWED_ORIGINS` default fail-closed (`https://chat.wuzzhub.id,https://wuzz-chat.vercel.app`) & tolak `Origin: null` | Menutup wildcard default `*` & `filepath.Match` (`*.vercel.app`) yang berisiko menerima origin pihak ketiga (`MED-02`). | Usulan (menunggu persetujuan) |
| `DEC-W3-02` | Gate `/api/docs` & `/api/openapi.yaml` via `ENABLE_API_DOCS` (bawaan `false`) | Mengurangi permukaan pengintaian endpoint & hilangkan ketergantungan CDN Scalar tanpa SRI di produksi (`MED-06`). | Usulan (menunggu persetujuan) |
| `DEC-W3-03` | `/api/auth/public-key` & `/api/users/public-key` GET/HEAD tanpa JWT hanya menerima `?id=<uuid>` eksak di tenant `default` | Menjaga kompatibilitas `frontend/public/sw.js` saat mendekripsi notifikasi background, sekaligus menutup enumerasi `username` & probing lintas tenant (`MED-04`). | Usulan (menunggu persetujuan) |
| `DEC-W3-04` | `W3-E` (perubahan `mobile/`) bersifat opsional sesuai konfirmasi pengguna | Menentukan apakah perbaikan `MED-25`, `LOW-10`, `LOW-12` ikut disiapkan untuk rilis APK berikutnya atau ditahan dulu agar fokus backend/web. | Menunggu pilihan pengguna |
| `DEC-W3-05` | Tunda `MED-21` penuh (subdomain cookie `/admin`), `MED-24` (`http-proxy`), & `LOW-14` (GCP key restriction) ke Wave 4 / operasional | Perubahan arsitektur lintas domain & konsol cloud memerlukan koordinasi infrastruktur/Vercel/GCP terpisah. | Ditetapkan |
