package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"ecommerce-api/internal/model"
)

// EnsureCart devuelve el id del carrito del usuario, creándolo si hace falta.
//
// ON CONFLICT DO NOTHING + SELECT en vez de "mirar y luego insertar": si dos
// peticiones del mismo usuario llegan a la vez, la perdedora no revienta con
// una violación de UNIQUE, simplemente lee el carrito que creó la otra.
func (q *queries) EnsureCart(ctx context.Context, userID int64) (int64, error) {
	var id int64
	err := q.db.QueryRow(ctx, `
		INSERT INTO carts (user_id) VALUES ($1)
		ON CONFLICT (user_id) DO NOTHING
		RETURNING id`, userID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		if pgErrorCode(err) == sqlStateForeignKeyViolation {
			return 0, ErrNotFound
		}
		return 0, fmt.Errorf("creando carrito: %w", err)
	}

	if err := q.db.QueryRow(ctx, "SELECT id FROM carts WHERE user_id = $1", userID).Scan(&id); err != nil {
		return 0, fmt.Errorf("buscando carrito: %w", err)
	}
	return id, nil
}

// CartItems devuelve las líneas del carrito con el precio y el stock actuales
// del producto: el carrito no congela precios, solo cantidades.
func (q *queries) CartItems(ctx context.Context, cartID int64) ([]model.CartItem, error) {
	rows, err := q.db.Query(ctx, `
		SELECT ci.id, ci.product_id, p.name, p.price_cents, ci.quantity, p.stock, ci.added_at
		FROM cart_items ci
		JOIN products p ON p.id = ci.product_id
		WHERE ci.cart_id = $1
		ORDER BY ci.id`, cartID)
	if err != nil {
		return nil, fmt.Errorf("leyendo carrito: %w", err)
	}
	defer rows.Close()

	items := []model.CartItem{}
	for rows.Next() {
		var it model.CartItem
		if err := rows.Scan(&it.ID, &it.ProductID, &it.ProductName, &it.UnitCents,
			&it.Quantity, &it.Stock, &it.AddedAt); err != nil {
			return nil, fmt.Errorf("leyendo línea de carrito: %w", err)
		}
		it.LineCents = it.UnitCents * int64(it.Quantity)
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorriendo carrito: %w", err)
	}
	return items, nil
}

// AddToCart suma quantity a la línea del producto (o la crea) y devuelve la
// cantidad total resultante. La suma la hace PostgreSQL en el UPDATE del
// ON CONFLICT para que dos "agregar 1" simultáneos den 2 y no 1.
func (q *queries) AddToCart(ctx context.Context, cartID, productID int64, quantity int) (int, error) {
	var total int
	err := q.db.QueryRow(ctx, `
		INSERT INTO cart_items (cart_id, product_id, quantity)
		VALUES ($1, $2, $3)
		ON CONFLICT (cart_id, product_id)
		DO UPDATE SET quantity = cart_items.quantity + EXCLUDED.quantity
		RETURNING quantity`, cartID, productID, quantity).Scan(&total)
	if err != nil {
		if pgErrorCode(err) == sqlStateForeignKeyViolation {
			return 0, ErrNotFound
		}
		return 0, fmt.Errorf("agregando al carrito: %w", err)
	}
	return total, nil
}

// SetCartItemQuantity fija la cantidad de una línea. El cart_id va en el WHERE
// para que un usuario no pueda tocar la línea de otro conociendo su id.
func (q *queries) SetCartItemQuantity(ctx context.Context, cartID, itemID int64, quantity int) (model.CartItem, error) {
	var it model.CartItem
	err := q.db.QueryRow(ctx, `
		UPDATE cart_items ci
		SET quantity = $3
		FROM products p
		WHERE ci.id = $2 AND ci.cart_id = $1 AND p.id = ci.product_id
		RETURNING ci.id, ci.product_id, p.name, p.price_cents, ci.quantity, p.stock, ci.added_at`,
		cartID, itemID, quantity).Scan(&it.ID, &it.ProductID, &it.ProductName, &it.UnitCents,
		&it.Quantity, &it.Stock, &it.AddedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.CartItem{}, ErrNotFound
	}
	if err != nil {
		return model.CartItem{}, fmt.Errorf("actualizando línea de carrito: %w", err)
	}
	it.LineCents = it.UnitCents * int64(it.Quantity)
	return it, nil
}

// DeleteCartItem quita una línea del carrito indicado.
func (q *queries) DeleteCartItem(ctx context.Context, cartID, itemID int64) error {
	tag, err := q.db.Exec(ctx, "DELETE FROM cart_items WHERE id = $1 AND cart_id = $2", itemID, cartID)
	if err != nil {
		return fmt.Errorf("borrando línea de carrito: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ClearCart vacía el carrito. Se llama al cerrar el checkout, dentro de la
// misma transacción que crea la orden.
func (q *queries) ClearCart(ctx context.Context, cartID int64) error {
	if _, err := q.db.Exec(ctx, "DELETE FROM cart_items WHERE cart_id = $1", cartID); err != nil {
		return fmt.Errorf("vaciando carrito: %w", err)
	}
	return nil
}
