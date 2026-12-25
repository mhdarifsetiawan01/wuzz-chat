/**
 * Pure helper untuk manajemen draf Edit Profil (deteksi perubahan, ringkasan, dan payload).
 * Dipisahkan dari komponen React Native agar 100% dapat diuji dengan unit test Node.
 */

import type { UserMetadata } from '../api/types';

export type PrivacyScope = 'everyone' | 'friends';

export interface ProfileDraft {
  displayName: string;
  avatarUrl: string;
  bio: string;
  role: string;
  location: string;
  website: string;
  instagram: string;
  youtube: string;
  linkedin: string;
  tiktok: string;
  isPrivateAccount: boolean;
  allowDM: PrivacyScope;
  allowCalls: PrivacyScope;
}

export interface ProfileDraftSource {
  currentDisplayName: string;
  currentAvatarUrl?: string;
  currentBio?: string;
  currentRole?: string;
  currentIsPrivateAccount?: boolean;
  currentMetadata?: UserMetadata;
}

export function createProfileDraft(source: ProfileDraftSource): ProfileDraft {
  const meta = source.currentMetadata || {};
  return {
    displayName: source.currentDisplayName || '',
    avatarUrl: source.currentAvatarUrl || '',
    bio: source.currentBio ?? meta.bio ?? '',
    role: source.currentRole ?? meta.role ?? '',
    location: meta.location || '',
    website: meta.website || '',
    instagram: meta.social_links?.instagram || '',
    youtube: meta.social_links?.youtube || '',
    linkedin: meta.social_links?.linkedin || '',
    tiktok: meta.social_links?.tiktok || '',
    isPrivateAccount: Boolean(source.currentIsPrivateAccount),
    allowDM: meta.privacy?.allow_direct_messages || 'everyone',
    allowCalls: meta.privacy?.allow_calls || 'everyone',
  };
}

export function isProfileDraftDirty(initial: ProfileDraft, current: ProfileDraft): boolean {
  return (
    initial.displayName.trim() !== current.displayName.trim() ||
    initial.avatarUrl !== current.avatarUrl ||
    initial.bio.trim() !== current.bio.trim() ||
    initial.role.trim() !== current.role.trim() ||
    initial.location.trim() !== current.location.trim() ||
    initial.website.trim() !== current.website.trim() ||
    initial.instagram.trim() !== current.instagram.trim() ||
    initial.youtube.trim() !== current.youtube.trim() ||
    initial.linkedin.trim() !== current.linkedin.trim() ||
    initial.tiktok.trim() !== current.tiktok.trim() ||
    initial.isPrivateAccount !== current.isPrivateAccount ||
    initial.allowDM !== current.allowDM ||
    initial.allowCalls !== current.allowCalls
  );
}

export function countConnectedSocialLinks(draft: ProfileDraft): number {
  return [draft.instagram, draft.youtube, draft.linkedin, draft.tiktok].filter(
    (v) => v.trim().length > 0
  ).length;
}

export function formatExtraInfoSummary(draft: ProfileDraft): string {
  const parts: string[] = [];
  if (draft.role.trim()) parts.push(draft.role.trim());
  if (draft.location.trim()) parts.push(draft.location.trim());
  if (!parts.length && draft.website.trim()) parts.push(draft.website.trim());

  const socialCount = countConnectedSocialLinks(draft);
  if (socialCount > 0) {
    parts.push(`${socialCount} sosmed`);
  }

  return parts.length > 0 ? parts.join(' · ') : 'Pekerjaan, lokasi, website, & sosmed';
}

export function formatPrivacySummary(draft: ProfileDraft): string {
  const visibility = draft.isPrivateAccount ? 'Akun Privat' : 'Publik';
  const dmLabel = draft.allowDM === 'everyone' ? 'Semua' : 'Teman';
  const callLabel = draft.allowCalls === 'everyone' ? 'Semua' : 'Teman';
  if (dmLabel === callLabel) {
    return `${visibility} · DM & Telepon: ${dmLabel}`;
  }
  return `${visibility} · DM: ${dmLabel} · Telp: ${callLabel}`;
}

export function buildProfileUpdatePayload(
  draft: ProfileDraft,
  currentMetadata?: UserMetadata,
  includeLegacyContactPrivacy = true
) {
  const updatedMetadata: UserMetadata = {
    ...(currentMetadata || {}),
    bio: draft.bio.trim(),
    role: draft.role.trim(),
    location: draft.location.trim(),
    website: draft.website.trim(),
    social_links: {
      ...(currentMetadata?.social_links || {}),
      instagram: draft.instagram.trim(),
      youtube: draft.youtube.trim(),
      linkedin: draft.linkedin.trim(),
      tiktok: draft.tiktok.trim(),
    },
    privacy: {
      ...(currentMetadata?.privacy || {}),
      allow_direct_messages: draft.allowDM,
      allow_calls: draft.allowCalls,
    },
  };

  if (!includeLegacyContactPrivacy && updatedMetadata.privacy) {
    delete updatedMetadata.privacy.allow_direct_messages;
    delete updatedMetadata.privacy.allow_calls;
  }

  return {
    display_name: draft.displayName.trim(),
    avatar_url: draft.avatarUrl,
    bio: draft.bio.trim(),
    role: draft.role.trim(),
    is_private_account: includeLegacyContactPrivacy ? draft.isPrivateAccount : undefined,
    metadata: updatedMetadata,
  };
}
