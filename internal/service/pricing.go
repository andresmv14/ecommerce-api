package service

import "ecommerce-api/internal/model"

// Pricing son las reglas de cobro de la tienda. Vive en el service porque es

type Pricing struct {
	TaxBasisPoints int64

	ShippingCents int64

	FreeShippingThresholdCents int64
}

// DefaultPricing son los valores de la tienda mexicana: IVA 16 %, envío de

func DefaultPricing() Pricing {
	return Pricing{
		TaxBasisPoints:             1600,
		ShippingCents:              9900,
		FreeShippingThresholdCents: 99900,
	}
}

// Totals calcula el desglose a partir del subtotal en centavos.

func (p Pricing) Totals(subtotalCents int64) model.Totals {
	tax := (subtotalCents*p.TaxBasisPoints + 5000) / 10_000

	shipping := p.ShippingCents

	if subtotalCents == 0 || (p.FreeShippingThresholdCents > 0 && subtotalCents >= p.FreeShippingThresholdCents) {
		shipping = 0
	}

	total := subtotalCents + tax + shipping

	return model.Totals{
		SubtotalCents: subtotalCents,
		TaxCents:      tax,
		ShippingCents: shipping,
		TotalCents:    total,
		Total:         model.FormatCents(total),
	}
}
