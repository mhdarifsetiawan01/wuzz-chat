# Implementation Plan — Fitur Stiker Chat (Gratis & PRO) v1

> **Standar Plan:** Dirancang agar setiap task bersifat atomik (maks 2–5 file; setiap file besar `>1.000` baris dipisah pada task tersendiri), menyertakan kontrak SQL/Go/TypeScript eksak, boilerplate uji, dan daftar file terlarang (*Do-Not-Touch*) agar dapat dieksekusi dengan presisi tinggi oleh model standar / lebih kecil di sesi baru.

---

## 0. Kontrak Arsitektur & Data (Single Source of Truth)

### 0.1 Skema Database Aditif (SQLite & PostgreSQL di `backend/internal/store/sql.go`)

Tambahkan 3 tabel baru di `SQLMessageStore.autoMigrate()` (mengikuti pola sintaks SQLite + Postgres di `sql.go`, menggunakan `CREATE TABLE IF NOT EXISTS` dan `CREATE INDEX IF NOT EXISTS`):

```sql
-- 1. sticker_packs
CREATE TABLE IF NOT EXISTS sticker_packs (
    id VARCHAR(64) PRIMARY KEY,
    slug VARCHAR(80) NOT NULL UNIQUE,
    name VARCHAR(120) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    cover_url TEXT NOT NULL DEFAULT '',
    access_tier VARCHAR(16) NOT NULL DEFAULT 'free',   -- 'free' | 'pro' (extensible: 'stars', 'personal')
    source_type VARCHAR(16) NOT NULL DEFAULT 'official', -- 'official' (extensible: 'creator', 'user')
    creator_id VARCHAR(64) NOT NULL DEFAULT '',
    price_stars INTEGER NOT NULL DEFAULT 0,
    sort_order INTEGER NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT FALSE,          -- SQLite: INTEGER NOT NULL DEFAULT 0
    created_by VARCHAR(64) NOT NULL DEFAULT '',
    updated_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at TIMESTAMP NOT NULL,
    updated_at TIMESTAMP NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sticker_packs_active_order ON sticker_packs(is_active, access_tier, sort_order);

-- 2. stickers
CREATE TABLE IF NOT EXISTS stickers (
    id VARCHAR(64) PRIMARY KEY,
    pack_id VARCHAR(64) NOT NULL,
    image_url TEXT NOT NULL,
    media_format VARCHAR(16) NOT NULL DEFAULT 'static', -- 'static' (extensible: 'animated_webp', 'lottie')
    audio_url TEXT NOT NULL DEFAULT '',                 -- future: stiker bersuara
    mime_type VARCHAR(32) NOT NULL DEFAULT 'image/webp',
    emoji_tag VARCHAR(16) NOT NULL DEFAULT '',
    width INTEGER NOT NULL DEFAULT 512,
    height INTEGER NOT NULL DEFAULT 512,
    file_size BIGINT NOT NULL DEFAULT 0,
    sort_order INTEGER NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,            -- SQLite: INTEGER NOT NULL DEFAULT 1
    created_at TIMESTAMP NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_stickers_pack_sort ON stickers(pack_id, is_active, sort_order);
CREATE INDEX IF NOT EXISTS idx_stickers_image_url ON stickers(image_url);

-- 3. user_favorite_stickers
CREATE TABLE IF NOT EXISTS user_favorite_stickers (
    user_id VARCHAR(64) NOT NULL,
    sticker_id VARCHAR(64) NOT NULL,
    created_at TIMESTAMP NOT NULL,
    PRIMARY KEY (user_id, sticker_id)
);
CREATE INDEX IF NOT EXISTS idx_user_fav_stickers_user_created ON user_favorite_stickers(user_id, created_at DESC);
```

### 0.2 Kontrak Wire WebSocket & Backward Compatibility

**Tanpa mengubah skema tabel `messages`:**
- Saat Mobile mengirim pesan stiker via `websocketClient.sendMessage(...)`:
  - `type`: `"message"`
  - `room`: `<roomId>` (mendukung `dm_*`, `grp_*`, `sub_*`)
  - `content`: `"[Stiker]"` (**plaintext**, TIDAK dienkripsi E2EE agar APK lama & snippet tetap aman)
  - `media_type`: `"sticker"`
  - `file_name`: `"<sticker_id>"` (contoh `stk_01abc...`)
  - `media_url`: `<sticker.image_url>` (klien kirim untuk optimistic UI; **server wajib menimpa** dari DB)
  - `reply_to`: opsional (tetap terenkripsi E2EE untuk DM seperti pesan media biasa)
- **Validasi Server (`backend/internal/ws/sticker_gate.go`):**
  1. Jika `strings.EqualFold(msg.MediaType, "sticker")`:
     - Ambil `stickerID := strings.TrimSpace(msg.FileName)`.
     - Lookup `(sticker, pack)` di DB. Jika tidak ada / `!sticker.IsActive` / `!pack.IsActive` → tolak dengan error `"Stiker tidak tersedia"` + ACK `"error"`.
     - Jika `pack.AccessTier == "pro"`: cek `entitlementStore.GetEntitlement(ctx, c.TenantID, c.ID)` → `ent.EffectivePlan(time.Now().UTC()) == entitlement.PlanPro`.
       - Bila error DB atau bukan PRO → **fail-closed**, kirim WS error `Code: "STICKER_PRO_REQUIRED"`, `Content: "Stiker ini khusus pelanggan Paket PRO"`, dan ACK `("error", "STICKER_PRO_REQUIRED")`.
     - Timpa kanonik:
       - `msg.MediaType = "sticker"`
       - `msg.MediaURL = sticker.ImageURL`
       - `msg.FileName = sticker.ID`
       - `msg.FileSize = sticker.FileSize`
       - `msg.Content = "[Stiker]"`
- **Kompatibilitas APK Lama (`<= 1.61.x`):**
  - URL file berakhiran `.webp` atau `.png` sehingga `MessageBubble.tsx` lama mendeteksinya lewat regex gambar dan menampilkannya dengan aman tanpa crash.
  - Chat list server menampilkan `'🎭 Stiker'`; Push Notification menampilkan `'🎭 Mengirim stiker'`.

### 0.3 Kontrak REST API

#### A. Endpoint Pengguna Mobile (JWT Required + Rate Limit)
1. `GET /api/stickers/catalog`
   - Response `200 OK`:
     ```json
     {
       "version": "2027-01-02T15:00:00Z",
       "user_plan": "free",
       "packs": [
         {
           "id": "spk_...",
           "slug": "wuzz-daily",
           "name": "Wuzz Daily",
           "description": "Ekspresi harian WuzzChat",
           "cover_url": "https://media.wuzzhub.id/stickers/spk_.../stk_....webp",
           "access_tier": "free",
           "source_type": "official",
           "sort_order": 1,
           "is_active": true,
           "sticker_count": 16,
           "stickers": [
             {
               "id": "stk_...",
               "pack_id": "spk_...",
               "image_url": "https://media.wuzzhub.id/stickers/spk_.../stk_....webp",
               "media_format": "static",
               "mime_type": "image/webp",
               "emoji_tag": "👍",
               "width": 512,
               "height": 512,
               "file_size": 42100,
               "sort_order": 1
             }
           ]
         }
       ]
     }
     ```
   - Urutan server: `CASE WHEN access_tier = 'free' THEN 0 ELSE 1 END ASC, sort_order ASC, created_at DESC`. Hanya `is_active = true` yang dikembalikan.
