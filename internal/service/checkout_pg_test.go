package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"ecommerce-api/internal/model"
	"ecommerce-api/internal/repository"
)

func newTestStore(t *testing.T) *repository.Postgres {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL no está definida: se omite el test de integración")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	store, err := repository.Open(ctx, dsn, 10)
	if err != nil {
		t.Fatalf("conectando a la base de pruebas: %v", err)
	}
	t.Cleanup(store.Close)

	if err := repository.Migrate(ctx, store); err != nil {
		t.Fatalf("migrando: %v", err)
	}

	if _, err := store.Pool().Exec(ctx, `TRUNCATE idempotency_keys, order_items, orders,
		cart_items, carts, products, categories, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("limpiando la base: %v", err)
	}

	return store
}

func seedUser(t *testing.T, store *repository.Postgres, email string) model.User {
	t.Helper()

	user, err := store.CreateUser(context.Background(), email, "hash-de-pruebas", model.RoleUser)
	if err != nil {
		t.Fatalf("creando usuario: %v", err)
	}
	return user
}

func seedProduct(t *testing.T, store *repository.Postgres, sku string, priceCents int64, stock int) model.Product {
	t.Helper()

	product, err := store.CreateProduct(context.Background(), repository.NewProduct{
		SKU: sku, Name: "Producto " + sku, PriceCents: priceCents, Stock: stock, Active: true,
	})
	if err != nil {
		t.Fatalf("creando producto: %v", err)
	}
	return product
}

func fillCart(t *testing.T, store *repository.Postgres, userID, productID int64, quantity int) {
	t.Helper()

	ctx := context.Background()
	cartID, err := store.EnsureCart(ctx, userID)
	if err != nil {
		t.Fatalf("creando carrito: %v", err)
	}
	if _, err := store.AddToCart(ctx, cartID, productID, quantity); err != nil {
		t.Fatalf("llenando carrito: %v", err)
	}
}

func stockOf(t *testing.T, store *repository.Postgres, productID int64) int {
	t.Helper()

	product, err := store.ProductByID(context.Background(), productID)
	if err != nil {
		t.Fatalf("leyendo producto: %v", err)
	}
	return product.Stock
}

func countRows(t *testing.T, store *repository.Postgres, table string) int {
	t.Helper()

	var n int
	if err := store.Pool().QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatalf("contando %s: %v", table, err)
	}
	return n
}

// TestCheckoutsConcurrentesPorElUltimoArticulo es el test que exige el

func TestCheckoutsConcurrentesPorElUltimoArticulo(t *testing.T) {
	store := newTestStore(t)
	orders := NewOrders(store, DefaultPricing())

	product := seedProduct(t, store, "ULTIMO-1", 199_00, 1)
	ana := seedUser(t, store, "ana@example.com")
	beto := seedUser(t, store, "beto@example.com")
	fillCart(t, store, ana.ID, product.ID, 1)
	fillCart(t, store, beto.ID, product.ID, 1)

	inicio := make(chan struct{})
	var wg sync.WaitGroup
	resultados := make([]error, 2)
	compradores := []int64{ana.ID, beto.ID}

	for i, userID := range compradores {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-inicio
			_, _, err := orders.Checkout(context.Background(), userID, "")
			resultados[i] = err
		}()
	}

	close(inicio)
	wg.Wait()

	var ganadores, perdedores int
	for i, err := range resultados {
		switch {
		case err == nil:
			ganadores++
		case errors.Is(err, ErrInsufficientStock):
			perdedores++
		default:
			t.Fatalf("comprador %d falló por un motivo inesperado: %v", i, err)
		}
	}

	if ganadores != 1 || perdedores != 1 {
		t.Fatalf("ganadores = %d, perdedores = %d; se esperaba exactamente uno de cada", ganadores, perdedores)
	}
	if got := stockOf(t, store, product.ID); got != 0 {
		t.Errorf("stock final = %d, se esperaba 0", got)
	}
	if got := countRows(t, store, "orders"); got != 1 {
		t.Errorf("órdenes creadas = %d, se esperaba 1", got)
	}
	if got := countRows(t, store, "order_items"); got != 1 {
		t.Errorf("líneas de orden = %d, se esperaba 1", got)
	}
}

// TestCheckoutsConcurrentesConLaMismaClave comprueba el otro lado de la

func TestCheckoutsConcurrentesConLaMismaClave(t *testing.T) {
	store := newTestStore(t)
	orders := NewOrders(store, DefaultPricing())

	product := seedProduct(t, store, "DOBLE-CLIC", 50_00, 5)
	ana := seedUser(t, store, "ana@example.com")
	fillCart(t, store, ana.ID, product.ID, 2)

	inicio := make(chan struct{})
	var wg sync.WaitGroup
	ids := make([]int64, 2)
	errs := make([]error, 2)

	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-inicio
			order, _, err := orders.Checkout(context.Background(), ana.ID, "doble-clic-1")
			ids[i], errs[i] = order.ID, err
		}()
	}

	close(inicio)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("petición %d falló: %v", i, err)
		}
	}
	if ids[0] != ids[1] {
		t.Errorf("órdenes distintas (%d y %d): la clave de idempotencia no las unificó", ids[0], ids[1])
	}
	if got := countRows(t, store, "orders"); got != 1 {
		t.Errorf("órdenes creadas = %d, se esperaba 1", got)
	}
	if got := stockOf(t, store, product.ID); got != 3 {
		t.Errorf("stock = %d, se esperaba 3: solo debe descontarse una vez", got)
	}
}

func TestCheckoutIdempotenteContraPostgres(t *testing.T) {
	store := newTestStore(t)
	orders := NewOrders(store, DefaultPricing())
	ctx := context.Background()

	product := seedProduct(t, store, "IDEM-1", 120_00, 4)
	ana := seedUser(t, store, "ana@example.com")
	fillCart(t, store, ana.ID, product.ID, 2)

	first, replayed, err := orders.Checkout(ctx, ana.ID, "clave-estable")
	if err != nil {
		t.Fatalf("primer checkout: %v", err)
	}
	if replayed {
		t.Error("el primer checkout no es una repetición")
	}

	second, replayed, err := orders.Checkout(ctx, ana.ID, "clave-estable")
	if err != nil {
		t.Fatalf("segundo checkout: %v", err)
	}

	if !replayed || second.ID != first.ID {
		t.Errorf("segunda respuesta = (id %d, replayed %v), se esperaba la orden %d repetida",
			second.ID, replayed, first.ID)
	}
	if got := stockOf(t, store, product.ID); got != 2 {
		t.Errorf("stock = %d, se esperaba 2", got)
	}
	if got := countRows(t, store, "orders"); got != 1 {
		t.Errorf("órdenes = %d, se esperaba 1", got)
	}
}

func TestCancelarDevuelveElStockEnPostgres(t *testing.T) {
	store := newTestStore(t)
	orders := NewOrders(store, DefaultPricing())
	ctx := context.Background()

	product := seedProduct(t, store, "CANCEL-1", 80_00, 10)
	ana := seedUser(t, store, "ana@example.com")
	fillCart(t, store, ana.ID, product.ID, 3)

	order, _, err := orders.Checkout(ctx, ana.ID, "")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if got := stockOf(t, store, product.ID); got != 7 {
		t.Fatalf("stock tras la compra = %d, se esperaba 7", got)
	}

	if _, err := orders.Cancel(ctx, order.ID, ana.ID); err != nil {
		t.Fatalf("cancelar: %v", err)
	}

	if got := stockOf(t, store, product.ID); got != 10 {
		t.Errorf("stock tras cancelar = %d, se esperaba 10", got)
	}

	if _, err := orders.Cancel(ctx, order.ID, ana.ID); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("segunda cancelación: error = %v, se esperaba ErrInvalidTransition", err)
	}
	if got := stockOf(t, store, product.ID); got != 10 {
		t.Errorf("stock = %d: una cancelación rechazada no debe reponer nada", got)
	}
}

func TestCicloDeVidaDeLaOrdenEnPostgres(t *testing.T) {
	store := newTestStore(t)
	orders := NewOrders(store, DefaultPricing())
	ctx := context.Background()

	product := seedProduct(t, store, "CICLO-1", 30_00, 5)
	ana := seedUser(t, store, "ana@example.com")
	fillCart(t, store, ana.ID, product.ID, 1)

	order, _, err := orders.Checkout(ctx, ana.ID, "")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	for _, next := range []model.OrderStatus{model.StatusPagada, model.StatusEnviada, model.StatusEntregada} {
		if _, err := orders.SetStatus(ctx, order.ID, next); err != nil {
			t.Fatalf("pasando a %q: %v", next, err)
		}
	}

	_, err = orders.SetStatus(ctx, order.ID, model.StatusPendiente)
	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("error = %v, se esperaba ErrInvalidTransition", err)
	}

	stored, err := orders.Get(ctx, order.ID, ana.ID, false)
	if err != nil {
		t.Fatalf("leyendo orden: %v", err)
	}
	if stored.Status != model.StatusEntregada {
		t.Errorf("estado = %q, se esperaba entregada", stored.Status)
	}
}

func TestCheckoutDejaElCarritoVacioYLosTotalesCuadran(t *testing.T) {
	store := newTestStore(t)
	orders := NewOrders(store, DefaultPricing())
	cart := NewCart(store, DefaultPricing())
	ctx := context.Background()

	teclado := seedProduct(t, store, "TEC-1", 1_999, 5)
	mouse := seedProduct(t, store, "MOU-1", 45_000, 5)
	ana := seedUser(t, store, "ana@example.com")
	fillCart(t, store, ana.ID, teclado.ID, 3)
	fillCart(t, store, ana.ID, mouse.ID, 1)

	order, _, err := orders.Checkout(ctx, ana.ID, "")
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	want := DefaultPricing().Totals(3*1_999 + 45_000)
	if order.Totals != want {
		t.Errorf("totales = %+v, se esperaba %+v", order.Totals, want)
	}

	after, err := cart.Get(ctx, ana.ID)
	if err != nil {
		t.Fatalf("leyendo carrito: %v", err)
	}
	if len(after.Items) != 0 {
		t.Errorf("el carrito debería quedar vacío: %+v", after.Items)
	}

	if _, _, err := orders.Checkout(ctx, ana.ID, ""); !errors.Is(err, ErrEmptyCart) {
		t.Fatalf("error = %v, se esperaba ErrEmptyCart", err)
	}
}

// TestBloqueoOrdenadoEvitaDeadlocks cruza dos checkouts que comparten los

func TestBloqueoOrdenadoEvitaDeadlocks(t *testing.T) {
	store := newTestStore(t)
	orders := NewOrders(store, DefaultPricing())

	uno := seedProduct(t, store, "DEAD-1", 10_00, 50)
	dos := seedProduct(t, store, "DEAD-2", 20_00, 50)
	ana := seedUser(t, store, "ana@example.com")
	beto := seedUser(t, store, "beto@example.com")

	fillCart(t, store, ana.ID, uno.ID, 1)
	fillCart(t, store, ana.ID, dos.ID, 1)
	fillCart(t, store, beto.ID, dos.ID, 1)
	fillCart(t, store, beto.ID, uno.ID, 1)

	inicio := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, 2)

	for i, userID := range []int64{ana.ID, beto.ID} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-inicio
			_, _, err := orders.Checkout(context.Background(), userID, fmt.Sprintf("deadlock-%d", i))
			errs[i] = err
		}()
	}

	close(inicio)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("checkout %d falló: %v", i, err)
		}
	}
	if got := countRows(t, store, "orders"); got != 2 {
		t.Errorf("órdenes = %d, se esperaban 2", got)
	}
}
