// Package api contains HTTP clients for the external game APIs.
package api

import (
	"errors"
	"fmt"
	"net/http"
)

// Error distinguishes external API failures so handlers can map them to
// HTTP 502 (failure) vs 504 (timeout) instead of crashing or 500-ing.
type Error struct {
	Source string // "freetogame" | "cheapshark" | "steam"
	Status int    // upstream HTTP status, 0 when transport-level
	Err    error
}

func (e *Error) Error() string {
	if e.Status != 0 {
		return fmt.Sprintf("%s api: http %d: %v", e.Source, e.Status, e.Err)
	}
	return fmt.Sprintf("%s api: %v", e.Source, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

func (e *Error) IsTimeout() bool {
	var te interface{ Timeout() bool }
	return errors.As(e.Err, &te) && te.Timeout() ||
		errors.Is(e.Err, http.ErrHandlerTimeout)
}
