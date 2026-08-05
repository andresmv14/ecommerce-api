package service

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"ecommerce-api/internal/model"
	"ecommerce-api/internal/repository"
)

// fakeStore es una implementación en memoria de repository.Store para probar
// la lógica de negocio sin PostgreSQL. RunInTx copia el estado y lo restaura
// si fn devuelve error, de forma que los tests ven la misma semántica de
// rollback que en producción.
//
// No es concurrente a propósito: la concurrencia real (bloqueos de fila,
// carreras de stock) solo se puede comprobar contra una base de datos de
// verdad, y para eso está el test de integración.
type fakeStore struct {
	products   map[int64]model.Product
	categories map[int64]model.Category
	users      map[int64]model.User
	cartIDs    map[int64]int64
	cartItems  map[int64][]model.CartItem
	orders     map[int64]model.Order
	idem       map[string][]byte
	seq        int64

	// saveIdemErr fuerza el error que devuelve SaveIdempotentResponse, para
	// reproducir la carrera entre dos checkouts con la misma clave.
	saveIdemErr error
	// idemRace simula que otra transacción guardó la clave mientras esta
	// corría: la primera consulta no la encuentra y la segunda —ya después
	// del rollback— sí, que es lo que ocurre contra PostgreSQL.
	idemRace    []byte
	idemLookups int
}

var _ repository.Store = (*fakeStore)(nil)

func newFakeStore() *fakeStore {
	return &fakeStore{
		products:   map[int64]model.Product{},
		categories: map[int64]model.Category{},
		users:      map[int64]model.User{},
		cartIDs:    map[int64]int64{},
		cartItems:  map[int64][]model.CartItem{},
		orders:     map[int64]model.Order{},
		idem:       map[string][]byte{},
	}
}

func (f *fakeStore) nextID() int64 {
	f.seq++
	return f.seq
}

// addProduct es un atajo para preparar el catálogo en los tests.
func (f *fakeStore) addProduct(name string, priceCents int64, stock int) model.Product {
	p := model.Product{
		ID: f.nextID(), SKU: name, Name: name, PriceCents: priceCents,
		Stock: stock, Active: true, ImageURLs: []string{},
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	f.products[p.ID] = p
	return p
}

func (f *fakeStore) RunInTx(ctx context.Context, fn func(context.Context, repository.Querier) error) error {
	snapshot := f.clone()
	if err := fn(ctx, f); err != nil {
		f.restore(snapshot)
		return err
	}
	return nil
}

func (f *fakeStore) clone() *fakeStore {
	items := make(map[int64][]model.CartItem, len(f.cartItems))
	for k, v := range f.cartItems {
		items[k] = slices.Clone(v)
	}
	orders := make(map[int64]model.Order, len(f.orders))
	for k, v := range f.orders {
		v.Items = slices.Clone(v.Items)
		orders[k] = v
	}
	return &fakeStore{
		products:   maps.Clone(f.products),
		categories: maps.Clone(f.categories),
		users:      maps.Clone(f.users),
		cartIDs:    maps.Clone(f.cartIDs),
		cartItems:  items,
		orders:     orders,
		idem:       maps.Clone(f.idem),
		seq:        f.seq,
	}
}

func (f *fakeStore) restore(s *fakeStore) {
	f.products, f.categories, f.users = s.products, s.categories, s.users
	f.cartIDs, f.cartItems, f.orders, f.idem = s.cartIDs, s.cartItems, s.orders, s.idem
	f.seq = s.seq
}

func (f *fakeStore) CreateUser(_ context.Context, email, hash string, role model.Role) (model.User, error) {
	for _, u := range f.users {
		if u.Email == email {
			return model.User{}, repository.ErrEmailTaken
		}
	}
	u := model.User{ID: f.nextID(), Email: email, PasswordHash: hash, Role: role, CreatedAt: time.Now()}
	f.users[u.ID] = u
	return u, nil
}

func (f *fakeStore) UserByEmail(_ context.Context, email string) (model.User, error) {
	for _, u := range f.users {
		if u.Email == email {
			return u, nil
		}
	}
	return model.User{}, repository.ErrNotFound
}

func (f *fakeStore) UserByID(_ context.Context, id int64) (model.User, error) {
	u, ok := f.users[id]
	if !ok {
		return model.User{}, repository.ErrNotFound
	}
	return u, nil
}

func (f *fakeStore) ListCategories(context.Context) ([]model.Category, error) {
	out := make([]model.Category, 0, len(f.categories))
	for _, c := range f.categories {
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b model.Category) int { return cmp.Compare(a.ID, b.ID) })
	return out, nil
}

