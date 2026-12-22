package comments

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Fredray21/my-tvtime/internal/trakt"
	"github.com/Fredray21/my-tvtime/internal/translate"
)

func fakeTrakt(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/search/tmdb/9615", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("trakt-api-key") != "test-id" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		fmt.Fprint(w, `[{"type":"movie","movie":{"ids":{"trakt":42}}}]`)
	})
	mux.HandleFunc("/search/tmdb/1396", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"type":"show","show":{"ids":{"trakt":7}}}]`)
	})
	mux.HandleFunc("/search/tmdb/1", func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `[]`) })
	mux.HandleFunc("/movies/42/comments/likes", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("language") == "fr" {
			w.Header().Set("X-Pagination-Item-Count", "1")
			fmt.Fprint(w, `[{"id":2,"comment":"Génial","language":"fr","user":{"username":"b"}}]`)
			return
		}
		w.Header().Set("X-Pagination-Item-Count", "60")
		w.Header().Set("X-Pagination-Page-Count", "3")
		fmt.Fprint(w, `[{"id":1,"comment":"Great [spoiler]he dies[/spoiler]","spoiler":true,"language":"en","likes":5,
			"gif":{"url":"static.klipy.com/a.gif"},"user_stats":{"rating":9},"user":{"username":"a","images":{"avatar":{"full":"walter.trakt.tv/a.jpg"}}}},
			{"id":2,"comment":"Génial","language":"fr","user":{"username":"b"}}]`)
	})
	mux.HandleFunc("/shows/7/seasons/5/episodes/14/comments/newest", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `[{"id":3,"comment":"Ozymandias","user":{"username":"c"}}]`)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func fakeTranslator(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Q []string }
		json.NewDecoder(r.Body).Decode(&req)
		out := make([]string, len(req.Q))
		for i, q := range req.Q {
			out[i] = "<" + q + ">"
		}
		json.NewEncoder(w).Encode(map[string]any{"translatedText": out})
	}))
	t.Cleanup(server.Close)
	return server
}

func TestListPutsFrenchFirstWithoutDuplicates(t *testing.T) {
	s := NewService(trakt.NewClientWithURL("test-id", fakeTrakt(t).URL), translate.NewClient(""), nil)
	page, err := s.List(Target{MediaType: "movie", TMDBID: 9615}, "likes", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Results) != 2 || page.Results[0].ID != 2 || page.Results[1].ID != 1 {
		t.Fatalf("attendu le français puis l'anglais sans doublon, obtenu %+v", page.Results)
	}
	if page.Total != 60 || page.TotalFrench != 1 || !page.HasNextPage || page.CanTranslate {
		t.Fatalf("totaux ou pagination incorrects : %+v", page)
	}
	english := page.Results[1]
	if !english.IsSpoiler || *english.Rating != 9 || english.GifURL != "https://static.klipy.com/a.gif" || english.Author.Avatar != "https://walter.trakt.tv/a.jpg" {
		t.Fatalf("champs mal convertis : %+v", english)
	}
}

func TestListEpisodeAndUnknownTitle(t *testing.T) {
	s := NewService(trakt.NewClientWithURL("test-id", fakeTrakt(t).URL), translate.NewClient(""), nil)
	page, err := s.List(Target{MediaType: "show", TMDBID: 1396, Season: 5, Episode: 14}, "newest", 1)
	if err != nil || len(page.Results) != 1 || page.Results[0].ID != 3 {
		t.Fatalf("épisode : %+v, %v", page, err)
	}
	page, err = s.List(Target{MediaType: "movie", TMDBID: 1}, "likes", 1)
	if err != nil || !page.Enabled || len(page.Results) != 0 {
		t.Fatalf("un titre inconnu doit donner une liste vide : %+v, %v", page, err)
	}
}

func TestListDisabledWithoutClientID(t *testing.T) {
	page, err := NewService(trakt.NewClient(""), translate.NewClient(""), nil).List(Target{MediaType: "movie", TMDBID: 9615}, "likes", 1)
	if err != nil || page.Enabled {
		t.Fatalf("attendu une section désactivée, obtenu %+v, %v", page, err)
	}
}

func TestTranslateKeepsSpoilerTags(t *testing.T) {
	s := NewService(trakt.NewClientWithURL("test-id", fakeTrakt(t).URL), translate.NewClient(fakeTranslator(t).URL), nil)
	if _, err := s.List(Target{MediaType: "movie", TMDBID: 9615}, "likes", 1); err != nil {
		t.Fatal(err)
	}
	text, err := s.Translate(1)
	if err != nil || text != "<Great> [spoiler]<he dies>[/spoiler]" {
		t.Fatalf("obtenu %q, %v", text, err)
	}
}

func TestTranslateKeepsEmojis(t *testing.T) {
	got, err := translateKeepingMarks("So sad 😭❤️!", func(texts []string) ([]string, error) {
		if len(texts) != 1 || texts[0] != "So sad" {
			t.Fatalf("envoyé au traducteur : %q", texts)
		}
		return []string{"Si triste"}, nil
	})
	if err != nil || got != "Si triste 😭❤️!" {
		t.Fatalf("obtenu %q, %v", got, err)
	}
}

func TestTranslateUsesKnownLanguageThenFallsBack(t *testing.T) {
	var sources []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Source string }
		json.NewDecoder(r.Body).Decode(&req)
		sources = append(sources, req.Source)
		if req.Source == "tr" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"translatedText":["ok"]}`)
	}))
	defer server.Close()
	client := translate.NewClient(server.URL)
	for _, language := range []string{"pt", "tr", ""} {
		if _, err := client.ToFrench([]string{"x"}, language); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Join(sources, ",") != "pt,tr,auto,auto" {
		t.Fatalf("langues demandées : %v", sources)
	}
}

func TestTruncateKeepsWholeCharacters(t *testing.T) {
	if got := truncate(strings.Repeat("é", maxTranslateSize+1)); got != strings.Repeat("é", maxTranslateSize)+"…" {
		t.Fatal("texte mal coupé")
	}
}

func TestSecureURL(t *testing.T) {
	for in, want := range map[string]string{
		"": "", "https://a.b/c": "https://a.b/c", "http://a.b": "https://a.b", "//a.b": "https://a.b",
		"a.b/c.gif": "https://a.b/c.gif", "javascript:alert(1)": "",
	} {
		if got := secureURL(in); got != want {
			t.Errorf("secureURL(%q) = %q, attendu %q", in, got, want)
		}
	}
}
