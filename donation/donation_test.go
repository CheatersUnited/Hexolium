package donation

import "testing"

func TestParseAcceptsNamesAndPages(t *testing.T) {
	for _, test := range []struct{ provider, input, expected string }{
		{"patreon", "Creator", "https://patreon.com/Creator"},
		{"patreon", "https://www.patreon.com/c/Creator/", "https://patreon.com/Creator"},
		{"github", "github.com/sponsors/creator", "https://github.com/sponsors/creator"},
		{"paypal", "https://www.paypal.com/paypalme/creator?locale=de", "https://paypal.me/creator"},
		{"kofi", " @creator ", "https://ko-fi.com/creator"},
	} {
		link, err := Parse(test.provider, test.input)
		if err != nil {
			t.Errorf("%s: %v", test.input, err)
			continue
		}

		if address, err := link.URL(); err != nil || address != test.expected {
			t.Errorf("%s became %q, %v", test.input, address, err)
		}
	}
}

func TestParseRefusesForeignPages(t *testing.T) {
	for _, test := range []struct{ provider, input string }{
		{"patreon", "https://evil.example/patreon.com/creator"},
		{"patreon", "https://patreon.com@evil.example/creator"},
		{"patreon", "https://patreon.com.evil.example/creator"},
		{"patreon", "https://patreon.com/creator/posts"},
		{"patreon", "javascript://patreon.com/creator"},
		{"github", "https://github.com/creator"},
		{"paypal", "../creator"},
		{"paypal", ""},
		{"bank", "creator"},
	} {
		if link, err := Parse(test.provider, test.input); err == nil {
			t.Errorf("%s was accepted as %+v", test.input, link)
		}
	}

	if _, err := (Link{Provider: "patreon", Handle: "a/../../b"}).URL(); err == nil {
		t.Error("a manipulated handle became a link")
	}
}
