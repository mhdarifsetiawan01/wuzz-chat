import { apiClient, RequestOptions } from './client';

export type DMPrivacy = 'everyone' | 'friends' | 'followers';
export type CallPrivacy = DMPrivacy | 'nobody';
export type FollowStatus = 'none' | 'pending' | 'accepted';
export type FollowList = 'followers' | 'following' | 'incoming' | 'outgoing';
export interface ContactPrivacy {
  is_private_account: boolean;
  dm_privacy: DMPrivacy;
  call_privacy: CallPrivacy;
}
export interface Relationship {
  target_id: string;
  outgoing_status: FollowStatus;
  incoming_status: FollowStatus;
  outgoing_request_id?: string;
  incoming_request_id?: string;
  is_mutual: boolean;
  is_private_account: boolean;
  blocked_by_me: boolean;
  can_start_dm: boolean;
  can_send_dm: boolean;
  can_call: boolean;
}
export interface FollowItem {
  user: { id: string; username: string; display_name: string; avatar_url?: string; is_verified: boolean };
  status: 'accepted' | 'pending';
  request_id?: string;
  follow_id?: string;
  created_at: string;
}
export interface FollowPage { items: FollowItem[]; next_cursor: string | null; has_more: boolean }
export interface FollowCounts { follower_count: number; following_count?: number }
const id = encodeURIComponent;

export const followsApi = {
  status: (target: string, options?: RequestOptions) => apiClient<Relationship>(`/api/follows/status/${id(target)}`, options),
  follow: (target: string, options?: RequestOptions) => apiClient<Relationship>(`/api/follows/${id(target)}`, { ...options, method: 'PUT', body: '{}' }),
  unfollow: (target: string, options?: RequestOptions) => apiClient<void>(`/api/follows/${id(target)}`, { ...options, method: 'DELETE' }),
  removeFollower: (userId: string, followId: string, options?: RequestOptions) =>
    apiClient<void>(`/api/follows/followers/${id(userId)}?follow_id=${id(followId)}`, { ...options, method: 'DELETE' }),
  review: (request: string, decision: 'accept' | 'decline', options?: RequestOptions) =>
    apiClient<Relationship>(`/api/follows/requests/${id(request)}`, { ...options, method: 'PATCH', body: JSON.stringify({ decision }) }),
  list: (kind: FollowList, cursor?: string | null, options?: RequestOptions, limit = 50) => {
    const query = new URLSearchParams({ limit: String(limit) });
    if (cursor) query.set('cursor', cursor);
    const path = kind === 'incoming' || kind === 'outgoing' ? `requests?direction=${kind}&${query}` : `${kind}?${query}`;
    return apiClient<FollowPage>(`/api/follows/${path}`, options);
  },
  privacy: (options?: RequestOptions) => apiClient<ContactPrivacy>('/api/auth/me/contact-privacy', options),
  patchPrivacy: (patch: Partial<ContactPrivacy>, options?: RequestOptions) =>
    apiClient<ContactPrivacy>('/api/auth/me/contact-privacy', { ...options, method: 'PATCH', body: JSON.stringify(patch) }),
  revokeReply: (room: string, options?: RequestOptions) =>
    apiClient<void>(`/api/conversations/${id(room)}/reply-permission`, { ...options, method: 'DELETE' }),
  prepareCall: (target: string, options?: RequestOptions) => apiClient<{ room_id: string }>('/api/calls/prepare', {
    ...options, method: 'POST', body: JSON.stringify({ target_user_id: target }),
  }),
};
