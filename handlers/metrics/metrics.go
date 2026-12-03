package metrics

import (
	"go.laravel.com/web"

	"app/actions"
)

func Show(r *web.Request) *web.Response {
	telemetry, err := actions.CollectTelemetry(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(telemetry)
}
