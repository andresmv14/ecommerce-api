package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"ecommerce-api/internal/model"
	"ecommerce-api/internal/repository"
)

const testUserID int64 = 42

// setupCheckout deja un carrito con quantity unidades de un producto listo
// para pagar.
func setupCheckout(t *testing.T, priceCents int64, stock, quantity int) (*fakeStore, *Orders, model.Product) {
	t.Helper()

	store := newFakeStore()
	product := store.addProduct("teclado", priceCents, stock)

	cart := NewCart(store, DefaultPricing())
	if _, err := cart.Add(context.Background(), testUserID, product.ID, quantity); err != nil {
		t.Fatalf("preparando carrito: %v", err)
	}

	return store, NewOrders(store, DefaultPricing()), product
}

func TestCheckoutCreaLaOrdenYDescuentaStock(t *testing.T) {
	store, orders, product := setupCheckout(t, 50_000, 5, 2)

	order, replayed, err := orders.Checkout(context.Background(), testUserID, "clave-1")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if replayed {
		t.Error("el primer checkout no puede ser una repetición")
	}

	if order.Status != model.StatusPendiente {
		t.Errorf("estado inicial = %q, se esperaba pendiente", order.Status)
	}
	if len(order.Items) != 1 || order.Items[0].Quantity != 2 {
		t.Fatalf("líneas de la orden = %+v", order.Items)
	}

	if order.Items[0].UnitCents != 50_000 {
		t.Errorf("precio unitario = %d, se esperaba 50000", order.Items[0].UnitCents)
	}

	want := DefaultPricing().Totals(100_000)
	if order.Totals != want {
		t.Errorf("totales = %+v, se esperaba %+v", order.Totals, want)
	}

	if store.products[product.ID].Stock != 3 {
		t.Errorf("stock tras la compra = %d, se esperaba 3", store.products[product.ID].Stock)
	}

	cartID := store.cartIDs[testUserID]
	if len(store.cartItems[cartID]) != 0 {
		t.Error("el carrito debería quedar vacío tras el checkout")
	}
}

func TestCheckoutCarritoVacio(t *testing.T) {
	store := newFakeStore()
	orders := NewOrders(store, DefaultPricing())

	_, _, err := orders.Checkout(context.Background(), testUserID, "")

	if !errors.Is(err, ErrEmptyCart) {
		t.Fatalf("error = %v, se esperaba ErrEmptyCart", err)
	}
}

func TestCheckoutSinStockNoDejaRastro(t *testing.T) {
	store, orders, product := setupCheckout(t, 10_000, 3, 3)

	store.products[product.ID] = func() model.Product {
		p := store.products[product.ID]
		p.Stock = 1
		return p
	}()

	_, _, err := orders.Checkout(context.Background(), testUserID, "clave-2")

	var stockErr *StockError
	if !errors.As(err, &stockErr) {
		t.Fatalf("error = %v, se esperaba *StockError", err)
	}
	if !errors.Is(err, ErrInsufficientStock) {
		t.Error("StockError debe envolver ErrInsufficientStock")
	}
	if stockErr.Requested != 3 || stockErr.Available != 1 {
		t.Errorf("detalle = %+v", stockErr)
	}

	if len(store.orders) != 0 {
		t.Errorf("se crearon %d órdenes tras un checkout fallido", len(store.orders))
	}
	if store.products[product.ID].Stock != 1 {
		t.Errorf("stock = %d, se esperaba 1", store.products[product.ID].Stock)
	}
	if len(store.cartItems[store.cartIDs[testUserID]]) != 1 {
		t.Error("el carrito no debería vaciarse si el checkout falla")
	}
}

