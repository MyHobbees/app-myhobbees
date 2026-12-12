package mail

import (
	"context"
	"time"
)

type PaymentFailed struct {
	To          string
	Name        string
	PlanName    string
	AmountCents *int64
	Currency    string
	WillRetry   bool
}

type SubscriptionCanceled struct {
	To          string
	Name        string
	PlanName    string
	AccessUntil *time.Time
}

func paymentFailedContent(p PaymentFailed) content {
	paragraph := "Le prélèvement de ton abonnement MyHobbees n'a pas pu être effectué, et nous ne retenterons pas le paiement. Sans mise à jour de ton moyen de paiement, ton abonnement ne pourra pas continuer."
	if p.WillRetry {
		paragraph = "Le prélèvement de ton abonnement MyHobbees n'a pas pu être effectué. Vérifie que ton moyen de paiement est à jour : nous retenterons automatiquement le paiement dans les prochains jours."
	}
	var lines []line
	if p.PlanName != "" {
		lines = append(lines, line{Label: "Abonnement", Value: p.PlanName})
	}
	if p.AmountCents != nil {
		lines = append(lines, line{Label: "Montant", Value: FormatMoney(*p.AmountCents, p.Currency)})
	}
	return content{
		Subject:    "Ton paiement MyHobbees a échoué",
		Preheader:  "Ton dernier paiement n'a pas abouti.",
		Title:      "Ton paiement n'a pas abouti",
		Greeting:   greeting(p.Name),
		Paragraphs: []string{paragraph},
		Lines:      lines,
		Closing:    []string{"Une question ? Réponds simplement à cet email.", "L'équipe MyHobbees"},
	}
}

func subscriptionCanceledContent(s SubscriptionCanceled) content {
	paragraphs := []string{"Ton abonnement MyHobbees est résilié. Aucun nouveau prélèvement ne sera effectué."}
	if s.AccessUntil != nil {
		paragraphs = append(paragraphs, "Tu gardes l'accès à l'app jusqu'au "+s.AccessUntil.Format("02/01/2006")+".")
	}
	var lines []line
	if s.PlanName != "" {
		lines = append(lines, line{Label: "Abonnement", Value: s.PlanName})
	}
	return content{
		Subject:    "Ton abonnement MyHobbees est résilié",
		Preheader:  "Ta résiliation est bien prise en compte.",
		Title:      "Ton abonnement est résilié",
		Greeting:   greeting(s.Name),
		Paragraphs: paragraphs,
		Lines:      lines,
		Closing:    []string{"On espère te revoir bientôt pour de nouvelles créations,", "L'équipe MyHobbees"},
	}
}

func (s *Service) SendPaymentFailed(ctx context.Context, p PaymentFailed) error {
	return s.send(ctx, p.To, paymentFailedContent(p))
}

func (s *Service) SendSubscriptionCanceled(ctx context.Context, c SubscriptionCanceled) error {
	return s.send(ctx, c.To, subscriptionCanceledContent(c))
}
