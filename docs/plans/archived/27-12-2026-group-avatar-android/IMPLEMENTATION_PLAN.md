# IMPLEMENTATION_PLAN.md — Ganti & Hapus Foto Grup di Android

> **Prasyarat:** Baca [AI_CONTEXT.md](./AI_CONTEXT.md) dan [HANDOVER.md](./HANDOVER.md) sebelum mulai.
> **Branch Kerja:** `dev` (JANGAN sentuh `main`).
> **Model Target:** Dirancang eksplisit untuk dieksekusi deterministik oleh model standar/lebih kecil (mis. Gemini Hydrogen Medium / Flash) — setiap tipe, signature, status HTTP, error code, query SQL, kunci i18n, dan pola tes tertulis eksak di bawah.

---

## Arsitektur & Threat Model Ringkas (Security + Performance)

### Peta Trust Boundary & Mitigasi Keamanan
| Ancaman | Titik Rawan | Mitigasi Wajib di Rencana Ini |
| :--- | :--- | :--- |
| **External URL Tracking / SSRF / Mixed Content** | `POST /api/groups`, `PATCH /api/groups/{id}` (`avatar_url`) | Saat R2 aktif, `R2GroupAvatarVerifier` wajib memverifikasi `r2.OwnsURL(avatarURL)` — menolak semua URL eksternal (`http://`/`https://` di luar bucket R2). |
| **Disguised Payload / Stored XSS (SVG/HTML/APK/PDF)** | `POST /api/media/signed-upload-url?purpose=avatar`, `POST /api/media/upload?purpose=avatar`, dan `R2GroupAvatarVerifier` | Allowlist ketat ekstensi gambar statis (`.jpg/.jpeg/.png/.webp/.heic/.heif`, NO `.svg`/`.gif`/`.apk`), batas ukuran maks **5 MB**, validasi magic bytes saat multipart upload DAN pasca-upload R2 via `ReadObjectHead(ctx, url, 512)` (timeout 5 dtk). |
| **Cross-User / Cross-Tenant Media Hijacking** | Penyerang menyalin URL R2 foto DM privat user lain lalu memasangnya sebagai `avatar_url` grup publik | `UploadTicketStore.GetTicketOwner(ctx, publicURL)` memeriksa pemilik tiket di `upload_tickets`. Jika tiket ada dan `user_id != actorUserID` atau `tenant_id != actorTenantID` atau `purpose` bukan `""`/`"avatar"` → **TOLAK** (`ErrInvalidGroupAvatar`). |
| **Privilege Escalation & Scope Bypass** | Admin yang dicabut izin `edit_info`, member biasa, forum `sub_`, grup `pending_deletion`, atau beda tenant | `GroupService.UpdateGroupInfo` memverifikasi `EffectiveAdminPermissions` (`creator` selalu boleh; `admin` wajib `perms.EditInfo == true`), memblokir mutasi avatar pada `sub_` (`400`), menolak `pending_deletion` (`409`), dan mengecek tenant. |
| **Body Flood & Upload/Broadcast Spam** | Payload JSON raksasa atau spam ganti foto berulang-ulang | `http.MaxBytesReader(w, r.Body, 256<<10)` pada `CreateGroup` & `handleUpdateGroup`; per-user rate limiter di `router.go` (`PATCH /api/groups/{id}`: 30/10m, `POST /api/groups`: 15/10m); kuota harian upload tetap dikunci atomik (`lockUserQuota`). |
| **Orphan R2 Storage Leak** | Foto grup diganti/dihapus atau user batal edit | Backend memanggil `s.releaser.Release(ctx, oldAvatar)` baik saat ganti maupun `remove_avatar: true`. Mobile memakai *deferred upload* di `NewGroupScreen` & `EditGroupInfoModal` sehingga batal edit = 0 file terunggah ke R2. |
| **EXIF / GPS Privacy Leak** | Foto kamera mentah mengandung koordinat GPS | Mobile wajib menggunakan `ImagePicker` (`exif: false`) + `prepareImageForUpload(..., { profile: 'avatar' })` (`640×640` JPEG q=0.82) yang me-re-encode gambar dan menghapus EXIF/GPS serta menghapus file temp di `finally`. |
| **Thundering Herd / DB Spike saat Foto Berubah** | Ratusan anggota grup memanggil `GET /api/groups/{id}` bersamaan | WS event `group_info_updated` menyertakan `{ group_id, title, avatar_url }` agar `ChatScreen` & `ConversationContext` melakukan patch in-memory **0ms dengan 0 request HTTP tambahan**. |

---

# FASE 1 — BACKEND SECURITY GATE, STORE, SERVICE, HANDLER & TESTS

---

## Task 1: Backend Upload Gate (`purpose=avatar`), Ticket Owner Lookup & `R2GroupAvatarVerifier`

**Ukuran Scope:** Medium (5 file: 3 edit + 2 file baru)
**Dependensi:** Tidak ada

### File yang Disentuh
1. `backend/internal/api/upload_security.go`
2. `backend/internal/api/media_handler.go`
3. `backend/internal/store/upload_tickets.go`
4. `backend/internal/api/group_avatar_verifier.go` *(BARU)*
5. `backend/internal/api/group_avatar_verifier_test.go` *(BARU)*

### Do-Not-Touch List
- Jangan ubah `feedImageExts`, `validateFeedImage`, `R2FeedMediaVerifier`, atau perilaku `purpose=feed` / `purpose=video` / `purpose=""`.
- Jangan ubah skema tabel `upload_tickets` (kolom `public_url, tenant_id, user_id, purpose, file_size, created_at` sudah ada).

### Kontrak & Langkah Implementasi Eksak

#### 1.1 `backend/internal/api/upload_security.go`
Tambahkan konstanta dan validator ketat untuk `purpose=avatar` (tepat di bawah `uploadPurposeVideo` / `validateFeedImage`):
```go
const uploadPurposeAvatar = "avatar"

// maxAvatarUploadMB membatasi ukuran unggahan foto avatar (profil/grup) maksimal 5 MB.
const maxAvatarUploadMB int64 = 5

// avatarImageExts: ekstensi gambar statis yang diizinkan untuk purpose=avatar (tanpa .gif/.svg).
var avatarImageExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".heic": true, ".heif": true,
}

// ValidateAvatarImageMagicBytes memastikan file avatar adalah gambar statis valid (ekstensi allowlist + magic bytes).
// GIF dan SVG ditolak; MIME header dari klien tidak dipercaya.
func ValidateAvatarImageMagicBytes(ext string, head []byte) bool {
	ext = strings.ToLower(ext)
	if !avatarImageExts[ext] {
		return false
	}
	if ext == ".heic" || ext == ".heif" {
		if len(head) < 12 || string(head[4:8]) != "ftyp" {
			return false
		}
		switch string(head[8:12]) {
		case "heic", "heix", "hevc", "hevx", "mif1", "msf1", "heim", "heis", "avif", "avis":
			return true
		default:
			return false
		}
	}
	switch http.DetectContentType(head) {
	case "image/jpeg", "image/png", "image/webp":
		return true
	}
	return false
}
```

#### 1.2 `backend/internal/api/media_handler.go`
Periksa kedua handler `Upload` (`POST /api/media/upload`) dan `CreateSignedUploadURL` (`POST /api/media/signed-upload-url`):
- Pada `CreateSignedUploadURL` (sekitar baris 553 & 624):
  - Deteksi `isAvatar := r.URL.Query().Get("purpose") == uploadPurposeAvatar`.
  - Batas ukuran: jika `isAvatar && limitMB > maxAvatarUploadMB`, set `limitMB = maxAvatarUploadMB` (sehingga batas efektif adalah `min(5 MB, maxFileSizeMB)`).
  - Setelah pengecekan kuota harian (`checkDailyUploadQuota`), tambahkan validasi `isAvatar`:
    ```go
    if isAvatar && (!avatarImageExts[ext] || !strings.HasPrefix(strings.ToLower(req.MIMEType), "image/")) {
    	w.Header().Set("Content-Type", "application/json")
    	w.WriteHeader(http.StatusBadRequest)
    	_ = json.NewEncoder(w).Encode(map[string]string{
    		"error": "Foto avatar hanya boleh berupa gambar statis (JPG, PNG, WebP, HEIC).",
    	})
    	return
    }
    ```
- Pada `Upload` (sekitar baris 465):
  - Deteksi `isAvatar := r.URL.Query().Get("purpose") == uploadPurposeAvatar`.
  - Jika `isAvatar && header.Size > maxAvatarUploadMB*1024*1024` → tolak `400` dengan pesan batas maksimal 5 MB.
  - Jika `isAvatar && !ValidateAvatarImageMagicBytes(ext, buffer[:n])` → tolak `400` dengan pesan `"Foto avatar hanya boleh berupa gambar statis valid (JPG, PNG, WebP, HEIC)."`

#### 1.3 `backend/internal/store/upload_tickets.go`
Tambahkan struct & method lookup berbasis PK `public_url` (1 query terindeks, cepat):
```go
// UploadTicketOwner memuat metadata pemilik satu tiket unggah R2.
type UploadTicketOwner struct {
	UserID   string
	TenantID string
	Purpose  string
}

// GetTicketOwner membaca pemilik tiket unggah berdasarkan public_url (indeks PK).
// Mengembalikan (nil, nil) bila tiket tidak ditemukan.
func (s *UploadTicketStore) GetTicketOwner(ctx context.Context, publicURL string) (*UploadTicketOwner, error) {
	if s == nil || s.db == nil || strings.TrimSpace(publicURL) == "" {
		return nil, nil
	}
	var out UploadTicketOwner
	err := s.db.QueryRowContext(ctx, s.rebind(
		`SELECT COALESCE(user_id, ''), COALESCE(tenant_id, 'default'), COALESCE(purpose, '') FROM upload_tickets WHERE public_url = ?`,
	), publicURL).Scan(&out.UserID, &out.TenantID, &out.Purpose)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("gagal membaca pemilik tiket unggah: %w", err)
	}
	return &out, nil
}
```
*(Pastikan `database/sql` sudah di-import di `upload_tickets.go` — sudah ada di baris 5).*

