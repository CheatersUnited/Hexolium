package launcher

import (
	"slices"
	"testing"
)

func TestSelectProgramsKeepsTheGame(t *testing.T) {
	paths := []string{
		"C:/windows/system32/services.exe",
		"S:/steamapps/common/Batman Arkham City GOTY/Binaries/Win32/BatmanAC.exe",
		"S:/steamapps/common/Batman Arkham City GOTY/Binaries/Win32/BatmanAC.exe",
		"S:/steamapps/common/Batman Arkham Knight/Binaries/Win64/BatmanAK.exe",
		"/usr/bin/tool",
		"D:/tools/Start.exe",
		"/games/steamapps/common/Hollow Knight/hollow_knight.x86_64",
		"/games/steamapps/common/Proton 10.0/files/bin/wine64-preloader",
	}
	if programs := selectPrograms(paths, "batman arkham city goty"); !slices.Equal(programs, []string{"BatmanAC.exe"}) {
		t.Fatalf("unexpected programs %v", programs)
	}

	if programs := selectPrograms(paths, ""); !slices.Equal(programs, []string{"BatmanAC.exe", "BatmanAK.exe", "hollow_knight.x86_64"}) {
		t.Fatalf("unexpected programs %v", programs)
	}
}
