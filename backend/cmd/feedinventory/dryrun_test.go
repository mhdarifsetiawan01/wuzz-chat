package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/storage"
)

const first = "10000000-0000-4000-8000-000000000001.jpg"
const second = "20000000-0000-4000-8000-000000000002.png"

func TestDryRunAggregate(t *testing.T) {
	i := newInventory()
	i.simulation = newSimulation(base)
	b := fakeBucket{"": {}}
	for n := 1; n <= 4; n++ {
		key := fmt.Sprintf("%d0000000-0000-4000-8000-000000000001.jpg", n)
		b[""].Objects = append(b[""].Objects, storage.ObjectInfo{Key: key, Size: 1071208})
		i.post(b, false, `["`+base+"/"+key+`"]`, "default", true)
	}
	b[""].Objects = append(b[""].Objects, storage.ObjectInfo{Key: "other", Size: 4893065})
	i.post(b, false, `["https://legacy.invalid/storage/v1/object/public/bucket/old.jpg?token=secret"]`, "default", true)
	r, err := i.scan(t.Context(), b)
	if err != nil {
		t.Fatal(err)
	}
	p, err := i.plan(b, r)
	if err != nil || p != (migrationPlan{CandidatePosts: 4, CandidateCopies: 4, HeldPosts: 1, HeldAttachments: 1, SupabasePattern: 1, CandidateBytes: 4284832, ProjectedBytes: 13462729, NeedsReview: true}) {
		t.Fatalf("%+v %v", p, err)
	}
	raw, _ := json.Marshal(p)
	for _, forbidden := range []string{"secret", "invalid", "old.jpg", "default", first} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatal("sensitive data in output")
		}
	}
}

func TestPreviewPreservesOrderAndTenant(t *testing.T) {
	i := newInventory()
	s := newSimulation(base)
	i.simulation = s
	b := fakeBucket{}
	urls := []string{base + "/team/" + second, privatePrefix + "team/" + first, base + "/team/" + first}
	for _, key := range []string{"team/" + first, "team/" + second} {
		i.copies[key] = 1
		s.sizes[key] = 2
	}
	p := migrationPlan{}
	post := sourcePost{"team", true, urls}
	next, size, err := s.preview(b, i, post, &p)
	if err != nil || size != 4 || len(next) != 3 || next[1] != urls[1] || !strings.HasSuffix(next[0], ".png") || !strings.HasSuffix(next[2], ".jpg") {
		t.Fatalf("order %v %d", err, size)
	}
	for _, v := range next {
		if !storage.ValidFeedHandle(v) || !strings.HasPrefix(v, privatePrefix+"team/") {
			t.Fatal("invalid handle")
		}
	}
	if urls[0] != base+"/team/"+second || next[2] == next[1] {
		t.Fatal("unexpected source mutation or reuse")
	}
	for _, reason := range []string{"owner", "tenant", "missing", "empty", "shared", "official", "duplicate", "malformed", "unsupported", "outside"} {
		t.Run(reason, func(t *testing.T) {
			q := sourcePost{"team", true, append([]string(nil), urls...)}
			k := "team/" + first
			switch reason {
			case "owner":
				q.ownerOK = false
			case "tenant":
				q.tenant = "default"
			case "missing":
				delete(s.sizes, k)
				defer func() { s.sizes[k] = 2 }()
			case "empty":
				s.sizes[k] = 0
				defer func() { s.sizes[k] = 2 }()
			case "shared":
				s.conflict[k] = true
				defer delete(s.conflict, k)
			case "official":
				i.official[k] = true
				defer delete(i.official, k)
			case "duplicate":
				i.copies[k] = 2
				defer func() { i.copies[k] = 1 }()
			case "malformed":
				q.urls[2] = " " + q.urls[2]
			case "unsupported":
				q.urls[2] = base + "/team/malware.svg"
			case "outside":
				q.urls[2] = "/uploads/legacy.jpg"
			}
			next, size, err := s.preview(b, i, q, &migrationPlan{})
			if err != nil || next != nil || size != 0 {
				t.Fatal("partial replacement")
			}
		})
	}
}

func TestDryRunSkipsPrivateAndRejectsUnknownOptions(t *testing.T) {
	if run([]string{"-apply"}) != "Pemakaian: feedinventory [-dry-run | -check-supabase]" {
		t.Fatal("unexpected flag accepted")
	}
	i := newInventory()
	i.simulation = newSimulation(base)
	i.post(fakeBucket{}, false, `["`+privatePrefix+first+`"]`, "default", true)
	p, err := i.plan(fakeBucket{}, report{})
	if err != nil || p.NeedsReview || p.ExistingPrivatePosts != 1 || p.CandidateCopies != 0 {
		t.Fatal(p, err)
	}
	i.post(fakeBucket{}, false, "null", "default", true)
	p, err = i.plan(fakeBucket{}, i.report)
	if err != nil || !p.NeedsReview {
		t.Fatal("invalid array ignored")
	}
}

func TestOnlyListsBucketAndClassifiesWithoutFetching(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/legacy" || r.URL.Query().Get("list-type") != "2" {
			t.Error("unexpected request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		fmt.Fprintf(w, "<ListBucketResult><Contents><Key>%s</Key><Size>9</Size></Contents></ListBucketResult>", first)
	}))
	defer server.Close()
	b, err := storage.NewR2Storage(storage.R2Config{Endpoint: server.URL, Bucket: "legacy", PublicBaseURL: base, AccessKeyID: "fake", SecretAccessKey: "fake"})
	if err != nil {
		t.Fatal(err)
	}
	i := newInventory()
	i.simulation = newSimulation(base)
	i.post(b, false, `["`+base+"/"+first+`?v=alias"]`, "default", true)
	i.post(b, false, `["`+server.URL+`/file","/uploads/x","https://external.invalid/image"]`, "default", true)
	r, err := i.scan(t.Context(), b)
	if err != nil {
		t.Fatal(err)
	}
	p, err := i.plan(b, r)
	if err != nil || calls.Load() != 1 || !p.NeedsReview || p.CandidateCopies != 0 || p.NonCanonical != 1 || p.OtherHTTPS != 1 || p.UnknownSource != 1 || p.UploadsPattern != 1 {
		t.Fatal(p, err)
	}
}