#### 1.4 `backend/internal/api/group_avatar_verifier.go` *(BARU)*
Buat file kecil modular (~80 baris) menggunakan interface internal agar mudah di-unit-test tanpa R2 sungguhan:
```go
package api

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/storage"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type r2HeadReader interface {
	OwnsURL(rawURL string) bool
	ReadObjectHead(ctx context.Context, publicURL string, maxBytes int64) ([]byte, error)
}

type uploadTicketOwnerLookup interface {
	GetTicketOwner(ctx context.Context, publicURL string) (*store.UploadTicketOwner, error)
}

// R2GroupAvatarVerifier memverifikasi avatar grup yang diunggah ke R2:
// (1) wajib berasal dari origin R2 sendiri (tolak URL eksternal/SSRF/tracking),
// (2) bila tercatat di upload_tickets, wajib milik actor & tenant sama dengan purpose avatar/kosong,
// (3) 512 byte pertama objek R2 wajib lulus magic bytes gambar statis.
type R2GroupAvatarVerifier struct {
	r2      r2HeadReader
	tickets uploadTicketOwnerLookup
}

// NewR2GroupAvatarVerifier membuat verifier avatar grup untuk GroupService.
func NewR2GroupAvatarVerifier(r2 *storage.R2Storage, tickets *store.UploadTicketStore) *R2GroupAvatarVerifier {
	if r2 == nil {
		return nil
	}
	return &R2GroupAvatarVerifier{r2: r2, tickets: tickets}
}

func (v *R2GroupAvatarVerifier) VerifyGroupAvatar(ctx context.Context, actorUserID, actorTenantID, avatarURL string) error {
	if v == nil || v.r2 == nil {
		return nil
	}
	trimmed := strings.TrimSpace(avatarURL)
	if trimmed == "" || strings.HasPrefix(trimmed, "emoji:") {
		return nil
	}
	if !v.r2.OwnsURL(trimmed) {
		return fmt.Errorf("foto grup wajib diunggah melalui layanan media WuzzChat")
	}
	if v.tickets != nil {
		owner, err := v.tickets.GetTicketOwner(ctx, trimmed)
		if err != nil {
			return fmt.Errorf("gagal memverifikasi kepemilikan foto grup: %w", err)
		}
		if owner != nil {
			effTenant := strings.TrimSpace(actorTenantID)
			if effTenant == "" {
				effTenant = "default"
			}
			ownerTenant := strings.TrimSpace(owner.TenantID)
			if ownerTenant == "" {
				ownerTenant = "default"
			}
			if owner.UserID != "" && actorUserID != "" && owner.UserID != actorUserID {
				return fmt.Errorf("foto grup tidak dapat memakai media milik pengguna lain")
			}
			if ownerTenant != effTenant {
				return fmt.Errorf("foto grup tidak sesuai tenant")
			}
			if owner.Purpose != "" && owner.Purpose != uploadPurposeAvatar {
				return fmt.Errorf("media ini bukan unggahan foto avatar")
			}
		}
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("URL foto grup tidak valid")
	}
	ext := strings.ToLower(filepath.Ext(u.Path))
	if !avatarImageExts[ext] {
		return fmt.Errorf("ekstensi foto grup tidak didukung")
	}

	verCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	head, err := v.r2.ReadObjectHead(verCtx, trimmed, 512)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotFound) {
			return fmt.Errorf("berkas foto grup tidak ditemukan di penyimpanan")
		}
		return fmt.Errorf("gagal memverifikasi berkas foto grup: %w", err)
	}
	if !ValidateAvatarImageMagicBytes(ext, head) {
		return fmt.Errorf("isi berkas foto grup bukan gambar statis yang valid")
	}
	return nil
}
```

#### 1.5 `backend/internal/api/group_avatar_verifier_test.go` *(BARU)*
Tulis unit test menggunakan fake `r2HeadReader` & fake `uploadTicketOwnerLookup`:
1. `emoji:🚀` dan `""` lolos tanpa memanggil R2.
2. URL eksternal (`https://evil.com/pixel.jpg`) ditolak (`OwnsURL == false`).
3. Tiket milik user lain (`owner.UserID = "usr_victim"`, `actor = "usr_attacker"`) ditolak.
4. Tiket beda tenant ditolak.
5. Tiket dengan `purpose = "video"` atau `"feed"` ditolak; `purpose = "avatar"` dan `purpose = ""` lolos.
6. Magic bytes JPEG (`\xff\xd8\xff...`) & PNG (`\x89PNG\r\n\x1a\n...`) lolos; magic bytes HTML (`<html>...`) atau GIF (`GIF89a...`) atau SVG (`<svg...`) pada ekstensi `.jpg` ditolak.
7. `ErrObjectNotFound` ditolak.
8. Tambah 2 test di file yang sama (atau `media_handler_test.go`) untuk `CreateSignedUploadURL?purpose=avatar`: menolak `.gif`, `.svg`, `.pdf`, dan ukuran `> 5 MB`, serta meloloskan `.jpg` 100 KB.

### Acceptance Criteria & Verifikasi Task 1
- [ ] `ValidateAvatarImageMagicBytes` menolak GIF/SVG/HTML dan meloloskan JPEG/PNG/WebP/HEIC.
- [ ] `purpose=avatar` membatasi ukuran ≤ 5 MB pada signed upload URL maupun multipart upload.
- [ ] `R2GroupAvatarVerifier` lulus seluruh 7 kasus keamanan di atas.
- **Verifikasi:**
  ```bash
  cd backend && go vet ./internal/store ./internal/api && go test -v ./internal/store -run TestUploadTicket && go test -v ./internal/api -run "TestR2GroupAvatarVerifier|TestMediaHandler"
  ```

---

## Task 2: Backend Store (`UpdateGroupInfoEx`), Service (`remove_avatar`, `edit_info`, R2 Release) & WS Event `group_info_updated`

**Ukuran Scope:** Medium (6 file)
**Dependensi:** Task 1

### File yang Disentuh
1. `backend/internal/ws/message.go`
2. `backend/internal/store/group_store.go`
3. `backend/internal/store/sql_group_store.go`
4. `backend/internal/group/entity.go`
5. `backend/internal/group/infra/sql_repository.go`
6. `backend/internal/group/service.go`

### Do-Not-Touch List
- **JANGAN** ubah signature method lama `GroupStore.UpdateGroupInfo`, `GroupRepository.UpdateGroupInfo`, atau `SQLGroupStore.UpdateGroupInfo`. Biarkan tetap ada dan mendelegasikan ke `UpdateGroupInfoEx` agar 0 mock/test lama rusak.
- **JANGAN** ubah perilaku `avatar_url == ""` dengan `remove_avatar == false` (wajib tetap mempertahankan avatar lama!).

### Kontrak & Langkah Implementasi Eksak

#### 2.1 `backend/internal/ws/message.go`
Di blok event grup (setelah `TypeGroupRestored` sekitar baris 30), tambahkan:
```go
	TypeGroupInfoUpdated MessageType = "group_info_updated" // metadata grup (nama/deskripsi/avatar) diperbarui oleh creator/admin
```

#### 2.2 `backend/internal/store/group_store.go` & `backend/internal/store/sql_group_store.go`
Tambahkan struct opsi di `backend/internal/store/group_store.go`:
```go
// UpdateGroupInfoOptions memuat parameter fleksibel untuk memperbarui info grup induk/subgrup.
// RemoveAvatar=true menghapus avatar_url secara eksplisit (tidak bergantung pada avatar_url kosong).
// Avatar-only mode aktif saat Title kosong, DescriptionSet=false, dan (AvatarURL != "" || RemoveAvatar).
type UpdateGroupInfoOptions struct {
	ConversationID string
	ActorUserID    string
	Title          string
	Description    string
	DescriptionSet bool
	AvatarURL      string
	RemoveAvatar   bool
	IsPublic       *bool
	GroupUsername  *string
}
```
Tambahkan `UpdateGroupInfoEx(ctx context.Context, opts UpdateGroupInfoOptions) error` pada interface `GroupStore` (jika semua implementasi `GroupStore` hanya `SQLGroupStore` — verifikasi dulu dengan `grep -rn "UpdateGroupInfo(" backend/internal/store/` sebelum menambahkan ke interface; jika ada mock lain, taruh sebagai method pada `*SQLGroupStore` saja).

Pada `backend/internal/store/sql_group_store.go`:
- Implementasikan `func (s *SQLGroupStore) UpdateGroupInfoEx(ctx context.Context, opts UpdateGroupInfoOptions) error`:
  1. Pakai `ctx, cancel := context.WithTimeout(ctx, 5*time.Second); defer cancel()`.
  2. Cek `pending_deletion`: jika `status == "pending_deletion"` → return `ErrGroupPendingDeletion`.
  3. Cek `actorRole, err := s.GetUserRoleInGroup(opts.ConversationID, opts.ActorUserID)`: jika `err != nil || (actorRole != "creator" && actorRole != "admin")` → return `ErrUnauthorizedGroup`.
  4. Hitung `trimmedTitle := strings.TrimSpace(opts.Title)` dan `avatarOnly := trimmedTitle == "" && !opts.DescriptionSet && opts.IsPublic == nil && opts.GroupUsername == nil && (opts.AvatarURL != "" || opts.RemoveAvatar)`.
  5. Jika `!avatarOnly && trimmedTitle == ""` → return `errors.New("nama grup tidak boleh kosong")`.
  6. Jika `avatarOnly`: jalankan 1 query ringan yang **TIDAK menyentuh** `title`, `description`, `is_public`, `group_username`:
     - Saat `opts.RemoveAvatar`: `UPDATE conversations SET avatar_url = '', updated_at = ? WHERE id = ? AND type = 'group'`
     - Saat `!opts.RemoveAvatar`: `UPDATE conversations SET avatar_url = ?, updated_at = ? WHERE id = ? AND type = 'group'`
     (Gunakan rebind `$1, $2` untuk `s.driverName == "postgres"`!)
  7. Jika `!avatarOnly`:
     - Validasi keunikan `group_username` (persis sama dengan kode sekarang).
     - Query `UPDATE conversations`:
       - Jika `opts.RemoveAvatar`: `avatar_url = ''`
       - Jika `!opts.RemoveAvatar`: `avatar_url = COALESCE(NULLIF(?, ''), avatar_url)`
       - Untuk `description`: jika `opts.DescriptionSet` → `description = ?`, jika tidak → pertahankan `description`.
       - Untuk `is_public` & `group_username`: tetap `COALESCE(?, ...)`.
