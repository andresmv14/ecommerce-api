package model

import "testing"

func TestFormatCents(t *testing.T) {
	tests := []struct {
		cents int64
		want  string
	}{
		{cents: 0, want: "0.00"},
		{cents: 5, want: "0.05"},
		{cents: 99, want: "0.99"},
		{cents: 100, want: "1.00"},
		{cents: 115_884, want: "1158.84"},
		{cents: -250, want: "-2.50"},
	}

	for _, tt := range tests {
		if got := FormatCents(tt.cents); got != tt.want {
			t.Errorf("FormatCents(%d) = %q, se esperaba %q", tt.cents, got, tt.want)
		}
	}
}

func TestPageOffset(t *testing.T) {
	tests := []struct {
		page Page
		want int
	}{
		{page: Page{Number: 1, Size: 20}, want: 0},
		{page: Page{Number: 2, Size: 20}, want: 20},
		{page: Page{Number: 5, Size: 3}, want: 12},
	}

	for _, tt := range tests {
		if got := tt.page.Offset(); got != tt.want {
			t.Errorf("Offset de %+v = %d, se esperaba %d", tt.page, got, tt.want)
		}
	}
}
