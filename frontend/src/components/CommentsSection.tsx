import { useState } from 'react';
import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { ExternalLink } from 'lucide-react';
import { useApi } from '../context/ApiContext';
import type { CommentSort, CommentsTarget, MediaComment } from '../api/commentsApi';
import { CommentCard } from './CommentCard';

const SORTS: { value: CommentSort; label: string }[] = [
    { value: 'likes', label: 'Populaires' },
    { value: 'newest', label: 'Récents' },
];

// Commentaires Trakt d'un film, d'une série ou d'un épisode (lecture seule)
export const CommentsSection = ({ target }: { target: CommentsTarget }) => {
    const api = useApi();
    const [sort, setSort] = useState<CommentSort>('likes');
    const { mediaType, id, season, episode } = target;

    const { data, isPending, isError, refetch, hasNextPage, fetchNextPage, isFetchingNextPage } = useInfiniteQuery({
        queryKey: ['comments', mediaType, id, season ?? null, episode ?? null, sort],
        queryFn: ({ pageParam }) => api.comments.getComments(target, sort, pageParam),
        initialPageParam: 1,
        getNextPageParam: last => (last.has_next_page ? last.page + 1 : undefined),
        enabled: !isNaN(id),
        staleTime: 1000 * 60 * 10,
    });

    const { data: titleArchiveUrl } = useQuery({
        queryKey: ['comments', 'archive', mediaType, id],
        queryFn: () => api.comments.getArchiveUrl(target),
        enabled: !isNaN(id),
        staleTime: 1000 * 60 * 60 * 24,
    });

    // L'archive a aussi une page par épisode
    const archiveUrl = titleArchiveUrl && episode !== undefined
        ? `${titleArchiveUrl}/season/${season}/episode/${episode}`
        : titleArchiveUrl;

    const firstPage = data?.pages[0];
    const isEnabled = firstPage?.enabled ?? true;
    if (!isEnabled && !archiveUrl) return null;

    // Les commentaires français remontés en tête reviennent dans les pages suivantes : une seule fois chacun
    const comments = [...new Map<number, MediaComment>(
        (data?.pages ?? []).flatMap(page => page.results).map(comment => [comment.id, comment])
    ).values()];

    return (
        <section aria-label="Commentaires">
            <div className="flex flex-wrap items-center justify-between gap-3 mb-4">
                <h2 className="text-sm font-bold text-zinc-100 uppercase tracking-wider">
                    Commentaires
                    {!!firstPage?.total && <span className="ml-2 text-zinc-500 font-medium">{firstPage.total.toLocaleString('fr-FR')}</span>}
                </h2>
                {isEnabled && (
                    <div className="flex bg-zinc-900 rounded-lg p-0.5">
                        {SORTS.map(({ value, label }) => (
                            <button
                                key={value}
                                type="button"
                                aria-pressed={sort === value}
                                onClick={() => setSort(value)}
                                className={`px-3 py-1 rounded-md text-xs font-semibold transition-colors ${sort === value ? 'bg-zinc-700 text-white' : 'text-zinc-500 hover:text-zinc-300'}`}
                            >
                                {label}
                            </button>
                        ))}
                    </div>
                )}
            </div>

            {isPending ? (
                <div className="flex flex-col gap-3">
                    {[1, 2, 3].map(i => <div key={i} className="h-28 bg-zinc-900 rounded-xl animate-pulse" />)}
                </div>
            ) : isError ? (
                <div className="text-zinc-500 text-sm bg-zinc-900/30 p-4 rounded-xl text-center border border-dashed border-zinc-800">
                    Commentaires indisponibles pour le moment.{' '}
                    <button type="button" onClick={() => refetch()} className="font-semibold text-purple-400 hover:text-purple-300">Réessayer</button>
                </div>
            ) : isEnabled && comments.length === 0 ? (
                <div className="text-zinc-500 text-sm italic bg-zinc-900/30 p-4 rounded-xl text-center border border-dashed border-zinc-800">
                    Aucun commentaire pour le moment.
                </div>
            ) : (
                <div className="flex flex-col gap-3">
                    {comments.map(comment => (
                        <CommentCard key={comment.id} comment={comment} canTranslate={firstPage?.can_translate ?? false} />
                    ))}
                </div>
            )}

            {hasNextPage && (
                <button
                    type="button"
                    disabled={isFetchingNextPage}
                    onClick={() => fetchNextPage()}
                    className="w-full mt-3 py-3 rounded-xl font-bold text-sm bg-zinc-800 text-white hover:bg-zinc-700 transition-all disabled:opacity-60"
                >
                    {isFetchingNextPage ? 'Chargement...' : 'Voir plus de commentaires'}
                </button>
            )}

            {archiveUrl && (
                <a
                    href={archiveUrl}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="flex items-center justify-center gap-2 mt-3 py-3 rounded-xl font-bold text-sm border border-zinc-800 text-zinc-300 hover:bg-zinc-900 transition-all"
                >
                    Voir les commentaires TV Time <ExternalLink size={14} />
                </a>
            )}
            {isEnabled && (
                <p className="text-[10px] text-zinc-600 mt-3">
                    Commentaires de <a href="https://trakt.tv" target="_blank" rel="noopener noreferrer" className="underline">Trakt</a>. My TvTime uses Trakt but is not endorsed or certified by Trakt.
                </p>
            )}
        </section>
    );
};
