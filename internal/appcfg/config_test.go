package appcfg

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fuckbaiduyun", "config.json")
	in := Config{
		Input:  "/in",
		Output: "/out",
		Do:     "解密",
		Split:  "不拆",
		Pass:   "s3cret",
	}
	if err := Save(path, in); err != nil {
		t.Fatalf("Save: %v", err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0600 {
		t.Fatalf("config mode = %o, want 0600", fi.Mode().Perm())
	}
	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got == nil {
		t.Fatal("Load returned nil")
	}
	if *got != in {
		t.Fatalf("got %+v, want %+v", *got, in)
	}
}

func TestLoadMissingReturnsNil(t *testing.T) {
	got, err := Load(filepath.Join(t.TempDir(), "no-such.json"))
	if err != nil {
		t.Fatalf("Load missing: %v", err)
	}
	if got != nil {
		t.Fatalf("want nil config, got %+v", got)
	}
}

func TestLoadWithMigration(t *testing.T) {
	dir := t.TempDir()
	newPath := filepath.Join(dir, "new", "config.json")
	legacyPath := filepath.Join(dir, ".fuckbaiduyun.json")
	old := Config{Input: "old-in", Pass: "legacy-pass"}
	if err := Save(legacyPath, old); err != nil {
		t.Fatal(err)
	}

	got, err := LoadWithMigration(newPath, legacyPath)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if got == nil || got.Input != "old-in" || got.Pass != "legacy-pass" {
		t.Fatalf("migrated config = %+v", got)
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("legacy file should be removed, err=%v", err)
	}
	again, err := Load(newPath)
	if err != nil || again == nil || again.Input != "old-in" {
		t.Fatalf("new path after migrate: %+v err=%v", again, err)
	}
}

func TestLoadWithMigrationKeepsExistingNew(t *testing.T) {
	dir := t.TempDir()
	newPath := filepath.Join(dir, "new", "config.json")
	legacyPath := filepath.Join(dir, ".fuckbaiduyun.json")
	if err := Save(newPath, Config{Input: "new-in"}); err != nil {
		t.Fatal(err)
	}
	if err := Save(legacyPath, Config{Input: "old-in"}); err != nil {
		t.Fatal(err)
	}
	got, err := LoadWithMigration(newPath, legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	if got.Input != "new-in" {
		t.Fatalf("should keep new config, got %+v", got)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("legacy should remain when new exists: %v", err)
	}
}

func TestRememberPassDefaultAndClear(t *testing.T) {
	old := Config{Pass: "secret"}
	if !old.ShouldRememberPass() {
		t.Fatal("missing field should default to remember")
	}
	cleared := WithRememberPass(old, false)
	if cleared.ShouldRememberPass() {
		t.Fatal("expected not remember")
	}
	if cleared.Pass != "" {
		t.Fatalf("pass should be cleared, got %q", cleared.Pass)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := Save(path, cleared); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || got == nil {
		t.Fatalf("load: %v %+v", err, got)
	}
	if got.ShouldRememberPass() || got.Pass != "" {
		t.Fatalf("persisted remember/pass = %+v", got)
	}
}
