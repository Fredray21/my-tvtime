package main

import (
	"context"
	"log"
	"os"

	"github.com/Fredray21/my-tvtime/database"
	"github.com/Fredray21/my-tvtime/internal/backup"
	"github.com/Fredray21/my-tvtime/internal/calendar"
	"github.com/Fredray21/my-tvtime/internal/comments"
	"github.com/Fredray21/my-tvtime/internal/importservice"
	"github.com/Fredray21/my-tvtime/internal/middleware"
	"github.com/Fredray21/my-tvtime/internal/movie"
	"github.com/Fredray21/my-tvtime/internal/notification"
	"github.com/Fredray21/my-tvtime/internal/person"
	"github.com/Fredray21/my-tvtime/internal/providers"
	"github.com/Fredray21/my-tvtime/internal/saga"
	"github.com/Fredray21/my-tvtime/internal/discover"
	"github.com/Fredray21/my-tvtime/internal/search"
	"github.com/Fredray21/my-tvtime/internal/tmdb"
	"github.com/Fredray21/my-tvtime/internal/trakt"
	"github.com/Fredray21/my-tvtime/internal/translate"
	"github.com/Fredray21/my-tvtime/internal/tv"
	"github.com/Fredray21/my-tvtime/internal/user"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func main() {
	dbHost := getEnv("DB_HOST", "localhost")
	dbUser := getEnv("DB_USER", "your_user_here")
	dbPassword := getEnv("DB_PASSWORD", "your_super_secret_password_here")
	dbName := getEnv("DB_NAME", "mytvtime_db")
	apiPort := getEnv("API_PORT", "8080")
	FRONTEND_URL := getEnv("FRONTEND_URL", "http://localhost:3000")

	if os.Getenv("GIN_MODE") == "release" {
		gin.SetMode(gin.ReleaseMode)
	}

	db, err := database.ConnectAndMigrate(dbHost, dbUser, dbPassword, dbName)
	if err != nil {
		log.Fatalf("Critical error during database initialization: %v", err)
	}
	defer db.Close()

	tmdbClient := tmdb.NewClient(os.Getenv("TMDB_API_KEY"))

	userRepo := user.NewRepository(db)
	movieRepo := movie.NewRepository(db)
	tvRepo := tv.NewRepository(db)

	movieService := movie.NewService(movieRepo, tmdbClient)
	tvService := tv.NewService(tvRepo, tmdbClient)
	userService := user.NewService(userRepo, tmdbClient, movieService, tvService, movieRepo, tvRepo)
	searchService := search.NewService(tmdbClient, movieService, tvService)
	personService := person.NewService(tmdbClient, movieService, tvService)

	movieHandler := movie.NewHandler(movieService)
	tvHandler := tv.NewHandler(tvService)
	userHandler := user.NewHandler(userService)
	searchHandler := search.NewHandler(searchService)
	personHandler := person.NewHandler(personService)
	providersService := providers.NewService(providers.NewRepository(db), tmdbClient)
	providersHandler := providers.NewHandler(tmdbClient, providersService)
	discoverHandler := discover.NewHandler(discover.NewService(tmdbClient, movieService, tvService, providersService))
	calendarService := calendar.NewService(calendar.NewRepository(db), tmdbClient)
	calendarHandler := calendar.NewHandler(calendarService)

	// Notifications push : désactivées tant que les clés VAPID ne sont pas fournies
	notificationService := notification.NewService(
		notification.NewRepository(db),
		calendarService,
		os.Getenv("VAPID_PUBLIC_KEY"),
		os.Getenv("VAPID_PRIVATE_KEY"),
		getEnv("VAPID_SUBJECT", FRONTEND_URL),
	)
	notificationHandler := notification.NewHandler(notificationService)
	go notificationService.RunScheduler(context.Background())
	sagaHandler := saga.NewHandler(saga.NewService(db, tmdbClient, movieService))

	// Commentaires (lecture seule) : masqués sans TRAKT_CLIENT_ID, non traduits sans LIBRETRANSLATE_URL
	commentsHandler := comments.NewHandler(comments.NewService(
		trakt.NewClient(os.Getenv("TRAKT_CLIENT_ID")),
		translate.NewClient(os.Getenv("LIBRETRANSLATE_URL")),
		comments.NewArchiveLinker(tmdbClient),
	))

	taskManager := importservice.NewTaskManager()
	tvTimeImporter := importservice.NewTVTimeImporter(tmdbClient, taskManager)
	importHandler := importservice.NewImportHandler(tvTimeImporter, taskManager, movieService, tvService)
	backupHandler := backup.NewHandler(backup.NewService(db, tmdbClient))

	r := gin.Default()

	// Global Middleware (CORS, Recovery, Logger)
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{FRONTEND_URL},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		AllowCredentials: true,
	}))

	r.Use(gin.Recovery())

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "UP"})
	})

	api := r.Group("/api/v1")
	api.Use(middleware.ClerkAuthMiddleware(userRepo)) // middleware.DummyAuthMiddleware(userRepo) | middleware.ClerkAuthMiddleware(userRepo)
	{
		// Movie
		movieRoutes := api.Group("/movies")
		{
			movieRoutes.POST("/status", movieHandler.HandleUpdateStatus)
			movieRoutes.DELETE("/:id", movieHandler.HandleRemove)
			movieRoutes.GET("/favorites", movieHandler.HandleGetFavorites)
			movieRoutes.GET("/:id", movieHandler.HandleGetDetails)
			movieRoutes.GET("/watchlist", movieHandler.HandleGetWatchlist)
			movieRoutes.GET("/:id/similar", movieHandler.HandleGetSimilarMovies)
			movieRoutes.GET("/upcoming", movieHandler.HandleGetUpcomingMovies)
			movieRoutes.GET("/:id/credits", movieHandler.HandlerGetMovieCredits)
			movieRoutes.GET("/:id/providers", providersHandler.HandleGetProviders("movie"))
			movieRoutes.PUT("/:id/rating", movieHandler.HandleSetRating)
			movieRoutes.GET("/:id/comments", commentsHandler.HandleList("movie"))
			movieRoutes.GET("/:id/tvtime-archive", commentsHandler.HandleArchiveLink("movie"))
		}

		tvRoutes := api.Group("/tvs")
		{
			// Global Série
			tvRoutes.POST("/status", tvHandler.HandlerUpdateStatus) // Ajouter à la watchlist / Favori
			tvRoutes.DELETE("/:id", tvHandler.HandlerRemoveSeries)  // Tout supprimer
			tvRoutes.GET("/watchlist", tvHandler.HandlerGetWatchlist)
			tvRoutes.GET("/favorites", tvHandler.HandlerGetFavorites)
			tvRoutes.GET("/:id", tvHandler.HandlerGetDetails)
			tvRoutes.GET("/:id/similar", tvHandler.HandlerGetSimilarSeries)
			tvRoutes.GET("/upcoming", tvHandler.HandlerGetUpcomingSeries)
			tvRoutes.GET("/:id/credits", tvHandler.HandlerGetSerieCredits)
			tvRoutes.PUT("/:id/notifications", tvHandler.HandlerSetNotifications)
			tvRoutes.GET("/:id/providers", providersHandler.HandleGetProviders("tv"))
			tvRoutes.PUT("/:id/rating", tvHandler.HandlerSetRating)
			tvRoutes.GET("/:id/comments", commentsHandler.HandleList("show"))
			tvRoutes.GET("/:id/tvtime-archive", commentsHandler.HandleArchiveLink("show"))


			// Épisodes et Saisons
			tvRoutes.POST("/watch", tvHandler.HandlerWatchEpisode)
			tvRoutes.DELETE("/:id/season/:season/episode/:episode", tvHandler.HandlerRemoveEpisode)
			tvRoutes.GET("/:id/season/:season", tvHandler.HandlerGetSeasonDetails)
			tvRoutes.PUT("/:id/season/:season/episode/:episode/decrement", tvHandler.HandlerDecrementEpisode)
			tvRoutes.POST("/watchAll", tvHandler.HandlerWatchAllEpisodesInSeason)
			tvRoutes.GET("/:id/season/:season/episode/:episode/comments", commentsHandler.HandleList("show"))
		}

		// Commentaires : réponses et traduction en français
		api.GET("/comments/:id/replies", commentsHandler.HandleReplies)
		api.GET("/comments/:id/translation", commentsHandler.HandleTranslate)

		// Search
		api.GET("/search/multi", searchHandler.HandleMultiSearch)
		api.GET("/search/:type", searchHandler.HandlePagedSearch)

		// Découverte (tendances, au cinéma, populaires...)
		api.GET("/discover/:type/:list", discoverHandler.HandleGetList)

		// Sagas (collections TMDB)
		api.GET("/sagas/:id", sagaHandler.HandleGetSaga)
		api.GET("/user/sagas", sagaHandler.HandleGetUserSagas)

		// Notifications push
		api.GET("/push/config", notificationHandler.HandleGetConfig)
		api.POST("/push/subscribe", notificationHandler.HandleSubscribe)
		api.POST("/push/unsubscribe", notificationHandler.HandleUnsubscribe)
		api.POST("/push/test", notificationHandler.HandleTest)

		// Mes plateformes (abonnements streaming)
		api.GET("/providers/catalog", providersHandler.HandleGetCatalog)
		api.GET("/user/providers", providersHandler.HandleGetUserProviders)
		api.PUT("/user/providers", providersHandler.HandleSetUserProviders)

		// Person
		api.GET("/persons/:id", personHandler.HandleGetDetails)

		// User
		api.GET("/user/stats", userHandler.HandleGetUserStats)
		api.GET("/user/movies/latest", userHandler.HandleGetLatestMovies)
		api.GET("/user/tvs/latest", userHandler.HandleGetLatestTV)
		api.GET("/user/wrapped", userHandler.HandleGetWrapped)
		api.GET("/user/calendar", calendarHandler.HandleGetCalendar)

		// Import
		api.POST("/import/tvtime/upload", importHandler.HandleUploadTVTime)
		api.GET("/import/tvtime/status/:taskID", importHandler.HandleGetStatus)
		api.POST("/import/tvtime/confirm", importHandler.HandleConfirmImport)

		// Sauvegarde : export / import au format My TvTime
		api.GET("/user/export", backupHandler.HandleExport)
		api.POST("/import/backup", backupHandler.HandleImport)
	}

	// Start Server
	log.Printf("Starting my-tvtime API server on port %s...", apiPort)
	if err := r.Run(":" + apiPort); err != nil {
		log.Fatalf("Failed to run server: %v", err)
	}
}

// Simple helper to read environment variables with a fallback default value
func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}
