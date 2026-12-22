import { type AxiosInstance } from 'axios';

export type CommentSort = 'likes' | 'newest';

export interface MediaComment {
    id: number;
    // Peut contenir des passages [spoiler]…[/spoiler]
    text: string;
    gif_url?: string;
    is_spoiler: boolean;
    is_review: boolean;
    likes: number;
    replies: number;
    language: string;
    rating: number | null; // 1 à 10
    created_at: string;
    author: { name: string; avatar?: string };
}

export interface CommentsPage {
    enabled: boolean;
    can_translate: boolean;
    page: number;
    has_next_page: boolean;
    total: number;
    total_french: number;
    results: MediaComment[];
}

// Un film, une série, ou un épisode précis d'une série
export interface CommentsTarget {
    mediaType: 'movie' | 'tv';
    id: number;
    season?: number;
    episode?: number;
}

export const createCommentsApi = (api: AxiosInstance) => ({
    getComments: async ({ mediaType, id, season, episode }: CommentsTarget, sort: CommentSort, page: number): Promise<CommentsPage> => {
        const episodePath = episode !== undefined ? `/season/${season}/episode/${episode}` : '';
        const response = await api.get<CommentsPage>(`/${mediaType}s/${id}${episodePath}/comments`, { params: { sort, page } });
        return response.data;
    },

    getReplies: async (commentId: number, page: number): Promise<CommentsPage> => {
        const response = await api.get<CommentsPage>(`/comments/${commentId}/replies`, { params: { page } });
        return response.data;
    },

    getTranslation: async (commentId: number): Promise<string> => {
        const response = await api.get<{ text: string }>(`/comments/${commentId}/translation`);
        return response.data.text;
    },

    // Page du titre sur l'archive communautaire de TV Time, "" si inconnue
    getArchiveUrl: async ({ mediaType, id }: CommentsTarget): Promise<string> => {
        const response = await api.get<{ url: string }>(`/${mediaType}s/${id}/tvtime-archive`);
        return response.data.url;
    },
});
