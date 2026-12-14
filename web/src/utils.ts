import type { Command, Param } from './types'

export function canQuickRun(cmd: Command): boolean {
  for (const p of cmd.params || []) {
    if (p.required && (p.default === undefined || p.default === null || p.default === '')) {
      return false
    }
  }
  return true
}

export function buildDefaultParamValues(params: Param[] = []): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  for (const p of params) {
    if (p.default !== undefined && p.default !== null) {
      out[p.name] = p.default
    } else if (p.type === 'bool') {
      out[p.name] = false
    } else if (p.type === 'enum' && p.options && p.options.length > 0) {
      out[p.name] = p.options[0]
    } else {
      out[p.name] = ''
    }
  }
  return out
}

export function formatDuration(ms?: number): string {
  if (!ms || ms < 0) return '0ms'
  if (ms < 1000) return `${ms}ms`
  const sec = ms / 1000
  if (sec < 60) return `${sec.toFixed(sec < 10 ? 1 : 0)}s`
  const m = Math.floor(sec / 60)
  const rem = Math.round(sec % 60)
  return `${m}m ${rem}s`
}

export function formatRelativeTime(iso?: string): string {
  if (!iso) return ''
  const ts = new Date(iso).getTime()
  if (Number.isNaN(ts)) return ''
  const diff = Math.max(0, Date.now() - ts)
  const sec = Math.floor(diff / 1000)
  if (sec < 10) return '刚刚'
  if (sec < 60) return `${sec}秒前`
  const min = Math.floor(sec / 60)
  if (min < 60) return `${min}分钟前`
  const hr = Math.floor(min / 60)
  if (hr < 24) return `${hr}小时前`
  const day = Math.floor(hr / 24)
  if (day < 30) return `${day}天前`
  return new Date(iso).toLocaleDateString()
}

export function formatClockTime(iso?: string): string {
  if (!iso) return ''
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return ''
  return d.toLocaleTimeString([], { hour12: false })
}

export interface AnsiSegment {
  text: string
  className?: string
}

const ANSI_COLOR_MAP: Record<number, string> = {
  30: 'text-slate-500',
  31: 'text-rose-400',
  32: 'text-emerald-400',
  33: 'text-amber-300',
  34: 'text-sky-400',
  35: 'text-fuchsia-400',
  36: 'text-cyan-300',
  37: 'text-slate-200',
  90: 'text-slate-400',
  91: 'text-rose-300',
  92: 'text-emerald-300',
  93: 'text-amber-200',
  94: 'text-sky-300',
  95: 'text-fuchsia-300',
  96: 'text-cyan-200',
  97: 'text-white',
}

// Parses basic ANSI SGR color codes cleanly into styled spans without innerHTML.
export function parseAnsi(input: string): AnsiSegment[] {
  // eslint-disable-next-line no-control-regex
  const regex = /\x1b\[([0-9;]*)m/g
  const segments: AnsiSegment[] = []
  let lastIndex = 0
  let colorClass = ''
  let bold = false

  let match: RegExpExecArray | null
  while ((match = regex.exec(input)) !== null) {
    if (match.index > lastIndex) {
      segments.push({
        text: input.slice(lastIndex, match.index),
        className: [colorClass, bold ? 'font-semibold' : ''].filter(Boolean).join(' ') || undefined,
      })
    }
    const codes = (match[1] || '0').split(';').map((n) => Number(n))
    for (const code of codes) {
      if (code === 0) {
        colorClass = ''
        bold = false
      } else if (code === 1) {
        bold = true
      } else if (code === 22) {
        bold = false
      } else if (code === 39) {
        colorClass = ''
      } else if (ANSI_COLOR_MAP[code]) {
        colorClass = ANSI_COLOR_MAP[code]
      }
    }
    lastIndex = regex.lastIndex
  }

  if (lastIndex < input.length) {
    segments.push({
      text: input.slice(lastIndex),
      className: [colorClass, bold ? 'font-semibold' : ''].filter(Boolean).join(' ') || undefined,
    })
  }
  return segments.length > 0 ? segments : [{ text: input }]
}
