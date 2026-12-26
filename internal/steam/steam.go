package steam

import (
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const maximumDepth = 6

type Game struct {
	AppID     uint32
	Name      string
	Directory string
	Build     string
}

type Artwork []string

var (
	Cover = Artwork{"library_600x900.jpg", "library_capsule.jpg"}
	Hero  = Artwork{"library_hero.jpg"}
)

var (
	fieldPattern = regexp.MustCompile(`(?m)^\s*"([^"]+)"\s+"((?:[^"\\]|\\.)*)"`)
	unescape     = strings.NewReplacer(`\"`, `"`, `\\`, `\`)
	toolPrefixes = []string{"Proton ", "Steam Linux Runtime", "Steamworks Common"}
)

func Root() (string, bool) {
	for _, candidate := range rootCandidates() {
		if _, err := os.Stat(filepath.Join(candidate, "steamapps")); err == nil {
			return candidate, true
		}
	}

	return "", false
}

func Installed(root string) []Game {
	games := map[uint32]Game{}
	for _, library := range libraries(root) {
		manifests, _ := filepath.Glob(filepath.Join(library, "steamapps", "appmanifest_*.acf"))
		for _, manifest := range manifests {
			if game, ok := readManifest(library, manifest); ok {
				games[game.AppID] = game
			}
		}
	}

	sorted := make([]Game, 0, len(games))
	for _, game := range games {
		sorted = append(sorted, game)
	}

	slices.SortFunc(sorted, func(left, right Game) int {
		return cmp.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name))
	})

	return sorted
}

func Contains(game Game, executable string) bool {
	found := false
	filepath.WalkDir(game.Directory, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}

		if entry.IsDir() {
			relative, _ := filepath.Rel(game.Directory, path)
			if strings.Count(relative, string(filepath.Separator)) >= maximumDepth {
				return fs.SkipDir
			}

			return nil
		}

		if strings.EqualFold(entry.Name(), executable) {
			found = true
			return fs.SkipAll
		}

		return nil
	})

	return found
}

func ArtworkPath(root string, appID uint32, artwork Artwork) (string, bool) {
	directory := filepath.Join(root, "appcache", "librarycache", strconv.FormatUint(uint64(appID), 10))
	for _, name := range artwork {
		for _, pattern := range []string{filepath.Join(directory, name), filepath.Join(directory, "*", name)} {
			if matches, _ := filepath.Glob(pattern); len(matches) > 0 {
				return matches[0], true
			}
		}
	}

	return "", false
}

func libraries(root string) []string {
	paths := []string{root}
	content, err := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
	if err != nil {
		return paths
	}

	for _, field := range fieldPattern.FindAllStringSubmatch(string(content), -1) {
		if path := filepath.Clean(unescape.Replace(field[2])); field[1] == "path" && !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}

	return paths
}

func readManifest(library, manifest string) (Game, bool) {
	content, err := os.ReadFile(manifest)
	if err != nil {
		return Game{}, false
	}

	fields := map[string]string{}
	for _, field := range fieldPattern.FindAllStringSubmatch(string(content), -1) {
		name := strings.ToLower(field[1])
		if _, exists := fields[name]; !exists {
			fields[name] = unescape.Replace(field[2])
		}
	}

	appID, err := strconv.ParseUint(fields["appid"], 10, 32)
	if err != nil || fields["name"] == "" || isTool(fields["name"]) {
		return Game{}, false
	}

	return Game{
		AppID:     uint32(appID),
		Name:      fields["name"],
		Directory: filepath.Join(library, "steamapps", "common", fields["installdir"]),
		Build:     fields["buildid"],
	}, true
}

func isTool(name string) bool {
	return slices.ContainsFunc(toolPrefixes, func(prefix string) bool { return strings.HasPrefix(name, prefix) })
}
