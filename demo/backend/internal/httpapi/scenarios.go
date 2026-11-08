package httpapi

import (
	"context"
	"errors"

	"github.com/gin-gonic/gin"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/cluster"
)

type scenarioController interface {
	StartScenario(api.ScenarioID, cluster.ScenarioExecutor) (api.ScenarioState, error)
	CancelScenario(context.Context) (api.ScenarioState, error)
}

func (s *Server) startScenario(c *gin.Context) {
	var body struct {
		ID *api.ScenarioID `json:"id"`
	}
	if !decode(c, &body) {
		return
	}
	if body.ID == nil {
		writeError(c, api.InvalidArgument)
		return
	}
	runner, ok := s.cluster.(scenarioController)
	if !ok {
		writeError(c, api.InvalidArgument)
		return
	}
	state, err := runner.StartScenario(*body.ID, s.KV)
	if err != nil {
		if errors.Is(err, cluster.ErrScenarioBusy) {
			writeError(c, api.ScenarioBusy)
		} else if errors.Is(err, cluster.ErrInvalidScenario) {
			writeError(c, api.InvalidArgument)
		} else {
			writeError(c, api.Timeout)
		}
		return
	}
	if s.observer != nil {
		s.observer.Refresh()
	}
	writeJSON(c, 200, state)
}
func (s *Server) cancelScenario(c *gin.Context) {
	runner, ok := s.cluster.(scenarioController)
	if !ok {
		writeError(c, api.InvalidArgument)
		return
	}
	state, err := runner.CancelScenario(c.Request.Context())
	if err != nil {
		writeError(c, api.Timeout)
		return
	}
	if s.observer != nil {
		s.observer.Refresh()
	}
	writeJSON(c, 200, state)
}
