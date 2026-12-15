'use client'

import type { ReactNode } from 'react'
import { useEffect, useId, useRef } from 'react'

export interface ConfirmDiffRow {
  label: string
  before: string
  after: string
}

export interface AdminConfirmDialogProps {
  open: boolean
  title: string
  description?: ReactNode
  diff?: ConfirmDiffRow[]
  error?: string
  children?: ReactNode
  confirmLabel?: string
  cancelLabel?: string
  danger?: boolean
  busy?: boolean
  confirmDisabled?: boolean
  onConfirm: () => void | Promise<void>
  onCancel: () => void
}

/**
 * Modal konfirmasi native berbasis HTML <dialog> (top-layer, Esc & fokus kembali otomatis).
 * Untuk aksi destruktif, fokus awal selalu ditempatkan pada tombol Batal agar aman dari salah tekan.
 */
export function AdminConfirmDialog({
  open,
  title,
  description,
  diff,
  error,
  children,
  confirmLabel = 'Konfirmasi',
  cancelLabel = 'Batal',
  danger = false,
  busy = false,
  confirmDisabled = false,
  onConfirm,
  onCancel,
}: AdminConfirmDialogProps) {
  const dialogRef = useRef<HTMLDialogElement | null>(null)
  const titleId = useId()

  useEffect(() => {
    const el = dialogRef.current
    if (!el) return
    if (open && !el.open) {
      el.showModal()
    } else if (!open && el.open) {
      el.close()
    }
  }, [open])

  return (
    <dialog
      ref={dialogRef}
      className="adm-dialog"
      aria-labelledby={titleId}
      onCancel={(e) => {
        e.preventDefault()
        if (!busy) onCancel()
      }}
      onClick={(e) => {
        if (busy) return
        const el = dialogRef.current
        if (!el) return
        const rect = el.getBoundingClientRect()
        const outside =
          e.clientX < rect.left ||
          e.clientX > rect.right ||
          e.clientY < rect.top ||
          e.clientY > rect.bottom
        if (outside) onCancel()
      }}
    >
      <div className="adm-dialog-body">
        <h1 id={titleId} className="adm-dialog-title">
          {title}
        </h1>
        {description ? <p className="adm-dialog-desc">{description}</p> : null}

        {diff && diff.length > 0 ? (
          <ul className="adm-diff-list">
            {diff.map((d) => (
              <li key={d.label} className="adm-diff-item">
                <span className="adm-diff-label">{d.label}</span>
                <span className="adm-diff-values">
                  <code className="adm-diff-old">{d.before}</code>
                  <span aria-hidden="true">→</span>
                  <code className="adm-diff-new">{d.after}</code>
                </span>
              </li>
            ))}
          </ul>
        ) : null}

        {children}

        {error ? (
          <div className="adm-alert adm-alert-error" role="alert">
            {error}
          </div>
        ) : null}

        <div className="adm-dialog-actions">
          <button
            type="button"
            className="adm-btn adm-btn-secondary"
            disabled={busy}
            autoFocus={danger}
            onClick={onCancel}
          >
            {cancelLabel}
          </button>
          <button
            type="button"
            className={danger ? 'adm-btn adm-btn-danger' : 'adm-btn adm-btn-primary'}
            disabled={busy || confirmDisabled}
            autoFocus={!danger}
            onClick={() => void onConfirm()}
          >
            {busy ? 'Memproses…' : confirmLabel}
          </button>
        </div>
      </div>
    </dialog>
  )
}
