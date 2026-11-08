package httpapi

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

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
func (s *Server) execute(c *gin.Context, command kv.Command) {
	if kv.Validate(command) != kv.OK {
		writeError(c, api.InvalidArgument)
		return
	}
	result := s.KV.Execute(c.Request.Context(), command)
	metadata(c, result.RequestID, result.ClusterID)
	if s.observer != nil {
		s.observer.Refresh()
	}
	if result.Result.Code != kv.OK {
		writeError(c, api.ErrorCode(result.Result.Code))
		return
	}
	writeJSON(c, 200, api.KVResponse{ClusterID: result.ClusterID, RequestID: result.RequestID, Key: command.Key, Value: result.Result.Value, Version: result.Result.Version, DurationMs: result.Duration.Milliseconds()})
}
func (s *Server) get(c *gin.Context) {
	query, err := url.ParseQuery(c.Request.URL.RawQuery)
	keys := query["key"]
	if err != nil || len(keys) != 1 {
		writeError(c, api.InvalidArgument)
		return
	}
	s.execute(c, kv.Command{Operation: kv.Get, Key: keys[0]})
}
func (s *Server) put(c *gin.Context) {
	var req struct {
		Key     *string `json:"key"`
		Value   *string `json:"value"`
		Version *string `json:"version"`
	}
	if !decode(c, &req) {
		return
	}
	if req.Key == nil || req.Value == nil || req.Version == nil {
		writeError(c, api.InvalidArgument)
		return
	}
	version, err := strconv.ParseUint(*req.Version, 10, 64)
	if err != nil || strconv.FormatUint(version, 10) != *req.Version {
		writeError(c, api.InvalidArgument)
		return
	}
	s.execute(c, kv.Command{Operation: kv.Put, Key: *req.Key, Value: *req.Value, Version: version})
}
func (s *Server) controlled(c *gin.Context, action func() error) {
	select {
	case s.control <- struct{}{}:
		defer func() { <-s.control }()
	case <-c.Request.Context().Done():
		writeError(c, api.Timeout)
		return
	}
	if c.Request.Context().Err() != nil {
		writeError(c, api.Timeout)
		return
	}
	if err := action(); err != nil {
		if errors.Is(err, cluster.ErrScenarioBusy) {
			writeError(c, api.ScenarioBusy)
		} else {
			writeError(c, api.Timeout)
		}
		return
	}
	state := s.state()
	c.Set(clusterIDKey, state.ClusterID)
	s.logger.Info("cluster control",
		zap.String("requestId", c.GetString(requestIDKey)),
		zap.String("clusterId", state.ClusterID),
		zap.String("route", c.FullPath()),
		zap.String("nodeId", c.Param("id")),
		zap.String("code", "OK"))
	writeJSON(c, 200, state)
}
func (s *Server) nodeControl(c *gin.Context) {
	raw := c.Param("id")
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed < 0 || parsed >= core.NodeCount || strconv.Itoa(parsed) != raw {
		writeError(c, api.InvalidArgument)
		return
	}
	id := core.NodeID(parsed)
	s.controlled(c, func() error {
		if strings.HasSuffix(c.Request.URL.Path, "/start") {
			return s.cluster.StartNode(id)
		}
		return s.cluster.StopNode(id)
	})
}
func (s *Server) network(c *gin.Context) {
	var req struct {
		Links [][]*bool `json:"links"`
	}
	if !decode(c, &req) {
		return
	}
	if len(req.Links) != core.NodeCount {
		writeError(c, api.InvalidArgument)
		return
	}
	var links transport.Matrix
	for i, row := range req.Links {
		if len(row) != core.NodeCount {
			writeError(c, api.InvalidArgument)
			return
		}
		for j, b := range row {
			if b == nil {
				writeError(c, api.InvalidArgument)
				return
			}
			links[i][j] = *b
		}
	}
	for i := range links {
		if !links[i][i] {
			writeError(c, api.InvalidArgument)
			return
		}
		for j := range links {
			if links[i][j] != links[j][i] {
				writeError(c, api.InvalidArgument)
				return
			}
		}
	}
	s.controlled(c, func() error { return s.cluster.SetLinks(links) })
}
func (s *Server) reset(c *gin.Context) {
	s.controlled(c, func() error { _, err := s.cluster.Reset(); return err })
}
