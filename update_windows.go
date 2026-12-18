package main

import (
	"net/http"
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

func windowsUpdates(quit func()) *updateService {
	return &updateService{
		client: &http.Client{CheckRedirect: redirect},
		replace: func(data []byte, source string) error {
			path, err := os.Executable()
			if err != nil {
				return err
			}
			// An Internet download keeps Windows security checks when reopened.
			mark := func(file string) error {
				return os.WriteFile(file+":Zone.Identifier", []byte("[ZoneTransfer]\r\nZoneId=3\r\nHostUrl="+source+"\r\n"), 0600)
			}
			move := func(from, to string) error {
				src, err := syscall.UTF16PtrFromString(from)
				if err != nil {
					return err
				}
				dest, err := syscall.UTF16PtrFromString(to)
				if err != nil {
					return err
				}
				return windows.MoveFile(src, dest)
			}
			return replaceFile(path, data, mark, move)
		},
		quit: quit,
	}
}
