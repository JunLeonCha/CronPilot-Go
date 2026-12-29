export class ApiError extends Error {
  constructor(
    message: string,
    public code: string,
    public requestId?: string,
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  let response: Response
  try {
    response = await fetch(`/api/v1${path}`, {
      ...init,
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', ...init.headers },
    })
  } catch {
    throw new ApiError(
      'Connexion au serveur impossible. Vérifiez votre connexion et réessayez.',
      'NETWORK',
    )
  }
  if (response.status === 204) return undefined as T
  let data: unknown
  try {
    data = await response.json()
  } catch {
    throw new ApiError('Le serveur a envoyé une réponse inattendue. Réessayez.', 'INVALID_RESPONSE')
  }
  if (!response.ok) {
    const error = (data as { error?: { message?: string; code?: string; requestId?: string } })
      .error
    throw new ApiError(
      error?.message || 'Cette opération a échoué. Réessayez.',
      error?.code || 'UNKNOWN',
      error?.requestId,
    )
  }
  return data as T
}

export const post = (body: unknown): RequestInit => ({ method: 'POST', body: JSON.stringify(body) })

export const message = (error: unknown) =>
  error instanceof Error ? error.message : 'Une erreur est survenue. Réessayez.'
