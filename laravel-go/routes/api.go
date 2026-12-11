package routes

import (
	"sort"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/models"
)

type domainCount struct {
	Domain string `json:"domain"`
	Count  int    `json:"count"`
}

type summaryResponse struct {
	TotalUsers  int           `json:"total_users"`
	DomainCount int           `json:"domain_count"`
	Domains     []domainCount `json:"domains"`
}

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/version", version)
	route.Get("/ping", ping)
	route.Get("/users", usersIndex)
	route.Get("/users/{user}", usersShow)
	route.Get("/users-summary", usersSummary)
}

func version(*web.Request) *web.Response {
	return web.JSON(map[string]string{"laravel": laravel.Version})
}

func ping(*web.Request) *web.Response {
	return web.JSON(map[string]bool{"ok": true})
}

func usersIndex(r *web.Request) *web.Response {
	users, err := model.Query[models.User]().OrderBy("id").Limit(10).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(users)
}

func usersShow(r *web.Request) *web.Response {
	user, err := model.Find[models.User](r, r.PathValue("user"))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(user)
}

func usersSummary(r *web.Request) *web.Response {
	users, err := model.Query[models.User]().OrderBy("id").Limit(1000).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	counts := make(map[string]int, 16)
	for _, u := range users {
		if _, domain, ok := strings.Cut(u.Email, "@"); ok {
			counts[domain]++
		}
	}

	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	domains := make([]domainCount, 0, len(keys))
	for _, k := range keys {
		domains = append(domains, domainCount{Domain: k, Count: counts[k]})
	}

	return web.JSON(summaryResponse{
		TotalUsers:  len(users),
		DomainCount: len(domains),
		Domains:     domains,
	})
}
