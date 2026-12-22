package comments

import (
	"strings"
	"testing"
)

func TestTranslateKeepsUppercase(t *testing.T) {
	dictionary := map[string]string{
		"This was amazing, see it now.":      "C'était incroyable, va le voir maintenant.",
		"amazing":                            "incroyable",
		"now":                                "maintenant",
		"I love it":                          "J'adore ça",
		"love":                               "amour",
		"This is the best movie!":            "C'est le meilleur film !",
		"RDJ is in the MCU":                  "RDJ est dans le MCU",
		"What a twist":                       "Quel rebondissement",
		"twist":                              "torsion",
		"Seen in imax":                       "Vu en imax",
		"imax":                               "imax",
		"Do not watch. I do not regret.":     "Ne pas regarder. Je ne regrette pas.",
		"not":                                "pas",
		"Great cast. Worst movie ever. Bye.": "Super casting. Pire film jamais vu. Salut.",
		"worst movie ever":                   "pire film",
		"With Heath Ledger in Spider-Man":    "Avec Heath Ledger dans Spider-Man",
		"Heath Ledger":                       "Heath Ledger",
		"Spider-Man":                         "Spider-Man",
	}
	translate := func(texts []string) ([]string, error) {
		out := make([]string, len(texts))
		for i, text := range texts {
			value, ok := dictionary[text]
			if !ok {
				t.Fatalf("envoi inattendu au traducteur : %q", text)
			}
			out[i] = value
		}
		return out, nil
	}
	for source, want := range map[string]string{
		"This was AMAZING, see it NOW.":      "C'était INCROYABLE, va le voir MAINTENANT.",
		"I LOVE it":                          "J'ADORE ça",
		"THIS IS THE BEST MOVIE!":            "C'EST LE MEILLEUR FILM !",
		"RDJ is in the MCU":                  "RDJ est dans le MCU",
		"What a TWIST":                       "Quel rebondissement", // introuvable : on n'invente rien
		"Seen in IMAX":                       "Vu en IMAX",
		"With HEATH LEDGER in SPIDER-MAN":    "Avec HEATH LEDGER dans SPIDER-MAN",
		"Great cast. WORST MOVIE EVER. Bye.": "Super casting. PIRE FILM JAMAIS VU. Salut.",
		"Do not watch. I do NOT regret.":     "Ne pas regarder. Je ne regrette PAS.",
	} {
		got, err := translateKeepingUppercase([]string{source}, translate)
		if err != nil || strings.Join(got, "") != want {
			t.Errorf("%q : obtenu %q, attendu %q (%v)", source, got, want, err)
		}
	}
}
