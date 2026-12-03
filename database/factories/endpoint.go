package factories

import (
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/models"
)

var Endpoint = factory.New(func(fake *factory.Faker) models.Endpoint {
	slug := fmt.Sprintf("hook-%s-%d", fake.Word(), fake.Number(1000, 99999))

	return models.Endpoint{
		Name:       fake.Company(),
		Slug:       slug,
		TargetURLs: db.NewJSON([]string{"http://127.0.0.1:8000/api/sink"}),
		MaxRetries: 3,
		IsActive:   true,
	}
})

func Inactive(_ *factory.Faker, endpoint *models.Endpoint) {
	endpoint.IsActive = false
}
