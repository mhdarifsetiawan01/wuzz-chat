/**
 * Utilitas murni untuk tampilan percakapan grup ala WhatsApp dengan sentuhan WuzzChat di Web Frontend.
 * Konsisten dengan `mobile/src/utils/groupBubble.ts`.
 */

export const GROUP_CLUSTER_WINDOW_MS = 5 * 60 * 1000

export interface ClusterableMessage {
  sender_id?: string
  from?: string
  type?: string
  timestamp?: string
}

export type GroupRoleVariant = 'creator' | 'admin' | 'custom'

export interface GroupRoleBadgeInfo {
  label: string
  variant: GroupRoleVariant
}

function isSystemMsg(msg?: ClusterableMessage | null): boolean {
  if (!msg) return true
  return msg.type === 'system' || msg.from === 'server'
}

function getSenderKey(msg?: ClusterableMessage | null): string {
  if (!msg) return ''
  return (msg.sender_id || msg.from || '').trim()
}

function getTsMs(msg?: ClusterableMessage | null): number | null {
  if (!msg?.timestamp) return null
  const ms = new Date(msg.timestamp).getTime()
  return Number.isNaN(ms) ? null : ms
}

function localDayKey(ms: number): string {
  const d = new Date(ms)
  return `${d.getFullYear()}-${d.getMonth()}-${d.getDate()}`
}

export function isSameSenderCluster(
  olderMsg?: ClusterableMessage | null,
  newerMsg?: ClusterableMessage | null,
  windowMs: number = GROUP_CLUSTER_WINDOW_MS
): boolean {
  if (!olderMsg || !newerMsg) return false
  if (isSystemMsg(olderMsg) || isSystemMsg(newerMsg)) return false

  const olderSender = getSenderKey(olderMsg)
  const newerSender = getSenderKey(newerMsg)
  if (!olderSender || olderSender !== newerSender) return false

  const olderMs = getTsMs(olderMsg)
  const newerMs = getTsMs(newerMsg)
  if (olderMs === null || newerMs === null) return false
  if (localDayKey(olderMs) !== localDayKey(newerMs)) return false

  const diff = newerMs - olderMs
  return diff >= 0 && diff <= windowMs
}

export function getClusterPosition(
  olderMsg?: ClusterableMessage | null,
  currentMsg?: ClusterableMessage | null,
  newerMsg?: ClusterableMessage | null,
  windowMs: number = GROUP_CLUSTER_WINDOW_MS
): { isFirstInCluster: boolean; isLastInCluster: boolean } {
  return {
    isFirstInCluster: !isSameSenderCluster(olderMsg, currentMsg, windowMs),
    isLastInCluster: !isSameSenderCluster(currentMsg, newerMsg, windowMs),
  }
}

function formatCustomRoleLabel(raw: string): string {
  const cleaned = raw.trim().replace(/[_-]+/g, ' ').replace(/\s+/g, ' ')
  if (!cleaned) return ''
  if (cleaned.length <= 3 && /^[a-z0-9]+$/i.test(cleaned)) {
    return cleaned.toUpperCase()
  }
  const titled = cleaned
    .split(' ')
    .map((part) => (part ? part.charAt(0).toUpperCase() + part.slice(1).toLowerCase() : ''))
    .join(' ')
  return titled.length > 20 ? titled.slice(0, 20).trim() : titled
}

export function getGroupRoleBadge(role?: string | null): GroupRoleBadgeInfo | null {
  if (!role || typeof role !== 'string') return null
  const normalized = role.trim().toLowerCase()
  if (!normalized || normalized === 'member' || normalized === 'user' || normalized === 'anggota') {
    return null
  }
  if (normalized === 'creator' || normalized === 'owner') {
    return { label: 'Pembuat', variant: 'creator' }
  }
  if (normalized === 'admin') {
    return { label: 'Admin', variant: 'admin' }
  }
  const label = formatCustomRoleLabel(role)
  if (!label) return null
  return { label, variant: 'custom' }
}
