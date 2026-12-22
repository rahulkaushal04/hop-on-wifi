// Package store keeps small JSON files readable only by their owner.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
)

// backupSuffix names the second copy of every file, used when the first is damaged.
const backupSuffix = ".bak"

// Load fills value from file. A missing file leaves value as it is, so deleting a file
// resets it. A damaged file is read from its backup instead.
func Load(file string, value any) error {
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	damaged := json.Unmarshal(b, value)
	if damaged == nil {
		return nil
	}
	backup, err := os.ReadFile(file + backupSuffix)
	if err != nil || json.Unmarshal(backup, value) != nil {
		return fmt.Errorf("%s is damaged and has no usable backup: %w", file, damaged)
	}
	log.Printf("%s is damaged, so its backup was used", file)
	return nil
}

// Save writes file and its backup. Each is replaced in one step, so a crash or power
// cut cannot leave half a file.
func Save(file string, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	for _, name := range []string{file + backupSuffix, file} {
		if err := replace(name, b); err != nil {
			return err
		}
	}
	return nil
}

func replace(name string, content []byte) error {
	tmp := name + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	if err == nil {
		err = f.Sync() // on disk before it takes the old file's place
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmp, name); err != nil {
		return err
	}
	// Makes the rename itself durable. Not every system allows it, so errors are ignored.
	if dir, err := os.Open(filepath.Dir(name)); err == nil {
		dir.Sync()
		dir.Close()
	}
	return nil
}
