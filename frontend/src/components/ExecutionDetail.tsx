import { useEffect, useState } from 'react'
import { Check, RefreshCw, ShieldCheck, X, XCircle } from 'lucide-react'
import { api, message } from '../api'
import type { Attempt, Execution } from '../types'
import { dateTime, number } from '../utils'
import { ErrorNotice, Modal, Spinner, Status } from './ui'

export function ExecutionDetail({
  execution: initialExecution,
  close,
}: {
  execution: Execution
  close: () => void
}) {
  const [execution, setExecution] = useState(initialExecution)
  const [attempts, setAttempts] = useState<Attempt[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)
  useEffect(() => {
    let active = true
    setLoading(true)
    void Promise.all([
      api<{ items: Attempt[] }>(`/executions/${initialExecution.id}/attempts`),
      api<Execution>(`/executions/${initialExecution.id}`),
    ])
      .then(([data, fresh]) => {
        if (active) {
          setAttempts(data.items || [])
          setExecution(fresh)
          setError('')
        }
      })
      .catch((e) => {
        if (active) setError(message(e))
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [initialExecution.id, retry])
  return (
    <Modal title="Détail de l’exécution" subtitle={execution.scheduleName} close={close}>
      <div className="modal-body execution-detail">
        <div className="detail-status">
          <Status status={execution.status} />
          <span>{dateTime(execution.scheduledFor)} UTC</span>
        </div>
        <div className="detail-metrics">
          <div>
            <span>Code HTTP</span>
            <strong>{execution.httpStatus || '—'}</strong>
          </div>
          <div>
            <span>Dernière tentative</span>
            <strong>{number(execution.durationMs)} ms</strong>
          </div>
          <div>
            <span>Tentatives</span>
            <strong>
              {execution.attemptCount} <small>/ 3</small>
            </strong>
          </div>
        </div>
        <label className="detail-key">
          Clé d’idempotence<code>{execution.id}</code>
        </label>
        <p className="field-hint">
          La même clé est envoyée à chaque tentative pour permettre la déduplication côté
          destinataire.
        </p>
        {execution.lastError && (
          <div className="error-notice">
            <XCircle size={17} />
            <span>{execution.lastError}</span>
          </div>
        )}
        <h3 className="attempt-title">Le fil des tentatives</h3>
        {error && <ErrorNotice error={error} onRetry={() => setRetry((r) => r + 1)} />}
        {loading ? (
          <div className="page-loading">
            <Spinner />
            Chargement des tentatives…
          </div>
        ) : attempts.length ? (
          <ol className="attempt-timeline">
            {attempts.map((a) => (
              <li key={a.id}>
                <span
                  className={`attempt-marker ${a.errorCode || a.httpStatus >= 400 ? 'failed' : ''}`}
                >
                  {a.errorCode || a.httpStatus >= 400 ? <X size={14} /> : <Check size={14} />}
                </span>
                <div>
                  <div className="attempt-line">
                    <strong>Tentative {a.attemptNo}</strong>
                    <span>
                      {a.httpStatus ? `HTTP ${a.httpStatus}` : a.errorCode || 'Erreur réseau'}
                    </span>
                  </div>
                  <small>
                    {dateTime(a.sentAt)} UTC <span>·</span> {number(a.durationMs)} ms
                  </small>
                  {a.errorCode && <p className="attempt-error">{a.errorCode}</p>}
                </div>
              </li>
            ))}
          </ol>
        ) : (
          <p className="muted-text">L’exécution attend sa prise en charge par un worker.</p>
        )}
        <div className="form-security">
          <ShieldCheck size={16} />
          <span>Aucun corps de réponse n’est enregistré.</span>
        </div>
      </div>
      <div className="modal-footer">
        <button className="button secondary" onClick={() => setRetry((r) => r + 1)}>
          <RefreshCw size={15} />
          Actualiser les tentatives
        </button>
        <button className="button primary" onClick={close}>
          Fermer
        </button>
      </div>
    </Modal>
  )
}
