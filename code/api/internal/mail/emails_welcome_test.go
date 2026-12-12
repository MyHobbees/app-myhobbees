package mail

import (
	"context"
	"strings"
	"testing"
)

func TestAccountActivation_WelcomeVariantMatchesTicket(t *testing.T) {
	f := &Fake{}
	svc := enabledService(f)
	if err := svc.SendAccountActivation(context.Background(), AccountActivation{To: "lea@test.fr", Name: "Léa", URL: "https://app/activer?token=x", Welcome: true}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SendAccountActivation(context.Background(), AccountActivation{To: "lea@test.fr", Name: "Léa", URL: "https://app/activate?token=x"}); err != nil {
		t.Fatal(err)
	}
	msgs := f.Sent()
	if msgs[0].Subject != "Ton accès à l'app MyHobbees" || !strings.Contains(msgs[0].Text, "lea@test.fr") || !strings.Contains(msgs[0].Text, "/activer?token=x") {
		t.Fatalf("welcome variant: %s / %s", msgs[0].Subject, msgs[0].Text)
	}
	if strings.Contains(msgs[0].Text, "inscription") {
		t.Fatalf("welcome closing must not mention an inscription: %s", msgs[0].Text)
	}
	if msgs[1].Subject != "Active ton compte MyHobbees" {
		t.Fatalf("default variant changed: %s", msgs[1].Subject)
	}
}

func TestPaymentFailed_WordingFollowsWillRetry(t *testing.T) {
	retry := paymentFailedContent(PaymentFailed{WillRetry: true})
	final := paymentFailedContent(PaymentFailed{})
	if !strings.Contains(retry.Paragraphs[0], "retenterons automatiquement") {
		t.Fatal("retry wording missing")
	}
	if strings.Contains(final.Paragraphs[0], "retenterons automatiquement") {
		t.Fatal("final attempt must not promise a retry")
	}
}
