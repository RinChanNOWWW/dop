import { useEffect, useState } from 'react'
import {
  Check,
  Clock,
  Copy,
  CornerDownLeft,
  Eye,
  EyeOff,
  FolderOpen,
  Loader2,
  Play,
  RotateCcw,
  ShieldAlert,
  Terminal,
  X,
} from 'lucide-react'
import { api } from '../api'
import type { Command, DryRunResult, Param, Run } from '../types'
import { buildDefaultParamValues, formatDuration, formatRelativeTime } from '../utils'
import { SelectDropdown } from './SelectDropdown'

interface CommandDrawerProps {
  command: Command
  onClose: () => void
  onRunStarted: (run: Run) => void
  onInspectRun: (runId: string) => void
}

export function CommandDrawer({ command, onClose, onRunStarted, onInspectRun }: CommandDrawerProps) {
  const [values, setValues] = useState<Record<string, unknown>>(() =>
    buildDefaultParamValues(command.params)
  )
  const [revealedSecrets, setRevealedSecrets] = useState<Record<string, boolean>>({})
  const [submitting, setSubmitting] = useState(false)
  const [previewLoading, setPreviewLoading] = useState(false)
  const [dryRun, setDryRun] = useState<DryRunResult | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [recentRuns, setRecentRuns] = useState<Run[]>([])
  const [copiedCli, setCopiedCli] = useState(false)

  useEffect(() => {
    setValues(buildDefaultParamValues(command.params))
    setDryRun(null)
    setError(null)
    let active = true
    api
      .listRuns({ command_id: command.id, limit: 5 })
      .then((res) => {
        if (active) setRecentRuns(res.runs || [])
      })
      .catch(() => {})
    return () => {
      active = false
    }
  }, [command])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        onClose()
      } else if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
        e.preventDefault()
        void handleExecute()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  })

  const buildPayload = (): Record<string, unknown> => {
    const payload: Record<string, unknown> = {}
    for (const p of command.params || []) {
      const raw = values[p.name]
      if (p.type === 'number') {
        if (raw !== '' && raw !== undefined && raw !== null) {
          payload[p.name] = Number(raw)
        }
      } else if (p.type === 'bool') {
        payload[p.name] = Boolean(raw)
      } else {
        if (raw !== undefined && raw !== null) {
          payload[p.name] = String(raw)
        }
      }
    }
    return payload
  }

  const handleExecute = async () => {
    setError(null)
    setSubmitting(true)
    try {
      const run = await api.runCommand(command.id, buildPayload())
      onRunStarted(run)
    } catch (err) {
      setError(err instanceof Error ? err.message : '执行失败')
    } finally {
      setSubmitting(false)
    }
  }

  const handleDryRun = async () => {
    setError(null)
    setPreviewLoading(true)
    try {
      const res = await api.dryRunCommand(command.id, buildPayload())
      setDryRun(res)
    } catch (err) {
      setError(err instanceof Error ? err.message : '预览渲染失败')
    } finally {
      setPreviewLoading(false)
    }
  }

  const handleCopyCli = () => {
    const payload = buildPayload()
    const hasParams = Object.keys(payload).length > 0
    const snippet = hasParams
      ? `dop run ${command.id} --params '${JSON.stringify(payload)}'`
      : `dop run ${command.id}`
    void navigator.clipboard.writeText(snippet)
    setCopiedCli(true)
    setTimeout(() => setCopiedCli(false), 1800)
  }

  const updateParam = (name: string, val: unknown) => {
    setValues((prev) => ({ ...prev, [name]: val }))
    setDryRun(null)
    if (error) setError(null)
  }

  return (
    <div className="fixed inset-0 z-40 flex justify-end bg-slate-950/40 backdrop-blur-[2px]" onClick={onClose}>
      <div
        className="animate-drawer flex h-full w-full max-w-xl flex-col bg-white shadow-2xl dark:bg-slate-900 border-l border-slate-200 dark:border-slate-800"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="flex items-start justify-between gap-4 border-b border-slate-200/80 px-6 py-5 dark:border-slate-800">
          <div className="flex items-start gap-3.5 min-w-0">
            <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-indigo-50 text-xl dark:bg-indigo-950/60">
              {command.icon || '⚡'}
            </div>
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-lg font-semibold text-slate-900 dark:text-slate-100">
                  {command.name}
                </h2>
                <span className="rounded-md bg-slate-100 px-2 py-0.5 text-[11px] font-medium text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                  {command.group || 'General'}
                </span>
                {command.confirm && (
                  <span className="inline-flex items-center gap-1 rounded-md bg-amber-50 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:bg-amber-950/60 dark:text-amber-300">
                    <ShieldAlert className="h-3 w-3" />
                    需确认
                  </span>
                )}
              </div>
              <div className="mt-1 flex flex-wrap items-center gap-2.5 text-xs text-slate-500 dark:text-slate-400">
                <span className="font-mono">{command.id}</span>
                {command.workdir && (
                  <span className="inline-flex items-center gap-1 font-mono text-[11px]">
                    <FolderOpen className="h-3.5 w-3.5" />
                    {command.workdir}
                  </span>
                )}
                {command.timeout && (
                  <span className="inline-flex items-center gap-1">
                    <Clock className="h-3.5 w-3.5" />
                    {command.timeout}
                  </span>
                )}
              </div>
            </div>
          </div>

          <button
            type="button"
            onClick={onClose}
            className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-slate-800 dark:hover:text-slate-200 cursor-pointer"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        {/* Scrollable Content */}
        <div className="flex-1 overflow-y-auto px-6 py-5 space-y-6">
          {/* Description & Usage */}
          <section className="space-y-2.5">
            <p className="text-sm leading-relaxed text-slate-700 dark:text-slate-300">
              {command.description}
            </p>
            {command.usage && (
              <div className="rounded-xl border border-indigo-100 bg-indigo-50/50 px-3.5 py-2.5 text-xs leading-relaxed text-indigo-900 dark:border-indigo-900/60 dark:bg-indigo-950/30 dark:text-indigo-200">
                <span className="font-semibold">使用说明：</span>
                {command.usage}
              </div>
            )}
          </section>

          {/* Parameter Form */}
          <section className="space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="text-xs font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
                执行参数 ({command.params?.length || 0})
              </h3>
              {(command.params?.length || 0) > 0 && (
                <button
                  type="button"
                  onClick={() => {
                    setValues(buildDefaultParamValues(command.params))
                    setDryRun(null)
                  }}
                  className="inline-flex items-center gap-1 text-xs text-slate-500 hover:text-indigo-600 dark:text-slate-400 dark:hover:text-indigo-400 cursor-pointer"
                >
                  <RotateCcw className="h-3 w-3" />
                  恢复默认值
                </button>
              )}
            </div>

            {!command.params || command.params.length === 0 ? (
              <div className="rounded-xl border border-dashed border-slate-200 px-4 py-3 text-xs text-slate-500 dark:border-slate-800 dark:text-slate-400">
                该快捷指令无需参数，可直接运行。
              </div>
            ) : (
              <div className="space-y-4">
                {command.params.map((p) => (
                  <ParamField
                    key={p.name}
                    param={p}
                    value={values[p.name]}
                    revealed={Boolean(revealedSecrets[p.name])}
                    onToggleReveal={() =>
                      setRevealedSecrets((prev) => ({ ...prev, [p.name]: !prev[p.name] }))
                    }
                    onChange={(v) => updateParam(p.name, v)}
                  />
                ))}
              </div>
            )}
          </section>

          {/* Error Banner */}
          {error && (
            <div className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-xs text-rose-700 dark:border-rose-900/60 dark:bg-rose-950/50 dark:text-rose-300">
              {error}
            </div>
          )}

          {/* Steps / Dry Run Preview */}
          <section className="space-y-2.5">
            <div className="flex items-center justify-between">
              <h3 className="text-xs font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
                {dryRun ? '渲染后命令预览 (Dry Run)' : `执行步骤 (${command.steps.length})`}
              </h3>
              <button
                type="button"
                onClick={handleDryRun}
                disabled={previewLoading}
                className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 px-2.5 py-1 text-xs font-medium text-slate-600 transition hover:border-indigo-300 hover:text-indigo-600 dark:border-slate-700 dark:text-slate-300 dark:hover:border-indigo-500 cursor-pointer"
              >
                {previewLoading ? (
                  <Loader2 className="h-3 w-3 animate-spin" />
                ) : (
                  <Terminal className="h-3 w-3" />
                )}
                <span>预览命令</span>
              </button>
            </div>

            <div className="space-y-2">
              {command.steps.map((step, idx) => {
                const rendered = dryRun?.steps[idx]
                return (
                  <div
                    key={step.id || idx}
                    className="rounded-xl border border-slate-200/80 bg-slate-50/70 p-3 dark:border-slate-800 dark:bg-slate-950/50"
                  >
                    <div className="flex items-center justify-between gap-2 text-xs">
                      <div className="flex items-center gap-2 font-medium text-slate-700 dark:text-slate-200">
                        <span className="flex h-5 w-5 items-center justify-center rounded-full bg-slate-200 text-[11px] font-semibold text-slate-700 dark:bg-slate-800 dark:text-slate-300">
                          {idx + 1}
                        </span>
                        <span>{step.name || `Step ${idx + 1}`}</span>
                      </div>
                      {step.timeout && (
                        <span className="font-mono text-[11px] text-slate-400">{step.timeout}</span>
                      )}
                    </div>
                    <pre className="mt-2 overflow-x-auto rounded-lg bg-slate-900 px-3 py-2 font-mono text-[12px] leading-relaxed text-slate-100 dark:bg-black/60">
                      <code>{rendered ? rendered.command : step.run}</code>
                    </pre>
                  </div>
                )
              })}
            </div>
          </section>

          {/* Recent Runs for this command */}
          {recentRuns.length > 0 && (
            <section className="space-y-2">
              <h3 className="text-xs font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
                最近执行记录
              </h3>
              <div className="divide-y divide-slate-100 rounded-xl border border-slate-200/80 dark:divide-slate-800 dark:border-slate-800">
                {recentRuns.map((run) => (
                  <button
                    key={run.id}
                    type="button"
                    onClick={() => onInspectRun(run.id)}
                    className="flex w-full items-center justify-between px-3.5 py-2.5 text-left text-xs transition hover:bg-slate-50 dark:hover:bg-slate-800/60 cursor-pointer"
                  >
                    <div className="flex items-center gap-2.5">
                      <span
                        className={`h-2 w-2 rounded-full ${
                          run.status === 'success'
                            ? 'bg-emerald-500'
                            : run.status === 'failed'
                              ? 'bg-rose-500'
                              : run.status === 'running'
                                ? 'bg-indigo-500 animate-pulse'
                                : 'bg-slate-400'
                        }`}
                      />
                      <span className="font-medium capitalize text-slate-700 dark:text-slate-200">
                        {run.status}
                      </span>
                      <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] uppercase text-slate-500 dark:bg-slate-800 dark:text-slate-400">
                        {run.trigger}
                      </span>
                    </div>
                    <div className="flex items-center gap-3 text-slate-400 tabular-nums">
                      <span>{formatDuration(run.duration_ms)}</span>
                      <span>{formatRelativeTime(run.started_at)}</span>
                    </div>
                  </button>
                ))}
              </div>
            </section>
          )}
        </div>

        {/* Sticky Ergonomic Footer */}
        <div className="flex items-center justify-between gap-3 border-t border-slate-200/80 bg-slate-50/80 px-6 py-4 dark:border-slate-800 dark:bg-slate-900/95">
          <button
            type="button"
            onClick={handleCopyCli}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-medium text-slate-600 transition hover:border-slate-300 hover:text-slate-900 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-300 cursor-pointer"
          >
            {copiedCli ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
            <span>{copiedCli ? '已复制 CLI 命令' : '复制 CLI'}</span>
          </button>

          <button
            type="button"
            disabled={submitting}
            onClick={handleExecute}
            className="inline-flex items-center gap-2 rounded-xl bg-indigo-600 px-5 py-2.5 text-sm font-semibold text-white shadow-sm shadow-indigo-500/25 transition hover:bg-indigo-500 active:scale-[0.98] disabled:opacity-60 cursor-pointer"
          >
            {submitting ? (
              <Loader2 className="h-4 w-4 animate-spin" />
            ) : (
              <Play className="h-4 w-4 fill-current" />
            )}
            <span>运行指令</span>
            <kbd className="ml-1 hidden rounded bg-indigo-500/70 px-1.5 py-0.5 text-[10px] font-normal text-indigo-100 sm:inline">
              ⌘↵
            </kbd>
          </button>
        </div>
      </div>
    </div>
  )
}

