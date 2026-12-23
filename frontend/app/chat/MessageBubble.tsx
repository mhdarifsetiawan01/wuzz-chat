'use client'

import { useState, useEffect, useRef, useCallback } from 'react'
import { createPortal } from 'react-dom'
import { MessageContextMenu } from './MessageContextMenu'
import type { Message } from '@/lib/types'
import { AudioPlayerBubble } from './AudioPlayerBubble'
import { LinkPreviewCard } from './LinkPreviewCard'
import { getCachedMediaBlob, setCachedMediaBlob } from '@/lib/mediaCache'
import { getVideoThumbnailUrl } from '@/lib/videoPrep'
import { acknowledgeMediaDownload } from '@/lib/api'
import { useModalBackHandler } from '@/lib/useModalBackHandler'
import { getAvatarStyle } from '@/lib/avatarColor'
import { ReceiptIcon } from './ReceiptIcon'
import { UserAvatar } from './UserAvatar'
import { VerifiedBadge } from './VerifiedBadge'
import { getGroupRoleBadge, type GroupRoleLabelsMap } from '@/lib/groupBubble'

interface MessageBubbleProps {
  message: Message
  selfId: string
  selfNickname: string
  isDirectChat?: boolean
  isFirstInCluster?: boolean
  isLastInCluster?: boolean
  peerAvatarUrl?: string
  peerNickname?: string
  onReply?: (message: Message) => void
  onReact?: (messageId: string, emoji: string) => void
  onImageClick?: (imageUrl: string, fileName?: string) => void
  onDeleteMessage?: (messageId: string, type: 'for_me' | 'for_everyone') => void
  onEditMessage?: (message: Message) => void
  onForwardMessage?: (message: Message) => void
  isPinned?: boolean
  onPinMessage?: (message: Message) => void
  onUnpinMessage?: (messageId: string) => void
  onSenderClick?: (userId?: string, username?: string) => void
  roleLabelsMap?: GroupRoleLabelsMap
  members?: import('@/lib/types').GroupMember[]
}

const QUICK_EMOJIS = ['👍', '❤️', '😂', '😮', '😢', '🙏']

// Format timestamp menjadi HH:MM
function formatTime(iso?: string): string {
  if (!iso) return ''
  try {
    return new Date(iso).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })
  } catch {
    return ''
  }
}

