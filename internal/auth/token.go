// Package auth emite y valida las credenciales del sistema: access tokens JWT

package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"ecommerce-api/internal/model"
)

var (
	// ErrExpired indica que el token venció. Se distingue de ErrInvalid para

	ErrExpired = errors.New("token expirado")
	// ErrInvalid cubre firma incorrecta, algoritmo no permitido, claims

	ErrInvalid = errors.New("token inválido")
)

// Claims son los claims del access token: los registrados de JWT más el rol,

type Claims struct {
	Role model.Role `json:"role"`
	jwt.RegisteredClaims
}

// UserID devuelve el ID de usuario guardado en el claim "sub".
func (c *Claims) UserID() (int64, error) {
	return strconv.ParseInt(c.Subject, 10, 64)
}

// Manager firma y valida access tokens.
type Manager struct {
	secret    []byte
	issuer    string
	accessTTL time.Duration

	now func() time.Time
}

// NewManager crea un Manager. El secreto viene de configuración, nunca del código.
func NewManager(secret []byte, issuer string, accessTTL time.Duration) *Manager {
	return &Manager{
		secret:    secret,
		issuer:    issuer,
		accessTTL: accessTTL,
		now:       time.Now,
	}
}

// WithClock devuelve una copia del Manager con otro reloj. Solo para tests.
func (m *Manager) WithClock(now func() time.Time) *Manager {
	clone := *m
	clone.now = now
	return &clone
}

// AccessTTL expone la vida del access token (se devuelve como expires_in).
func (m *Manager) AccessTTL() time.Duration { return m.accessTTL }

// NewAccessToken firma un access token para el usuario indicado.
func (m *Manager) NewAccessToken(userID int64, role model.Role) (string, time.Time, error) {
	now := m.now()
	expiresAt := now.Add(m.accessTTL)

	claims := Claims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(userID, 10),
			Issuer:    m.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
		},
	}

	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("firmando token: %w", err)
	}

	return signed, expiresAt, nil
}

// Parse valida firma, algoritmo, emisor y vigencia, y devuelve los claims.
func (m *Manager) Parse(raw string) (*Claims, error) {
	claims := &Claims{}

	_, err := jwt.ParseWithClaims(raw, claims,
		func(t *jwt.Token) (any, error) { return m.secret, nil },

		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(m.issuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(m.now),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpired
		}
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}

	if !claims.Role.Valid() {
		return nil, fmt.Errorf("%w: rol desconocido", ErrInvalid)
	}
	if _, err := claims.UserID(); err != nil {
		return nil, fmt.Errorf("%w: subject no numérico", ErrInvalid)
	}

	return claims, nil
}
