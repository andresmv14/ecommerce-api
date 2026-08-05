package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"ecommerce-api/internal/model"
	"ecommerce-api/internal/repository"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
	maxNameLen      = 200
	maxImages       = 8
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Catalog implementa las consultas del catálogo y su administración.
type Catalog struct {
	repo repository.CatalogRepository
}

// NewCatalog construye el servicio de catálogo.
func NewCatalog(repo repository.CatalogRepository) *Catalog {
	return &Catalog{repo: repo}
}

// ProductQuery son los filtros que llegan por query string, ya sin formato HTTP.
type ProductQuery struct {
	Category string
	Search   string
	Page     int
	PageSize int

	IncludeInactive bool
}

// ProductPage es una página de resultados con lo necesario para paginar.
type ProductPage struct {
	Products []model.Product `json:"products"`
	Page     int             `json:"page"`
	PageSize int             `json:"page_size"`
	Total    int             `json:"total"`
}

// ListProducts devuelve una página del catálogo aplicando los filtros.
func (c *Catalog) ListProducts(ctx context.Context, q ProductQuery) (ProductPage, error) {
	page := normalizePage(q.Page, q.PageSize)

	products, total, err := c.repo.ListProducts(ctx, model.ProductFilter{
		CategorySlug: strings.TrimSpace(q.Category),
		Query:        strings.TrimSpace(q.Search),
		OnlyActive:   !q.IncludeInactive,
		Page:         page,
	})
	if err != nil {
		return ProductPage{}, err
	}

	return ProductPage{Products: products, Page: page.Number, PageSize: page.Size, Total: total}, nil
}

// Product devuelve un producto. Uno inactivo se comporta como inexistente para

func (c *Catalog) Product(ctx context.Context, id int64, includeInactive bool) (model.Product, error) {
	p, err := c.repo.ProductByID(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Product{}, ErrNotFound
	}
	if err != nil {
		return model.Product{}, err
	}
	if !p.Active && !includeInactive {
		return model.Product{}, ErrNotFound
	}
	return p, nil
}

// CreateProduct da de alta un producto validando los datos de entrada.
func (c *Catalog) CreateProduct(ctx context.Context, p repository.NewProduct) (model.Product, error) {
	p.SKU = strings.TrimSpace(p.SKU)
	p.Name = strings.TrimSpace(p.Name)
	p.Description = strings.TrimSpace(p.Description)

	if p.SKU == "" || len(p.SKU) > maxNameLen {
		return model.Product{}, fmt.Errorf("%w: sku obligatorio", ErrInvalidProduct)
	}
	if p.Name == "" || len(p.Name) > maxNameLen {
		return model.Product{}, fmt.Errorf("%w: nombre obligatorio", ErrInvalidProduct)
	}
	if p.PriceCents < 0 {
		return model.Product{}, fmt.Errorf("%w: el precio no puede ser negativo", ErrInvalidProduct)
	}
	if p.Stock < 0 {
		return model.Product{}, fmt.Errorf("%w: el stock no puede ser negativo", ErrInvalidProduct)
	}
	if err := validateImages(p.ImageURLs); err != nil {
		return model.Product{}, err
	}

	created, err := c.repo.CreateProduct(ctx, p)
	return c.mapProductError(created, err)
}

// UpdateProduct aplica una edición parcial validando solo lo que viene.
func (c *Catalog) UpdateProduct(ctx context.Context, id int64, patch repository.ProductPatch) (model.Product, error) {
	if patch.Name != nil {
		trimmed := strings.TrimSpace(*patch.Name)
		if trimmed == "" || len(trimmed) > maxNameLen {
			return model.Product{}, fmt.Errorf("%w: nombre obligatorio", ErrInvalidProduct)
		}
		patch.Name = &trimmed
	}
	if patch.PriceCents != nil && *patch.PriceCents < 0 {
		return model.Product{}, fmt.Errorf("%w: el precio no puede ser negativo", ErrInvalidProduct)
	}
	if patch.Stock != nil && *patch.Stock < 0 {
		return model.Product{}, fmt.Errorf("%w: el stock no puede ser negativo", ErrInvalidProduct)
	}
	if patch.ImageURLs != nil {
		if err := validateImages(*patch.ImageURLs); err != nil {
			return model.Product{}, err
		}
	}

	updated, err := c.repo.UpdateProduct(ctx, id, patch)
	return c.mapProductError(updated, err)
}

// Categories lista las categorías disponibles.
func (c *Catalog) Categories(ctx context.Context) ([]model.Category, error) {
	return c.repo.ListCategories(ctx)
}

// CreateCategory da de alta una categoría. El slug se valida contra un patrón

func (c *Catalog) CreateCategory(ctx context.Context, slug, name string) (model.Category, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	name = strings.TrimSpace(name)

	if !slugPattern.MatchString(slug) {
		return model.Category{}, fmt.Errorf("%w: el slug debe ser minúsculas y guiones", ErrInvalidProduct)
	}
	if name == "" || len(name) > maxNameLen {
		return model.Category{}, fmt.Errorf("%w: nombre de categoría obligatorio", ErrInvalidProduct)
	}

	cat, err := c.repo.CreateCategory(ctx, slug, name)
	if errors.Is(err, repository.ErrSlugTaken) {
		return model.Category{}, ErrSlugTaken
	}
	return cat, err
}

func (c *Catalog) mapProductError(p model.Product, err error) (model.Product, error) {
	switch {
	case err == nil:
		return p, nil
	case errors.Is(err, repository.ErrSKUTaken):
		return model.Product{}, ErrSKUTaken
	case errors.Is(err, repository.ErrInvalidCategory):
		return model.Product{}, fmt.Errorf("%w: la categoría no existe", ErrInvalidProduct)
	case errors.Is(err, repository.ErrNotFound):
		return model.Product{}, ErrNotFound
	default:
		return model.Product{}, err
	}
}

func validateImages(urls []string) error {
	if len(urls) > maxImages {
		return fmt.Errorf("%w: máximo %d imágenes", ErrInvalidProduct, maxImages)
	}
	for _, raw := range urls {
		u, err := url.Parse(raw)

		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%w: %q no es una URL http(s) válida", ErrInvalidProduct, raw)
		}
	}
	return nil
}

func normalizePage(number, size int) model.Page {
	if number < 1 {
		number = 1
	}
	switch {
	case size <= 0:
		size = defaultPageSize
	case size > maxPageSize:
		size = maxPageSize
	}
	return model.Page{Number: number, Size: size}
}
