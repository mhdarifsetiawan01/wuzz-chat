package main

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bms-del112/wuzz-chat/internal/storage"
)

func TestInput(t *testing.T) {
	for _, id := range []string{"", "bad.invalid", strings.Repeat("x", 32), strings.Repeat("a", 32)} {
		cfg, ok := config(strings.NewReader(id + "\n" + strings.Repeat("k", 32) + "\n" + strings.Repeat("s", 64) + "\n"))
		if ok != (id == strings.Repeat("a", 32)) {
			t.Fatal("unexpected input acceptance")
		}
		if ok && (cfg.Endpoint != "" || cfg.Bucket != publicBucket || cfg.FeedBucket != privateBucket) {
			t.Fatal("wrong target")
		}
	}
}

func TestBucketCheck(t *testing.T) {
	for _, tc := range []struct {
		name                                    string
		anonymous400                            string
		write                                   bool
		denyList, denyPut, exposed, cleanupFail bool
	}{
		{name: "unsigned-r2", write: true, anonymous400: "Authorization"},
		{name: "bad-request", write: true, anonymous400: "secret"},
		{name: "default"}, {name: "no-private-list", write: true, denyList: true},
		{name: "success", write: true}, {name: "collision", write: true, denyPut: true},
		{name: "anonymous-readable", write: true, exposed: true}, {name: "failed-delete", write: true, cleanupFail: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var payload []byte
			var key string
			var calls []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				signed := q.Get("X-Amz-Signature") != ""
				if q.Get("list-type") == "2" {
					calls = append(calls, r.URL.Path)
					if r.Method != "GET" || !signed || q.Get("max-keys") != "1" || !strings.HasPrefix(q.Get("prefix"), "feed-check-") {
						t.Error("unsafe listing")
					}
					if tc.denyList && r.URL.Path == "/"+privateBucket {
						http.Error(w, "secret", 403)
						return
					}
					fmt.Fprint(w, "<ListBucketResult/>")
					return
				}
				if !strings.HasPrefix(r.URL.Path, "/"+privateBucket+"/r2-probe/") {
					t.Error("outside probe scope")
					w.WriteHeader(400)
					return
				}
				if !signed {
					if r.URL.RawQuery != "" || r.Header.Get("Authorization") != "" || r.Method != "GET" {
						t.Error("unexpected credentials")
					}
					calls = append(calls, "anon")
					if tc.anonymous400 != "" {
						w.WriteHeader(http.StatusBadRequest)
						fmt.Fprintf(w, "<Error><Code>InvalidArgument</Code><Message>%s</Message><RequestId>secret</RequestId></Error>", tc.anonymous400)
						return
					}
					if !tc.exposed {
						w.WriteHeader(403)
					}
					return
				}
				calls = append(calls, r.Method)
				switch r.Method {
				case "PUT":
					if r.Header.Get("If-None-Match") != "*" {
						t.Error("missing precondition")
					}
					if tc.denyPut {
						w.WriteHeader(412)
						return
					}
					key = r.URL.Path
					payload, _ = io.ReadAll(r.Body)
					if _, err := png.Decode(bytes.NewReader(payload)); err != nil {
						t.Error(err)
					}
				case "GET":
					if r.URL.Path != key {
						t.Error("wrong object")
					}
					if payload == nil {
						w.WriteHeader(404)
						return
					}
					w.Write(payload)
				case "DELETE":
					if r.URL.Path != key || key == "" {
						t.Error("unrelated delete")
					}
					if tc.cleanupFail {
						w.WriteHeader(403)
						return
					}
					payload = nil
					w.WriteHeader(204)
				default:
					t.Error("unknown request")
				}
			}))
			cfg := storage.R2Config{Bucket: publicBucket, FeedBucket: privateBucket, Endpoint: srv.URL, PublicBaseURL: "https://media.invalid", AccessKeyID: "sample-key", SecretAccessKey: "secret"}
			var out bytes.Buffer
			ok := check(context.Background(), cfg, tc.write, srv.Client(), &out)
			srv.Close()
			if ok != (tc.name == "default" || tc.name == "success" || tc.name == "unsigned-r2") {
				t.Fatal(out.String())
			}
			want := "/" + publicBucket + " /" + privateBucket
			if tc.write && !tc.denyList {
				want += " PUT"
				if !tc.denyPut {
					want += " GET anon DELETE"
					if !tc.cleanupFail {
						want += " GET"
					}
				}
			}
			if strings.Join(calls, " ") != want {
				t.Fatalf("unexpected operation sequence %v", calls)
			}
			if strings.Contains(out.String(), "secret") || strings.Contains(out.String(), "sample-key") || strings.Contains(out.String(), "http") {
				t.Error("sensitive output")
			}
		})
	}
}

func TestMissingAuthorization(t *testing.T) {
	const valid = `<Error><Code>InvalidArgument</Code><Message>Authorization</Message></Error>`
	for _, tc := range []struct {
		body string
		want bool
	}{
		{valid, true},
		{`<?xml version="1.0" encoding="UTF-8"?><Error xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Code>InvalidArgument</Code><Message>Invalid Argument: Authorization</Message></Error>`, true},
		{"", false}, {"Authorization", false}, {"<html>Authorization</html>", false},
		{valid + valid, false}, {valid + " unexpected", false}, {valid + strings.Repeat(" ", 8193), false},
		{strings.TrimSuffix(valid, "</Error>"), false},
		{strings.Replace(valid, "Authorization", "Invalid Argument: Range", 1), false},
		{strings.Replace(valid, "InvalidArgument", "InvalidRequest", 1), false},
		{strings.Replace(valid, "</Error>", "<Message>another</Message></Error>", 1), false},
		{strings.Replace(valid, "<Code>InvalidArgument</Code>", "", 1), false},
	} {
		if got := missingAuthorization(strings.NewReader(tc.body)); got != tc.want {
			t.Errorf("wanted %t, got %t for %d bytes", tc.want, got, len(tc.body))
		}
	}
}
