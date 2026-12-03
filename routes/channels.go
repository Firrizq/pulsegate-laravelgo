package routes

import (
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

func Channels(channel *routing.Channels) {
	channel.Private("pulsegate.dashboard", func(r *web.Request) (bool, error) {
		return true, nil
	})
}
