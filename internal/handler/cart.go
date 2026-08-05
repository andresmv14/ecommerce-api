package handler

import "net/http"

// handleGetCart devuelve el carrito del usuario con sus totales.
func (s *Server) handleGetCart(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUser(w, r)
	if !ok {
		return
	}

	cart, err := s.deps.Cart.Get(r.Context(), userID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, cart)
}

type addCartItemRequest struct {
	ProductID int64 `json:"product_id"`
	Quantity  int   `json:"quantity"`
}

// handleAddCartItem agrega unidades de un producto al carrito.
func (s *Server) handleAddCartItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUser(w, r)
	if !ok {
		return
	}

	var req addCartItemRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.ProductID < 1 {
		writeError(w, http.StatusBadRequest, "invalid_product", "product_id es obligatorio")
		return
	}

	if req.Quantity == 0 {
		req.Quantity = 1
	}

	cart, err := s.deps.Cart.Add(r.Context(), userID, req.ProductID, req.Quantity)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, cart)
}

type updateCartItemRequest struct {
	Quantity *int `json:"quantity"`
}

// handleUpdateCartItem cambia la cantidad de una línea del carrito.
func (s *Server) handleUpdateCartItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUser(w, r)
	if !ok {
		return
	}
	itemID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req updateCartItemRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Quantity == nil {
		writeError(w, http.StatusBadRequest, "invalid_quantity", "quantity es obligatorio")
		return
	}

	cart, err := s.deps.Cart.SetQuantity(r.Context(), userID, itemID, *req.Quantity)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, cart)
}

// handleDeleteCartItem quita una línea del carrito.
func (s *Server) handleDeleteCartItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUser(w, r)
	if !ok {
		return
	}
	itemID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	cart, err := s.deps.Cart.Remove(r.Context(), userID, itemID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, cart)
}

// requireUser lee el id del usuario autenticado. Solo puede faltar si la ruta
// se monta sin el middleware de autenticación, y entonces es un error de
// programación que conviene ver como 401 y no como panic.
func requireUser(w http.ResponseWriter, r *http.Request) (int64, bool) {
	userID, ok := UserIDFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "missing_token", "se requiere autenticación")
		return 0, false
	}
	return userID, true
}
