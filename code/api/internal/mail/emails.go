package mail

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

type OrderItem struct {
	Name           string
	Quantity       int
	UnitPriceCents int64
}

type Address struct {
	Name       string
	Line1      string
	Line2      string
	PostalCode string
	City       string
	Country    string
}

func (a Address) lines() []string {
	var out []string
	for _, l := range []string{a.Name, a.Line1, a.Line2, strings.TrimSpace(a.PostalCode + " " + a.City), a.Country} {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out
}

type OrderConfirmation struct {
	To          string
	Name        string
	OrderNumber string
	Items       []OrderItem
	TotalCents  *int64
	Currency    string
	Shipping    Address
}

type OrderShipped struct {
	To           string
	Name         string
	OrderNumber  string
	TrackingURL  string
	TrackingCode string
	Shipping     Address
}

type AccountActivation struct {
	To      string
	Name    string
	URL     string
	Welcome bool
}

type PasswordReset struct {
	To               string
	Name             string
	URL              string
	ExpiresInMinutes int
}

func FormatMoney(cents int64, currency string) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	amount := sign + strconv.FormatInt(cents/100, 10) + "," + fmt.Sprintf("%02d", cents%100)
	switch strings.ToLower(currency) {
	case "", "eur":
		return amount + " €"
	default:
		return amount + " " + strings.ToUpper(currency)
	}
}

func greeting(name string) string {
	if strings.TrimSpace(name) == "" {
		return "Bonjour,"
	}
	return "Bonjour " + strings.TrimSpace(name) + ","
}

func orderConfirmationContent(o OrderConfirmation) content {
	var lines []line
	for _, it := range o.Items {
		qty := it.Quantity
		if qty < 1 {
			qty = 1
		}
		lines = append(lines, line{Label: fmt.Sprintf("%d × %s", qty, it.Name), Value: FormatMoney(it.UnitPriceCents*int64(qty), o.Currency)})
	}
	if o.TotalCents != nil {
		lines = append(lines, line{Label: "Total", Value: FormatMoney(*o.TotalCents, o.Currency)})
	}
	return content{
		Subject:    "Ta commande MyHobbees " + o.OrderNumber + " est confirmée",
		Preheader:  "Merci pour ta commande, on prépare ton colis.",
		Title:      "Merci pour ta commande !",
		Greeting:   greeting(o.Name),
		Paragraphs: []string{"Ton paiement a bien été reçu : ta commande " + o.OrderNumber + " est confirmée. On prépare ta box avec soin, tu recevras un nouvel email dès qu'elle sera expédiée."},
		Lines:      lines,
		Address:    o.Shipping.lines(),
		Closing:    []string{"À très vite pour de belles créations,", "L'équipe MyHobbees"},
	}
}

func orderShippedContent(o OrderShipped) content {
	c := content{
		Subject:    "Ta commande MyHobbees " + o.OrderNumber + " est en route",
		Preheader:  "Ton colis vient de partir.",
		Title:      "Ton colis est en route !",
		Greeting:   greeting(o.Name),
		Paragraphs: []string{"Bonne nouvelle : ta commande " + o.OrderNumber + " vient d'être expédiée."},
		Address:    o.Shipping.lines(),
		Closing:    []string{"Bonne création,", "L'équipe MyHobbees"},
	}
	if o.TrackingCode != "" {
		c.Lines = []line{{Label: "Numéro de suivi", Value: o.TrackingCode}}
	}
	if o.TrackingURL != "" {
		c.CTALabel = "Suivre mon colis"
		c.CTAURL = o.TrackingURL
	}
	return c
}

func accountActivationContent(a AccountActivation) content {
	if a.Welcome {
		return content{
			Subject:    "Ton accès à l'app MyHobbees",
			Preheader:  "Active ton compte pour accéder à l'app.",
			Title:      "Ton accès à l'app MyHobbees",
			Greeting:   greeting(a.Name),
			Paragraphs: []string{"Merci pour ton achat ! Ton accès à l'app est prêt : clique sur le bouton ci-dessous pour choisir ton mot de passe et activer ton compte. Ce lien est personnel et valable 7 jours."},
			Lines:      []line{{Label: "Ton e-mail de connexion", Value: a.To}},
			CTALabel:   "Activer mon compte",
			CTAURL:     a.URL,
			Closing:    []string{"Si tu n'as pas fait d'achat chez MyHobbees, tu peux ignorer cet email.", "L'équipe MyHobbees"},
		}
	}
	return content{
		Subject:    "Active ton compte MyHobbees",
		Preheader:  "Un clic pour activer ton compte.",
		Title:      "Bienvenue chez MyHobbees !",
		Greeting:   greeting(a.Name),
		Paragraphs: []string{"Ton compte est presque prêt. Clique sur le bouton ci-dessous pour l'activer."},
		CTALabel:   "Activer mon compte",
		CTAURL:     a.URL,
		Closing:    []string{"Si tu n'es pas à l'origine de cette inscription, tu peux ignorer cet email.", "L'équipe MyHobbees"},
	}
}

func passwordResetContent(p PasswordReset) content {
	paragraphs := []string{"Tu as demandé à réinitialiser ton mot de passe. Clique sur le bouton ci-dessous pour en choisir un nouveau."}
	if p.ExpiresInMinutes > 0 {
		paragraphs = append(paragraphs, fmt.Sprintf("Ce lien est valable %d minutes.", p.ExpiresInMinutes))
	}
	return content{
		Subject:    "Réinitialise ton mot de passe MyHobbees",
		Preheader:  "Choisis un nouveau mot de passe.",
		Title:      "Réinitialisation du mot de passe",
		Greeting:   greeting(p.Name),
		Paragraphs: paragraphs,
		CTALabel:   "Choisir un nouveau mot de passe",
		CTAURL:     p.URL,
		Closing:    []string{"Si tu n'es pas à l'origine de cette demande, ignore simplement cet email : ton mot de passe reste inchangé.", "L'équipe MyHobbees"},
	}
}

// --- Send entry points ---

func (s *Service) SendOrderConfirmation(ctx context.Context, o OrderConfirmation) error {
	return s.send(ctx, o.To, orderConfirmationContent(o))
}

func (s *Service) SendOrderShipped(ctx context.Context, o OrderShipped) error {
	return s.send(ctx, o.To, orderShippedContent(o))
}

func (s *Service) SendAccountActivation(ctx context.Context, a AccountActivation) error {
	return s.send(ctx, a.To, accountActivationContent(a))
}

func (s *Service) SendPasswordReset(ctx context.Context, p PasswordReset) error {
	return s.send(ctx, p.To, passwordResetContent(p))
}
