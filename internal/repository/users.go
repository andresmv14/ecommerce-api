package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"ecommerce-api/internal/model"
)

const userColumns = "id, email, password_hash, role, created_at"

// CreateUser da de alta un usuario. El correo llega ya normalizado desde el
// service; aquí solo se traduce la violación del UNIQUE a un error del dominio.
func (q *queries) CreateUser(ctx context.Context, email, passwordHash string, role model.Role) (model.User, error) {
	row := q.db.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, role)
		VALUES ($1, $2, $3)
		RETURNING `+userColumns, email, passwordHash, role)

	u, err := scanUser(row)
	if err != nil {
		if pgErrorCode(err) == sqlStateUniqueViolation {
			return model.User{}, ErrEmailTaken
		}
		return model.User{}, fmt.Errorf("insertando usuario: %w", err)
	}
	return u, nil
}

// UserByEmail busca por correo exacto (ya en minúsculas).
func (q *queries) UserByEmail(ctx context.Context, email string) (model.User, error) {
	row := q.db.QueryRow(ctx, "SELECT "+userColumns+" FROM users WHERE email = $1", email)

	u, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.User{}, ErrNotFound
	}
	if err != nil {
		return model.User{}, fmt.Errorf("buscando usuario por email: %w", err)
	}
	return u, nil
}

// UserByID busca por identificador.
func (q *queries) UserByID(ctx context.Context, id int64) (model.User, error) {
	row := q.db.QueryRow(ctx, "SELECT "+userColumns+" FROM users WHERE id = $1", id)

	u, err := scanUser(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.User{}, ErrNotFound
	}
	if err != nil {
		return model.User{}, fmt.Errorf("buscando usuario por id: %w", err)
	}
	return u, nil
}

func scanUser(row pgx.Row) (model.User, error) {
	var u model.User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt)
	return u, err
}
