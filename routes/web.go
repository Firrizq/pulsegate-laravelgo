package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/dashboard"
	"app/handlers/endpoints"
	"app/handlers/testwebhooks"
	"app/handlers/welcome"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", dashboard.Show).Name("dashboard")
	route.Get("/welcome", welcome.Show).Name("welcome")

	route.Post("/endpoints", endpoints.Store).Name("endpoints.store")
	route.Patch("/endpoints/{endpoint}", endpoints.Update).Name("endpoints.update")
	route.Delete("/endpoints/{endpoint}", endpoints.Destroy).Name("endpoints.destroy")
	route.Post("/endpoints/{endpoint}/test", testwebhooks.Store).Name("endpoints.test")

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
