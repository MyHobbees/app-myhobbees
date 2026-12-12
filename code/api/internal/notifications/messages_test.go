package notifications

import (
	"strings"
	"testing"
)

func TestExcerpt(t *testing.T) {
	if got := Excerpt("  a \n b  ", 80); got != "a b" {
		t.Fatalf("got %q", got)
	}
	long := strings.Repeat("é", 100)
	got := Excerpt(long, 80)
	if r := []rune(got); len(r) != 80 || r[79] != '…' {
		t.Fatalf("got %d runes %q", len(r), got)
	}
}

func TestReply(t *testing.T) {
	p := Reply("Léa", 12, true, "Super idée")
	if p.Title != "Léa a répondu à ton commentaire" || p.Body != "Super idée" || p.Link != "/community/topic/12" {
		t.Fatalf("%+v", p)
	}
	if got := Reply("Léa", 12, false, "x").Title; got != "Léa a répondu à ton sujet" {
		t.Fatalf("got %q", got)
	}
}

func TestLike(t *testing.T) {
	p := Like("Hugo", "topic", 5, 5)
	if p.GroupKey != "like:topic:5" || p.Window != LikeWindow || p.Link != "/community/topic/5" {
		t.Fatalf("%+v", p)
	}
	if p.Title != "Hugo a aimé ton sujet" || p.TitleFor(1) != p.Title {
		t.Fatalf("title %q", p.Title)
	}
	if got := p.TitleFor(10); got != "10 personnes ont aimé ton sujet" {
		t.Fatalf("got %q", got)
	}
	if got := Like("Hugo", "comment", 9, 5).TitleFor(3); got != "3 personnes ont aimé ton commentaire" {
		t.Fatalf("got %q", got)
	}
}

func TestBadgeAndModeration(t *testing.T) {
	if p := Badge("Premier pas", "Une étape"); p.Title != "Nouveau badge : Premier pas" || p.Link != "/profil" {
		t.Fatalf("%+v", p)
	}
	if p := ContentHidden(3, "titre"); p.Title != "Ton contenu a été masqué" || p.Link != "/community/topic/3" || p.Body != "titre" {
		t.Fatalf("%+v", p)
	}
	if p := ContentDeleted(""); p.Title != "Ton contenu a été supprimé" || p.Body == "" || p.Link != "" {
		t.Fatalf("%+v", p)
	}
	if got := Suspended(1).Title; got != "Ton compte est suspendu pour 1 jour" {
		t.Fatalf("got %q", got)
	}
	if got := Suspended(7).Title; got != "Ton compte est suspendu pour 7 jours" {
		t.Fatalf("got %q", got)
	}
}
