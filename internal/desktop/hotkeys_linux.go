package desktop

import "os"

const sessionVariable = "XDG_SESSION_TYPE"

type gameHotkeys struct {
	Hotkeys
}

func GameHotkeys(hotkeys Hotkeys) Hotkeys {
	if os.Getenv("DISPLAY") == "" {
		return hotkeys
	}

	return gameHotkeys{hotkeys}
}

func (hotkeys gameHotkeys) Register(accelerator string, callback func()) error {
	return insideX11Session(func() error { return hotkeys.Hotkeys.Register(accelerator, callback) })
}

func (hotkeys gameHotkeys) UnregisterAll() error {
	return insideX11Session(hotkeys.Hotkeys.UnregisterAll)
}

func insideX11Session(action func() error) error {
	previous, exists := os.LookupEnv(sessionVariable)
	if err := os.Setenv(sessionVariable, "x11"); err != nil {
		return err
	}

	defer func() {
		if exists {
			os.Setenv(sessionVariable, previous)
		} else {
			os.Unsetenv(sessionVariable)
		}
	}()

	return action()
}
