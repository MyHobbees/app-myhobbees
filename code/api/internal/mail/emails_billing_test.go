package mail

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestBillingEmails_FrenchContent(t *testing.T) {
	f := &Fake{}
	amount := int64(2900)
	until := time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	svc := enabledService(f)
	if err := svc.SendPaymentFailed(context.Background(), PaymentFailed{To: "a@b.fr", Name: "Léa", PlanName: "Box + App", AmountCents: &amount, Currency: "eur"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SendSubscriptionCanceled(context.Background(), SubscriptionCanceled{To: "a@b.fr", PlanName: "Box + App", AccessUntil: &until}); err != nil {
		t.Fatal(err)
	}
	msgs := f.Sent()
	if len(msgs) != 2 {
		t.Fatalf("want 2 messages, got %d", len(msgs))
	}
	if msgs[0].Subject != "Ton paiement MyHobbees a échoué" || !strings.Contains(msgs[0].Text, "29,00") || !strings.Contains(msgs[0].Text, "Box + App") {
		t.Fatalf("unexpected payment failed email: %s / %s", msgs[0].Subject, msgs[0].Text)
	}
	if msgs[1].Subject != "Ton abonnement MyHobbees est résilié" || !strings.Contains(msgs[1].Text, "15/01/2027") {
		t.Fatalf("unexpected canceled email: %s / %s", msgs[1].Subject, msgs[1].Text)
	}
}
