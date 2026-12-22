package trakt

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/patrickmn/go-cache"
)

const defaultBaseURL = "https://api.trakt.tv"

var ErrNotFound = errors.New("introuvable sur Trakt")

// Client HTTP en lecture seule pour Trakt (un Client ID suffit, pas de compte utilisateur)
type Client struct {
	clientID   string
	baseURL    string
	httpClient *http.Client
	memCache   *cache.Cache
}

func NewClient(clientID string) *Client {
	return &Client{
		clientID:   clientID,
		baseURL:    defaultBaseURL,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		memCache:   cache.New(30*time.Minute, 10*time.Minute),
	}
}

// Configured : sans Client ID, la section commentaires est simplement masquée
func (c *Client) Configured() bool { return c.clientID != "" }

type Gif struct {
	URL string `json:"url"`
}

type User struct {
	Username string `json:"username"`
	Name     string `json:"name"`
	Deleted  bool   `json:"deleted"`
	Images   *struct {
		Avatar struct {
			Full string `json:"full"`
		} `json:"avatar"`
	} `json:"images"`
}

type Comment struct {
	ID        int       `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	Comment   string    `json:"comment"`
	Gif       *Gif      `json:"gif"`
	Spoiler   bool      `json:"spoiler"`
	Review    bool      `json:"review"`
	Replies   int       `json:"replies"`
	Likes     int       `json:"likes"`
	Language  string    `json:"language"`
	UserStats struct {
		Rating *int `json:"rating"`
	} `json:"user_stats"`
	User User `json:"user"`
}

// Page de commentaires avec la pagination renvoyée par Trakt dans les en-têtes
type Page struct {
	Comments  []Comment
	PageCount int
	ItemCount int
}

// LookupID traduit un identifiant TMDB en identifiant Trakt (mediaType : "movie" ou "show")
func (c *Client) LookupID(mediaType string, tmdbID int) (int, error) {
	key := fmt.Sprintf("lookup:%s:%d", mediaType, tmdbID)
	if cached, found := c.memCache.Get(key); found {
		if id := cached.(int); id != 0 {
			return id, nil
		}
		return 0, ErrNotFound
	}

	body, _, err := c.get(fmt.Sprintf("/search/tmdb/%d?type=%s", tmdbID, mediaType))
	if err != nil && !errors.Is(err, ErrNotFound) {
		return 0, err
	}

	type item struct {
		IDs struct {
			Trakt int `json:"trakt"`
		} `json:"ids"`
	}
	var results []struct {
		Type  string `json:"type"`
		Movie *item  `json:"movie"`
		Show  *item  `json:"show"`
	}
	if err == nil {
		if err := json.Unmarshal(body, &results); err != nil {
			return 0, fmt.Errorf("réponse Trakt invalide : %w", err)
		}
	}

	id := 0
	for _, r := range results {
		if r.Type != mediaType {
			continue
		}
		if r.Movie != nil {
			id = r.Movie.IDs.Trakt
		} else if r.Show != nil {
			id = r.Show.IDs.Trakt
		}
		break
	}
	if id == 0 {
		c.memCache.Set(key, 0, 6*time.Hour) // titre peut-être ajouté plus tard
		return 0, ErrNotFound
	}
	c.memCache.Set(key, id, 7*24*time.Hour)
	return id, nil
}

// GetComments lit une page de commentaires. path : "movies/12", "shows/12" ou "shows/12/seasons/1/episodes/2".
// language vide = toutes les langues.
func (c *Client) GetComments(path, sort, language string, page, limit int) (*Page, error) {
	query := url.Values{}
	query.Set("page", strconv.Itoa(page))
	query.Set("limit", strconv.Itoa(limit))
	query.Set("extended", "images")
	if language != "" {
		query.Set("language", language)
	}
	return c.getPage(fmt.Sprintf("/%s/comments/%s?%s", path, sort, query.Encode()))
}

func (c *Client) GetReplies(commentID, page, limit int) (*Page, error) {
	return c.getPage(fmt.Sprintf("/comments/%d/replies?page=%d&limit=%d&extended=images", commentID, page, limit))
}

func (c *Client) GetComment(commentID int) (*Comment, error) {
	if cached, found := c.memCache.Get(commentKey(commentID)); found {
		comment := cached.(Comment)
		return &comment, nil
	}
	body, _, err := c.get(fmt.Sprintf("/comments/%d", commentID))
	if err != nil {
		return nil, err
	}
	var comment Comment
	if err := json.Unmarshal(body, &comment); err != nil {
		return nil, fmt.Errorf("réponse Trakt invalide : %w", err)
	}
	return &comment, nil
}

func (c *Client) getPage(path string) (*Page, error) {
	if cached, found := c.memCache.Get(path); found {
		return cached.(*Page), nil
	}
	body, header, err := c.get(path)
	if err != nil {
		return nil, err
	}
	page := &Page{Comments: []Comment{}}
	if err := json.Unmarshal(body, &page.Comments); err != nil {
		return nil, fmt.Errorf("réponse Trakt invalide : %w", err)
	}
	page.PageCount, _ = strconv.Atoi(header.Get("X-Pagination-Page-Count"))
	page.ItemCount, _ = strconv.Atoi(header.Get("X-Pagination-Item-Count"))

	c.memCache.SetDefault(path, page)
	// Gardés à l'unité : traduire un commentaire affiché ne refait pas d'appel à Trakt
	for _, comment := range page.Comments {
		c.memCache.SetDefault(commentKey(comment.ID), comment)
	}
	return page, nil
}

func commentKey(id int) string { return fmt.Sprintf("comment:%d", id) }

func (c *Client) get(path string) ([]byte, http.Header, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "my-tvtime/1.0")
	req.Header.Set("trakt-api-version", "2")
	req.Header.Set("trakt-api-key", c.clientID)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("trakt a répondu %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	return body, resp.Header, err
}