2. `GET /api/stickers/favorites`
   - Response `200 OK`: `{ "sticker_ids": ["stk_1", ...], "stickers": [ /* StickerItem + pack_name, pack_access_tier */ ] }` (urut `created_at DESC`, hanya stiker & pack yang masih aktif).
3. `POST /api/stickers/favorites/{stickerId}`
   - Idempotent (`ON CONFLICT DO NOTHING`). Maksimal **100** favorit per user (`400` jika melebihi batas dan belum ada). Non-PRO **diizinkan** memfavoritkan stiker PRO (gating hanya saat mengirim).
   - Response `200 OK`: `{ "ok": true, "sticker_id": "..." }`.
4. `DELETE /api/stickers/favorites/{stickerId}`
   - Response `200 OK`: `{ "ok": true, "sticker_id": "..." }`.

#### B. Endpoint Admin Official (`RequireJWT` + `store.IsAdmin(claims.SystemRole)` + default tenant + Rate Limit 60/mnt)
1. `GET /api/admin/stickers/packs` → `{ "packs": StickerPackWithStickers[] }` (termasuk draft `is_active = false`).
2. `POST /api/admin/stickers/packs` → body `{ name, slug?, description?, access_tier: "free"|"pro", sort_order?, is_active? }` → `201 Created` `{ "pack": ... }`.
3. `PUT /api/admin/stickers/packs/{packId}` → update metadata/tier/urutan/status/`cover_url` → `200 OK` `{ "pack": ... }`.
4. `DELETE /api/admin/stickers/packs/{packId}` → hapus pack & stiker dari DB (hapus juga dari `user_favorite_stickers`), lalu panggil `MediaReleaser.Release(ctx, urls...)` (aman karena `MediaReleaser` mempertahankan berkas bila masih dirujuk `messages`).
5. `POST /api/admin/stickers/packs/{packId}/items` → `multipart/form-data`:
   - Field `file`: wajib `.webp` atau `.png` (strict allowlist + magic bytes `image/webp` / `image/png`, **TOLAK SVG/JPEG/GIF/HTML**), ukuran `<= 512 KB` (`524288` bytes), dimensi `width <= 512 && height <= 512` (diverifikasi dengan `webp.DecodeConfig` / `png.DecodeConfig`).
   - Field `emoji_tag` (opsional, maks 16 rune).
   - Maksimal **30 stiker** aktif per pack (`400` jika penuh).
   - Key storage: `stickers/<packId>/<stickerId><ext>`. Jika `pack.CoverURL == ""`, otomatis set `cover_url = sticker.ImageURL`.
   - Response `201 Created`: `{ "sticker": StickerItem }`.
6. `PATCH /api/admin/stickers/packs/{packId}/items/reorder` → body `{ items: [{ id, sort_order, emoji_tag? }] }` → `200 OK` `{ "ok": true }`.
7. `DELETE /api/admin/stickers/packs/{packId}/items/{stickerId}` → hapus item dari `stickers` & `user_favorite_stickers`; bila `pack.CoverURL == sticker.ImageURL`, ganti `cover_url` ke stiker aktif pertama tersisa (atau `""`); panggil `MediaReleaser.Release(ctx, sticker.ImageURL)`.

---

## 1. Fase 1 — Backend Foundation (Go)

### Task 1 (`BE-1`): Skema DB, `StickerStore`, & Proteksi Media Purge

- **Tujuan:** Menambahkan 3 tabel stiker di `sql.go`, membangun `SQLStickerStore` yang bersih untuk SQLite & PostgreSQL, serta mengamankan `media_release.go` & `account_eraser.go` agar aset R2 stiker resmi tidak pernah terhapus oleh penghapusan pesan/akun.
- **File yang Dibuat / Diubah (4 file):**
  1. `backend/internal/store/sql.go` — tambahkan DDL 3 tabel (`sticker_packs`, `stickers`, `user_favorite_stickers`) + index pada `autoMigrate()` (bedakan `BOOLEAN`/`INTEGER` sesuai pola Postgres vs SQLite yang ada di `sql.go`).
  2. `backend/internal/store/sticker_store.go` *(BARU)* — definisikan struct `StickerPack`, `StickerItem`, `FavoriteStickerItem`, konstanta `MaxStickersPerPack = 30`, `MaxFavoriteStickers = 100`, `TierFree = "free"`, `TierPro = "pro"`, interface `StickerStore`, dan implementasi `SQLStickerStore` (`ListActiveCatalog`, `ListAllPacksAdmin`, `GetPackByID`, `GetStickerWithPack`, `CreatePack`, `UpdatePack`, `DeletePack`, `AddStickerItem`, `ReorderAndTagStickers`, `DeleteStickerItem`, `ListFavoriteStickers`, `AddFavoriteSticker`, `RemoveFavoriteSticker`).
  3. `backend/internal/store/media_release.go` & `backend/internal/store/account_eraser.go` —
     - Di `media_release.go`: tambahkan `OR EXISTS (SELECT 1 FROM stickers WHERE image_url = ?) OR EXISTS (SELECT 1 FROM sticker_packs WHERE cover_url = ?)` pada `stillReferenced` dan `IsReferencedElsewhere` (sesuaikan `$N` untuk Postgres).
     - Di `account_eraser.go`: tambahkan `AND COALESCE(media_type, '') <> 'sticker'` pada kueri pengumpulan `media_url` dari `messages`, tambahkan `DELETE FROM media_purge_queue WHERE media_url IN (SELECT image_url FROM stickers WHERE image_url <> '')` & `cover_url`, serta tambahkan `DELETE FROM user_favorite_stickers WHERE user_id = ?`.
  4. `backend/internal/store/sticker_store_test.go` *(BARU)* — uji unit SQLite:
     - CRUD pack + item, auto-set `cover_url`, urutan `free` sebelum `pro` lalu `sort_order`.
     - Batas maks 30 stiker per pack & maks 100 favorit per user.
     - **Uji regresi purge:** `MediaReleaser.IsReferencedElsewhere` mengembalikan `true` untuk URL yang masih ada di `stickers` meski tidak ada di `messages`, dan `AccountEraser` menghapus `user_favorite_stickers` user tanpa memasukkan `stickers.image_url` ke `media_purge_queue`.
