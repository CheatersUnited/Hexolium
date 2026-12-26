package memory

import "testing"

func TestParseMappingsKeepsSpacesInPaths(t *testing.T) {
	mappings, err := parseMappings("00400000-00452000 r-xp 00001000 08:02 173521      /games/My Game/game (deleted)\n" +
		"7ffc0000-7ffd0000 rw-p 00000000 00:00 0 \n")
	if err != nil || len(mappings) != 2 {
		t.Fatalf("unexpected mappings %+v, %v", mappings, err)
	}

	if mappings[0] != (mapping{start: 0x400000, end: 0x452000, offset: 0x1000, permissions: "r-xp", path: "/games/My Game/game"}) {
		t.Fatalf("unexpected mapping %+v", mappings[0])
	}

	if mappings[1].path != "" {
		t.Fatalf("unexpected path %q", mappings[1].path)
	}
}
