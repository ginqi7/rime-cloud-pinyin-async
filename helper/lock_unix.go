//go:build unix

package main

import (
	"errors"
	"os"
	"syscall"
)

type instanceLock struct {
	file *os.File
}

// acquireInstanceLock takes a non-blocking exclusive flock on path. The second
// return value is false when another helper already holds the lock.
func acquireInstanceLock(path string) (*instanceLock, bool, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return &instanceLock{file: file}, true, nil
}

func (l *instanceLock) release() {
	if l == nil || l.file == nil {
		return
	}
	syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	l.file.Close()
	l.file = nil
}