- **Kriteria Penerimaan:**
  - [ ] Semua query memakai placeholder ter-rebind (`$1..$N` Postgres, `?` SQLite) tanpa string interpolation.
  - [ ] `media_release.go` & `account_eraser.go` lulus uji proteksi aset stiker.
  - [ ] `cd backend && go vet ./internal/store/... && go test -v -count=1 -run "TestSticker|TestAccountEraser|TestMediaRelease" ./internal/store/...` lulus 100%.
- **Do-Not-Touch:** Jangan ubah tabel `messages` atau fungsi `SaveMessage`/`GetMessages` di `sql.go`.

---

### Task 2 (`BE-2`): REST API Mobile (`/api/stickers/*`), Admin (`/api/admin/stickers/*`), & Upload Validation

- **Tujuan:** Menyediakan endpoint katalog/favorit untuk mobile dan endpoint CMS admin (termasuk validasi ketat upload gambar `.webp`/`.png` ke R2/storage).
- **File yang Dibuat / Diubah (5 file):**
  1. `backend/internal/api/sticker_handler.go` *(BARU)* — `StickerHandler` dengan dependensi `(store.StickerStore, store.EntitlementStore)`:
     - `HandleCatalog` (`GET /api/stickers/catalog`) — mengembalikan `version` (RFC3339 `max(updated_at)`), `user_plan` (`ent.EffectivePlan(now)`), dan `packs`.
     - `HandleFavoritesRoot` (`GET /api/stickers/favorites`).
     - `HandleFavoritesItem` (`POST`/`DELETE /api/stickers/favorites/{stickerId}`).
  2. `backend/internal/api/admin_sticker_handler.go` *(BARU)* — `AdminStickerHandler` dengan dependensi `(store.StickerStore, storage.MediaStorage, *store.MediaReleaser)`:
     - `authorize()` identik dengan `AdminAnnouncementsHandler.authorize`: wajib `claims != nil`, tenant default (`""` atau `"default"`), dan `store.IsAdmin(claims.SystemRole)`.
     - Validasi upload `POST /api/admin/stickers/packs/{packId}/items`:
       - `http.MaxBytesReader(w, r.Body, 2<<20)` (wrapper multipart), file bytes dibaca dengan `io.LimitReader(file, 512*1024+1)` → tolak `413` jika `> 512 KB`.
       - Cek ekstensi strictly `.webp` atau `.png`.
       - Cek magic bytes via `http.DetectContentType` (wajib `image/webp` atau `image/png`) + decode config dimensi via `golang.org/x/image/webp.DecodeConfig` atau `image/png.DecodeConfig` → tolak `400` bila corrupt, dimensi `<= 0`, atau `width > 512 || height > 512`.
       - Upload via `h.storage.Upload(ctx, bytes.NewReader(data), fmt.Sprintf("stickers/%s/%s%s", packID, stickerID, ext), mimeType)`.
     - Pastikan slug divalidasi `^[a-z0-9]+(?:-[a-z0-9]+)*$` (panjang 2–64).
     - Bungkus error internal dengan `logAndFallback500` (jangan bocorkan error DB/SQL mentah ke client).
  3. `backend/internal/app/wire.go` — inisialisasi `stickerStore := store.NewSQLStickerStore(sqlStore.DB(), sqlStore.DriverName())`, `app.StickerHandler`, `app.AdminStickerHandler` (simpan field di struct `App`).
  4. `backend/internal/app/router.go` — daftarkan route:
     - `/api/stickers/catalog` (`RequireJWT` + rate limit 60/mnt)
     - `/api/stickers/favorites` & `/api/stickers/favorites/` (`RequireJWT` + rate limit 60/mnt)
     - `/api/admin/stickers/packs` & `/api/admin/stickers/packs/` (`RequireJWT` + rate limit 60/mnt)
  5. `backend/internal/api/sticker_handler_test.go` *(BARU)* — uji:
     - Non-admin & non-default tenant ditolak `403`/`404` pada `/api/admin/stickers/*`.
     - Upload SVG/JPEG/file `> 512 KB`/gambar `600×600` ditolak `400`/`413`.
     - Upload PNG 128×128 valid sukses `201`, tampil di `GET /api/stickers/catalog` hanya bila `is_active = true`.
     - `GET /api/stickers/catalog` melaporkan `user_plan: "pro"` saat user memiliki entitlement PRO aktif dan `"free"` bila tidak.
     - `POST`/`DELETE /api/stickers/favorites/{id}` idempotent & hormati batas.
- **Kriteria Penerimaan:**
  - [ ] Tidak ada file SVG/HTML/JS yang bisa diupload lewat endpoint stiker.
  - [ ] `cd backend && go vet ./... && go test -v -count=1 -run "TestSticker" ./internal/api/...` lulus 100%.

---

### Task 3 (`BE-3`): WebSocket Sticker Gate (PRO Enforcement), Snippet Chat List & Push Notification

- **Tujuan:** Mengizinkan `media_type = "sticker"` di protokol WS dengan penegakan PRO di sisi server (fail-closed), menimpa URL kanonik dari DB, serta menampilkan label rapi di daftar chat & push notification.
- **File yang Dibuat / Diubah (5 file):**
  1. `backend/internal/ws/sticker_gate.go` *(BARU)* —
     - Struct `ResolvedSticker { ID, PackID, ImageURL string; FileSize int64; AccessTier string }`.
     - Sentinel error `ErrStickerNotFound`, `ErrStickerProRequired`.
     - Interface `StickerGate { ResolveForSend(ctx context.Context, tenantID, userID, stickerID string) (*ResolvedSticker, error) }`.
     - Implementasi `StoreStickerGate` memakai `store.StickerStore` & `store.EntitlementStore`: lookup stiker + pack aktif; jika `pack.AccessTier == "pro"`, cek `GetEntitlement` → bila error atau `EffectivePlan(now) != entitlement.PlanPro`, kembalikan `ErrStickerProRequired`.
  2. `backend/internal/ws/hub.go` & `backend/internal/ws/client.go` —
     - Tambahkan field `stickerGate StickerGate` + method `SetStickerGate(g StickerGate)` di `Hub`, dan pasang di `backend/internal/app/wire.go` (`hub.SetStickerGate(ws.NewStoreStickerGate(stickerStore, entitlementStore))`).
     - Di `ws/client.go`:
       - Tambahkan `"sticker"` ke `isAllowedWSMediaType`.
       - Saat `strings.EqualFold(msg.MediaType, "sticker")`: wajib jalankan `c.hub.stickerGate.ResolveForSend(...)` (timeout 3 detik). Jika `stickerGate == nil` atau error:
         - Jika `errors.Is(err, ErrStickerProRequired)` → kirim frame error `{Type: TypeSystem, Code: "STICKER_PRO_REQUIRED", Content: "Stiker ini khusus pelanggan Paket PRO"}` (atau helper `sendErrorWithCode`) + `c.sendAck(msg.RequestID, "error", "STICKER_PRO_REQUIRED")` dan `return`.
         - Selain itu → `c.sendError("Stiker tidak tersedia")` + `c.sendAck(msg.RequestID, "error", "Stiker tidak tersedia")` dan `return`.
       - Jika lolos: timpa `msg.MediaType = "sticker"`, `msg.MediaURL = resolved.ImageURL`, `msg.FileName = resolved.ID`, `msg.FileSize = resolved.FileSize`, `msg.Content = "[Stiker]"`.
  3. `backend/internal/store/user_store.go` — tambahkan `WHEN m.media_type = 'sticker' THEN '🎭 Stiker'` di kedua cabang query daftar chat (Postgres baris ~1258 & SQLite baris ~1286).
  4. `backend/internal/push/push.go` — tambahkan `case "sticker": bodyText = "🎭 Mengirim stiker"` di blok switch `mediaType` sekitar baris 461.
  5. `backend/internal/ws/sticker_gate_test.go` *(BARU)* — uji:
     - User Free mengirim stiker Free → sukses, `MediaURL` ditimpa URL kanonik (anti-spoof).
     - User Free mengirim (atau meneruskan) stiker PRO → ditolak dengan kode `STICKER_PRO_REQUIRED` & pesan tidak disimpan ke DB.
     - User PRO mengirim stiker PRO → sukses & tersimpan di DB dengan `media_type = "sticker"`, `content = "[Stiker]"`.
     - Stiker dari pack draft (`is_active = false`) → ditolak.
