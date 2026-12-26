package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bms-del112/wuzz-chat/internal/auth"
	"github.com/bms-del112/wuzz-chat/internal/store"
)

type stubOrphanAuditor struct {
	report *store.OrphanGroupsReport
	err    error
	reads  int
}

func (s *stubOrphanAuditor) AuditOrphanGroups(context.Context) (*store.OrphanGroupsReport, error) {
	s.reads++
	return s.report, s.err
}

func TestOrphanGroupsHandler_SecurityAndResponse(t *testing.T) {
	original := auth.GetTokenChecker()
	t.Cleanup(func() { auth.SetTokenChecker(original) })

	adminTok, _, err := auth.GenerateSessionTokenWithRole("orphan-admin", "admin", "Admin", "default", "", "wuzz_admin")
	if err != nil {
		t.Fatal(err)
	}
	otherTenantTok, _, err := auth.GenerateSessionTokenWithRole("orphan-admin-2", "admin2", "Admin2", "tenant-b", "", "wuzz_admin")
	if err != nil {
		t.Fatal(err)
	}

	report := &store.OrphanGroupsReport{
		GeneratedAt: time.Now().UTC(),
		Summary:     store.OrphanGroupsSummary{EmptyCount: 1, MemberCount: 1, TotalCount: 2},
		EmptyGroups: []store.OrphanGroupItem{{ID: "grp_empty", Title: "Kosong", MemberCount: 0}},
		MemberGroups: []store.OrphanGroupItem{{
			ID: "grp_member", Title: "Beranggota", MemberCount: 2, AdminCount: 1,
			SuggestedHeir: &store.OrphanHeirCandidate{UserID: "u1", Username: "alice", Role: "admin"},
		}},
	}

	auditor := &stubOrphanAuditor{report: report}
	for _, tc := range []struct {
		name, method, bearer, role string
		revoked                    bool
		want                       int
	}{
		{"anonymous", http.MethodGet, "", "wuzz_admin", false, http.StatusUnauthorized},
		{"moderator", http.MethodGet, adminTok, "wuzz_moderator", false, http.StatusForbidden},
		{"other_tenant", http.MethodGet, otherTenantTok, "wuzz_admin", false, http.StatusForbidden},
		{"revoked", http.MethodGet, adminTok, "wuzz_admin", true, http.StatusUnauthorized},
		{"post_blocked", http.MethodPost, adminTok, "wuzz_admin", false, http.StatusMethodNotAllowed},
		{"admin_ok", http.MethodGet, adminTok, "wuzz_admin", false, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			auth.SetTokenChecker(vpsTestRevocation{revoked: tc.revoked})
			req := httptest.NewRequest(tc.method, OrphanGroupsPath, nil)
			if tc.bearer != "" {
				req.Header.Set("Authorization", "Bearer "+tc.bearer)
			}
			rec := httptest.NewRecorder()
			NewOrphanGroupsHandler(vpsTestRole{role: tc.role}, auditor).ServeHTTP(rec, req)
			if rec.Code != tc.want || rec.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatalf("status=%d cc=%q body=%s", rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
			}
			if tc.want == http.StatusOK {
				var got store.OrphanGroupsReport
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
					t.Fatalf("decode JSON: %v", err)
				}
				if got.Summary.TotalCount != 2 || len(got.EmptyGroups) != 1 || len(got.MemberGroups) != 1 {
					t.Fatalf("payload tidak cocok: %+v", got)
				}
			}
		})
	}
	if auditor.reads != 1 {
		t.Fatalf("auditor seharusnya hanya dipanggil 1x untuk request valid, dapat %d", auditor.reads)
	}

	// Pastikan error internal DB tidak bocor ke respons klien.
	auth.SetTokenChecker(vpsTestRevocation{revoked: false})
	failAuditor := &stubOrphanAuditor{err: errors.New("pq: secret connection string detail")}
	req := httptest.NewRequest(http.MethodGet, OrphanGroupsPath, nil)
	req.Header.Set("Authorization", "Bearer "+adminTok)
	rec := httptest.NewRecorder()
	NewOrphanGroupsHandler(vpsTestRole{role: "wuzz_admin"}, failAuditor).ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("error internal harus 503, dapat %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret connection") {
		t.Fatalf("detail error internal bocor ke respons: %s", rec.Body.String())
	}
}
