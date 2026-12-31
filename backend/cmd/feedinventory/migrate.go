package main

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxManifestBytes = 32 << 20

// All manifests contain private references. Persist only in the operator's
// account, never in the checkout. The initial digest identifies the exact plan.
func manifestDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return "", errState
	}
	dir := filepath.Join(home, ".wuzz-feed-migrations")
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0077 != 0 {
		return "", errState
	}
	return dir, nil
}

func saveManifest(m *manifest) (string, error) {
	data, err := json.Marshal(m)
	if err != nil || len(data) > maxManifestBytes {
		return "", errState
	}
	dir, err := manifestDir()
	if err != nil {
		return "", err
	}
	id := checksum(data)
	f, err := os.OpenFile(filepath.Join(dir, id+".json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err = f.Write(data); err != nil {
		return "", err
	}
	if err = f.Sync(); err != nil {
		return "", err
	}
	d, err := os.Open(dir)
	if err != nil {
		return "", err
	}
	defer d.Close()
	if err = d.Sync(); err != nil {
		return "", err
	}
	return id, nil
}

func loadManifest(id string) (*manifest, error) {
	if len(id) != 64 {
		return nil, errState
	}
	if _, err := hex.DecodeString(id); err != nil {
		return nil, errState
	}
	dir, err := manifestDir()
	if err != nil {
		return nil, err
	}
	file := filepath.Join(dir, id+".json")
	fi, err := os.Lstat(file)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0077 != 0 || fi.Size() > maxManifestBytes {
		return nil, errState
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxManifestBytes+1))
	if err != nil || checksum(data) != id {
		return nil, errIntegrity
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func (t *transfer) prepare(ctx context.Context, db *sql.DB) (*manifest, error) {
	m := &manifest{Version: 1, Scope: t.scope}
	if err := t.checkDB(ctx, db, m, true, false); err != nil {
		return nil, err
	}
	for _, post := range m.Posts {
		for j := range post.Images {
			img := &post.Images[j]
			data, err := t.read(ctx, img.Source)
			if err != nil {
				return nil, err
			}
			img.Hash, img.Bytes = checksum(data), len(data)
		}
	}
	return m, t.validate(m)
}

func (img copySpec) check(data []byte) error {
	if len(data) != img.Bytes || checksum(data) != img.Hash {
		return errIntegrity
	}
	return nil
}

func (t *transfer) process(ctx context.Context, img copySpec, mode string) error {
	var src []byte
	var err error
	if mode != "verify" {
		src, err = t.read(ctx, img.Source)
		if err != nil {
			return err
		}
		if err := img.check(src); err != nil {
			return err
		}
		// A broken private copy must not prevent recovery of a verified source.
		if mode == "rollback" {
			return nil
		}
	}
	dst, err := t.read(ctx, img.Target)
	if errors.Is(err, errMissing) && mode == "apply" {
		if err := t.put(ctx, img.Target, src); err != nil {
			return err
		}
		dst, err = t.read(ctx, img.Target)
	}
	if err != nil {
		return err
	}
	return img.check(dst)
}

func (t *transfer) execute(ctx context.Context, db *sql.DB, m *manifest, mode string) error {
	if mode != "apply" && mode != "verify" && mode != "rollback" {
		return errState
	}
	if err := t.validate(m); err != nil {
		return err
	}
	if err := t.checkDB(ctx, db, m, false, mode != "apply"); err != nil {
		return err
	}
	for _, p := range m.Posts {
		for _, img := range p.Images {
			if err := t.process(ctx, img, mode); err != nil {
				return err
			}
		}
	}
	if mode == "verify" {
		return nil
	}
	return t.swap(ctx, db, m, mode == "rollback")
}

const migrateUsage = "Pemakaian: feedinventory migrate check | plan | verify ID | apply ID --maintenance-backup-private | rollback ID --maintenance-before-cutover"

func migrationArgs(args []string) bool {
	if len(args) == 1 {
		return args[0] == "check" || args[0] == "plan"
	}
	if len(args) == 2 {
		return args[0] == "verify"
	}
	return len(args) == 3 && ((args[0] == "apply" && args[2] == "--maintenance-backup-private") ||
		(args[0] == "rollback" && args[2] == "--maintenance-before-cutover"))
}

// Errors from drivers, HTTP and the filesystem may contain sensitive values.
func migrationError(err error) string {
	switch {
	case errors.Is(err, errConflict):
		return "Konflik kepemilikan, referensi atau antrean. Tinjau inventaris."
	case errors.Is(err, errState):
		return "Rencana, tujuan atau keadaan postingan tidak cocok. Periksa ID dan status dengan verify."
	case errors.Is(err, errIntegrity):
		return "Ukuran, format atau checksum tidak cocok. Tahan aktivasi."
	case errors.Is(err, errOrigin):
		return "Periksa asal, konfigurasi bucket privat dan format kunci lampiran."
	case errors.Is(err, errTransfer), errors.Is(err, errMissing):
		return "Pembacaan atau penyalinan objek gagal. Pertahankan maintenance dan periksa penyimpanan."
	default:
		return "Operasi gagal. Periksa status transaksi dengan verify sebelum mencoba lagi."
	}
}

// checkSources uses the same read-only snapshot and GETs as plan. Never
// persist source URLs, per-image digests or a reusable plan in this mode.
func (t *transfer) checkSources(ctx context.Context, db *sql.DB) (string, error) {
	m, err := t.prepare(ctx, db)
	if err != nil {
		return "", err
	}
	var r2, legacy int
	var r2Bytes, legacyBytes int64
	for _, post := range m.Posts {
		for _, img := range post.Images {
			if strings.HasPrefix(img.Source, t.legacy.base+"/") {
				legacy++
				legacyBytes += int64(img.Bytes)
			} else {
				r2++
				r2Bytes += int64(img.Bytes)
			}
		}
	}
	return fmt.Sprintf("Mode=check Posts=%d Images=%d R2=%d R2Bytes=%d Supabase=%d SupabaseBytes=%d Bytes=%d",
		len(m.Posts), r2+legacy, r2, r2Bytes, legacy, legacyBytes, r2Bytes+legacyBytes), nil
}

func migrate(db *sql.DB, args []string) string {
	if !migrationArgs(args) {
		return migrateUsage
	}
	t, err := configuredTransfer()
	if err != nil {
		return migrationError(err)
	}
	defer t.client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	mode := args[0]
	if mode == "check" {
		report, err := t.checkSources(ctx, db)
		if err != nil {
			switch {
			case errors.Is(err, errState):
				return "Tidak ada batch sumber yang sesuai. Periksa kembali inventaris."
			case errors.Is(err, errMissing), errors.Is(err, errTransfer):
				return "Berkas sumber hilang atau tidak dapat dibaca. Periksa akses penyimpanan."
			case errors.Is(err, errOrigin), errors.Is(err, errConflict), errors.Is(err, errIntegrity):
				return migrationError(err)
			default:
				return "Pemeriksaan baca-saja gagal. Periksa akses database dan batas waktu."
			}
		}
		fmt.Println(report)
		return ""
	}
	var id string
	var m *manifest
	if mode == "plan" {
		m, err = t.prepare(ctx, db)
		if err == nil {
			id, err = saveManifest(m)
			if err != nil {
				return "Tidak dapat menyimpan manifest lokal dengan izin privat."
			}
		}
	} else {
		id = args[1]
		m, err = loadManifest(id)
		if err != nil {
			return "Manifest tidak ditemukan, berubah atau izin berkas tidak aman."
		}
		err = t.execute(ctx, db, m, mode)
	}
	if err != nil {
		return migrationError(err)
	}
	count, bytes := 0, 0
	for _, p := range m.Posts {
		for _, img := range p.Images {
			count++
			bytes += img.Bytes
		}
	}
	fmt.Printf("Mode=%s PlanID=%s Posts=%d Images=%d Bytes=%d\n", mode, id, len(m.Posts), count, bytes)
	return ""
}