- **Kriteria Penerimaan:**
  - [ ] Tidak ada celah mengirim stiker PRO lewat WS spoofing maupun forward oleh user Free.
  - [ ] `cd backend && go vet ./... && go test -count=1 ./... && go test -race -count=1 ./internal/ws/... ./internal/api/... ./internal/store/...` lulus 100%.

### ✅ Checkpoint 1 (Backend Complete)
- [ ] `go vet ./...` 0 error.
- [ ] `go test -count=1 ./...` 100% PASS.
- [ ] `go test -race -count=1 ./internal/ws/... ./internal/api/... ./internal/store/...` 0 data race.

---

## 2. Fase 2 — Admin Web Dashboard (`/admin/stickers`)

> **Acuan Visual Wajib:** `mockup/stiker-admin-web.png`. Ikuti pola `frontend/app/admin/announcements/` (token `--adm-*`, `useAdminSession()`, `adminFetch`).

### Task 4 (`ADM-1`): Admin API Client (`adminStickers.ts`) & Menu Sidebar (`AdminShell.tsx`)

- **Tujuan:** Menambahkan client API ter-ketik untuk `/api/admin/stickers/*` dan mendaftarkan menu **`Stiker Pack`** di sidebar Admin.
- **File yang Dibuat / Diubah (2 file):**
  1. `frontend/lib/adminStickers.ts` *(BARU)* —
     - Export types: `StickerAccessTier = 'free' | 'pro'`, `AdminStickerItem`, `AdminStickerPack`, `UpsertStickerPackPayload`, `ReorderStickerEntry`.
     - Export functions (memakai `adminFetch` dari `./admin-api` dengan timeout 15s, dan upload multipart pakai `AbortController` 60s + `Authorization: Bearer <getAdminToken()>`):
       - `listAdminStickerPacks()`
       - `createAdminStickerPack(payload)`
       - `updateAdminStickerPack(packId, payload)`
       - `deleteAdminStickerPack(packId)`
       - `uploadAdminStickerItem(packId, file, emojiTag)`
       - `reorderAdminStickerItems(packId, items)`
       - `deleteAdminStickerItem(packId, stickerId)`
  2. `frontend/app/admin/AdminShell.tsx` —
     - Di `NAV_GROUPS` grup `'Layanan & Monetisasi'`, tambahkan tepat di bawah `Pengumuman Resmi`:
       `{ href: '/admin/stickers', label: 'Stiker Pack', icon: 'star', adminOnly: true }` (atau tambahkan icon SVG `'sticker'` / smiley di switch icon `AdminShell.tsx` jika ingin ikon senyum persis mockup).
     - Di `resolvePageTitle(pathname)`: tambahkan `if (pathname.startsWith('/admin/stickers')) return 'Manajemen Stiker Pack (Official)'`.
- **Kriteria Penerimaan:**
  - [ ] `cd frontend && npx tsc --noEmit` lulus 0 error.
  - [ ] Tidak menyentuh file `/chat` atau halaman web publik.

---

### Task 5 (`ADM-2`): Halaman `/admin/stickers` (Editor, Live Mobile Preview, Daftar Pack)

- **Tujuan:** Membangun UI Admin CMS Stiker Pack yang presisi seperti `mockup/stiker-admin-web.png` dalam komponen modular kecil.
- **File yang Dibuat (5 file):**
  1. `frontend/app/admin/stickers/stickers.css` *(BARU)* — styling scoped (`.stk-*`) di atas variabel `--adm-*`:
     - Grid 2 kolom desktop (`minmax(0, 1.45fr) minmax(0, 1fr)`), responsif 1 kolom di layar kecil.
     - Segmented tier toggle (`Gratis (Semua User)` vs `⭐ Eksklusif PRO` glow violet-biru).
     - Grid 4 kolom item stiker berlatar papan catur transparan (`.stk-checker-tile`), badge hijau `Gratis`, badge gradasi violet-emas `PRO ⭐`.
     - Kartu `Pratinjau Picker Mobile` bergaya frame mini Android gelap/terang.
  2. `frontend/app/admin/stickers/StickerPackEditor.tsx` *(BARU)* —
     - Form: Nama Pack, Slug Pack (auto-generate dari nama saat mode buat baru, bisa diedit), Deskripsi Singkat, Tier Akses toggle (`Gratis (Semua User)` vs `⭐ Eksklusif PRO`), Urutan Tampil, switch `Status Aktif (Tampil di Mobile)`.
     - Area multi-upload file (`accept="image/webp,image/png"` `multiple`), validasi cepat sisi klien (ekstensi WebP/PNG, ukuran `<= 512 KB`, info batas `N / 30 stiker`). Saat mode edit pack yang sudah tersimpan, langsung upload item satu per satu dengan progres; saat mode buat baru, tombol simpan membuat pack dulu lalu membuka area upload.
     - Grid 4 kolom item terunggah: preview gambar, input inline `emoji_tag`, tombol geser kiri/kanan (reorder), tombol hapus `✕`.
     - Footer: tombol primer `Simpan & Terbitkan Pack`, tombol sekunder `Simpan Draft` / `Buat Pack Baru`.
  3. `frontend/app/admin/stickers/StickerMobilePreview.tsx` *(BARU)* —
     - Header `Pratinjau Picker Mobile` + indikator hijau `• Sinkron Real-Time`.
     - Menampilkan nama pack aktif, badge `PRO ⭐` atau `Gratis`, grid 4 kolom stiker yang sedang diedit, dan bar ikon bawah.
  4. `frontend/app/admin/stickers/StickerPackList.tsx` *(BARU)* —
     - Header `Daftar Stiker Pack (N)` + filter dropdown (`Semua`, `Gratis`, `PRO`, `Draft`).
     - Tiap baris menampilkan thumbnail cover, nama pack, badge tier (`Gratis` / `PRO ⭐`), ringkasan `X stiker · Urutan #Y · Aktif/Draft`, tombol `Edit`, `Aktifkan`/`Nonaktifkan`, dan `Hapus` (dengan konfirmasi eksplisit).
  5. `frontend/app/admin/stickers/page.tsx` *(BARU)* —
     - Guard `if (role !== 'wuzz_admin')` (pola identik `frontend/app/admin/announcements/page.tsx`).
     - Sinkronisasi state antara Editor, Mobile Preview, dan List, termasuk penanganan `401 -> expire()`.
