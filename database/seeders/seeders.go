package seeders

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

var All = []laravel.Seeder{
	{Name: "database", Run: database},
	{Name: "endpoints", Run: endpoints},
}

func database(ctx context.Context) error {
	return endpoints(ctx)
}

func endpoints(ctx context.Context) error {
	baseURL := config.From(ctx).App.URL
	if baseURL == "" {
		baseURL = "http://127.0.0.1:8000"
	}

	defaults := []models.Endpoint{
		{
			Name: "Stripe Payments Fan-Out",
			Slug: "stripe-payments",
			TargetURLs: db.NewJSON([]string{
				baseURL + "/api/sink/billing",
				baseURL + "/api/sink/ledger",
				baseURL + "/api/sink/analytics",
			}),
			Secret:     new("whsec_pulsegate_demo_stripe"),
			MaxRetries: 3,
			IsActive:   true,
		},
		{
			Name: "Resilient Retry Sandbox",
			Slug: "retry-sandbox",
			TargetURLs: db.NewJSON([]string{
				baseURL + "/api/sink/ok",
				baseURL + "/api/sink/fail",
			}),
			MaxRetries: 3,
			IsActive:   true,
		},
		{
			Name: "Latency & Timeout Probe",
			Slug: "latency-probe",
			TargetURLs: db.NewJSON([]string{
				baseURL + "/api/sink/ok",
				baseURL + "/api/sink/slow",
			}),
			MaxRetries: 2,
			IsActive:   true,
		},
	}

	for _, ep := range defaults {
		_, _, err := model.FirstOrCreate[models.Endpoint](ctx,
			db.Values{"slug": ep.Slug},
			db.Values{
				"name":        ep.Name,
				"target_urls": ep.TargetURLs,
				"secret":      ep.Secret,
				"max_retries": ep.MaxRetries,
				"is_active":   ep.IsActive,
			},
		)
		if err != nil {
			return err
		}
	}

	return nil
}
