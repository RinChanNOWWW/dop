import type { Command, DryRunResult, HealthInfo, LogEntry, Run } from './types'

const TOKEN_STORAGE_KEY = 'dop_auth_token'

export function getAuthToken(): string {
  return localStorage.getItem(TOKEN_STORAGE_KEY) || ''
}

export function setAuthToken(token: string) {
  if (token.trim()) {
    localStorage.setItem(TOKEN_STORAGE_KEY, token.trim())
  } else {
    localStorage.removeItem(TOKEN_STORAGE_KEY)
  }
}

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const token = getAuthToken()
  const headers = new Headers(init?.headers || {})
  if (!headers.has('Content-Type') && init?.body) {
    headers.set('Content-Type', 'application/json')
  }
  if (token) {
    headers.set('Authorization', `Bearer ${token}`)
  }

  const res = await fetch(path, { ...init, headers })
  const text = await res.text()
  let data: unknown = null
  if (text) {
    try {
      data = JSON.parse(text)
    } catch {
      data = text
    }
  }
  if (!res.ok) {
    const msg =
      typeof data === 'object' && data !== null && 'error' in data
        ? String((data as { error: unknown }).error)
        : `Request failed (${res.status})`
    throw new ApiError(res.status, msg)
  }
  return data as T
}

export const api = {
  health(): Promise<HealthInfo> {
    return request<HealthInfo>('/api/health')
  },

  listCommands(): Promise<{ commands: Command[]; workspace: string }> {
    return request<{ commands: Command[]; workspace: string }>('/api/commands')
  },

  saveCommandOrder(ids: string[]): Promise<{ status: string; count: number }> {
    return request<{ status: string; count: number }>('/api/commands/order', {
      method: 'PUT',
      body: JSON.stringify({ ids }),
    })
  },

  getCommand(id: string): Promise<Command> {
    return request<Command>(`/api/commands/${encodeURIComponent(id)}`)
  },

  runCommand(id: string, params: Record<string, unknown> = {}): Promise<Run> {
    return request<Run>(`/api/commands/${encodeURIComponent(id)}/run`, {
      method: 'POST',
      body: JSON.stringify({ params }),
    })
  },

  dryRunCommand(id: string, params: Record<string, unknown> = {}): Promise<DryRunResult> {
    return request<DryRunResult>(`/api/commands/${encodeURIComponent(id)}/dry-run`, {
      method: 'POST',
      body: JSON.stringify({ params }),
    })
  },

  listRuns(opts?: { command_id?: string; status?: string; limit?: number }): Promise<{ runs: Run[] }> {
    const q = new URLSearchParams()
    if (opts?.command_id) q.set('command_id', opts.command_id)
    if (opts?.status) q.set('status', opts.status)
    if (opts?.limit) q.set('limit', String(opts.limit))
    const qs = q.toString()
    return request<{ runs: Run[] }>(`/api/runs${qs ? `?${qs}` : ''}`)
  },

  getRun(id: string): Promise<{ run: Run; logs: LogEntry[]; active: boolean }> {
    return request<{ run: Run; logs: LogEntry[]; active: boolean }>(
      `/api/runs/${encodeURIComponent(id)}`
    )
  },

  cancelRun(id: string): Promise<{ status: string; id: string }> {
    return request<{ status: string; id: string }>(
      `/api/runs/${encodeURIComponent(id)}/cancel`,
      { method: 'POST' }
    )
  },

  runStreamUrl(id: string): string {
    const token = getAuthToken()
    const base = `/api/runs/${encodeURIComponent(id)}/stream`
    return token ? `${base}?token=${encodeURIComponent(token)}` : base
  },

  globalEventsUrl(): string {
    const token = getAuthToken()
    const base = `/api/events`
    return token ? `${base}?token=${encodeURIComponent(token)}` : base
  },
}
