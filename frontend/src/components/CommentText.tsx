import { useState } from 'react';
import { EyeOff } from 'lucide-react';
import { triggerVibration } from '../utils/haptics';

// Gras et italique du markdown de Trakt. Le reste est affiché tel quel, jamais injecté en HTML.
const INLINE = /(\*\*[^*\n]+\*\*|\*[^*\n]+\*|\b_[^_\n]+_\b)/g;

// Caractères échappés du markdown : "\-" s'affiche "-"
const unescape = (text: string) => text.replace(/\\([\\`*_{}[\]()#+\-.!>~|])/g, '$1');

const renderInline = (text: string) =>
    text.split(INLINE).map((part, i) => {
        if (i % 2 === 0) return unescape(part);
        return part.startsWith('**') ? <strong key={i}>{unescape(part.slice(2, -2))}</strong> : <em key={i}>{unescape(part.slice(1, -1))}</em>;
    });

const InlineSpoiler = ({ text }: { text: string }) => {
    const [revealed, setRevealed] = useState(false);
    if (revealed) return <span className="bg-zinc-800 rounded px-1">{renderInline(text)}</span>;

    return (
        <button
            type="button"
            onClick={() => { triggerVibration(10); setRevealed(true); }}
            className="inline-flex items-center gap-1 align-baseline rounded bg-zinc-800 px-1.5 text-xs font-semibold text-amber-300 hover:bg-zinc-700"
        >
            <EyeOff size={11} /> Spoiler, touche pour révéler
        </button>
    );
};

// Texte d'un commentaire, avec ses passages [spoiler]…[/spoiler] masqués un par un
export const CommentText = ({ text }: { text: string }) => (
    <div className="text-sm text-zinc-300 leading-relaxed whitespace-pre-line break-words">
        {/* Une balise jamais refermée masque tout jusqu'à la fin */}
        {text.split(/\[spoiler\]([\s\S]*?)(?:\[\/spoiler\]|$)/i).map((part, i) =>
            i % 2 === 1 ? <InlineSpoiler key={i} text={part} /> : <span key={i}>{renderInline(part)}</span>
        )}
    </div>
);
