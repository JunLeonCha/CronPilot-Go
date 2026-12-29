import type { Domain, ScheduleInput } from './types'

export const intervals = [
  { value: 300, label: 'Toutes les 5 minutes' },
  { value: 900, label: 'Toutes les 15 minutes' },
  { value: 3600, label: 'Toutes les heures' },
  { value: 86400, label: 'Tous les jours' },
]
export const intervalLabel = (seconds: number) =>
  intervals.find((i) => i.value === seconds)?.label || 'Intervalle inconnu'
export const dateTime = (value: string | null) =>
  value
    ? new Intl.DateTimeFormat('fr-FR', {
        dateStyle: 'short',
        timeStyle: 'medium',
        timeZone: 'UTC',
      }).format(new Date(value))
    : '—'
export const shortTime = (value: string) =>
  new Intl.DateTimeFormat('fr-FR', { hour: '2-digit', minute: '2-digit', timeZone: 'UTC' }).format(
    new Date(value),
  )
export const number = (value: number) =>
  new Intl.NumberFormat('fr-FR', { maximumFractionDigits: 1 }).format(value)
export function relative(value: string): string {
  const minutes = Math.ceil((new Date(value).getTime() - Date.now()) / 60000)
  if (minutes <= 0) return 'Imminente'
  if (minutes < 60) return `Dans ${minutes} min`
  if (minutes < 1440)
    return `Dans ${Math.floor(minutes / 60)} h ${minutes % 60 ? `${minutes % 60} min` : ''}`
  return `Dans ${Math.floor(minutes / 1440)} j`
}
export function validateSchedule(input: ScheduleInput, domains: Domain[]): Record<string, string> {
  const errors: Record<string, string> = {}
  if (!input.name.trim() || input.name.trim().length > 120)
    errors.name = 'Indiquez un nom de 1 à 120 caractères.'
  const domain = domains.find((d) => d.id === input.domainId && d.verifiedAt)
  if (!domain) errors.domainId = 'Sélectionnez une destination vérifiée.'
  try {
    const url = new URL(input.url)
    if (
      url.protocol !== 'https:' ||
      (url.port && url.port !== '443') ||
      url.username ||
      url.password ||
      url.hash
    )
      errors.url = 'Utilisez une URL HTTPS sur le port 443, sans identifiants ni fragment.'
    else if (domain && url.hostname.toLowerCase() !== domain.hostname.toLowerCase())
      errors.url = 'Le domaine de l’URL doit correspondre exactement à la destination sélectionnée.'
  } catch {
    errors.url = 'Indiquez une URL HTTPS complète.'
  }
  if (!intervals.some((i) => i.value === input.intervalSeconds))
    errors.intervalSeconds = 'Choisissez une fréquence proposée.'
  if (!['GET', 'POST'].includes(input.method)) errors.method = 'Choisissez GET ou POST.'
  return errors
}
