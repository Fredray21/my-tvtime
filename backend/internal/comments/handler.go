package comments

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/Fredray21/my-tvtime/internal/trakt"
	"github.com/gin-gonic/gin"
)

var allowedSorts = map[string]bool{"likes": true, "newest": true}

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// HandleList : GET /movies/:id/comments, /tvs/:id/comments et /tvs/:id/season/:season/episode/:episode/comments
// (?sort=likes|newest&page=1)
func (h *Handler) HandleList(mediaType string) gin.HandlerFunc {
	return func(c *gin.Context) {
		target := Target{MediaType: mediaType}
		var err error
		if target.TMDBID, err = strconv.Atoi(c.Param("id")); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ID invalide"})
			return
		}
		if c.Param("episode") != "" {
			var seasonErr, episodeErr error
			target.Season, seasonErr = strconv.Atoi(c.Param("season"))
			target.Episode, episodeErr = strconv.Atoi(c.Param("episode"))
			if seasonErr != nil || episodeErr != nil || target.Season < 0 || target.Episode < 1 {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Épisode invalide"})
				return
			}
		}
		sort := c.DefaultQuery("sort", "likes")
		if !allowedSorts[sort] {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Tri invalide"})
			return
		}

		result, err := h.service.List(target, sort, pageParam(c))
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// HandleArchiveLink : GET /movies/:id/tvtime-archive et /tvs/:id/tvtime-archive
func (h *Handler) HandleArchiveLink(mediaType string) gin.HandlerFunc {
	return func(c *gin.Context) {
		tmdbID, err := strconv.Atoi(c.Param("id"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ID invalide"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"url": h.service.ArchiveURL(mediaType, tmdbID)})
	}
}

// GET /comments/:id/replies
func (h *Handler) HandleReplies(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID invalide"})
		return
	}
	result, err := h.service.Replies(id, pageParam(c))
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// GET /comments/:id/translation
func (h *Handler) HandleTranslate(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID invalide"})
		return
	}
	text, err := h.service.Translate(id)
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"text": text})
}

func pageParam(c *gin.Context) int {
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil || page < 1 {
		return 1
	}
	return page
}

func fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, trakt.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "Commentaire introuvable"})
	case errors.Is(err, ErrTranslationDisabled):
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Traduction non configurée"})
	default:
		log.Printf("Erreur commentaires : %v", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Commentaires indisponibles pour le moment"})
	}
}
