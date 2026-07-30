package repository

import "errors"

// ErrNotFound is returned when a row lookup by id finds nothing. Handlers put
// this text straight into the 404 body, which the UI shows to the user, so it is
// written in the UI's language like every other user-facing sentinel.
var ErrNotFound = errors.New("找不到该记录")

// ErrConflict is returned when a state transition is no longer valid.
var ErrConflict = errors.New("状态已变化，操作无法继续")