- **Kriteria Penerimaan:**
  - [ ] Layout & elemen sesuai `mockup/stiker-admin-web.png` (2 kolom, badge `Gratis` & `PRO ⭐`, preview mobile, multi-upload grid transparan).
  - [ ] `cd frontend && npx tsc --noEmit && npm run build` lulus 0 error dan rute `/admin/stickers` terdaftar pada output build.

### ✅ Checkpoint 2 (Admin Web Complete)
- [ ] `cd frontend && npx tsc --noEmit && npm run build` 100% PASS.

---

## 3. Fase 3 — Mobile Data Layer, Cache, Pure Helpers & Modular UI Components

> **Acuan Visual Wajib:** `mockup/stiker-mobile-alur-android.png`.
> **Aturan Stabilitas Mobile:** Zero dependency npm baru; gunakan `expo-image`, `expo-file-system/legacy`, `react-native-svg`; gunakan `useThemedStyles` agar Light & Dark Mode kontras WCAG AA 100%.

### Task 6 (`MOB-1`): i18n (`stickers.ts` ID/EN), API Client (`stickers.ts`), Pure Helpers & Unit Test

- **Tujuan:** Menyiapkan teks lokalisasi ID/EN, API client mobile, serta seluruh logika bisnis murni (sorting, PRO gating, recent LRU, lookup stiker dari pesan) yang 100% teruji di Node.
- **File yang Dibuat / Diubah (6 file kecil):**
  1. `mobile/src/i18n/locales/id/stickers.ts` & `mobile/src/i18n/locales/en/stickers.ts` *(BARU)* — namespace `stickers` berisi seluruh label UI sesuai mockup:
     - `tabEmoji`, `tabSticker`, `recent`, `favorites`, `freeBadge` (`Gratis`/`Free`), `proBadge` (`PRO`), `catalogTitle` (`Katalog Stiker`), `filterAll`, `filterFree`, `filterPro`, `available` (`Tersedia`), `unlockWithPro` (`Buka dengan Paket PRO`), `stickersCount` (`{count} stiker`), `officialLabel` (`Official`), `exclusivePro` (`Eksklusif PRO`), `addToFavorites` (`Tambah ke Favorit`), `removeFromFavorites` (`Hapus dari Favorit`), `viewPack` (`Lihat Pack ({name})`), `proGateTitle` (`Stiker Khusus Paket PRO`), `proGateSubtitle` (`Upgrade ke PRO untuk kirim semua pack eksklusif`), `upgradePro` (`Upgrade PRO`), `emptyRecent`, `emptyFavorites`, `emptyCatalog`, `snippetLabel` (`🎭 Stiker`), `favoriteAdded`, `favoriteRemoved`, `favoriteLimitReached`, `loadFailed`, `retry`.
  2. `mobile/src/i18n/locales/id/index.ts` & `mobile/src/i18n/locales/en/index.ts` — daftarkan namespace `stickers` pada ekspor locale.
  3. `mobile/src/api/stickers.ts` *(BARU)* —
     - Export types: `StickerAccessTier`, `StickerItem`, `StickerPack`, `StickerCatalogResponse`, `FavoriteStickersResponse`.
     - Export `stickersApi`: `getCatalog(signal?)`, `getFavorites(signal?)`, `addFavorite(stickerId, signal?)`, `removeFavorite(stickerId, signal?)` (menggunakan `apiClient`).
  4. `mobile/src/utils/stickerHelpers.ts` *(BARU — pure TypeScript, ZERO import `react-native`/`expo`)*:
     - `MAX_RECENT_STICKERS = 24`, `MAX_FAVORITE_STICKERS = 100`
     - `isStickerMessage(msg: { media_type?: string | null; media_url?: string | null }): boolean`
     - `sortPacksForPicker(packs: StickerPack[]): StickerPack[]` (Free dulu baru PRO, lalu `sort_order ASC`)
     - `canUserSendSticker(packTier: StickerAccessTier, userPlan: 'free' | 'pro'): boolean`
     - `pushRecentSticker(currentIds: string[], stickerId: string, max?: number): string[]` (dedup + taruh paling depan + potong maks 24)
     - `findStickerMetaByMessage(packs: StickerPack[], message: { file_name?: string; media_url?: string }): { sticker: StickerItem; pack: StickerPack } | null`
     - `getStickerFallbackQuote(label: string): string`
  5. `mobile/scripts/test/sticker-helpers.test.js` *(BARU)* — boilerplate mengikuti `bubble-presets.test.js`:
     ```js
     'use strict';
     const assert = require('node:assert/strict');
     const { loadFresh } = require('./_harness');
     const { stickerHelpers } = loadFresh(['utils/stickerHelpers.ts']);
     ```
     Uji semua fungsi di atas termasuk edge cases (`null`, `undefined`, duplikat recent, PRO gating free vs pro, lookup via `file_name` dan fallback `media_url`).
- **Kriteria Penerimaan:**
  - [ ] `cd mobile && npx tsc --noEmit && node scripts/test/sticker-helpers.test.js` lulus 100%.

---

### Task 7 (`MOB-2`): Local Cache & Optimistic Sync Store (`stickerStore.ts`) + Unit Test