- Ubah `UpdateGroupInfo(...)` lama menjadi wrapper tipis:
  ```go
  func (s *SQLGroupStore) UpdateGroupInfo(conversationID, actorUserID, title, description, avatarURL string, isPublic *bool, groupUsername *string) error {
  	return s.UpdateGroupInfoEx(context.Background(), UpdateGroupInfoOptions{
  		ConversationID: conversationID,
  		ActorUserID:    actorUserID,
  		Title:          title,
  		Description:    description,
  		DescriptionSet: true,
  		AvatarURL:      avatarURL,
  		IsPublic:       isPublic,
  		GroupUsername:  groupUsername,
  	})
  }
  ```

#### 2.3 `backend/internal/group/entity.go`
Tambahkan sentinel errors & field baru pada `UpdateGroupInput`:
```go
	ErrAvatarConflict      = errors.New("avatar_url dan remove_avatar tidak boleh dikirim bersamaan")
	ErrInvalidGroupAvatar  = errors.New("URL avatar grup tidak valid")
	ErrAvatarMainGroupOnly = errors.New("foto hanya dapat diubah pada grup induk")
```
Pada `UpdateGroupInput`:
```go
type UpdateGroupInput struct {
	ConversationID string
	ActorUserID    string
	Title          string
	Description    string
	DescriptionSet bool
	AvatarURL      string
	RemoveAvatar   bool
	IsPublic       *bool
	GroupUsername  *string
}
```

#### 2.4 `backend/internal/group/infra/sql_repository.go`
Tambahkan method forwarding pada `*SQLGroupRepository`:
```go
func (r *SQLGroupRepository) UpdateGroupInfoEx(ctx context.Context, opts store.UpdateGroupInfoOptions) error {
	return r.groupStore.UpdateGroupInfoEx(ctx, opts)
}
```

#### 2.5 `backend/internal/group/service.go`
1. Tambahkan 2 optional interfaces + setters pada `GroupService`:
   ```go
   // GroupAvatarVerifier memverifikasi keamanan avatar grup pasca-upload R2.
   type GroupAvatarVerifier interface {
   	VerifyGroupAvatar(ctx context.Context, actorUserID, actorTenantID, avatarURL string) error
   }

   // EditInfoPermissionChecker memeriksa hak efektif edit_info admin pada grup induk.
   type EditInfoPermissionChecker interface {
   	EffectiveAdminPermissions(ctx context.Context, groupID, userID string) (role string, perms store.AdminPermissions, err error)
   }
   ```
   Tambahkan field `avatarVerifier GroupAvatarVerifier` & `permChecker EditInfoPermissionChecker` pada struct `GroupService`, beserta setter `SetAvatarVerifier` & `SetPermissionChecker`.
   Tambahkan optional interface internal:
   ```go
   type groupInfoExRepo interface {
   	UpdateGroupInfoEx(ctx context.Context, opts store.UpdateGroupInfoOptions) error
   }
   ```
2. Perketat `isSafeGroupAvatarURL(raw string) bool`:
   - Tolak jika mengandung `\r`, `\n`, `\x00`, atau `\t`.
   - Untuk `emoji:`: pastikan `strings.TrimSpace(strings.TrimPrefix(u, "emoji:")) != ""` dan `len(u) <= 64`.
   - Untuk `https://` / `http://`: tolak jika mengandung spasi, `url.Parse` error, `parsed.Host == ""`, atau `parsed.User != nil` (userinfo spoof).
   - Pastikan seluruh kasus valid di `TestWave3_IsSafeGroupAvatarURL` tetap LOLOS 100%!
3. Pada `CreateGroup`:
   - Jika `input.AvatarURL != ""`:
     - Validasi `isSafeGroupAvatarURL(input.AvatarURL)` → jika gagal, return `fmt.Errorf("%w", ErrInvalidGroupAvatar)`.
     - Jika `s.avatarVerifier != nil`: panggil `s.avatarVerifier.VerifyGroupAvatar(ctx, input.CreatorID, tenant.FromContext(ctx), input.AvatarURL)` → jika gagal, return `fmt.Errorf("%w: %v", ErrInvalidGroupAvatar, err)`.
4. Pada `UpdateGroupInfo`:
   - Trim `input.AvatarURL = strings.TrimSpace(input.AvatarURL)`.
   - Jika `input.AvatarURL != "" && input.RemoveAvatar` → return `ErrAvatarConflict`.
   - Jika `strings.HasPrefix(input.ConversationID, "sub_") && (input.AvatarURL != "" || input.RemoveAvatar)` → return `ErrAvatarMainGroupOnly`.
   - Validasi `Title` (jika tidak kosong, `<= 128`) & `Description` (`<= maxGroupDescriptionRunes`).
   - Penegakan RBAC `edit_info` pada grup induk (`grp_`):
     ```go
     if s.permChecker != nil && strings.HasPrefix(input.ConversationID, "grp_") {
     	role, perms, perr := s.permChecker.EffectiveAdminPermissions(ctx, input.ConversationID, input.ActorUserID)
     	if perr != nil || (role != "creator" && !(role == "admin" && perms.EditInfo)) {
     		return store.ErrUnauthorizedGroup
     	}
     }
     ```
   - Validasi format `input.AvatarURL`: jika `input.AvatarURL != "" && !isSafeGroupAvatarURL(input.AvatarURL)` → return `ErrInvalidGroupAvatar`.
   - Ambil `prev` (`s.repo.GetGroupSummary(input.ConversationID)`) SEKALI untuk:
     - Isolasi tenant: jika `prev != nil && prev.TenantID != "" && callerTenant != "" && prev.TenantID != callerTenant` → return `store.ErrUnauthorizedGroup`.
     - Simpan `oldAvatar = prev.AvatarURL`.
   - Verifikasi R2 (fast-path: hanya bila `input.AvatarURL != ""` dan `input.AvatarURL != oldAvatar` dan `s.avatarVerifier != nil`):
     - Panggil `s.avatarVerifier.VerifyGroupAvatar(ctx, input.ActorUserID, callerTenant, input.AvatarURL)` → jika error, return `fmt.Errorf("%w: %v", ErrInvalidGroupAvatar, err)`.
   - Jalankan persistensi:
     - Jika `exRepo, ok := s.repo.(groupInfoExRepo); ok`: panggil `exRepo.UpdateGroupInfoEx(ctx, store.UpdateGroupInfoOptions{...})` (dengan `DescriptionSet: input.DescriptionSet || input.Description != ""`).
     - Else (mock lama di unit test): panggil `s.repo.UpdateGroupInfo(...)`.
   - Lepas media lama via `MediaReleaser` (best-effort, **hanya setelah DB update sukses**):
     - Jika `s.releaser != nil && oldAvatar != ""` dan (`input.RemoveAvatar` || (`input.AvatarURL != "" && oldAvatar != input.AvatarURL`)) → panggil `s.releaser.Release(ctx, oldAvatar)`.
   - Cabut invite link jika `isPublic` jadi `true` (tetap seperti sekarang).
   - Broadcast pesan sistem + WS event `TypeGroupInfoUpdated`:
     - Tentukan apakah perubahan ini **khusus foto**:
       ```go
       avatarOnlyChange := strings.TrimSpace(input.Title) == "" && !input.DescriptionSet && input.IsPublic == nil && input.GroupUsername == nil
       if !avatarOnlyChange && prev != nil && (input.AvatarURL != "" || input.RemoveAvatar) {
       	titleSame := strings.TrimSpace(input.Title) == strings.TrimSpace(prev.Title)
       	descSame := !input.DescriptionSet || input.Description == prev.Description
       	pubSame := input.IsPublic == nil || *input.IsPublic == prev.IsPublic
       	userSame := input.GroupUsername == nil || *input.GroupUsername == prev.GroupUsername
       	avatarOnlyChange = titleSame && descSame && pubSame && userSame
       }
       ```
     - Pesan sistem:
       - Jika `avatarOnlyChange && input.RemoveAvatar`: `fmt.Sprintf("%s menghapus foto grup.", actorName)`
       - Jika `avatarOnlyChange && input.AvatarURL != ""`: `fmt.Sprintf("%s mengubah foto grup.", actorName)`
       - Selain itu: `fmt.Sprintf("%s memperbarui info grup.", actorName)`
     - Kirim `s.broadcaster.BroadcastGroupSystemEvent(input.ConversationID, "group_info_updated", eventText)`.
     - Hitung `effectiveTitle` (dari `input.Title` atau fallback `prev.Title`) & `effectiveAvatar` (`""` jika `RemoveAvatar`, `input.AvatarURL` jika tidak kosong, else `oldAvatar`), lalu panggil `s.notifyGroupOwnershipEvent(input.ConversationID, ws.TypeGroupInfoUpdated, map[string]any{"group_id": input.ConversationID, "title": effectiveTitle, "avatar_url": effectiveAvatar})`.

