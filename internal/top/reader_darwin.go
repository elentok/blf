package top

import "errors"

var errReaderNotImplemented = errors.New("process reader: not implemented")

type darwinReader struct{}

// NewReader returns the macOS process reader.
func NewReader() (Reader, error) { return darwinReader{}, nil }

func (darwinReader) Read() (Snapshot, error) { return Snapshot{}, errReaderNotImplemented }

func (darwinReader) Alive(Identity) bool { return false }