- **Tujuan:** Membangun store stiker mobile yang tahan jaringan lambat/offline (0ms hidrasi dari disk cache `expo-file-system/legacy`, throttle refresh 5 menit, optimistic recent & favorites, pembersihan bersih saat ganti akun/logout).
- **File yang Dibuat (2 file):**
  1. `mobile/src/services/stickerStore.ts` *(BARU)* — ikuti pola `mobile/src/services/appConfigStore.ts`:
     - Export interface `StickerStoreSnapshot`: `{ packs: StickerPack[]; userPlan: 'free' | 'pro'; version: string; recentIds: string[]; favoriteIds: string[]; loading: boolean; loadedOnce: boolean; error: string | null }`.
     - File cache: `${dir}wuzz_sticker_catalog_v1.json` dan `${dir}wuzz_sticker_prefs_v1_<sanitizedUserId>.json`.
     - Method pada singleton `stickerStore`:
       - `initForUser(userId: string): Promise<void>` (hidrasi 0ms dari disk lalu trigger background refresh bila stale > 5 menit).
       - `refresh(force?: boolean): Promise<void>` (fetch `getCatalog` + `getFavorites` secara paralel via `Promise.allSettled`, simpan ke disk, update snapshot; gunakan `AbortController` 15s).
       - `recordRecent(stickerId: string): void` (optimistic update + persist disk).
       - `toggleFavorite(stickerId: string): Promise<{ ok: boolean; isFavorite: boolean; limitReached?: boolean }>` (optimistic update + panggil `addFavorite`/`removeFavorite` REST; rollback bila server gagal).
       - `clearForLogout(): void` (reset memori & batalkan in-flight).
     - Export React hook `useStickerStore()` berbasis `useSyncExternalStore`.
     - Export fungsi pure `mergeFavoritesOnSync(...)` & `computeStoreReset()` agar logika sinkronisasi dapat diuji langsung di Node.
  2. `mobile/scripts/test/sticker-store-policy.test.js` *(BARU)* — uji logika pure merge/rollback/reset/dedup store dengan `loadFresh`.
- **Kriteria Penerimaan:**
  - [ ] Tidak menggunakan `@react-native-async-storage/async-storage`.
  - [ ] `cd mobile && npx tsc --noEmit && node scripts/test/sticker-store-policy.test.js` lulus 100%.

---

### Task 8 (`MOB-3`): Komponen UI `StickerPickerPanel.tsx` & `StickerProGateBanner.tsx`

- **Tujuan:** Membangun panel picker gabungan `Emoji | Stiker` (menggantikan posisi `EmojiPicker` di keyboard) dan banner upgrade PRO sesuai Panel 1 & Panel 3 `mockup/stiker-mobile-alur-android.png`.
- **File yang Dibuat (3 file):**
  1. `mobile/src/components/stickers/StickerProGateBanner.tsx` *(BARU)* —
     - Props: `{ visible: boolean; packName?: string; onUpgradePro: () => void; onDismiss: () => void }`.
     - Tampilan persis bagian bawah Panel 3 mockup: kartu frosted (gelap di Dark Mode, elevated card di Light Mode) dengan ikon bintang emas, judul `Stiker Khusus Paket PRO`, subjudul `Upgrade ke PRO untuk kirim semua pack eksklusif`, tombol `#30AFFF` teks putih bold `Upgrade PRO` (kontras WCAG AA >= 4.5:1), dan tombol tutup ringan / auto-dismiss 5 detik (bersihkan `setTimeout` di `useEffect` cleanup).
  2. `mobile/src/components/stickers/StickerPickerPanel.tsx` *(BARU)* —
     - Props:
       ```ts
       export interface StickerPickerPanelProps {
         height?: number; // default 296
         onSelectEmoji: (emoji: string) => void;
         onBackspace: () => void;
         onSelectSticker: (sticker: StickerItem, pack: StickerPack) => void;
         onLockedProStickerPress: (sticker: StickerItem, pack: StickerPack) => void;
         onLongPressSticker?: (sticker: StickerItem, pack: StickerPack, isFavorite: boolean) => void;
         onOpenCatalog: () => void;
         stickerDisabled?: boolean;
       }
       ```
     - **Struktur persis Panel 1 mockup:**
       - Bar tab paling atas: **`Emoji`** | **`Stiker`** (indikator garis/pill `#30AFFF` pada tab aktif). Saat tab `Emoji` aktif, render `<EmojiPicker onSelectEmoji={onSelectEmoji} onBackspace={onBackspace} height={height - 38} />` sehingga 100% fitur emoji lama tetap utuh!
       - Saat tab `Stiker` aktif:
         - Bar ikon pack horizontal (`ScrollView horizontal` + tombol `+` tetap di kanan):
           1. Tab `🕘` (**Terbaru**)
           2. Tab `⭐` (**Favorit**)
           3. Thumbnail tiap pack aktif (urutan Free dulu baru PRO; pack PRO memiliki mini badge bintang emas di pojok kanan atas thumbnail)
           4. Tombol `+` di ujung kanan (`onOpenCatalog`)
         - Area grid stiker 4 kolom (`FlatList` `numColumns={4}` **statis**, `keyboardShouldPersistTaps="always"`):
           - Gambar dirender via `<Image source={{ uri: item.image_url }} cachePolicy="disk" contentFit="contain" />` dari `expo-image`.
           - Header section menampilkan `Nama Pack` + pill hijau `Gratis` ATAU pill violet-emas `PRO ⭐` (menggunakan `react-native-svg` atau token tema `bentoVioletAccent`).
           - Jika `pack.access_tier === 'pro'` dan `userPlan !== 'pro'`: tampilkan ikon gembok mini semi-transparan di pojok kanan bawah item; saat di-tap panggil `onLockedProStickerPress(sticker, pack)`.
           - Saat item valid di-tap: panggil `onSelectSticker(sticker, pack)`.
           - `onLongPress`: panggil `onLongPressSticker` (untuk cepat Tambah/Hapus Favorit).
         - State kosong/loading/offline yang ramah (dengan tombol `Coba Lagi` -> `stickerStore.refresh(true)`).
  3. `mobile/src/components/stickers/index.ts` *(BARU)* — ekspor seluruh komponen stiker.
- **Kriteria Penerimaan:**
  - [ ] `numColumns={4}` tidak pernah berubah dinamis.
  - [ ] Tidak ada `Animated.interpolate` inline.
  - [ ] Kontras tombol/badge memenuhi WCAG AA di Light & Dark Mode.
  - [ ] `cd mobile && npx tsc --noEmit` lulus 0 error.

---

### Task 9 (`MOB-4`): Komponen UI `StickerCatalogSheet.tsx` & `StickerMessageContent.tsx`

