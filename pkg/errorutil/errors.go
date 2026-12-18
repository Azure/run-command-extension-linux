// Package errorutil attaches site-specific error clarifications without changing error messages.
package errorutil

type clarificationError struct {
	code int
	err  error
}

func (e clarificationError) Error() string { return e.err.Error() }
func (e clarificationError) Unwrap() error { return e.err }

// Ensure classifies an error unless a lower layer has already classified it.
func Ensure(code int, err error) error {
	if err == nil {
		return nil
	}
	if _, ok := Find(err); ok {
		return err
	}
	return &clarificationError{code: code, err: err}
}

// Find supports clarifications and both standard and legacy pkg/errors wrappers.
func Find(err error) (int, bool) {
	switch err := err.(type) {
	case *clarificationError:
		if err != nil {
			return err.code, true
		}
	case clarificationError:
		return err.code, true
	case interface{ Unwrap() []error }:
		for _, cause := range err.Unwrap() {
			if code, ok := Find(cause); ok {
				return code, true
			}
		}
	case interface{ Unwrap() error }:
		return Find(err.Unwrap())
	case interface{ Cause() error }:
		return Find(err.Cause())
	}
	return 0, false
}
