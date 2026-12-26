package menu

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	entryName          = Identifier + ".desktop"
	defaultDirectories = "/usr/local/share:/usr/share"
)

const template = `[Desktop Entry]
Type=Application
Name=Hexolium
Comment=Free trainer for singleplayer games
Exec=%s
Icon=%s
Terminal=false
Categories=Game;
StartupNotify=true
StartupWMClass=%s
`

var (
	argumentEscapes = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`, `%`, `%%`)
	valueEscapes    = strings.NewReplacer(`\`, `\\`, "\n", `\n`)
)

func Install(executable string, icon []byte) error {
	for _, directory := range filepath.SplitList(cmp.Or(os.Getenv("XDG_DATA_DIRS"), defaultDirectories)) {
		if _, err := os.Stat(filepath.Join(directory, "applications", entryName)); err == nil {
			return nil
		}
	}

	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}

		data = filepath.Join(home, ".local", "share")
	}

	iconPath := filepath.Join(data, "icons", "hicolor", "256x256", "apps", Identifier+".png")
	command := `"` + argumentEscapes.Replace(cmp.Or(os.Getenv("APPIMAGE"), executable)) + `"`
	entry := fmt.Sprintf(template, valueEscapes.Replace(command), valueEscapes.Replace(iconPath), Identifier)
	return errors.Join(write(iconPath, icon), write(filepath.Join(data, "applications", entryName), []byte(entry)))
}

func write(path string, content []byte) error {
	existing, err := os.ReadFile(path)
	if err == nil && bytes.Equal(existing, content) {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	temporary := path + ".new"
	if err := os.WriteFile(temporary, content, 0o644); err != nil {
		return err
	}

	return os.Rename(temporary, path)
}
