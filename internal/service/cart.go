package service

import (
	"context"
	"errors"
	"fmt"

	"ecommerce-api/internal/model"
	"ecommerce-api/internal/repository"
)

// Cart implementa las operaciones del carrito de un usuario.
type Cart struct {
	store   repository.Store
	pricing Pricing
}

// NewCart construye el servicio de carrito.
func NewCart(store repository.Store, pricing Pricing) *Cart {
	return &Cart{store: store, pricing: pricing}
}

// Get devuelve el carrito del usuario con los totales ya calculados. El

func (c *Cart) Get(ctx context.Context, userID int64) (model.Cart, error) {
	cartID, err := c.store.EnsureCart(ctx, userID)
	if err != nil {
		return model.Cart{}, err
	}

	items, err := c.store.CartItems(ctx, cartID)
	if err != nil {
		return model.Cart{}, err
	}

	return c.assemble(cartID, userID, items), nil
}

// Add agrega unidades de un producto al carrito.

func (c *Cart) Add(ctx context.Context, userID, productID int64, quantity int) (model.Cart, error) {
	if quantity < 1 || quantity > model.MaxQuantityPerItem {
		return model.Cart{}, fmt.Errorf("%w: debe estar entre 1 y %d", ErrInvalidQuantity, model.MaxQuantityPerItem)
	}

	var cart model.Cart
	err := c.store.RunInTx(ctx, func(ctx context.Context, q repository.Querier) error {
		product, err := q.ProductByID(ctx, productID)
		if errors.Is(err, repository.ErrNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !product.Active {
			return fmt.Errorf("%w: %s", ErrProductUnavailable, product.Name)
		}

		cartID, err := q.EnsureCart(ctx, userID)
		if err != nil {
			return err
		}

		total, err := q.AddToCart(ctx, cartID, productID, quantity)
		if err != nil {
			return err
		}
		if total > model.MaxQuantityPerItem {
			return fmt.Errorf("%w: máximo %d unidades por producto", ErrInvalidQuantity, model.MaxQuantityPerItem)
		}
		if total > product.Stock {
			return &StockError{
				ProductID: product.ID, ProductName: product.Name,
				Requested: total, Available: product.Stock,
			}
		}

		items, err := q.CartItems(ctx, cartID)
		if err != nil {
			return err
		}
		cart = c.assemble(cartID, userID, items)
		return nil
	})
	if err != nil {
		return model.Cart{}, err
	}
	return cart, nil
}

// SetQuantity fija la cantidad de una línea. Cantidad cero equivale a quitar

func (c *Cart) SetQuantity(ctx context.Context, userID, itemID int64, quantity int) (model.Cart, error) {
	if quantity < 0 || quantity > model.MaxQuantityPerItem {
		return model.Cart{}, fmt.Errorf("%w: debe estar entre 0 y %d", ErrInvalidQuantity, model.MaxQuantityPerItem)
	}
	if quantity == 0 {
		return c.Remove(ctx, userID, itemID)
	}

	var cart model.Cart
	err := c.store.RunInTx(ctx, func(ctx context.Context, q repository.Querier) error {
		cartID, err := q.EnsureCart(ctx, userID)
		if err != nil {
			return err
		}

		item, err := q.SetCartItemQuantity(ctx, cartID, itemID, quantity)
		if errors.Is(err, repository.ErrNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if quantity > item.Stock {
			return &StockError{
				ProductID: item.ProductID, ProductName: item.ProductName,
				Requested: quantity, Available: item.Stock,
			}
		}

		items, err := q.CartItems(ctx, cartID)
		if err != nil {
			return err
		}
		cart = c.assemble(cartID, userID, items)
		return nil
	})
	if err != nil {
		return model.Cart{}, err
	}
	return cart, nil
}

// Remove quita una línea del carrito.
func (c *Cart) Remove(ctx context.Context, userID, itemID int64) (model.Cart, error) {
	cartID, err := c.store.EnsureCart(ctx, userID)
	if err != nil {
		return model.Cart{}, err
	}

	if err := c.store.DeleteCartItem(ctx, cartID, itemID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Cart{}, ErrNotFound
		}
		return model.Cart{}, err
	}

	items, err := c.store.CartItems(ctx, cartID)
	if err != nil {
		return model.Cart{}, err
	}
	return c.assemble(cartID, userID, items), nil
}

func (c *Cart) assemble(cartID, userID int64, items []model.CartItem) model.Cart {
	var subtotal int64
	for _, it := range items {
		subtotal += it.LineCents
	}

	return model.Cart{
		ID:     cartID,
		UserID: userID,
		Items:  items,
		Totals: c.pricing.Totals(subtotal),
	}
}
