package mail

import (
	"context"
	"fmt"
)

type CustomerPortalLink struct {
	To               string
	Name             string
	URL              string
	ExpiresInMinutes int
}

func customerPortalLinkContent(p CustomerPortalLink) content {
	paragraphs := []string{"Tu as demandé à gérer ton abonnement MyHobbees. Clique sur le bouton ci-dessous pour modifier ton moyen de paiement, consulter tes factures, mettre en pause ou résilier."}
	if p.ExpiresInMinutes > 0 {
		paragraphs = append(paragraphs, fmt.Sprintf("Ce lien est valable %d minutes et ne peut être utilisé qu'une seule fois.", p.ExpiresInMinutes))
	}
	return content{
		Subject:    "Gère ton abonnement MyHobbees",
		Preheader:  "Ton lien sécurisé vers le portail d'abonnement.",
		Title:      "Gérer mon abonnement",
		Greeting:   greeting(p.Name),
		Paragraphs: paragraphs,
		CTALabel:   "Gérer mon abonnement",
		CTAURL:     p.URL,
		Closing:    []string{"Si tu n'es pas à l'origine de cette demande, ignore simplement cet email : ton abonnement reste inchangé.", "L'équipe MyHobbees"},
	}
}

func (s *Service) SendCustomerPortalLink(ctx context.Context, p CustomerPortalLink) error {
	return s.send(ctx, p.To, customerPortalLinkContent(p))
}
