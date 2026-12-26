package native

import (
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckFollowsTheProtectionOfTheSystem(t *testing.T) {
	helper := filepath.Join(t.TempDir(), "helper")
	if err := os.WriteFile(helper, nil, 0o755); err != nil {
		t.Fatal(err)
	}

	for protection, expected := range map[string]error{"": nil, "0": nil, "1": ErrPermission, "2": ErrPermission, "3": errLocked} {
		if err := check(protection, helper); !errors.Is(err, expected) {
			t.Errorf("protection %q: unexpected error %v", protection, err)
		}
	}
}

func TestGrantsAccessReadsTheCapability(t *testing.T) {
	for attribute, expected := range map[string]bool{
		"0100000200000800000000000000000000000000": true,
		"0000000200000800000000000000000000000000": false,
		"0100000200000400000000000000000000000000": false,
		"01000002": false,
	} {
		content, err := hex.DecodeString(attribute)
		if err != nil {
			t.Fatal(err)
		}

		if granted := grantsAccess(content); granted != expected {
			t.Errorf("attribute %s: unexpected result %t", attribute, granted)
		}
	}
}
