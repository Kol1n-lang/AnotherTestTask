package task

import "errors"

var (
	ErrInvalidInput = errors.New("invalid task input")
	ErrInternal     = errors.New("internal error")
)
