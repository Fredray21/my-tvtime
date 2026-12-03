package user

import (
	"database/sql"
	"time"
)

type WrappedMovieRecord struct {
	TMDBMovieID int
	IsFavorite  bool
	UserRating  *int
	CreatedAt   time.Time   // 1ère vue du film (toutes années confondues)
	Watches     []time.Time // vues sur la période, dans l'ordre
}

type WrappedEpisodeRecord struct {
	TMDBSeriesID   int
	SeasonNumber   int
	EpisodeNumber  int
	FirstWatchedAt time.Time
	Runtime        int
}

// GetWrappedYears liste les années où l'utilisateur a eu de l'activité (heure de Paris)
func (r *Repository) GetWrappedYears(userID string) ([]int, error) {
	query := `
		SELECT DISTINCT y FROM (
			SELECT EXTRACT(YEAR FROM w.watched_at AT TIME ZONE 'Europe/Paris')::INT AS y
			FROM movie_watches w JOIN user_movies um ON um.id = w.user_movie_id
			WHERE um.user_id = $1 AND um.status = 'watched' AND w.watched_at IS NOT NULL
			UNION
			SELECT EXTRACT(YEAR FROM first_watched_at AT TIME ZONE 'Europe/Paris')::INT AS y
			FROM user_episodes WHERE user_id = $1
		) years
		ORDER BY y DESC`

	rows, err := r.db.Query(query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	years := make([]int, 0)
	for rows.Next() {
		var y int
		if err := rows.Scan(&y); err != nil {
			return nil, err
		}
		years = append(years, y)
	}
	return years, nil
}

// GetWrappedMovies : films vus (1ère vue ou revisionnage) sur la période, avec la date de chaque vue
func (r *Repository) GetWrappedMovies(userID string, start, end time.Time) ([]WrappedMovieRecord, error) {
	query := `
		SELECT um.tmdb_movie_id, COALESCE(um.is_favorite, FALSE), um.user_rating, um.created_at, w.watched_at
		FROM movie_watches w
		JOIN user_movies um ON um.id = w.user_movie_id
		WHERE um.user_id = $1 AND um.status = 'watched'
		  AND w.watched_at >= $2 AND w.watched_at < $3
		ORDER BY w.watched_at, w.id`

	rows, err := r.db.Query(query, userID, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// Une ligne par vue : on regroupe par film, dans l'ordre de leur 1ère vue sur la période
	var records []WrappedMovieRecord
	index := make(map[int]int)
	for rows.Next() {
		var id int
		var favorite bool
		var rating sql.NullInt64
		var createdAt, watchedAt time.Time
		if err := rows.Scan(&id, &favorite, &rating, &createdAt, &watchedAt); err != nil {
			return nil, err
		}
		i, exists := index[id]
		if !exists {
			rec := WrappedMovieRecord{TMDBMovieID: id, IsFavorite: favorite, CreatedAt: createdAt}
			if rating.Valid {
				r := int(rating.Int64)
				rec.UserRating = &r
			}
			i = len(records)
			index[id] = i
			records = append(records, rec)
		}
		records[i].Watches = append(records[i].Watches, watchedAt)
	}
	return records, rows.Err()
}

// GetWrappedEpisodes : épisodes vus pour la 1ère fois sur la période, avec leur durée connue
func (r *Repository) GetWrappedEpisodes(userID string, start, end time.Time) ([]WrappedEpisodeRecord, error) {
	query := `
		SELECT ue.tmdb_series_id, ue.season_number, ue.episode_number, ue.first_watched_at, COALESCE(em.runtime, 0)
		FROM user_episodes ue
		LEFT JOIN episode_metadata em
			ON ue.tmdb_series_id = em.tmdb_series_id
			AND ue.season_number = em.season_number
			AND ue.episode_number = em.episode_number
		WHERE ue.user_id = $1 AND ue.first_watched_at >= $2 AND ue.first_watched_at < $3
		ORDER BY ue.first_watched_at`

	rows, err := r.db.Query(query, userID, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var records []WrappedEpisodeRecord
	for rows.Next() {
		var rec WrappedEpisodeRecord
		if err := rows.Scan(&rec.TMDBSeriesID, &rec.SeasonNumber, &rec.EpisodeNumber, &rec.FirstWatchedAt, &rec.Runtime); err != nil {
			return nil, err
		}
		records = append(records, rec)
	}
	return records, nil
}

// CountNewSeries : séries dont le tout premier épisode vu tombe sur la période
func (r *Repository) CountNewSeries(userID string, start, end time.Time) (int, error) {
	query := `
		SELECT COUNT(*) FROM (
			SELECT tmdb_series_id FROM user_episodes
			WHERE user_id = $1
			GROUP BY tmdb_series_id
			HAVING MIN(first_watched_at) >= $2 AND MIN(first_watched_at) < $3
		) new_series`

	var count int
	err := r.db.QueryRow(query, userID, start, end).Scan(&count)
	return count, err
}

// GetSeriesRatings : notes perso des séries notées (tmdb_series_id -> note sur 10)
func (r *Repository) GetSeriesRatings(userID string) (map[int]int, error) {
	rows, err := r.db.Query(`SELECT tmdb_series_id, user_rating FROM user_series WHERE user_id = $1 AND user_rating IS NOT NULL`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ratings := make(map[int]int)
	for rows.Next() {
		var id, rating int
		if err := rows.Scan(&id, &rating); err != nil {
			return nil, err
		}
		ratings[id] = rating
	}
	return ratings, rows.Err()
}
