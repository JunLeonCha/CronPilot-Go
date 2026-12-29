import { useState } from 'react'
import { Clock3, Pause, Pencil, Play, Plus, Search, Trash2, Zap } from 'lucide-react'
import type { Schedule } from '../types'
import { dateTime, intervalLabel, relative } from '../utils'
import { Empty, Spinner, Status } from '../components/ui'

export function Schedules({
  schedules,
  busy,
  onEdit,
  onRun,
  onPause,
  onDelete,
  create,
}: {
  schedules: Schedule[]
  busy: string
  onEdit: (s: Schedule) => void
  onRun: (s: Schedule) => void
  onPause: (s: Schedule) => void
  onDelete: (s: Schedule) => void
  create: () => void
}) {
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState('all')
  const filtered = schedules.filter(
    (s) =>
      `${s.name} ${s.url}`.toLowerCase().includes(search.toLowerCase()) &&
      (status === 'all' || s.paused === (status === 'paused')),
  )
  return (
    <section className="panel">
      <div className="table-toolbar">
        <div className="tabs" aria-label="Filtrer les tâches">
          {[
            ['all', 'Toutes'],
            ['active', 'Actives'],
            ['paused', 'En pause'],
          ].map(([value, label]) => (
            <button
              key={value}
              className={status === value ? 'active' : ''}
              aria-pressed={status === value}
              onClick={() => setStatus(value)}
            >
              {label}
              {value === 'all' && <span>{schedules.length}</span>}
            </button>
          ))}
        </div>
        <div className="search-box">
          <Search size={16} />
          <input
            aria-label="Rechercher une tâche"
            placeholder="Rechercher une tâche…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </div>
      </div>
      {!filtered.length ? (
        <Empty
          title={
            schedules.length ? 'Aucune tâche ne correspond' : 'Votre prochaine routine commence ici'
          }
          description={
            schedules.length
              ? 'Essayez un autre filtre ou une autre recherche.'
              : 'Programmez votre premier appel HTTPS vers une destination vérifiée.'
          }
        >
          {!schedules.length && (
            <button className="button primary" onClick={create}>
              <Plus size={16} />
              Nouvelle tâche
            </button>
          )}
        </Empty>
      ) : (
        <div className="table-scroll">
          <table className="data-table schedules-table">
            <thead>
              <tr>
                <th>TÂCHE / DESTINATION</th>
                <th>FRÉQUENCE</th>
                <th>STATUT</th>
                <th>PROCHAINE EXÉCUTION</th>
                <th className="right">ACTIONS</th>
              </tr>
            </thead>
            <tbody>
              {filtered.map((s) => (
                <tr key={s.id}>
                  <td>
                    <div className="job-cell">
                      <span className={`job-icon ${s.paused ? 'muted' : ''}`}>
                        <Zap size={18} />
                      </span>
                      <div>
                        <button className="table-name" onClick={() => onEdit(s)}>
                          {s.name}
                        </button>
                        <small>
                          <span className="method">{s.method}</span>
                          {s.url}
                        </small>
                      </div>
                    </div>
                  </td>
                  <td>
                    <span className="frequency">
                      <Clock3 size={14} />
                      {intervalLabel(s.intervalSeconds)}
                    </span>
                  </td>
                  <td>
                    <Status status={s.paused ? 'paused' : 'active'} />
                  </td>
                  <td>
                    {s.paused ? (
                      <span className="muted-text">Reprendra à l’activation</span>
                    ) : (
                      <div className="next-run">
                        <strong>{relative(s.nextRunAt)}</strong>
                        <small>{dateTime(s.nextRunAt)} UTC</small>
                      </div>
                    )}
                  </td>
                  <td>
                    <div className="row-actions">
                      <button
                        className="icon-button run-button"
                        title="Exécuter maintenant"
                        aria-label={`Exécuter ${s.name}`}
                        disabled={busy === s.id || s.paused}
                        onClick={() => onRun(s)}
                      >
                        {busy === s.id ? <Spinner /> : <Play size={16} />}
                      </button>
                      <button
                        className="icon-button"
                        title={s.paused ? 'Activer' : 'Mettre en pause'}
                        aria-label={`${s.paused ? 'Activer' : 'Mettre en pause'} ${s.name}`}
                        disabled={busy === s.id}
                        onClick={() => onPause(s)}
                      >
                        {s.paused ? <Play size={16} /> : <Pause size={16} />}
                      </button>
                      <button
                        className="icon-button"
                        title="Modifier"
                        aria-label={`Modifier ${s.name}`}
                        disabled={busy === s.id}
                        onClick={() => onEdit(s)}
                      >
                        <Pencil size={15} />
                      </button>
                      <button
                        className="icon-button delete-button"
                        title="Supprimer"
                        aria-label={`Supprimer ${s.name}`}
                        disabled={busy === s.id}
                        onClick={() => onDelete(s)}
                      >
                        <Trash2 size={15} />
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <div className="table-bottom">
        <span>
          {filtered.length} tâche{filtered.length > 1 ? 's' : ''} affichée
          {filtered.length > 1 ? 's' : ''}
        </span>
        <span>20 tâches maximum par espace</span>
      </div>
    </section>
  )
}
