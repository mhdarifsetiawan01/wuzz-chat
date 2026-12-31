package feed

import (
	"regexp"
	"strings"
)

var postMarker = regexp.MustCompile(`^wuzzchat://post/[A-Za-z0-9_-]{1,64}$`)

// ShareReference strips only the legacy generated envelope. Do not alter
// ordinary chat text, ciphertext, or messages that merely mention a link.
func ShareReference(content string) string {
	if !strings.HasPrefix(content, "📢 Postingan Komunitas oleh @") {
		return content
	}
	last := strings.LastIndexByte(content, '\n')
	if last < 0 {
		return content
	}
	marker := strings.TrimSpace(content[last+1:])
	if !postMarker.MatchString(marker) {
		return content
	}
	return marker
}

func PushText(content string) string {
	if postMarker.MatchString(ShareReference(content)) {
		return "Postingan Komunitas"
	}
	return content
}