### Acceptance Criteria & Verifikasi Task 2
- [ ] `go build ./...` di `backend/` lulus tanpa error.
- [ ] `TestUpdateGroupInfoKeepsAvatarWhenOmitted` dan `TestWave3_IsSafeGroupAvatarURL` tetap PASS 100%.
- **Verifikasi:**
  ```bash
  cd backend && go vet ./internal/ws ./internal/store ./internal/group/... && go test -v ./internal/store -run TestUpdateGroupInfo && go test -v ./internal/group -run "TestWave3|TestGroupService"
  ```

---

## Task 3: Backend HTTP Handler (`MaxBytesReader`, Kontrak JSON), Rate Limit & App Wiring

**Ukuran Scope:** Small (3 file)
**Dependensi:** Task 1, Task 2

### File yang Disentuh
1. `backend/internal/api/group_handler.go`
2. `backend/internal/app/router.go`
3. `backend/internal/app/wire.go`

### Do-Not-Touch List
- Jangan ubah method HTTP `PATCH /api/groups/{id}` atau `POST /api/groups`.
- Jangan ubah perilaku `RequireApproval` di `handleUpdateGroup`.

### Kontrak & Langkah Implementasi Eksak

#### 3.1 `backend/internal/api/group_handler.go`
- Pada `CreateGroup` (sekitar baris 128):
  - Bungkus `r.Body = http.MaxBytesReader(w, r.Body, 256<<10)`.
  - Jika `json.NewDecoder(r.Body).Decode(&req)` mengembalikan `*http.MaxBytesError` → `writeGroupJSONError(w, http.StatusRequestEntityTooLarge, "Ukuran permintaan terlalu besar")`.
  - Di mapping error `h.groupSvc.CreateGroup`: jika `errors.Is(err, group.ErrInvalidGroupAvatar)` → `writeGroupJSONError(w, http.StatusBadRequest, err.Error())`.
- Pada `handleUpdateGroup` (sekitar baris 682):
  - Bungkus `r.Body = http.MaxBytesReader(w, r.Body, 256<<10)` + tangani `*http.MaxBytesError` dengan `413`.
  - Struct payload baru (100% *backward-compatible*):
    ```go
    var req struct {
    	Title           string  `json:"title"`
    	Description     *string `json:"description"`
    	AvatarURL       string  `json:"avatar_url"`
    	RemoveAvatar    bool    `json:"remove_avatar"`
    	IsPublic        *bool   `json:"is_public"`
    	GroupUsername   *string `json:"group_username"`
    	RequireApproval *bool   `json:"require_approval"`
    }
    ```
  - Konversi ke `group.UpdateGroupInput`:
    ```go
    descVal := ""
    descSet := req.Description != nil
    if req.Description != nil {
    	descVal = *req.Description
    }
    err := h.groupSvc.UpdateGroupInfo(r.Context(), group.UpdateGroupInput{
    	ConversationID: groupID,
    	ActorUserID:    currentUserID,
    	Title:          req.Title,
    	Description:    descVal,
    	DescriptionSet: descSet,
    	AvatarURL:      req.AvatarURL,
    	RemoveAvatar:   req.RemoveAvatar,
    	IsPublic:       req.IsPublic,
    	GroupUsername:  req.GroupUsername,
    })
    ```
  - Mapping error lengkap (periksa urutan sebelum fallback `400`):
    - `store.ErrUnauthorizedGroup` → `403` (`"Hanya Pembuat atau Admin dengan izin edit info yang dapat memperbarui grup"`)
    - `store.ErrGroupPendingDeletion` → `409` (`code: "group_pending_deletion"`)
    - `store.ErrPaidGroupPublic` → `409` (`code: "paid_group_public"`)
    - `store.ErrGroupUsernameTaken` → `409`
    - `group.ErrAvatarConflict` → `400` (`code: "avatar_conflict"`)
    - `group.ErrAvatarMainGroupOnly` → `400` (`code: "avatar_main_group_only"`)
    - `group.ErrInvalidGroupAvatar` → `400` (`code: "invalid_group_avatar"`)
  - Response `200 OK` tetap mempertahankan `{"success": true, "message": "Info grup berhasil diperbarui"}`.

#### 3.2 `backend/internal/app/router.go`
Di blok `if a.GroupHandler != nil` (sekitar baris 350–390):
- Tambah `groupCreateLimiter := ratelimit.NewIPRateLimiter(15, 10*time.Minute)` untuk `POST /api/groups` (`UserRateLimitMsg(..., "Terlalu banyak pembuatan grup, coba lagi sebentar.", 120)`).
- Tambah `groupEditLimiter := ratelimit.NewIPRateLimiter(30, 10*time.Minute)` untuk `PATCH /api/groups/{id}` (hanya saat `r.Method == http.MethodPatch && !strings.Contains(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/groups/"), "/"), "/")`) dengan pesan `"Terlalu banyak perubahan info grup, coba lagi sebentar."` dan `Retry-After: 60`.

#### 3.3 `backend/internal/app/wire.go`
Di sekitar baris 431–444 (tempat `groupSvc` & `app.GroupHandler` dirakit):
- Panggil `groupSvc.SetPermissionChecker(permStore)` (saat `permStore != nil`).
- Bila `r2Storage != nil`: panggil `groupSvc.SetAvatarVerifier(api.NewR2GroupAvatarVerifier(r2Storage, uploadTicketStore))` (cek nama variabel `r2Storage` dan `uploadTicketStore` di `wire.go` sekitar baris 380–450 dan 720–730 sebelum menulis — jangan menebak nama variabel!).

### Acceptance Criteria & Verifikasi Task 3
- [ ] `wire.go` memasang `permStore` dan `R2GroupAvatarVerifier` pada `groupSvc` tanpa siklus dependensi.
- [ ] Body >256 KB di `CreateGroup` / `handleUpdateGroup` ditolak `413`.
- [ ] Rate limiter aktif untuk `POST /api/groups` dan `PATCH /api/groups/{id}`.
- **Verifikasi:**
  ```bash
  cd backend && go vet ./... && go build ./...
  ```

---

## Task 4: Backend Regression, RBAC & Security Test Suite

**Ukuran Scope:** Small/Medium (4 file tes)
**Dependensi:** Task 1, Task 2, Task 3

### File yang Disentuh
1. `backend/internal/store/group_store_test.go`
2. `backend/internal/group/avatar_wave3_test.go`
3. `backend/internal/group/service_test.go`
4. `backend/internal/api/group_handler_test.go`

### Kasus Uji Wajib (Semua Harus Tertulis & Lulus)
1. **`group_store_test.go`:**
   - `TestUpdateGroupInfoKeepsAvatarWhenOmitted` (existing — JANGAN diubah, wajib tetap lulus!).
   - `TestUpdateGroupInfoEx_RemoveAvatar`: membuat grup dengan avatar R2/emoji → panggil `UpdateGroupInfoEx` dengan `RemoveAvatar: true` → `avatar_url == ""` di DB.
   - `TestUpdateGroupInfoEx_AvatarOnlyPreservesTitleAndDescription`: ubah hanya `AvatarURL` / `RemoveAvatar` dengan `Title: ""`, `DescriptionSet: false` → `title`, `description`, `is_public`, `group_username` lama 100% utuh.
   - `TestUpdateGroupInfoEx_RejectsPendingDeletion`: grup berstatus `pending_deletion` ditolak `ErrGroupPendingDeletion`.
2. **`avatar_wave3_test.go`:**
   - Tambah kasus berbahaya baru: `"emoji:   "`, `"https://user:pass@media.wuzzhub.id/a.jpg"`, `"https://media.wuzzhub.id/a.jpg\r\nX-Inject: 1"`, `"https://media.wuzzhub.id/a b.jpg"` — semuanya wajib ditolak `isSafeGroupAvatarURL`.
3. **`service_test.go`:**
   - `TestGroupService_UpdateAvatar_ReleasesOldMediaOnReplaceAndRemove`: verifikasi `MediaReleaser.Release` dipanggil dengan `oldAvatar` saat diganti DAN saat `RemoveAvatar: true`, dan **tidak** dipanggil saat avatar tidak berubah.
   - `TestGroupService_UpdateAvatar_ConflictAndSubGroupRejected`: `AvatarURL != "" && RemoveAvatar == true` → `ErrAvatarConflict`; `sub_` dengan `AvatarURL` atau `RemoveAvatar` → `ErrAvatarMainGroupOnly`.
   - `TestGroupService_UpdateAvatar_EnforcesEditInfoPermission`: Creator boleh; Admin dengan `EditInfo: true` boleh; Admin dengan `EditInfo: false` ditolak `store.ErrUnauthorizedGroup`.
   - `TestGroupService_UpdateAvatar_VerifierCalledOnlyOnNewAvatar`: `VerifyGroupAvatar` dipanggil pada `CreateGroup` dan `UpdateGroupInfo` ketika `AvatarURL` baru != `oldAvatar`, dan **dilewati** ketika `AvatarURL == oldAvatar` atau `RemoveAvatar == true`.
   - `TestGroupService_UpdateAvatar_SystemMessageAndWSEvent`: avatar-only ganti mengirim `"<Nama> mengubah foto grup."`, avatar-only hapus mengirim `"<Nama> menghapus foto grup."`, dan `NotifyUsers` menerima `ws.TypeGroupInfoUpdated` dengan `Metadata["group_id"]` dan `Metadata["avatar_url"]`.
4. **`group_handler_test.go`:**
   - `PATCH /api/groups/{id}` dengan `{"remove_avatar": true}` → `200 OK`.
   - `PATCH /api/groups/{id}` dengan `{"avatar_url":"https://media.wuzzhub.id/a.jpg","remove_avatar":true}` → `400` (`avatar_conflict`).
   - `PATCH /api/groups/{id}` dengan body > 256 KB → `413`.
   - `PATCH /api/groups/{id}` oleh admin tanpa `edit_info` → `403`.

### CHECKPOINT 1 (Gerbang Backend — WAJIB LULUS SEBELUM LANJUT KE FASE 2)
```bash
cd backend && go vet ./... && go test -v ./internal/store ./internal/group ./internal/api && go test ./...
```

