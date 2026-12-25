import { appConfigStore } from '../services/appConfigStore';
/**
 * WuzzChat Conversations API Endpoints
 * Conforms to docs/openapi.yaml
 */

import { apiClient, RequestOptions } from './client';
import { Conversation } from './types';

export const conversationsApi = {
  /**
   * GET /api/conversations
   * Retrieves active direct and group conversations for the authenticated user.
   */
  async getConversations(): Promise<Conversation[]> {
    return apiClient<Conversation[]>('/api/conversations', {
      method: 'GET',
    });
  },

  /**
   * POST /api/conversations
   * Resolves or initiates a 1-on-1 direct conversation.
   */
  async startDirectConversation(recipientId: string): Promise<Conversation> {
    return apiClient<Conversation>('/api/conversations', {
      method: 'POST',
      body: JSON.stringify({ recipient_id: recipientId }),
    });
  },

  /**
   * POST /api/conversations/pin
   * Pins a conversation to the top of the chat list for the user.
   */
  async pinConversation(roomId: string): Promise<{ success: boolean; conversation_id: string; is_pinned: boolean }> {
    return apiClient<{ success: boolean; conversation_id: string; is_pinned: boolean }>('/api/conversations/pin', {
      method: 'POST',
      body: JSON.stringify({
        conversation_id: roomId,
        room_id: roomId,
        id: roomId,
      }),
    });
  },

  /**
   * POST /api/conversations/unpin
   * Unpins a conversation from the top of the chat list for the user.
   */
  async unpinConversation(roomId: string): Promise<{ success: boolean; conversation_id: string; is_pinned: boolean }> {
    return apiClient<{ success: boolean; conversation_id: string; is_pinned: boolean }>('/api/conversations/unpin', {
      method: 'POST',
      body: JSON.stringify({
        conversation_id: roomId,
        room_id: roomId,
        id: roomId,
      }),
    });
  },

  /**
   * POST /api/conversations/clear
   * Membersihkan riwayat untuk user ini saja (cleared_at). Lawan bicara tidak terpengaruh dan
   * percakapan muncul lagi di daftar bila ada pesan baru. Handler backend membaca `id` / `conversation_id`.
   */
  async clearConversation(roomId: string, options?: RequestOptions): Promise<{ success: boolean; id: string }> {
    if (appConfigStore.getFollowEnabled()) return apiClient<{ success: boolean; id: string }>(`/api/conversations?id=${encodeURIComponent(roomId)}`, { ...options, method: 'DELETE' });
    return apiClient<{ success: boolean; id: string }>('/api/conversations/clear', {
      ...options,
      method: 'POST',
      body: JSON.stringify({ conversation_id: roomId, id: roomId }),
    });
  },
};
