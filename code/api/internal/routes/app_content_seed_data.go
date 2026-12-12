package routes

import "fmt"

type seedStep struct {
	title    string
	desc     string
	startSec int
}

type seedTutorial struct {
	title       string
	desc        string
	durationSec int
	xp          int
	steps       []seedStep
	materials   []string
}

type seedTopic struct {
	title     string
	body      string
	staff     bool
	pinned    bool
	likes     int
	boxTagged bool
	comments  []seedComment
}

type seedComment struct {
	staff bool
	body  string
	likes int
}

var seedThemeLabels = map[string]string{
	"crochet":  "crochet",
	"tricot":   "tricot",
	"broderie": "broderie",
	"macrame":  "macramé",
	"couture":  "couture",
	"peinture": "peinture",
}

var seedThemeMaterials = map[string][]string{
	"crochet":  {"Crochet 3,5 mm", "Pelote de coton", "Aiguille à laine", "Marqueurs de mailles", "Ciseaux"},
	"tricot":   {"Aiguilles à tricoter 4 mm", "Pelote de laine", "Aiguille à laine", "Mètre ruban", "Ciseaux"},
	"broderie": {"Tambour à broder", "Toile de lin", "Fils mouliné", "Aiguilles à broder", "Ciseaux de broderie"},
	"macrame":  {"Cordon de coton 4 mm", "Anneau en bois", "Peigne à franges", "Mètre ruban", "Ciseaux"},
	"couture":  {"Machine à coudre", "Fil à coudre", "Tissu en coton", "Épingles", "Ciseaux de couture"},
	"peinture": {"Pinceaux", "Peinture acrylique", "Palette", "Toile ou papier épais", "Chiffon"},
}

const seedDefaultVideoKey = "seed/demo.mp4"

func genericSeedTutorials(theme string, level int, boxName string) []seedTutorial {
	label, ok := seedThemeLabels[theme]
	if !ok {
		label = theme
	}
	materials, ok := seedThemeMaterials[theme]
	if !ok {
		materials = []string{"Matériel de la box"}
	}
	return []seedTutorial{
		{
			title:       fmt.Sprintf("Prise en main : %s niveau %d", label, level),
			desc:        fmt.Sprintf("Découvre le matériel de ta box %s et les gestes de base avant de te lancer.", boxName),
			durationSec: 600,
			xp:          50,
			materials:   materials,
			steps: []seedStep{
				{"Déballer et repérer le matériel", "Passe en revue le contenu de ta box.", 0},
				{"Préparer ton espace de travail", "Installe-toi confortablement avec une bonne lumière.", 120},
				{"Premiers gestes", "Entraîne-toi sur un petit échantillon.", 240},
				{"Vérifier ton échantillon", "Compare avec la vidéo avant de passer au projet.", 480},
			},
		},
		{
			title:       fmt.Sprintf("Ton projet %s : %s", label, boxName),
			desc:        "Réalise pas à pas le projet principal de ta box.",
			durationSec: 1500,
			xp:          100,
			materials:   materials,
			steps: []seedStep{
				{"Lancer le projet", "Prépare les premières étapes du projet.", 0},
				{"Réaliser la partie principale", "Avance à ton rythme, la vidéo peut être mise en pause.", 300},
				{"Assembler les éléments", "Rassemble les différentes parties.", 780},
				{"Finitions", "Termine proprement ton ouvrage.", 1200},
			},
		},
	}
}

var seedCoutureLevel1Tutorials = []seedTutorial{
	{
		title:       "Prendre en main ta machine à coudre",
		desc:        "Enfilage, canette et points droits : tout pour démarrer sereinement.",
		durationSec: 780,
		xp:          50,
		materials:   []string{"Machine à coudre", "Fil à coudre", "Chute de tissu pour t'entraîner", "Épingles", "Ciseaux de couture"},
		steps: []seedStep{
			{"Découvrir les éléments de ta machine", "Repère le pied-de-biche, la plaque à aiguille et le sélecteur de points.", 0},
			{"Enfiler le fil du dessus", "Suis le chemin du fil jusqu'à l'aiguille.", 150},
			{"Bobiner et installer la canette", "Remplis la canette puis mets-la en place.", 330},
			{"Faire un test de points droits", "Couds quelques lignes sur une chute de tissu.", 540},
		},
	},
	{
		title:       "Ton premier pochon à cordon",
		desc:        "Un petit pochon en coton, idéal pour apprendre les coutures droites et le passage de cordon.",
		durationSec: 1620,
		xp:          100,
		materials:   []string{"Tissu en coton 30 x 40 cm", "Cordon de 1 m", "Machine à coudre", "Fil assorti", "Épingles", "Épingle à nourrice"},
		steps: []seedStep{
			{"Couper et préparer le tissu", "Trace et coupe les deux pièces du pochon.", 0},
			{"Coudre les côtés", "Assemble endroit contre endroit en laissant le haut ouvert.", 300},
			{"Réaliser la coulisse", "Replie le haut et couds la coulisse du cordon.", 720},
			{"Passer le cordon", "Utilise l'épingle à nourrice pour glisser le cordon.", 1200},
			{"Retourner et repasser", "Retourne le pochon et repasse les coutures.", 1440},
		},
	},
	{
		title:       "Finitions, repassage et entretien",
		desc:        "Les petits gestes qui donnent un rendu propre et durable à tes créations.",
		durationSec: 720,
		xp:          60,
		materials:   []string{"Fer à repasser", "Pattemouille", "Ciseaux cranteurs", "Craie de tailleur"},
		steps: []seedStep{
			{"Cranter et rabattre les marges", "Évite les plis dans les courbes.", 0},
			{"Repasser chaque couture", "Repasse à plat puis ouvre les marges.", 240},
			{"Entretenir ta création", "Lavage, séchage et rangement.", 480},
		},
	},
}

var seedTopics = []seedTopic{
	{
		title:  "Bienvenue dans la ruche !",
		body:   "Bienvenue à toutes et à tous ! C'est ici que tu peux poser tes questions, partager tes créations et t'entraider entre abeilles. N'hésite pas à te présenter.",
		staff:  true,
		pinned: true,
		likes:  14,
		comments: []seedComment{
			{staff: false, body: "Hâte de commencer ma première box, merci pour l'accueil !", likes: 3},
			{staff: true, body: "Avec plaisir ! Dis-nous quelle box tu as choisie.", likes: 1},
		},
	},
	{
		title:     "Astuce : bien régler la tension de ta machine à coudre",
		body:      "Si ton fil boucle sous le tissu, commence par réenfiler entièrement le fil du dessus pied-de-biche relevé, puis refais un test sur une chute avant de toucher à la molette.",
		staff:     true,
		likes:     9,
		boxTagged: true,
		comments: []seedComment{
			{staff: false, body: "Ça a réglé mon problème, merci !", likes: 2},
		},
	},
	{
		title: "Montre-nous ta première création",
		body:  "Tu viens de terminer un tutoriel ? Partage une photo de ton ouvrage et raconte-nous ce que tu en as pensé.",
		staff: true,
		likes: 6,
	},
	{
		title:     "Quel fil choisir pour débuter ?",
		body:      "Je me demande s'il vaut mieux du fil polyester ou coton pour mes premiers pochons. Vos conseils ?",
		likes:     4,
		boxTagged: true,
		comments: []seedComment{
			{staff: true, body: "Pour débuter, un fil polyester polyvalent fait très bien l'affaire.", likes: 5},
		},
	},
}
