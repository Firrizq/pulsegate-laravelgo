package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/web"

	"app/bootstrap"
	"app/services"
)

func main() {
	app, err := laravel.New(bootstrap.Options())
	if err == nil {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		runErr := app.Run(ctx)
		stop()

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = services.From(app.Context(context.Background())).Gateway.Shutdown(shutdownCtx)
		cancel()

		_ = app.Close()
		err = runErr
	}
	if err == nil {
		return
	}

	code := 1
	if exit, ok := errors.AsType[*console.ExitError](err); ok {
		code, err = exit.Code, exit.Err
	}
	if err != nil {
		console.New(nil, os.Stdout, os.Stderr).Error(err.Error())
	}
	if panicked, ok := errors.AsType[*web.PanicError](err); ok {
		_, _ = os.Stderr.Write(panicked.Stack)
	}
	os.Exit(code)
}
