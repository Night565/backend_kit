package httpx

import (
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
)

type routeMethods struct {
	pattern string
	methods map[string]struct{}
}

func MethodNotAllowedFor(routes chi.Routes) http.HandlerFunc {
	var (
		once     sync.Once
		compiled []routeMethods
	)

	load := func() {
		_ = chi.Walk(routes, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			if route == "/*" {
				return nil
			}
			compiled = append(compiled, routeMethods{
				pattern: route,
				methods: map[string]struct{}{strings.ToUpper(method): {}},
			})
			return nil
		})
	}

	return func(w http.ResponseWriter, r *http.Request) {
		once.Do(load)

		path := r.URL.Path
		paths := []string{path}
		if rctx := chi.RouteContext(r.Context()); rctx != nil && rctx.RoutePath != "" && rctx.RoutePath != path {
			paths = append(paths, rctx.RoutePath)
		}

		allowed := make(map[string]struct{})
		for _, route := range compiled {
			for _, candidate := range paths {
				if !matchRoute(route.pattern, candidate) {
					continue
				}
				for method := range route.methods {
					allowed[method] = struct{}{}
				}
				break
			}
		}

		if len(allowed) > 0 {
			methods := make([]string, 0, len(allowed))
			for method := range allowed {
				methods = append(methods, method)
			}
			sort.Strings(methods)
			w.Header().Set("Allow", strings.Join(methods, ", "))
		}
		MethodNotAllowed(w, r)
	}
}

func matchRoute(pattern, path string) bool {
	patternParts := strings.Split(strings.Trim(pattern, "/"), "/")
	pathParts := strings.Split(strings.Trim(path, "/"), "/")

	for index, part := range patternParts {
		if part == "*" {
			return true
		}
		if index >= len(pathParts) {
			return false
		}
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			continue
		}
		if part != pathParts[index] {
			return false
		}
	}
	return len(patternParts) == len(pathParts)
}