// Format ukuran file bytes ke B / KB / MB
function formatFileSize(bytes?: number): string {
  if (!bytes || bytes <= 0) return ''
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

// Identifikasi metadata file (ikon, label, warna) berbasis ekstensi
function getFileMeta(fileName?: string) {
  const ext = fileName ? fileName.split('.').pop()?.toLowerCase() || '' : ''
  switch (ext) {
    case 'pdf':
      return { icon: '📕', label: 'PDF', colorClass: 'file-pdf' }
    case 'doc':
    case 'docx':
      return { icon: '📘', label: 'DOC', colorClass: 'file-doc' }
    case 'xls':
    case 'xlsx':
    case 'csv':
      return { icon: '📗', label: 'SHEET', colorClass: 'file-sheet' }
    case 'ppt':
    case 'pptx':
      return { icon: '📙', label: 'SLIDE', colorClass: 'file-slide' }
    case 'zip':
    case 'rar':
    case '7z':
    case 'tar':
    case 'gz':
      return { icon: '🗜️', label: 'ZIP', colorClass: 'file-zip' }
    case 'txt':
    case 'json':
    case 'js':
    case 'ts':
    case 'html':
    case 'css':
      return { icon: '📄', label: 'TEXT', colorClass: 'file-code' }
    default:
      return { icon: '📁', label: ext.toUpperCase() || 'FILE', colorClass: 'file-default' }
  }
}

// Render icon tanda terima pesan (WhatsApp/Telegram-style)
function renderReceipt(status?: Message['status']) {
  return <ReceiptIcon status={status} />
}

const SENDER_COLORS = ['#60a5fa', '#a78bfa', '#fb7185', '#34d399', '#fbbf24', '#38bdf8', '#e879f9', '#818cf8']

function getSenderColor(nameOrId: string = '') {
  if (!nameOrId || !nameOrId.trim()) return 'var(--accent-400)'
  let hash = 0
  const clean = nameOrId.trim().toLowerCase()
  for (let i = 0; i < clean.length; i++) {
    hash = (hash << 5) - hash + clean.charCodeAt(i)
    hash |= 0
  }
  return SENDER_COLORS[Math.abs(hash) % SENDER_COLORS.length]
}

// Render konten teks dengan highlight mention @username (DEC-013: Immutable UUID check)
function renderContentWithMentions(
  content?: string,
  mentions?: string[],
  selfId?: string,
  members?: import('@/lib/types').GroupMember[],
  selfNickname?: string
) {
  if (!content) return null
  const parts = content.split(/(@[a-zA-Z0-9_.-]+)/g)
  if (parts.length === 1) return content

  return parts.map((part, i) => {
    if (part.startsWith('@')) {
      const tagUname = part.slice(1).toLowerCase()
      // Cari member berdasarkan username untuk mengekstrak immutable user_id
      const member = members?.find(m => m.username.toLowerCase() === tagUname)
      
      // Highlight self jika user_id cocok dengan selfId (immutable check DEC-013)
      const isSelfTag = Boolean(
        selfId && (
          (member && member.user_id === selfId) ||
          (!member && mentions && mentions.includes(selfId) && Boolean(selfNickname && tagUname === selfNickname.toLowerCase()))
        )
      )

      return (
        <span
          key={i}
          className={`mention-tag ${isSelfTag ? 'mention-tag-self' : ''}`}
        >
          {part}
        </span>
      )
    }
    return part
  })
}

export function MessageBubble({
  message,
  selfId,
  selfNickname,
  isDirectChat = false,
  isFirstInCluster = true,
  isLastInCluster = true,
  peerAvatarUrl = '',
  peerNickname = '',
  onReply,
  onReact,
  onImageClick,
  onDeleteMessage,
  onEditMessage,
  onForwardMessage,
  isPinned = false,
  onPinMessage,
  onUnpinMessage,
  onSenderClick,
  roleLabelsMap,
  members,
}: MessageBubbleProps) {
  const isSystem = message.type === 'system' || message.from === 'server'
  // Deteksi khusus: pesan notifikasi perubahan kode keamanan E2EE
  const isSecurityNotice = isSystem && Boolean(message.id?.startsWith('security-notice-'))
  const [isExpanded, setIsExpanded] = useState(false)
  const [isReaderModalOpen, setIsReaderModalOpen] = useState(false)
  const [isDeleteModalOpen, setIsDeleteModalOpen] = useState(false)
  const [remainingSeconds, setRemainingSeconds] = useState(0)
  const [isDeleting, setIsDeleting] = useState(false)

  // Context menu state
  const [contextMenu, setContextMenu] = useState<{ x: number; y: number } | null>(null)
  const longPressTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null)
  const longPressFiredRef = useRef(false)
  const touchMovedRef = useRef(false)

  // Deteksi mobile (touch-primary device)
  const isMobile = typeof window !== 'undefined' && window.matchMedia('(pointer: coarse)').matches

  const handleCloseDelete = useModalBackHandler(
    isDeleteModalOpen,
    () => setIsDeleteModalOpen(false),
    'msg_delete_modal'
  )
  const handleCloseReader = useModalBackHandler(
    isReaderModalOpen,
    () => setIsReaderModalOpen(false),
    'msg_reader_modal'
  )

  // Media Offline Caching & Expiration State (Store-and-Forward)
  const [resolvedMediaUrl, setResolvedMediaUrl] = useState<string | null>(null)
  const videoAckedRef = useRef(false)
  const [isMediaExpired, setIsMediaExpired] = useState(false)
  const [isMediaLoading, setIsMediaLoading] = useState(false)

  // Penentuan self yang andal: utamakan UUID pengirim (immutable), fallback ke kecocokan nickname
  const msgSenderId = message.from || message.sender_id
  const isSelf = isSystem
    ? false
    : (msgSenderId && selfId && msgSenderId === selfId)
      ? true
      : Boolean(message.nickname && selfNickname && message.nickname === selfNickname)

  // Timer countdown untuk 'Hapus untuk Semua Orang' (1 menit / 60 detik batas waktu)
  useEffect(() => {
    if (!isDeleteModalOpen) return

    const calculateRemaining = () => {
      if (!message.timestamp) return 0
      const ageMs = Date.now() - new Date(message.timestamp).getTime()
      const rem = Math.max(0, Math.ceil((60000 - ageMs) / 1000))
      return rem
    }

    setRemainingSeconds(calculateRemaining())

    const timer = setInterval(() => {
      const rem = calculateRemaining()
      setRemainingSeconds(rem)
    }, 1000)

    return () => clearInterval(timer)
  }, [isDeleteModalOpen, message.timestamp])

  const canDeleteForEveryone = isSelf && remainingSeconds > 0 && !message.is_deleted

  // Batas waktu edit: 15 menit dari pengiriman pesan (hanya pengirim dan bukan media/deleted)
  const isWithin15Min = message.timestamp
    ? (Date.now() - new Date(message.timestamp).getTime()) < 15 * 60 * 1000
    : false
  const canEdit = isSelf && !message.is_deleted && !message.media_url && isWithin15Min

  const handleDeleteConfirm = async (type: 'for_me' | 'for_everyone') => {
    if (!message.id || !onDeleteMessage) return
    setIsDeleting(true)
    try {
      await onDeleteMessage(message.id, type)
      setIsDeleteModalOpen(false)
    } finally {
      setIsDeleting(false)
    }
  }

  // Resolusi Caching IndexedDB untuk Media (WhatsApp-Style)
  useEffect(() => {
    if (!message.media_url) return

    let isMounted = true
    let createdBlobUrl: string | null = null

    async function resolveMedia() {
      const targetUrl = message.media_url!
      
      // 1. Cek apakah binary blob sudah tersimpan di IndexedDB browser lokal
      const cachedBlob = await getCachedMediaBlob(targetUrl)
      if (cachedBlob) {
        if (isMounted) {
          createdBlobUrl = URL.createObjectURL(cachedBlob)
          setResolvedMediaUrl(createdBlobUrl)
          setIsMediaExpired(false)
        }
        return
      }

      // Video: tidak diunduh otomatis (hemat kuota). Diputar bertahap langsung dari URL; ACK dikirim saat pertama diputar.
      if (message.media_type === 'video') {
        if (!isMounted) return
        if (message.media_status === 'expired') {
          setIsMediaExpired(true)
        } else {
          setResolvedMediaUrl(targetUrl)
          setIsMediaExpired(false)
        }
        return
      }

      // 2. Jika tidak ada di lokal dan status di server sudah 'expired', tandai expired
      if (message.media_status === 'expired') {
        if (isMounted) {
          setIsMediaExpired(true)
        }
        return
      }

      // 3. Jika belum di-cache dan belum expired di server, unduh dan simpan ke IndexedDB
      if (isMounted) setIsMediaLoading(true)
      const isSafeInternalUploadUrl = (raw: string): boolean => {
        if (typeof window === 'undefined') return false
        try {
          const parsed = new URL(raw, window.location.origin)
          return (
            parsed.origin === window.location.origin &&
            (parsed.protocol === 'https:' || parsed.protocol === 'http:') &&
            parsed.pathname.startsWith('/uploads/')
          )
        } catch {
          return false
        }
      }
      const isSafeHrefUrl = (raw: string): boolean => {
        if (typeof window === 'undefined') return false
        try {
          const parsed = new URL(raw, window.location.origin)
          return parsed.protocol === 'https:' || parsed.protocol === 'http:' || parsed.protocol === 'blob:'
        } catch {
          return false
        }
      }
      try {
        const token = typeof window !== 'undefined' ? localStorage.getItem('wuzz_auth_token') : null
        const headers: Record<string, string> = {}
        if (isSafeInternalUploadUrl(targetUrl) && token) {
          headers['Authorization'] = `Bearer ${token}`
        }

        const res = await fetch(targetUrl, { headers })
        if (!res.ok) {
          // Jika file fisik sudah dihapus dari server (404/410)
          if (res.status === 404 || res.status === 410) {
            if (isMounted) {
              setIsMediaExpired(true)
              setIsMediaLoading(false)
            }
          } else {
            if (isMounted) {
              setResolvedMediaUrl(isSafeHrefUrl(targetUrl) ? targetUrl : null)
              setIsMediaLoading(false)
            }
          }
          return
        }

        const blob = await res.blob()
        // Simpan ke IndexedDB lokal
        await setCachedMediaBlob(targetUrl, blob, blob.type, message.file_name)

        // Kirim ACK ke backend bahwa media sudah selesai diunduh oleh client
        if (message.id && !isSelf) {
          acknowledgeMediaDownload(message.id, message.room)
        }

        if (isMounted) {
          createdBlobUrl = URL.createObjectURL(blob)
          setResolvedMediaUrl(createdBlobUrl)
          setIsMediaExpired(false)
          setIsMediaLoading(false)
        }
      } catch {
        if (isMounted) {
          // Fallback gunakan remote URL langsung jika fetch blob gagal namun skema URL aman
          setResolvedMediaUrl(isSafeHrefUrl(targetUrl) ? targetUrl : null)
          setIsMediaLoading(false)
        }
      }
    }

    resolveMedia()

    return () => {
      isMounted = false
      if (createdBlobUrl) {
        URL.revokeObjectURL(createdBlobUrl)
      }
    }
  }, [message.media_url, message.media_status, message.id, message.room, message.file_name, isSelf])

  // Cek apakah pesan tergolong panjang (> 300 karakter atau > 7 baris)
  const isLongMessage = !isSystem && Boolean(
    (message.content && message.content.length > 300) ||
    (message.content && message.content.split('\n').length > 7)
  )

  const rowClass = isSystem
    ? isSecurityNotice ? 'system security-notice' : 'system'
    : isSelf ? 'self' : 'peer'
  const isGroupMessage = !isSystem && !isDirectChat
  const groupMember = isGroupMessage && msgSenderId
    ? members?.find((m) => m.user_id === msgSenderId)
    : undefined
  let resolvedSenderName = message.nickname || message.from || '?'
  if (isGroupMessage) {
    resolvedSenderName = groupMember?.display_name || message.nickname || message.from || '?'
  } else if (isDirectChat) {
    resolvedSenderName = peerNickname || message.nickname || '?'
  }
  const resolvedAvatarUrl = isDirectChat
    ? peerAvatarUrl
    : (groupMember?.avatar_url || message.avatar_url)
  const resolvedIsVerified = isGroupMessage
    ? Boolean(groupMember?.is_verified || message.is_verified)
    : false
  let resolvedRole: string | undefined
  if (isGroupMessage) {
    if (groupMember?.role && groupMember.role !== 'member') {
      resolvedRole = groupMember.role
    } else {
      resolvedRole = message.sender_role || groupMember?.role
    }
  }
  const roleBadge = isGroupMessage && !isSelf ? getGroupRoleBadge(resolvedRole, roleLabelsMap) : null
  const clusterClasses = isGroupMessage
    ? ` group-chat ${isFirstInCluster ? 'cluster-head' : 'cluster-cont'} ${isLastInCluster ? 'cluster-tail' : 'cluster-mid'}`
    : ''
  const avatarRingClass =
    roleBadge && roleBadge.hasAvatarRing
      ? `avatar-ring-${roleBadge.variant}`
      : 'avatar-ring-default'
  const handleSenderProfileClick = () => {
    if (!onSenderClick || !isGroupMessage || isSelf) return
    onSenderClick(groupMember?.user_id || msgSenderId, groupMember?.username || message.sender_username)
  }
  const renderPeerAvatar = () => {
    if (isSystem || isSelf) return null
    if (isGroupMessage) {
      if (!isFirstInCluster) {
        return <div className="message-peer-avatar-spacer" aria-hidden="true" />
      }
      return (
        <button
          type="button"
          className={`message-peer-avatar-btn ${avatarRingClass}`}
          onClick={handleSenderProfileClick}
          aria-label={`Lihat profil ${resolvedSenderName}`}
          title={`Lihat profil ${resolvedSenderName}`}
        >
          <UserAvatar
            avatarUrl={resolvedAvatarUrl}
            name={resolvedSenderName}
            id={msgSenderId}
            size={30}
            fontSize="0.75rem"
            className="message-peer-avatar"
          />
        </button>
      )
    }
    return (
      <UserAvatar
        avatarUrl={resolvedAvatarUrl}
        name={resolvedSenderName}
        id={message.from}
        size={28}
        fontSize="0.75rem"
        className="message-peer-avatar"
      />
    )
  }
  const renderGroupSenderHeader = () => {
    if (!isGroupMessage || isSelf || !isFirstInCluster || !resolvedSenderName) return null
    return (
      <button
        type="button"
        className="message-sender-header-btn"
        onClick={handleSenderProfileClick}
        aria-label={`Lihat profil ${resolvedSenderName}`}
      >
        <span className="message-sender-identity">
          <span
            className="message-sender-name"
            style={{ color: getSenderColor(msgSenderId || resolvedSenderName) }}
          >
            {resolvedSenderName}
          </span>
          {resolvedIsVerified && <VerifiedBadge size={13} />}
        </span>
        {roleBadge && (
          <span className={`message-role-pill role-pill-${roleBadge.variant}`}>
            {roleBadge.label}
          </span>
        )}
      </button>
    )
  }
  const time = formatTime(message.timestamp)

  // Tampilan jika pesan telah ditarik / dihapus (WhatsApp style)
  if (message.is_deleted) {
    return (
      <div
        id={message.id ? `msg-${message.id}` : undefined}
        className={`message-row ${rowClass}${clusterClasses}`}
        role="listitem"
      >
        <div className="message-row-inner">
          {renderPeerAvatar()}
          <div className="message-content-wrapper">
            <div className="message-bubble-wrapper">
              <div className="message-bubble deleted-bubble">
                <div className="message-deleted-text">
                  <span>🚫</span>
                  <span>Pesan ini telah dihapus</span>
                </div>
                <div className="message-meta-row">
                  {time && (
                    <span className="message-meta" aria-label={`Dihapus pukul ${time}`}>
                      {time}
                    </span>
                  )}
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    )
  }

  const handleQuickReact = (emoji: string) => {
    if (message.id && onReact) {
      onReact(message.id, emoji)
    }
  }

  const handleReplyClick = () => {
    if (onReply) {
      onReply(message)
    }
  }

  // ── Context Menu Handlers ────────────────────────────────────────
  const handleContextMenu = useCallback((e: React.MouseEvent) => {
    if (isSystem || !message.id) return
    e.preventDefault()
    e.stopPropagation()
    setContextMenu({ x: e.clientX, y: e.clientY })
  }, [isSystem, message.id])

  const handleTouchStart = useCallback((e: React.TouchEvent) => {
    if (isSystem || !message.id) return
    longPressFiredRef.current = false
    touchMovedRef.current = false
    const touch = e.touches[0]
    longPressTimerRef.current = setTimeout(() => {
      if (!touchMovedRef.current) {
        longPressFiredRef.current = true
        // Posisi tengah layar untuk bottom sheet (tidak perlu koordinat tepat)
        setContextMenu({ x: touch.clientX, y: touch.clientY })
      }
    }, 500)
  }, [isSystem, message.id])

  const handleTouchEnd = useCallback((e: React.TouchEvent) => {
    if (longPressTimerRef.current) {
      clearTimeout(longPressTimerRef.current)
      longPressTimerRef.current = null
    }
    // Cegah tap biasa memicu link/action jika long press baru saja fired
    if (longPressFiredRef.current) {
      e.preventDefault()
    }
  }, [])

  const handleTouchMove = useCallback(() => {
    touchMovedRef.current = true
    if (longPressTimerRef.current) {
      clearTimeout(longPressTimerRef.current)
      longPressTimerRef.current = null
    }
  }, [])

  const handleQuoteClick = (e: React.MouseEvent) => {
    e.stopPropagation()
    const targetId = message.reply_to?.id
    if (!targetId) return

    const targetEl = document.getElementById(`msg-${targetId}`)
    if (targetEl) {
      targetEl.scrollIntoView({ behavior: 'smooth', block: 'center' })
      targetEl.classList.remove('highlight-pulse')
      void targetEl.offsetWidth
      targetEl.classList.add('highlight-pulse')
      setTimeout(() => {
        targetEl.classList.remove('highlight-pulse')
      }, 2000)
    }
  }

  const effectiveMediaUrl = resolvedMediaUrl || message.media_url

  return (
    <div
      id={message.id ? `msg-${message.id}` : undefined}
      className={`message-row ${rowClass}${clusterClasses}`}
      role="listitem"
    >
      <div className="message-row-inner">
        {renderPeerAvatar()}

        <div className="message-content-wrapper">
          <div
            className="message-bubble-wrapper"
            onContextMenu={handleContextMenu}
            onTouchStart={handleTouchStart}
            onTouchEnd={handleTouchEnd}
            onTouchMove={handleTouchMove}
          >
        <div className={`message-bubble ${selfId && message.mentions?.includes(selfId) ? 'message-bubble-mentioned' : ''}`}>
          {renderGroupSenderHeader()}

          {/* Label Disematkan / Pinned Indicator */}
          {isPinned && (
            <div className="message-pinned-badge" title="Pesan ini disematkan di percakapan">
              <span>📌</span>
              <span>Disematkan</span>
            </div>
          )}

          {/* Label Diteruskan / Forwarded Indicator */}
          {message.is_forwarded && (
            <div className="message-forwarded-badge" title="Pesan ini diteruskan">
              <span className="forwarded-icon">↪</span>
              <span className="forwarded-text">Diteruskan</span>
            </div>
          )}

          {/* Quoted / Reply Preview Block */}
          {message.reply_to && (
            <div
              className="message-quote-box"
              onClick={handleQuoteClick}
              role="button"
              tabIndex={0}
              title="Klik untuk melompat ke pesan yang dibalas"
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault()
                  handleQuoteClick(e as unknown as React.MouseEvent)
                }
              }}
            >
              <span className="quote-sender">{message.reply_to.nickname || 'Pengguna'}</span>
              <span className="quote-text">{message.reply_to.content}</span>
            </div>
          )}

          {/* Tampilan Media Kedaluwarsa (Expired State - WhatsApp style) */}
          {message.media_url && isMediaExpired && !resolvedMediaUrl && (
            <div className="message-expired-media-box">
              <span className="expired-media-icon">⌛</span>
              <div className="expired-media-info">
                <strong>Media telah kedaluwarsa</strong>
                <span>File sudah tidak tersedia di server</span>
              </div>
            </div>
          )}

          {/* Pratinjau Gambar jika ada dan tidak expired */}
          {message.media_url && message.media_type === 'image' && !isMediaExpired && (
            <div
              className="message-image-wrapper"
              onClick={() => onImageClick?.(effectiveMediaUrl!, message.file_name)}
              role="button"
              tabIndex={0}
              title="Klik untuk memperbesar gambar"
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === ' ') {
                  e.preventDefault()
                  onImageClick?.(effectiveMediaUrl!, message.file_name)
                }
              }}
            >
              {isMediaLoading && (
                <div className="media-loading-overlay">
                  <span>Memuat gambar... ⏳</span>
                </div>
              )}
              <img
                src={effectiveMediaUrl!}
                alt={message.file_name || 'Foto terlampir'}
                className="message-image-img"
                loading="lazy"
              />
            </div>
          )}

          {/* Pratinjau Video: diputar bertahap dari URL, poster dari thumbnail turunan */}
          {message.media_url && message.media_type === 'video' && !isMediaExpired && effectiveMediaUrl && (
            <div className="message-video-wrapper">
              <video
                className="message-video"
                src={effectiveMediaUrl}
                poster={getVideoThumbnailUrl(effectiveMediaUrl) || undefined}
                controls
                playsInline
                preload={effectiveMediaUrl.startsWith('blob:') ? 'metadata' : 'none'}
                onPlay={() => {
                  if (!isSelf && message.id && !videoAckedRef.current) {
                    videoAckedRef.current = true
                    acknowledgeMediaDownload(message.id, message.room)
                  }
                }}
              >
                Browser Anda tidak mendukung pemutaran video.
              </video>
            </div>
          )}

          {/* Pratinjau Dokumen / Berkas jika tipe bukan gambar, video, atau audio */}
          {message.media_url && message.media_type !== 'image' && message.media_type !== 'video' && message.media_type !== 'audio' && !isMediaExpired && (
            <div className="message-doc-card">
              <div className={`doc-card-badge ${getFileMeta(message.file_name).colorClass}`}>
                <span className="doc-card-icon">{getFileMeta(message.file_name).icon}</span>
                <span className="doc-card-ext-label">{getFileMeta(message.file_name).label}</span>
              </div>
              <div className="doc-card-details">
                <span className="doc-card-title" title={message.file_name || 'Berkas'}>
                  {message.file_name || 'Dokumen Terlampir'}
                </span>
                <span className="doc-card-meta">
                  {formatFileSize(message.file_size)}
                </span>
              </div>
              <a
                href={(() => {
                  if (!effectiveMediaUrl) return '#'
                  try {
                    const p = new URL(effectiveMediaUrl, typeof window !== 'undefined' ? window.location.origin : 'https://localhost')
                    return p.protocol === 'https:' || p.protocol === 'http:' || p.protocol === 'blob:' ? effectiveMediaUrl : '#'
                  } catch {
                    return '#'
                  }
                })()}
                download={message.file_name || 'file'}
                target="_blank"
                rel="noopener noreferrer"
                className="doc-card-download-btn"
                title="Unduh berkas"
                onClick={(e) => e.stopPropagation()}
              >
                ⬇
              </a>
            </div>
          )}

          {/* Pratinjau Pesan Suara / Audio Voice Note */}
          {message.media_url && message.media_type === 'audio' && !isMediaExpired && (
            <AudioPlayerBubble
              audioUrl={effectiveMediaUrl!}
              fileName={message.file_name}
              isSelf={isSelf}
            />
          )}

          {/* Isi Pesan dengan Read Mode */}
          {message.content && (
            <div className={`message-text-content ${isLongMessage && !isExpanded ? 'message-text-clamped' : ''}`}>
              {renderContentWithMentions(message.content, message.mentions, selfId, members, selfNickname)}
            </div>
          )}

          {/* Pratinjau Tautan Web (OpenGraph Link Preview) — dinonaktifkan untuk DM/E2EE agar URL privat tidak bocor ke server */}
          {!isDirectChat &&
            !message.room?.startsWith('dm_') &&
            message.content &&
            !message.content.startsWith('e2ee:v1:') &&
            message.content.match(/(https?:\/\/[^\s]+)/i) && (
              <LinkPreviewCard url={message.content.match(/(https?:\/\/[^\s]+)/i)![0]} />
            )}

          {/* Tombol Aksi Read Mode / Baca Selengkapnya */}
          {isLongMessage && (
            <div className="read-more-actions">
              <button
                type="button"
                className="read-more-toggle-btn"
                onClick={() => setIsExpanded(!isExpanded)}
                aria-expanded={isExpanded}
                title={isExpanded ? 'Sembunyikan sebagian teks' : 'Baca seluruh isi teks'}
              >
                {isExpanded ? '▲ Sembunyikan' : '📖 Baca Selengkapnya'}
              </button>
              <button
                type="button"
                className="read-mode-modal-btn"
                onClick={() => setIsReaderModalOpen(true)}
                title="Buka dalam tampilan Mode Baca penuh yang nyaman"
              >
                🔍 Mode Baca
              </button>
            </div>
          )}

          {/* Timestamp & Receipt Status */}
          {!isSystem && (
            <div className="message-meta-row">
              {message.is_edited && (
                <span
                  className="msg-edited-label"
                  title={message.edited_at ? `Diedit pada ${new Date(message.edited_at).toLocaleTimeString('id-ID', { hour: '2-digit', minute: '2-digit' })}` : 'Diedit'}
                >
                  (diedit)
                </span>
              )}
              {time && (
                <span className="message-meta" aria-label={`Dikirim pukul ${time}`}>
                  {time}
                </span>
              )}
              {isSelf && (
                <span className="message-receipt" aria-label={`Status: ${message.status || 'sent'}`}>
                  {renderReceipt(message.status)}
                </span>
              )}
            </div>
          )}
        </div>

        {/* Context Menu — rendered via portal (see MessageContextMenu.tsx) */}
      </div>

      {/* Reaction Pills Badges */}
      {!isSystem && message.reactions && message.reactions.length > 0 && (
        <div className="reaction-pills-container">
          {message.reactions.map(r => {
            const hasReacted = r.users.some(u => 
              (selfId && u === selfId) || 
              Boolean(selfNickname && u.toLowerCase() === selfNickname.toLowerCase())
            )
            return (
              <button
                key={r.emoji}
                type="button"
                className={`reaction-pill ${hasReacted ? 'active' : ''}`}
                onClick={() => handleQuickReact(r.emoji)}
                title={`${r.users.join(', ')} bereaksi ${r.emoji}`}
              >
                <span className="reaction-emoji">{r.emoji}</span>
                <span className="reaction-count">{r.count}</span>
              </button>
            )
          })}
        </div>
      )}
        </div>
      </div>

      {/* Context Menu / Bottom Sheet */}
      {!isSystem && message.id && contextMenu && typeof document !== 'undefined' && (
        <MessageContextMenu
          x={contextMenu.x}
          y={contextMenu.y}
          isMobile={isMobile}
          message={message}
          isSelf={isSelf}
          canEdit={canEdit}
          isPinned={isPinned}
          selfId={selfId}
          selfNickname={selfNickname}
          onClose={() => setContextMenu(null)}
          onReact={handleQuickReact}
          onReply={handleReplyClick}
          onEdit={() => onEditMessage?.(message)}
          onForward={() => onForwardMessage?.(message)}
          onPin={() => onPinMessage?.(message)}
          onUnpin={() => onUnpinMessage?.(message.id!)}
          onDelete={() => setIsDeleteModalOpen(true)}
        />
      )}

      {/* Modal Pilihan Hapus Pesan */}
      {isDeleteModalOpen && typeof document !== 'undefined' && createPortal(
        <div
          className="modal-backdrop"
          onClick={() => !isDeleting && handleCloseDelete()}
          style={{
            position: 'fixed',
            top: 0,
            left: 0,
            right: 0,
            bottom: 0,
            width: '100vw',
            height: '100vh',
            backgroundColor: 'rgba(0, 0, 0, 0.8)',
            backdropFilter: 'blur(6px)',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            zIndex: 'var(--z-critical)',
            padding: 'var(--space-4)',
          }}
        >
          <div
            className="modal-card"
            onClick={e => e.stopPropagation()}
            style={{
              backgroundColor: 'var(--wa-bg-dark)',
              border: '1px solid rgba(255, 255, 255, 0.12)',
              borderRadius: 'var(--radius-lg)',
              width: '100%',
              maxWidth: '440px',
              display: 'flex',
              flexDirection: 'column',
              boxShadow: '0 25px 60px rgba(0, 0, 0, 0.9)',
              animation: 'fadeIn 0.2s ease',
              overflow: 'hidden',
            }}
          >
            {/* Header */}
            <div
              style={{
                display: 'flex',
                justifyContent: 'space-between',
                alignItems: 'center',
                padding: 'var(--space-4) var(--space-5)',
                borderBottom: '1px solid rgba(255, 255, 255, 0.08)',
                backgroundColor: 'var(--wa-bg-elevated)',
              }}
            >
              <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                <span style={{ fontSize: '1.25rem' }}>🗑️</span>
                <h3 style={{ margin: 0, fontSize: '1.05rem', fontWeight: 600, color: 'var(--wa-text-primary)' }}>
                  Hapus Pesan?
                </h3>
              </div>
              <button
                type="button"
                disabled={isDeleting}
                onClick={handleCloseDelete}
                style={{
                  background: 'none',
                  border: 'none',
                  color: 'var(--wa-text-muted)',
                  fontSize: '1.25rem',
                  cursor: 'pointer',
                  padding: '4px',
                }}
                title="Tutup dialog"
              >
                ✕
              </button>
            </div>

            {/* Content Body */}
            <div
              style={{
                padding: 'var(--space-5)',
                display: 'flex',
                flexDirection: 'column',
                gap: '10px',
              }}
            >
              {/* Option 1: Hapus untuk Semua Orang */}
              {isSelf && (
                <button
                  type="button"
                  className="delete-choice-card danger"
                  disabled={!canDeleteForEveryone || isDeleting}
                  onClick={() => handleDeleteConfirm('for_everyone')}
                >
                  <span className="delete-choice-icon">📢</span>
                  <div className="delete-choice-info">
                    <span className="delete-choice-title">Hapus untuk Semua Orang</span>
                    <span className="delete-choice-desc">
                      {canDeleteForEveryone
                        ? 'Pesan akan ditarik dan diganti dengan keterangan terhapus untuk semua peserta chat.'
                        : 'Hanya dapat ditarik dalam waktu 1 menit setelah pesan terkirim.'}
                    </span>
                    {canDeleteForEveryone && (
                      <span className="delete-countdown-badge">
                        ⏱️ Sisa waktu tarik: {remainingSeconds} detik
                      </span>
                    )}
                  </div>
                </button>
              )}

              {/* Option 2: Hapus untuk Saya */}
              <button
                type="button"
                className="delete-choice-card"
                disabled={isDeleting}
                onClick={() => handleDeleteConfirm('for_me')}
              >
                <span className="delete-choice-icon">👤</span>
                <div className="delete-choice-info">
                  <span className="delete-choice-title">Hapus untuk Saya Saja</span>
                  <span className="delete-choice-desc">
                    Pesan hanya akan dihapus dari layar Anda. Lawan bicara tetap dapat melihat pesan ini.
                  </span>
                </div>
              </button>
            </div>

            {/* Footer */}
            <div
              style={{
                padding: 'var(--space-3) var(--space-5)',
                borderTop: '1px solid rgba(255, 255, 255, 0.08)',
                backgroundColor: 'var(--wa-bg-elevated)',
                display: 'flex',
                justifyContent: 'flex-end',
                gap: '8px',
              }}
            >
              <button
                type="button"
                disabled={isDeleting}
                onClick={handleCloseDelete}
                className="btn btn-secondary"
                style={{ padding: '6px 14px', fontSize: '0.875rem' }}
              >
                Batal
              </button>
            </div>
          </div>
        </div>,
        document.body
      )}

      {/* Modal Mode Baca Penuh (Zen Reader View via Portal) */}
      {isReaderModalOpen && typeof document !== 'undefined' && createPortal(
        <div
          className="modal-backdrop"
          onClick={handleCloseReader}
          style={{
            position: 'fixed',
            top: 0,
            left: 0,
            right: 0,
            bottom: 0,
            width: '100vw',
            height: '100vh',
            backgroundColor: 'rgba(0, 0, 0, 0.85)',
            backdropFilter: 'blur(8px)',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            zIndex: 'var(--z-critical)',
            padding: 'var(--space-4)',
          }}
        >
          <div
            className="modal-card"
            onClick={e => e.stopPropagation()}
            style={{
              backgroundColor: 'var(--wa-bg-dark)',
              border: '1px solid rgba(255, 255, 255, 0.12)',
              borderRadius: 'var(--radius-lg)',
              width: '100%',
              maxWidth: '680px',
              maxHeight: '85vh',
              display: 'flex',
              flexDirection: 'column',
              boxShadow: '0 25px 60px rgba(0, 0, 0, 0.9)',
              animation: 'fadeIn 0.2s ease',
              overflow: 'hidden',
            }}
          >
            {/* Header */}
            <div
              style={{
                display: 'flex',
                justifyContent: 'space-between',
                alignItems: 'center',
                padding: 'var(--space-4) var(--space-5)',
                borderBottom: '1px solid rgba(255, 255, 255, 0.08)',
                backgroundColor: 'var(--wa-bg-elevated)',
              }}
            >
              <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                <span style={{ fontSize: '1.25rem' }}>📖</span>
                <div>
                  <h3 style={{ margin: 0, fontSize: '1.05rem', fontWeight: 600, color: 'var(--wa-text-primary)' }}>Mode Baca</h3>
                  <span style={{ fontSize: '0.75rem', color: 'var(--wa-text-muted)' }}>
                    Dari {message.nickname || (isSelf ? 'Kamu' : 'Pengguna')} • {time}
                  </span>
                </div>
              </div>
              <button
                type="button"
                onClick={handleCloseReader}
                style={{
                  background: 'none',
                  border: 'none',
                  color: 'var(--wa-text-muted)',
                  fontSize: '1.25rem',
                  cursor: 'pointer',
                  padding: '4px',
                }}
                title="Tutup mode baca"
              >
                ✕
              </button>
            </div>

            {/* Content Body */}
            <div
              style={{
                padding: 'var(--space-6)',
                overflowY: 'auto',
                fontSize: '1.05rem',
                lineHeight: 1.8,
                color: 'var(--wa-text-muted)',
                whiteSpace: 'pre-wrap',
                wordBreak: 'break-word',
                userSelect: 'text',
                backgroundColor: 'var(--wa-bg-dark)',
              }}
            >
              {renderContentWithMentions(message.content, message.mentions, selfId, members, selfNickname)}
            </div>

            {/* Footer */}
            <div
              style={{
                padding: 'var(--space-3) var(--space-5)',
                borderTop: '1px solid rgba(255, 255, 255, 0.08)',
                backgroundColor: 'var(--wa-bg-elevated)',
                display: 'flex',
                justifyContent: 'flex-end',
              }}
            >
              <button
                type="button"
                onClick={handleCloseReader}
                className="btn btn-primary"
                style={{ padding: '6px 18px', fontSize: '0.875rem' }}
              >
                Tutup
              </button>
            </div>
          </div>
        </div>,
        document.body
      )}
    </div>
  )
}

