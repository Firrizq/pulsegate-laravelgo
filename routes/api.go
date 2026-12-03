package routes

import (
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/endpoints"
	"app/handlers/logs"
	"app/handlers/metrics"
	"app/handlers/sink"
	"app/handlers/testwebhooks"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)

	route.Get("/endpoints", endpoints.Index).Name("api.endpoints.index")
	route.Post("/endpoints", endpoints.Store).Name("api.endpoints.store")
	route.Patch("/endpoints/{endpoint}", endpoints.Update).Name("api.endpoints.update")
	route.Delete("/endpoints/{endpoint}", endpoints.Destroy).Name("api.endpoints.destroy")
	route.Post("/endpoints/{endpoint}/test", testwebhooks.Store).Name("api.endpoints.test")

	route.Get("/logs", logs.Index).Name("api.logs.index")
	route.Get("/logs/{log}", logs.Show).Name("api.logs.show")
	route.Get("/metrics", metrics.Show).Name("api.metrics.show")

	route.Post("/sink", sink.Store).Name("api.sink")
	route.Post("/sink/{mode}", sink.Store).Name("api.sink.mode")
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}
