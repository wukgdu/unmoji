package archive

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLocalFixtures reads the archives scripts/gen-testdata.go writes. They
// are gitignored, so the test skips on a checkout that has not generated them.
func TestLocalFixtures(t *testing.T) {
	cases := []struct {
		name     string
		format   Format
		password string
		entries  int
	}{
		{"gbk.zip", ZIP, "", 5},
		{"utf8.zip", ZIP, "", 5},
		{"big5.zip", ZIP, "", 4},
		{"sjis.zip", ZIP, "", 4},
		{"mixed.zip", ZIP, "", 2},
		{"gbk.tar.gz", TARGZ, "", 5},
		{"fixture.7z", SevenZ, "", 5},
		{"encrypted.7z", SevenZ, "secret", 5},
		{"encrypted-aes.zip", ZIP, "secret", 1},
		{"encrypted-zipcrypto.zip", ZIP, "secret", 1},
	}
	for _, tc := range cases {
		path := filepath.Join("..", "..", "testdata", tc.name)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			if os.Getenv("UNMOJI_REQUIRE_FIXTURES") == "1" {
				t.Fatalf("%s missing; run go run scripts/gen-testdata.go", tc.name)
			}
			t.Logf("%s not generated; run go run scripts/gen-testdata.go", tc.name)
			continue
		}
		a, err := Open(path, tc.format, OpenOptions{Password: tc.password})
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if got := len(a.Entries()); got != tc.entries {
			t.Errorf("%s: %d entries, want %d", tc.name, got, tc.entries)
		}
		if tc.password != "" {
			if v, ok := a.(PasswordVerifier); ok {
				if err := v.VerifyPassword(); err != nil {
					t.Errorf("%s: VerifyPassword: %v", tc.name, err)
				}
			}
		}
		_ = a.Close()
	}
}
