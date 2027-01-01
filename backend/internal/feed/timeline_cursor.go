package feed

import (
	"strings"
	"time"
)

// TimelineCursor is the last sort key. An empty ID with a timestamp selects
// the legacy timestamp-only boundary.
type TimelineCursor struct {
	CreatedAt time.Time
	ID        string
	IsPinned  bool
}

func parseTimelineCursor(raw string) TimelineCursor {
	raw = strings.TrimSpace(raw)
	if raw == "unpinned" {
		return TimelineCursor{CreatedAt: time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)}
	}
	if len(raw) > 256 {
		return TimelineCursor{}
	}
	if strings.HasPrefix(raw, "v1|") {
		parts := strings.SplitN(raw, "|", 4)
		if len(parts) == 4 && (parts[1] == "0" || parts[1] == "1") && parts[3] != "" && !strings.ContainsRune(parts[3], 0) {
			if createdAt, err := time.Parse(time.RFC3339Nano, parts[2]); err == nil {
				return TimelineCursor{CreatedAt: createdAt, ID: parts[3], IsPinned: parts[1] == "1"}
			}
		}
		return TimelineCursor{}
	}
	createdAt, _ := time.Parse(time.RFC3339Nano, raw)
	return TimelineCursor{CreatedAt: createdAt}
}

func timelineCursor(post *FeedPost) string {
	pinned := "0"
	if post.IsPinned {
		pinned = "1"
	}
	return "v1|" + pinned + "|" + post.CreatedAt.Format(time.RFC3339Nano) + "|" + post.ID
}
