package store

import "errors"

var (
	// ErrNotFound means that the requested row does not exist.
	ErrNotFound = errors.New("store: not found")
	// ErrDuplicate means that a row with the same unique key already exists.
	ErrDuplicate = errors.New("store: duplicate")
)
