import { useState } from 'react'
import { Check, CheckCircle2, ChevronDown, Copy, Globe2, Plus, ShieldCheck } from 'lucide-react'
import { api, post, message } from '../api'
import type { Domain } from '../types'
import { dateTime } from '../utils'
import { Empty, ErrorNotice, Spinner } from '../components/ui'

export function Domains({
  domains,
  admin,
  add,
  onVerified,
}: {
  domains: Domain[]
  admin: boolean
  add: () => void
  onVerified: () => void
}) {
  const [expanded, setExpanded] = useState('')
  const [method, setMethod] = useState('dns')
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [copied, setCopied] = useState('')
  async function verify(d: Domain) {
    setBusy(d.id)
    setError('')
    try {
      await api(`/domains/${d.id}/verify`, post({ method }))
      setExpanded('')
      onVerified()
    } catch (e) {
      setError(message(e))
    } finally {
      setBusy('')
    }
  }
  async function copy(value: string) {
    try {
      await navigator.clipboard.writeText(value)
      setCopied(value)
      setTimeout(() => setCopied(''), 2500)
    } catch {
      setError('La copie automatique est indisponible. Sélectionnez et copiez la valeur affichée.')
    }
  }
  return (
    <>
      <div className="domain-intro">
        <span>
          <ShieldCheck size={24} />
        </span>
        <div>
          <h2>Des destinations qui vous appartiennent.</h2>
          <p>
            Un challenge DNS ou HTTPS prouve que vous contrôlez chaque domaine. Les adresses privées
            et les redirections sont refusées.
          </p>
        </div>
        <span className="security-label">HTTPS UNIQUEMENT</span>
      </div>
      {error && <ErrorNotice error={error} />}
      {domains.length ? (
        <div className="domain-grid">
          {domains.map((d) => (
            <section
              className={`panel domain-card ${!d.verifiedAt ? 'domain-pending' : ''}`}
              key={d.id}
            >
              <div className="domain-card-top">
                <span className="domain-icon">
                  <Globe2 size={23} />
                </span>
                {d.verifiedAt ? (
                  <span className="badge status-succeeded">
                    <ShieldCheck size={13} />
                    Vérifiée
                  </span>
                ) : (
                  <span className="badge status-pending">
                    <span className="status-dot" />À vérifier
                  </span>
                )}
              </div>
              <h2>{d.hostname}</h2>
              <p>
                {d.verifiedAt
                  ? `Vérifiée le ${dateTime(d.verifiedAt)} UTC`
                  : 'Une dernière étape pour autoriser vos appels HTTP.'}
              </p>
              <div className="domain-card-footer">
                <span>
                  <ShieldCheck size={14} />
                  Port 443 · TLS
                </span>
                {!d.verifiedAt && (
                  <button
                    className="text-button"
                    disabled={!admin}
                    onClick={() => setExpanded(expanded === d.id ? '' : d.id)}
                  >
                    {expanded === d.id ? 'Masquer' : 'Vérifier le domaine'}
                    <ChevronDown size={15} />
                  </button>
                )}
                {d.verifiedAt && <CheckCircle2 size={18} className="teal" />}
              </div>
              {expanded === d.id && (
                <div className="challenge">
                  <div className="tabs">
                    <button
                      className={method === 'dns' ? 'active' : ''}
                      onClick={() => setMethod('dns')}
                    >
                      DNS TXT
                    </button>
                    <button
                      className={method === 'https' ? 'active' : ''}
                      onClick={() => setMethod('https')}
                    >
                      Fichier HTTPS
                    </button>
                  </div>
                  {method === 'dns' ? (
                    <>
                      <p>
                        Ajoutez cet enregistrement TXT chez votre fournisseur DNS, puis lancez la
                        vérification.
                      </p>
                      <label>
                        Nom de l’enregistrement<code>_cronpilot.{d.hostname}</code>
                      </label>
                      <label>
                        Valeur TXT
                        <div className="copy-value">
                          <code>{d.token}</code>
                          <button
                            className="icon-button"
                            aria-label="Copier le jeton"
                            onClick={() => void copy(d.token)}
                          >
                            {copied === d.token ? <Check size={15} /> : <Copy size={15} />}
                          </button>
                        </div>
                      </label>
                    </>
                  ) : (
                    <>
                      <p>
                        Publiez un fichier texte à cette adresse, contenant uniquement la valeur
                        ci-dessous.
                      </p>
                      <label>
                        Adresse du fichier
                        <code>https://{d.hostname}/.well-known/cronpilot-verification</code>
                      </label>
                      <label>
                        Contenu du fichier
                        <div className="copy-value">
                          <code>{d.token}</code>
                          <button
                            className="icon-button"
                            aria-label="Copier le jeton"
                            onClick={() => void copy(d.token)}
                          >
                            {copied === d.token ? <Check size={15} /> : <Copy size={15} />}
                          </button>
                        </div>
                      </label>
                    </>
                  )}
                  <button
                    className="button primary"
                    disabled={busy === d.id}
                    onClick={() => void verify(d)}
                  >
                    {busy === d.id ? <Spinner /> : <ShieldCheck size={16} />}Vérifier maintenant
                  </button>
                  <p className="field-hint">La propagation DNS peut prendre plusieurs minutes.</p>
                </div>
              )}
            </section>
          ))}
          <button className="add-domain-card" disabled={!admin} onClick={add}>
            <span>
              <Plus size={22} />
            </span>
            <strong>Une nouvelle destination ?</strong>
            <small>Ajoutez un domaine que vous contrôlez.</small>
          </button>
        </div>
      ) : (
        <section className="panel">
          <Empty
            icon={Globe2}
            title="Où allons-nous ?"
            description="Ajoutez votre premier domaine puis prouvez que vous le contrôlez pour commencer."
          >
            <button className="button primary" disabled={!admin} onClick={add}>
              <Plus size={16} />
              Ajouter une destination
            </button>
          </Empty>
        </section>
      )}
      <div className="domain-rules">
        <div>
          <span>01</span>
          <h3>Ajoutez votre domaine</h3>
          <p>Le nom d’hôte exact de votre endpoint public.</p>
        </div>
        <div>
          <span>02</span>
          <h3>Prouvez qu’il vous appartient</h3>
          <p>Un enregistrement DNS TXT ou un fichier HTTPS.</p>
        </div>
        <div>
          <span>03</span>
          <h3>Laissez tourner vos tâches</h3>
          <p>Planifiez des appels GET ou POST en toute confiance.</p>
        </div>
      </div>
    </>
  )
}