func TestCheckoutRepetidoConLaMismaClaveDevuelveLaMismaOrden(t *testing.T) {
	store, orders, product := setupCheckout(t, 25_000, 10, 1)

	first, _, err := orders.Checkout(context.Background(), testUserID, "idem-abc")
	if err != nil {
		t.Fatalf("primer checkout: %v", err)
	}

	second, replayed, err := orders.Checkout(context.Background(), testUserID, "idem-abc")
	if err != nil {
		t.Fatalf("segundo checkout: %v", err)
	}

	if !replayed {
		t.Error("el segundo checkout debía marcarse como repetición")
	}
	if second.ID != first.ID {
		t.Errorf("orden repetida = %d, se esperaba %d", second.ID, first.ID)
	}
	if len(store.orders) != 1 {
		t.Errorf("se crearon %d órdenes, se esperaba 1", len(store.orders))
	}
	if store.products[product.ID].Stock != 9 {
		t.Errorf("stock = %d: la repetición no debe descontar de nuevo", store.products[product.ID].Stock)
	}
}

func TestCheckoutSinClaveNoEsIdempotente(t *testing.T) {
	store, orders, product := setupCheckout(t, 10_000, 10, 1)

	if _, _, err := orders.Checkout(context.Background(), testUserID, ""); err != nil {
		t.Fatalf("checkout: %v", err)
	}
	cart := NewCart(store, DefaultPricing())
	if _, err := cart.Add(context.Background(), testUserID, product.ID, 1); err != nil {
		t.Fatalf("rellenando carrito: %v", err)
	}
	if _, _, err := orders.Checkout(context.Background(), testUserID, ""); err != nil {
		t.Fatalf("segundo checkout: %v", err)
	}

	if len(store.orders) != 2 {
		t.Errorf("órdenes = %d, se esperaban 2: sin clave no hay idempotencia", len(store.orders))
	}
}

func TestCheckoutPierdeLaCarreraDeIdempotencia(t *testing.T) {
	store, orders, product := setupCheckout(t, 10_000, 4, 1)

	winner := model.Order{ID: 999, UserID: testUserID, Status: model.StatusPendiente}
	payload, err := json.Marshal(winner)
	if err != nil {
		t.Fatalf("serializando orden ganadora: %v", err)
	}
	store.idemRace = payload
	store.saveIdemErr = repository.ErrDuplicateIdempotencyKey

	got, replayed, err := orders.Checkout(context.Background(), testUserID, "misma-clave")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	if !replayed || got.ID != winner.ID {
		t.Errorf("orden = %d (replayed=%v), se esperaba la del ganador (%d)", got.ID, replayed, winner.ID)
	}
	if store.products[product.ID].Stock != 4 {
		t.Errorf("stock = %d: el perdedor debe deshacer su descuento", store.products[product.ID].Stock)
	}
	if len(store.orders) != 0 {
		t.Errorf("órdenes = %d: el perdedor no debe dejar la suya", len(store.orders))
	}
}

func TestCheckoutClaveDeIdempotenciaInvalida(t *testing.T) {
	_, orders, _ := setupCheckout(t, 10_000, 4, 1)

	tests := []struct {
		name string
		key  string
	}{
		{name: "demasiado larga", key: strings.Repeat("a", maxIdempotencyKeyLen+1)},
		{name: "con espacios internos", key: "clave con espacios"},
		{name: "con caracteres de control", key: "clave\x01"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := orders.Checkout(context.Background(), testUserID, tt.key)
			if !errors.Is(err, ErrInvalidIdempotencyKey) {
				t.Fatalf("error = %v, se esperaba ErrInvalidIdempotencyKey", err)
			}
		})
	}
}

