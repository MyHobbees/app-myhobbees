package mail

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/sesv2"
)

func enabledService(f *Fake) *Service {
	return NewService(f, "MyHobbees <bonjour@myhobbees.fr>", "contact@myhobbees.fr", true)
}

func TestService_DisabledSendsNothing(t *testing.T) {
	f := &Fake{}
	s := NewService(f, "bonjour@myhobbees.fr", "", false)
	err := s.SendOrderShipped(context.Background(), OrderShipped{To: "a@b.fr", OrderNumber: "#1"})
	if !errors.Is(err, ErrDisabled) {
		t.Fatalf("want ErrDisabled, got %v", err)
	}
	if len(f.Sent()) != 0 {
		t.Fatal("nothing must be sent when disabled")
	}
}

func TestService_EnabledNeedsFrom(t *testing.T) {
	if NewService(&Fake{}, "", "", true).Enabled() {
		t.Fatal("empty MAIL_FROM must keep the service disabled")
	}
}

func TestDefault_DisabledWithoutEnv(t *testing.T) {
	t.Setenv("MAIL_ENABLED", "")
	t.Setenv("MAIL_FROM", "bonjour@myhobbees.fr")
	restore := SetDefault(nil)
	defer restore()
	if Default(context.Background()).Enabled() {
		t.Fatal("default must be disabled unless MAIL_ENABLED=true")
	}
}

func TestOrderConfirmation_FrenchContent(t *testing.T) {
	f := &Fake{}
	total := int64(5980)
	err := enabledService(f).SendOrderConfirmation(context.Background(), OrderConfirmation{
		To: "client@test.fr", Name: "Léa <b>", OrderNumber: "#42", Currency: "eur", TotalCents: &total,
		Items:    []OrderItem{{Name: "Box Crochet débutant", Quantity: 2, UnitPriceCents: 2990}},
		Shipping: Address{Name: "Léa Martin", Line1: "1 rue des Lilas", PostalCode: "75011", City: "Paris", Country: "FR"},
	})
	if err != nil {
		t.Fatal(err)
	}
	msgs := f.Sent()
	if len(msgs) != 1 {
		t.Fatalf("want 1 message, got %d", len(msgs))
	}
	m := msgs[0]
	if m.To != "client@test.fr" || m.ReplyTo != "contact@myhobbees.fr" || !strings.Contains(m.From, "bonjour@myhobbees.fr") {
		t.Fatalf("bad envelope: %+v", m)
	}
	if !strings.Contains(m.Subject, "#42") || !strings.Contains(m.Subject, "confirmée") {
		t.Fatalf("bad subject %q", m.Subject)
	}
	for _, want := range []string{"2 × Box Crochet débutant", "59,80 €", "75011 Paris"} {
		if !strings.Contains(m.Text, want) || !strings.Contains(m.HTML, want) {
			t.Fatalf("%q missing from text or html", want)
		}
	}
	if strings.Contains(m.HTML, "<b>") {
		t.Fatal("customer name must be HTML-escaped")
	}
	for _, color := range []string{"#4e6e58", "#f9c74f", "#fff7e5"} {
		if !strings.Contains(m.HTML, color) {
			t.Fatalf("palette color %s missing", color)
		}
	}
}

func TestOrderShipped_TrackingLink(t *testing.T) {
	f := &Fake{}
	err := enabledService(f).SendOrderShipped(context.Background(), OrderShipped{
		To: "c@test.fr", OrderNumber: "#7", TrackingCode: "TRK1", TrackingURL: "https://track/1",
	})
	if err != nil {
		t.Fatal(err)
	}
	m := f.Sent()[0]
	if !strings.Contains(m.HTML, `href="https://track/1"`) || !strings.Contains(m.Text, "https://track/1") || !strings.Contains(m.Text, "TRK1") {
		t.Fatalf("tracking missing: %s", m.Text)
	}
}

func TestAccountEmails(t *testing.T) {
	f := &Fake{}
	s := enabledService(f)
	if err := s.SendAccountActivation(context.Background(), AccountActivation{To: "n@test.fr", Name: "Nina", URL: "https://app/activate?t=1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SendPasswordReset(context.Background(), PasswordReset{To: "n@test.fr", URL: "https://app/reset?t=2", ExpiresInMinutes: 30}); err != nil {
		t.Fatal(err)
	}
	msgs := f.Sent()
	if len(msgs) != 2 {
		t.Fatalf("want 2, got %d", len(msgs))
	}
	if !strings.Contains(msgs[0].Text, "https://app/activate?t=1") || !strings.Contains(msgs[0].Text, "Bonjour Nina,") {
		t.Fatalf("activation: %s", msgs[0].Text)
	}
	if !strings.Contains(msgs[1].Text, "30 minutes") || !strings.Contains(msgs[1].Text, "Bonjour,") {
		t.Fatalf("reset: %s", msgs[1].Text)
	}
}

func TestSend_FakeErrorPropagates(t *testing.T) {
	f := &Fake{Err: errors.New("ses down")}
	if err := enabledService(f).SendOrderShipped(context.Background(), OrderShipped{To: "a@b.fr"}); err == nil {
		t.Fatal("expected the mailer error")
	}
}

func TestBuildSESInput(t *testing.T) {
	var in *sesv2.SendEmailInput = buildSESInput(Message{From: "f@x.fr", ReplyTo: "r@x.fr", To: "t@x.fr", Subject: "Sujet", HTML: "<p>h</p>", Text: "t"})
	if *in.FromEmailAddress != "f@x.fr" || in.Destination.ToAddresses[0] != "t@x.fr" || in.ReplyToAddresses[0] != "r@x.fr" {
		t.Fatalf("bad input: %+v", in)
	}
	if *in.Content.Simple.Subject.Charset != "UTF-8" || *in.Content.Simple.Body.Html.Data != "<p>h</p>" || *in.Content.Simple.Body.Text.Data != "t" {
		t.Fatal("bad body")
	}
}

func TestFormatMoney(t *testing.T) {
	if got := FormatMoney(1205, "eur"); got != "12,05 €" {
		t.Fatalf("got %q", got)
	}
	if got := FormatMoney(100, "usd"); got != "1,00 USD" {
		t.Fatalf("got %q", got)
	}
}
