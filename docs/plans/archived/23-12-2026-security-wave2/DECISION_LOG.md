# Decision Log — Security Hardening Wave 2 (P1)

### DEC-W2-01 — Default `TRUSTED_PROXY_HEADER=X-Real-IP` Sesuai Nginx VPS Live
- **Keputusan**: `GetClientIP` hanya mempercayai satu header terkonfigurasi (default `X-Real-IP`) saat `r.RemoteAddr` berada di `TRUSTED_PROXY_CIDRS` (`127.0.0.1/32,::1/128,172.16.0.0/12,10.0.0.0/8`).
- **Alasan**: Pemeriksaan langsung `/etc/nginx/sites-enabled/wuzz` di VPS membuktikan Nginx menimpa `X-Real-IP $remote_addr` (baris 12), bukan `CF-Connecting-IP`. Menghapus kepercayaan buta terhadap `CF-Connecting-IP`/`Fly-Client-IP`/`True-Client-IP` menutup bypass spoofing IP live.

### DEC-W2-02 — Filter Server-Side `BroadcastRoomFiltered` untuk `MED-09` (Kompatibel APK)
- **Keputusan**: Tetap mengirim event live ke `Room: groupID`, tetapi saring penerima di server sebelum dispatch berdasarkan status tiket/kick live.
- **Alasan**: Menghindari perubahan protokol wire WebSocket yang akan memutus pengguna APK live `1.47.1 (81)` dan `1.48.0 (82)` (sehingga 0 perubahan `mobile/`).

### DEC-W2-03 — Auto-Generate `dev_<uuid>` Saat `device_id` Kosong
- **Keputusan**: Alih-alih menolak `400` untuk klien lama yang tidak mengirim `device_id`, server membuat `dev_<uuid>` dan mengikatnya ke sesi serta klaim JWT.
- **Alasan**: Menutup celah *ghost session* (`HIGH-07`) dengan tetap 100% kompatibel mundur.