func (f *fakeStore) CreateCategory(_ context.Context, slug, name string) (model.Category, error) {
	for _, c := range f.categories {
		if c.Slug == slug {
			return model.Category{}, repository.ErrSlugTaken
		}
	}
	c := model.Category{ID: f.nextID(), Slug: slug, Name: name}
	f.categories[c.ID] = c
	return c, nil
}

func (f *fakeStore) ListProducts(_ context.Context, filter model.ProductFilter) ([]model.Product, int, error) {
	matched := make([]model.Product, 0, len(f.products))
	for _, p := range f.products {
		if filter.OnlyActive && !p.Active {
			continue
		}
		if filter.Query != "" && !strings.Contains(strings.ToLower(p.Name), strings.ToLower(filter.Query)) {
			continue
		}
		matched = append(matched, p)
	}
	slices.SortFunc(matched, func(a, b model.Product) int { return cmp.Compare(a.ID, b.ID) })

	total := len(matched)
	start := min(filter.Page.Offset(), total)
	end := min(start+filter.Page.Size, total)
	return matched[start:end], total, nil
}

func (f *fakeStore) ProductByID(_ context.Context, id int64) (model.Product, error) {
	p, ok := f.products[id]
	if !ok {
		return model.Product{}, repository.ErrNotFound
	}
	return p, nil
}

