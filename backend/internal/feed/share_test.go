package feed

import "testing"

func TestFeedLegacyShare(t *testing.T) {
	marker := "wuzzchat://post/abc-123"
	legacy := "📢 Postingan Komunitas oleh @owner\n\n\"secret\"\n\n📷 1 foto\n" + marker
	if ShareReference(legacy) != marker || PushText(legacy) != "Postingan Komunitas" || PushText(marker) != "Postingan Komunitas" {
		t.Fatal("share leak")
	}
	for _, msg := range []string{"e2ee:v1:" + legacy, "ordinary text\n" + marker, legacy + "/extra"} {
		if ShareReference(msg) != msg {
			t.Fatal("changed ordinary text")
		}
	}
}
