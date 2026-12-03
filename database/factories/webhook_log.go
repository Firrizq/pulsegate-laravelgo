package factories

import (
	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/models"
)

var WebhookLog = factory.New(func(fake *factory.Faker) models.WebhookLog {
	return models.WebhookLog{
		Event: "payment.succeeded",
		Payload: db.NewJSON(map[string]any{
			"event":    "payment.succeeded",
			"amount":   4200,
			"currency": "USD",
		}),
		Headers: db.NewJSON(map[string]string{
			"Content-Type": "application/json",
		}),
		Status:     models.StatusQueued,
		Attempts:   0,
		ReceivedAt: fake.Now(),
	}
})
