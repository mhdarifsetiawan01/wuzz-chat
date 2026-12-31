// Command feedaccess is called by ops/check-feed-access.sh with three lines
// on stdin. Deliberately independent of .env, production DB and backend API.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/xml"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/shared/netutil"
	"github.com/bms-del112/wuzz-chat/internal/storage"
	"github.com/google/uuid"
)

const (
	publicBucket  = "wuzzchat"
	privateBucket = "wuzzchat-feed-private"
)

func config(in io.Reader) (storage.R2Config, bool) {
	sc := bufio.NewScanner(in)
	var vals [3]string
	for j := range vals {
		if !sc.Scan() {
			return storage.R2Config{}, false
		}
		vals[j] = strings.TrimSpace(sc.Text())
		if len(vals[j]) < 16 || len(vals[j]) > 256 || strings.ContainsAny(vals[j], " \t\r\n") {
			return storage.R2Config{}, false
		}
	}
	if !regexp.MustCompile(`^[a-f0-9]{32}$`).MatchString(vals[0]) {
		return storage.R2Config{}, false
	}
	return storage.R2Config{AccountID: vals[0], AccessKeyID: vals[1], SecretAccessKey: vals[2],
		Bucket: publicBucket, FeedBucket: privateBucket, PublicBaseURL: "https://media.wuzzhub.id"}, true
}

func check(ctx context.Context, cfg storage.R2Config, write bool, c *http.Client, out io.Writer) bool {
	s, err := storage.NewR2Storage(cfg)
	if err != nil || s.PrivateFeed() == nil {
		fmt.Fprintln(out, "FAIL konfigurasi bucket")
		return false
	}
	prefix := "feed-check-" + uuid.NewString() + "/"
	ok := true
	for _, entry := range []struct {
		name  string
		store *storage.R2Storage
	}{{publicBucket, s}, {privateBucket, s.PrivateFeed()}} {
		_, err := entry.store.ListObjects(ctx, prefix, "", 1)
		if err != nil {
			// Never print signed URLs, response bodies or arbitrary errors.
			fmt.Fprintln(out, "FAIL LIST", entry.name)
			ok = false
		} else {
			fmt.Fprintln(out, "PASS LIST", entry.name)
		}
	}
	if !ok || !write {
		return ok
	}
	return probe(ctx, s, c, out)
}

// No existing key, filename or URL can be passed in by the operator.
// The signed conditional PUT must succeed before cleanup is armed.
func probe(ctx context.Context, s *storage.R2Storage, c *http.Client, out io.Writer) (ok bool) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	if _, err := rand.Read(img.Pix); err != nil {
		return false
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return false
	}
	payload := buf.Bytes()
	ref := "https://feed.invalid/r2-probe/" + uuid.NewString() + ".png"
	put, err := s.FeedMigrationRequest(ctx, ref, payload, "image/png")
	if err != nil {
		return false
	}
	resp, err := c.Do(put)
	if err != nil {
		fmt.Fprintln(out, "FAIL PUT privat, hasil belum diketahui. Periksa folder r2-probe di dashboard.")
		return false
	}
	resp.Body.Close()
	if resp.StatusCode != 200 && resp.StatusCode != 201 {
		fmt.Fprintln(out, "FAIL PUT privat", resp.StatusCode)
		return false
	}
	fmt.Fprintln(out, "PASS PUT privat")
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := s.PrivateFeed().Delete(cleanup, ref); err != nil {
			fmt.Fprintln(out, "FAIL pembersihan objek uji privat, periksa folder r2-probe")
			ok = false
			return
		}
		req, err := s.FeedMigrationRequest(cleanup, ref, nil, "")
		if err != nil {
			ok = false
			return
		}
		res, err := c.Do(req)
		if err != nil {
			fmt.Fprintln(out, "FAIL verifikasi penghapusan")
			ok = false
			return
		}
		res.Body.Close()
		if res.StatusCode != 404 {
			fmt.Fprintln(out, "FAIL verifikasi penghapusan", res.StatusCode)
			ok = false
			return
		}
		fmt.Fprintln(out, "PASS objek uji dihapus")
	}()
	req, err := s.FeedMigrationRequest(ctx, ref, nil, "")
	if err != nil {
		return false
	}
	res, err := c.Do(req)
	if err != nil {
		fmt.Fprintln(out, "FAIL GET privat")
		return false
	}
	got, err := io.ReadAll(io.LimitReader(res.Body, int64(len(payload)+1)))
	res.Body.Close()
	if err != nil || res.StatusCode != 200 || !bytes.Equal(got, payload) {
		fmt.Fprintln(out, "FAIL GET privat", res.StatusCode)
		return false
	}
	fmt.Fprintln(out, "PASS GET bertanda tangan dan isi identik")
	// Rebuild from scheme, host and path only. No signed query or headers.
	anonymous := req.URL.Scheme + "://" + req.URL.Host + req.URL.EscapedPath()
	unsigned, err := http.NewRequestWithContext(ctx, http.MethodGet, anonymous, nil)
	if err != nil {
		return false
	}
	res, err = c.Do(unsigned)
	if err != nil {
		fmt.Fprintln(out, "FAIL pemeriksaan anonim S3")
		return false
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusBadRequest {
		if !missingAuthorization(res.Body) {
			fmt.Fprintln(out, "FAIL pemeriksaan anonim S3 400, alasan autentikasi belum terkonfirmasi")
			return false
		}
		fmt.Fprintln(out, "PASS GET anonim S3 ditolak 400 (InvalidArgument/Authorization)")
		return true
	}
	if res.StatusCode != 401 && res.StatusCode != 403 && res.StatusCode != 404 {
		fmt.Fprintln(out, "FAIL pemeriksaan anonim S3", res.StatusCode)
		return false
	}
	fmt.Fprintln(out, "PASS GET anonim S3 ditolak", res.StatusCode)
	return true
}

// An unsigned S3 GET can return 400 for missing authorization. Other
// validation errors do not prove access denial. Never echo provider XML.
func missingAuthorization(body io.Reader) bool {
	const maxBytes = 8192
	raw, err := io.ReadAll(io.LimitReader(body, maxBytes+1))
	if err != nil || len(raw) > maxBytes {
		return false
	}
	var response struct {
		XMLName  xml.Name `xml:"Error"`
		Codes    []string `xml:"Code"`
		Messages []string `xml:"Message"`
	}
	d := xml.NewDecoder(bytes.NewReader(raw))
	if d.Decode(&response) != nil || len(bytes.TrimSpace(raw[d.InputOffset():])) != 0 ||
		len(response.Codes) != 1 || len(response.Messages) != 1 || strings.TrimSpace(response.Codes[0]) != "InvalidArgument" {
		return false
	}
	switch strings.TrimSpace(response.Messages[0]) {
	case "Authorization", "Invalid Argument: Authorization":
		return true
	}
	return false
}

func main() {
	args := os.Args[1:]
	write := len(args) == 1 && args[0] == "--test-private"
	if len(args) != 0 && !write {
		fmt.Println("Opsi tidak dikenal.")
		os.Exit(2)
	}
	cfg, ok := config(os.Stdin)
	if !ok {
		fmt.Println("Periksa Account ID, Access Key ID dan Secret Access Key.")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	c := netutil.NewSafeHTTPClient(15*time.Second, false)
	defer c.CloseIdleConnections()
	if !check(ctx, cfg, write, c, os.Stdout) {
		os.Exit(1)
	}
}
