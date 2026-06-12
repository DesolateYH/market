package repository

import "errors"

// ErrNotFound is returned when a row lookup by id finds nothing.
var ErrNotFound = errors.New("not found")

// ErrConflict is returned when a state transition is no longer valid.
var ErrConflict = errors.New("conflict")
