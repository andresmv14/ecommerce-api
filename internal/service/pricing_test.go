package service

import "testing"

func TestPricingTotals(t *testing.T) {
	pricing := DefaultPricing()

	tests := []struct {
		name     string
		subtotal int64
		tax      int64
		shipping int64
		total    int64
	}{
		{name: "carrito vacío no paga envío", subtotal: 0, tax: 0, shipping: 0, total: 0},
		{name: "compra pequeña paga envío", subtotal: 10_000, tax: 1_600, shipping: 9_900, total: 21_500},
		{name: "envío gratis en el umbral exacto", subtotal: 99_900, tax: 15_984, shipping: 0, total: 115_884},
		{name: "envío gratis por encima del umbral", subtotal: 150_000, tax: 24_000, shipping: 0, total: 174_000},

		{name: "el iva redondea a la mitad hacia arriba", subtotal: 1_999, tax: 320, shipping: 9_900, total: 12_219},
		{name: "un centavo de iva no desaparece", subtotal: 100, tax: 16, shipping: 9_900, total: 10_016},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := pricing.Totals(tt.subtotal)

			if got.TaxCents != tt.tax {
				t.Errorf("iva = %d, se esperaba %d", got.TaxCents, tt.tax)
			}
			if got.ShippingCents != tt.shipping {
				t.Errorf("envío = %d, se esperaba %d", got.ShippingCents, tt.shipping)
			}
			if got.TotalCents != tt.total {
				t.Errorf("total = %d, se esperaba %d", got.TotalCents, tt.total)
			}
			if suma := got.SubtotalCents + got.TaxCents + got.ShippingCents; suma != got.TotalCents {
				t.Errorf("el desglose no cuadra: %d != %d", suma, got.TotalCents)
			}
		})
	}
}

func TestPricingSinPromocionDeEnvio(t *testing.T) {
	pricing := Pricing{TaxBasisPoints: 1600, ShippingCents: 5_000, FreeShippingThresholdCents: 0}

	got := pricing.Totals(1_000_000)

	if got.ShippingCents != 5_000 {
		t.Errorf("con el umbral desactivado el envío siempre se cobra: %d", got.ShippingCents)
	}
}
