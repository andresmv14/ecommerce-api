// Package config carga la configuración desde variables de entorno. Lo que no

package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

const secretMinLen = 32

// Config agrupa todos los parámetros ajustables del servicio.
type Config struct {
	Port string

	DatabaseURL string

	DBMaxConns int32

	JWTSecret []byte

	JWTIssuer string

	AccessTTL time.Duration

	BcryptCost int

	AdminEmails map[string]struct{}

	TaxBasisPoints int64

	ShippingCents int64

	FreeShippingThresholdCents int64
}

// Load lee la configuración del entorno y valida lo que no puede fallar en

func Load() (Config, error) {
	secret := os.Getenv("JWT_SECRET")
	if len(secret) < secretMinLen {
		return Config{}, fmt.Errorf(
			"JWT_SECRET debe tener al menos %d caracteres (actual: %d); genera uno con: openssl rand -base64 48",
			secretMinLen, len(secret))
	}

	dsn := os.Getenv("DATABASE_URL")
	if strings.TrimSpace(dsn) == "" {
		return Config{}, errors.New("DATABASE_URL es obligatoria (ej. postgres://user:pass@localhost:5432/ecommerce?sslmode=disable)")
	}

	cost := getEnvInt("BCRYPT_COST", 12)
	if cost < 10 || cost > 31 {
		return Config{}, errors.New("BCRYPT_COST debe estar entre 10 y 31")
	}

	tax := int64(getEnvInt("TAX_BASIS_POINTS", 1600))
	if tax < 0 || tax > 10_000 {
		return Config{}, errors.New("TAX_BASIS_POINTS debe estar entre 0 y 10000")
	}

	cfg := Config{
		Port:                       getEnv("PORT", "8080"),
		DatabaseURL:                dsn,
		DBMaxConns:                 int32(getEnvInt("DB_MAX_CONNS", 10)),
		JWTSecret:                  []byte(secret),
		JWTIssuer:                  getEnv("JWT_ISSUER", "ecommerce-api"),
		AccessTTL:                  getEnvDuration("ACCESS_TTL", time.Hour),
		BcryptCost:                 cost,
		AdminEmails:                parseEmails(os.Getenv("ADMIN_EMAILS")),
		TaxBasisPoints:             tax,
		ShippingCents:              int64(getEnvInt("SHIPPING_CENTS", 9900)),
		FreeShippingThresholdCents: int64(getEnvInt("FREE_SHIPPING_THRESHOLD_CENTS", 99900)),
	}

	if cfg.DBMaxConns < 1 {
		return Config{}, errors.New("DB_MAX_CONNS debe ser >= 1")
	}
	if cfg.ShippingCents < 0 || cfg.FreeShippingThresholdCents < 0 {
		return Config{}, errors.New("los importes de envío no pueden ser negativos")
	}

	return cfg, nil
}

// IsAdminEmail indica si un correo (ya normalizado) debe recibir rol admin.
func (c Config) IsAdminEmail(email string) bool {
	_, ok := c.AdminEmails[email]
	return ok
}

// LogValue define cómo se registra la configuración: sin el secreto, ni

func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("port", c.Port),
		slog.Int("db_max_conns", int(c.DBMaxConns)),
		slog.String("issuer", c.JWTIssuer),
		slog.Duration("access_ttl", c.AccessTTL),
		slog.Int("bcrypt_cost", c.BcryptCost),
		slog.Int64("tax_basis_points", c.TaxBasisPoints),
		slog.Int64("shipping_cents", c.ShippingCents),
		slog.Int("admins", len(c.AdminEmails)),
	)
}

func parseEmails(raw string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		email := strings.ToLower(strings.TrimSpace(part))
		if email != "" {
			out[email] = struct{}{}
		}
	}
	return out
}

func getEnv(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) int {
	raw, ok := os.LookupEnv(key)
	if !ok || raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		slog.Warn("valor inválido en variable de entorno, se usa el valor por defecto",
			"variable", key, "valor", raw, "default", def)
		return def
	}
	return n
}

func getEnvDuration(key string, def time.Duration) time.Duration {
	raw, ok := os.LookupEnv(key)
	if !ok || raw == "" {
		return def
	}

	if d, err := time.ParseDuration(raw); err == nil && d > 0 {
		return d
	}
	if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}

	slog.Warn("duración inválida en variable de entorno, se usa el valor por defecto",
		"variable", key, "valor", raw, "default", def)
	return def
}
