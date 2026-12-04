package api

import "net/http"

const (
	defaultTileURL     = "https://tile.openstreetmap.org/{z}/{x}/{y}.png"
	defaultAttribution = `&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a>`
	defaultMaxZoom     = 19
)

type Map struct {
	TileURL     string `json:"tile_url"`
	Attribution string `json:"attribution"`
	MaxZoom     int    `json:"max_zoom"`
}

func getMap(cfg Config) http.Handler {
	m := cfg.Map
	if m.TileURL == "" {
		m = Map{TileURL: defaultTileURL, Attribution: defaultAttribution, MaxZoom: defaultMaxZoom}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeResponse(r.Context(), w, m, http.StatusOK, cfg.Logger)
	})
}
