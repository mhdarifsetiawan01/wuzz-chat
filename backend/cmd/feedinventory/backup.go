package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

// The operator helper owns this private tmpfs directory and encrypts its
// contents. Never send image bytes, identifiers or URLs to stdout.
func backupMedia(db *sql.DB) string {
	dir := os.Getenv("FEED_BACKUP_STAGE")
	if !regexp.MustCompile(`^/dev/shm/wuzz-feed-[a-zA-Z0-9_-]+$`).MatchString(dir) {
		return "Gunakan ops/feed-backup.py."
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode().Perm() != 0700 {
		return "Direktori backup tidak aman."
	}
	tr, err := configuredTransfer()
	if err != nil {
		return migrationError(err)
	}
	defer tr.client.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if err := tr.exportMedia(ctx, db, dir); err != nil {
		return "Backup sumber gagal. Periksa inventaris dan akses baca."
	}
	return ""
}

type backupImage struct {
	Post, Tenant, Owner, Source, File, SHA256, Provider string
	Position, Bytes                                     int
}

func (t *transfer) exportMedia(ctx context.Context, db *sql.DB, dir string) error {
	m := &manifest{Version: 1, Scope: t.scope}
	if err := t.checkDB(ctx, db, m, true, false); err != nil {
		return err
	}
	// This rehearsal covers only the approved inventory. Never silently
	// expand a backup to new posts while the application is accepting writes.
	if len(m.Posts) != 5 {
		return errState
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	write := func(name string, data []byte) error {
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		if _, err = f.Write(data); err != nil {
			f.Close()
			return err
		}
		return f.Close()
	}
	var files []backupImage
	for _, p := range m.Posts {
		if len(p.Images) != 1 {
			return errState
		}
		src := p.Images[0].Source
		data, err := t.read(ctx, src)
		if err != nil {
			return err
		}
		item := backupImage{Post: p.ID, Tenant: p.Tenant, Owner: p.Owner, Source: src, File: fmt.Sprintf("image-%02d", len(files)+1), SHA256: checksum(data), Bytes: len(data), Provider: "r2"}
		if strings.HasPrefix(src, t.legacy.base+"/") {
			item.Provider = "supabase"
		}
		if err := write(item.File, data); err != nil {
			return err
		}
		files = append(files, item)
	}
	b, err := json.Marshal(files)
	if err != nil {
		return err
	}
	return write("media.json", b)
}
