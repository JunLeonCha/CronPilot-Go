import { useState } from 'react'
import type { FormEvent } from 'react'
import { ArrowRight, ShieldCheck } from 'lucide-react'
import { api, post, message } from '../api'
import type { Domain } from '../types'
import { ErrorNotice, Modal, Spinner } from './ui'

export function DomainModal({ close, saved }: { close: () => void; saved: () => void }) {
  const [hostname, setHostname] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  async function submit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api<Domain>('/domains/challenge', post({ hostname: hostname.trim().toLowerCase() }))
      saved()
    } catch (e) {
      setError(message(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title="Ajouter une destination"
      subtitle="Un domaine que vous contrôlez, une connexion de confiance."
      close={() => {
        if (!busy) close()
      }}
    >
      <form onSubmit={submit}>
        <div className="modal-body form-stack">
          <label>
            Nom de domaine
            <input
              autoFocus
              required
              maxLength={253}
              aria-describedby="domain-hostname-hint"
              value={hostname}
              onChange={(e) => setHostname(e.target.value)}
              placeholder="api.votre-domaine.fr"
            />
          </label>
          <p className="field-hint" id="domain-hostname-hint">
            Le nom d’hôte exact, sans https:// ni chemin. Chaque sous-domaine se vérifie séparément.
          </p>
          <div className="form-security">
            <ShieldCheck size={19} />
            <span>
              Après l’ajout, vous recevrez un challenge DNS TXT ou HTTPS pour prouver que ce domaine
              vous appartient.
            </span>
          </div>
          {error && <ErrorNotice error={error} />}
        </div>
        <div className="modal-footer">
          <button type="button" className="button secondary" disabled={busy} onClick={close}>
            Annuler
          </button>
          <button className="button primary" disabled={busy}>
            {busy ? <Spinner /> : <ArrowRight size={16} />}Créer le challenge
          </button>
        </div>
      </form>
    </Modal>
  )
}
