import {
  Activity,
  ArrowRight,
  ArrowUpRight,
  CheckCircle2,
  Clock3,
  Plus,
  ShieldCheck,
  Zap,
} from 'lucide-react'
import type { Execution, Overview, Schedule } from '../types'
import type { View } from '../navigation'
import { number, relative, shortTime } from '../utils'
import { Empty } from '../components/ui'
import { ExecutionTable } from '../components/ExecutionTable'

export function Dashboard({
  overview,
  recent,
  schedules,
  verified,
  openExecution,
  navigate,
  newSchedule,
}: {
  overview: Overview | null
  recent: Execution[]
  schedules: Schedule[]
  verified: number
  openExecution: (e: Execution) => void
  navigate: (v: View) => void
  newSchedule: () => void
}) {
  const stats = overview || {
    schedules: 0,
    active: 0,
    executions: 0,
    succeeded: 0,
    failed: 0,
    pending: 0,
    successRate: 0,
    averageDurationMs: 0,
    hourly: [],
  }
  const upcoming = schedules
    .filter((s) => !s.paused)
    .sort((a, b) => a.nextRunAt.localeCompare(b.nextRunAt))
    .slice(0, 3)
  const hourly = stats.hourly || []
  const max = Math.max(1, ...hourly.map((h) => h.succeeded + h.failed))
  return (
    <>
      <div className="stats-grid">
        <Stat
          label="Tâches actives"
          value={String(stats.active).padStart(2, '0')}
          icon={Clock3}
          foot={`${stats.schedules} tâche${stats.schedules > 1 ? 's' : ''} au total`}
          trend="Planifiées et prêtes"
        />
        <Stat
          label="Exécutions"
          value={number(stats.executions)}
          icon={Zap}
          foot="Ces dernières 24 heures"
          trend={stats.pending ? `${stats.pending} en attente` : 'Au rythme de vos tâches'}
        />
        <Stat
          label="Taux de réussite"
          value={stats.executions ? `${number(stats.successRate)} %` : '—'}
          icon={CheckCircle2}
          foot={`${stats.succeeded} exécution${stats.succeeded > 1 ? 's' : ''} réussie${stats.succeeded > 1 ? 's' : ''}`}
          trend={stats.failed ? `${stats.failed} à examiner` : 'Tout est au vert'}
          good={!stats.failed}
        />
        <Stat
          label="Durée moyenne"
          value={`${number(stats.averageDurationMs)} ms`}
          icon={Activity}
          foot="Sur les exécutions terminées"
          trend="Temps de réponse HTTP"
        />
      </div>
      <div className="dashboard-middle">
        <section className="panel activity-panel">
          <div className="panel-heading">
            <div>
              <h2>
                Le pouls de vos automatisations <span className="small-dot" />
              </h2>
              <p>Exécutions au cours des dernières 24 heures</p>
            </div>
            <span className="period-chip">
              <Clock3 size={13} />
              24 dernières heures
            </span>
          </div>
          <div className="chart-summary">
            <strong>{number(stats.executions)}</strong>
            <span>exécutions enregistrées</span>
            <div className="chart-legend">
              <span>
                <i className="legend-success" />
                Réussies
              </span>
              <span>
                <i className="legend-failed" />
                Échouées
              </span>
            </div>
          </div>
          <div
            className="bar-chart"
            role="img"
            aria-label={`${stats.succeeded} exécutions réussies et ${stats.failed} échouées sur 24 heures`}
          >
            <div className="chart-grid">
              <span>{max}</span>
              <span>{Math.round(max / 2)}</span>
              <span>0</span>
            </div>
            <div className="chart-bars">
              {hourly.length ? (
                hourly.map((hour, i) => (
                  <div
                    className="chart-column"
                    key={hour.at}
                    title={`${shortTime(hour.at)} UTC : ${hour.succeeded} réussies, ${hour.failed} échouées`}
                  >
                    <div
                      className="bar-stack"
                      style={{
                        height: `${Math.max(2, ((hour.succeeded + hour.failed) / max) * 100)}%`,
                      }}
                    >
                      <span className="bar-failed" style={{ flexGrow: hour.failed }} />
                      <span className="bar-success" style={{ flexGrow: hour.succeeded }} />
                    </div>
                    <small>
                      {i % 4 === 0 || i === hourly.length - 1 ? shortTime(hour.at) : ''}
                    </small>
                  </div>
                ))
              ) : (
                <div className="chart-no-data">Vos premières exécutions apparaîtront ici.</div>
              )}
            </div>
          </div>
          <div className="chart-footer">
            <span>
              <span className="status-dot" />
              Historique persistant
            </span>
            <button className="text-button" onClick={() => navigate('history')}>
              Explorer l’historique <ArrowRight size={14} />
            </button>
          </div>
        </section>
        <section className="panel upcoming-panel">
          <div className="panel-heading">
            <div>
              <h2>À l’horizon</h2>
              <p>Vos prochaines exécutions</p>
            </div>
            <span className="icon-tile">
              <ArrowUpRight size={19} />
            </span>
          </div>
          {upcoming.length ? (
            <div className="upcoming-list">
              {upcoming.map((s) => (
                <div className="upcoming-item" key={s.id}>
                  <div className="upcoming-icon">
                    <Clock3 size={17} />
                  </div>
                  <div>
                    <strong>{s.name}</strong>
                    <small>
                      {shortTime(s.nextRunAt)} UTC <span>·</span> {s.method}
                    </small>
                  </div>
                  <span>{relative(s.nextRunAt)}</span>
                </div>
              ))}
            </div>
          ) : (
            <div className="upcoming-empty">
              <Clock3 size={27} />
              <p>Aucune tâche active pour le moment.</p>
              <button className="text-button" onClick={newSchedule}>
                Planifier une tâche <ArrowRight size={13} />
              </button>
            </div>
          )}
          <div className="upcoming-bottom">
            <ShieldCheck size={18} />
            <p>
              <strong>
                {verified} destination{verified > 1 ? 's' : ''} vérifiée{verified > 1 ? 's' : ''}
              </strong>
              <span>Des requêtes vers des domaines de confiance.</span>
            </p>
          </div>
        </section>
      </div>
      <section className="panel recent-panel">
        <div className="panel-heading">
          <div>
            <h2>Dernières exécutions</h2>
            <p>Un aperçu des derniers appels envoyés</p>
          </div>
          <button className="button small secondary" onClick={() => navigate('history')}>
            Tout l’historique <ArrowRight size={14} />
          </button>
        </div>
        {recent.length ? (
          <ExecutionTable items={recent} openExecution={openExecution} />
        ) : (
          <Empty
            icon={Activity}
            title="Votre historique commence ici"
            description="Créez une tâche, puis lancez-la pour suivre sa première exécution."
          >
            <button className="button primary" onClick={newSchedule}>
              <Plus size={16} />
              Créer ma première tâche
            </button>
          </Empty>
        )}
      </section>
      <div className="tip-strip">
        <span className="tip-icon">
          <Zap size={17} />
        </span>
        <p>
          <strong>Une fois planifié, l’esprit est libre.</strong> En cas d’échec temporaire,
          CronPilot effectue jusqu’à 3 tentatives au total.
        </p>
        <span className="tip-label">LE SAVIEZ-VOUS ?</span>
      </div>
    </>
  )
}

export function Stat({
  label,
  value,
  icon: Icon,
  foot,
  trend,
  good,
}: {
  label: string
  value: string
  icon: typeof Activity
  foot: string
  trend: string
  good?: boolean
}) {
  return (
    <section className="stat-card">
      <div className="stat-label">
        <span>{label}</span>
        <span className={`stat-icon ${good ? 'good' : ''}`}>
          <Icon size={18} />
        </span>
      </div>
      <strong className="stat-value">{value}</strong>
      <p>{foot}</p>
      <span className={`stat-trend ${good ? 'good' : ''}`}>
        {good ? <ArrowUpRight size={13} /> : <span className="trend-dot" />}
        {trend}
      </span>
    </section>
  )
}
