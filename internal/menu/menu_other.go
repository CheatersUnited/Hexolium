//go:build !linux

package menu

func Install(string, []byte) error {
	return nil
}
