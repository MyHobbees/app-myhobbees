package routes

import (
	"encoding/json"
	"testing"
)

func TestCheckoutSessionPayload_TaxCents(t *testing.T) {
	var withTax checkoutSessionPayload
	if err := json.Unmarshal([]byte(`{"total_details":{"amount_tax":333}}`), &withTax); err != nil {
		t.Fatal(err)
	}
	if got := withTax.taxCents(); got == nil || *got != 333 {
		t.Fatalf("taxCents = %v, want 333", got)
	}

	var without checkoutSessionPayload
	if err := json.Unmarshal([]byte(`{}`), &without); err != nil {
		t.Fatal(err)
	}
	if without.taxCents() != nil {
		t.Fatalf("taxCents must be nil when Stripe sent no total_details")
	}
}

func TestInvoicePayload_TaxCents(t *testing.T) {
	var invoice invoicePayload
	if err := json.Unmarshal([]byte(`{"total_taxes":[{"amount":200},{"amount":50}]}`), &invoice); err != nil {
		t.Fatal(err)
	}
	if got := invoice.taxCents(); got == nil || *got != 250 {
		t.Fatalf("taxCents = %v, want 250", got)
	}

	var none invoicePayload
	if none.taxCents() != nil {
		t.Fatalf("taxCents must be nil without total_taxes")
	}
}
