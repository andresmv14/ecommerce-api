package model

import (
	"slices"
	"testing"
)

func TestCanTransitionTo(t *testing.T) {
	todos := []OrderStatus{StatusPendiente, StatusPagada, StatusEnviada, StatusEntregada, StatusCancelada}
	permitidas := map[OrderStatus][]OrderStatus{
		StatusPendiente: {StatusPagada, StatusCancelada},
		StatusPagada:    {StatusEnviada, StatusCancelada},
		StatusEnviada:   {StatusEntregada},
		StatusEntregada: nil,
		StatusCancelada: nil,
	}

	for _, from := range todos {
		for _, to := range todos {
			want := slices.Contains(permitidas[from], to)
			if got := from.CanTransitionTo(to); got != want {
				t.Errorf("%q -> %q = %v, se esperaba %v", from, to, got, want)
			}
		}
	}
}

func TestEstadosTerminales(t *testing.T) {
	for _, s := range []OrderStatus{StatusEntregada, StatusCancelada} {
		if next := s.NextStates(); len(next) != 0 {
			t.Errorf("%q debería ser terminal, admite %v", s, next)
		}
	}
}

func TestNextStatesNoExponeElMapaInterno(t *testing.T) {
	next := StatusPendiente.NextStates()
	if len(next) == 0 {
		t.Fatal("pendiente debería tener transiciones")
	}
	next[0] = StatusEntregada

	if !StatusPendiente.CanTransitionTo(StatusPagada) {
		t.Error("modificar el resultado de NextStates alteró la máquina de estados")
	}
}

func TestValidYRestoresStock(t *testing.T) {
	if OrderStatus("reembolsada").Valid() {
		t.Error("un estado inventado no puede ser válido")
	}
	if !StatusCancelada.RestoresStock() {
		t.Error("cancelar debe devolver el stock")
	}
	for _, s := range []OrderStatus{StatusPendiente, StatusPagada, StatusEnviada, StatusEntregada} {
		if s.RestoresStock() {
			t.Errorf("%q no debe devolver stock", s)
		}
	}
}
