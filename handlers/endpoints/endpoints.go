package endpoints

import (
	"net/url"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type StoreEndpoint struct {
	Name           string   `json:"name"`
	Slug           string   `json:"slug"`
	TargetURLs     []string `json:"target_urls"`
	TargetURLsText string   `json:"target_urls_text"`
	Secret         *string  `json:"secret"`
	MaxRetries     *int     `json:"max_retries"`
	IsActive       *bool    `json:"is_active"`
}

func (f *StoreEndpoint) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Slug, rule.Required, rule.Max(80), rule.AlphaDash, model.Unique[models.Endpoint]()),
		rule.Field(&f.MaxRetries, rule.Min(0), rule.Max(10)),
	)
}

type UpdateEndpoint struct {
	Name           *string  `json:"name"`
	TargetURLs     []string `json:"target_urls"`
	TargetURLsText *string  `json:"target_urls_text"`
	Secret         *string  `json:"secret"`
	MaxRetries     *int     `json:"max_retries"`
	IsActive       *bool    `json:"is_active"`
}

func (f *UpdateEndpoint) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Max(120)),
		rule.Field(&f.MaxRetries, rule.Min(0), rule.Max(10)),
	)
}

func Index(r *web.Request) *web.Response {
	items, err := model.Query[models.Endpoint]().
		WithCount("webhook_logs").
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{
		"endpoints": items,
	})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[StoreEndpoint]()
	if err != nil {
		return web.Fail(err)
	}

	targets := normalizeTargets(form.TargetURLs, form.TargetURLsText)
	if len(targets) == 0 {
		return web.Invalid("target_urls", "Provide at least one valid http:// or https:// target URL.")
	}
	for _, target := range targets {
		if !isValidHTTPURL(target) {
			return web.Invalid("target_urls", "All target URLs must be valid http:// or https:// URLs.")
		}
	}

	maxRetries := 3
	if form.MaxRetries != nil {
		maxRetries = *form.MaxRetries
	}
	isActive := true
	if form.IsActive != nil {
		isActive = *form.IsActive
	}

	endpoint := models.Endpoint{
		Name:       strings.TrimSpace(form.Name),
		Slug:       strings.ToLower(strings.TrimSpace(form.Slug)),
		TargetURLs: db.NewJSON(targets),
		Secret:     form.Secret,
		MaxRetries: maxRetries,
		IsActive:   isActive,
	}

	if err := model.Create(r, &endpoint); err != nil {
		if db.IsUniqueViolation(err) {
			return web.Invalid("slug", "That endpoint slug is already taken.")
		}
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.Created(endpoint)
	}

	inertia.Flash(r, "toast", "Endpoint /hook/"+endpoint.Slug+" created.")
	return web.Back()
}

func Update(r *web.Request) *web.Response {
	endpoint, err := model.FromRoute[models.Endpoint](r, "endpoint")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[UpdateEndpoint]()
	if err != nil {
		return web.Fail(err)
	}

	values := db.Values{}
	if form.Name != nil && strings.TrimSpace(*form.Name) != "" {
		values["name"] = strings.TrimSpace(*form.Name)
	}
	if form.IsActive != nil {
		values["is_active"] = *form.IsActive
	}
	if form.MaxRetries != nil {
		values["max_retries"] = *form.MaxRetries
	}
	if form.Secret != nil {
		values["secret"] = form.Secret
	}
	if len(form.TargetURLs) > 0 || form.TargetURLsText != nil {
		rawText := ""
		if form.TargetURLsText != nil {
			rawText = *form.TargetURLsText
		}
		targets := normalizeTargets(form.TargetURLs, rawText)
		if len(targets) == 0 {
			return web.Invalid("target_urls", "Provide at least one valid http:// or https:// target URL.")
		}
		for _, target := range targets {
			if !isValidHTTPURL(target) {
				return web.Invalid("target_urls", "All target URLs must be valid http:// or https:// URLs.")
			}
		}
		values["target_urls"] = db.NewJSON(targets)
	}

	if len(values) > 0 {
		if err := model.Update(r, &endpoint, values); err != nil {
			return web.Fail(err)
		}
	}

	if r.ExpectsJSON() {
		return web.JSON(endpoint)
	}

	inertia.Flash(r, "toast", "Endpoint updated.")
	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	endpoint, err := model.FromRoute[models.Endpoint](r, "endpoint")
	if err != nil {
		return web.Fail(err)
	}

	if err := model.Delete(r, &endpoint); err != nil {
		return web.Fail(err)
	}

	if r.ExpectsJSON() {
		return web.NoContent()
	}

	inertia.Flash(r, "toast", "Endpoint deleted.")
	return web.Back()
}

func normalizeTargets(list []string, text string) []string {
	seen := make(map[string]struct{})
	var out []string

	add := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		if _, ok := seen[trimmed]; ok {
			return
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}

	for _, item := range list {
		add(item)
	}
	if text != "" {
		replacer := strings.NewReplacer("\r\n", "\n", ",", "\n")
		for line := range strings.SplitSeq(replacer.Replace(text), "\n") {
			add(line)
		}
	}

	return out
}

func isValidHTTPURL(raw string) bool {
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
