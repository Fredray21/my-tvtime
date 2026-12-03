-- Historique des visionnages de films : une ligne par vue (1ère vue + chaque revisionnage),
-- pour savoir combien de fois un film a été vu sur une période (Wrapped) et pas seulement au total.
-- watched_at est NULL quand la date de la vue est inconnue (revisionnages anciens, imports).
CREATE TABLE IF NOT EXISTS movie_watches (
    id BIGSERIAL PRIMARY KEY,
    user_movie_id UUID NOT NULL REFERENCES user_movies(id) ON DELETE CASCADE,
    watched_at TIMESTAMP WITH TIME ZONE
);

CREATE INDEX IF NOT EXISTS idx_movie_watches_user_movie ON movie_watches(user_movie_id);
CREATE INDEX IF NOT EXISTS idx_movie_watches_watched_at ON movie_watches(watched_at);

-- Reprise de l'existant : seules la 1ère vue (created_at) et la dernière (updated_at) sont datées
INSERT INTO movie_watches (user_movie_id, watched_at)
SELECT id, created_at FROM user_movies WHERE status = 'watched';

INSERT INTO movie_watches (user_movie_id, watched_at)
SELECT id, updated_at FROM user_movies
WHERE status = 'watched' AND rewatch_count > 0 AND updated_at <> created_at;

INSERT INTO movie_watches (user_movie_id, watched_at)
SELECT um.id, NULL
FROM user_movies um
CROSS JOIN LATERAL generate_series(1, um.rewatch_count - CASE WHEN um.updated_at <> um.created_at THEN 1 ELSE 0 END)
WHERE um.status = 'watched' AND um.rewatch_count > 0;