- **Tujuan:** Membangun bottom sheet **Katalog Stiker** (Panel 2 mockup) dan renderer **pesan stiker tanpa bubble** di chat (Panel 1 & 3 mockup).
- **File yang Dibuat (2 file):**
  1. `mobile/src/components/stickers/StickerCatalogSheet.tsx` *(BARU)* —
     - Props:
       ```ts
       export interface StickerCatalogSheetProps {
         visible: boolean;
         packs: StickerPack[];
         userPlan: 'free' | 'pro';
         highlightPackId?: string | null;
         onClose: () => void;
         onSelectPack: (packId: string) => void;
         onRequestUpgradePro: () => void;
       }
       ```
     - **Wajib patuhi aturan Bottom Sheet & Fabric:**
       - Jika `!visible` return `null` (atau caller mount kondisional).
       - `<Modal visible={visible} transparent animationType="slide" statusBarTranslucent={true} onRequestClose={onClose}>`
       - Container luar `<KeyboardAvoidingView behavior={Platform.OS === 'ios' ? 'padding' : 'height'} style={{ flex: 1, justifyContent: 'flex-end' }}>` + backdrop `StyleSheet.absoluteFill`.
       - Kartu bottom sheet menempel rapat di dasar layar (`bottom: 0`) dengan `paddingBottom: Math.max(insets.bottom, spacing.lg)` dan `FlatList`/`ScrollView` dengan `flexShrink: 1`.
     - **Tampilan persis Panel 2 mockup:**
       - Drag handle pill, header **`Katalog Stiker`** + tombol tutup `✕`.
       - Filter pill tabs: **`Semua`** (aktif `#30AFFF`, teks putih), **`Gratis`**, **`PRO ⭐`**.
       - **Kartu Pack Gratis:** latar `colors.bgCard` berborder halus, thumbnail pack, judul, pill hijau `Gratis`, subjudul `{count} stiker · Official`, baris preview 4 stiker (`expo-image` `cachePolicy="disk"`), badge kanan **`Tersedia ✓`** (ketuk kartu → tutup sheet & fokus ke pack tersebut di picker).
       - **Kartu Pack PRO:** latar bento tint (`colors.bentoVioletBg`, border `colors.bentoVioletBorder`), judul, pill **`PRO ⭐`**, subjudul `{count} stiker · Eksklusif PRO`, baris preview 4 stiker (dengan gembok tipis bila non-PRO), dan tombol lebar penuh bergradasi SVG (`#30AFFF` → `#7c3aed`) bertuliskan **`Buka dengan Paket PRO`** (atau `Tersedia ✓` bila user sudah PRO).
  2. `mobile/src/components/stickers/StickerMessageContent.tsx` *(BARU)* —
     - Props:
       ```ts
       export interface StickerMessageContentProps {
         imageUrl: string;
         isSelf: boolean;
         timestampText: string;
         receiptStatus?: 'sending' | 'sent' | 'delivered' | 'read' | 'failed';
         onRetryFailed?: () => void;
       }
       ```
     - Render stiker statis ukuran `152×152` (`expo-image` `cachePolicy="disk"`, `contentFit="contain"`), **tanpa background bubble**, dengan pil waktu frosted tipis (`rgba(15, 23, 42, 0.48)` di Dark / `rgba(255, 255, 255, 0.86)` berborder halus di Light) di sudut kanan bawah berisi jam + centang status (mengikuti warna centang `read` `#6ee7b7` / `accentPrimary` yang konsisten dengan `MessageBubble`). Jika `receiptStatus === 'failed'`, tampilkan pil merah kecil ketuk-ulang.
