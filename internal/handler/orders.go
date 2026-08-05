package handler

import (
	"net/http"

	"ecommerce-api/internal/model"
)

// handleCheckout convierte el carrito en una orden.
//
// La cabecera Idempotency-Key es opcional pero muy recomendable: con ella, un
// reintento por timeout o un doble clic devuelven la orden original en vez de
// cobrar dos veces.
func (s *Server) handleCheckout(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUser(w, r)
	if !ok {
		return
	}

	order, replayed, err := s.deps.Orders.Checkout(r.Context(), userID, r.Header.Get("Idempotency-Key"))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	w.Header().Set("Location", "/orders/"+itoa(order.ID))
	if replayed {
		w.Header().Set("Idempotency-Replayed", "true")
		writeJSON(w, http.StatusOK, order)
		return
	}

	writeJSON(w, http.StatusCreated, order)
}

// handleListOrders devuelve el historial del usuario autenticado.
func (s *Server) handleListOrders(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUser(w, r)
	if !ok {
		return
	}

	page, err := s.deps.Orders.List(r.Context(), userID, queryInt(r, "page", 1), queryInt(r, "page_size", 0))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, page)
}

// handleGetOrder devuelve una orden concreta.
func (s *Server) handleGetOrder(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUser(w, r)
	if !ok {
		return
	}
	orderID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	role, _ := RoleFrom(r.Context())
	order, err := s.deps.Orders.Get(r.Context(), orderID, userID, role == model.RoleAdmin)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, order)
}

// handleCancelOrder cancela una orden propia y devuelve el stock.
func (s *Server) handleCancelOrder(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUser(w, r)
	if !ok {
		return
	}
	orderID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	order, err := s.deps.Orders.Cancel(r.Context(), orderID, userID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, order)
}

type updateOrderStatusRequest struct {
	Status model.OrderStatus `json:"status"`
}

// handleUpdateOrderStatus mueve una orden por su máquina de estados (admin).
func (s *Server) handleUpdateOrderStatus(w http.ResponseWriter, r *http.Request) {
	orderID, ok := pathID(w, r, "id")
	if !ok {
		return
	}

	var req updateOrderStatusRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Status == "" {
		writeError(w, http.StatusBadRequest, "invalid_status", "status es obligatorio")
		return
	}

	order, err := s.deps.Orders.SetStatus(r.Context(), orderID, req.Status)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, order)
}
