'use client'
import { useEffect, useId, useRef, type ReactNode } from 'react'
import { createPortal } from 'react-dom'

export function FollowDialog({ title, onClose, children, headerActions }: {
  title: string; onClose: () => void; children: ReactNode; headerActions?: ReactNode
}) {
  const ref = useRef<HTMLDivElement>(null)
  const close = useRef(onClose); close.current = onClose
  const id = useId()
  useEffect(() => {
    const previous = document.activeElement as HTMLElement | null
    ref.current?.focus()
    const keydown = (e: KeyboardEvent) => {
      const dialogs = document.querySelectorAll('.follow-dialog')
      if (dialogs[dialogs.length - 1] !== ref.current) return
      if (e.key === 'Escape') { e.preventDefault(); e.stopImmediatePropagation(); close.current() }
      if (e.key === 'Tab') {
        const nodes = [...(ref.current?.querySelectorAll<HTMLElement>('button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), summary, [href], [tabindex="0"]') || [])]
          .filter(node => node.getClientRects().length > 0)
        const first = nodes[0], last = nodes[nodes.length - 1]
        if (!first) { e.preventDefault(); ref.current?.focus() }
        else if (e.shiftKey && (document.activeElement === first || document.activeElement === ref.current)) { e.preventDefault(); last.focus() }
        else if (!e.shiftKey && (document.activeElement === last || document.activeElement === ref.current)) { e.preventDefault(); first.focus() }
      }
    }
    window.addEventListener('keydown', keydown, true)
    return () => { window.removeEventListener('keydown', keydown, true); if (previous?.isConnected) previous.focus() }
  }, [])
  if (typeof document === 'undefined') return null
  return createPortal(<div className="modal-overlay" onClick={e => { if (e.target === e.currentTarget) onClose() }}>
    <div ref={ref} tabIndex={-1} className="modal-card-unified follow-dialog" role="dialog" aria-modal="true" aria-labelledby={id}>
      <div className="modal-header-unified">
        <h2 id={id} className="modal-title-unified">{title}</h2>
        <div className="follow-profile-header-actions">{headerActions}<button type="button" className="modal-close-btn" aria-label="Tutup" onClick={onClose}>×</button></div>
      </div>
      <div className="modal-body-unified follow-stack">{children}</div>
    </div>
  </div>, document.body)
}
