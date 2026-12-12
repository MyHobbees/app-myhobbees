package notifications

import (
	"fmt"
	"strings"
	"time"
)

const (
	ExcerptLen  = 80
	LikeWindow  = time.Hour
	profileLink = "/profil"
)

func Excerpt(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

func TopicLink(topicID int) string {
	return fmt.Sprintf("/community/topic/%d", topicID)
}

// --- Forum ---

func Reply(actor string, topicID int, toComment bool, text string) Payload {
	target := "ton sujet"
	if toComment {
		target = "ton commentaire"
	}
	return Payload{
		Title: fmt.Sprintf("%s a répondu à %s", actor, target),
		Body:  Excerpt(text, ExcerptLen),
		Link:  TopicLink(topicID),
	}
}

func Like(actor, targetType string, targetID, topicID int) Payload {
	noun := "ton sujet"
	if targetType == "comment" {
		noun = "ton commentaire"
	}
	titleFor := func(count int) string {
		if count > 1 {
			return fmt.Sprintf("%d personnes ont aimé %s", count, noun)
		}
		return fmt.Sprintf("%s a aimé %s", actor, noun)
	}
	return Payload{
		Title:    titleFor(1),
		Link:     TopicLink(topicID),
		GroupKey: fmt.Sprintf("like:%s:%d", targetType, targetID),
		Window:   LikeWindow,
		TitleFor: titleFor,
	}
}

// --- Badges ---

func Badge(title, description string) Payload {
	return Payload{
		Title: fmt.Sprintf("Nouveau badge : %s", title),
		Body:  description,
		Link:  profileLink,
	}
}

// --- Reminders ---

func StreakAtRisk(days int) Payload {
	return Payload{
		Title: fmt.Sprintf("Ta série de %d jours est en jeu !", days),
		Body:  "Termine une étape aujourd'hui pour la garder.",
		Link:  "/tutos",
	}
}

func TutorialAlmostDone(tutorialID int, title string, remaining int) Payload {
	lead := "Plus qu'une étape"
	if remaining > 1 {
		lead = fmt.Sprintf("Plus que %d étapes", remaining)
	}
	return Payload{
		Title: fmt.Sprintf("%s pour finir « %s »", lead, title),
		Body:  "Reprends là où tu t'es arrêté.",
		Link:  fmt.Sprintf("/tutorial/%d", tutorialID),
	}
}

// --- Moderation ---

func ContentHidden(topicID int, text string) Payload {
	return Payload{Title: "Ton contenu a été masqué", Body: moderationBody(text), Link: TopicLink(topicID)}
}

func ContentDeleted(text string) Payload {
	return Payload{Title: "Ton contenu a été supprimé", Body: moderationBody(text)}
}

func Suspended(days int) Payload {
	duration := fmt.Sprintf("%d jours", days)
	if days == 1 {
		duration = "1 jour"
	}
	return Payload{
		Title: fmt.Sprintf("Ton compte est suspendu pour %s", duration),
		Body:  "Tu ne peux plus publier dans la communauté pendant cette période.",
	}
}

func Unsuspended() Payload {
	return Payload{Title: "Ta suspension est levée", Body: "Tu peux de nouveau publier dans la communauté."}
}

func moderationBody(text string) string {
	if text == "" {
		return "Il ne respectait pas les règles de la communauté."
	}
	return Excerpt(text, ExcerptLen)
}