func TestTransicionesDeEstado(t *testing.T) {
	tests := []struct {
		name    string
		from    model.OrderStatus
		to      model.OrderStatus
		wantErr bool
	}{
		{name: "pendiente a pagada", from: model.StatusPendiente, to: model.StatusPagada},
		{name: "pagada a enviada", from: model.StatusPagada, to: model.StatusEnviada},
		{name: "enviada a entregada", from: model.StatusEnviada, to: model.StatusEntregada},
		{name: "pendiente a cancelada", from: model.StatusPendiente, to: model.StatusCancelada},
		{name: "pagada a cancelada", from: model.StatusPagada, to: model.StatusCancelada},
		{name: "entregada a pendiente", from: model.StatusEntregada, to: model.StatusPendiente, wantErr: true},
		{name: "entregada a cancelada", from: model.StatusEntregada, to: model.StatusCancelada, wantErr: true},
		{name: "cancelada a pagada", from: model.StatusCancelada, to: model.StatusPagada, wantErr: true},
		{name: "pendiente a enviada", from: model.StatusPendiente, to: model.StatusEnviada, wantErr: true},
		{name: "pagada a pagada", from: model.StatusPagada, to: model.StatusPagada, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, orders, _ := setupCheckout(t, 10_000, 10, 1)
			order, _, err := orders.Checkout(context.Background(), testUserID, "")
			if err != nil {
				t.Fatalf("checkout: %v", err)
			}

			stored := store.orders[order.ID]
			stored.Status = tt.from
			store.orders[order.ID] = stored

			updated, err := orders.SetStatus(context.Background(), order.ID, tt.to)

			if tt.wantErr {
				var transitionErr *TransitionError
				if !errors.As(err, &transitionErr) {
					t.Fatalf("error = %v, se esperaba *TransitionError", err)
				}
				if !errors.Is(err, ErrInvalidTransition) {
					t.Error("TransitionError debe envolver ErrInvalidTransition")
				}
				if store.orders[order.ID].Status != tt.from {
					t.Error("una transición inválida no debe cambiar el estado")
				}
				return
			}

			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if updated.Status != tt.to {
				t.Errorf("estado = %q, se esperaba %q", updated.Status, tt.to)
			}
		})
	}
}

func TestCancelarDevuelveElStock(t *testing.T) {
	store, orders, product := setupCheckout(t, 10_000, 5, 2)

	order, _, err := orders.Checkout(context.Background(), testUserID, "")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if store.products[product.ID].Stock != 3 {
		t.Fatalf("stock tras la compra = %d", store.products[product.ID].Stock)
	}

	cancelled, err := orders.Cancel(context.Background(), order.ID, testUserID)
	if err != nil {
		t.Fatalf("cancelar: %v", err)
	}

	if cancelled.Status != model.StatusCancelada {
		t.Errorf("estado = %q, se esperaba cancelada", cancelled.Status)
	}
	if store.products[product.ID].Stock != 5 {
		t.Errorf("stock tras cancelar = %d, se esperaba 5", store.products[product.ID].Stock)
	}
}

func TestCancelarOrdenAjenaNoRevelaQueExiste(t *testing.T) {
	store, orders, product := setupCheckout(t, 10_000, 5, 1)

	order, _, err := orders.Checkout(context.Background(), testUserID, "")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	_, err = orders.Cancel(context.Background(), order.ID, testUserID+1)

	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, se esperaba ErrNotFound", err)
	}
	if store.products[product.ID].Stock != 4 {
		t.Error("un intento ajeno no puede devolver stock")
	}
}

func TestGetYListDeOrdenes(t *testing.T) {
	store, orders, _ := setupCheckout(t, 10_000, 5, 1)
	order, _, err := orders.Checkout(context.Background(), testUserID, "")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	if _, err := orders.Get(context.Background(), order.ID, testUserID, false); err != nil {
		t.Fatalf("el dueño debe poder ver su orden: %v", err)
	}
	if _, err := orders.Get(context.Background(), order.ID, testUserID+1, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("otro usuario debe recibir ErrNotFound, recibió %v", err)
	}
	if _, err := orders.Get(context.Background(), order.ID, testUserID+1, true); err != nil {
		t.Errorf("un admin debe poder ver cualquier orden: %v", err)
	}

	page, err := orders.List(context.Background(), testUserID, 1, 0)
	if err != nil {
		t.Fatalf("listar: %v", err)
	}
	if page.Total != 1 || len(page.Orders) != 1 {
		t.Errorf("historial = %+v", page)
	}
	if page.PageSize != defaultPageSize {
		t.Errorf("page_size = %d, se esperaba el valor por defecto %d", page.PageSize, defaultPageSize)
	}

	if len(store.orders) != 1 {
		t.Errorf("órdenes en el almacén = %d", len(store.orders))
	}
}

func TestSetStatusConEstadoDesconocido(t *testing.T) {
	_, orders, _ := setupCheckout(t, 10_000, 5, 1)

	_, err := orders.SetStatus(context.Background(), 1, model.OrderStatus("reembolsada"))

	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("error = %v, se esperaba ErrInvalidTransition", err)
	}
}
