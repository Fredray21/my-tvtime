package translate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Client pour LibreTranslate, hébergé à côté de l'API : aucun texte ne part chez un tiers
type Client struct {
	baseURL    string
	httpClient *http.Client
	slots      chan struct{} // le service n'a qu'un processus : une demande à la fois, les autres attendent ici
}

func NewClient(baseURL string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 60 * time.Second},
		slots:      make(chan struct{}, 1),
	}
}

func (c *Client) Configured() bool { return c.baseURL != "" }

// errBadRequest : typiquement une langue source que le service n'a pas chargée
var errBadRequest = errors.New("requête refusée par libretranslate")

// ToFrench traduit plusieurs morceaux de texte d'un coup, dans le même ordre.
// source est la langue connue du texte : la détection automatique se trompe souvent sur les textes courts,
// elle ne sert que si la langue est inconnue ou non prise en charge.
func (c *Client) ToFrench(texts []string, source string) ([]string, error) {
	if source == "" {
		return c.translate(texts, "auto")
	}
	translated, err := c.translate(texts, source)
	if errors.Is(err, errBadRequest) {
		return c.translate(texts, "auto")
	}
	return translated, err
}

func (c *Client) translate(texts []string, source string) ([]string, error) {
	c.slots <- struct{}{}
	defer func() { <-c.slots }()

	payload, err := json.Marshal(map[string]any{
		"q": texts, "source": source, "target": "fr", "format": "text",
	})
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Post(c.baseURL+"/translate", "application/json", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusBadRequest {
		return nil, errBadRequest
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("libretranslate a répondu %d", resp.StatusCode)
	}

	var result struct {
		TranslatedText []string `json:"translatedText"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("réponse libretranslate invalide : %w", err)
	}
	if len(result.TranslatedText) != len(texts) {
		return nil, fmt.Errorf("libretranslate : %d textes attendus, %d reçus", len(texts), len(result.TranslatedText))
	}
	return result.TranslatedText, nil
}
