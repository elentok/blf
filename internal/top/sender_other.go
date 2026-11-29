//go:build !darwin

package top

import "errors"

// NewSender fails: quit requests can be sent on macOS only.
func NewSender() (Sender, error) { return nil, errors.New("quit sender: macOS only") }
