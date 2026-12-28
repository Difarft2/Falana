import type { ApiErrorPayload } from '~/types/api'

export class ApiClientError extends Error {
  status: number
  code: string
  retryAfterSeconds: number | null

  constructor(status: number, code: string, message: string, retryAfterSeconds: number | null = null) {
    super(message)
    this.name = 'ApiClientError'
    this.status = status
    this.code = code
    this.retryAfterSeconds = retryAfterSeconds
  }
}

let unauthorizedHandler: (() => void) | null = null

export function registerUnauthorizedHandler(handler: () => void): void {
  unauthorizedHandler = handler
}

export async function apiRequest<T>(
  path: string,
  options: {
    method?: 'GET' | 'POST' | 'PATCH' | 'DELETE'
    body?: Record<string, unknown>
    query?: Record<string, string | number | boolean | undefined>
    skipUnauthorizedRedirect?: boolean
  } = {},
): Promise<T> {
  const method = options.method ?? 'GET'
  const queryParams = new URLSearchParams()
  if (options.query) {
    for (const [k, v] of Object.entries(options.query)) {
      if (v !== undefined && v !== '') {
        queryParams.set(k, String(v))
      }
    }
  }
  const url = queryParams.toString() ? `${path}?${queryParams.toString()}` : path

  let response: Response
  try {
    response = await fetch(url, {
      method,
      credentials: 'include',
      headers: {
        Accept: 'application/json',
        ...(options.body !== undefined ? { 'Content-Type': 'application/json' } : {}),
      },
      body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
    })
  } catch {
    throw new ApiClientError(0, 'network_error', 'Tidak dapat terhubung ke server FALA Core.')
  }

  if (response.status === 204) {
    return undefined as T
  }

  let data: unknown = null
  const contentType = response.headers.get('content-type') ?? ''
  if (contentType.includes('application/json')) {
    try {
      data = await response.json()
    } catch {
      data = null
    }
  }

  if (!response.ok) {
    const payload = (data ?? {}) as ApiErrorPayload
    const retryHeader = response.headers.get('retry-after')
    const retryAfter =
      typeof payload.retry_after_seconds === 'number'
        ? payload.retry_after_seconds
        : retryHeader && !Number.isNaN(Number(retryHeader))
          ? Number(retryHeader)
          : null

    if (response.status === 401 && !options.skipUnauthorizedRedirect && unauthorizedHandler) {
      unauthorizedHandler()
    }

    throw new ApiClientError(
      response.status,
      payload.error ?? 'request_failed',
      payload.message ?? `Permintaan gagal (HTTP ${response.status}).`,
      retryAfter,
    )
  }

  return data as T
}

export function formatTimestampId(iso: string | null | undefined): string {
  if (!iso) return '—'
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return new Intl.DateTimeFormat('id-ID', {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(date)
}
