import { useEffect, useRef } from 'react'
import type { ReactNode } from 'react'
import { Activity, Clock3, LoaderCircle, X, XCircle, Zap } from 'lucide-react'

export function Brand({ light = false }: { light?: boolean }) {
  return (
    <div className={`brand ${light ? 'brand-light' : ''}`}>
      <span className="brand-icon">
        <Zap size={21} fill="currentColor" />
      </span>
      <span>
        CronPilot<span className="brand-dot">.</span>
      </span>
    </div>
  )
}

export function Spinner() {
  return <LoaderCircle size={18} className="spin" aria-label="Chargement" />
}

export function Empty({
  icon: Icon = Clock3,
  title,
  description,
  children,
}: {
  icon?: typeof Activity
  title: string
  description: string
  children?: ReactNode
}) {
  return (
    <div className="empty">
      <span className="empty-icon">
        <Icon size={27} />
      </span>
      <h3>{title}</h3>
      <p>{description}</p>
      {children}
    </div>
  )
}

export function ErrorNotice({ error, onRetry }: { error: string; onRetry?: () => void }) {
  return (
    <div className="error-notice" role="alert">
      <XCircle size={18} />
      <span>{error}</span>
      {onRetry && (
        <button className="text-button" onClick={onRetry}>
          Réessayer
        </button>
      )}
    </div>
  )
}

export function Status({ status }: { status: string }) {
  const labels: Record<string, string> = {
    SUCCEEDED: 'Réussie',
    FAILED: 'Échouée',
    PENDING: 'En attente',
    RUNNING: 'En cours',
    active: 'Active',
    paused: 'En pause',
  }
  return (
    <span className={`badge status-${status.toLowerCase()}`}>
      <span className="status-dot" />
      {labels[status] || status}
    </span>
  )
}

export function Modal({
  title,
  subtitle,
  children,
  close,
}: {
  title: string
  subtitle?: string
  children: ReactNode
  close: () => void
}) {
  const ref = useRef<HTMLDialogElement>(null)
  useEffect(() => {
    const dialog = ref.current
    dialog?.showModal()
    dialog?.querySelector<HTMLElement>('input:not([type="checkbox"]), select, textarea')?.focus()
    return () => dialog?.close()
  }, [])
  return (
    <dialog
      className="modal"
      ref={ref}
      onCancel={(event) => {
        event.preventDefault()
        close()
      }}
      onClick={(e) => {
        if (e.target === ref.current) close()
      }}
      aria-labelledby="modal-title"
    >
      <div className="modal-header">
        <div>
          <h2 id="modal-title">{title}</h2>
          {subtitle && <p>{subtitle}</p>}
        </div>
        <button className="icon-button" aria-label="Fermer" onClick={close}>
          <X size={20} />
        </button>
      </div>
      {children}
    </dialog>
  )
}
