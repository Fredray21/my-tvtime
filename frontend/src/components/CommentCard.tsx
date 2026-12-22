import { useState } from 'react';
import { useInfiniteQuery, useQuery } from '@tanstack/react-query';
import { EyeOff, Heart, Languages, Loader, MessageCircle, Star } from 'lucide-react';
import { useApi } from '../context/ApiContext';
import type { MediaComment } from '../api/commentsApi';
import { triggerVibration } from '../utils/haptics';
import { CommentText } from './CommentText';

interface CommentCardProps {
    comment: MediaComment;
    canTranslate: boolean;
    isReply?: boolean;
}

const LONG_TEXT = 400;

const languageNames = new Intl.DisplayNames(['fr'], { type: 'language' });
const languageLabel = (code: string) => {
    try {
        return languageNames.of(code) ?? code;
    } catch {
        return code;
    }
};

const formatDate = (iso: string) => new Date(iso).toLocaleDateString('fr-FR', { day: 'numeric', month: 'short', year: 'numeric' });

export const CommentCard = ({ comment, canTranslate, isReply = false }: CommentCardProps) => {
    const api = useApi();
    const [isRevealed, setIsRevealed] = useState(!comment.is_spoiler);
    const [isExpanded, setIsExpanded] = useState(false);
    const [showReplies, setShowReplies] = useState(false);
    const [wantsTranslation, setWantsTranslation] = useState(false);

    const isTranslatable = canTranslate && comment.language !== 'fr' && /\p{L}/u.test(comment.text);

    const translation = useQuery({
        queryKey: ['comments', 'translation', comment.id],
        queryFn: () => api.comments.getTranslation(comment.id),
        enabled: wantsTranslation,
        staleTime: Infinity,
        retry: 1,
    });

    const isTranslated = wantsTranslation && translation.data !== undefined;
    const text = isTranslated ? translation.data : comment.text;
    const isLong = text.length > LONG_TEXT;

    return (
        <article className={isReply ? 'pl-3 border-l-2 border-zinc-800' : 'bg-zinc-900/40 border border-zinc-800/50 rounded-xl p-4'}>
            <header className="flex items-center gap-2.5 mb-2">
                {comment.author.avatar ? (
                    <img src={comment.author.avatar} alt="" loading="lazy" referrerPolicy="no-referrer" className="w-8 h-8 rounded-full object-cover bg-zinc-800" />
                ) : (
                    <span className="w-8 h-8 rounded-full bg-zinc-800 text-zinc-400 text-xs font-bold flex items-center justify-center">
                        {comment.author.name.charAt(0).toUpperCase()}
                    </span>
                )}
                <div className="min-w-0 flex-1">
                    <p className="text-sm font-semibold text-white truncate">{comment.author.name}</p>
                    <p className="text-[11px] text-zinc-500">{formatDate(comment.created_at)}</p>
                </div>
                {comment.rating !== null && (
                    <span className="flex items-center gap-1 text-xs font-bold text-amber-400">
                        <Star size={12} fill="currentColor" /> {(comment.rating / 2).toLocaleString('fr-FR')}
                    </span>
                )}
            </header>

            <div className="relative">
                {/* inert : ni lisible par un lecteur d'écran ni sélectionnable tant que le spoiler est masqué */}
                <div inert={!isRevealed} className={isRevealed ? '' : 'min-h-20 max-h-40 overflow-hidden blur-md select-none'}>
                    <div className={isLong && !isExpanded ? 'line-clamp-6' : ''}>
                        <CommentText key={isTranslated ? 'fr' : 'original'} text={text} />
                    </div>
                    {isLong && (
                        <button type="button" onClick={() => setIsExpanded(!isExpanded)} className="mt-1 text-xs font-semibold text-purple-400 hover:text-purple-300">
                            {isExpanded ? 'Réduire' : 'Lire la suite'}
                        </button>
                    )}
                    {comment.gif_url && (
                        /\.(mp4|webm)(\?|$)/i.test(comment.gif_url)
                            ? <video src={comment.gif_url} autoPlay loop muted playsInline className="mt-2 rounded-lg max-h-64 max-w-full" />
                            : <img src={comment.gif_url} alt="GIF" loading="lazy" referrerPolicy="no-referrer" className="mt-2 rounded-lg max-h-64 max-w-full" />
                    )}
                </div>
                {!isRevealed && (
                    <button
                        type="button"
                        onClick={() => { triggerVibration(10); setIsRevealed(true); }}
                        className="absolute inset-0 flex flex-col items-center justify-center gap-0.5 rounded-lg bg-zinc-950/40"
                    >
                        <span className="flex items-center gap-1.5 text-sm font-bold text-amber-300"><EyeOff size={15} /> Spoiler</span>
                        <span className="text-xs text-zinc-300">Touche pour révéler quand même</span>
                    </button>
                )}
            </div>

            <footer className="flex flex-wrap items-center gap-x-4 gap-y-1 mt-3 text-xs text-zinc-500">
                <span className="flex items-center gap-1"><Heart size={13} /> {comment.likes}</span>
                {!isReply && comment.replies > 0 && (
                    <button
                        type="button"
                        aria-expanded={showReplies}
                        onClick={() => { triggerVibration(10); setShowReplies(!showReplies); }}
                        className="flex items-center gap-1 font-semibold text-zinc-400 hover:text-white"
                    >
                        <MessageCircle size={13} /> {comment.replies} {comment.replies > 1 ? 'réponses' : 'réponse'}
                    </button>
                )}
                {isTranslatable && (
                    <button
                        type="button"
                        disabled={translation.isFetching}
                        aria-busy={translation.isFetching}
                        onClick={() => {
                            if (wantsTranslation && translation.isError) translation.refetch();
                            else setWantsTranslation(!wantsTranslation);
                        }}
                        className="flex items-center gap-1 font-semibold text-purple-400 hover:text-purple-300 disabled:opacity-60 ml-auto"
                    >
                        {translation.isFetching ? <Loader size={13} className="animate-spin" /> : <Languages size={13} />}
                        {translation.isFetching ? 'Traduction en cours…'
                            : wantsTranslation && translation.isError ? 'Échec, réessayer'
                            : isTranslated ? `Voir l'original${comment.language ? ` (${languageLabel(comment.language)})` : ''}`
                            : 'Traduire en français'}
                    </button>
                )}
            </footer>

            {showReplies && <CommentReplies commentId={comment.id} canTranslate={canTranslate} />}
        </article>
    );
};

