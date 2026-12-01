//go:build !js

package main

import (
	"os"
	"path/filepath"
)

// inBrowser is whether this is the browser build, see store_js.go.
const inBrowser = false

// dataDir holds the save and the high scores, in the user's config folder. Tests point it elsewhere.
var dataDir = func() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return "."
	}
	return filepath.Join(d, "underwick")
}()

// hasData, readData, writeData and removeData keep the save and the high scores, by name, as files in
// dataDir.
func hasData(name string) bool {
	_, err := os.Stat(filepath.Join(dataDir, name))
	return err == nil
}

func readData(name string) ([]byte, error) { return os.ReadFile(filepath.Join(dataDir, name)) }

func writeData(name string, data []byte) error {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	// Written aside and moved into place, so a crash halfway leaves the old file whole.
	path := filepath.Join(dataDir, name)
	if err := os.WriteFile(path+".tmp", data, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func removeData(name string) { os.Remove(filepath.Join(dataDir, name)) }
