package feed

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeVerifier struct {
	fn func(ctx context.Context, url string) (bool, error)
}

func (f *fakeVerifier) VerifyFeedImage(ctx context.Context, mediaURL string) (bool, error) {
	return f.fn(ctx, mediaURL)
}

type fakeReleaser struct {
	released []string
}

func (f *fakeReleaser) Release(_ context.Context, urls ...string) {
	f.released = append(f.released, urls...)
}

type noopFeedRepo struct{}

func (noopFeedRepo) CreatePost(context.Context, *FeedPost) error { return nil }
func (noopFeedRepo) GetPostByID(context.Context, string, string, string) (*FeedPost, error) {
	return nil, nil
}
func (noopFeedRepo) ListTimeline(context.Context, string, string, string, string, string, TimelineCursor, int, int, time.Time) ([]*FeedPost, error) {
	return nil, nil
}
func (noopFeedRepo) GetPostMedia(context.Context, string, string, string) ([]string, error) {
	panic("unexpected GetPostMedia call")
}
func (noopFeedRepo) ListAuthorPosts(context.Context, string, string, string, TimelineCursor, int, bool) ([]*FeedPost, int, error) {
	return nil, 0, nil
}
func (noopFeedRepo) DeletePost(context.Context, string, string) error { return nil }
func (noopFeedRepo) ToggleLike(context.Context, string, string, string) (bool, int, error) {
	return false, 0, nil
}
func (noopFeedRepo) CreateComment(context.Context, *FeedComment) error { return nil }
func (noopFeedRepo) ListComments(context.Context, string, string, string, time.Time, int) ([]*FeedComment, error) {
	return nil, nil
}
func (noopFeedRepo) UpdatePost(context.Context, *FeedPost) error { return nil }
func (noopFeedRepo) LatestOfficialPostAt(context.Context, string) (time.Time, error) {
	return time.Time{}, nil
}

func TestFeedService_CreatePost_MediaVerification(t *testing.T) {
	svc := NewFeedService(noopFeedRepo{})
	rel := &fakeReleaser{}
	svc.SetMediaReleaser(rel)

	// 1. Valid image -> lolos
	svc.SetMediaVerifier(&fakeVerifier{fn: func(context.Context, string) (bool, error) { return true, nil }})
	if _, err := svc.CreatePost(context.Background(), "default", "u1", "user", CreatePostInput{
		Content:   "Halo",
		MediaURLs: []string{"https://media.example.com/ok.jpg"},
	}); err != nil {
		t.Fatalf("expected valid post, got %v", err)
	}

	// 2. Fake image (HTML disguised as .jpg) -> ditolak + dilepas via releaser
	svc.SetMediaVerifier(&fakeVerifier{fn: func(context.Context, string) (bool, error) { return false, nil }})
	if _, err := svc.CreatePost(context.Background(), "default", "u1", "user", CreatePostInput{
		Content:   "Fake",
		MediaURLs: []string{"https://media.example.com/fake.jpg"},
	}); !errors.Is(err, ErrInvalidMediaURL) {
		t.Fatalf("expected ErrInvalidMediaURL, got %v", err)
	}
	if len(rel.released) != 1 || rel.released[0] != "https://media.example.com/fake.jpg" {
		t.Fatalf("expected fake file released, got %v", rel.released)
	}

	// 3. Transient R2 error -> ErrMediaVerificationUnavailable (503)
	svc.SetMediaVerifier(&fakeVerifier{fn: func(context.Context, string) (bool, error) { return false, errors.New("timeout") }})
	if _, err := svc.CreatePost(context.Background(), "default", "u1", "user", CreatePostInput{
		Content:   "Retry",
		MediaURLs: []string{"https://media.example.com/ok.jpg"},
	}); !errors.Is(err, ErrMediaVerificationUnavailable) {
		t.Fatalf("expected ErrMediaVerificationUnavailable, got %v", err)
	}
}

func (noopFeedRepo) GetPostForModeration(context.Context, string, string) (*FeedPost, error) {
	return nil, ErrPostNotFound
}

func (noopFeedRepo) VisibleIDs(context.Context, string, string, []string) ([]string, error) {
	return nil, nil
}
