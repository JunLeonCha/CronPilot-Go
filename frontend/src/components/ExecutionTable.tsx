import { ArrowDownLeft, ArrowUpRight } from 'lucide-react'
import type { Execution } from '../types'
import { dateTime, number } from '../utils'
import { Status } from './ui'

export function ExecutionTable({
  items,
  openExecution,
}: {
  items: Execution[]
  openExecution: (e: Execution) => void
}) {
  return (
    <div className="table-scroll">
      <table className="data-table executions-table">
        <thead>
          <tr>
            <th>TÂCHE</th>
            <th>STATUT</th>
            <th>CODE HTTP</th>
            <th>DURÉE</th>
            <th>TENTATIVES</th>
            <th>EXÉCUTÉE LE (UTC)</th>
            <th>
              <span className="sr-only">Détails</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {items.map((e) => (
            <tr key={e.id}>
              <td>
                <div className="execution-name">
                  <span className={`execution-icon ${e.status === 'FAILED' ? 'failed' : ''}`}>
                    <ArrowDownLeft size={17} />
                  </span>
                  <div>
                    <button className="table-name" onClick={() => openExecution(e)}>
                      {e.scheduleName}
                    </button>
                    <small>
                      {e.trigger === 'manual' ? 'Déclenchement manuel' : 'Exécution planifiée'}
                    </small>
                  </div>
                </div>
              </td>
              <td>
                <Status status={e.status} />
              </td>
              <td>
                <code className={`http-code ${e.httpStatus >= 400 ? 'bad' : ''}`}>
                  {e.httpStatus || '—'}
                </code>
              </td>
              <td>
                <span className="numeric">{e.durationMs ? `${number(e.durationMs)} ms` : '—'}</span>
              </td>
              <td>
                <span className="attempt-count">
                  {e.attemptCount}
                  <span> / 3</span>
                </span>
              </td>
              <td>
                <span className="table-date">{dateTime(e.scheduledFor)}</span>
              </td>
              <td>
                <button
                  className="icon-button"
                  aria-label={`Détails de ${e.scheduleName}, ${dateTime(e.scheduledFor)}`}
                  onClick={() => openExecution(e)}
                >
                  <ArrowUpRight size={17} />
                </button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
