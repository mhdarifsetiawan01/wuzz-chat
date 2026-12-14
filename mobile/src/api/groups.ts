/**
 * WuzzChat Groups API Endpoints
 * Conforms to docs/openapi.yaml & backend/internal/api/group_handler.go
 */

import { apiClient } from './client';
import {
  CreateGroupRequest,
  CreateGroupResponse,
  UpdateGroupInfoRequest,
  GroupDetails,
  GroupMember,
} from './types';

export const groupsApi = {
  /**
   * POST /api/groups
   * Creates a new group conversation.
   */
  async createGroup(input: CreateGroupRequest): Promise<CreateGroupResponse> {
    return apiClient<CreateGroupResponse>('/api/groups', {
      method: 'POST',
      body: JSON.stringify(input),
    });
  },

  /**
   * GET /api/groups/{id}
   * Retrieves group details and member metadata.
   */
  async getGroupDetails(groupId: string, signal?: AbortSignal): Promise<GroupDetails> {
    return apiClient<GroupDetails>(`/api/groups/${encodeURIComponent(groupId)}`, {
      signal,
      method: 'GET',
    });
  },

  /**
   * GET /api/groups/{id}/members
   * Retrieves list of all members in the group.
   */
  async getGroupMembers(groupId: string, signal?: AbortSignal): Promise<GroupMember[]> {
    return apiClient<GroupMember[]>(`/api/groups/${encodeURIComponent(groupId)}/members`, {
      signal,
      method: 'GET',
    });
  },

  /**
   * POST /api/groups/{id}/members
   * Adds new members to the group (Admin / Creator only).
   */
  async addGroupMembers(
    groupId: string,
    memberIds: string[]
  ): Promise<{ success: boolean; message: string }> {
    return apiClient<{ success: boolean; message: string }>(
      `/api/groups/${encodeURIComponent(groupId)}/members`,
      {
        method: 'POST',
        body: JSON.stringify({ member_ids: memberIds }),
      }
    );
  },

  /**
   * DELETE /api/groups/{id}/members/{userId}
   * Removes a member from group (Kick) or allows current user to Leave Group.
   */
  async removeGroupMember(
    groupId: string,
    targetUserId: string
  ): Promise<{ success: boolean; message: string }> {
    return apiClient<{ success: boolean; message: string }>(
      `/api/groups/${encodeURIComponent(groupId)}/members/${encodeURIComponent(targetUserId)}`,
      {
        method: 'DELETE',
      }
    );
  },

  /**
   * PATCH /api/groups/{id}
   * Updates group info & visibility (Creator / Admin only).
   * An empty group_username clears it; a private group never keeps a username.
   */
  async updateGroupInfo(
    groupId: string,
    input: UpdateGroupInfoRequest
  ): Promise<{ success: boolean; message: string }> {
    return apiClient<{ success: boolean; message: string }>(
      `/api/groups/${encodeURIComponent(groupId)}`,
      {
        method: 'PATCH',
        body: JSON.stringify(input),
      }
    );
  },

  /**
   * PATCH /api/groups/{id}/members/{userId}/role
   * Updates a member's role (admin / member) (Creator / Admin only).
   */
  async updateMemberRole(
    groupId: string,
    targetUserId: string,
    role: 'admin' | 'member'
  ): Promise<{ success: boolean; message: string }> {
    return apiClient<{ success: boolean; message: string }>(
      `/api/groups/${encodeURIComponent(groupId)}/members/${encodeURIComponent(targetUserId)}/role`,
      {
        method: 'PATCH',
        body: JSON.stringify({ role }),
      }
    );
  },

  /**
   * Convenience helper to leave group.
   * Calls DELETE /api/groups/{id}/members/{currentUserId}.
   */
  async leaveGroup(
    groupId: string,
    currentUserId: string
  ): Promise<{ success: boolean; message: string }> {
    return this.removeGroupMember(groupId, currentUserId);
  },

  /**
   * GET /api/groups/search?q=...
   * Searches public groups by title or handle.
   */
  async searchPublicGroups(query: string): Promise<GroupDetails[]> {
    return apiClient<GroupDetails[]>(
      `/api/groups/search?q=${encodeURIComponent(query)}`,
      {
        method: 'GET',
      }
    );
  },

  /**
   * POST /api/groups/{id}/join
   * Joins a public group.
   */
  async joinPublicGroup(groupId: string, signal?: AbortSignal): Promise<{ success: boolean; message: string }> {
    return apiClient<{ success: boolean; message: string }>(
      `/api/groups/${encodeURIComponent(groupId)}/join`,
      {
        method: 'POST',
        signal,
      }
    );
  },

  /**
   * POST /api/groups/{id}/join-request
   * Submits a join request for a public group that requires admin approval.
   */
  async requestPublicJoin(groupId: string, signal?: AbortSignal): Promise<{ group_id: string; status: 'member' | 'pending' }> {
    return apiClient<{ group_id: string; status: 'member' | 'pending' }>(
      `/api/groups/${encodeURIComponent(groupId)}/join-request`,
      { method: 'POST', signal }
    );
  },

  /**
   * DELETE /api/groups/{id}/join-request
   * Cancels a pending join request (and refunds any held escrow Stars).
   */
  async cancelPublicJoinRequest(groupId: string, signal?: AbortSignal): Promise<{ cancelled: boolean }> {
    return apiClient<{ cancelled: boolean }>(
      `/api/groups/${encodeURIComponent(groupId)}/join-request`,
      { method: 'DELETE', signal }
    );
  },

  /**
   * GET /api/groups/{id}/permissions
   * Loads group policy including default_admin_permissions (e.g. start_live).
   */
  async getGroupPermissions(groupId: string, signal?: AbortSignal): Promise<{
    group_id: string;
    default_admin_permissions?: {
      change_info?: boolean;
      delete_messages?: boolean;
      ban_users?: boolean;
      invite_users?: boolean;
      pin_messages?: boolean;
      manage_topics?: boolean;
      manage_ai?: boolean;
      promote_admins?: boolean;
      start_live?: boolean;
    };
  }> {
    return apiClient(`/api/groups/${encodeURIComponent(groupId)}/permissions`, {
      method: 'GET',
      signal,
    });
  },

  /**
   * PUT /api/groups/{id}/permissions
   * Updates group policy (Creator only for default_admin_permissions).
   */
  async updateGroupPermissions(
    groupId: string,
    body: { default_admin_permissions?: Record<string, boolean> }
  ): Promise<any> {
    return apiClient(`/api/groups/${encodeURIComponent(groupId)}/permissions`, {
      method: 'PUT',
      body: JSON.stringify(body),
    });
  },
};
