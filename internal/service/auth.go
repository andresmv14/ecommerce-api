// Package service contiene la lógica de negocio: precios, reglas del carrito,

package service

import (
	"context"
	"errors"
	"fmt"

	"ecommerce-api/internal/auth"
	"ecommerce-api/internal/model"
	"ecommerce-api/internal/repository"
)

// Credentials es el par de tokens y datos que se devuelve tras un login.
type Credentials struct {
	AccessToken string     `json:"access_token"`
	TokenType   string     `json:"token_type"`
	ExpiresIn   int        `json:"expires_in"`
	User        model.User `json:"user"`
}

// Auth implementa registro y login.
type Auth struct {
	users  repository.UserRepository
	hasher *auth.Hasher
	tokens *auth.Manager

	isAdminEmail func(string) bool
}

// NewAuth construye el servicio de autenticación.
func NewAuth(users repository.UserRepository, hasher *auth.Hasher, tokens *auth.Manager, isAdminEmail func(string) bool) *Auth {
	if isAdminEmail == nil {
		isAdminEmail = func(string) bool { return false }
	}
	return &Auth{users: users, hasher: hasher, tokens: tokens, isAdminEmail: isAdminEmail}
}

// Register da de alta un usuario validando correo y contraseña antes de tocar

func (a *Auth) Register(ctx context.Context, email, password string) (model.User, error) {
	normalized, err := model.NormalizeEmail(email)
	if err != nil {
		return model.User{}, err
	}
	if err := model.ValidatePassword(password); err != nil {
		return model.User{}, err
	}

	hash, err := a.hasher.Hash(password)
	if err != nil {
		return model.User{}, err
	}

	role := model.RoleUser
	if a.isAdminEmail(normalized) {
		role = model.RoleAdmin
	}

	u, err := a.users.CreateUser(ctx, normalized, hash, role)
	if errors.Is(err, repository.ErrEmailTaken) {
		return model.User{}, ErrEmailTaken
	}
	if err != nil {
		return model.User{}, err
	}
	return u, nil
}

// Login verifica las credenciales y emite un access token.
func (a *Auth) Login(ctx context.Context, email, password string) (Credentials, error) {
	normalized, err := model.NormalizeEmail(email)
	if err != nil {
		a.hasher.CompareDummy(password)
		return Credentials{}, ErrInvalidCredentials
	}

	u, err := a.users.UserByEmail(ctx, normalized)
	if errors.Is(err, repository.ErrNotFound) {
		a.hasher.CompareDummy(password)
		return Credentials{}, ErrInvalidCredentials
	}
	if err != nil {
		return Credentials{}, err
	}

	if !a.hasher.Compare(u.PasswordHash, password) {
		return Credentials{}, ErrInvalidCredentials
	}

	access, _, err := a.tokens.NewAccessToken(u.ID, u.Role)
	if err != nil {
		return Credentials{}, fmt.Errorf("emitiendo access token: %w", err)
	}

	return Credentials{
		AccessToken: access,
		TokenType:   "Bearer",
		ExpiresIn:   int(a.tokens.AccessTTL().Seconds()),
		User:        u,
	}, nil
}

// Profile devuelve el usuario detrás de un access token válido.
func (a *Auth) Profile(ctx context.Context, id int64) (model.User, error) {
	u, err := a.users.UserByID(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return model.User{}, ErrNotFound
	}
	return u, err
}
