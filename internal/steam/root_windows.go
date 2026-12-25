package steam

import "golang.org/x/sys/windows/registry"

func rootCandidates() []string {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}

	defer key.Close()
	path, _, err := key.GetStringValue("SteamPath")
	if err != nil {
		return nil
	}

	return []string{path}
}
