// Package model define las entidades del dominio y sus reglas invariantes:

package model

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"
)

// Role es el rol de un usuario dentro de la tienda.
type Role string

const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"
)

// Valid indica si el rol es uno de los conocidos. Se usa al parsear el JWT:

func (r Role) Valid() bool {
	return r == RoleUser || r == RoleAdmin
}

// Límites de contraseña. El máximo no es arbitrario: bcrypt solo considera los

const (
	PasswordMinLen = 10
	PasswordMaxLen = 72
	emailMaxLen    = 254
)

var (
	// ErrInvalidEmail indica un correo con formato inválido.
	ErrInvalidEmail = errors.New("email inválido")
	// ErrWeakPassword indica una contraseña que no cumple los mínimos.
	ErrWeakPassword = errors.New("contraseña débil")
)

// User es un usuario registrado. PasswordHash nunca se serializa a JSON.
type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         Role      `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
}

// NormalizeEmail valida el formato y devuelve el correo en minúsculas, que es

func NormalizeEmail(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > emailMaxLen {
		return "", ErrInvalidEmail
	}

	addr, err := mail.ParseAddress(trimmed)
	if err != nil {
		return "", ErrInvalidEmail
	}

	if addr.Name != "" || addr.Address != trimmed {
		return "", ErrInvalidEmail
	}
	if !strings.Contains(strings.SplitN(addr.Address, "@", 2)[1], ".") {
		return "", ErrInvalidEmail
	}

	return strings.ToLower(addr.Address), nil
}

// ValidatePassword aplica la fuerza mínima: longitud y variedad de caracteres.

func ValidatePassword(pwd string) error {
	if len(pwd) < PasswordMinLen {
		return fmt.Errorf("%w: mínimo %d caracteres", ErrWeakPassword, PasswordMinLen)
	}
	if len(pwd) > PasswordMaxLen {
		return fmt.Errorf("%w: máximo %d bytes", ErrWeakPassword, PasswordMaxLen)
	}

	var hasLetter, hasDigit bool
	for _, r := range pwd {
		switch {
		case unicode.IsLetter(r):
			hasLetter = true
		case unicode.IsDigit(r):
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return fmt.Errorf("%w: debe combinar letras y números", ErrWeakPassword)
	}

	return nil
}
