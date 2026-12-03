package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/hooks"
)

func Hooks(route *routing.Router, cfg *config.Config) {
	route.Post("/hook/{slug}", hooks.Store).Name("hooks.ingest")
}