---

# FASE 2 — MOBILE FOUNDATION (API, UPLOAD HELPER, i18n & PICKER SHEET)

---

## Task 5: Mobile API Types/Client (`purpose=avatar`, `remove_avatar`), Shared `groupAvatar` Utils/Upload & Unit Test

**Ukuran Scope:** Medium (6 file: 3 edit + 3 file baru)
**Dependensi:** Checkpoint 1

### File yang Disentuh
1. `mobile/src/api/media.ts`
2. `mobile/src/api/types.ts`
3. `mobile/src/api/groups.ts`
4. `mobile/src/utils/groupAvatar.ts` *(BARU — pure functions, aman di Node harness)*
5. `mobile/src/services/groupAvatarUpload.ts` *(BARU — Expo image prep + upload)*
6. `mobile/scripts/test/group-avatar.test.js` *(BARU)*

### Do-Not-Touch List
- Jangan ubah `uploadVideo`, `prepareImageForUpload`, atau `EditProfileModal.tsx`.
- Jangan ubah `groupsApi.createGroup` signature yang dipakai `NewGroupScreen` (cukup gunakan field `avatar_url?: string` yang sudah ada di `CreateGroupRequest`).

### Kontrak & Langkah Implementasi Eksak

#### 5.1 `mobile/src/api/media.ts`
Ubah parameter `purpose` di `uploadMedia` (sekitar baris 49–56):
```ts
    purpose?: 'feed' | 'avatar'
```
Sesuaikan fallback prefix nama file:
```ts
    const fallbackPrefix = purpose === 'feed' ? 'feed' : purpose === 'avatar' ? 'avatar' : 'media';
    const cleanMimeType = mimeType || (purpose === 'feed' || purpose === 'avatar' ? 'image/jpeg' : 'application/octet-stream');
    const safeFileName =
      purpose === 'feed' || purpose === 'avatar' || cleanMimeType.toLowerCase().startsWith('image/')
        ? normalizeImageFileName(fileName, cleanMimeType, fallbackPrefix)
        : fileName;
```

#### 5.2 `mobile/src/api/types.ts` & `mobile/src/api/groups.ts`
Perluas `UpdateGroupInfoRequest` (sekitar baris 420 di `types.ts`) agar mendukung pembaruan lengkap maupun avatar-only:
```ts
export interface UpdateGroupInfoRequest {
  title?: string;
  description?: string;
  avatar_url?: string;
  remove_avatar?: boolean;
  is_public?: boolean;
  group_username?: string;
  require_approval?: boolean;
}
```
Pada `mobile/src/api/groups.ts`, tambahkan helper eksplisit (memakai `PATCH /api/groups/{id}` yang sama):
```ts
  async updateGroupAvatar(
    groupId: string,
    avatarUrl: string
  ): Promise<{ success: boolean; message: string }> {
    return this.updateGroupInfo(groupId, { avatar_url: avatarUrl });
  },

  async removeGroupAvatar(
    groupId: string
  ): Promise<{ success: boolean; message: string }> {
    return this.updateGroupInfo(groupId, { remove_avatar: true });
  },
```

#### 5.3 `mobile/src/services/groupAvatarUpload.ts` *(BARU)*
Buat 2 bagian yang sangat bersih:
1. **Pure utility functions** (dapat di-load di Node test harness `scripts/test/_harness.js` tanpa ketergantungan Expo native!):
   - Pertimbangkan menaruh pure helpers di `mobile/src/utils/groupAvatar.ts` ATAU memisahkan pure helpers vs Expo upload:
   - **CATATAN PENTING UNTUK HARNESS TEST (`scripts/test/_harness.js`):** Harness Node menjalankan TypeScript secara langsung dan tidak meng-import modul Expo native (`expo-file-system`, `react-native-compressor`). Karena itu, letakkan **pure functions** di **`mobile/src/utils/groupAvatar.ts`** dan upload orchestration di **`mobile/src/services/groupAvatarUpload.ts`**! *(Total file Task 5 = 6 file — tetap dalam batas ≤6 file!)*
   - Cek isi eksak **`mobile/src/utils/groupAvatar.ts`**:
     ```ts
     export function isRemoteGroupPhotoUrl(url?: string | null): boolean {
       if (!url) return false;
       const trimmed = url.trim();
       return trimmed.startsWith('https://') || trimmed.startsWith('http://');
     }

     export function isLocalGroupPhotoUri(url?: string | null): boolean {
       if (!url) return false;
       const trimmed = url.trim();
       return trimmed.startsWith('file://') || trimmed.startsWith('content://');
     }

     export function isGroupEmojiAvatar(url?: string | null): boolean {
       if (!url) return false;
       const trimmed = url.trim();
       return trimmed.startsWith('emoji:') && trimmed.slice('emoji:'.length).trim().length > 0;
     }

     export function hasGroupAvatar(url?: string | null): boolean {
       return isRemoteGroupPhotoUrl(url) || isLocalGroupPhotoUri(url) || isGroupEmojiAvatar(url);
     }

     /**
      * Menyelesaikan bug ghost-avatar di ChatScreen:
      * - Jika groupDetails sudah termuat dari server, nilai avatar_url-nya (termasuk '') adalah sumber kebenaran.
      * - Hanya fallback ke conversationAvatar saat groupDetails belum termuat (null/undefined).
      */
     export function resolveDisplayedGroupAvatarUrl(
       groupDetails: { avatar_url?: string | null } | null | undefined,
       fallbackConversationAvatar?: string | null
     ): string {
       if (groupDetails) {
         return typeof groupDetails.avatar_url === 'string' ? groupDetails.avatar_url.trim() : '';
       }
       return typeof fallbackConversationAvatar === 'string' ? fallbackConversationAvatar.trim() : '';
     }

     export interface GroupInfoUpdatedPayload {
       groupId: string;
       title?: string;
       avatarUrl?: string;
     }

     /** Mem-parse event WS `group_info_updated` secara defensif. */
     export function parseGroupInfoUpdatedEvent(raw: any): GroupInfoUpdatedPayload | null {
       if (!raw || typeof raw !== 'object') return null;
       const meta = raw.metadata && typeof raw.metadata === 'object' ? raw.metadata : raw;
       const groupId = typeof meta.group_id === 'string' && meta.group_id.trim()
         ? meta.group_id.trim()
         : typeof raw.room === 'string' && raw.room.trim()
           ? raw.room.trim()
           : '';
       if (!groupId) return null;
       const title = typeof meta.title === 'string' && meta.title.trim() ? meta.title.trim() : undefined;
       const avatarUrl = typeof meta.avatar_url === 'string' ? meta.avatar_url.trim() : undefined;
       return { groupId, title, avatarUrl };
     }
     ```
   - Cek isi eksak **`mobile/src/services/groupAvatarUpload.ts`**:
     ```ts
     import { mediaApi } from '../api/media';
     import { cleanupTempImageUri, prepareImageForUpload } from './imagePrep';

     export async function uploadGroupAvatarImage(sourceUri: string): Promise<string> {
       const trimmed = (sourceUri || '').trim();
       if (!trimmed) {
         throw new Error('URI foto grup tidak valid.');
       }
       let preparedUri = trimmed;
       try {
         const prepared = await prepareImageForUpload(trimmed, {
           fileName: `group_avatar_${Date.now()}.jpg`,
           mimeType: 'image/jpeg',
           profile: 'avatar',
         });
         preparedUri = prepared.uri;
         const uploadRes = await mediaApi.uploadMedia(
           prepared.uri,
           prepared.fileName,
           prepared.mimeType,
           'avatar'
         );
         if (!uploadRes?.url) {
           throw new Error('Gagal mendapatkan URL foto grup.');
         }
         return uploadRes.url;
       } finally {
         await cleanupTempImageUri(trimmed, preparedUri);
       }
     }
     ```

#### 5.4 `mobile/scripts/test/group-avatar.test.js` *(BARU)*
Ikuti persis pola `_harness.js`:
```js
'use strict';
const assert = require('assert');
const { loadFresh } = require('./_harness');

const { groupAvatar: ga } = loadFresh(['utils/groupAvatar.ts']);

assert.strictEqual(ga.isRemoteGroupPhotoUrl('https://media.wuzzhub.id/a.jpg'), true);
assert.strictEqual(ga.isRemoteGroupPhotoUrl('emoji:🔥'), false);
assert.strictEqual(ga.isRemoteGroupPhotoUrl('file:///tmp/a.jpg'), false);
assert.strictEqual(ga.isLocalGroupPhotoUri('file:///tmp/a.jpg'), true);
assert.strictEqual(ga.isGroupEmojiAvatar('emoji:🚀'), true);
assert.strictEqual(ga.isGroupEmojiAvatar('emoji:   '), false);
assert.strictEqual(ga.hasGroupAvatar('emoji:🚀'), true);
assert.strictEqual(ga.hasGroupAvatar(''), false);

// Anti ghost-avatar: groupDetails.avatar_url === '' TIDAK boleh jatuh ke URL lama conversation!
assert.strictEqual(
  ga.resolveDisplayedGroupAvatarUrl({ avatar_url: '' }, 'https://media.wuzzhub.id/old.jpg'),
  ''
);
assert.strictEqual(
  ga.resolveDisplayedGroupAvatarUrl(null, 'https://media.wuzzhub.id/old.jpg'),
  'https://media.wuzzhub.id/old.jpg'
);
assert.strictEqual(
  ga.resolveDisplayedGroupAvatarUrl({ avatar_url: 'https://media.wuzzhub.id/new.jpg' }, 'https://media.wuzzhub.id/old.jpg'),
  'https://media.wuzzhub.id/new.jpg'
);

// Parser WS group_info_updated
const parsed = ga.parseGroupInfoUpdatedEvent({
  room: 'grp_123',
  metadata: { group_id: 'grp_123', title: 'Tim Inti', avatar_url: '' },
});
assert.deepStrictEqual(parsed, { groupId: 'grp_123', title: 'Tim Inti', avatarUrl: '' });
assert.strictEqual(ga.parseGroupInfoUpdatedEvent({}), null);
console.log('group-avatar.test.js OK');
```

