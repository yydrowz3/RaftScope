package api

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// Versions above JavaScript's safe integer limit must survive in both directions.
func TestVersionWirePrecision(t *testing.T) {
	const version = uint64(math.MaxUint64)
	encoded, err := json.Marshal(PutRequest{Key: "key", Value: "value", Version: version})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"version":"18446744073709551615"`) {
		t.Fatalf("version is not a decimal string: %s", encoded)
	}
	var decoded PutRequest
	if err := json.Unmarshal(encoded, &decoded); err != nil || decoded.Version != version {
		t.Fatalf("version round trip = %d, %v", decoded.Version, err)
	}
	for _, payload := range []string{
		`{"version":1}`,
		`{"version":"-1"}`,
		`{"version":"1.5"}`,
		`{"version":"18446744073709551616"}`,
	} {
		if err := json.Unmarshal([]byte(payload), &decoded); err == nil {
			t.Errorf("accepted invalid version: %s", payload)
		}
	}

	for _, response := range []any{KVValue{Version: version}, KVResponse{Version: version}} {
		encoded, err := json.Marshal(response)
		if err != nil || !strings.Contains(string(encoded), `"version":"18446744073709551615"`) {
			t.Fatalf("response version encoding: %s, %v", encoded, err)
		}
	}
}

func TestEventNodeZeroAndClusterEvent(t *testing.T) {
	zero := NodeID(0)
	for _, tt := range []struct {
		node *NodeID
		json string
	}{{&zero, `"nodeId":0`}, {nil, `"nodeId":null`}} {
		encoded, err := json.Marshal(Event{NodeID: tt.node})
		if err != nil || !strings.Contains(string(encoded), tt.json) {
			t.Fatalf("node encoding = %s, %v; want %s", encoded, err, tt.json)
		}
	}
}

func TestLocalizedMessageCopyAndWireCompatibility(t *testing.T) {
	original := &LocalizedMessage{Key: "backend.step.snapshot-batch", Params: map[string]any{"batch": 3, "version": "18446744073709551615"}}
	copied := CloneMessage(original)
	copied.Params["batch"] = 9
	if original.Params["batch"] != 3 {
		t.Fatal("message params alias")
	}
	encoded, err := json.Marshal(ScenarioState{Step: "legacy text", StepMessage: original})
	if err != nil || !strings.Contains(string(encoded), `"step":"legacy text"`) || !strings.Contains(string(encoded), `"stepMessage":{"key":"backend.step.snapshot-batch"`) {
		t.Fatalf("wire: %s %v", encoded, err)
	}
	var legacy ScenarioState
	if err := json.Unmarshal([]byte(`{"step":"legacy text","status":"running"}`), &legacy); err != nil || legacy.StepMessage != nil {
		t.Fatal(legacy, err)
	}
	if CloneMessage(nil) != nil {
		t.Fatal("nil message")
	}
}
