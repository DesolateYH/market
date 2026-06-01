package repository

import "errors"

// ErrNotFound is returned when a row lookup by id finds nothing.
var ErrNotFound = errors.New("not found")