func (f *fakeStore) CreateProduct(_ context.Context, p repository.NewProduct) (model.Product, error) {
	for _, existing := range f.products {
		if existing.SKU == p.SKU {
			return model.Product{}, repository.ErrSKUTaken
		}
	}
	created := model.Product{
		ID: f.nextID(), SKU: p.SKU, Name: p.Name, Description: p.Description,
		PriceCents: p.PriceCents, Stock: p.Stock, CategoryID: p.CategoryID,
		ImageURLs: p.ImageURLs, Active: p.Active,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if created.ImageURLs == nil {
		created.ImageURLs = []string{}
	}
	f.products[created.ID] = created
	return created, nil
}

func (f *fakeStore) UpdateProduct(_ context.Context, id int64, patch repository.ProductPatch) (model.Product, error) {
	p, ok := f.products[id]
	if !ok {
		return model.Product{}, repository.ErrNotFound
	}
	if patch.Name != nil {
		p.Name = *patch.Name
	}
	if patch.Description != nil {
		p.Description = *patch.Description
	}
	if patch.PriceCents != nil {
		p.PriceCents = *patch.PriceCents
	}
	if patch.Stock != nil {
		p.Stock = *patch.Stock
	}
	if patch.CategoryID != nil {
		p.CategoryID = patch.CategoryID
	}
	if patch.ImageURLs != nil {
		p.ImageURLs = *patch.ImageURLs
	}
	if patch.Active != nil {
		p.Active = *patch.Active
	}
	p.UpdatedAt = time.Now()
	f.products[id] = p
	return p, nil
}

func (f *fakeStore) LockProductsForUpdate(_ context.Context, ids []int64) (map[int64]model.Product, error) {
	locked := make(map[int64]model.Product, len(ids))
	for _, id := range ids {
		if p, ok := f.products[id]; ok {
			locked[id] = p
		}
	}
	return locked, nil
}

func (f *fakeStore) AdjustStock(_ context.Context, productID int64, delta int) error {
	p, ok := f.products[productID]
	if !ok {
		return repository.ErrNotFound
	}
	if p.Stock+delta < 0 {
		return repository.ErrOutOfStock
	}
	p.Stock += delta
	f.products[productID] = p
	return nil
}

func (f *fakeStore) EnsureCart(_ context.Context, userID int64) (int64, error) {
	if id, ok := f.cartIDs[userID]; ok {
		return id, nil
	}
	id := f.nextID()
	f.cartIDs[userID] = id
	f.cartItems[id] = nil
	return id, nil
}

func (f *fakeStore) CartItems(_ context.Context, cartID int64) ([]model.CartItem, error) {
	stored := f.cartItems[cartID]
	items := make([]model.CartItem, 0, len(stored))
	for _, it := range stored {
		p := f.products[it.ProductID]
		it.ProductName = p.Name
		it.UnitCents = p.PriceCents
		it.Stock = p.Stock
		it.LineCents = p.PriceCents * int64(it.Quantity)
		items = append(items, it)
	}
	return items, nil
}

func (f *fakeStore) AddToCart(_ context.Context, cartID, productID int64, quantity int) (int, error) {
	items := f.cartItems[cartID]
	for i, it := range items {
		if it.ProductID == productID {
			items[i].Quantity += quantity
			f.cartItems[cartID] = items
			return items[i].Quantity, nil
		}
	}
	items = append(items, model.CartItem{ID: f.nextID(), ProductID: productID, Quantity: quantity, AddedAt: time.Now()})
	f.cartItems[cartID] = items
	return quantity, nil
}

func (f *fakeStore) SetCartItemQuantity(ctx context.Context, cartID, itemID int64, quantity int) (model.CartItem, error) {
	items := f.cartItems[cartID]
	for i, it := range items {
		if it.ID == itemID {
			items[i].Quantity = quantity
			f.cartItems[cartID] = items
			all, err := f.CartItems(ctx, cartID)
			if err != nil {
				return model.CartItem{}, err
			}
			return all[i], nil
		}
	}
	return model.CartItem{}, repository.ErrNotFound
}

func (f *fakeStore) DeleteCartItem(_ context.Context, cartID, itemID int64) error {
	items := f.cartItems[cartID]
	for i, it := range items {
		if it.ID == itemID {
			f.cartItems[cartID] = slices.Delete(slices.Clone(items), i, i+1)
			return nil
		}
	}
	return repository.ErrNotFound
}

func (f *fakeStore) ClearCart(_ context.Context, cartID int64) error {
	f.cartItems[cartID] = nil
	return nil
}

func (f *fakeStore) CreateOrder(_ context.Context, o repository.NewOrder) (model.Order, error) {
	order := model.Order{
		ID: f.nextID(), UserID: o.UserID, Status: o.Status, Totals: o.Totals,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	for _, line := range o.Items {
		order.Items = append(order.Items, model.OrderItem{
			ID: f.nextID(), ProductID: line.ProductID, ProductName: line.ProductName,
			UnitCents: line.UnitCents, Quantity: line.Quantity,
			LineCents: line.UnitCents * int64(line.Quantity),
		})
	}
	f.orders[order.ID] = order
	return order, nil
}

func (f *fakeStore) OrderByID(_ context.Context, id int64) (model.Order, error) {
	o, ok := f.orders[id]
	if !ok {
		return model.Order{}, repository.ErrNotFound
	}
	return o, nil
}

func (f *fakeStore) LockOrderForUpdate(ctx context.Context, id int64) (model.Order, error) {
	return f.OrderByID(ctx, id)
}

func (f *fakeStore) OrdersByUser(_ context.Context, userID int64, page model.Page) ([]model.Order, int, error) {
	matched := []model.Order{}
	for _, o := range f.orders {
		if o.UserID == userID {
			matched = append(matched, o)
		}
	}
	slices.SortFunc(matched, func(a, b model.Order) int { return cmp.Compare(b.ID, a.ID) })

	total := len(matched)
	start := min(page.Offset(), total)
	end := min(start+page.Size, total)
	return matched[start:end], total, nil
}

func (f *fakeStore) UpdateOrderStatus(_ context.Context, id int64, status model.OrderStatus) error {
	o, ok := f.orders[id]
	if !ok {
		return repository.ErrNotFound
	}
	o.Status = status
	o.UpdatedAt = time.Now()
	f.orders[id] = o
	return nil
}

func (f *fakeStore) IdempotentResponse(_ context.Context, userID int64, key string) ([]byte, error) {
	if f.idemRace != nil {
		f.idemLookups++
		if f.idemLookups >= 2 {
			return f.idemRace, nil
		}
		return nil, repository.ErrNotFound
	}
	raw, ok := f.idem[idemKey(userID, key)]
	if !ok {
		return nil, repository.ErrNotFound
	}
	return raw, nil
}

func (f *fakeStore) SaveIdempotentResponse(_ context.Context, userID int64, key string, _ int64, response []byte) error {
	if f.saveIdemErr != nil {
		return f.saveIdemErr
	}
	if _, ok := f.idem[idemKey(userID, key)]; ok {
		return repository.ErrDuplicateIdempotencyKey
	}
	f.idem[idemKey(userID, key)] = response
	return nil
}

func idemKey(userID int64, key string) string {
	return fmt.Sprintf("%d\x00%s", userID, key)
}
