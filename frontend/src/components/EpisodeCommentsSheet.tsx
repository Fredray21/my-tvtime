import { useEffect } from 'react';
import { createPortal } from 'react-dom';
import { X } from 'lucide-react';
import type { EpisodeCustomResponse } from '../api/mediaApi';
import { CommentsSection } from './CommentsSection';

interface EpisodeCommentsSheetProps {
    seriesId: number;
    episode: EpisodeCustomResponse;
    onClose: () => void;
}

// Commentaires d'un épisode (feuille en bas sur mobile, fenêtre centrée sur grand écran)
export const EpisodeCommentsSheet = ({ seriesId, episode, onClose }: EpisodeCommentsSheetProps) => {
    useEffect(() => {
        const onKeyDown = (e: KeyboardEvent) => {
            if (e.key === 'Escape') onClose();
        };
        const previousOverflow = document.body.style.overflow;
        document.body.style.overflow = 'hidden';
        window.addEventListener('keydown', onKeyDown);
        return () => {
            document.body.style.overflow = previousOverflow;
            window.removeEventListener('keydown', onKeyDown);
        };
    }, [onClose]);

    return createPortal(
        <div className="fixed inset-0 z-[100] bg-black/70 backdrop-blur-sm flex items-end sm:items-center justify-center sm:p-4" onClick={onClose}>
            <div
                role="dialog"
                aria-modal="true"
                aria-labelledby="episode-comments-title"
                className="w-full max-w-lg max-h-[85vh] flex flex-col bg-zinc-950 border border-zinc-800 rounded-t-2xl sm:rounded-2xl shadow-2xl text-white"
                onClick={e => e.stopPropagation()}
            >
                <div className="flex items-center gap-3 p-4 border-b border-zinc-800">
                    <div className="min-w-0 flex-1">
                        <p className="text-[11px] font-bold text-zinc-400 tracking-wider">
                            S{String(episode.season_number).padStart(2, '0')} | E{String(episode.episode_number).padStart(2, '0')}
                        </p>
                        <h2 id="episode-comments-title" className="font-bold truncate">{episode.name}</h2>
                    </div>
                    <button autoFocus onClick={onClose} aria-label="Fermer" className="p-2 rounded-full bg-zinc-900 text-zinc-400 hover:text-white">
                        <X size={18} />
                    </button>
                </div>
                <div className="overflow-y-auto overscroll-contain p-4 pb-8 [color-scheme:dark]">
                    {!episode.is_watched && (
                        <p className="mb-4 text-xs text-amber-300 bg-amber-500/10 border border-amber-500/20 rounded-lg p-3">
                            Tu n'as pas encore vu cet épisode : certains spoilers peuvent ne pas être signalés.
                        </p>
                    )}
                    <CommentsSection target={{ mediaType: 'tv', id: seriesId, season: episode.season_number, episode: episode.episode_number }} />
                </div>
            </div>
        </div>,
        document.body
    );
};
