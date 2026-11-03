// Package codec is the demo's gob boundary for persistence and in-memory RPC.
package codec

import (
	"bytes"
	"encoding/gob"
)

// RegisterCommand registers a concrete type stored in an interface (such as
// LogEntry.Command). Command-owning packages call this once from init, before
// any node starts. Never register during node creation/restart: gob's registry
// is process-wide. Types must have exported serializable fields; gob.Register
// panics for conflicting registrations, exposing a bootstrap programming error.
func RegisterCommand(command any) {
	gob.Register(command)
}

func Encode(value any) ([]byte, error) {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(value); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func Decode(data []byte, destination any) error {
	return gob.NewDecoder(bytes.NewReader(data)).Decode(destination)
}

// Clone makes the same serialization boundary used between real processes.
// Unregistered interface payloads fail rather than sharing their references.
func Clone[T any](value T) (T, error) {
	var copy T
	data, err := Encode(value)
	if err != nil {
		return copy, err
	}
	if err := Decode(data, &copy); err != nil {
		return copy, err
	}
	return copy, nil
}
