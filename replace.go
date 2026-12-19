package main

import (
	"errors"
	"os"
	"path/filepath"
)

var errRestore = errors.New("restore backup manually")

// A package manager may start Velox through a link. Updates and the start with
// Windows need the file behind it.
func ownFile() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	return path, nil
}

// Keep the original application alongside the new version. The platform move
// operation must refuse to overwrite a file created by someone else.
func replaceFile(path string, data []byte, mark func(string) error, move func(string, string) error) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".velox-*.tmp")
	if err != nil {
		return err
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	if e := file.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = mark(tmp); err != nil {
		return err
	}
	backup := path + "." + currentTag() + ".bak"
	if err = move(path, backup); err != nil {
		return err
	}
	if err = move(tmp, path); err != nil {
		if restore := move(backup, path); restore != nil {
			return errRestore
		}
		return err
	}
	return nil
}
