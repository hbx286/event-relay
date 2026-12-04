package errs

import "errors"

var (
	ErrInvalidAPIKey       = errors.New("invalid api key")
	ErrApplicationDisabled = errors.New("application disabled")
)
