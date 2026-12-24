package oneapp

import "testing"

func TestLiveRegionInTree(t *testing.T) {
	_, w, _ := stepped(t, WithHTML(`<body><div id=live aria-live=polite>saved 1</div><p role=status>ok</p>`))
	s := w.buildSnapshot()
	if len(s.live) != 2 {
		t.Fatalf("live regions: %+v", s.live)
	}
	region := s.nodes[s.live[0].id]
	if region.Attributes["live"] != "polite" || len(region.Children) != 1 {
		t.Fatalf("region: %+v", region)
	}
	if text := s.nodes[region.Children[0]]; text.Name != "saved 1" || text.Attributes["container-live"] != "polite" {
		t.Fatalf("text: %+v", text)
	}
	if at, removed, added := textChange("saved 1", "saved 2"); at != 6 || removed != "1" || added != "2" {
		t.Fatalf("textChange: %d %q %q", at, removed, added)
	}
}
