package codec

import (
	"reflect"
	"testing"

	"kvserver-demo/internal/core"
)

type command struct {
	Key  string
	Data []byte
}

func init() { RegisterCommand(command{}) }

func TestRegisteredCommandRoundTripAndIsolation(t *testing.T) {
	original := core.AppendEntriesArgs{
		Term:    3,
		Entries: []core.LogEntry{{Index: 5, Term: 3, Command: command{Key: "k", Data: []byte("value")}}},
	}
	copy, err := Clone(original)
	if err != nil || !reflect.DeepEqual(copy, original) {
		t.Fatalf("Clone = %+v, %v; want %+v", copy, err, original)
	}
	copy.Entries[0].Command.(command).Data[0] = 'X'
	copy.Entries[0].Index = 99
	if original.Entries[0].Index != 5 || string(original.Entries[0].Command.(command).Data) != "value" {
		t.Fatal("clone aliases original")
	}
	// A second node instance uses the already registered process-wide type.
	if _, err := Clone(original); err != nil {
		t.Fatal(err)
	}
}

func TestEncodingErrors(t *testing.T) {
	type unregistered struct{ Value string }
	if _, err := Clone(core.LogEntry{Command: unregistered{Value: "x"}}); err == nil {
		t.Fatal("unregistered interface payload was accepted")
	}
	var entry core.LogEntry
	if err := Decode([]byte("not gob"), &entry); err == nil {
		t.Fatal("corrupt gob was accepted")
	}
}
