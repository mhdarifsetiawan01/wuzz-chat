export interface OrphanHeirCandidate {
  user_id: string
  username: string
  display_name: string
  role: string
  joined_at: string
}

export interface OrphanGroupItem {
  id: string
  tenant_id: string
  title: string
  is_public: boolean
  status: string
  created_by: string
  created_at: string
  updated_at: string
  member_count: number
  admin_count: number
  message_count: number
  media_count: number
  subgroup_count: number
  active_invite_links: number
  paid_group_enabled: boolean
  held_escrow_count: number
  star_txn_refs: number
  active_live_sessions: number
  suggested_heir?: OrphanHeirCandidate | null
}

export interface OrphanGroupsSummary {
  empty_count: number
  member_count: number
  total_count: number
}

export interface OrphanGroupsReport {
  generated_at: string
  truncated: boolean
  summary: OrphanGroupsSummary
  empty_groups: OrphanGroupItem[]
  member_groups: OrphanGroupItem[]
}

const FORMULA_PREFIX = /^[=+\-@\t\r]/

export function escapeCsvCell(raw: string | number | boolean | null | undefined): string {
  let str = raw === null || raw === undefined ? '' : String(raw)
  if (FORMULA_PREFIX.test(str)) {
    str = `'${str}`
  }
  const escaped = str.replace(/"/g, '""')
  return `"${escaped}"`
}

export function buildOrphanGroupsCSV(report: OrphanGroupsReport): string {
  const headers = [
    'category',
    'id',
    'tenant_id',
    'title',
    'is_public',
    'status',
    'created_by',
    'created_at',
    'member_count',
    'admin_count',
    'message_count',
    'media_count',
    'subgroup_count',
    'active_invite_links',
    'paid_group_enabled',
    'held_escrow_count',
    'star_txn_refs',
    'active_live_sessions',
    'suggested_heir_user_id',
    'suggested_heir_username',
    'suggested_heir_role',
  ]

  const rows: string[] = [headers.map(escapeCsvCell).join(',')]
  const pushItem = (category: 'empty' | 'member', g: OrphanGroupItem) => {
    const heir = g.suggested_heir
    rows.push(
      [
        category,
        g.id,
        g.tenant_id,
        g.title,
        g.is_public ? 'public' : 'private',
        g.status,
        g.created_by,
        g.created_at,
        g.member_count,
        g.admin_count,
        g.message_count,
        g.media_count,
        g.subgroup_count,
        g.active_invite_links,
        g.paid_group_enabled ? 'yes' : 'no',
        g.held_escrow_count,
        g.star_txn_refs,
        g.active_live_sessions,
        heir?.user_id ?? '',
        heir?.username ?? '',
        heir?.role ?? '',
      ]
        .map(escapeCsvCell)
        .join(','),
    )
  }

  for (const g of report.empty_groups) pushItem('empty', g)
  for (const g of report.member_groups) pushItem('member', g)
  return rows.join('\n')
}
