package comments

import (
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"github.com/Fredray21/my-tvtime/internal/trakt"
	"github.com/Fredray21/my-tvtime/internal/translate"
	"github.com/patrickmn/go-cache"
)

const (
	pageSize         = 20
	repliesPageSize  = 50
	maxTranslateSize = 5000
)

var ErrTranslationDisabled = errors.New("traduction non configurée")

type Author struct {
	Name   string `json:"name"`
	Avatar string `json:"avatar,omitempty"`
}

type Comment struct {
	ID        int       `json:"id"`
	Text      string    `json:"text"`
	GifURL    string    `json:"gif_url,omitempty"`
	IsSpoiler bool      `json:"is_spoiler"`
	IsReview  bool      `json:"is_review"`
	Likes     int       `json:"likes"`
	Replies   int       `json:"replies"`
	Language  string    `json:"language"`
	Rating    *int      `json:"rating"` // 1 à 10
	CreatedAt time.Time `json:"created_at"`
	Author    Author    `json:"author"`
}

type Page struct {
	Enabled      bool      `json:"enabled"`
	CanTranslate bool      `json:"can_translate"`
	Page         int       `json:"page"`
	HasNextPage  bool      `json:"has_next_page"`
	Total        int       `json:"total"`
	TotalFrench  int       `json:"total_french"` // renseigné sur la première page seulement
	Results      []Comment `json:"results"`
}

type Target struct {
	MediaType string // "movie" ou "show"
	TMDBID    int
	Season    int
	Episode   int // 0 = la série (ou le film) entière
}

type Service struct {
	trakt        *trakt.Client
	translator   *translate.Client
	archive      *ArchiveLinker
	translations *cache.Cache
}

func NewService(traktClient *trakt.Client, translator *translate.Client, archive *ArchiveLinker) *Service {
	return &Service{
		trakt:        traktClient,
		translator:   translator,
		archive:      archive,
		translations: cache.New(7*24*time.Hour, time.Hour),
	}
}

func (s *Service) ArchiveURL(mediaType string, tmdbID int) string {
	return s.archive.URL(mediaType, tmdbID)
}

// List renvoie une page de commentaires, toutes langues confondues.
// La première page est précédée des commentaires français les mieux placés, sans doublon :
// un même commentaire peut donc revenir sur une page suivante (dédoublonné côté front).
func (s *Service) List(target Target, sort string, page int) (*Page, error) {
	result := &Page{Enabled: s.trakt.Configured(), CanTranslate: s.translator.Configured(), Page: page, Results: []Comment{}}
	if !result.Enabled {
		return result, nil
	}

	path, err := s.path(target)
	if errors.Is(err, trakt.ErrNotFound) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}

	all, err := s.trakt.GetComments(path, sort, "", page, pageSize)
	if errors.Is(err, trakt.ErrNotFound) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}

	seen := make(map[int]bool)
	add := func(comments []trakt.Comment) {
		for _, c := range comments {
			if !seen[c.ID] {
				seen[c.ID] = true
				result.Results = append(result.Results, toComment(c))
			}
		}
	}
	if page == 1 {
		french, err := s.trakt.GetComments(path, sort, "fr", 1, pageSize)
		if err == nil {
			result.TotalFrench = french.ItemCount
			add(french.Comments)
		} else {
			log.Printf("Commentaires français indisponibles (%s) : %v", path, err)
		}
	}
	add(all.Comments)
	result.Total = all.ItemCount
	result.HasNextPage = page < all.PageCount
	return result, nil
}

func (s *Service) Replies(commentID, page int) (*Page, error) {
	replies, err := s.trakt.GetReplies(commentID, page, repliesPageSize)
	if err != nil {
		return nil, err
	}
	result := &Page{
		Enabled: true, CanTranslate: s.translator.Configured(), Page: page,
		Total: replies.ItemCount, HasNextPage: page < replies.PageCount, Results: []Comment{},
	}
	for _, c := range replies.Comments {
		result.Results = append(result.Results, toComment(c))
	}
	return result, nil
}

