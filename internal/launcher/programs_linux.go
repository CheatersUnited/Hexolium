package launcher

func programPaths() ([]string, error) {
	processes, err := scan()
	if err != nil {
		return nil, err
	}

	var paths []string
	for _, candidate := range processes {
		if !candidate.isServer() {
			paths = append(paths, candidate.program)
		}
	}

	return paths, nil
}
