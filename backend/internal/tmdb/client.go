package tmdb

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/patrickmn/go-cache"
)

// Client structure notre client HTTP pour TMDB
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
	memCache   *cache.Cache
}

// NewClient initialise le client avec la clé d'API passée depuis main.go
func NewClient(apiKey string) *Client {
	customTransport := &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 50,
		IdleConnTimeout:     90 * time.Second,
	}

	tmdbCache := cache.New(24*time.Hour, 1*time.Hour)

	return &Client{
		apiKey:  apiKey,
		baseURL: "https://api.themoviedb.org/3",
		httpClient: &http.Client{
			Transport: customTransport,
			Timeout:   10 * time.Second,
		},
		memCache: tmdbCache,
	}
}

// SearchMulti interroge l'endpoint multi de TMDB (Films, Séries, Acteurs mélangés)
func (c *Client) SearchMulti(query string) ([]byte, error) {
	encodedQuery := url.QueryEscape(query)
	reqURL := fmt.Sprintf("%s/search/multi?api_key=%s&query=%s&language=fr-FR&include_adult=false", c.baseURL, c.apiKey, encodedQuery)

	return c.get(reqURL)
}

// SearchPaged interroge un endpoint spécifique (movie, tv, person) avec pagination
func (c *Client) SearchPaged(searchType string, query string, page int) ([]byte, error) {
	encodedQuery := url.QueryEscape(query)
	reqURL := fmt.Sprintf("%s/search/%s?api_key=%s&query=%s&language=fr-FR&page=%d&include_adult=false", c.baseURL, searchType, c.apiKey, encodedQuery, page)
	return c.get(reqURL)
}

func (c *Client) SearchMovie(title string) ([]byte, error) {
	encodedQuery := url.QueryEscape(title)
	reqURL := fmt.Sprintf("%s/search/movie?api_key=%s&query=%s", c.baseURL, c.apiKey, encodedQuery)
	return c.get(reqURL)
}

func (c *Client) SearchTVShow(title string) ([]byte, error) {
	encodedQuery := url.QueryEscape(title)
	reqURL := fmt.Sprintf("%s/search/tv?api_key=%s&query=%s", c.baseURL, c.apiKey, encodedQuery)
	return c.get(reqURL)
}

// GetMovieDetails récupère les infos complètes d'un film (synopsis, note, poster...)
func (c *Client) GetMovieDetails(tmdbMovieID int) ([]byte, error) {
	reqURL := fmt.Sprintf("%s/movie/%d?api_key=%s&language=fr-FR&include_video_language=fr,en&append_to_response=videos,watch/providers", c.baseURL, tmdbMovieID, c.apiKey)
	return c.get(reqURL)
}

func (c *Client) GetSimilarMovie(movieID int) ([]byte, error) {
	reqURL := fmt.Sprintf("%s/movie/%d/similar?api_key=%s&language=fr-FR", c.baseURL, movieID, c.apiKey)
	return c.get(reqURL)
}

// GetSeriesTotalEpisodes interroge TMDB pour récupérer le nombre total d'épisodes d'une série
func (c *Client) GetSeriesTotalEpisodes(ctx context.Context, tmdbSeriesID int) ([]byte, error) {
	reqURL := fmt.Sprintf("%s/tv/%d?api_key=%s&language=fr-FR", c.baseURL, tmdbSeriesID, c.apiKey)
	return c.get(reqURL)
}

// GetSeriesDetails renvoie le JSON brut des détails d'une série
func (c *Client) GetSeriesDetails(seriesID int) ([]byte, error) {
	reqURL := fmt.Sprintf("%s/tv/%d?api_key=%s&language=fr-FR&include_video_language=fr,en&append_to_response=videos,watch/providers", c.baseURL, seriesID, c.apiKey)
	return c.get(reqURL)
}

// GetSeasonDetails renvoie le JSON brut d'une saison
func (c *Client) GetSeasonDetails(seriesID int, seasonNumber int) ([]byte, error) {
	reqURL := fmt.Sprintf("%s/tv/%d/season/%d?api_key=%s&language=fr-FR", c.baseURL, seriesID, seasonNumber, c.apiKey)
	return c.get(reqURL)
}

