package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// IdempotentResponse devuelve la respuesta guardada para esa clave, o
// ErrNotFound si la clave todavía no se ha usado.
func (q *queries) IdempotentResponse(ctx context.Context, userID int64, key string) ([]byte, error) {
	var response []byte
	err := q.db.QueryRow(ctx,
		"SELECT response FROM idempotency_keys WHERE user_id = $1 AND key = $2",
		userID, key).Scan(&response)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("buscando clave de idempotencia: %w", err)
	}
	return response, nil
}

// SaveIdempotentResponse asocia la clave con la orden y su respuesta.
//
// La violación del UNIQUE (user_id, key) se traduce a
// ErrDuplicateIdempotencyKey en vez de tratarse como fallo interno: significa
// que otra transacción con la misma clave ganó la carrera, y quien pierde debe
// abortar y devolver la orden que ya existe.
func (q *queries) SaveIdempotentResponse(ctx context.Context, userID int64, key string, orderID int64, response []byte) error {
	_, err := q.db.Exec(ctx, `
		INSERT INTO idempotency_keys (user_id, key, order_id, response)
		VALUES ($1, $2, $3, $4)`, userID, key, orderID, response)
	if err != nil {
		if pgErrorCode(err) == sqlStateUniqueViolation {
			return ErrDuplicateIdempotencyKey
		}
		return fmt.Errorf("guardando clave de idempotencia: %w", err)
	}
	return nil
}
