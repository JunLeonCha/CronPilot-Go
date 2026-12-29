import { useEffect, useState } from 'react'
import { ChevronLeft, ChevronRight, History } from 'lucide-react'
import { api, message } from '../api'
import type { Execution, Page, Schedule } from '../types'
import { Empty, ErrorNotice, Spinner } from '../components/ui'
import { ExecutionTable } from '../components/ExecutionTable'

export function ExecutionHistory({
  schedules,
  revision,
  openExecution,
}: {
  schedules: Schedule[]
  revision: number
  openExecution: (e: Execution) => void
}) {
  const [page, setPage] = useState(1)
  const [status, setStatus] = useState('')
  const [scheduleId, setScheduleId] = useState('')
  const [data, setData] = useState<Page<Execution> | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [retry, setRetry] = useState(0)
  useEffect(() => {
    let active = true
    setLoading(true)
    const query = new URLSearchParams({ page: String(page), pageSize: '15', status, scheduleId })
    void api<Page<Execution>>(`/executions?${query}`)
      .then((data) => {
        if (active) {
          setData(data)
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
  }, [page, status, scheduleId, revision, retry])
  return (
    <section className="panel">
      <div className="table-toolbar history-toolbar">
        <div className="filter-label">
          <History size={18} />
          <strong>Toutes les exécutions</strong>
          <span className="count-pill">{data?.total || 0}</span>
        </div>
        <div className="history-filters">
          <label className="sr-only" htmlFor="execution-schedule">
            Filtrer par tâche
          </label>
          <select
            id="execution-schedule"
            value={scheduleId}
            onChange={(e) => {
              setScheduleId(e.target.value)
              setPage(1)
            }}
          >
            <option value="">Toutes les tâches</option>
            {schedules.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </select>
          <label className="sr-only" htmlFor="execution-status">
            Filtrer par statut
          </label>
          <select
            id="execution-status"
            value={status}
            onChange={(e) => {
              setStatus(e.target.value)
              setPage(1)
            }}
          >
            <option value="">Tous les statuts</option>
            <option value="SUCCEEDED">Réussies</option>
            <option value="FAILED">Échouées</option>
            <option value="PENDING">En attente</option>
            <option value="RUNNING">En cours</option>
          </select>
        </div>
      </div>
      {error && <ErrorNotice error={error} onRetry={() => setRetry((r) => r + 1)} />}
      {loading && !data ? (
        <div className="page-loading">
          <Spinner />
          Chargement de l’historique…
        </div>
      ) : data?.items.length ? (
        <ExecutionTable items={data.items} openExecution={openExecution} />
      ) : (
        <Empty
          icon={History}
          title="Aucune exécution à afficher"
          description="Les exécutions de vos tâches apparaîtront ici. Ajustez les filtres si nécessaire."
        />
      )}
      <div className="table-bottom">
        <span>
          {data?.total || 0} exécution{data?.total === 1 ? '' : 's'} · 15 par page
        </span>
        <div className="pagination">
          <button
            className="icon-button"
            aria-label="Page précédente"
            disabled={page <= 1 || loading}
            onClick={() => setPage((p) => p - 1)}
          >
            <ChevronLeft size={16} />
          </button>
          <span>
            Page {page} / {Math.max(1, Math.ceil((data?.total || 0) / 15))}
          </span>
          <button
            className="icon-button"
            aria-label="Page suivante"
            disabled={!data || page * 15 >= data.total || loading}
            onClick={() => setPage((p) => p + 1)}
          >
            <ChevronRight size={16} />
          </button>
        </div>
      </div>
    </section>
  )
}
