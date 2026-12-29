import { describe, expect, it } from 'vitest'
import { dateTime, validateSchedule } from './utils'
import type { Domain, ScheduleInput } from './types'

const domains: Domain[] = [
  {
    id: 'owned',
    hostname: 'api.example.com',
    token: 'challenge',
    createdAt: '2026-01-01T00:00:00Z',
    verifiedAt: '2026-01-01T00:00:00Z',
  },
  {
    id: 'pending',
    hostname: 'pending.example.com',
    token: 'challenge',
    createdAt: '2026-01-01T00:00:00Z',
    verifiedAt: null,
  },
]
const valid: ScheduleInput = {
  name: 'Routine du matin',
  domainId: 'owned',
  url: 'https://api.example.com/health',
  method: 'GET',
  intervalSeconds: 300,
  paused: false,
}

describe('validation du formulaire de planification', () => {
  it('accepte un endpoint HTTPS appartenant à la destination vérifiée', () => {
    expect(validateSchedule(valid, domains)).toEqual({})
  })
  it.each([
    'http://api.example.com/health',
    'https://api.example.com:8443/health',
    'https://secret:password@api.example.com/health',
    'https://api.example.com/health#fragment',
    'https://other.example.com/health',
    'https://api.example.com.evil.test/',
  ])('signale une URL dangereuse ou une destination différente : %s', (url) => {
    expect(validateSchedule({ ...valid, url }, domains).url).toBeTruthy()
  })
  it('refuse une destination inconnue ou non vérifiée', () => {
    expect(
      validateSchedule({ ...valid, domainId: 'another-workspace' }, domains).domainId,
    ).toBeTruthy()
    expect(
      validateSchedule(
        { ...valid, domainId: 'pending', url: 'https://pending.example.com' },
        domains,
      ).domainId,
    ).toBeTruthy()
  })
  it('signale les champs vides et une fréquence non proposée ensemble', () => {
    const errors = validateSchedule({ ...valid, name: ' ', url: '', intervalSeconds: 60 }, domains)
    expect(Object.keys(errors).sort()).toEqual(['intervalSeconds', 'name', 'url'])
  })
  it('accepte le port HTTPS explicite et les quatre fréquences', () => {
    for (const intervalSeconds of [300, 900, 3600, 86400])
      expect(
        validateSchedule(
          { ...valid, url: 'https://api.example.com:443/health', intervalSeconds },
          domains,
        ),
      ).toEqual({})
  })
})

describe('affichage UTC', () => {
  it('convertit une date avec décalage en UTC sans dépendre du fuseau du navigateur', () => {
    const formatted = dateTime('2026-11-02T10:00:00+01:00')
    expect(formatted).toContain('09:00:00')
    expect(formatted).toContain('02/11/2026')
  })
})
