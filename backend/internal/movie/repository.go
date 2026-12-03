package movie

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// 1. UPSERT : Ajoute ou met à jour le statut d'un film (Watchlist, Vu, Favori...)
// Grâce à ON CONFLICT, on gère la création et la modification au même endroit.
// L'historique des visionnages (movie_watches) est synchronisé dans la même transaction.
func (r *Repository) SaveMovieStatus(userID string, tmdbMovieID int, status string, isFavorite bool, rewatchCount int, watchedAt time.Time) error {
	if watchedAt.IsZero() {
		watchedAt = time.Now()
	}

	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Nombre de vues avant la mise à jour (0 si le film n'était pas vu ou pas dans la liste)
	var prevStatus string
	var prevRewatch int
	err = tx.QueryRow(`SELECT status, COALESCE(rewatch_count, 0) FROM user_movies WHERE user_id = $1 AND tmdb_movie_id = $2 FOR UPDATE`,
		userID, tmdbMovieID).Scan(&prevStatus, &prevRewatch)
	if err != nil && err != sql.ErrNoRows {
		return err
	}

	query := `
		INSERT INTO user_movies (user_id, tmdb_movie_id, status, is_favorite, rewatch_count, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (user_id, tmdb_movie_id)
		DO UPDATE SET 
			status = EXCLUDED.status,
			is_favorite = EXCLUDED.is_favorite,
			rewatch_count = EXCLUDED.rewatch_count,
			updated_at = EXCLUDED.updated_at,
			created_at = CASE 
                WHEN user_movies.status != 'watched' AND EXCLUDED.status = 'watched' THEN EXCLUDED.updated_at
                ELSE user_movies.created_at
			END
		RETURNING id;
	`
	var userMovieID string
	if err := tx.QueryRow(query, userID, tmdbMovieID, status, isFavorite, rewatchCount, watchedAt, watchedAt).Scan(&userMovieID); err != nil {
		return err
	}

	if err := syncMovieWatches(tx, userMovieID, watchCount(prevStatus, prevRewatch), watchCount(status, rewatchCount), watchedAt); err != nil {
		return err
	}
	return tx.Commit()
}

// watchCount : nombre total de vues d'un film (1ère vue + revisionnages)
func watchCount(status string, rewatchCount int) int {
	if status != "watched" {
		return 0
	}
	return 1 + rewatchCount
}

// syncMovieWatches ajuste l'historique des visionnages pour passer de prev à next vues.
// Les vues ajoutées d'un coup (import) n'ont qu'une date connue : la 1ère est datée, les autres restent sans date.
// Les vues retirées sont les plus récentes, en gardant la 1ère vue tant que le film reste vu.
func syncMovieWatches(tx *sql.Tx, userMovieID string, prev, next int, watchedAt time.Time) error {
	switch {
	case next > prev:
		for i := 0; i < next-prev; i++ {
			var at interface{}
			if i == 0 {
				at = watchedAt
			}
			if _, err := tx.Exec(`INSERT INTO movie_watches (user_movie_id, watched_at) VALUES ($1, $2)`, userMovieID, at); err != nil {
				return err
			}
		}
	case next == 0:
		_, err := tx.Exec(`DELETE FROM movie_watches WHERE user_movie_id = $1`, userMovieID)
		return err
	case next < prev:
		_, err := tx.Exec(`
			DELETE FROM movie_watches WHERE id IN (
				SELECT id FROM movie_watches
				WHERE user_movie_id = $1
				  AND id <> (SELECT id FROM movie_watches WHERE user_movie_id = $1 ORDER BY watched_at ASC NULLS LAST, id LIMIT 1)
				ORDER BY watched_at DESC NULLS LAST, id DESC
				LIMIT $2
			)`, userMovieID, prev-next)
		return err
	}
	return nil
}

// Complète l'historique des visionnages d'un utilisateur pour qu'il corresponde à user_movies
// (après une restauration de sauvegarde) : 1ère vue datée à la date d'ajout, revisionnages manquants sans date.
const (
	FillFirstWatchesSQL = `
		INSERT INTO movie_watches (user_movie_id, watched_at)
		SELECT um.id, um.created_at FROM user_movies um
		WHERE um.user_id = $1 AND um.status = 'watched'
		  AND NOT EXISTS (SELECT 1 FROM movie_watches w WHERE w.user_movie_id = um.id)`
	FillMissingRewatchesSQL = `
		INSERT INTO movie_watches (user_movie_id, watched_at)
		SELECT um.id, NULL FROM user_movies um
		CROSS JOIN LATERAL generate_series(1, 1 + um.rewatch_count - (SELECT COUNT(*) FROM movie_watches w WHERE w.user_movie_id = um.id))
		WHERE um.user_id = $1 AND um.status = 'watched'`
)

// 2. READ : Récupère le statut d'un film spécifique pour un utilisateur donné
func (r *Repository) GetMovieStatus(userID string, tmdbMovieID int) (*MovieRecord, error) {
	query := `
		SELECT id, user_id, tmdb_movie_id, status, is_favorite, rewatch_count, user_rating, created_at, updated_at
		FROM user_movies
		WHERE user_id = $1 AND tmdb_movie_id = $2
	`
	var movie MovieRecord
	var rating sql.NullInt64
	err := r.db.QueryRow(query, userID, tmdbMovieID).Scan(
		&movie.ID, &movie.UserID, &movie.TMDBMovieID,
		&movie.Status, &movie.IsFavorite, &movie.RewatchCount, &rating, &movie.CreatedAt, &movie.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		// Le film n'est pas encore dans la liste de l'utilisateur, ce n'est pas une erreur critique
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	movie.UserRating = nullIntPtr(rating)

	return &movie, nil
}

// ErrNotTracked : le film n'est pas (ou plus) dans la liste de l'utilisateur
var ErrNotTracked = errors.New("film absent de ta liste")

// SetMovieRating : note perso (nil pour l'effacer). Le film doit être dans la liste de l'utilisateur.
func (r *Repository) SetMovieRating(userID string, tmdbMovieID int, rating *int) error {
	result, err := r.db.Exec(`UPDATE user_movies SET user_rating = $3 WHERE user_id = $1 AND tmdb_movie_id = $2`, userID, tmdbMovieID, rating)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err == nil && n == 0 {
		return ErrNotTracked
	}
	return nil
}

func nullIntPtr(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int64)
	return &n
}

// GetMoviesByStatusRecords récupère tous les films ayant un statut spécifique ('watchlist' ou 'watched')
// Ajoute page et limit en paramètres
func (r *Repository) GetMoviesByStatusRecords(userID string, status string, page int, limit int) ([]MovieRecord, error) {
	offset := (page - 1) * limit

	// On ajoute LIMIT et OFFSET à la requête SQL
	query := `
		SELECT tmdb_movie_id, status, is_favorite, rewatch_count, created_at, updated_at 
		FROM user_movies 
		WHERE user_id = $1 AND status = $2
		ORDER BY updated_at DESC
		LIMIT $3 OFFSET $4
	`

	rows, err := r.db.Query(query, userID, status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []MovieRecord
	for rows.Next() {
		var rec MovieRecord
		err := rows.Scan(&rec.TMDBMovieID, &rec.Status, &rec.IsFavorite, &rec.RewatchCount, &rec.CreatedAt, &rec.UpdatedAt)
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, nil
}

// GetFavoriteMoviesRecords récupère tous les films marqués en favori par l'utilisateur
func (r *Repository) GetFavoriteMoviesRecords(userID string) ([]MovieRecord, error) {
	query := `
		SELECT id, user_id, tmdb_movie_id, status, is_favorite, rewatch_count, created_at, updated_at 
		FROM user_movies 
		WHERE user_id = $1 AND is_favorite = true
		ORDER BY updated_at DESC
	`
	rows, err := r.db.Query(query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []MovieRecord
	for rows.Next() {
		var m MovieRecord
		if err := rows.Scan(&m.ID, &m.UserID, &m.TMDBMovieID, &m.Status, &m.IsFavorite, &m.RewatchCount, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		records = append(records, m)
	}
	return records, nil
}

// 4. DELETE : Supprime complètement un film de la liste de l'utilisateur
func (r *Repository) DeleteMovie(userID string, tmdbMovieID int) error {
	query := `DELETE FROM user_movies WHERE user_id = $1 AND tmdb_movie_id = $2`
	result, err := r.db.Exec(query, userID, tmdbMovieID)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return errors.New("movie not found in user list")
	}

	return nil
}

// GetUserStatusesForMovies
type MovieStatus struct {
	Status     string
	IsFavorite bool
	UserRating *int
}

func (r *Repository) GetUserStatusesForMovies(userID string, tmdbIDs []int) (map[int]MovieStatus, error) {
	if len(tmdbIDs) == 0 {
		return make(map[int]MovieStatus), nil
	}

	// Utilisation de ANY($1) pour passer une slice d'entiers directement à Postgres
	query := `
        SELECT tmdb_movie_id, status, is_favorite, user_rating
        FROM user_movies
        WHERE user_id = $1 AND tmdb_movie_id = ANY($2)
    `

	// Note : r.db est ici supposé être une connexion *pgx.Pool ou *sql.DB
	// Si tu utilises pgx, tu peux passer la slice directement comme un array Postgres
	rows, err := r.db.Query(query, userID, tmdbIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// On stocke le résultat dans une map pour un accès rapide : ID -> Status
	results := make(map[int]MovieStatus)
	for rows.Next() {
		var tmdbID int
		var ms MovieStatus
		var rating sql.NullInt64
		err := rows.Scan(&tmdbID, &ms.Status, &ms.IsFavorite, &rating)
		if err != nil {
			return nil, err
		}
		ms.UserRating = nullIntPtr(rating)
		results[tmdbID] = ms
	}

	return results, nil
}

// GetUserWatchedMovies récupère les IDs et le nombre de visionnages des films vus
// byRating : les mieux notés d'abord (non notés à la fin), sinon les plus récents
func (r *Repository) GetLatestWatchedMovies(userID string, limit, offset int, byRating bool) ([]MovieRecord, error) {
	orderBy := "updated_at DESC"
	if byRating {
		orderBy = "user_rating DESC NULLS LAST, updated_at DESC"
	}
	query := `
        SELECT id, user_id, tmdb_movie_id, status, is_favorite, rewatch_count
        FROM user_movies
        WHERE user_id = $1 AND status = 'watched'
        ORDER BY ` + orderBy

	args := []interface{}{userID}

	if limit > 0 {
		args = append(args, limit)
		query += fmt.Sprintf(" LIMIT $%d", len(args))
	}

	if offset > 0 {
		args = append(args, offset)
		query += fmt.Sprintf(" OFFSET $%d", len(args))
	}

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []MovieRecord
	for rows.Next() {
		var rec MovieRecord
		err := rows.Scan(&rec.ID, &rec.UserID, &rec.TMDBMovieID, &rec.Status, &rec.IsFavorite, &rec.RewatchCount)

		if err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, nil
}

func (r *Repository) GetMovieStatsCalculated(userID string) (int, int, error) {
	query := `
		SELECT COALESCE(SUM(1 + um.rewatch_count), 0), 
		       COALESCE(SUM(mm.runtime * (1 + um.rewatch_count)), 0)
		FROM user_movies um
		LEFT JOIN movie_metadata mm ON um.tmdb_movie_id = mm.tmdb_movie_id
		WHERE um.user_id = $1 AND um.status = 'watched'`

	var totalViews, totalMinutes int
	err := r.db.QueryRow(query, userID).Scan(&totalViews, &totalMinutes)
	return totalViews, totalMinutes, err
}

func (r *Repository) SaveMovieMetadata(tmdbID int, title string, releaseDate string, runtime int) error {
	query := `
		INSERT INTO movie_metadata (tmdb_movie_id, title, release_date, runtime, updated_at)
		VALUES ($1, $2, NULLIF($3, '')::DATE, $4, CURRENT_TIMESTAMP)
		ON CONFLICT (tmdb_movie_id) DO UPDATE SET
			title = EXCLUDED.title,
			release_date = EXCLUDED.release_date,
			runtime = EXCLUDED.runtime,
			updated_at = CURRENT_TIMESTAMP;
	`
	_, err := r.db.Exec(query, tmdbID, title, releaseDate, runtime)
	return err
}

func (r *Repository) GetUpcomingMoviesRecords(userID string, page int, limit int) ([]MovieRecord, error) {
	offset := (page - 1) * limit

	// On JOIN avec movie_metadata et on filtre : release_date > CURRENT_DATE
	// On trie par date de sortie croissante (le plus proche en premier)
	query := `
        SELECT um.tmdb_movie_id, um.status, um.is_favorite, um.rewatch_count, um.created_at, um.updated_at, mm.release_date
        FROM user_movies um
        JOIN movie_metadata mm ON um.tmdb_movie_id = mm.tmdb_movie_id
        WHERE um.user_id = $1 AND um.status = 'watchlist' AND mm.release_date > CURRENT_DATE
        ORDER BY mm.release_date ASC
        LIMIT $2 OFFSET $3
    `

	rows, err := r.db.Query(query, userID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []MovieRecord
	for rows.Next() {
		var rec MovieRecord
		err := rows.Scan(&rec.TMDBMovieID, &rec.Status, &rec.IsFavorite, &rec.RewatchCount, &rec.CreatedAt, &rec.UpdatedAt, &rec.ReleaseDate)
		if err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, nil
}
