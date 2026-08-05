package config

import (
	"strings"
	"testing"
	"time"
)

const secretoValido = "secreto-de-pruebas-con-mas-de-32-caracteres"
const dsnValido = "postgres://user:pass@localhost:5432/ecommerce?sslmode=disable"

// setBase deja el entorno mínimo para que Load funcione. t.Setenv restaura los
// valores al terminar cada test.
func setBase(t *testing.T) {
	t.Helper()
	t.Setenv("JWT_SECRET", secretoValido)
	t.Setenv("DATABASE_URL", dsnValido)
}

func TestLoadValoresPorDefecto(t *testing.T) {
	setBase(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Port != "8080" {
		t.Errorf("puerto = %q", cfg.Port)
	}
	if cfg.AccessTTL != time.Hour {
		t.Errorf("access_ttl = %s", cfg.AccessTTL)
	}
	if cfg.BcryptCost != 12 {
		t.Errorf("bcrypt_cost = %d", cfg.BcryptCost)
	}
	if cfg.TaxBasisPoints != 1600 {
		t.Errorf("iva = %d puntos básicos, se esperaban 1600", cfg.TaxBasisPoints)
	}
	if cfg.ShippingCents != 9900 || cfg.FreeShippingThresholdCents != 99900 {
		t.Errorf("envío = %d / umbral = %d", cfg.ShippingCents, cfg.FreeShippingThresholdCents)
	}
}

func TestLoadRechazaConfiguracionInsegura(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
	}{
		{name: "sin secreto", env: map[string]string{"JWT_SECRET": ""}},
		{name: "secreto corto", env: map[string]string{"JWT_SECRET": "corto"}},
		{name: "sin dsn", env: map[string]string{"DATABASE_URL": ""}},
		{name: "dsn en blanco", env: map[string]string{"DATABASE_URL": "   "}},
		{name: "bcrypt demasiado barato", env: map[string]string{"BCRYPT_COST": "4"}},
		{name: "bcrypt fuera de rango", env: map[string]string{"BCRYPT_COST": "40"}},
		{name: "iva imposible", env: map[string]string{"TAX_BASIS_POINTS": "20000"}},
		{name: "pool vacío", env: map[string]string{"DB_MAX_CONNS": "0"}},
		{name: "envío negativo", env: map[string]string{"SHIPPING_CENTS": "-1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setBase(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			if _, err := Load(); err == nil {
				t.Fatal("Load debería fallar y no arrancar con esta configuración")
			}
		})
	}
}

func TestAccessTTLAceptaSegundos(t *testing.T) {
	setBase(t)
	t.Setenv("ACCESS_TTL", "900")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.AccessTTL != 15*time.Minute {
		t.Errorf("access_ttl = %s, se esperaban 15m", cfg.AccessTTL)
	}
}

func TestValorInvalidoCaeAlDefault(t *testing.T) {
	setBase(t)
	t.Setenv("ACCESS_TTL", "un-rato")
	t.Setenv("DB_MAX_CONNS", "muchas")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.AccessTTL != time.Hour {
		t.Errorf("access_ttl = %s, se esperaba el valor por defecto", cfg.AccessTTL)
	}
	if cfg.DBMaxConns != 10 {
		t.Errorf("db_max_conns = %d, se esperaba el valor por defecto", cfg.DBMaxConns)
	}
}

func TestIsAdminEmail(t *testing.T) {
	setBase(t)
	t.Setenv("ADMIN_EMAILS", " Jefa@Example.com , soporte@example.com ,")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if !cfg.IsAdminEmail("jefa@example.com") {
		t.Error("el correo debería reconocerse pese a las mayúsculas y los espacios")
	}
	if !cfg.IsAdminEmail("soporte@example.com") {
		t.Error("falta el segundo correo de la lista")
	}
	if cfg.IsAdminEmail("cualquiera@example.com") {
		t.Error("un correo fuera de la lista no puede ser admin")
	}
	if len(cfg.AdminEmails) != 2 {
		t.Errorf("admins = %d, se esperaban 2 (la coma final no cuenta)", len(cfg.AdminEmails))
	}
}

func TestLogValueNoFiltraSecretos(t *testing.T) {
	setBase(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	rendered := cfg.LogValue().String()
	if strings.Contains(rendered, secretoValido) || strings.Contains(rendered, "pass") {
		t.Errorf("la configuración registrada filtra credenciales: %s", rendered)
	}
}
