package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"lms.local/platform/internal/platform/config"
)

type responseEnvelope struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data,omitempty"`
	Error   interface{} `json:"error,omitempty"`
	Meta    interface{} `json:"meta,omitempty"`
}

type statusPayload struct {
	Service      string            `json:"service"`
	Version      string            `json:"version"`
	Environment  string            `json:"environment"`
	Status       string            `json:"status"`
	Dependencies map[string]string `json:"dependencies,omitempty"`
}

type ReadinessProbe interface {
	Readiness(context.Context) (map[string]string, bool)
}

type RouteRegistrar interface {
	RegisterRoutes(*http.ServeMux)
}

func New(cfg config.Config, logger *slog.Logger, readinessProbe ReadinessProbe, registrars ...RouteRegistrar) *http.Server {
	return NewWithAccessMiddleware(cfg, logger, readinessProbe, nil, registrars...)
}

func NewWithAccessMiddleware(cfg config.Config, logger *slog.Logger, readinessProbe ReadinessProbe, accessMiddleware func(http.Handler) http.Handler, registrars ...RouteRegistrar) *http.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health/live", func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, responseEnvelope{
			Success: true,
			Data: statusPayload{
				Service:     cfg.ServiceName,
				Version:     cfg.Version,
				Environment: cfg.Environment,
				Status:      "live",
			},
		})
	})

	mux.HandleFunc("GET /health/ready", func(writer http.ResponseWriter, request *http.Request) {
		dependencies := map[string]string{}
		ready := true
		if readinessProbe != nil {
			dependencies, ready = readinessProbe.Readiness(request.Context())
		}

		status := http.StatusOK
		statusName := "ready"
		if !ready {
			status = http.StatusServiceUnavailable
			statusName = "unavailable"
		}

		writeJSON(writer, status, responseEnvelope{
			Success: ready,
			Data: statusPayload{
				Service:      cfg.ServiceName,
				Version:      cfg.Version,
				Environment:  cfg.Environment,
				Status:       statusName,
				Dependencies: dependencies,
			},
		})
	})

	mux.HandleFunc("GET /api/v3/meta", func(writer http.ResponseWriter, _ *http.Request) {
		writeJSON(writer, http.StatusOK, responseEnvelope{
			Success: true,
			Data: map[string]string{
				"name":        cfg.ServiceName,
				"version":     cfg.Version,
				"environment": cfg.Environment,
				"api_version": "v3",
			},
		})
	})

	for _, registrar := range registrars {
		if registrar != nil {
			registrar.RegisterRoutes(mux)
		}
	}

	var routed http.Handler = mux
	if accessMiddleware != nil {
		routed = accessMiddleware(routed)
	}
	handler := recoverPanic(logger, requestLogger(logger, securityHeaders(requestID(routed))))

	return &http.Server{
		Addr:              cfg.HTTPAddress,
		Handler:           handler,
		ReadTimeout:       cfg.ReadTimeout,
		ReadHeaderTimeout: cfg.HeaderTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}
}

func writeJSON(writer http.ResponseWriter, status int, payload responseEnvelope) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(payload)
}

func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestID := request.Header.Get("X-Request-ID")
		if requestID == "" {
			requestID = randomID()
		}

		writer.Header().Set("X-Request-ID", requestID)
		next.ServeHTTP(writer, request)
	})
}

func randomID() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "request-id-unavailable"
	}

	return hex.EncodeToString(buffer)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("X-Content-Type-Options", "nosniff")
		writer.Header().Set("X-Frame-Options", "DENY")
		writer.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		writer.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(writer, request)
	})
}

func requestLogger(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		startedAt := time.Now()
		next.ServeHTTP(writer, request)
		logger.Info("http request",
			"method", request.Method,
			"path", request.URL.Path,
			"duration_ms", time.Since(startedAt).Milliseconds(),
		)
	})
}

func recoverPanic(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("http panic recovered", "error", recovered, "stack", string(debug.Stack()))
				writeJSON(writer, http.StatusInternalServerError, responseEnvelope{
					Success: false,
					Error: map[string]string{
						"code":    "internal_error",
						"message": "An unexpected error occurred.",
					},
				})
			}
		}()

		next.ServeHTTP(writer, request)
	})
}

func Shutdown(server *http.Server, ctx context.Context) error {
	return server.Shutdown(ctx)
}
