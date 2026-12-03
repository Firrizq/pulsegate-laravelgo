package logs

import (
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type LogFilters struct {
	Status     string `json:"status"`
	EndpointID int64  `json:"endpoint_id"`
	Limit      int    `json:"limit"`
}

func (f *LogFilters) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Status, rule.In("queued", "processing", "delivered", "failed")),
		rule.Field(&f.Limit, rule.Min(1), rule.Max(200)),
	)
}

func Index(r *web.Request) *web.Response {
	filters := LogFilters{Limit: 50}
	if err := r.QueryInto(&filters); err != nil {
		return web.Fail(err)
	}

	q := model.Query[models.WebhookLog]().
		With("endpoint").
		WithQuery("delivery_attempts", func(aq *model.Builder[models.DeliveryAttempt]) *model.Builder[models.DeliveryAttempt] {
			return aq.OrderBy("attempt_number").OrderBy("id")
		}).
		When(filters.Status != "", func(q *model.Builder[models.WebhookLog]) *model.Builder[models.WebhookLog] {
			return q.WhereEq("status", filters.Status)
		}).
		When(filters.EndpointID > 0, func(q *model.Builder[models.WebhookLog]) *model.Builder[models.WebhookLog] {
			return q.WhereEq("endpoint_id", filters.EndpointID)
		}).
		OrderByDesc("id").
		Limit(filters.Limit)

	items, err := q.Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"logs": items,
	})
}

func Show(r *web.Request) *web.Response {
	item, err := model.Query[models.WebhookLog]().
		With("endpoint").
		WithQuery("delivery_attempts", func(aq *model.Builder[models.DeliveryAttempt]) *model.Builder[models.DeliveryAttempt] {
			return aq.OrderBy("attempt_number").OrderBy("id")
		}).
		FromRoute(r, "log")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(item)
}
