package top

import (
	"errors"
	"syscall"
)

var errSenderNotImplemented = errors.New("quit sender: not implemented")

type darwinSender struct{}

// NewSender returns the macOS quit sender.
func NewSender() (Sender, error) { return darwinSender{}, nil }

func (darwinSender) Signal(int, syscall.Signal) error { return errSenderNotImplemented }

func (darwinSender) Quit(int) (int, error) { return 0, errSenderNotImplemented }
