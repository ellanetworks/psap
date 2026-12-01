package api

import (
	"net/http"

	"github.com/ellanetworks/psap/version"
)

type Status struct {
	Version  string `json:"version"`
	Revision string `json:"revision"`
}

func getStatus(cfg Config) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v := version.Get()

		writeResponse(r.Context(), w, Status{Version: v.Version, Revision: v.Revision}, http.StatusOK, cfg.Logger)
	})
}
