package comments

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Le traducteur laisse souvent les mots anglais en majuscules tels quels ("ce film était AMAZING").
// On traduit donc en minuscules, puis on remet en majuscules le mot français correspondant.

var (
	wordPattern     = regexp.MustCompile(`[\p{L}\p{N}'’]+`)
	sentenceEnds    = ".!?…\n"
	sentencePattern = regexp.MustCompile(`[^.!?…\n]+[.!?…\n]*`)
)

// Traductions que le mot prend dans une phrase, quand elles diffèrent du mot traduit seul.
// Sert aussi à reconnaître les mots courts criés : les autres (RDJ, MCU, US) sont pris pour des sigles.
var shoutedWords = map[string][]string{
	"all": {"tout", "tous", "toute", "toutes"}, "amazing": {"incroyable", "incroyables", "étonnant", "étonnante"},
	"and": {"et"}, "any": {"aucun", "aucune"}, "bad": {"mauvais", "mauvaise", "mal"}, "best": {"meilleur", "meilleure", "meilleurs", "mieux"},
	"but": {"mais"}, "ever": {"jamais"}, "fun": {"amusant", "drôle"}, "good": {"bon", "bonne", "bien"},
	"great": {"génial", "géniale", "grand", "grande", "super", "excellent"}, "hate": {"déteste", "détesté", "hais"},
	"her": {"elle", "sa", "son"}, "him": {"lui"}, "his": {"son", "sa", "ses"}, "how": {"comment", "combien"},
	"is": {"est"}, "love": {"adore", "aime", "aimé", "adoré"}, "loved": {"adoré", "aimé"},
	"masterpiece": {"chef-d'œuvre", "chef d'œuvre"}, "me": {"moi", "me"}, "must": {"devez", "dois", "doit", "faut"},
	"my": {"mon", "ma", "mes"}, "never": {"jamais"}, "no": {"non", "aucun", "aucune", "pas"}, "not": {"pas"},
	"now": {"maintenant"}, "one": {"un", "une", "seul", "seule"}, "only": {"seulement", "seul", "seule", "que"},
	"out": {"dehors"}, "real": {"vrai", "vraie", "réel", "réelle"}, "really": {"vraiment"}, "sad": {"triste", "tristes"},
	"see": {"voir"}, "so": {"si", "tellement", "tant"}, "the": {"le", "la", "les"}, "too": {"trop", "aussi"},
	"very": {"très"}, "was": {"était"}, "what": {"quoi", "que", "quel", "quelle"}, "who": {"qui"}, "why": {"pourquoi"},
	"wow": {"wow", "waouh"}, "yes": {"oui"}, "you": {"vous", "tu", "toi"},
}

// Mots courants, à passer en minuscules. Dans une suite de mots en majuscules, les autres sont peut-être des noms
// ("HEATH LEDGER") : ils gardent leur majuscule initiale, sinon le traducteur les traduit ("grand livre").
var commonWords = func() map[string]bool {
	words := map[string]bool{}
	for word := range shoutedWords {
		words[word] = true
	}
	for _, word := range strings.Fields(`
		a about absolute absolutely acting actor actors actually after again an are as at awesome awful back be beautiful
		because been before believe better boring brilliant by can can't cannot character characters cinema come could crazy cry
		crying damn did didn't do does doesn't don't done dumb each else end ending episode even every everyone everything
		excellent fantastic favorite film films finally first for from fuck fucking funny garbage get give go going gonna
		goosebumps got had has have he hell here horrible i'm if in incredible insane into it it's its just know last least
		less let like literally little long look made make makes many masterful maybe mind minutes money more most movie
		movies much need nice nothing of off oh ok omg on or other our over overrated part peak people perfect perfection
		perfectly performance please plot power pure ridiculous right same saw scene scenes season season's series she
		should show shows some someone something still stop story stupid such terrible than thank that that's their them
		then there there's these they thing things think this those time times to total totally travel trash truly ugly
		underrated until up us waste watch watched watching way we well were when where which while whole will with without
		won't world worse worst worth would wrong year years yet your`) {
		words[word] = true
	}
	return words
}()

// Un ou plusieurs mots en majuscules qui se suivent
type shout struct {
	start, end int // position dans le texte d'origine
	words      []string
}

func isUpperWord(word string) bool {
	letters := 0
	for _, r := range word {
		switch {
		case unicode.IsDigit(r), unicode.IsLower(r):
			return false
		case unicode.IsUpper(r):
			letters++
		}
	}
	return letters >= 2
}

func findShouts(text string) []shout {
	var found []shout
	extendable := false
	for _, at := range wordPattern.FindAllStringIndex(text, -1) {
		word := text[at[0]:at[1]]
		if !isUpperWord(word) {
			// "I" et "A" ne coupent pas une suite de mots en majuscules
			extendable = extendable && (word == "I" || word == "A")
			continue
		}
		if extendable {
			last := &found[len(found)-1]
			if gap := wordPattern.ReplaceAllString(text[last.end:at[0]], ""); strings.Trim(gap, " -") == "" {
				last.end = at[1]
				last.words = append(last.words, word)
				continue
			}
		}
		found = append(found, shout{start: at[0], end: at[1], words: []string{word}})
		extendable = true
	}

	shouts := found[:0]
	for _, s := range found {
		if len(s.words) > 1 || commonWords[strings.ToLower(s.words[0])] || utf8.RuneCountInString(s.words[0]) >= 4 {
			shouts = append(shouts, s)
		}
	}
	return shouts
}

