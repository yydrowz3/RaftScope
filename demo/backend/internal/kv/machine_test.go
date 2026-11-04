package kv

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"sync"
	"testing"

	"kvserver-demo/internal/codec"
	"kvserver-demo/internal/core"
)

func apply(t *testing.T, m *Machine, c Command) Result {
	t.Helper()
	value, err := m.Apply(c)
	if err != nil {
		t.Fatal(err)
	}
	result, ok := value.(Result)
	if !ok {
		t.Fatalf("unexpected result %T", value)
	}
	return result
}
func TestVersionedOperations(t *testing.T) {
	m := New()
	for _, tc := range []struct {
		command Command
		want    Result
	}{
		{Command{Operation: Get, Key: "missing"}, Result{Code: NoKey}},
		{Command{Operation: Put, Key: "k", Value: "one", Version: 7}, Result{Code: VersionConflict}},
		{Command{Operation: Put, Key: "k", Value: "one"}, Result{Code: OK, Value: "one", Version: 1}},
		{Command{Operation: Put, Key: "k", Value: "wrong"}, Result{Code: VersionConflict}},
		{Command{Operation: Get, Key: "k"}, Result{Code: OK, Value: "one", Version: 1}},
		{Command{Operation: Put, Key: "k", Value: "two", Version: 1}, Result{Code: OK, Value: "two", Version: 2}},
	} {
		if got := apply(t, m, tc.command); got != tc.want {
			t.Fatalf("%+v => %+v; want %+v", tc.command, got, tc.want)
		}
	}
	if _, err := m.Apply("unknown"); err == nil {
		t.Fatal("unknown command accepted")
	}
}
func TestLimitsAreAppliedWithoutMutation(t *testing.T) {
	m := New()
	key := strings.Repeat("界", 85) + "k"
	value := strings.Repeat("界", 341) + "v"
	if result := apply(t, m, Command{Operation: Put, Key: key, Value: value}); result.Code != OK {
		t.Fatal(result)
	}
	before := m.View()
	for _, command := range []Command{
		{Operation: Put, Key: "", Value: "x"},
		{Operation: Put, Key: key + "x", Value: "x"},
		{Operation: Put, Key: key, Value: value + "x", Version: 1},
		{Operation: Put, Key: "invalid", Value: string([]byte{0xff})},
		{Operation: "unknown", Key: key},
	} {
		if result := apply(t, m, command); result.Code != InvalidArgument {
			t.Fatal(result)
		}
		if !reflect.DeepEqual(m.View(), before) {
			t.Fatal("invalid command changed entries")
		}
	}
	for i := 1; i < MaxKeys; i++ {
		if got := apply(t, m, Command{Operation: Put, Key: fmt.Sprintf("key-%d", i)}); got.Code != OK {
			t.Fatal(got)
		}
	}
	before = m.View()
	if result := apply(t, m, Command{Operation: Put, Key: "overflow"}); result.Code != CapacityExceeded {
		t.Fatal(result)
	}
	if !reflect.DeepEqual(m.View(), before) {
		t.Fatal("capacity failure changed entries")
	}
	if result := apply(t, m, Command{Operation: Put, Key: key, Value: "updated", Version: 1}); result.Code != OK || result.Version != 2 {
		t.Fatal(result)
	}
}
func TestSnapshotRoundTripAndAliases(t *testing.T) {
	m := New()
	apply(t, m, Command{Operation: Put, Key: "k", Value: "value"})
	raw, err := m.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	restored := New()
	if err := restored.Restore(raw); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m.View(), restored.View()) {
		t.Fatal("snapshot round trip changed entries")
	}
	view := restored.View()
	view["k"] = core.VersionedValue{Value: "mutated"}
	delete(view, "k")
	if restored.View()["k"].Value != "value" {
		t.Fatal("debug view leaked aliases")
	}
	raw[0] ^= 0xff
	if restored.View()["k"].Value != "value" {
		t.Fatal("restored machine retained raw bytes")
	}
	before := restored.View()
	for _, data := range []snapshotData{
		{Format: 2}, {Format: 1, Entries: map[string]core.VersionedValue{"k": {Value: "x", Version: 0}}},
		{Format: 1, Entries: map[string]core.VersionedValue{"": {Version: 1}}},
	} {
		encoded, err := codec.Encode(data)
		if err != nil {
			t.Fatal(err)
		}
		if err := restored.Restore(encoded); err == nil {
			t.Fatal("invalid snapshot accepted")
		}
		if !reflect.DeepEqual(restored.View(), before) {
			t.Fatal("failed restore changed state")
		}
	}
	if err := restored.Restore([]byte("corrupt")); err == nil {
		t.Fatal("corrupt snapshot accepted")
	}
	max, err := codec.Encode(snapshotData{Format: 1, Entries: map[string]core.VersionedValue{"max": {Version: math.MaxUint64}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := restored.Restore(max); err != nil {
		t.Fatal(err)
	}
	if got := apply(t, restored, Command{Operation: Put, Key: "max", Version: math.MaxUint64}); got.Code != CapacityExceeded || restored.View()["max"].Version != math.MaxUint64 {
		t.Fatal("version overflow wrapped")
	}
}
func TestConcurrentConditionalUpdatesAndCopies(t *testing.T) {
	m := New()
	apply(t, m, Command{Operation: Put, Key: "k"})
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				view := m.View()
				_, err := m.Apply(Command{Operation: Put, Key: "k", Value: "v", Version: view["k"].Version})
				if err != nil {
					t.Error(err)
				}
				raw, err := m.Snapshot()
				if err != nil {
					t.Error(err)
				}
				replica := New()
				if err := replica.Restore(raw); err != nil {
					t.Error(err)
				}
				delete(view, "k")
			}
		}()
	}
	wg.Wait()
	if entry := m.View()["k"]; entry.Version < 2 || entry.Version > 801 {
		t.Fatalf("bad concurrent version: %+v", entry)
	}
}
