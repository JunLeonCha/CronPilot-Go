import { useCallback, useEffect, useRef, useState } from 'react'
import {
  CheckCircle2,
  ChevronRight,
  CircleHelp,
  ExternalLink,
  Globe2,
  LogOut,
  Menu,
  Plus,
  RefreshCw,
  ShieldCheck,
  Terminal,
  Trash2,
  X,
} from 'lucide-react'
import { api, ApiError, post, message } from './api'
import type { Domain, Execution, Overview, Page, Schedule, Session } from './types'
import { initialView, views } from './navigation'
import type { View } from './navigation'
import { Brand, ErrorNotice, Modal, Spinner } from './components/ui'
import { Auth } from './pages/Auth'
import { Dashboard } from './pages/Dashboard'
import { Schedules } from './pages/Schedules'
import { ExecutionHistory } from './pages/ExecutionHistory'
import { Domains } from './pages/Domains'
import { ScheduleModal } from './components/ScheduleModal'
import { DomainModal } from './components/DomainModal'
import { ExecutionDetail } from './components/ExecutionDetail'

export default function App() {
  const [session, setSession] = useState<Session | null>(null)
  const [initializing, setInitializing] = useState(true)
  const [initialError, setInitialError] = useState('')
  const [view, setView] = useState<View>(initialView)
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [overview, setOverview] = useState<Overview | null>(null)
  const [schedules, setSchedules] = useState<Schedule[]>([])
  const [domains, setDomains] = useState<Domain[]>([])
  const [recent, setRecent] = useState<Execution[]>([])
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [toast, setToast] = useState('')
  const [scheduleModal, setScheduleModal] = useState<Schedule | 'new' | null>(null)
  const [domainModal, setDomainModal] = useState(false)
  const [detail, setDetail] = useState<Execution | null>(null)
  const [deleting, setDeleting] = useState<Schedule | null>(null)
  const [actionBusy, setActionBusy] = useState('')
  const [revision, setRevision] = useState(0)
  const sessionEpoch = useRef(0)
  const initialize = useCallback(async () => {
    setInitializing(true)
    setInitialError('')
    try {
      setSession(await api<Session>('/auth/me'))
    } catch (e) {
      if (!(e instanceof ApiError && e.code === 'UNAUTHORIZED')) setInitialError(message(e))
    } finally {
      setInitializing(false)
    }
  }, [])
  useEffect(() => {
    void initialize()
  }, [initialize])
  const load = useCallback(
    async (quiet = false) => {
      if (!session) return
      const epoch = sessionEpoch.current
      if (!quiet) setLoading(true)
      try {
        const [stats, jobs, destinations, executions] = await Promise.all([
          api<Overview>('/overview'),
          api<{ items: Schedule[] }>('/schedules'),
          api<{ items: Domain[] }>('/domains'),
          api<Page<Execution>>('/executions?page=1&pageSize=5'),
        ])
        if (epoch !== sessionEpoch.current) return
        setOverview(stats)
        setSchedules(jobs.items || [])
        setDomains(destinations.items || [])
        setRecent(executions.items || [])
        setError('')
      } catch (e) {
        if (epoch !== sessionEpoch.current) return
        if (e instanceof ApiError && e.code === 'UNAUTHORIZED') {
          sessionEpoch.current++
          setSession(null)
        } else setError(message(e))
      } finally {
        if (!quiet && epoch === sessionEpoch.current) setLoading(false)
      }
    },
    [session],
  )
  useEffect(() => {
    sessionEpoch.current++
    void load()
    const timer = window.setInterval(() => {
      void load(true)
      setRevision((r) => r + 1)
    }, 15000)
    return () => {
      sessionEpoch.current++
      clearInterval(timer)
    }
  }, [load])
  useEffect(() => {
    const listener = () => {
      const next = views.find((item) => `#${item.id}` === window.location.hash)
      if (next) setView(next.id)
    }
    window.addEventListener('hashchange', listener)
    return () => window.removeEventListener('hashchange', listener)
  }, [])
  useEffect(() => {
    if (!toast) return
    const timeout = window.setTimeout(() => setToast(''), 6000)
    return () => clearTimeout(timeout)
  }, [toast])
  function navigate(next: View) {
    window.location.hash = next
    setView(next)
    setSidebarOpen(false)
  }
  function refreshed(text: string) {
    setToast(text)
    void load(true)
    setRevision((r) => r + 1)
  }
  async function action(job: Schedule, kind: 'pause' | 'run' | 'delete') {
    setActionBusy(job.id)
    setError('')
    try {
      if (kind === 'run') {
        await api(`/schedules/${job.id}/run-now`, post({}))
        refreshed('Exécution ajoutée à la file. Son résultat apparaîtra dans l’historique.')
      }
      if (kind === 'pause') {
        await api(`/schedules/${job.id}`, {
          method: 'PATCH',
          body: JSON.stringify({ paused: !job.paused }),
        })
        refreshed(job.paused ? 'La tâche est réactivée.' : 'La tâche est en pause.')
      }
      if (kind === 'delete') {
        await api(`/schedules/${job.id}`, { method: 'DELETE' })
        setDeleting(null)
        refreshed('La tâche et son historique ont été supprimés.')
      }
    } catch (e) {
      setError(message(e))
    } finally {
      setActionBusy('')
    }
  }
  function acceptSession(next: Session | null) {
    sessionEpoch.current++
    setSession(next)
    setOverview(null)
    setSchedules([])
    setDomains([])
    setRecent([])
    setScheduleModal(null)
    setDomainModal(false)
    setDetail(null)
    setDeleting(null)
    setError('')
    setToast('')
  }
  async function logout() {
    sessionEpoch.current++
    try {
      await api('/auth/logout', post({}))
      acceptSession(null)
    } catch (e) {
      setError(message(e))
    }
  }
  if (initializing)
    return (
      <main className="boot">
        <Brand />
        <Spinner />
        <p>Préparation de votre espace…</p>
      </main>
    )
  if (initialError && !session)
    return (
      <main className="boot">
        <Brand />
        <ErrorNotice error={initialError} onRetry={() => void initialize()} />
      </main>
    )
  if (!session) return <Auth onSession={acceptSession} />
  const activeView = views.find((v) => v.id === view)!
  const verified = domains.filter((d) => d.verifiedAt).length
  return (
    <div className="app-shell">
      <a className="skip-link" href="#main-content">
        Aller au contenu
      </a>
      {sidebarOpen && (
        <button
          className="sidebar-backdrop"
          aria-label="Fermer la navigation"
          onClick={() => setSidebarOpen(false)}
        />
      )}
      <aside className={`sidebar ${sidebarOpen ? 'sidebar-open' : ''}`}>
        <Brand light />
        <div className="workspace-switch">
          <span className="workspace-avatar">
            {session.user.workspaceName.slice(0, 1).toUpperCase()}
          </span>
          <div>
            <strong>{session.user.workspaceName}</strong>
            <small>Espace de travail</small>
          </div>
          <ShieldCheck size={15} />
        </div>
        <p className="nav-label">PILOTAGE</p>
        <nav aria-label="Navigation principale">
          {views.map(({ id, label, icon: Icon }) => (
            <button
              key={id}
              className={`nav-item ${view === id ? 'selected' : ''}`}
              aria-current={view === id ? 'page' : undefined}
              onClick={() => navigate(id)}
            >
              <Icon size={19} />
              <span>{label}</span>
              {id === 'schedules' && <small>{schedules.length}</small>}
            </button>
          ))}
        </nav>
        <div className="sidebar-bottom">
          <div className="quota-card">
            <div>
              <span>Votre espace</span>
              <span>OFFRE MVP</span>
            </div>
            <p>
              <strong>{schedules.length}</strong> / 20 tâches
            </p>
            <div className="quota-track">
              <span style={{ width: `${schedules.length * 5}%` }} />
            </div>
            <small>100 exécutions / heure · UTC</small>
          </div>
          <a href="/api/v1/docs" target="_blank" rel="noreferrer" className="nav-item help-link">
            <CircleHelp size={18} />
            Documentation API
            <ExternalLink size={13} />
          </a>
          <div className="profile">
            <span className="profile-avatar">{session.user.email.slice(0, 2).toUpperCase()}</span>
            <div>
              <strong>{session.user.role === 'admin' ? 'Administrateur' : 'Développeur'}</strong>
              <small title={session.user.email}>{session.user.email}</small>
            </div>
            <button
              className="icon-button"
              title="Se déconnecter"
              aria-label="Se déconnecter"
              onClick={() => void logout()}
            >
              <LogOut size={17} />
            </button>
          </div>
        </div>
        <div className="sidebar-version">
          <span className="live-dot" /> CRONPILOT <span>V1.0</span>
        </div>
      </aside>
      <div className="app-main">
        <header className="topbar">
          <div className="breadcrumb">
            <button
              className="icon-button mobile-menu"
              aria-label="Ouvrir la navigation"
              onClick={() => setSidebarOpen(true)}
            >
              <Menu size={22} />
            </button>
            <span>Espace de travail</span>
            <ChevronRight size={14} />
            <strong>{activeView.label}</strong>
          </div>
          <div className="topbar-right">
            <span className="system-status">
              <span className="status-dot" />
              {error ? 'Connexion à vérifier' : 'Connecté au serveur'}
            </span>
            <span className="utc-chip">
              <Globe2 size={13} /> UTC
            </span>
            <span className="topbar-avatar">{session.user.email.slice(0, 1).toUpperCase()}</span>
          </div>
        </header>
        <main id="main-content" className="page-main" tabIndex={-1}>
          {session.demo && (
            <div className="demo-banner">
              <Terminal size={15} />
              <span>
                <strong>Espace de démonstration</strong> · Les requêtes vers demo.cronpilot.test
                sont simulées.
              </span>
              <span className="demo-label">DONNÉES SYNTHÉTIQUES</span>
            </div>
          )}
          <div className="page-heading">
            <div>
              <div className="page-eyebrow">
                <span className="tiny-line" /> VOTRE POSTE DE PILOTAGE
              </div>
              <h1>{activeView.label}</h1>
              <p>{activeView.description}</p>
            </div>
            <div className="page-actions">
              <button
                className="button secondary refresh-button"
                onClick={() => {
                  void load()
                  setRevision((r) => r + 1)
                }}
                disabled={loading}
                aria-label="Actualiser les données"
              >
                {loading ? <Spinner /> : <RefreshCw size={16} />}
              </button>
              {view === 'domains' ? (
                <button
                  className="button primary"
                  onClick={() => setDomainModal(true)}
                  disabled={session.user.role !== 'admin'}
                >
                  <Plus size={17} />
                  Ajouter une destination
                </button>
              ) : (
                <button className="button primary" onClick={() => setScheduleModal('new')}>
                  <Plus size={17} />
                  Nouvelle tâche
                </button>
              )}
            </div>
          </div>
          {error && <ErrorNotice error={error} onRetry={() => void load()} />}
          {loading && !overview ? (
            <div className="page-loading">
              <Spinner />
              Chargement de votre espace…
            </div>
          ) : (
            <>
              {view === 'overview' && (
                <Dashboard
                  overview={overview}
                  recent={recent}
                  schedules={schedules}
                  verified={verified}
                  openExecution={setDetail}
                  navigate={navigate}
                  newSchedule={() => setScheduleModal('new')}
                />
              )}
              {view === 'schedules' && (
                <Schedules
                  schedules={schedules}
                  busy={actionBusy}
                  onEdit={setScheduleModal}
                  onRun={(s) => void action(s, 'run')}
                  onPause={(s) => void action(s, 'pause')}
                  onDelete={setDeleting}
                  create={() => setScheduleModal('new')}
                />
              )}
              {view === 'history' && (
                <ExecutionHistory
                  schedules={schedules}
                  revision={revision}
                  openExecution={setDetail}
                />
              )}
              {view === 'domains' && (
                <Domains
                  domains={domains}
                  admin={session.user.role === 'admin'}
                  add={() => setDomainModal(true)}
                  onVerified={() =>
                    refreshed(
                      'La destination a été vérifiée. Vous pouvez maintenant planifier une tâche.',
                    )
                  }
                />
              )}
            </>
          )}
          <footer className="page-footer">
            <span>
              CronPilot <span className="footer-dot">·</span> Faites place à la régularité.
            </span>
            <span>Toutes les heures sont affichées en UTC.</span>
          </footer>
        </main>
      </div>
      {toast && (
        <div className="toast" role="status">
          <CheckCircle2 size={19} />
          <span>{toast}</span>
          <button
            aria-label="Fermer la notification"
            className="icon-button"
            onClick={() => setToast('')}
          >
            <X size={15} />
          </button>
        </div>
      )}
      {scheduleModal && (
        <ScheduleModal
          schedule={scheduleModal === 'new' ? null : scheduleModal}
          domains={domains}
          close={() => setScheduleModal(null)}
          goDomains={() => {
            setScheduleModal(null)
            navigate('domains')
          }}
          saved={() => {
            setScheduleModal(null)
            refreshed(
              scheduleModal === 'new'
                ? 'Votre tâche est prête. La prochaine exécution est planifiée.'
                : 'Les modifications ont été enregistrées.',
            )
          }}
        />
      )}
      {domainModal && (
        <DomainModal
          close={() => setDomainModal(false)}
          saved={() => {
            setDomainModal(false)
            refreshed('Destination ajoutée. Terminez la vérification pour l’utiliser.')
          }}
        />
      )}
      {detail && <ExecutionDetail execution={detail} close={() => setDetail(null)} />}
      {deleting && (
        <Modal
          title="Supprimer cette tâche ?"
          subtitle="Cette opération est irréversible."
          close={() => {
            if (!actionBusy) setDeleting(null)
          }}
        >
          <div className="modal-body">
            <p>
              La tâche <strong>{deleting.name}</strong> et son historique d’exécution seront
              définitivement supprimés.
            </p>
          </div>
          <div className="modal-footer">
            <button
              className="button secondary"
              disabled={!!actionBusy}
              onClick={() => setDeleting(null)}
            >
              Annuler
            </button>
            <button
              className="button danger"
              disabled={!!actionBusy}
              onClick={() => void action(deleting, 'delete')}
            >
              {actionBusy ? <Spinner /> : <Trash2 size={16} />}Supprimer la tâche
            </button>
          </div>
        </Modal>
      )}
    </div>
  )
}
