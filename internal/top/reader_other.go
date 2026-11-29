//go:build !darwin

package top

import "errors"

// NewReader fails: processes can be read on macOS only.
func NewReader() (Reader, error) { return nil, errors.New("process reader: macOS only") }
