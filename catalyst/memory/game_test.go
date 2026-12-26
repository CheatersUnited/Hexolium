package memory

import "testing"

func TestIsLinuxGameOnlyAcceptsSteamGames(t *testing.T) {
	for path, expected := range map[string]bool{
		"/home/player/.local/share/Steam/steamapps/common/Hollow Knight/hollow_knight.x86_64":              true,
		"/mnt/games/SteamApps/common/Factorio/bin/x64/factorio":                                            true,
		"/home/player/.local/share/Steam/steamapps/common/Proton 10.0/files/bin/wineserver":                false,
		"/home/player/.local/share/Steam/steamapps/common/SteamLinuxRuntime_sniper/pressure-vessel/bin/pv": false,
		"/home/player/.local/share/Steam/ubuntu12_32/steam":                                                false,
		"/home/player/.local/share/Steam/steamapps/common/loose":                                           false,
		"/usr/lib/firefox/firefox":              false,
		"S:/steamapps/common/Batman/Batman.exe": false,
	} {
		if IsLinuxGame(path) != expected {
			t.Errorf("unexpected result for %s", path)
		}
	}
}
