package iprestrictions

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
)

type compiledRule struct {
	publicID, kind, reason, country string
	address                         netip.Addr
	network                         netip.Prefix
}
type Guard struct {
	repository Repository
	resolver   *Resolver
	logger     *slog.Logger
	rules      atomic.Value
}

func NewGuard(ctx context.Context, repository Repository, resolver *Resolver, logger *slog.Logger) (*Guard, error) {
	guard := &Guard{repository: repository, resolver: resolver, logger: logger}
	guard.rules.Store([]compiledRule{})
	if err := guard.Reload(ctx); err != nil {
		return nil, err
	}
	return guard, nil
}

func (guard *Guard) Reload(ctx context.Context) error {
	rules, err := guard.repository.Active(ctx)
	if err != nil {
		return err
	}
	compiled := make([]compiledRule, 0, len(rules))
	for _, rule := range rules {
		item := compiledRule{publicID: rule.PublicID, kind: rule.Type, reason: rule.Reason}
		switch rule.Type {
		case "full_ip":
			item.address, _ = netip.ParseAddr(rule.Value)
		case "ip_range":
			item.network, _ = netip.ParsePrefix(rule.Value)
		case "country":
			item.country = rule.Value
		}
		compiled = append(compiled, item)
	}
	guard.rules.Store(compiled)
	return nil
}

func (guard *Guard) CountryEnabled() bool                { return guard.resolver.CountryEnabled() }
func (guard *Guard) Client(request *http.Request) Client { return guard.resolver.Resolve(request) }

func (guard *Guard) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if exemptRestrictionPath(request.URL.Path) {
			next.ServeHTTP(writer, request)
			return
		}
		client := guard.resolver.Resolve(request)
		for _, rule := range guard.rules.Load().([]compiledRule) {
			matched := rule.kind == "full_ip" && client.Address.IsValid() && client.Address == rule.address || rule.kind == "ip_range" && client.Address.IsValid() && rule.network.Contains(client.Address) || rule.kind == "country" && client.Country != "" && client.Country == rule.country
			if !matched {
				continue
			}
			guard.logger.Warn("request blocked by IP restriction", "rule_id", rule.publicID, "path", request.URL.Path)
			writer.Header().Set("Content-Type", "application/json; charset=utf-8")
			writer.Header().Set("Cache-Control", "no-store")
			writer.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(writer).Encode(map[string]any{"success": false, "error": map[string]string{"code": "access_restricted", "message": "L’accès depuis cette adresse ou région est restreint."}, "meta": map[string]string{"api_version": "v3"}})
			return
		}
		next.ServeHTTP(writer, request)
	})
}

func exemptRestrictionPath(path string) bool {
	return path == "/health/live" || path == "/health/ready" || strings.HasPrefix(path, "/api/v3/admin/ip-restrictions")
}
