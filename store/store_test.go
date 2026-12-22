package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDamagedFileFallsBackToItsBackup(t *testing.T) {
	file := filepath.Join(t.TempDir(), "data.json")
	load := func() (string, error) {
		var v string
		err := Load(file, &v)
		return v, err
	}
	if err := Save(file, "kept"); err != nil {
		t.Fatal(err)
	}
	for _, damage := range []string{"", `"half`, "\x00\x00\x00"} {
		os.WriteFile(file, []byte(damage), 0o600)
		if v, err := load(); v != "kept" || err != nil {
			t.Fatalf("%q: %q %v", damage, v, err)
		}
	}
	os.WriteFile(file+backupSuffix, []byte("{"), 0o600)
	if _, err := load(); err == nil {
		t.Fatal("both damaged, but no error")
	}
	// Deleting the file resets it, whatever the backup says.
	Save(file, "kept")
	os.Remove(file)
	if v, err := load(); v != "" || err != nil {
		t.Fatal(v, err)
	}
}
