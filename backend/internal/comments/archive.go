package comments

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/patrickmn/go-cache"
)

const archiveURL = "https://tvtime-archive.com"

// ArchiveLinker construit le lien vers la page d'un titre sur l'archive communautaire de TV Time.
// On ne fait que pointer vers le site : ses conditions interdisent d'en récupérer les commentaires.
type ArchiveLinker struct {
	tmdb        tmdbFinder
	wikidataURL string
	httpClient  *http.Client
	memCache    *cache.Cache
}

type tmdbFinder interface {
	GetSeriesExternalIDs(seriesID int) ([]byte, error)
}

func NewArchiveLinker(tmdb tmdbFinder) *ArchiveLinker {
	return &ArchiveLinker{
		tmdb:        tmdb,
		wikidataURL: "https://query.wikidata.org/sparql",
		httpClient:  &http.Client{Timeout: 5 * time.Second},
		memCache:    cache.New(7*24*time.Hour, time.Hour),
	}
}

// URL renvoie "" si le titre n'a pas d'identifiant TVDB connu
func (a *ArchiveLinker) URL(mediaType string, tmdbID int) string {
	key := fmt.Sprintf("%s:%d", mediaType, tmdbID)
	if cached, found := a.memCache.Get(key); found {
		return cached.(string)
	}

	var tvdbID string
	var err error
	if mediaType == "movie" {
		tvdbID, err = a.movieTVDBID(tmdbID)
	} else {
		tvdbID, err = a.seriesTVDBID(tmdbID)
	}
	if err != nil {
		return "" // panne passagère : on réessaiera à la prochaine ouverture
	}

	link := ""
	if tvdbID != "" {
		path := "show"
		if mediaType == "movie" {
			path = "movie"
		}
		link = fmt.Sprintf("%s/%s/%s", archiveURL, path, url.PathEscape(tvdbID))
	}
	a.memCache.SetDefault(key, link)
	return link
}

func (a *ArchiveLinker) seriesTVDBID(tmdbID int) (string, error) {
	body, err := a.tmdb.GetSeriesExternalIDs(tmdbID)
	if err != nil {
		return "", err
	}
	var ids struct {
		TVDB int `json:"tvdb_id"`
	}
	if err := json.Unmarshal(body, &ids); err != nil || ids.TVDB == 0 {
		return "", err
	}
	return fmt.Sprint(ids.TVDB), nil
}

// TMDB ne fournit pas l'identifiant TVDB des films : on passe par Wikidata (P4947 = TMDB, P12196 = TVDB)
func (a *ArchiveLinker) movieTVDBID(tmdbID int) (string, error) {
	query := url.Values{}
	query.Set("format", "json")
	query.Set("query", fmt.Sprintf(`SELECT ?tvdb WHERE { ?m wdt:P4947 "%d"; wdt:P12196 ?tvdb. } LIMIT 1`, tmdbID))

	req, err := http.NewRequest(http.MethodGet, a.wikidataURL+"?"+query.Encode(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "movie-id-mapper/1.0")
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("wikidata a répondu %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var data struct {
		Results struct {
			Bindings []struct {
				TVDB struct {
					Value string `json:"value"`
				} `json:"tvdb"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &data); err != nil {
		return "", err
	}
	if len(data.Results.Bindings) == 0 {
		return "", nil
	}
	return data.Results.Bindings[0].TVDB.Value, nil
}
