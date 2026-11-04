package cluster

import (
	"errors"
	"kvserver-demo/internal/api"
)

func msg(key string, pairs ...any) *api.LocalizedMessage {
	message := &api.LocalizedMessage{Key: key}
	if len(pairs) > 0 {
		message.Params = make(map[string]any, len(pairs)/2)
		for i := 0; i < len(pairs); i += 2 {
			message.Params[pairs[i].(string)] = pairs[i+1]
		}
	}
	return message
}

type localizedScenarioError struct {
	cause   error
	message *api.LocalizedMessage
}

func (e *localizedScenarioError) Error() string { return e.cause.Error() }
func (e *localizedScenarioError) Unwrap() error { return e.cause }
func scenarioFailure(cause error, message *api.LocalizedMessage) error {
	return &localizedScenarioError{cause, api.CloneMessage(message)}
}
func failureMessage(err error) *api.LocalizedMessage {
	var localized *localizedScenarioError
	if errors.As(err, &localized) {
		return api.CloneMessage(localized.message)
	}
	return msg("backend.reason.failed")
}