function ParamField({
  param,
  value,
  revealed,
  onToggleReveal,
  onChange,
}: {
  param: Param
  value: unknown
  revealed: boolean
  onToggleReveal: () => void
  onChange: (val: unknown) => void
}) {
  const type = param.type || 'string'
  const label = param.label || param.name
  const currentText = value === undefined || value === null ? '' : String(value)
  const rawPlaceholder = param.placeholder?.trim() || ''
  const canFillPlaceholder =
    rawPlaceholder !== '' &&
    currentText !== rawPlaceholder &&
    (type !== 'number' || Number.isFinite(Number(rawPlaceholder)))

  return (
    <div className="space-y-1.5">
      <div className="flex items-center justify-between gap-2">
        <label className="flex items-center gap-1.5 text-sm font-medium text-slate-800 dark:text-slate-200">
          <span>{label}</span>
          {param.required && <span className="text-rose-500">*</span>}
          <span className="font-mono text-[11px] font-normal text-slate-400">{param.name}</span>
        </label>
        {param.default !== undefined && param.default !== null && type !== 'secret' && (
          <span className="text-[11px] text-slate-400">
            默认: <code className="font-mono">{String(param.default)}</code>
          </span>
        )}
      </div>

      {param.description && (
        <p className="text-xs text-slate-500 dark:text-slate-400">{param.description}</p>
      )}

      {type === 'bool' ? (
        <button
          type="button"
          role="switch"
          aria-checked={Boolean(value)}
          onClick={() => onChange(!value)}
          className={`inline-flex items-center gap-2.5 rounded-xl border px-3 py-2 text-xs font-medium transition cursor-pointer ${
            value
              ? 'border-indigo-300 bg-indigo-50 text-indigo-700 dark:border-indigo-700 dark:bg-indigo-950/60 dark:text-indigo-300'
              : 'border-slate-200 bg-slate-50 text-slate-600 dark:border-slate-700 dark:bg-slate-800/70 dark:text-slate-400'
          }`}
        >
          <span
            className={`relative inline-flex h-5 w-9 items-center rounded-full transition-colors ${
              value ? 'bg-indigo-600' : 'bg-slate-300 dark:bg-slate-600'
            }`}
          >
            <span
              className={`inline-block h-3.5 w-3.5 transform rounded-full bg-white shadow transition-transform ${
                value ? 'translate-x-4.5' : 'translate-x-1'
              }`}
            />
          </span>
          <span>{value ? '开启 (true)' : '关闭 (false)'}</span>
        </button>
      ) : type === 'enum' || (param.options && param.options.length > 0) ? (
        <SelectDropdown
          value={String(value ?? '')}
          options={param.options || []}
          placeholder={param.placeholder || `选择 ${label}`}
          onChange={(v) => onChange(v)}
        />
      ) : type === 'secret' ? (
        <div className="relative">
          <input
            type={revealed ? 'text' : 'password'}
            value={currentText}
            placeholder={param.placeholder || '输入敏感参数（日志自动脱敏）'}
            onChange={(e) => onChange(e.target.value)}
            className={`w-full rounded-xl border border-slate-200 bg-white py-2.5 pl-3.5 text-sm text-slate-900 outline-none transition focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/20 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100 ${
              canFillPlaceholder ? 'pr-24' : 'pr-10'
            }`}
          />
          <div className="absolute right-2 top-1/2 flex -translate-y-1/2 items-center gap-1">
            {canFillPlaceholder && (
              <button
                type="button"
                onClick={() => onChange(rawPlaceholder)}
                title={`一键填入占位提示：${rawPlaceholder}`}
                className="inline-flex items-center gap-1 rounded-lg border border-slate-200/90 bg-slate-50 px-2 py-1 text-[11px] font-medium text-slate-600 transition hover:border-indigo-300 hover:bg-indigo-50 hover:text-indigo-700 active:scale-95 dark:border-slate-700 dark:bg-slate-700/80 dark:text-slate-300 dark:hover:border-indigo-500/60 dark:hover:bg-indigo-950/70 dark:hover:text-indigo-300 cursor-pointer"
              >
                <CornerDownLeft className="h-3 w-3" />
                <span>填入</span>
              </button>
            )}
            <button
              type="button"
              onClick={onToggleReveal}
              className="rounded-md p-1 text-slate-400 hover:text-slate-600 dark:hover:text-slate-200 cursor-pointer"
            >
              {revealed ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
            </button>
          </div>
        </div>
      ) : (
        <div className="relative">
          <input
            type={type === 'number' ? 'number' : 'text'}
            value={currentText}
            placeholder={param.placeholder || `输入 ${label}`}
            onChange={(e) => onChange(e.target.value)}
            className={`w-full rounded-xl border border-slate-200 bg-white py-2.5 pl-3.5 text-sm text-slate-900 outline-none transition focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/20 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100 ${
              canFillPlaceholder ? 'pr-18' : 'pr-3.5'
            }`}
          />
          {canFillPlaceholder && (
            <button
              type="button"
              onClick={() => onChange(rawPlaceholder)}
              title={`一键填入占位提示：${rawPlaceholder}`}
              className="absolute right-2 top-1/2 -translate-y-1/2 inline-flex items-center gap-1 rounded-lg border border-slate-200/90 bg-slate-50 px-2 py-1 text-[11px] font-medium text-slate-600 transition hover:border-indigo-300 hover:bg-indigo-50 hover:text-indigo-700 active:scale-95 dark:border-slate-700 dark:bg-slate-700/80 dark:text-slate-300 dark:hover:border-indigo-500/60 dark:hover:bg-indigo-950/70 dark:hover:text-indigo-300 cursor-pointer"
            >
              <CornerDownLeft className="h-3 w-3" />
              <span>填入</span>
            </button>
          )}
        </div>
      )}
    </div>
  )
}
