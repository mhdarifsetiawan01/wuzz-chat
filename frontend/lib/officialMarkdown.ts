// Parser markdown ringan murni AST untuk pengumuman resmi WuzzChat.
// 100% bebas injeksi HTML mentah sehingga aman dari XSS di Web Admin & Mobile.

export type OfficialInlineSpan =
  | { type: 'text'; text: string }
  | { type: 'bold'; text: string }
  | { type: 'italic'; text: string }

export type OfficialBlock =
  | { type: 'heading'; spans: OfficialInlineSpan[] }
  | { type: 'bullet'; spans: OfficialInlineSpan[] }
  | { type: 'numbered'; index: string; spans: OfficialInlineSpan[] }
  | { type: 'paragraph'; spans: OfficialInlineSpan[] }

const YOUTUBE_ID_RE = /^[A-Za-z0-9_-]{11}$/
const ALLOWED_YOUTUBE_HOSTS = new Set([
  'youtube.com',
  'www.youtube.com',
  'm.youtube.com',
  'youtu.be',
  'music.youtube.com',
])

export function parseInlineSpans(line: string): OfficialInlineSpan[] {
  const spans: OfficialInlineSpan[] = []
  let i = 0
  let buf = ''

  const flush = () => {
    if (buf.length > 0) {
      spans.push({ type: 'text', text: buf })
      buf = ''
    }
  }

  while (i < line.length) {
    if (line[i] === '*' && line[i + 1] === '*') {
      const end = line.indexOf('**', i + 2)
      if (end > i + 2) {
        flush()
        spans.push({ type: 'bold', text: line.slice(i + 2, end) })
        i = end + 2
        continue
      }
    }
    if (line[i] === '*') {
      const end = line.indexOf('*', i + 1)
      if (end > i + 1 && line[i + 1] !== ' ') {
        flush()
        spans.push({ type: 'italic', text: line.slice(i + 1, end) })
        i = end + 1
        continue
      }
    }
    buf += line[i]
    i += 1
  }
  flush()
  return spans.length > 0 ? spans : [{ type: 'text', text: '' }]
}

export function parseOfficialMarkdown(raw: string): OfficialBlock[] {
  const normalized = (raw || '').replace(/\r/g, '')
  const lines = normalized.split('\n')
  const blocks: OfficialBlock[] = []

  for (const rawLine of lines) {
    const trimmed = rawLine.trim()
    if (!trimmed) continue

    if (trimmed.startsWith('### ')) {
      blocks.push({ type: 'heading', spans: parseInlineSpans(trimmed.slice(4).trim()) })
      continue
    }
    if (trimmed.startsWith('## ')) {
      blocks.push({ type: 'heading', spans: parseInlineSpans(trimmed.slice(3).trim()) })
      continue
    }
    if (trimmed.startsWith('- ') || trimmed.startsWith('• ')) {
      blocks.push({ type: 'bullet', spans: parseInlineSpans(trimmed.slice(2).trim()) })
      continue
    }
    const numMatch = trimmed.match(/^(\d{1,2})\.\s+(.+)$/)
    if (numMatch) {
      blocks.push({ type: 'numbered', index: numMatch[1], spans: parseInlineSpans(numMatch[2].trim()) })
      continue
    }
    blocks.push({ type: 'paragraph', spans: parseInlineSpans(trimmed) })
  }

  return blocks
}

export function extractYouTubeId(raw: string): string | null {
  const trimmed = (raw || '').trim()
  if (!trimmed || trimmed.length > 512) return null
  if (/[\x00-\x1f\x7f]/.test(trimmed)) return null
  if (YOUTUBE_ID_RE.test(trimmed)) return trimmed

  let u: URL
  try {
    u = new URL(trimmed)
  } catch {
    return null
  }
  if (u.protocol !== 'https:' && u.protocol !== 'http:') return null
  if (u.username || u.password) return null
  const host = u.hostname.toLowerCase()
  if (!ALLOWED_YOUTUBE_HOSTS.has(host)) return null

  let candidate = ''
  if (host === 'youtu.be') {
    candidate = u.pathname.replace(/^\/+/, '').split('/')[0] || ''
  } else {
    const p = u.pathname.replace(/^\/+/, '')
    if (p === 'watch' || p.startsWith('watch/')) {
      candidate = u.searchParams.get('v') || ''
    } else if (p.startsWith('shorts/')) {
      candidate = p.slice('shorts/'.length).split('/')[0] || ''
    } else if (p.startsWith('embed/')) {
      candidate = p.slice('embed/'.length).split('/')[0] || ''
    } else if (p.startsWith('live/')) {
      candidate = p.slice('live/'.length).split('/')[0] || ''
    }
  }
  return YOUTUBE_ID_RE.test(candidate) ? candidate : null
}

export function stripMarkdownForSnippet(raw: string): string {
  return (raw || '')
    .replace(/\*\*/g, '')
    .replace(/\*/g, '')
    .replace(/^#{2,3}\s+/gm, '')
    .replace(/^[-•]\s+/gm, '')
    .replace(/\r/g, '')
    .replace(/\n+/g, ' ')
    .trim()
}
