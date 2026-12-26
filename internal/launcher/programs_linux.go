package launcher

import "github.com/CheatersUnited/Hexolium/catalyst/memory"

func programPaths() ([]string, error) {
	processes, err := scan()
	if err != nil {
		return nil, err
	}

	paths, err := memory.ProgramPaths()
	if err != nil {
		return nil, err
	}

	for _, candidate := range processes {
		if !candidate.isServer() {
			paths = append(paths, candidate.program)
		}
	}

	return paths, nil
}
