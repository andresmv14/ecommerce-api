package service

import (
	"context"
	"errors"
	"testing"

	"ecommerce-api/internal/model"
)

func TestCartAddSumaCantidadesYCalculaTotales(t *testing.T) {
	store := newFakeStore()
	teclado := store.addProduct("teclado", 30_000, 10)
	mouse := store.addProduct("mouse", 15_000, 10)
	cart := NewCart(store, DefaultPricing())
	ctx := context.Background()

	if _, err := cart.Add(ctx, testUserID, teclado.ID, 1); err != nil {
		t.Fatalf("agregando teclado: %v", err)
	}

	if _, err := cart.Add(ctx, testUserID, teclado.ID, 2); err != nil {
		t.Fatalf("agregando teclado otra vez: %v", err)
	}
	got, err := cart.Add(ctx, testUserID, mouse.ID, 1)
	if err != nil {
		t.Fatalf("agregando mouse: %v", err)
	}

	if len(got.Items) != 2 {
		t.Fatalf("líneas = %d, se esperaban 2", len(got.Items))
	}
	if got.Items[0].Quantity != 3 {
		t.Errorf("cantidad del teclado = %d, se esperaba 3", got.Items[0].Quantity)
	}

	want := DefaultPricing().Totals(3*30_000 + 15_000)
	if got.Totals != want {
		t.Errorf("totales = %+v, se esperaba %+v", got.Totals, want)
	}
}

func TestCartAddValidaCantidad(t *testing.T) {
	store := newFakeStore()
	product := store.addProduct("teclado", 30_000, 10)
	cart := NewCart(store, DefaultPricing())

	tests := []struct {
		name     string
		quantity int
	}{
		{name: "negativa", quantity: -1},
		{name: "cero", quantity: 0},
		{name: "por encima del máximo", quantity: model.MaxQuantityPerItem + 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := cart.Add(context.Background(), testUserID, product.ID, tt.quantity)
			if !errors.Is(err, ErrInvalidQuantity) {
				t.Fatalf("error = %v, se esperaba ErrInvalidQuantity", err)
			}
		})
	}
}

func TestCartAddRespetaElStock(t *testing.T) {
	store := newFakeStore()
	product := store.addProduct("teclado", 30_000, 2)
	cart := NewCart(store, DefaultPricing())
	ctx := context.Background()

	if _, err := cart.Add(ctx, testUserID, product.ID, 2); err != nil {
		t.Fatalf("agregando: %v", err)
	}

	_, err := cart.Add(ctx, testUserID, product.ID, 1)

	var stockErr *StockError
	if !errors.As(err, &stockErr) {
		t.Fatalf("error = %v, se esperaba *StockError", err)
	}
	if stockErr.Requested != 3 || stockErr.Available != 2 {
		t.Errorf("detalle = %+v", stockErr)
	}

	current, err := cart.Get(ctx, testUserID)
	if err != nil {
		t.Fatalf("leyendo carrito: %v", err)
	}
	if len(current.Items) != 1 || current.Items[0].Quantity != 2 {
		t.Errorf("carrito tras el fallo = %+v", current.Items)
	}
}

func TestCartAddProductoInexistenteOInactivo(t *testing.T) {
	store := newFakeStore()
	retirado := store.addProduct("descatalogado", 1_000, 5)
	p := store.products[retirado.ID]
	p.Active = false
	store.products[retirado.ID] = p

	cart := NewCart(store, DefaultPricing())
	ctx := context.Background()

	if _, err := cart.Add(ctx, testUserID, 9999, 1); !errors.Is(err, ErrNotFound) {
		t.Errorf("producto inexistente: error = %v, se esperaba ErrNotFound", err)
	}
	if _, err := cart.Add(ctx, testUserID, retirado.ID, 1); !errors.Is(err, ErrProductUnavailable) {
		t.Errorf("producto retirado: error = %v, se esperaba ErrProductUnavailable", err)
	}
}

func TestCartSetQuantity(t *testing.T) {
	store := newFakeStore()
	product := store.addProduct("teclado", 30_000, 10)
	cart := NewCart(store, DefaultPricing())
	ctx := context.Background()

	added, err := cart.Add(ctx, testUserID, product.ID, 1)
	if err != nil {
		t.Fatalf("agregando: %v", err)
	}
	itemID := added.Items[0].ID

	updated, err := cart.SetQuantity(ctx, testUserID, itemID, 4)
	if err != nil {
		t.Fatalf("cambiando cantidad: %v", err)
	}
	if updated.Items[0].Quantity != 4 {
		t.Errorf("cantidad = %d, se esperaba 4", updated.Items[0].Quantity)
	}

	empty, err := cart.SetQuantity(ctx, testUserID, itemID, 0)
	if err != nil {
		t.Fatalf("cantidad cero: %v", err)
	}
	if len(empty.Items) != 0 {
		t.Errorf("el carrito debería quedar vacío: %+v", empty.Items)
	}
}

func TestCartSetQuantityDeOtroUsuario(t *testing.T) {
	store := newFakeStore()
	product := store.addProduct("teclado", 30_000, 10)
	cart := NewCart(store, DefaultPricing())
	ctx := context.Background()

	added, err := cart.Add(ctx, testUserID, product.ID, 1)
	if err != nil {
		t.Fatalf("agregando: %v", err)
	}

	_, err = cart.SetQuantity(ctx, testUserID+1, added.Items[0].ID, 5)

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, se esperaba ErrNotFound", err)
	}
}

func TestCartRemove(t *testing.T) {
	store := newFakeStore()
	product := store.addProduct("teclado", 30_000, 10)
	cart := NewCart(store, DefaultPricing())
	ctx := context.Background()

	added, err := cart.Add(ctx, testUserID, product.ID, 1)
	if err != nil {
		t.Fatalf("agregando: %v", err)
	}

	after, err := cart.Remove(ctx, testUserID, added.Items[0].ID)
	if err != nil {
		t.Fatalf("quitando: %v", err)
	}
	if len(after.Items) != 0 {
		t.Errorf("carrito = %+v", after.Items)
	}

	if _, err := cart.Remove(ctx, testUserID, added.Items[0].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("quitar dos veces: error = %v, se esperaba ErrNotFound", err)
	}
}