const CommentReplies = ({ commentId, canTranslate }: { commentId: number; canTranslate: boolean }) => {
    const api = useApi();
    const { data, isPending, isError, hasNextPage, fetchNextPage, isFetchingNextPage } = useInfiniteQuery({
        queryKey: ['comments', 'replies', commentId],
        queryFn: ({ pageParam }) => api.comments.getReplies(commentId, pageParam),
        initialPageParam: 1,
        getNextPageParam: last => (last.has_next_page ? last.page + 1 : undefined),
        staleTime: 1000 * 60 * 10,
    });

    if (isPending) return <p className="mt-3 text-xs text-zinc-500 animate-pulse">Chargement des réponses...</p>;
    if (isError) return <p className="mt-3 text-xs text-zinc-500">Réponses indisponibles pour le moment.</p>;

    return (
        <div className="mt-4 flex flex-col gap-4">
            {data.pages.flatMap(page => page.results).map(reply => (
                <CommentCard key={reply.id} comment={reply} canTranslate={canTranslate} isReply />
            ))}
            {hasNextPage && (
                <button type="button" disabled={isFetchingNextPage} onClick={() => fetchNextPage()} className="text-xs font-semibold text-purple-400 self-start">
                    {isFetchingNextPage ? 'Chargement...' : 'Plus de réponses'}
                </button>
            )}
        </div>
    );
};