### Acceptance Criteria & Verifikasi Task 5
- [ ] `npx tsc --noEmit` lulus 0 error.
- [ ] `node scripts/test/group-avatar.test.js` lulus 100%.
- **Verifikasi:**
  ```bash
  cd mobile && npx tsc --noEmit && node scripts/test/group-avatar.test.js
  ```

---

## Task 6: Mobile i18n Locales (ID/EN), `serverMessages.ts` & Unit Test

**Ukuran Scope:** Medium (6 file)
**Dependensi:** Task 5

### File yang Disentuh
1. `mobile/src/i18n/locales/id/chat.ts`
2. `mobile/src/i18n/locales/en/chat.ts`
3. `mobile/src/i18n/serverMessages.ts`
4. `mobile/src/i18n/locales/id/groups.ts`
5. `mobile/src/i18n/locales/en/groups.ts`
6. `mobile/scripts/test/server-messages.test.js`

### Kontrak Kunci i18n Eksak
- Di `id/chat.ts` & `en/chat.ts`:
  - `'chat.system.avatarUpdated'`: ID `'{{actor}} mengubah foto grup.'` / EN `'{{actor}} changed the group photo.'`
  - `'chat.system.avatarRemoved'`: ID `'{{actor}} menghapus foto grup.'` / EN `'{{actor}} removed the group photo.'`
- Di `mobile/src/i18n/serverMessages.ts` (tepat di sekitar baris 38 bersama `memperbarui info grup`):
  ```ts
  [/^(?<actor>.+) mengubah foto grup\.$/, 'chat.system.avatarUpdated'],
  [/^(?<actor>.+) menghapus foto grup\.$/, 'chat.system.avatarRemoved'],
  ```
- Di `id/groups.ts` & `en/groups.ts` (tambahkan pasangan persis di KEDUA file):
  - `'groups.avatar.sheetTitle'`: `'Foto Grup'` / `'Group Photo'`
  - `'groups.avatar.viewPhoto'`: `'Lihat Foto'` / `'View Photo'`
  - `'groups.avatar.takePhoto'`: `'Ambil dari Kamera'` / `'Take Photo'`
  - `'groups.avatar.chooseGallery'`: `'Pilih dari Galeri'` / `'Choose from Gallery'`
  - `'groups.avatar.removePhoto'`: `'Hapus Foto Grup'` / `'Remove Group Photo'`
  - `'groups.avatar.changePhoto'`: `'Ubah Foto'` / `'Change Photo'`
  - `'groups.avatar.addPhoto'`: `'Tambah Foto'` / `'Add Photo'`
  - `'groups.avatar.removeConfirmTitle'`: `'Hapus Foto Grup?'` / `'Remove Group Photo?'`
  - `'groups.avatar.removeConfirmBody'`: `'Foto grup akan dihapus dan kembali ke avatar inisial bawaan.'` / `'The group photo will be removed and reset to the default initials avatar.'`
  - `'groups.avatar.removeConfirmAction'`: `'Hapus'` / `'Remove'`
  - `'groups.avatar.cameraPermissionTitle'`: `'Izin Kamera Dibutuhkan'` / `'Camera Permission Required'`
  - `'groups.avatar.cameraPermissionBody'`: `'Izinkan akses kamera untuk mengambil foto grup.'` / `'Please allow camera access to take a group photo.'`
  - `'groups.avatar.galleryPermissionTitle'`: `'Izin Galeri Dibutuhkan'` / `'Gallery Permission Required'`
  - `'groups.avatar.galleryPermissionBody'`: `'Izinkan akses galeri untuk memilih foto grup.'` / `'Please allow photo library access to choose a group photo.'`
  - `'groups.avatar.uploadFailed'`: `'Gagal mengunggah foto grup. Coba lagi.'` / `'Failed to upload group photo. Please try again.'`
  - `'groups.avatar.removeFailed'`: `'Gagal menghapus foto grup. Coba lagi.'` / `'Failed to remove group photo. Please try again.'`
  - `'groups.avatar.cameraError'`: `'Gagal membuka kamera perangkat.'` / `'Unable to open device camera.'`
  - `'groups.avatar.galleryError'`: `'Gagal membuka galeri foto.'` / `'Unable to open photo library.'`
- Di `mobile/scripts/test/server-messages.test.js`: tambah assertion untuk `'Budi mengubah foto grup.'` & `'Budi menghapus foto grup.'` pada bahasa `'id'` dan `'en'`.

### Verifikasi Task 6
```bash
cd mobile && npx tsc --noEmit && node scripts/test/server-messages.test.js && node scripts/test/i18n.test.js
```

---

## Task 7: Reusable `GroupAvatarPickerSheet` & `Avatar.tsx` Local URI Preview

**Ukuran Scope:** Small (3 file: 1 baru + 2 edit)
**Dependensi:** Task 5, Task 6

### File yang Disentuh
1. `mobile/src/components/group/GroupAvatarPickerSheet.tsx` *(BARU)*
2. `mobile/src/components/group/index.ts`
3. `mobile/src/components/Avatar.tsx`

### Do-Not-Touch List
- Jangan ubah tampilan avatar inisial, warna palet WCAG AA, badge unread, atau rendering `emoji:` di `Avatar.tsx`.

### Kontrak & Standar UI Wajib (`mobile/DESIGN.md` Bagian 9 + Dual-Platform Rule 5 & 6)
1. **`mobile/src/components/Avatar.tsx`** (sekitar baris 92–97):
   - Izinkan URI gambar lokal `file://` dan `content://` selain `http://` dan `https://`:
     ```ts
     const hasValidImageUri =
       !hasImageError &&
       !!avatarUrl &&
       avatarUrl.trim().length > 0 &&
       (avatarUrl.startsWith('http://') ||
         avatarUrl.startsWith('https://') ||
         avatarUrl.startsWith('file://') ||
         avatarUrl.startsWith('content://'));
     ```
   - Gunakan `cachePolicy="memory-disk"` pada `<Image ... />` `expo-image`.
2. **`mobile/src/components/group/GroupAvatarPickerSheet.tsx`** *(BARU, ~210 baris)*:
   - Export interface:
     ```ts
     export interface GroupAvatarPickerSheetProps {
       visible: boolean;
       /** True jika avatar saat ini adalah foto remote/lokal (bukan emoji/kosong) untuk menampilkan "Lihat Foto". */
       hasPhoto: boolean;
       /** True jika avatar saat ini ada (foto ATAU emoji:) untuk menampilkan "Hapus Foto Grup". */
       hasAnyAvatar: boolean;
       /** True jika user berhak mengubah/menghapus foto. */
       canEdit: boolean;
       busy?: boolean;
       onClose: () => void;
       onViewPhoto?: () => void;
       onPickedUri: (uri: string) => void;
       onRemovePhoto: () => void;
     }
     ```
   - **Wajib memenuhi standar Flush-Bottom Sheet:**
     - `<Modal visible={visible} transparent animationType="slide" statusBarTranslucent={true} onRequestClose={() => { if (!busy) onClose(); }}>`
     - `<KeyboardAvoidingView style={{ flex: 1, justifyContent: 'flex-end' }} behavior={Platform.OS === 'ios' ? 'padding' : 'height'}>`
     - Backdrop: `<Pressable style={[StyleSheet.absoluteFill, styles.backdrop]} onPress={() => { if (!busy) onClose(); }} />`
     - Sheet card menempel rapat di bawah (`borderTopLeftRadius: radius.xl, borderTopRightRadius: radius.xl, paddingBottom: Math.max(insets.bottom, spacing.lg)`).
     - 0 raw hex (semua memakai token `colors.*` dari `useTheme()`), 0 raw emoji untuk ikon (pakai `<Icon name="image" | "camera" | "trash" | "close" />` — periksa nama ikon yang tersedia di `mobile/src/components/Icon.tsx` sebelum menulis!).
     - Baris aksi (hanya tampil sesuai izin/kondisi):
       1. *Lihat Foto* (jika `hasPhoto && onViewPhoto`)
       2. *Ambil dari Kamera* (jika `canEdit`) → `ImagePicker.requestCameraPermissionsAsync()` → `ImagePicker.launchCameraAsync({ mediaTypes: ['images'], quality: 0.85, allowsEditing: true, aspect: [1, 1], exif: false })` → tutup sheet lalu panggil `onPickedUri(asset.uri)`.
       3. *Pilih dari Galeri* (jika `canEdit`) → `ImagePicker.requestMediaLibraryPermissionsAsync()` → `ImagePicker.launchImageLibraryAsync({ mediaTypes: ['images'], quality: 0.85, allowsEditing: true, aspect: [1, 1], exif: false })` → tutup sheet lalu panggil `onPickedUri(asset.uri)`.
       4. *Hapus Foto Grup* (jika `canEdit && hasAnyAvatar`, teks/ikon merah `colors.colorDanger`) → tutup sheet lalu panggil `onRemovePhoto()`.
       5. Tombol *Batal* (kontras tinggi: latar `colors.bgElevated`, teks `colors.textPrimary`).
3. **`mobile/src/components/group/index.ts`**: tambahkan `export * from './GroupAvatarPickerSheet';`.

### CHECKPOINT 2 (Gerbang Mobile Foundation)
```bash
cd mobile && npx tsc --noEmit && npm run test:unit
```

---

# FASE 3 — INTEGRASI LAYAR ANDROID & SINKRONISASI REAL-TIME

---

## Task 8: `NewGroupScreen` & `EditGroupInfoModal` — Deferred Upload/Remove Foto Grup

**Ukuran Scope:** Small (2 file)
**Dependensi:** Checkpoint 2

