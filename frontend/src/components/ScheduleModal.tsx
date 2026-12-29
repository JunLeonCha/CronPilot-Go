import { useState } from 'react'
import type { FormEvent } from 'react'
import { ArrowRight, Check, Globe2, ShieldCheck } from 'lucide-react'
import { api, message } from '../api'
import type { Domain, Schedule, ScheduleInput } from '../types'
import { intervals, validateSchedule } from '../utils'
import { Empty, ErrorNotice, Modal, Spinner } from './ui'

export function ScheduleModal({
  schedule,
  domains,
  close,
  saved,
  goDomains,
}: {
  schedule: Schedule | null
  domains: Domain[]
  close: () => void
  saved: () => void
  goDomains: () => void
}) {
  const verified = domains.filter((d) => d.verifiedAt)
  const [input, setInput] = useState<ScheduleInput>(
    schedule
      ? { ...schedule }
      : {
          name: '',
          domainId: verified[0]?.id || '',
          url: verified[0] ? `https://${verified[0].hostname}/` : '',
          method: 'GET',
          intervalSeconds: 300,
          paused: false,
        },
  )
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  function change<K extends keyof ScheduleInput>(key: K, value: ScheduleInput[K]) {
    setInput((i) => ({ ...i, [key]: value }))
    setErrors((e) => ({ ...e, [key]: '' }))
  }
  async function submit(e: FormEvent) {
    e.preventDefault()
    const errors = validateSchedule(input, domains)
    setErrors(errors)
    if (Object.keys(errors).length) return
    setBusy(true)
    setError('')
    try {
      await api(schedule ? `/schedules/${schedule.id}` : '/schedules', {
        method: schedule ? 'PATCH' : 'POST',
        body: JSON.stringify({
          name: input.name.trim(),
          domainId: input.domainId,
          url: input.url,
          method: input.method,
          intervalSeconds: input.intervalSeconds,
          paused: input.paused,
        }),
      })
      saved()
    } catch (e) {
      setError(message(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal
      title={schedule ? 'Modifier la tâche' : 'Une nouvelle routine.'}
      subtitle="Définissez votre requête. Nous nous chargeons du reste."
      close={() => {
        if (!busy) close()
      }}
    >
      {!verified.length ? (
        <div className="modal-body">
          <Empty
            icon={Globe2}
            title="Une destination vérifiée est nécessaire"
            description="Ajoutez et vérifiez un domaine avant de créer votre première tâche."
          >
            <button className="button primary" onClick={goDomains}>
              Gérer les destinations <ArrowRight size={16} />
            </button>
          </Empty>
        </div>
      ) : (
        <form onSubmit={submit} noValidate>
          <div className="modal-body form-stack">
            <label>
              Nom de la tâche
              <input
                autoFocus
                name="name"
                required
                maxLength={120}
                value={input.name}
                aria-invalid={!!errors.name}
                aria-describedby={errors.name ? 'error-name' : undefined}
                onChange={(e) => change('name', e.target.value)}
                placeholder="Ex. Synchronisation du catalogue"
              />
              {errors.name && (
                <span id="error-name" className="field-error">
                  {errors.name}
                </span>
              )}
            </label>
            <label>
              Destination vérifiée
              <select
                name="domainId"
                value={input.domainId}
                aria-invalid={!!errors.domainId}
                onChange={(e) => {
                  const d = domains.find((d) => d.id === e.target.value)
                  change('domainId', e.target.value)
                  if (d) change('url', `https://${d.hostname}/`)
                }}
              >
                {verified.map((d) => (
                  <option key={d.id} value={d.id}>
                    {d.hostname}
                  </option>
                ))}
              </select>
              {errors.domainId && <span className="field-error">{errors.domainId}</span>}
            </label>
            <div className="request-input">
              <label>
                Méthode
                <select
                  value={input.method}
                  onChange={(e) => change('method', e.target.value as 'GET' | 'POST')}
                >
                  <option>GET</option>
                  <option>POST</option>
                </select>
              </label>
              <label>
                URL de l’endpoint
                <input
                  name="url"
                  required
                  type="url"
                  value={input.url}
                  aria-invalid={!!errors.url}
                  aria-describedby="error-url"
                  onChange={(e) => change('url', e.target.value)}
                  placeholder="https://votre-domaine.fr/endpoint"
                />
              </label>
            </div>
            {errors.url && (
              <span id="error-url" className="field-error">
                {errors.url}
              </span>
            )}
            <label>
              Fréquence
              <select
                value={input.intervalSeconds}
                onChange={(e) => change('intervalSeconds', Number(e.target.value))}
              >
                {intervals.map((i) => (
                  <option key={i.value} value={i.value}>
                    {i.label}
                  </option>
                ))}
              </select>
            </label>
            <p className="field-hint">
              <Globe2 size={13} /> Les créneaux sont alignés sur l’heure UTC.
            </p>
            <label className="checkbox-label">
              <input
                type="checkbox"
                checked={!input.paused}
                onChange={(e) => change('paused', !e.target.checked)}
              />
              <span>
                <strong>Activer la tâche</strong>
                <small>
                  {input.paused
                    ? 'La tâche restera en pause jusqu’à son activation.'
                    : 'La première exécution aura lieu au prochain créneau.'}
                </small>
              </span>
            </label>
            <div className="form-security">
              <ShieldCheck size={17} />
              <span>HTTPS uniquement · Timeout de 10 s · Jusqu’à 3 tentatives</span>
            </div>
            {error && <ErrorNotice error={error} />}
          </div>
          <div className="modal-footer">
            <button type="button" className="button secondary" disabled={busy} onClick={close}>
              Annuler
            </button>
            <button className="button primary" disabled={busy}>
              {busy ? <Spinner /> : <Check size={16} />}
              {schedule ? 'Enregistrer les modifications' : 'Créer la tâche'}
            </button>
          </div>
        </form>
      )}
    </Modal>
  )
}
