/**
 * WuzzChat Community Social Feed API Endpoints
 * Conforms to docs/domains/COMMUNITY_FEED.md & docs/BACKEND_API.md Section 3.11
 */

import { apiClient } from './client';
import {
  CreateFeedCommentRequest,
  CreateFeedPostRequest,
  FeedCommentsResponse,
  FeedComment,
  FeedForYouSort,
  FeedLikeResponse,
  FeedPost,
  FeedTabKey,
  FeedTimelineResponse,
  ProfilePostPreview,
} from './types';

export const feedApi = {
  getAuthorPosts(authorId: string, signal: AbortSignal, before?: string) {
    const query = new URLSearchParams({ view: 'preview', limit: '12' });
    if (before) query.set('before', before);
    return apiClient<Pick<FeedTimelineResponse, 'has_more' | 'next_cursor'> & {
      posts: Array<ProfilePostPreview & Pick<FeedPost, 'media_urls'>>;
      total?: number;
    }>(
      `/api/feed/authors/${encodeURIComponent(authorId)}?${query.toString()}`, { method: 'GET', signal },
    );
  },
  access(ids: string[], signal: AbortSignal) {
    return apiClient<{ ids: string[] }>('/api/feed/access', {
      method: 'POST', signal, body: JSON.stringify({ ids }), timeoutMs: 6000,
    });
  },
  /**
   * GET /api/feed?tab=<tab>&sort=<sort>&seed=<seed>&before=<cursor>&offset=<offset>&limit=<limit>
   * Mengambil linimasa postingan komunitas (tab 'for_you', 'following', 'explore', atau 'official').
   */
  async getTimeline(params?: {
    tab?: FeedTabKey;
    sort?: FeedForYouSort;
    seed?: string;
    before?: string;
    offset?: number;
    limit?: number;
  }, signal?: AbortSignal): Promise<FeedTimelineResponse> {
    const queryParams = new URLSearchParams();
    if (params?.tab) {
      queryParams.append('tab', params.tab);
    }
    if (params?.sort) {
      queryParams.append('sort', params.sort);
    }
    if (params?.seed) {
      queryParams.append('seed', params.seed);
    }
    if (params?.before) {
      queryParams.append('before', params.before);
    }
    if (params?.offset !== undefined && params?.offset > 0) {
      queryParams.append('offset', String(params.offset));
    }
    if (params?.limit) {
      queryParams.append('limit', String(params.limit));
    }
    const queryStr = queryParams.toString();
    const endpoint = queryStr ? `/api/feed?${queryStr}` : '/api/feed';

    return apiClient<FeedTimelineResponse>(endpoint, {
      method: 'GET',
      signal,
    });
  },

  /**
   * GET /api/feed/:id
   * Mengambil satu postingan (404 bila sudah dihapus atau beda tenant).
   */
  async getPost(postId: string, signal?: AbortSignal): Promise<FeedPost> {
    return apiClient<FeedPost>(`/api/feed/${encodeURIComponent(postId)}`, {
      signal,
      method: 'GET',
    });
  },

  /**
   * POST /api/feed
   * Membuat postingan komunitas baru.
   */
  async createPost(data: CreateFeedPostRequest, signal?: AbortSignal): Promise<FeedPost> {
    return apiClient<FeedPost>('/api/feed', {
      signal,
      method: 'POST',
      body: JSON.stringify({
        content: data.content,
        media_urls: data.media_urls || [],
        post_type: data.post_type || 'standard',
        is_pinned: Boolean(data.is_pinned),
        metadata: data.metadata || {},
      }),
    });
  },

  /**
   * POST /api/feed/:id/like
   * Toggle atomic suka / batal suka pada postingan tertentu.
   */
  async toggleLike(postId: string, signal?: AbortSignal): Promise<FeedLikeResponse> {
    return apiClient<FeedLikeResponse>(`/api/feed/${postId}/like`, {
      signal,
      method: 'POST',
    });
  },

  /**
   * GET /api/feed/:id/comments?before=<timestamp>&limit=<limit>
   * Mengambil daftar komentar pada postingan tertentu.
   */
  async getComments(
    postId: string,
    params?: { before?: string; limit?: number }, signal?: AbortSignal
  ): Promise<FeedCommentsResponse> {
    const queryParams = new URLSearchParams();
    if (params?.before) {
      queryParams.append('before', params.before);
    }
    if (params?.limit) {
      queryParams.append('limit', String(params.limit));
    }
    const queryStr = queryParams.toString();
    const endpoint = queryStr ? `/api/feed/${postId}/comments?${queryStr}` : `/api/feed/${postId}/comments`;

    return apiClient<FeedCommentsResponse>(endpoint, {
      signal,
      method: 'GET',
    });
  },

  /**
   * POST /api/feed/:id/comments
   * Menambahkan komentar baru pada postingan.
   */
  async createComment(postId: string, content: string, signal?: AbortSignal): Promise<FeedComment> {
    return apiClient<FeedComment>(`/api/feed/${postId}/comments`, {
      signal,
      method: 'POST',
      body: JSON.stringify({ content }),
    });
  },

  /**
   * DELETE /api/feed/:id
   * Menghapus postingan komunitas oleh pemilik atau admin/moderator.
   */
  async deletePost(postId: string, signal?: AbortSignal): Promise<{ status: string; message: string }> {
    return apiClient<{ status: string; message: string }>(`/api/feed/${postId}`, {
      signal,
      method: 'DELETE',
    });
  },
};
