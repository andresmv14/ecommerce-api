package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"ecommerce-api/internal/model"
)

const orderColumns = `id, user_id, status, subtotal_cents, tax_cents, shipping_cents, total_cents, created_at, updated_at`

// CreateOrder inserta la cabecera y sus líneas. Está pensada para llamarse
// dentro de RunInTx: si el commit no llega, la orden entera desaparece.
func (q *queries) CreateOrder(ctx context.Context, o NewOrder) (model.Order, error) {
	var order model.Order
	err := q.db.QueryRow(ctx, `
		INSERT INTO orders (user_id, status, subtotal_cents, tax_cents, shipping_cents, total_cents)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING `+orderColumns,
		o.UserID, o.Status, o.Totals.SubtotalCents, o.Totals.TaxCents,
		o.Totals.ShippingCents, o.Totals.TotalCents).Scan(
		&order.ID, &order.UserID, &order.Status, &order.Totals.SubtotalCents,
		&order.Totals.TaxCents, &order.Totals.ShippingCents, &order.Totals.TotalCents,
		&order.CreatedAt, &order.UpdatedAt)
	if err != nil {
		return model.Order{}, fmt.Errorf("insertando orden: %w", err)
	}
	order.Totals.Total = model.FormatCents(order.Totals.TotalCents)

	order.Items = make([]model.OrderItem, 0, len(o.Items))
	for _, item := range o.Items {
		var saved model.OrderItem
		err := q.db.QueryRow(ctx, `
			INSERT INTO order_items (order_id, product_id, product_name, unit_price_cents, quantity)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id, product_id, product_name, unit_price_cents, quantity`,
			order.ID, item.ProductID, item.ProductName, item.UnitCents, item.Quantity).Scan(
			&saved.ID, &saved.ProductID, &saved.ProductName, &saved.UnitCents, &saved.Quantity)
		if err != nil {
			return model.Order{}, fmt.Errorf("insertando línea de orden: %w", err)
		}
		saved.LineCents = saved.UnitCents * int64(saved.Quantity)
		order.Items = append(order.Items, saved)
	}

	return order, nil
}

// OrderByID devuelve una orden con sus líneas.
func (q *queries) OrderByID(ctx context.Context, id int64) (model.Order, error) {
	row := q.db.QueryRow(ctx, "SELECT "+orderColumns+" FROM orders WHERE id = $1", id)

	order, err := scanOrder(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Order{}, ErrNotFound
	}
	if err != nil {
		return model.Order{}, fmt.Errorf("buscando orden: %w", err)
	}

	if err := q.attachItems(ctx, []*model.Order{&order}); err != nil {
		return model.Order{}, err
	}
	return order, nil
}

// LockOrderForUpdate lee la orden con FOR UPDATE. Es lo que impide que dos
// cambios de estado simultáneos lean ambos "pendiente" y apliquen los dos su
// transición sobre el mismo punto de partida.
func (q *queries) LockOrderForUpdate(ctx context.Context, id int64) (model.Order, error) {
	row := q.db.QueryRow(ctx, "SELECT "+orderColumns+" FROM orders WHERE id = $1 FOR UPDATE", id)

	order, err := scanOrder(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Order{}, ErrNotFound
	}
	if err != nil {
		return model.Order{}, fmt.Errorf("bloqueando orden: %w", err)
	}

	if err := q.attachItems(ctx, []*model.Order{&order}); err != nil {
		return model.Order{}, err
	}
	return order, nil
}

// OrdersByUser devuelve el historial paginado y el total de órdenes.
func (q *queries) OrdersByUser(ctx context.Context, userID int64, page model.Page) ([]model.Order, int, error) {
	rows, err := q.db.Query(ctx, `
		SELECT `+orderColumns+`, COUNT(*) OVER() AS total
		FROM orders
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3`, userID, page.Size, page.Offset())
	if err != nil {
		return nil, 0, fmt.Errorf("listando órdenes: %w", err)
	}
	defer rows.Close()

	orders := []model.Order{}
	total := 0
	for rows.Next() {
		var o model.Order
		if err := rows.Scan(&o.ID, &o.UserID, &o.Status, &o.Totals.SubtotalCents, &o.Totals.TaxCents,
			&o.Totals.ShippingCents, &o.Totals.TotalCents, &o.CreatedAt, &o.UpdatedAt, &total); err != nil {
			return nil, 0, fmt.Errorf("leyendo orden: %w", err)
		}
		o.Totals.Total = model.FormatCents(o.Totals.TotalCents)
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("recorriendo órdenes: %w", err)
	}

	refs := make([]*model.Order, len(orders))
	for i := range orders {
		refs[i] = &orders[i]
	}
	if err := q.attachItems(ctx, refs); err != nil {
		return nil, 0, err
	}

	return orders, total, nil
}

// UpdateOrderStatus escribe el nuevo estado. La validez de la transición es
// cosa del service; aquí solo se persiste.
func (q *queries) UpdateOrderStatus(ctx context.Context, id int64, status model.OrderStatus) error {
	tag, err := q.db.Exec(ctx, "UPDATE orders SET status = $2, updated_at = now() WHERE id = $1", id, status)
	if err != nil {
		return fmt.Errorf("actualizando estado de orden: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// attachItems carga las líneas de varias órdenes en una sola consulta, en vez
// de una por orden (el clásico N+1 al pintar el historial).
func (q *queries) attachItems(ctx context.Context, orders []*model.Order) error {
	if len(orders) == 0 {
		return nil
	}

	byID := make(map[int64]*model.Order, len(orders))
	ids := make([]int64, 0, len(orders))
	for _, o := range orders {
		o.Items = []model.OrderItem{}
		byID[o.ID] = o
		ids = append(ids, o.ID)
	}

	rows, err := q.db.Query(ctx, `
		SELECT order_id, id, product_id, product_name, unit_price_cents, quantity
		FROM order_items
		WHERE order_id = ANY($1::bigint[])
		ORDER BY id`, ids)
	if err != nil {
		return fmt.Errorf("leyendo líneas de orden: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var orderID int64
		var it model.OrderItem
		if err := rows.Scan(&orderID, &it.ID, &it.ProductID, &it.ProductName, &it.UnitCents, &it.Quantity); err != nil {
			return fmt.Errorf("leyendo línea de orden: %w", err)
		}
		it.LineCents = it.UnitCents * int64(it.Quantity)
		if o, ok := byID[orderID]; ok {
			o.Items = append(o.Items, it)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("recorriendo líneas de orden: %w", err)
	}
	return nil
}

func scanOrder(row pgx.Row) (model.Order, error) {
	var o model.Order
	err := row.Scan(&o.ID, &o.UserID, &o.Status, &o.Totals.SubtotalCents, &o.Totals.TaxCents,
		&o.Totals.ShippingCents, &o.Totals.TotalCents, &o.CreatedAt, &o.UpdatedAt)
	if err != nil {
		return model.Order{}, err
	}
	o.Totals.Total = model.FormatCents(o.Totals.TotalCents)
	return o, nil
}
