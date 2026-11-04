// Package client supplies bounded leader discovery for formal Get and Put.
package client

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/raft"
	"kvserver-demo/internal/rsm"
	"kvserver-demo/internal/transport"
)

const (
	RequestTimeout         = 5 * time.Second
	AttemptTimeout         = time.Second
	Timeout        kv.Code = "TIMEOUT"
	WriteUnknown   kv.Code = "WRITE_UNKNOWN"
)

type Target interface {
	Call(context.Context, core.NodeID, kv.Command) (kv.Result, error)
}
type Client struct {
	target Target
	leader atomic.Int32
}

func New(target Target) *Client       { return &Client{target: target} }
func (c *Client) Leader() core.NodeID { return core.NodeID(c.leader.Load()) }
func mayHaveExecuted(err error) bool {
	var submit *rsm.SubmitError
	if errors.As(err, &submit) {
		return submit.Accepted
	}
	var call *transport.CallError
	if errors.As(err, &call) {
		return call.Delivery == transport.OutcomeUnknown
	}
	return true
}
func (c *Client) Do(parent context.Context, command kv.Command) kv.Result {
	if code := kv.Validate(command); code != kv.OK {
		return kv.Result{Code: code}
	}
	ctx, cancel := context.WithTimeout(parent, RequestTimeout)
	defer cancel()
	uncertain := false
	timeout := func() kv.Result {
		if command.Operation == kv.Put && uncertain {
			return kv.Result{Code: WriteUnknown}
		}
		return kv.Result{Code: Timeout}
	}
	id := int(c.leader.Load())
	for attempt := 0; ; attempt++ {
		if ctx.Err() != nil {
			return timeout()
		}
		single, stop := context.WithTimeout(ctx, AttemptTimeout)
		result, err := c.target.Call(single, core.NodeID(id), command)
		stop()
		if err == nil {
			if command.Operation == kv.Put && uncertain && result.Code != kv.OK {
				return kv.Result{Code: WriteUnknown}
			}
			if result.Code == kv.OK {
				c.leader.Store(int32(id))
			}
			return result
		}
		if command.Operation == kv.Put && mayHaveExecuted(err) {
			uncertain = true
		}
		if errors.Is(err, raft.ErrCapacity) {
			if uncertain {
				return timeout()
			}
			return kv.Result{Code: kv.CapacityExceeded}
		}
		id = (id + 1) % core.NodeCount
		if (attempt+1)%core.NodeCount == 0 {
			timer := time.NewTimer(10 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return timeout()
			case <-timer.C:
			}
		}
	}
}