### File yang Disentuh
1. `mobile/src/screens/NewGroupScreen.tsx`
2. `mobile/src/components/EditGroupInfoModal.tsx`

### Do-Not-Touch List
- Jangan ubah logika pencarian kontak, multi-select member, validasi `GROUP_USERNAME_REGEX`, atau toggle `is_public` / `require_approval`.

### Langkah Implementasi Eksak

#### 8.1 `mobile/src/screens/NewGroupScreen.tsx`
1. Tambah state lokal:
   - `const [pendingAvatarUri, setPendingAvatarUri] = useState<string | null>(null);`
   - `const [showAvatarSheet, setShowAvatarSheet] = useState(false);`
2. Di area input nama grup (UI bersih bergaya Telegram/WhatsApp):
   - Tambahkan tombol lingkaran pratinjau `<Avatar name={title.trim() || 'Grup'} avatarUrl={pendingAvatarUri || undefined} size={64} isGroup={true} />` dengan badge ikon kamera kecil di sudut kanan-bawah; saat ditekan buka `setShowAvatarSheet(true)` (disabled saat `isSubmitting`).
3. Di dalam `handleCreateGroup` (deferred upload):
   - Jika `pendingAvatarUri` terisi: panggil `const uploadedAvatarUrl = await uploadGroupAvatarImage(pendingAvatarUri);` **sebelum** `groupsApi.createGroup(...)`.
   - Kirim `avatar_url: uploadedAvatarUrl` (bila ada) di payload `groupsApi.createGroup(...)`.
   - Bila upload gagal, tangkap error, tampilkan `setErrorMessage(err?.message || t('groups.avatar.uploadFailed'))`, dan **JANGAN** membuat grup (user bisa coba lagi atau hapus pilihan foto).
4. Render `<GroupAvatarPickerSheet visible={showAvatarSheet} hasPhoto={!!pendingAvatarUri} hasAnyAvatar={!!pendingAvatarUri} canEdit={true} busy={isSubmitting} onClose={() => setShowAvatarSheet(false)} onPickedUri={(uri) => setPendingAvatarUri(uri)} onRemovePhoto={() => setPendingAvatarUri(null)} />`.

#### 8.2 `mobile/src/components/EditGroupInfoModal.tsx`
1. Tambah state draft foto (di dalam `EditGroupInfoSheet`, yang sudah ter-reset segar via `key` tiap kali modal dibuka):
   - `const [avatarMode, setAvatarMode] = useState<'keep' | 'replace' | 'remove'>('keep');`
   - `const [pendingAvatarUri, setPendingAvatarUri] = useState<string | null>(null);`
   - `const [showAvatarSheet, setShowAvatarSheet] = useState(false);`
   - Hitung `previewAvatarUrl`:
     - `'replace'` → `pendingAvatarUri || undefined`
     - `'remove'` → `undefined`
     - `'keep'` → `group.avatar_url || undefined`
2. Di bagian atas `ScrollView` (sebelum input Nama Grup):
   - Tampilkan pratinjau `<Avatar name={title.trim() || group.title || 'Grup'} avatarUrl={previewAvatarUrl} size={76} isGroup={true} />` + tombol teks/pil kontras tinggi (`t('groups.avatar.changePhoto')` / `t('groups.avatar.addPhoto')`) dan tombol hapus (jika `hasGroupAvatar(previewAvatarUrl)`).
   - Menekan pratinjau atau tombol ubah membuka `GroupAvatarPickerSheet`.
   - `onPickedUri`: set `pendingAvatarUri(uri)` & `setAvatarMode('replace')`.
   - `onRemovePhoto`: set `pendingAvatarUri(null)` & `setAvatarMode('remove')`.
3. Di `handleSave` (deferred upload + anti-double-submit):
   - `setIsSaving(true); savingRef.current = true;`
   - Jika `avatarMode === 'replace' && pendingAvatarUri`:
     - `uploadedUrl = await uploadGroupAvatarImage(pendingAvatarUri);`
   - Susun payload `groupsApi.updateGroupInfo(group.id, payload)`:
     - Sertakan `title`, `description`, `is_public`, `group_username`, `require_approval`.
     - Jika `avatarMode === 'replace' && uploadedUrl`: sertakan `avatar_url: uploadedUrl`.
     - Jika `avatarMode === 'remove'`: sertakan `remove_avatar: true`.
     - Jika `avatarMode === 'keep'`: **JANGAN** kirim `avatar_url` maupun `remove_avatar`.
4. Render `<GroupAvatarPickerSheet ... />`.

### Verifikasi Task 8
```bash
cd mobile && npx tsc --noEmit && npm run test:unit
```

---

## Task 9: `GroupInfoScreen` — Direct Hero Avatar Edit/View/Delete & Penegakan `edit_info` RBAC

**Ukuran Scope:** 1 file besar khusus (`mobile/src/screens/GroupInfoScreen.tsx`, 1.924 baris — baca hanya rentang baris yang dibutuhkan!)
**Dependensi:** Task 8

### File yang Disentuh
1. `mobile/src/screens/GroupInfoScreen.tsx` *(HANYA FILE INI)*

### Do-Not-Touch List
- Jangan ubah logika Member List, Mute Modal, Join Requests, Paid Group Sheet, Invite Link Sheet, Forum Modal, atau Memory Archive.

### Langkah Implementasi Eksak
1. **Import baru:**
   - `useConversations` dari `../context/ConversationContext` (untuk `refreshConversations`).
   - `GroupAvatarPickerSheet` dari `../components/group`.
   - `MediaViewerModal` dari `../components/MediaViewerModal`.
   - `uploadGroupAvatarImage` dari `../services/groupAvatarUpload`.
   - `hasGroupAvatar`, `isRemoteGroupPhotoUrl` dari `../utils/groupAvatar`.
   - `isGroupPendingDeletion` dari `../utils/groupOwnership` (cek apakah sudah di-import).
2. **State baru:**
   - `const [myAdminEditInfo, setMyAdminEditInfo] = useState<boolean>(true);`
   - `const [showAvatarSheet, setShowAvatarSheet] = useState<boolean>(false);`
   - `const [showAvatarPreview, setShowAvatarPreview] = useState<boolean>(false);`
   - `const [isUpdatingAvatar, setIsUpdatingAvatar] = useState<boolean>(false);`
   - Ambil `const { refreshConversations } = useConversations();`.
3. **Ambil izin efektif `edit_info` di `loadGroupData` (sekitar baris 185–205):**
   - Tambahkan `groupsApi.getGroupPermissions(groupId, controller.signal)` ke dalam `Promise.allSettled` yang sudah berjalan saat `isMainGroup && resolvedAdmin`!
   - Bila `permRes.status === 'fulfilled' && permRes.value`:
     - Jika `resolvedCreator`: `setMyAdminEditInfo(true)`.
     - Else jika `permRes.value.my_effective_admin_permissions`: `setMyAdminEditInfo(Boolean(permRes.value.my_effective_admin_permissions.edit_info))`.
     - Else: `setMyAdminEditInfo(Boolean(permRes.value.permissions?.default_admin_permissions?.edit_info ?? true))`.
4. **Hitung `canEditInfo` (sekitar baris 286):**
   ```ts
   const groupPendingDel = isGroupPendingDeletion(group);
   const canEditInfo = Boolean(
     isMainGroup && group && !groupPendingDel && (isCreator || (myRole === 'admin' && myAdminEditInfo))
   );
   ```
   - Gunakan `canEditInfo` untuk menampilkan tombol pensil Edit di topBar (baris ~629: ganti `isAdmin && group` menjadi `canEditInfo`).
5. **Hero Avatar Interaktif (sekitar baris 650–662):**
   - Bungkus `<Avatar ... />` dengan `<TouchableOpacity activeOpacity={0.8} disabled={isUpdatingAvatar || (!canEditInfo && !isRemoteGroupPhotoUrl(group?.avatar_url))} onPress={handleHeroAvatarPress}>`.
   - Jika `canEditInfo`: tampilkan badge kamera bulat kecil di sudut kanan-bawah avatar (`backgroundColor: colors.accentPrimary`, border `colors.bgCanvas`, `<Icon name="camera" size={14} color={colors.textOnAccent} />`).
   - Jika `isUpdatingAvatar`: tampilkan overlay gelap semi-transparan di atas avatar berisi `<ActivityIndicator size="small" color={colors.textOnAccent} />`.
6. **Handlers Hero Avatar:**
   - `handleHeroAvatarPress`:
     - Jika `canEditInfo` → `setShowAvatarSheet(true)`.
     - Else jika `isRemoteGroupPhotoUrl(group?.avatar_url)` → `setShowAvatarPreview(true)`.
   - `handleDirectAvatarPicked = useCallback(async (uri: string) => { ... })`:
     - Guard `if (isUpdatingAvatar) return;`.
     - `setIsUpdatingAvatar(true);`
     - `try`: `const uploadedUrl = await uploadGroupAvatarImage(uri);` → `await groupsApi.updateGroupAvatar(groupId, uploadedUrl);` → `await loadGroupData(false);` → `void refreshConversations(true);`.
     - `catch (err: any)`: `showAlert(t('groups.avatar.sheetTitle'), err?.detail || err?.message || t('groups.avatar.uploadFailed'));`
     - `finally`: `setIsUpdatingAvatar(false);`.
   - `handleDirectAvatarRemove = useCallback(() => { ... })`:
     - Tampilkan konfirmasi `showAlert(t('groups.avatar.removeConfirmTitle'), t('groups.avatar.removeConfirmBody'), [Batal, Hapus (destructive)])`.
     - Saat konfirmasi: lock `isUpdatingAvatar`, panggil `await groupsApi.removeGroupAvatar(groupId)`, lalu `await loadGroupData(false)` + `void refreshConversations(true)`.
7. **Sync pada `EditGroupInfoModal` `onSaved` (baris ~1480):**
   - Ubah `onSaved={() => loadGroupData(false)}` menjadi `onSaved={() => { void loadGroupData(false); void refreshConversations(true); }}`.
