import { useState } from 'react';
import { Link, useParams, useNavigate } from 'react-router-dom';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { useApi } from '../../context/ApiContext';
import { MediaCard } from '../../components/MediaCard';
import { triggerVibration } from '../../utils/haptics';
import { Bell, BellOff, CheckCircle, Clock, Heart, Minus, Plus, Star } from 'lucide-react';
import { SeasonAccordion } from '../../components/SeasonAccordion';
import type { MediaCustomResponse, SeasonCustomResponse, UpdateStatusDTO } from '../../api/mediaApi';
import { MEDIA_MUTATION_KEY, type MediaMutationVars } from '../../offline/mutations';
import { OfflineNotice } from '../../offline/OfflineNotice';
import { MediaTrailers } from '../../components/MediaTrailers';
import { CommentsSection } from '../../components/CommentsSection';
import { WatchProviders } from '../../components/WatchProviders';
import { PersonalRating } from '../../components/RatingStars';
import { useConfirm } from '../../hooks/useConfirm';
import { SeasonStatsGraph } from '../../components/SeasonStatsGraph';

export const TVDetailsView = () => {
    const { id } = useParams<{ id: string }>();
    const navigate = useNavigate();
    const api = useApi();
    const queryClient = useQueryClient();
    const { confirm, confirmDialog } = useConfirm();

    const seriesId = Number(id);
    const mediaType = 'tv';

    const [isOverviewExpanded, setIsOverviewExpanded] = useState<boolean>(false);

    // Récupération des données
    const { data: series, isLoading, isError, fetchStatus } = useQuery({
        queryKey: ['tv', seriesId],
        queryFn: () => api.media.getMediaDetails(seriesId, mediaType),
        enabled: !isNaN(seriesId),
    });

    // Récupération de la distribution (casting)
    const { data: credits, isLoading: isCreditsLoading } = useQuery({
        queryKey: ['tv', 'credits', seriesId],
        queryFn: () => api.media.getMediaCredits(seriesId, mediaType),
        enabled: !isNaN(seriesId),
        staleTime: Infinity, // Le casting ne change pas, on garde indéfiniment en cache
    });

    const { data: similarSeries, isLoading: isSimilarLoading } = useQuery({
        queryKey: ['tv', 'similar', seriesId],
        queryFn: () => api.media.getSimilarSeries(seriesId),
        enabled: !isNaN(seriesId) && !!series,
    });

    // Serveur sans clés VAPID : pas de cloche de notifications
    const { data: pushConfig } = useQuery({
        queryKey: ['pushConfig'],
        queryFn: () => api.user.getPushConfig(),
        staleTime: Infinity,
    });

    // Suivre / ne plus suivre / favori / notifications : affichage immédiat, et mise en file d'attente si hors ligne
    const seriesKey = ['tv', seriesId];
    const mediaMutation = useMutation<unknown, Error, MediaMutationVars, { previousSeries?: MediaCustomResponse }>({
        mutationKey: MEDIA_MUTATION_KEY,
        onMutate: async (vars) => {
            await queryClient.cancelQueries({ queryKey: seriesKey });
            const previousSeries = queryClient.getQueryData<MediaCustomResponse>(seriesKey);
            const isUnfollow = vars.kind === 'remove';

            if (vars.kind === 'notifications') {
                queryClient.setQueryData<MediaCustomResponse>(seriesKey, old => old && { ...old, notifications_enabled: vars.enabled });
                return { previousSeries };
            }
            if (vars.kind === 'rating') {
                queryClient.setQueryData<MediaCustomResponse>(seriesKey, old => old && { ...old, user_rating: vars.rating });
                return { previousSeries };
            }

            queryClient.setQueryData<MediaCustomResponse>(seriesKey, (old) => {
                if (!old) return old;
                return {
                    ...old,
                    status_local: isUnfollow ? 'not_tracked' : vars.dto.status_local,
                    is_favorite: isUnfollow ? false : vars.dto.is_favorite,
                    // Ne plus suivre efface aussi la note
                    user_rating: isUnfollow ? null : old.user_rating,
                    // Ne plus suivre supprime aussi le réglage des notifications
                    notifications_enabled: isUnfollow ? false : old.notifications_enabled,
                    // "Ne plus suivre" efface l'historique : tous les compteurs de saisons repassent à 0
                    seasons: isUnfollow ? old.seasons?.map(s => ({ ...s, watched_count: 0 })) : old.seasons,
                };
            });

            if (isUnfollow) {
                // Épisodes déjà chargés : on les décoche (plutôt que de vider le cache, utile hors ligne)
                queryClient.setQueriesData<SeasonCustomResponse>({ queryKey: [...seriesKey, 'season'] }, old => old && {
                    ...old,
                    episodes: old.episodes.map(ep => ({ ...ep, is_watched: false, rewatch_count: 0 })),
                });
            }

            return { previousSeries };
        },
        onError: (_, __, context) => {
            // En cas d'erreur, on remet les anciennes données
            if (context?.previousSeries) {
                queryClient.setQueryData(seriesKey, context.previousSeries);
            }
        },
    });

    const changeSeriesStatus = (variables: { newStatus: UpdateStatusDTO['status_local']; isFavorite: boolean }) => {
        if (variables.newStatus === 'not_tracked') {
            mediaMutation.mutate({ kind: 'remove', tmdbId: seriesId, mediaType });
            return;
        }
        mediaMutation.mutate({
            kind: 'status',
            dto: { tmdb_id: seriesId, media_type: mediaType, status_local: variables.newStatus, is_favorite: variables.isFavorite, rewatch_count: 0 },
        });
    };

    if (isLoading && fetchStatus === 'paused') return <OfflineNotice what="Cette fiche" />;
    if (isLoading) return <div className="min-h-screen bg-zinc-950 flex items-center justify-center text-zinc-500 animate-pulse">Chargement de la série...</div>;
    if (isError || !series) return <div className="min-h-screen bg-zinc-950 flex items-center justify-center text-red-500">Erreur lors du chargement.</div>;

    const backdropUrl = series.backdrop_path ? `https://image.tmdb.org/t/p/original${series.backdrop_path}` : '';
    const year = series.first_air_date ? new Date(series.first_air_date).getFullYear() : 'N/A';
    const safeRuntime = series.episode_run_time && series.episode_run_time.length > 0 ? series.episode_run_time[0] : 0;
    const formattedRuntime = safeRuntime > 0 ? `${safeRuntime}m` : '';

    // --- ALGORITHME DE SAISON PAR DÉFAUT ---
    const sortedSeasons = series.seasons ? [...series.seasons].sort((a, b) => {
        if (a.season_number === 0) return 1;
        if (b.season_number === 0) return -1;
        return a.season_number - b.season_number;
    }) : [];

    let defaultSeasonId = sortedSeasons[0]?.id;
    let minTier = Infinity;

    for (const season of sortedSeasons) {
        if (season.season_number === 0 || season.episode_count === 0) continue;

        const tier = Math.floor((season.watched_count || 0) / season.episode_count);

        if (tier < minTier) {
            minTier = tier;
            defaultSeasonId = season.id;
        }
    }

    return (
        <div className="min-h-screen bg-zinc-950 text-white pb-24">
            {confirmDialog}
            {/* HEADER BACKGROUND IMAGE */}
            <div className="relative w-full aspect-video sm:aspect-[21/9] bg-zinc-900">
                {backdropUrl && <img src={backdropUrl} alt={series.name} className="w-full h-full object-cover" />}
                <div className="absolute inset-0 bg-gradient-to-t from-zinc-950 via-zinc-950/40 to-transparent"></div>

                <button onClick={() => { triggerVibration(); navigate(-1); }} className="absolute top-4 left-4 bg-black/40 backdrop-blur-md p-2 rounded-full text-white hover:bg-black/60 transition aspect-square">
                    <svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round"><line x1="19" y1="12" x2="5" y2="12"></line><polyline points="12 19 5 12 12 5"></polyline></svg>
                </button>

                {series.status_local && series.status_local !== 'not_tracked' && (
                    <div className="absolute top-4 right-4 flex items-center gap-2">
                        {pushConfig?.enabled && (
                            <button
                                onClick={() => {
                                    triggerVibration([15, 30]);
                                    mediaMutation.mutate({ kind: 'notifications', tmdbId: seriesId, enabled: !series.notifications_enabled });
                                }}
                                aria-label={series.notifications_enabled ? 'Désactiver les notifications des nouveaux épisodes' : 'Activer les notifications des nouveaux épisodes'}
                                title={series.notifications_enabled ? 'Notifications des nouveaux épisodes activées' : 'Me prévenir des nouveaux épisodes'}
                                className={`flex items-center justify-center w-10 h-10 rounded-full transition aspect-square ${series.notifications_enabled ? 'bg-emerald-500/80 text-white hover:bg-emerald-500' : 'bg-black/40 text-zinc-300 hover:bg-black/60'}`}
                            >
                                {series.notifications_enabled ? <Bell size={18} /> : <BellOff size={18} />}
                            </button>
                        )}
                        <button
                            onClick={() => { triggerVibration([30, 100, 30]); changeSeriesStatus({ newStatus: series.status_local, isFavorite: !series.is_favorite }); }}
                            className="flex items-center justify-center w-10 h-10 rounded-full text-white transition bg-black/40 hover:bg-black/60 aspect-square"
                        >
                            {series.is_favorite
                                ? <Heart size={20} fill="currentColor" className="text-red-500" />
                                : <Heart size={20} />}
                        </button>
                    </div>
                )}
            </div>

            {/* CONTENU DE LA FICHE */}
            <div className="px-4 -mt-10 sm:-mt-16 relative z-10 max-w-4xl mx-auto">
                <h1 className="text-3xl font-bold tracking-tight text-white mb-2 leading-tight">{series.name}</h1>

                <div className="flex flex-wrap items-center gap-3 text-xs font-medium text-zinc-400 mb-6">
                    <span className="bg-zinc-800/80 px-2 py-1 rounded-md text-zinc-200">{year}</span>
                    {formattedRuntime && <span className="inline-flex items-center gap-1"><Clock size={12} /> ~{formattedRuntime}/ép.</span>}
                    <span>Saisons : {series.number_of_seasons}</span>
                    {series.vote_average !== undefined && series.vote_average > 0 && <span className="inline-flex items-center gap-1 text-amber-400"><Star size={12} fill="currentColor" /> {series.vote_average.toFixed(1)}/10</span>}
                </div>

                <div className="mb-8">
                    <button
                        onClick={async () => {
                            const isTracked = series.status_local && series.status_local !== 'not_tracked';
                            if (isTracked) {
                                // Ne plus suivre supprime la série ET tous ses épisodes vus : on demande confirmation
                                triggerVibration([20]);
                                const watchedEpisodes = (series.seasons ?? []).reduce((total, s) => total + (s.watched_count || 0), 0);
                                const confirmed = await confirm({
                                    title: 'Ne plus suivre cette série ?',
                                    message: <>
                                        <span className="text-white font-semibold">{series.name}</span> sera retirée de tes séries
                                        {watchedEpisodes > 0 && <>, avec ton historique de <span className="text-white font-semibold">{watchedEpisodes} épisode{watchedEpisodes > 1 ? 's' : ''} vu{watchedEpisodes > 1 ? 's' : ''}</span></>}
                                        {series.is_favorite && ' et ton coup de cœur'}. Cette action est définitive.
                                    </>,
                                    confirmLabel: 'Ne plus suivre',
                                });
                                if (!confirmed) return;
                            } else {
                                triggerVibration([20, 80, 50]);
                            }
                            changeSeriesStatus({ newStatus: isTracked ? 'not_tracked' : 'watching', isFavorite: series.is_favorite });
                        }}
                        className={`w-full py-3 rounded-xl font-bold text-sm transition-all flex items-center justify-center gap-2 ${series.status_local && series.status_local !== 'not_tracked' ? 'bg-purple-500 text-black hover:bg-purple-400' : 'bg-zinc-800 text-white hover:bg-zinc-700'}`}
                    >
                        {series.status_local && series.status_local !== 'not_tracked' ? <><Minus size={16} /> Ne plus suivre</> : <><Plus size={16} /> Suivre la série</>}
                    </button>
                </div>

                {/* Note perso (dès qu'on a commencé la série) */}
                {(series.status_local === 'watching' || series.status_local === 'pending' || series.status_local === 'finished') && (
                    <PersonalRating
                        value={series.user_rating}
                        onChange={rating => mediaMutation.mutate({ kind: 'rating', tmdbId: seriesId, mediaType, rating })}
                    />
                )}

                {/* Où regarder */}
                <WatchProviders id={seriesId} mediaType={mediaType} />

                {/* Synopsis */}
                <div className="mb-8">
                    <h2 className="text-sm font-bold text-zinc-100 uppercase tracking-wider mb-2">Synopsis</h2>
                    <p className={`text-zinc-300 text-sm leading-relaxed opacity-90 transition-all ${isOverviewExpanded ? '' : 'line-clamp-3'}`}>
                        {series.overview || "Aucun synopsis disponible."}
                    </p>
                    {series.overview && series.overview.length > 150 && (
                        <button onClick={() => setIsOverviewExpanded(!isOverviewExpanded)} className="text-[10px] text-purple-400 hover:text-purple-300 font-bold mt-1.5 uppercase tracking-wider">
                            {isOverviewExpanded ? 'Réduire' : 'Lire la suite...'}
                        </button>
                    )}
                </div>

                {/* --- NAVIGATION DES SAISONS --- */}
                <div className="mb-10">
                    <div className="flex items-center justify-between mb-4">
                        <h2 className="text-lg font-bold text-white">Tous les épisodes</h2>
                        <div className="p-1.5 rounded-full border border-zinc-700 text-zinc-500">
                            <CheckCircle size={18} />
                        </div>
                    </div>

                    {sortedSeasons.map((season) => (
                        <SeasonAccordion
                            key={season.id}
                            seriesId={seriesId}
                            season={season}
                            defaultOpen={season.id === defaultSeasonId}
                        />
                    ))}
                </div>

                {/* --- GRAPH DE STATS PAR SAISON --- */}
                <SeasonStatsGraph seriesId={seriesId} seasons={sortedSeasons} />

                {/* SECTION VIDÉOS */}
                <MediaTrailers videos={series.videos?.results} />

                {/* SECTION DISTRIBUTION (CASTING) */}
                <div className="mb-12 mt-12 border-t border-zinc-800/50 pt-8">
                    <h2 className="text-sm font-bold text-zinc-100 uppercase tracking-wider mb-4">
                        Distribution
                    </h2>

                    {isCreditsLoading ? (
                        <div className="flex gap-4 overflow-x-hidden">
                            {[1, 2, 3, 4, 5, 6].map((i) => (
                                <div key={i} className="w-24 flex-shrink-0">
                                    <div className="w-24 aspect-[2/3] bg-zinc-900 rounded-xl animate-pulse" />
                                    <div className="h-3 bg-zinc-900 rounded mt-2 w-5/6 animate-pulse" />
                                    <div className="h-2 bg-zinc-900 rounded mt-1 w-2/3 animate-pulse" />
                                </div>
                            ))}
                        </div>
                    ) : credits?.cast && credits.cast.length > 0 ? (
                        <div className="flex overflow-x-auto gap-4 pb-4 scrollbar-none snap-x">
                            {credits.cast.slice(0, 15).map((actor) => (
                                <Link to={`/person/${actor.id}`} key={actor.id} className="w-24 flex-shrink-0 snap-start group">
                                    <div className="w-24 aspect-[2/3] rounded-xl overflow-hidden bg-zinc-900 border border-zinc-800/40 relative shadow-sm">
                                        <img
                                            src={actor.profile_path ? `https://image.tmdb.org/t/p/w200${actor.profile_path}` : 'https://dummyimage.com/200x300?text=No+Photo'}
                                            alt={actor.name}
                                            className="w-full h-full object-cover"
                                            loading="lazy"
                                        />
                                    </div>
                                    <p className="text-xs font-semibold mt-2 text-zinc-200 line-clamp-1 leading-tight group-hover:text-white">{actor.name}</p>
                                    <p className="text-[10px] text-zinc-500 line-clamp-1 mt-0.5 leading-none">{actor.character}</p>
                                </Link>
                            ))}
                        </div>
                    ) : (
                        <div className="text-zinc-500 text-sm italic bg-zinc-900/30 p-4 rounded-xl text-center border border-dashed border-zinc-800">
                            Aucune information sur la distribution disponible.
                        </div>
                    )}
                </div>

                {/* --- COMMENTAIRES --- */}
                <div className="mb-12 border-t border-zinc-800/50 pt-8 empty:hidden">
                    <CommentsSection key={seriesId} target={{ mediaType, id: seriesId }} />
                </div>

                {/* --- RECOMMANDATIONS --- */}
                <div className="mb-12 border-t border-zinc-800/50 pt-8">
                    <h2 className="text-sm font-bold text-zinc-100 uppercase tracking-wider mb-4">Séries similaires</h2>
                    {isSimilarLoading ? (
                        <div className="flex gap-3 overflow-x-hidden">
                            {[1, 2, 3].map((i) => <div key={i} className="w-28 h-40 bg-zinc-900 rounded-xl animate-pulse flex-shrink-0" />)}
                        </div>
                    ) : similarSeries && similarSeries.length > 0 ? (
                        <div className="flex overflow-x-auto gap-3 pb-4 scrollbar-none snap-x">
                            {similarSeries.map((similar) => (
                                <div key={similar.id} className="w-28 flex-shrink-0 snap-start">
                                    <MediaCard item={similar} layout="card" fallbackMediaType={mediaType} />
                                </div>
                            ))}
                        </div>
                    ) : (
                        <div className="text-zinc-500 text-sm italic bg-zinc-900/30 p-4 rounded-xl text-center border border-dashed border-zinc-800">
                            Aucune recommandation disponible.
                        </div>
                    )}
                </div>
            </div>
        </div>
    );
};