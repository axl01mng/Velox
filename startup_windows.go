package main

import (
	"errors"
	"os"

	"golang.org/x/sys/windows/registry"
)

const (
	startupName = "Velox"
	runKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	// Task Manager and the Windows settings record their own switch here.
	approvedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

func windowsStartup(exe, name string) *startup {
	return &startup{
		exe: exe,
		read: func() (string, bool) {
			k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
			if err != nil {
				return "", false
			}
			defer k.Close()
			command, _, err := k.GetStringValue(name)
			return command, err == nil
		},
		write: func(command string) error {
			k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
			if err != nil {
				return err
			}
			defer k.Close()
			return k.SetStringValue(name, command)
		},
		remove: func() error {
			k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
			if errors.Is(err, registry.ErrNotExist) {
				return nil
			}
			if err != nil {
				return err
			}
			defer k.Close()
			if err = k.DeleteValue(name); errors.Is(err, registry.ErrNotExist) {
				return nil
			}
			return err
		},
		blocked: func() bool {
			k, err := registry.OpenKey(registry.CURRENT_USER, approvedKey, registry.QUERY_VALUE)
			if err != nil {
				return false
			}
			defer k.Close()
			// An odd first byte means disabled.
			raw, _, err := k.GetBinaryValue(name)
			return err == nil && len(raw) > 0 && raw[0]&1 == 1
		},
		exists: func(path string) bool { _, err := os.Stat(path); return err == nil },
	}
}
