/** Error returned by the API: {"error": {"code", "message", "fields"?}}. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly fields: Record<string, string> = {},
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

/** body is sent as JSON, except a Blob (a backup file), sent as it is. */
export async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const blob = body instanceof Blob
  let res: Response
  try {
    res = await fetch(path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': blob ? 'application/gzip' : 'application/json' },
      body: body === undefined ? undefined : blob ? body : JSON.stringify(body),
    })
  } catch (err) {
    throw new ApiError(0, 'network_error', String(err))
  }

  const data: unknown = res.status === 204 ? undefined : await res.json().catch(() => undefined)
  if (!res.ok) {
    const e = (data as { error?: { code?: string; message?: string; fields?: Record<string, string> } })?.error
    throw new ApiError(res.status, e?.code ?? 'unknown_error', e?.message ?? res.statusText, e?.fields)
  }
  return data as T
}
