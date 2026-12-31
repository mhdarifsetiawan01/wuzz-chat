package main

import (
	"errors"
	"net/url"
	"path"
	"strings"

	"github.com/bms-del112/wuzz-chat/internal/storage"
	"github.com/google/uuid"
)

type sourcePost struct {
	tenant  string
	ownerOK bool
	urls    []string
}

// Only in memory. Never serialize the sources, planned handles or tenants.
type simulation struct {
	base     string
	posts    []sourcePost
	sizes    map[string]int64
	conflict map[string]bool
}

func newSimulation(base string) *simulation {
	return &simulation{base: base, sizes: make(map[string]int64), conflict: make(map[string]bool)}
}

type migrationPlan struct {
	CandidatePosts, CandidateCopies, HeldPosts, HeldAttachments                 int
	CandidateBytes, ProjectedBytes                                              int64
	ExistingPrivatePosts, ExistingPrivateHandles                                int
	SupabasePattern, UploadsPattern, OtherHTTPS, UnknownSource                  int
	OwnerMismatchPosts, NonCanonical, TenantMismatch, Unsupported, EmptyObjects int
	NeedsReview                                                                 bool
}

// These are hints, not trusted origins. Never follow URLs from post data.
func (p *migrationPlan) classify(raw string) {
	u, err := url.Parse(raw)
	switch {
	case err != nil || u.User != nil:
		p.UnknownSource++
	case u.Scheme == "https" && u.Hostname() != "" && strings.HasPrefix(u.Path, "/storage/v1/object/public/"):
		p.SupabasePattern++
	case strings.HasPrefix(raw, "/uploads/") || (u.Scheme == "https" && strings.HasPrefix(u.Path, "/uploads/")):
		p.UploadsPattern++
	case u.Scheme == "https" && u.Hostname() != "":
		p.OtherHTTPS++
	default:
		p.UnknownSource++
	}
}

const privatePrefix = "https://feed.invalid/"

func tenantPrefix(tenant string) string {
	if tenant == "default" {
		return ""
	}
	return tenant + "/"
}

// Build an ordered replacement in memory, never partially replacing a carousel.
func (s *simulation) preview(b bucket, i *inventory, post sourcePost, p *migrationPlan) ([]string, int64, error) {
	if !post.ownerOK {
		p.OwnerMismatchPosts++
	}
	valid := post.ownerOK
	next := make([]string, len(post.urls))
	var bytes int64
	prefix := tenantPrefix(post.tenant)
	for j, raw := range post.urls {
		if storage.ValidFeedHandle(raw) {
			p.ExistingPrivateHandles++
			if strings.TrimPrefix(raw, privatePrefix) != prefix+path.Base(raw) {
				p.TenantMismatch++
				valid = false
			}
			next[j] = raw
			continue
		}
		key, ok := b.KeyFromURL(strings.TrimSpace(raw))
		if !ok {
			p.classify(raw)
			valid = false
			continue
		}
		if raw != s.base+"/"+key {
			p.NonCanonical++
			valid = false
		}
		if key != prefix+path.Base(key) || post.tenant == "" {
			p.TenantMismatch++
			valid = false
		}
		if !storage.ValidFeedHandle(privatePrefix + key) {
			p.Unsupported++
			valid = false
		}
		size, found := s.sizes[key]
		if found && size == 0 {
			p.EmptyObjects++
		}
		if !found || size == 0 || i.copies[key] != 1 || i.official[key] || s.conflict[key] {
			valid = false
		}
		if !valid {
			continue
		}
		id, err := uuid.NewRandom()
		if err != nil {
			return nil, 0, err
		}
		next[j] = privatePrefix + prefix + id.String() + path.Ext(key)
		if !storage.ValidFeedHandle(next[j]) || next[j] == privatePrefix+key {
			return nil, 0, errors.New("invalid destination")
		}
		bytes += size
	}
	if !valid {
		return nil, 0, nil
	}
	return next, bytes, nil
}

func (i *inventory) plan(b bucket, r report) (migrationPlan, error) {
	s := i.simulation
	var p migrationPlan
	for _, post := range s.posts {
		before := p.ExistingPrivateHandles
		next, size, err := s.preview(b, i, post, &p)
		if err != nil {
			return migrationPlan{}, err
		}
		if next == nil {
			p.HeldPosts++
			p.HeldAttachments += len(post.urls)
			continue
		}
		copies := len(next) - (p.ExistingPrivateHandles - before)
		if copies == 0 {
			p.ExistingPrivatePosts++
			continue
		}
		p.CandidatePosts++
		p.CandidateCopies += copies
		p.CandidateBytes += size
	}
	p.ProjectedBytes = r.BucketBytes + p.CandidateBytes
	p.NeedsReview = p.HeldPosts > 0 || r.InvalidArrays > 0
	return p, nil
}
