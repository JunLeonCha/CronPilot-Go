import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError, post } from './api'

afterEach(() => vi.unstubAllGlobals())
describe('client HTTP', () => {
  it('conserve le code métier et l’identifiant de requête pour une erreur de quota', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({
            error: { code: 'QUOTA_EXCEEDED', message: 'Quota atteint', requestId: 'trace-123' },
          }),
          { status: 429 },
        ),
      ),
    )
    await expect(api('/schedules', post({}))).rejects.toMatchObject({
      message: 'Quota atteint',
      code: 'QUOTA_EXCEEDED',
      requestId: 'trace-123',
    })
  })
  it('ne transforme pas une page HTML de proxy en succès JSON', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(new Response('<html>Gateway error</html>', { status: 502 })),
    )
    await expect(api('/schedules')).rejects.toMatchObject({ code: 'INVALID_RESPONSE' })
  })
  it('rend une panne réseau compréhensible', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))
    await expect(api('/domains')).rejects.toBeInstanceOf(ApiError)
    await expect(api('/domains')).rejects.toMatchObject({ code: 'NETWORK' })
  })
  it('envoie les cookies de session et tolère les réponses sans contenu', async () => {
    const fetch = vi.fn().mockResolvedValue(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', fetch)
    await expect(api('/schedules/id', { method: 'DELETE' })).resolves.toBeUndefined()
    expect(fetch).toHaveBeenCalledWith(
      '/api/v1/schedules/id',
      expect.objectContaining({ credentials: 'same-origin', method: 'DELETE' }),
    )
  })
})
