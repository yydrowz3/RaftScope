package httpapi

import (
	"context"
	"errors"
	"net/http"

	"kvserver-demo/internal/api"
	"kvserver-demo/internal/cluster"
)

type scenarioController interface {
	StartScenario(api.ScenarioID, cluster.ScenarioExecutor) (api.ScenarioState, error)
	CancelScenario(context.Context) (api.ScenarioState, error)
}

func (s *Server) startScenario(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID *api.ScenarioID `json:"id"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.ID == nil {
		writeError(w, api.InvalidArgument)
		return
	}
	runner, ok := s.cluster.(scenarioController)
	if !ok {
		writeError(w, api.InvalidArgument)
		return
	}
	state, err := runner.StartScenario(*body.ID, s.KV)
	if err != nil {
		if errors.Is(err, cluster.ErrScenarioBusy) {
			writeError(w, api.ScenarioBusy)
		} else if errors.Is(err, cluster.ErrInvalidScenario) {
			writeError(w, api.InvalidArgument)
		} else {
			writeError(w, api.Timeout)
		}
		return
	}
	if s.observer != nil {
		s.observer.Refresh()
	}
	writeJSON(w, 200, state)
}
func (s *Server) cancelScenario(w http.ResponseWriter, r *http.Request) {
	runner, ok := s.cluster.(scenarioController)
	if !ok {
		writeError(w, api.InvalidArgument)
		return
	}
	state, err := runner.CancelScenario(r.Context())
	if err != nil {
		writeError(w, api.Timeout)
		return
	}
	if s.observer != nil {
		s.observer.Refresh()
	}
	writeJSON(w, 200, state)
}