// Translate traduit un commentaire en français. On part de son identifiant et non d'un texte libre,
// pour que la route ne serve pas de traducteur ouvert.
func (s *Service) Translate(commentID int) (string, error) {
	if !s.translator.Configured() {
		return "", ErrTranslationDisabled
	}
	key := fmt.Sprint(commentID)
	if cached, found := s.translations.Get(key); found {
		return cached.(string), nil
	}
	comment, err := s.trakt.GetComment(commentID)
	if err != nil {
		return "", err
	}
	text, err := translateKeepingMarks(truncate(comment.Comment), func(texts []string) ([]string, error) {
		return translateKeepingUppercase(texts, func(batch []string) ([]string, error) {
			return s.translator.ToFrench(batch, strings.ToLower(comment.Language))
		})
	})
	if err != nil {
		return "", err
	}
	s.translations.SetDefault(key, text)
	return text, nil
}

func (s *Service) path(target Target) (string, error) {
	id, err := s.trakt.LookupID(target.MediaType, target.TMDBID)
	if err != nil {
		return "", err
	}
	path := fmt.Sprintf("%ss/%d", target.MediaType, id)
	if target.Episode > 0 {
		path += fmt.Sprintf("/seasons/%d/episodes/%d", target.Season, target.Episode)
	}
	return path, nil
}

// Ce qui ne passe pas par le traducteur : balises [spoiler] et emojis (que les modèles suppriment)
var protected = regexp.MustCompile(`(?i)\[/?spoiler\]|[\p{So}\x{200D}\x{FE0F}\x{1F3FB}-\x{1F3FF}]+`)

var hasLetter = regexp.MustCompile(`\p{L}`)

// translateKeepingMarks traduit le texte autour des balises [spoiler] et des emojis, laissés en place :
// un passage masqué doit le rester une fois traduit
func translateKeepingMarks(text string, translate func([]string) ([]string, error)) (string, error) {
	marks := protected.FindAllString(text, -1)
	parts := protected.Split(text, -1)

	var toTranslate []string
	var positions []int
	for i, part := range parts {
		if hasLetter.MatchString(part) {
			toTranslate = append(toTranslate, strings.TrimSpace(part))
			positions = append(positions, i)
		}
	}
	if len(toTranslate) == 0 {
		return text, nil
	}
	translated, err := translate(toTranslate)
	if err != nil {
		return "", err
	}
	for i, position := range positions {
		original := parts[position]
		start := strings.Index(original, toTranslate[i])
		parts[position] = original[:start] + translated[i] + original[start+len(toTranslate[i]):]
	}

	var out strings.Builder
	for i, part := range parts {
		out.WriteString(part)
		if i < len(marks) {
			out.WriteString(marks[i])
		}
	}
	return out.String(), nil
}

func truncate(text string) string {
	if runes := []rune(text); len(runes) > maxTranslateSize {
		return string(runes[:maxTranslateSize]) + "…"
	}
	return text
}

func toComment(c trakt.Comment) Comment {
	comment := Comment{
		ID: c.ID, Text: c.Comment, IsSpoiler: c.Spoiler, IsReview: c.Review,
		Likes: c.Likes, Replies: c.Replies, Language: strings.ToLower(c.Language),
		Rating: c.UserStats.Rating, CreatedAt: c.CreatedAt, Author: Author{Name: c.User.Name},
	}
	if comment.Author.Name == "" {
		comment.Author.Name = c.User.Username
	}
	if c.User.Deleted || comment.Author.Name == "" {
		comment.Author.Name = "Utilisateur supprimé"
	}
	if c.User.Images != nil {
		comment.Author.Avatar = secureURL(c.User.Images.Avatar.Full)
	}
	if c.Gif != nil {
		comment.GifURL = secureURL(c.Gif.URL)
	}
	return comment
}

// secureURL complète les adresses sans protocole renvoyées par Trakt et écarte tout ce qui n'est pas du https
func secureURL(raw string) string {
	raw = strings.TrimPrefix(raw, "//")
	switch {
	case raw == "" || strings.HasPrefix(raw, "https://"):
		return raw
	case strings.HasPrefix(raw, "http://"):
		return "https://" + strings.TrimPrefix(raw, "http://")
	case strings.Contains(raw, ":"):
		return ""
	default:
		return "https://" + raw
	}
}