// GetSimilarSeries récupère les séries similaires depuis TMDB (JSON brut)
func (c *Client) GetSimilarSeries(seriesID int) ([]byte, error) {
	url := fmt.Sprintf("%s/tv/%d/similar?api_key=%s&language=fr-FR", c.baseURL, seriesID, c.apiKey)
	return c.get(url)
}

func (c *Client) GetEpisodeDetails(seriesID int, seasonNumber int, episodeNumber int) ([]byte, error) {
	url := fmt.Sprintf("%s/tv/%d/season/%d/episode/%d?api_key=%s&language=fr-FR", c.baseURL, seriesID, seasonNumber, episodeNumber, c.apiKey)
	return c.get(url)
}

func (c *Client) GetTMDBIDFromTVDB(tvdbID int) ([]byte, error) {
	url := fmt.Sprintf("%s/find/%d?api_key=%s&external_source=tvdb_id", c.baseURL, tvdbID, c.apiKey)
	return c.get(url)
}

// GetSeriesExternalIDs récupère les identifiants d'une série chez les autres services (TVDB, IMDb...)
func (c *Client) GetSeriesExternalIDs(seriesID int) ([]byte, error) {
	url := fmt.Sprintf("%s/tv/%d/external_ids?api_key=%s", c.baseURL, seriesID, c.apiKey)
	return c.get(url)
}

func (c *Client) GetCredits(tmdbID int, mediaType string) ([]byte, error) {
	url := fmt.Sprintf("%s/%s/%d/credits?api_key=%s&language=fr-FR", c.baseURL, mediaType, tmdbID, c.apiKey)
	return c.get(url)
}

// GetPersonDetails récupère la fiche d'une personne + sa filmographie complète (films & séries) en un seul appel
func (c *Client) GetPersonDetails(personID int, language string) ([]byte, error) {
	url := fmt.Sprintf("%s/person/%d?api_key=%s&language=%s&append_to_response=combined_credits,external_ids", c.baseURL, personID, c.apiKey, language)
	return c.get(url)
}

// GetWatchProviders récupère les plateformes (streaming, location, achat) d'un film ou d'une série, tous pays confondus
func (c *Client) GetWatchProviders(mediaType string, tmdbID int) ([]byte, error) {
	url := fmt.Sprintf("%s/%s/%d/watch/providers?api_key=%s", c.baseURL, mediaType, tmdbID, c.apiKey)
	return c.get(url)
}

// GetProviderCatalog liste les plateformes proposant des films (ou des séries) dans un pays
func (c *Client) GetProviderCatalog(mediaType string, region string) ([]byte, error) {
	url := fmt.Sprintf("%s/watch/providers/%s?api_key=%s&language=fr-FR&watch_region=%s", c.baseURL, mediaType, c.apiKey, region)
	return c.get(url)
}

// GetCollection récupère une saga (collection TMDB) et la liste de ses films
func (c *Client) GetCollection(collectionID int) ([]byte, error) {
	url := fmt.Sprintf("%s/collection/%d?api_key=%s&language=fr-FR", c.baseURL, collectionID, c.apiKey)
	return c.get(url)
}

// GetMovieReleaseDates récupère les dates de sortie par pays (cinéma, VOD...) d'un film
func (c *Client) GetMovieReleaseDates(tmdbMovieID int) ([]byte, error) {
	url := fmt.Sprintf("%s/movie/%d/release_dates?api_key=%s", c.baseURL, tmdbMovieID, c.apiKey)
	return c.get(url)
}

// GetList récupère une liste de découverte TMDB paginée (ex : "trending/movie/week", "movie/now_playing").
// extraQuery permet d'ajouter des paramètres (ex : "region=FR").
func (c *Client) GetList(path string, extraQuery string, page int) ([]byte, error) {
	reqURL := fmt.Sprintf("%s/%s?api_key=%s&language=fr-FR&page=%d", c.baseURL, path, c.apiKey, page)
	if extraQuery != "" {
		reqURL += "&" + extraQuery
	}
	return c.get(reqURL)
}

func (c *Client) get(reqURL string) ([]byte, error) {
	if cachedData, found := c.memCache.Get(reqURL); found {
		return cachedData.([]byte), nil // Trouvé ! On renvoie instantanément
	}

	resp, err := c.httpClient.Get(reqURL)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tmdb returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	c.memCache.Set(reqURL, body, cache.DefaultExpiration)

	return body, nil
}
