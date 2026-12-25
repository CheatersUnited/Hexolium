package launcher

import "testing"

func TestFindGameSelectsTheServerOfTheSamePrefix(t *testing.T) {
	processes := []process{
		{id: 1, executable: "/a/bin/wineserver", program: "/a/bin/wineserver", environment: map[string]string{"WINEPREFIX": "/first"}},
		{id: 2, executable: "/b/bin/wineserver", program: "/b/bin/wineserver", environment: map[string]string{"WINEPREFIX": "/second/"}},
		{id: 3, executable: "/b/bin/wine64-preloader", program: "Z:/games/Example.exe", environment: map[string]string{"WINEPREFIX": "/second"}},
	}

	game, server, err := findGame(processes, "example.exe")
	if err != nil || game.id != 3 || server.id != 2 {
		t.Fatalf("unexpected result %d, %d, %v", game.id, server.id, err)
	}

	if _, _, err := findGame(append(processes, processes[2]), "example.exe"); err == nil {
		t.Fatal("expected an ambiguous game to be refused")
	}

	if _, _, err := findGame(processes[1:], "other.exe"); err == nil {
		t.Fatal("expected a missing game to be reported")
	}
}