8. **Render Modal & BackHandler:**
   - Tambahkan `<GroupAvatarPickerSheet visible={showAvatarSheet} hasPhoto={isRemoteGroupPhotoUrl(group?.avatar_url)} hasAnyAvatar={hasGroupAvatar(group?.avatar_url)} canEdit={canEditInfo} busy={isUpdatingAvatar} onClose={() => setShowAvatarSheet(false)} onViewPhoto={() => { setShowAvatarSheet(false); setShowAvatarPreview(true); }} onPickedUri={(uri) => { void handleDirectAvatarPicked(uri); }} onRemovePhoto={handleDirectAvatarRemove} />`.
   - Tambahkan `<MediaViewerModal visible={showAvatarPreview && isRemoteGroupPhotoUrl(group?.avatar_url)} mediaUrl={isRemoteGroupPhotoUrl(group?.avatar_url) ? (group?.avatar_url || null) : null} mediaType="image" senderName={group?.title || 'Grup'} onClose={() => setShowAvatarPreview(false)} />`.
   - Daftarkan `showAvatarPreview` dan `showAvatarSheet` ke `BackHandler` di baris ~250 agar tombol Back Android menutup sheet/viewer terlebih dahulu.

### Verifikasi Task 9
```bash
cd mobile && npx tsc --noEmit && npm run test:unit
```

---

## Task 10: `ChatScreen` — Fix Ghost-Avatar & Real-Time `group_info_updated` In-Memory Patch

**Ukuran Scope:** 1 file besar khusus (`mobile/src/screens/ChatScreen.tsx`, 3.576 baris — baca hanya rentang baris ~735–760, ~650–670, ~3185–3205!)
**Dependensi:** Task 5, Task 9

### File yang Disentuh
1. `mobile/src/screens/ChatScreen.tsx` *(HANYA FILE INI)*

### Do-Not-Touch List
- Jangan ubah logika E2EE, kirim pesan, paginasi history, WebRTC call, atau keyboard avoidance di `ChatScreen.tsx`.

### Langkah Implementasi Eksak
1. **Import helper:**
   ```ts
   import { parseGroupInfoUpdatedEvent, resolveDisplayedGroupAvatarUrl } from '../utils/groupAvatar';
   ```
2. **Perbaiki bug *ghost avatar* di 2 titik:**
   - Baris ~746–748:
     ```ts
     const avatarUrl = isGroup
       ? resolveDisplayedGroupAvatarUrl(groupDetails, conversation.avatar_url || conversation.peer_avatar_url)
       : (conversation.avatar_url || conversation.peer_avatar_url || '');
     ```
   - Baris ~3194 (saat meneruskan payload ke `onOpenGroupInfo`):
     ```ts
     avatar_url: avatarUrl,
     ```
     *(Jangan pakai `avatarUrl || conversation.avatar_url`, karena itu menghidupkan kembali URL lama yang sudah dihapus!)*
3. **Listener Real-Time `group_info_updated` tanpa HTTP storm (di sekitar baris 655–665 bersama listener ownership):**
   ```ts
   useEffect(() => {
     if (!isGroup || !roomId) return;
     const unsubInfo = websocketClient.on('group_info_updated', (raw: any) => {
       const ev = parseGroupInfoUpdatedEvent(raw);
       if (!ev || ev.groupId !== roomId) return;
       setGroupDetails((prev) => {
         if (!prev) return prev;
         return {
           ...prev,
           title: ev.title ?? prev.title,
           avatar_url: ev.avatarUrl !== undefined ? ev.avatarUrl : prev.avatar_url,
         };
       });
     });
     return () => {
       unsubInfo();
     };
   }, [isGroup, roomId]);
   ```
   - **Performa:** 0 panggilan REST saat menerima event; pembaruan header chat instan `0ms`.

### Verifikasi Task 10
```bash
cd mobile && npx tsc --noEmit && npm run test:unit
```

---

## Task 11: `ConversationContext` — Real-Time `group_info_updated` Patch + Sync Unit Test

**Ukuran Scope:** Small (2 file)
**Dependensi:** Task 5, Task 10

### File yang Disentuh
1. `mobile/src/context/ConversationContext.tsx`
2. `mobile/scripts/test/group-avatar.test.js` *(perluas test)*

### Langkah Implementasi Eksak
1. Di `mobile/src/utils/groupAvatar.ts` (boleh diekspor di Task 5 atau ditambah di sini jika belum — tambah fungsi pure `applyGroupInfoUpdatedToConversations<T extends { id: string; title?: string; avatar_url?: string }>(list: T[], ev: GroupInfoUpdatedPayload): T[]`):
   - Jika tidak ada item dengan `c.id === ev.groupId`, kembalikan referensi `list` asli (anti re-render sia-sia!).
   - Jika ada, perbarui `title` (jika `ev.title` ada) dan `avatar_url` (jika `ev.avatarUrl !== undefined`, termasuk `""` saat dihapus!).
2. Di `mobile/src/context/ConversationContext.tsx` (sekitar baris 549–585):
   - Tambahkan subscription `const unsubscribeGroupInfo = websocketClient.on('group_info_updated', (raw: any) => { ... })`:
     ```ts
     const unsubscribeGroupInfo = websocketClient.on('group_info_updated', (raw: any) => {
       const ev = parseGroupInfoUpdatedEvent(raw);
       if (!ev) return;
       setConversations((previous) => applyGroupInfoUpdatedToConversations(previous, ev));
     });
     ```
   - Pastikan `unsubscribeGroupInfo()` dipanggil pada cleanup `return () => { ... }`.
   - **Performa:** 0 panggilan `refreshConversations` paksa saat event datang, mencegah lonjakan API dari seluruh anggota grup di layar beranda.
3. Di `mobile/scripts/test/group-avatar.test.js`: tambahkan assertion untuk `applyGroupInfoUpdatedToConversations` (ubah foto, hapus foto menjadi `""`, dan referensi array tetap sama saat `groupId` tidak cocok).

### CHECKPOINT 3 (Gerbang Mobile Lengkap)
```bash
cd mobile && npx tsc --noEmit && npm run test:unit
```

---

# FASE 4 — SINKRONISASI DOKUMENTASI & GERBANG AKHIR

---

## Task 12: Sinkronisasi OpenAPI (2 Salinan Identik), Dokumen Domain/API/Progress/Backlog & Final Quality Gate

**Ukuran Scope:** Dokumentasi saja (0 perubahan kode runtime)
**Dependensi:** Checkpoint 3

### Berkas Dokumentasi yang WAJIB Diperbarui
1. `docs/openapi.yaml` & `backend/internal/api/openapi.yaml`:
   - Pada `PATCH /api/groups/{id}`: perbaiki/lengkapi properti requestBody (`title`, `description`, `avatar_url`, `remove_avatar`, `is_public`, `group_username`, `require_approval`) + respons `400`, `403`, `409`, `413`.
   - Pada `POST /api/media/signed-upload-url` & `POST /api/media/upload`: tambahkan nilai `avatar` pada parameter query `purpose` (gambar statis maks 5 MB).
   - **WAJIB salin identik:** `cp docs/openapi.yaml backend/internal/api/openapi.yaml`.
2. `docs/domains/GROUP_FORUM.md`:
   - Catat kontrak ganti/hapus foto grup (`remove_avatar: true`, mode avatar-only PATCH, penegakan `edit_info`, `R2GroupAvatarVerifier`, `MediaReleaser`, pesan sistem khusus, dan WS event `group_info_updated`).
3. `docs/domains/MEDIA_LIFECYCLE.md`:
   - Catat `purpose=avatar` (maks 5 MB, gambar statis allowlist + magic bytes) dan verifikasi kepemilikan tiket `upload_tickets` pada avatar grup.
4. `docs/BACKEND_API.md`:
   - Perbarui entri `PATCH /api/groups/{id}`, `POST /api/media/signed-upload-url?purpose=avatar`, dan event WS `group_info_updated`.
5. `docs/progress/BACKEND.md`, `docs/progress/MOBILE.md`, dan `docs/PROGRESS.md`:
   - Catat perubahan, daftar berkas, bukti tes otomatis (*tes saja* — jangan tandai *terbukti* sebelum diuji di VPS/HP fisik!).
6. `docs/plans/backlog/README.md`:
   - Perbarui status butir `Ganti foto grup` (tandai status implementasi di kode `dev` *tes saja*; menunggu deploy VPS & uji perangkat).

### CHECKPOINT 4 (GERBANG AKHIR WAJIB — SEMUA HARUS LULUS 100%)
```bash
# 1. Automated Security Baseline Scan
bash .agents/skills/wuzz-chat-security/scripts/security-scan.sh

# 2. Backend Vet, Build & Full Test Suite (termasuk TestOpenAPISpecCopiesInSync)
cd backend && go vet ./... && go test -v ./...

# 3. Mobile TypeScript & Full Unit Test Suite
cd ../mobile && npx tsc --noEmit && npm run test:unit

# 4. Frontend Sanity Build (pastikan 0 regresi)
cd ../frontend && npm run build
```

### Syarat Penutupan (Phase 1 — JANGAN Commit / Deploy / Arsipkan!)
- Pastikan tidak ada server lokal yang tertinggal hidup (`fuser` jika sempat menjalankan server).
- Pastikan `git status` bersih dari file temp/rahasia/absolute path.
- Sajikan laporan ringkas ke pengguna memuat:
  1. Rincian perubahan & bukti kelulusan ke-4 gate di atas.
  2. Daftar dokumen yang diperbarui.
  3. Kotak peringatan deploy backend VPS (`ssh deploy@<VPS_IP> ./deploy-chat.sh`) dan minta izin eksplisit sebelum deploy.
  4. Pertanyaan konfirmasi: *"Apakah pekerjaan ini sudah dianggap selesai dan sesuai dengan keinginan Anda?"*
