package handler

import (
	"net/http"

	"ecommerce-api/internal/model"
	"ecommerce-api/internal/repository"
	"ecommerce-api/internal/service"
)

// handleListProducts sirve el catálogo público con filtros y paginación.
func (s *Server) handleListProducts(w http.ResponseWriter, r *http.Request) {
	s.listProducts(w, r, false)
}

// handleListProductsAdmin es el mismo listado incluyendo los productos
// retirados, que el panel necesita ver para reactivarlos.
func (s *Server) handleListProductsAdmin(w http.ResponseWriter, r *http.Request) {
	s.listProducts(w, r, true)
}

func (s *Server) listProducts(w http.ResponseWriter, r *http.Request, includeInactive bool) {
	page, err := s.deps.Catalog.ListProducts(r.Context(), service.ProductQuery{
		Category:        r.URL.Query().Get("category"),
		Search:          r.URL.Query().Get("q"),
		Page:            queryInt(r, "page", 1),
		PageSize:        queryInt(r, "page_size", 0),
		IncludeInactive: includeInactive,
	})
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, page)
}

// handleGetProduct devuelve la ficha de un producto.
func (s *Server) handleGetProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	role, _ := RoleFrom(r.Context())
	product, err := s.deps.Catalog.Product(r.Context(), id, role == model.RoleAdmin)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, product)
}

// handleListCategories devuelve las categorías del catálogo.
func (s *Server) handleListCategories(w http.ResponseWriter, r *http.Request) {
	categories, err := s.deps.Catalog.Categories(r.Context())
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"categories": categories})
}

type createCategoryRequest struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// handleCreateCategory da de alta una categoría (admin).
func (s *Server) handleCreateCategory(w http.ResponseWriter, r *http.Request) {
	var req createCategoryRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	category, err := s.deps.Catalog.CreateCategory(r.Context(), req.Slug, req.Name)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, category)
}

type createProductRequest struct {
	SKU         string   `json:"sku"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	PriceCents  int64    `json:"price_cents"`
	Stock       int      `json:"stock"`
	CategoryID  *int64   `json:"category_id"`
	ImageURLs   []string `json:"image_urls"`
	// Active es puntero para distinguir "no lo mandaron" (se activa por
	// defecto) de "lo mandaron en false" (nace retirado).
	Active *bool `json:"active"`
}

// handleCreateProduct da de alta un producto (admin).
func (s *Server) handleCreateProduct(w http.ResponseWriter, r *http.Request) {
	var req createProductRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	active := true
	if req.Active != nil {
		active = *req.Active
	}

	product, err := s.deps.Catalog.CreateProduct(r.Context(), repository.NewProduct{
		SKU:         req.SKU,
		Name:        req.Name,
		Description: req.Description,
		PriceCents:  req.PriceCents,
		Stock:       req.Stock,
		CategoryID:  req.CategoryID,
		ImageURLs:   req.ImageURLs,
		Active:      active,
	})
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	w.Header().Set("Location", "/products/"+itoa(product.ID))
	writeJSON(w, http.StatusCreated, product)
}

// updateProductRequest usa punteros en todos los campos: nil significa "no
// tocar", que es la semántica de PATCH.
type updateProductRequest struct {
	Name        *string   `json:"name"`
	Description *string   `json:"description"`
	PriceCents  *int64    `json:"price_cents"`
	Stock       *int      `json:"stock"`
	CategoryID  *int64    `json:"category_id"`
	ImageURLs   *[]string `json:"image_urls"`
	Active      *bool     `json:"active"`
}

// handleUpdateProduct edita un producto (admin).
func (s *Server) handleUpdateProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req updateProductRequest
	if !decodeJSON(w, r, &req) {
		return
	}

	product, err := s.deps.Catalog.UpdateProduct(r.Context(), id, repository.ProductPatch{
		Name:        req.Name,
		Description: req.Description,
		PriceCents:  req.PriceCents,
		Stock:       req.Stock,
		CategoryID:  req.CategoryID,
		ImageURLs:   req.ImageURLs,
		Active:      req.Active,
	})
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, product)
}
