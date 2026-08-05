package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"ecommerce-api/internal/auth"
	"ecommerce-api/internal/model"
)

type ctxKey int

const (
	ctxKeyUserID ctxKey = iota
	ctxKeyRole
)

// UserIDFrom devuelve el ID de usuario que puso el middleware de autenticación.
func UserIDFrom(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(ctxKeyUserID).(int64)
	return id, ok
}

// RoleFrom devuelve el rol del usuario autenticado.
func RoleFrom(ctx context.Context) (model.Role, bool) {
	role, ok := ctx.Value(ctxKeyRole).(model.Role)
	return role, ok
}

type middleware func(http.Handler) http.Handler

func chain(h http.Handler, mws ...middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

func authenticate(tm *auth.Manager) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, ok := bearerToken(r)
			if !ok {
				w.Header().Set("WWW-Authenticate", `Bearer realm="api"`)
				writeError(w, http.StatusUnauthorized, "missing_token",
					"falta el header Authorization: Bearer <token>")
				return
			}

			claims, err := tm.Parse(raw)
			if err != nil {
				switch {
				case errors.Is(err, auth.ErrExpired):
					w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token", error_description="token expirado"`)
					writeError(w, http.StatusUnauthorized, "token_expired",
						"el access token expiró, vuelve a iniciar sesión")
				default:
					w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
					writeError(w, http.StatusUnauthorized, "invalid_token", "token inválido")
				}
				return
			}

			userID, _ := claims.UserID()

			ctx := context.WithValue(r.Context(), ctxKeyUserID, userID)
			ctx = context.WithValue(ctx, ctxKeyRole, claims.Role)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func requireRole(required model.Role) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, ok := RoleFrom(r.Context())
			if !ok {
				writeError(w, http.StatusUnauthorized, "missing_token", "se requiere autenticación")
				return
			}
			if role != required {
				writeError(w, http.StatusForbidden, "forbidden",
					"no tienes permisos para acceder a este recurso")
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic recuperado", "método", r.Method, "ruta", r.URL.Path, "panic", rec)
				writeError(w, http.StatusInternalServerError, "internal_error", "error interno")
			}
		}()

		next.ServeHTTP(w, r)
	})
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(rec, r)

		slog.Info("petición",
			"método", r.Method,
			"ruta", r.URL.Path,
			"estado", rec.status,
			"duración", time.Since(start).Round(time.Millisecond))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func bearerToken(r *http.Request) (string, bool) {
	header := r.Header.Get("Authorization")
	if header == "" {
		return "", false
	}

	scheme, value, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}

	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}

	return value, true
}
