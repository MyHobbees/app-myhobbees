package gamification

type Badge struct {
	ID          string `json:"id"`
	Emoji       string `json:"emoji"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type Stats struct {
	CompletedTutorials int
	Streak             int
	ForumPosts         int
	DistinctThemes     int
	FiveStarRatings    int
}

type rule struct {
	Badge
	met func(Stats) bool
}

var rules = []rule{
	{Badge{"premiere-creation", "🌱", "Première création", "Terminer un premier tutoriel."}, func(s Stats) bool { return s.CompletedTutorials >= 1 }},
	{Badge{"trois-tutos", "🎯", "Sur ma lancée", "Terminer 3 tutoriels."}, func(s Stats) bool { return s.CompletedTutorials >= 3 }},
	{Badge{"membre-actif", "💬", "Membre actif", "Publier dans la communauté."}, func(s Stats) bool { return s.ForumPosts >= 1 }},
	{Badge{"serie-7", "🔥", "Série de 7 jours", "7 jours d’activité consécutifs."}, func(s Stats) bool { return s.Streak >= 7 }},
	{Badge{"exploratrice", "🧭", "Exploratrice", "Pratiquer 3 passions différentes."}, func(s Stats) bool { return s.DistinctThemes >= 3 }},
	{Badge{"perfectionniste", "🌟", "Perfectionniste", "Noter une box 5 étoiles."}, func(s Stats) bool { return s.FiveStarRatings >= 1 }},
}

func Catalog() []Badge {
	out := make([]Badge, len(rules))
	for i, r := range rules {
		out[i] = r.Badge
	}
	return out
}

func ByID(id string) (Badge, bool) {
	for _, r := range rules {
		if r.ID == id {
			return r.Badge, true
		}
	}
	return Badge{}, false
}

// Earned returns the badges whose rule is met and that are not yet unlocked.
func Earned(s Stats, unlocked map[string]bool) []Badge {
	var out []Badge
	for _, r := range rules {
		if !unlocked[r.ID] && r.met(s) {
			out = append(out, r.Badge)
		}
	}
	return out
}