- **Kriteria Penerimaan:**
  - [ ] Bottom sheet menempel rapat bawah (`statusBarTranslucent={true}`, zero gap di atas gesture bar).
  - [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` lulus 100%.

### ✅ Checkpoint 3 (Mobile Core & Modular UI Complete)
- [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` 100% PASS.

---

## 4. Fase 4 — Surgical Wiring ke File Besar Mobile & Audit Akhir

> **Aturan Penting:** File-file berikut berukuran `>1.000` baris. Baca **HANYA** rentang baris yang relevan (`StartLine`/`EndLine`) dan lakukan perubahan bedah seminimal mungkin untuk mencegah regresi!

### Task 10 (`MOB-5`): Integrasi Bedah di `ChatInputBar.tsx` (1.296 baris)

- **Tujuan:** Menghubungkan `StickerPickerPanel` menggantikan `EmojiPicker` langsung di slot picker bawah tanpa mengubah logika KAV, keyboard, voice note, atau mention autocomplete.
- **File yang Diubah (1 file):**
  - `mobile/src/components/ChatInputBar.tsx`:
    - Tambahkan optional props di `ChatInputBarProps`:
      - `onSendSticker?: (sticker: StickerItem, pack: StickerPack) => void;`
      - `onLockedProStickerPress?: (sticker: StickerItem, pack: StickerPack) => void;`
      - `onLongPressPickerSticker?: (sticker: StickerItem, pack: StickerPack, isFavorite: boolean) => void;`
      - `onOpenStickerCatalog?: () => void;`
      - `stickerDisabled?: boolean;`
    - Pada blok render `{showEmojiPicker ? (<EmojiPicker ... />) : null}` (sekitar baris 808):
      - Ganti dengan `<StickerPickerPanel ... />` bila `onSendSticker` tersedia (fallback tetap `<EmojiPicker />` bila prop tidak diberikan — menjaga 100% kompatibilitas pemanggil lain!).
      - Pastikan `onEmojiPickerChange` dan `paddingBottom` pada bar input tetap bekerja identik (zero regresi DM keyboard banner!).
- **Kriteria Penerimaan:**
  - [ ] Uji regresi `mobile/scripts/test/dm-keyboard-banner-safety.test.js` dan `npm run test:unit` tetap 100% PASS.
  - [ ] `cd mobile && npx tsc --noEmit` lulus 0 error.

---

### Task 11 (`MOB-6`): Integrasi Bedah di `MessageBubble.tsx`, `MessageActionSheet.tsx` & `ChatListItem.tsx`

- **Tujuan:** Merender pesan stiker tanpa background bubble di `MessageBubble.tsx`, menambahkan opsi Favorit & Lihat Pack di `MessageActionSheet.tsx` (Panel 3 mockup), serta memastikan snippet daftar chat rapi.
- **File yang Diubah (3 file):**
  1. `mobile/src/components/MessageBubble.tsx` (1.669 baris):
     - Di sekitar baris 388 (SEBELUM `const isImage = ...`), tambahkan:
       `const isSticker = Boolean(effectiveMediaUrl && !isDeleted && message.media_type === 'sticker');`
     - Tambahkan `!isSticker` pada kondisi `isImage`, `isAudio`, `isDocument`.
     - Saat `isSticker` true:
       - Jangan terapkan warna/border/padding background gelembung chat standar (`styles.bubbleSelf` / `styles.bubbleOther`) pada kontainer stiker — render `<StickerMessageContent ... />` secara bersih.
       - Tetap pertahankan: header nama pengirim di grup, quoted reply pill di atas stiker (bila stiker membalas pesan), reaksi emoji di bawah stiker, dan `onLongPress` untuk membuka `MessageActionSheet`.
       - Jangan merender teks fallback `"[Stiker]"` di bawah gambar stiker.
  2. `mobile/src/components/MessageActionSheet.tsx` (517 baris):
     - Tambahkan optional props:
       - `isStickerFavorite?: boolean;`
       - `stickerPackName?: string | null;`
       - `onToggleFavoriteSticker?: (message: Message) => void;`
       - `onViewStickerPack?: (message: Message) => void;`
     - Saat `message.media_type === 'sticker'` & `!message.is_deleted`:
       - Tampilkan tombol aksi **`⭐ Tambah ke Favorit`** / **`⭐ Hapus dari Favorit`** (panggil `onToggleFavoriteSticker`) dan **`📦 Lihat Pack (<stickerPackName>)`** (bila `onViewStickerPack` & `stickerPackName` tersedia).
       - Sembunyikan aksi **`Salin`** dan **`Edit`** (tidak relevan untuk stiker), tetap tampilkan **Balas**, **Teruskan**, **Hapus**, **Laporkan**.
  3. `mobile/src/components/ChatListItem.tsx` — cek bagian preview `last_message`: pastikan jika konten adalah `"[Stiker]"` atau `media_type === 'sticker'`, tampilkan label terlokalisasi `t('stickers.snippetLabel')` (`🎭 Stiker`).
- **Kriteria Penerimaan:**
  - [ ] Pesan stiker tampil tanpa bubble di Light & Dark mode, tetap mendukung Reply, Reactions, Forward, dan Delete.
  - [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` lulus 100%.

---

### Task 12 (`MOB-7`): Wiring Bedah di `ChatScreen.tsx` (4.106 baris) + Safety Guard Tests

- **Tujuan:** Menyambungkan alur kirim stiker optimistic, gating PRO client + WS error handling, favorit/lihat-pack, Katalog Sheet, serta membuka akses `ProPlanModal` untuk DM & Grup.
- **File yang Dibuat / Diubah (2 file):**
  1. `mobile/src/screens/ChatScreen.tsx`:
     - Panggil `useStickerStore()` dan pastikan `stickerStore.initForUser(currentUserId)` dipicu saat user aktif.
     - State lokal:
       - `showStickerCatalog` (`boolean`) & `catalogHighlightPackId` (`string | null`)
       - `proGatePackName` (`string | null`) untuk `StickerProGateBanner`
     - Handler `handleSendSticker(sticker, pack)`:
       - Cek blokir kirim chat (`dmRestricted`, `isGroupLockedForDeletion`, `isForumExpired`, `isCurrentUserMuted`, `isAdminOnlyLocked`, `slowModeRemainingSec > 0`).
       - Cek `canUserSendSticker(pack.access_tier, stickerStoreState.userPlan)` → bila `false`, tampilkan `StickerProGateBanner` (`setProGatePackName(pack.name)`) dan return.
       - Catat `stickerStore.recordRecent(sticker.id)`.
       - Buat optimistic `Message` (`media_type: 'sticker'`, `media_url: sticker.image_url`, `file_name: sticker.id`, `file_size: sticker.file_size`, `content: '[Stiker]'`, `is_encrypted: false`, `reply_to: replyPayload`), masukkan ke state timeline, kirim lewat `websocketClient.sendMessage(roomId, '[Stiker]', msgId, { media_url: sticker.image_url, media_type: 'sticker', file_name: sticker.id, file_size: sticker.file_size }, wireReplyPayload, msgId)` dan `scheduleSendAckTimeout(msgId)`.
     - Pada listener WS `ack` / `error`: bila `error` atau `ack.message === 'STICKER_PRO_REQUIRED'`, tandai pesan failed, buka `StickerProGateBanner`, dan refresh `stickerStore.refresh(true)`.
     - Pasang prop stiker ke `<ChatInputBar>` (`onSendSticker`, `onLockedProStickerPress`, `onLongPressPickerSticker`, `onOpenStickerCatalog`, `stickerDisabled`).
     - Pasang prop stiker ke `<MessageActionSheet>` (lookup `findStickerMetaByMessage(packs, actionSheetMessage)` untuk `isStickerFavorite`, `stickerPackName`, `onToggleFavoriteSticker`, `onViewStickerPack` yang membuka `StickerCatalogSheet` dengan `highlightPackId`).
     - Render kondisional `{showStickerCatalog ? <StickerCatalogSheet ... /> : null}` dan `<StickerProGateBanner ... />` (ketuk `Upgrade PRO` → `setShowProPlanModal(true)`).
     - **PENTING:** Hapus syarat `isParentGroup &&` pada `<ProPlanModal ... />` (ganti dengan `{showProPlanModal ? <ProPlanModal ... /> : null}`), dan di `onUpgraded` panggil `void stickerStore.refresh(true)` (serta `if (isParentGroup) void refreshVoiceConfig(conversation.id)`).
     - Pastikan `safeQuotePreview(msg)` mengembalikan `t('stickers.snippetLabel')` saat `msg.media_type === 'sticker'`.
  2. `mobile/scripts/test/sticker-ui-safety.test.js` *(BARU)* — static source guard test mengikuti pola `animated-fabric-safety.test.js` & `dm-keyboard-banner-safety.test.js`:
     - Memverifikasi `StickerCatalogSheet.tsx` memiliki `statusBarTranslucent`.
     - Memverifikasi `StickerPickerPanel.tsx` tidak menggunakan `numColumns={` dinamis dan tidak mengandung `AsyncStorage`.
     - Memverifikasi `MessageBubble.tsx` memeriksa `isSticker` sebelum `isImage`.
     - Memverifikasi `ChatScreen.tsx` merender `StickerCatalogSheet` secara kondisional dan `ProPlanModal` tidak terkunci hanya pada `isParentGroup`.
- **Kriteria Penerimaan:**
  - [ ] Alur kirim stiker DM & Grup, favorit dari chat/picker, Katalog Sheet, dan PRO Upgrade bekerja mulus di Light & Dark mode.
  - [ ] `cd mobile && npx tsc --noEmit && npm run test:unit` 100% PASS.

---

### ✅ Checkpoint 4 (Final Quality, Stability & Security Gate)

Sebelum melaporkan hasil ke pengguna, wajib menjalankan **SELURUH** perintah berikut tanpa terkecuali:
1. `cd backend && go vet ./... && go test -count=1 ./... && go test -race -count=1 ./internal/ws/... ./internal/api/... ./internal/store/...`
2. `cd frontend && npx tsc --noEmit && npm run build`
3. `cd mobile && npx tsc --noEmit && npm run test:unit`
4. `bash .agents/skills/wuzz-chat-mobile-stability/scripts/stability-scan.sh` (`FAIL=0`)
5. `bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh` (`FAIL=0`)
6. Lakukan **Self-Review** multi-axis (Clean Code, Security, Mobile Fabric Stability, Mockup Fidelity) & perbaiki semua temuan `Critical`/`Major`.
7. Laporkan hasil + bukti testing ke pengguna **dengan peringatan deployment VPS** (karena ada perubahan `backend/`), dan **STOP** menunggu konfirmasi `"selesai"` sebelum sync docs, archive, atau `git commit`.
