package transport

import (
	"errors"
	"fmt"
)

// Delivery describes what the network can prove after a failed call.
type Delivery uint8

const (
	NotDelivered   Delivery = iota // The destination handler was never invoked.
	OutcomeUnknown                 // It ran, but no successful reply was delivered.
)

// CallError preserves both delivery knowledge and the original failure.
// A handler error after dispatch is conservative: it does not prove that the
// operation had no effect. errors.Is still matches context and network causes.
type CallError struct {
	Delivery Delivery
	Cause    error
}

func (e *CallError) Error() string {
	if e.Delivery == NotDelivered {
		return fmt.Sprintf("RPC not delivered: %v", e.Cause)
	}
	return fmt.Sprintf("RPC outcome unknown: %v", e.Cause)
}

func (e *CallError) Unwrap() error { return e.Cause }

// IsNotDelivered is false for unclassified errors: callers must not infer safe
// write retries from a failure whose delivery history is unknown.
func IsNotDelivered(err error) bool {
	var callErr *CallError
	return errors.As(err, &callErr) && callErr.Delivery == NotDelivered
}
