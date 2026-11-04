package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/cluster"
	"kvserver-demo/internal/core"
	"kvserver-demo/internal/kv"
	"kvserver-demo/internal/observe"
	"kvserver-demo/internal/transport"
)

type Business interface {
	Execute(context.Context, kv.Command) cluster.Outcome
	State() cluster.State
	StartNode(core.NodeID) error
	StopNode(core.NodeID) error
	SetLinks(transport.Matrix) error
	Reset() (string, error)
}

func (s *Server) state() api.ClusterState {
	if s.observer != nil {
		s.observer.Refresh()
		return s.observer.State()
	}
	return observe.State(s.cluster.State())
}
func (s *Server) execute(w http.ResponseWriter, r *http.Request, command kv.Command) {
	if kv.Validate(command) != kv.OK {
		writeError(w, api.InvalidArgument)
		return
	}
	result := s.KV.Execute(r.Context(), command)
	metadata(w, result.RequestID, result.ClusterID)
	if s.observer != nil {
		s.observer.Refresh()
	}
	if result.Result.Code != kv.OK {
		writeError(w, api.ErrorCode(result.Result.Code))
		return
	}
	writeJSON(w, 200, api.KVResponse{ClusterID: result.ClusterID, RequestID: result.RequestID, Key: command.Key, Value: result.Result.Value, Version: result.Result.Version, DurationMs: result.Duration.Milliseconds()})
}
func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	keys := query["key"]
	if err != nil || len(keys) != 1 {
		writeError(w, api.InvalidArgument)
		return
	}
	s.execute(w, r, kv.Command{Operation: kv.Get, Key: keys[0]})
}
func (s *Server) put(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key     *string `json:"key"`
		Value   *string `json:"value"`
		Version *string `json:"version"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Key == nil || req.Value == nil || req.Version == nil {
		writeError(w, api.InvalidArgument)
		return
	}
	version, err := strconv.ParseUint(*req.Version, 10, 64)
	if err != nil || strconv.FormatUint(version, 10) != *req.Version {
		writeError(w, api.InvalidArgument)
		return
	}
	s.execute(w, r, kv.Command{Operation: kv.Put, Key: *req.Key, Value: *req.Value, Version: version})
}
func (s *Server) controlled(w http.ResponseWriter, r *http.Request, action func() error) {
	select {
	case s.control <- struct{}{}:
		defer func() { <-s.control }()
	case <-r.Context().Done():
		writeError(w, api.Timeout)
		return
	}
	if r.Context().Err() != nil {
		writeError(w, api.Timeout)
		return
	}
	if err := action(); err != nil {
		if errors.Is(err, cluster.ErrScenarioBusy) {
			writeError(w, api.ScenarioBusy)
		} else {
			writeError(w, api.Timeout)
		}
		return
	}
	state := s.state()
	if record, ok := w.(*responseLog); ok {
		record.clusterID = state.ClusterID
	}
	s.logger.Info("cluster control", "requestId", w.Header().Get("X-Request-ID"), "clusterId", state.ClusterID, "route", r.Pattern, "nodeId", r.PathValue("id"), "code", "OK")
	writeJSON(w, 200, state)
}
func (s *Server) nodeControl(w http.ResponseWriter, r *http.Request) {
	raw := r.PathValue("id")
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed < 0 || parsed >= core.NodeCount || strconv.Itoa(parsed) != raw {
		writeError(w, api.InvalidArgument)
		return
	}
	id := core.NodeID(parsed)
	s.controlled(w, r, func() error {
		if strings.HasSuffix(r.URL.Path, "/start") {
			return s.cluster.StartNode(id)
		}
		return s.cluster.StopNode(id)
	})
}
func (s *Server) network(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Links [][]*bool `json:"links"`
	}
	if !decode(w, r, &req) {
		return
	}
	if len(req.Links) != core.NodeCount {
		writeError(w, api.InvalidArgument)
		return
	}
	var links transport.Matrix
	for i, row := range req.Links {
		if len(row) != core.NodeCount {
			writeError(w, api.InvalidArgument)
			return
		}
		for j, b := range row {
			if b == nil {
				writeError(w, api.InvalidArgument)
				return
			}
			links[i][j] = *b
		}
	}
	for i := range links {
		if !links[i][i] {
			writeError(w, api.InvalidArgument)
			return
		}
		for j := range links {
			if links[i][j] != links[j][i] {
				writeError(w, api.InvalidArgument)
				return
			}
		}
	}
	s.controlled(w, r, func() error { return s.cluster.SetLinks(links) })
}
func (s *Server) reset(w http.ResponseWriter, r *http.Request) {
	s.controlled(w, r, func() error { _, err := s.cluster.Reset(); return err })
}
