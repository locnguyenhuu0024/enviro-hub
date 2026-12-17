package protocol

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInvalidFixtures(t *testing.T) { testFixtures(t, "invalid", false) }
func TestValidFixtures(t *testing.T)   { testFixtures(t, "valid", true) }

func testFixtures(t *testing.T, directory string, valid bool) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join("fixtures", directory, "*.json"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("fixture discovery found %d files: %v", len(paths), err)
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			kind, _, ok := strings.Cut(filepath.Base(path), "__")
			if !ok {
				t.Fatal("expected <kind>__<name>.json")
			}
			payload, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			err = Validate(kind, payload)
			if (err == nil) != valid {
				t.Errorf("Validate(%q) = %v, want valid=%t", kind, err, valid)
			}
		})
	}
}