// lowerShout passe un passage crié en minuscules, sauf "I" et l'initiale des noms possibles
func lowerShout(passage string, words int) string {
	return wordPattern.ReplaceAllStringFunc(passage, func(word string) string {
		lowered := strings.ToLower(word)
		switch {
		case word == "I":
			return word
		case words == 1, commonWords[strings.ReplaceAll(lowered, "’", "'")]:
			return lowered
		default:
			return capitalize(lowered)
		}
	})
}

func capitalize(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(first)) + text[size:]
}

// lowerShouts prépare le texte pour le traducteur, en gardant la majuscule de début de phrase
func lowerShouts(text string, shouts []shout) string {
	var out strings.Builder
	last := 0
	for _, s := range shouts {
		out.WriteString(text[last:s.start])
		lowered := lowerShout(text[s.start:s.end], len(s.words))
		before := strings.TrimRight(text[:s.start], " \"'«“(*_")
		if before == "" || strings.ContainsRune(sentenceEnds, lastRune(before)) {
			lowered = capitalize(lowered)
		}
		out.WriteString(lowered)
		last = s.end
	}
	out.WriteString(text[last:])
	return out.String()
}

func lastRune(s string) rune {
	r, _ := utf8.DecodeLastRuneInString(s)
	return r
}

// translateKeepingUppercase traduit les textes en gardant en majuscules ce qui l'était.
// Un mot dont on ne retrouve pas la traduction dans la phrase reste en minuscules.
func translateKeepingUppercase(texts []string, translate func([]string) ([]string, error)) ([]string, error) {
	shoutsByText := make([][]shout, len(texts))
	batch := make([]string, len(texts))
	alone := map[string]int{} // mots criés, traduits aussi seuls pour les retrouver dans la phrase
	for i, text := range texts {
		shoutsByText[i] = findShouts(text)
		batch[i] = lowerShouts(text, shoutsByText[i])
	}
	for i, text := range texts {
		for _, s := range shoutsByText[i] {
			key := strings.ToLower(text[s.start:s.end])
			if _, ok := alone[key]; !ok && !isWhole(text, s) {
				alone[key] = len(batch)
				batch = append(batch, lowerShout(text[s.start:s.end], len(s.words)))
			}
		}
	}

	translated, err := translate(batch)
	if err != nil {
		return nil, err
	}
	results := make([]string, len(texts))
	for i, text := range texts {
		result := translated[i]
		for _, s := range shoutsByText[i] {
			if isWhole(text, s) {
				result = strings.ToUpper(result)
				continue
			}
			if upper, ok := upperSentence(text, s, result); ok {
				result = upper
				continue
			}
			key := strings.ToLower(text[s.start:s.end])
			position := float64(s.start) / float64(len(text))
			candidates := append([]string{translated[alone[key]], key}, shoutedWords[key]...)
			if upper, ok := upperNearest(result, candidates, position); ok {
				result = upper
				continue
			}
			if len(s.words) > 1 {
				for _, word := range s.words {
					word = strings.ToLower(word)
					result, _ = upperNearest(result, append([]string{word}, shoutedWords[word]...), position)
				}
			}
		}
		results[i] = result
	}
	return results, nil
}

// isWhole : le texte entier est en majuscules (ponctuation mise à part)
func isWhole(text string, s shout) bool {
	return !wordPattern.MatchString(text[:s.start]) && !wordPattern.MatchString(text[s.end:])
}

// upperSentence met en majuscules la phrase traduite correspondant à une phrase entièrement criée,
// si la traduction a gardé le même découpage en phrases
func upperSentence(text string, s shout, translated string) (string, bool) {
	from, to := sentencePattern.FindAllStringIndex(text, -1), sentencePattern.FindAllStringIndex(translated, -1)
	if len(s.words) < 2 || len(from) != len(to) {
		return translated, false
	}
	for i, at := range from {
		if s.start >= at[0] && s.end <= at[1] {
			if !isWhole(text[at[0]:at[1]], shout{start: s.start - at[0], end: s.end - at[0]}) {
				return translated, false
			}
			return translated[:to[i][0]] + strings.ToUpper(translated[to[i][0]:to[i][1]]) + translated[to[i][1]:], true
		}
	}
	return translated, false
}

// upperNearest met en majuscules le candidat trouvé le plus près de la position (0 à 1) attendue dans la phrase
func upperNearest(text string, candidates []string, position float64) (string, bool) {
	bestStart, bestEnd, bestDistance := -1, -1, 2.0
	for _, candidate := range candidates {
		candidate = strings.Trim(candidate, " .,!?…\"")
		if candidate == "" {
			continue
		}
		pattern := regexp.MustCompile(`(?i)` + regexp.QuoteMeta(candidate))
		for _, at := range pattern.FindAllStringIndex(text, -1) {
			before, _ := utf8.DecodeLastRuneInString(text[:at[0]])
			after, _ := utf8.DecodeRuneInString(text[at[1]:])
			if unicode.IsLetter(before) || unicode.IsLetter(after) {
				continue
			}
			distance := float64(at[0])/float64(len(text)) - position
			if distance < 0 {
				distance = -distance
			}
			if distance < bestDistance {
				bestStart, bestEnd, bestDistance = at[0], at[1], distance
			}
		}
	}
	if bestStart < 0 {
		return text, false
	}
	return text[:bestStart] + strings.ToUpper(text[bestStart:bestEnd]) + text[bestEnd:], true
}
