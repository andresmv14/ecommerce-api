package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"ecommerce-api/internal/model"
	"ecommerce-api/internal/repository"
)

const maxIdempotencyKeyLen = 128

var errIdempotencyRace = errors.New("otra petición con la misma clave llegó primero")

// Orders implementa el checkout y el ciclo de vida de las órdenes.
type Orders struct {
	store   repository.Store
	pricing Pricing
}

// NewOrders construye el servicio de órdenes.
func NewOrders(store repository.Store, pricing Pricing) *Orders {
	return &Orders{store: store, pricing: pricing}
}

// OrderPage es una página del historial de órdenes.
type OrderPage struct {
	Orders   []model.Order `json:"orders"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
	Total    int           `json:"total"`
}

// Checkout convierte el carrito del usuario en una orden.

func (o *Orders) Checkout(ctx context.Context, userID int64, idempotencyKey string) (model.Order, bool, error) {
	key := strings.TrimSpace(idempotencyKey)
	if err := validateIdempotencyKey(key); err != nil {
		return model.Order{}, false, err
	}

	if key != "" {
		if order, found, err := o.replay(ctx, userID, key); err != nil {
			return model.Order{}, false, err
		} else if found {
			return order, true, nil
		}
	}

	var order model.Order
	err := o.store.RunInTx(ctx, func(ctx context.Context, q repository.Querier) error {
		cartID, err := q.EnsureCart(ctx, userID)
		if err != nil {
			return err
		}

		items, err := q.CartItems(ctx, cartID)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return ErrEmptyCart
		}

		ids := make([]int64, 0, len(items))
		for _, it := range items {
			ids = append(ids, it.ProductID)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

		locked, err := q.LockProductsForUpdate(ctx, ids)
		if err != nil {
			return err
		}

		var subtotal int64
		lines := make([]repository.NewOrderItem, 0, len(items))
		for _, it := range items {
			product, ok := locked[it.ProductID]
			if !ok {
				return fmt.Errorf("%w: el producto %d ya no existe", ErrProductUnavailable, it.ProductID)
			}
			if !product.Active {
				return fmt.Errorf("%w: %s", ErrProductUnavailable, product.Name)
			}
			if product.Stock < it.Quantity {
				return &StockError{
					ProductID: product.ID, ProductName: product.Name,
					Requested: it.Quantity, Available: product.Stock,
				}
			}

			subtotal += product.PriceCents * int64(it.Quantity)
			lines = append(lines, repository.NewOrderItem{
				ProductID:   product.ID,
				ProductName: product.Name,
				UnitCents:   product.PriceCents,
				Quantity:    it.Quantity,
			})
		}

		order, err = q.CreateOrder(ctx, repository.NewOrder{
			UserID: userID,
			Status: model.StatusPendiente,
			Totals: o.pricing.Totals(subtotal),
			Items:  lines,
		})
		if err != nil {
			return err
		}

		for _, line := range lines {
			if err := q.AdjustStock(ctx, line.ProductID, -line.Quantity); err != nil {
				return err
			}
		}

		if err := q.ClearCart(ctx, cartID); err != nil {
			return err
		}

		if key == "" {
			return nil
		}

		payload, err := json.Marshal(order)
		if err != nil {
			return fmt.Errorf("serializando respuesta idempotente: %w", err)
		}
		if err := q.SaveIdempotentResponse(ctx, userID, key, order.ID, payload); err != nil {
			if errors.Is(err, repository.ErrDuplicateIdempotencyKey) {
				return errIdempotencyRace
			}
			return err
		}
		return nil
	})

	if err != nil {
		if key != "" {
			stored, found, replayErr := o.replay(ctx, userID, key)
			if replayErr != nil {
				return model.Order{}, false, replayErr
			}
			if found {
				return stored, true, nil
			}
		}
		if errors.Is(err, errIdempotencyRace) {
			return model.Order{}, false, fmt.Errorf("checkout concurrente con la misma clave: %w", err)
		}
		return model.Order{}, false, err
	}

	return order, false, nil
}

// List devuelve el historial paginado del usuario.
func (o *Orders) List(ctx context.Context, userID int64, page, pageSize int) (OrderPage, error) {
	p := normalizePage(page, pageSize)

	orders, total, err := o.store.OrdersByUser(ctx, userID, p)
	if err != nil {
		return OrderPage{}, err
	}
	return OrderPage{Orders: orders, Page: p.Number, PageSize: p.Size, Total: total}, nil
}

// Get devuelve una orden. Un usuario solo ve las suyas; un admin, cualquiera.
func (o *Orders) Get(ctx context.Context, orderID, requesterID int64, isAdmin bool) (model.Order, error) {
	order, err := o.store.OrderByID(ctx, orderID)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Order{}, ErrNotFound
	}
	if err != nil {
		return model.Order{}, err
	}
	if !isAdmin && order.UserID != requesterID {
		return model.Order{}, ErrNotFound
	}
	return order, nil
}

// Cancel cancela una orden propia y devuelve el stock.
func (o *Orders) Cancel(ctx context.Context, orderID, userID int64) (model.Order, error) {
	return o.transition(ctx, orderID, model.StatusCancelada, &userID)
}

// SetStatus cambia el estado de una orden desde el panel de admin.
func (o *Orders) SetStatus(ctx context.Context, orderID int64, next model.OrderStatus) (model.Order, error) {
	if !next.Valid() {
		return model.Order{}, fmt.Errorf("%w: %q no es un estado conocido", ErrInvalidTransition, next)
	}
	return o.transition(ctx, orderID, next, nil)
}

func (o *Orders) transition(ctx context.Context, orderID int64, next model.OrderStatus, ownerID *int64) (model.Order, error) {
	var updated model.Order

	err := o.store.RunInTx(ctx, func(ctx context.Context, q repository.Querier) error {
		order, err := q.LockOrderForUpdate(ctx, orderID)
		if errors.Is(err, repository.ErrNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if ownerID != nil && order.UserID != *ownerID {
			return ErrNotFound
		}

		if !order.Status.CanTransitionTo(next) {
			return &TransitionError{From: order.Status, To: next, Allowed: order.Status.NextStates()}
		}

		if next.RestoresStock() {
			lines := append([]model.OrderItem(nil), order.Items...)
			sort.Slice(lines, func(i, j int) bool { return lines[i].ProductID < lines[j].ProductID })
			for _, line := range lines {
				if err := q.AdjustStock(ctx, line.ProductID, line.Quantity); err != nil {
					return err
				}
			}
		}

		if err := q.UpdateOrderStatus(ctx, orderID, next); err != nil {
			return err
		}

		order.Status = next
		updated = order
		return nil
	})
	if err != nil {
		return model.Order{}, err
	}
	return updated, nil
}

func (o *Orders) replay(ctx context.Context, userID int64, key string) (model.Order, bool, error) {
	raw, err := o.store.IdempotentResponse(ctx, userID, key)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Order{}, false, nil
	}
	if err != nil {
		return model.Order{}, false, err
	}

	var order model.Order
	if err := json.Unmarshal(raw, &order); err != nil {
		return model.Order{}, false, fmt.Errorf("leyendo respuesta idempotente: %w", err)
	}
	return order, true, nil
}

func validateIdempotencyKey(key string) error {
	if len(key) > maxIdempotencyKeyLen {
		return fmt.Errorf("%w: máximo %d caracteres", ErrInvalidIdempotencyKey, maxIdempotencyKeyLen)
	}
	for _, r := range key {
		if r < 0x21 || r > 0x7e {
			return fmt.Errorf("%w: solo se admiten caracteres ASCII imprimibles", ErrInvalidIdempotencyKey)
		}
	}
	return nil
}
