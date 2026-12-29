import { useState } from 'react'
import type { FormEvent } from 'react'
import {
  Activity,
  ArrowRight,
  ArrowUpRight,
  CheckCircle2,
  Clock3,
  RefreshCw,
  ShieldCheck,
  Terminal,
} from 'lucide-react'
import { api, post, message } from '../api'
import type { Session } from '../types'
import { Brand, Spinner, ErrorNotice } from '../components/ui'

export function Auth({ onSession }: { onSession: (session: Session) => void }) {
  const [register, setRegister] = useState(false)
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [workspace, setWorkspace] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  async function submit(e: FormEvent) {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      onSession(
        await api<Session>(
          `/auth/${register ? 'register' : 'login'}`,
          post({ email, password, ...(register ? { workspaceName: workspace } : {}) }),
        ),
      )
    } catch (e) {
      setError(message(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="auth-page">
      <aside className="auth-story">
        <Brand light />
        <div className="auth-story-main">
          <span className="eyebrow">
            <span className="live-dot" /> L’AUTOMATISATION EN TOUTE TRANQUILLITÉ
          </span>
          <h1>
            Vos tâches avancent.
            <br />
            Vous aussi<span>.</span>
          </h1>
          <p>
            Planifiez vos appels HTTP, suivez leur exécution et retrouvez du temps pour ce qui
            compte.
          </p>
          <div className="auth-terminal">
            <div className="terminal-top">
              <span />
              <span />
              <span />
              <small>cronpilot / votre prochaine exécution</small>
            </div>
            <div>
              <span className="terminal-time">09:00:00</span>
              <CheckCircle2 size={15} /> Synchronisation terminée <b>200 OK</b>
            </div>
            <div>
              <span className="terminal-time">09:05:00</span>
              <CheckCircle2 size={15} /> Endpoint disponible <b>200 OK</b>
            </div>
            <div className="terminal-muted">
              <span className="terminal-time">09:10:00</span>
              <Clock3 size={15} /> Prochaine tâche planifiée <span className="terminal-cursor" />
            </div>
          </div>
          <div className="auth-points">
            <span>
              <ShieldCheck size={17} /> Destinations vérifiées
            </span>
            <span>
              <RefreshCw size={17} /> Reprises automatiques
            </span>
            <span>
              <Activity size={17} /> Historique complet
            </span>
          </div>
        </div>
        <div className="auth-foot">
          LA RÉGULARITÉ A DU BON. <span>CONÇU POUR LES DÉVELOPPEURS.</span>
        </div>
      </aside>
      <main className="auth-main">
        <div className="auth-mobile-brand">
          <Brand />
        </div>
        <div className="auth-form">
          <span className="eyebrow teal">VOTRE POSTE DE PILOTAGE</span>
          <h2>{register ? 'Créons votre espace.' : 'Heureux de vous revoir.'}</h2>
          <p>
            {register
              ? 'Votre première automatisation est à quelques clics.'
              : 'Connectez-vous pour retrouver vos automatisations.'}
          </p>
          <form onSubmit={submit}>
            {register && (
              <label>
                Nom de votre espace
                <input
                  required
                  minLength={2}
                  maxLength={80}
                  autoComplete="organization"
                  value={workspace}
                  onChange={(e) => setWorkspace(e.target.value)}
                  placeholder="Mon équipe"
                />
              </label>
            )}
            <label>
              Adresse e-mail
              <input
                required
                type="email"
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="vous@entreprise.fr"
              />
            </label>
            <label>
              Mot de passe
              <input
                required
                type="password"
                autoComplete={register ? 'new-password' : 'current-password'}
                minLength={register ? 12 : 1}
                maxLength={72}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={register ? '12 caractères minimum' : 'Votre mot de passe'}
              />
            </label>
            {register && (
              <p className="field-hint">
                Au moins 12 caractères. Un espace privé sera créé pour vous.
              </p>
            )}
            {error && <ErrorNotice error={error} />}
            <button className="button primary auth-submit" disabled={busy}>
              {busy ? <Spinner /> : register ? 'Créer mon espace' : 'Se connecter'}
              {!busy && <ArrowRight size={17} />}
            </button>
          </form>
          <div className="auth-switch">
            {register ? 'Déjà un compte ?' : 'Vous découvrez CronPilot ?'}{' '}
            <button
              className="text-button"
              onClick={() => {
                setRegister(!register)
                setError('')
              }}
            >
              {register ? 'Se connecter' : 'Créer un espace'}
            </button>
          </div>
          <div className="demo-login">
            <span className="demo-login-icon">
              <Terminal size={20} />
            </span>
            <div>
              <strong>Envie d’explorer ?</strong>
              <p>Un espace de démonstration vous attend.</p>
            </div>
            <button
              className="text-button"
              onClick={() => {
                setRegister(false)
                setEmail('demo@cronpilot.local')
                setPassword('CronPilot-Demo-2026!')
                setError('')
              }}
            >
              Essayer <ArrowUpRight size={15} />
            </button>
          </div>
          <p className="auth-security">
            <ShieldCheck size={14} /> Votre espace. Vos données. Vos automatisations.
          </p>
        </div>
      </main>
    </div>
  )
}
