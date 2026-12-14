import { useEffect, useRef, useState } from 'react'
import {
  Ban,
  Check,
  CheckCircle2,
  Copy,
  Loader2,
  RotateCw,
  Square,
  Terminal,
  X,
  XCircle,
} from 'lucide-react'
import { api } from '../api'
import type { LogEntry, Run, RunStep } from '../types'
import { formatClockTime, formatDuration, parseAnsi } from '../utils'

interface RunTerminalDrawerProps {
  runId: string
  onClose: () => void
  onRerun?: (commandId: string, params: Record<string, unknown>) => void
  onRunFinished?: () => void
}

export function RunTerminalDrawer({
  runId,
  onClose,
  onRerun,
  onRunFinished,
}: RunTerminalDrawerProps) {
  const [run, setRun] = useState<Run | null>(null)
  const [logs, setLogs] = useState<LogEntry[]>([])
  const [active, setActive] = useState(false)
  const [selectedStep, setSelectedStep] = useState<number | null>(null)
  const [autoScroll, setAutoScroll] = useState(true)
  const [copied, setCopied] = useState(false)
  const [canceling, setCanceling] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const logEndRef = useRef<HTMLDivElement | null>(null)
  const seenLogIds = useRef<Set<number>>(new Set())

  useEffect(() => {
    setRun(null)
    setLogs([])
    setSelectedStep(null)
    setError(null)
    setCanceling(false)
    seenLogIds.current = new Set()

    const es = new EventSource(api.runStreamUrl(runId))

    es.addEventListener('snapshot', (e: MessageEvent) => {
      try {
        const data = JSON.parse(e.data) as { run: Run; logs: LogEntry[]; active: boolean }
        setRun(data.run)
        setActive(Boolean(data.active))
        if (data.logs && data.logs.length > 0) {
          setLogs((prev) => {
            const next = [...prev]
            for (const entry of data.logs) {
              if (entry.id && seenLogIds.current.has(entry.id)) continue
              if (entry.id) seenLogIds.current.add(entry.id)
              next.push(entry)
            }
            return next
          })
        }
      } catch {
        // ignore parse errors
      }
    })

    es.addEventListener('step_started', (e: MessageEvent) => {
      try {
        const ev = JSON.parse(e.data) as { step?: RunStep }
        if (!ev.step) return
        setRun((prev) => updateStepInRun(prev, ev.step!))
      } catch {}
    })

    es.addEventListener('step_finished', (e: MessageEvent) => {
      try {
        const ev = JSON.parse(e.data) as { step?: RunStep }
        if (!ev.step) return
        setRun((prev) => updateStepInRun(prev, ev.step!))
      } catch {}
    })

    es.addEventListener('log', (e: MessageEvent) => {
      try {
        const ev = JSON.parse(e.data) as { log?: LogEntry }
        const entry = ev.log
        if (!entry) return
        if (entry.id && seenLogIds.current.has(entry.id)) return
        if (entry.id) seenLogIds.current.add(entry.id)
        setLogs((prev) => [...prev, entry])
      } catch {}
    })

    es.addEventListener('run_finished', (e: MessageEvent) => {
      try {
        const ev = JSON.parse(e.data) as { run?: Run }
        if (ev.run) {
          setRun(ev.run)
        }
        setActive(false)
        setCanceling(false)
        onRunFinished?.()
      } catch {}
    })

    es.addEventListener('done', () => {
      setActive(false)
      es.close()
    })

    es.onerror = () => {
      // Fallback fetch if SSE fails to connect (e.g. non-200)
      if (!run) {
        api
          .getRun(runId)
          .then((res) => {
            setRun(res.run)
            setLogs(res.logs || [])
            setActive(res.active)
          })
          .catch((err) => {
            setError(err instanceof Error ? err.message : '加载执行日志失败')
          })
      }
      es.close()
    }

    return () => {
      es.close()
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [runId])

  useEffect(() => {
    if (autoScroll && logEndRef.current) {
      logEndRef.current.scrollIntoView({ behavior: 'smooth', block: 'end' })
    }
  }, [logs.length, autoScroll])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  const filteredLogs =
    selectedStep === null ? logs : logs.filter((l) => l.step_index === selectedStep)

  const handleCopyLogs = () => {
    const text = filteredLogs.map((l) => l.content).join('\n')
    void navigator.clipboard.writeText(text)
    setCopied(true)
    setTimeout(() => setCopied(false), 1800)
  }

  const handleCancel = async () => {
    setCanceling(true)
    try {
      await api.cancelRun(runId)
    } catch (err) {
      setCanceling(false)
      setError(err instanceof Error ? err.message : '取消失败')
    }
  }

  const isRunning = run?.status === 'running' || run?.status === 'pending'

  return (
    <div
      className="fixed inset-0 z-50 flex justify-end bg-slate-950/45 backdrop-blur-[2px]"
      onClick={onClose}
    >
      <div
        className="animate-drawer flex h-full w-full max-w-3xl flex-col bg-white shadow-2xl dark:bg-slate-900 border-l border-slate-200 dark:border-slate-800"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Top Bar */}
        <div className="flex items-center justify-between gap-4 border-b border-slate-200/80 px-6 py-4 dark:border-slate-800">
          <div className="flex items-center gap-3 min-w-0">
            <StatusBadge status={run?.status || 'running'} />
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <h2 className="truncate text-base font-semibold text-slate-900 dark:text-slate-100">
                  {run?.command_name || '加载执行记录...'}
                </h2>
                {run && (
                  <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] uppercase text-slate-500 dark:bg-slate-800 dark:text-slate-400">
                    {run.trigger}
                  </span>
                )}
              </div>
              <div className="flex items-center gap-3 text-xs text-slate-400 tabular-nums">
                <span className="font-mono">{runId.slice(0, 8)}</span>
                {run && <span>{formatClockTime(run.started_at)}</span>}
                {run && !isRunning && <span>耗时 {formatDuration(run.duration_ms)}</span>}
                {run && !isRunning && run.exit_code !== 0 && (
                  <span className="text-rose-500">exit {run.exit_code}</span>
                )}
              </div>
            </div>
          </div>

          <div className="flex items-center gap-2">
            {isRunning && active && (
              <button
                type="button"
                disabled={canceling}
                onClick={handleCancel}
                className="inline-flex items-center gap-1.5 rounded-xl bg-rose-600 px-3 py-1.5 text-xs font-semibold text-white transition hover:bg-rose-500 disabled:opacity-60 cursor-pointer"
              >
                {canceling ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Square className="h-3 w-3 fill-current" />}
                <span>停止</span>
              </button>
            )}
            {!isRunning && run && onRerun && (
              <button
                type="button"
                onClick={() => onRerun(run.command_id, run.params || {})}
                className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 transition hover:border-indigo-300 hover:text-indigo-600 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200 cursor-pointer"
              >
                <RotateCw className="h-3.5 w-3.5" />
                <span>再次运行</span>
              </button>
            )}
            <button
              type="button"
              onClick={handleCopyLogs}
              className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600 transition hover:border-slate-300 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-300 cursor-pointer"
            >
              {copied ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
              <span>{copied ? '已复制' : '复制日志'}</span>
            </button>
            <button
              type="button"
              onClick={onClose}
              className="rounded-lg p-1.5 text-slate-400 transition hover:bg-slate-100 hover:text-slate-700 dark:hover:bg-slate-800 cursor-pointer"
            >
              <X className="h-5 w-5" />
            </button>
          </div>
        </div>

        {/* Parameters Summary Strip */}
        {run?.params && Object.keys(run.params).length > 0 && (
          <div className="flex flex-wrap items-center gap-1.5 border-b border-slate-100 bg-slate-50/70 px-6 py-2.5 text-xs dark:border-slate-800/80 dark:bg-slate-900/70">
            <span className="text-slate-400 mr-1">参数:</span>
            {Object.entries(run.params).map(([k, v]) => (
              <span
                key={k}
                className="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-2 py-0.5 font-mono text-[11px] text-slate-700 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-300"
              >
                <span className="text-slate-400">{k}=</span>
                <span>{String(v)}</span>
              </span>
            ))}
          </div>
        )}

        {/* Stepper Bar */}
        {run?.steps && run.steps.length > 0 && (
          <div className="flex items-center gap-2 overflow-x-auto border-b border-slate-200/80 px-6 py-3 dark:border-slate-800">
            <button
              type="button"
              onClick={() => setSelectedStep(null)}
              className={`shrink-0 rounded-lg px-2.5 py-1 text-xs font-medium transition cursor-pointer ${
                selectedStep === null
                  ? 'bg-slate-900 text-white dark:bg-indigo-600'
                  : 'bg-slate-100 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300'
              }`}
            >
              全部步骤
            </button>
            {run.steps.map((step) => {
              const activeTab = selectedStep === step.step_index
              return (
                <button
                  key={step.step_index}
                  type="button"
                  onClick={() => setSelectedStep(activeTab ? null : step.step_index)}
                  className={`inline-flex shrink-0 items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-medium transition cursor-pointer ${
                    activeTab
                      ? 'border-indigo-500 bg-indigo-50 text-indigo-700 dark:bg-indigo-950/60 dark:text-indigo-300'
                      : 'border-slate-200 bg-white text-slate-700 hover:border-slate-300 dark:border-slate-700 dark:bg-slate-800/80 dark:text-slate-300'
                  }`}
                >
                  <StepDot status={step.status} />
                  <span>
                    {step.step_index + 1}. {step.step_name}
                  </span>
                  {step.duration_ms > 0 && (
                    <span className="text-[10px] text-slate-400 tabular-nums">
                      {formatDuration(step.duration_ms)}
                    </span>
                  )}
                </button>
              )
            })}
          </div>
        )}

        {/* Selected Step Command Preview */}
        {selectedStep !== null && run?.steps?.[selectedStep]?.rendered_cmd && (
          <div className="border-b border-slate-800 bg-slate-950 px-6 py-2 text-xs text-slate-400 font-mono flex items-center gap-2 overflow-x-auto">
            <Terminal className="h-3.5 w-3.5 shrink-0 text-indigo-400" />
            <span className="text-slate-300 whitespace-pre">{run.steps[selectedStep].rendered_cmd}</span>
          </div>
        )}

        {/* Error banner if any */}
        {(error || run?.error) && (
          <div className="border-b border-rose-900/40 bg-rose-950/90 px-6 py-2.5 text-xs text-rose-200">
            {error || run?.error}
          </div>
        )}

        {/* Live Terminal Output */}
        <div className="relative flex-1 overflow-y-auto bg-[#0d1117] px-5 py-4 font-mono text-[12.5px] leading-6 text-slate-200">
          {filteredLogs.length === 0 ? (
            <div className="flex h-full items-center justify-center text-slate-500">
              {isRunning ? (
                <span className="inline-flex items-center gap-2">
                  <Loader2 className="h-4 w-4 animate-spin text-indigo-400" />
                  等待命令输出...
                </span>
              ) : (
                <span>无输出日志</span>
              )}
            </div>
          ) : (
            <div className="space-y-0.5">
              {filteredLogs.map((entry, idx) => {
                const segments = parseAnsi(entry.content)
                return (
                  <div
                    key={entry.id ?? idx}
                    className={`flex gap-3 rounded px-1.5 hover:bg-white/[0.03] ${
                      entry.stream === 'stderr'
                        ? 'text-rose-300'
                        : entry.stream === 'system'
                          ? 'text-amber-300 italic'
                          : 'text-slate-200'
                    }`}
                  >
                    <span className="w-8 shrink-0 select-none text-right text-[11px] text-slate-600 tabular-nums">
                      {idx + 1}
                    </span>
                    <span className="whitespace-pre-wrap break-all">
                      {segments.map((seg, si) => (
                        <span key={si} className={seg.className}>
                          {seg.text}
                        </span>
                      ))}
                    </span>
                  </div>
                )
              })}
              <div ref={logEndRef} />
            </div>
          )}
        </div>

        {/* Footer Strip */}
        <div className="flex items-center justify-between border-t border-slate-800 bg-[#0b0f14] px-5 py-2 text-[11px] text-slate-400">
          <span className="tabular-nums">{filteredLogs.length} 行日志</span>
          <label className="inline-flex items-center gap-1.5 cursor-pointer select-none">
            <input
              type="checkbox"
              checked={autoScroll}
              onChange={(e) => setAutoScroll(e.target.checked)}
              className="rounded border-slate-600 bg-slate-800 text-indigo-500"
            />
            <span>自动滚动到底部</span>
          </label>
        </div>
      </div>
    </div>
  )
}

function updateStepInRun(prev: Run | null, step: RunStep): Run | null {
  if (!prev) return prev
  const steps = prev.steps ? [...prev.steps] : []
  const idx = steps.findIndex((s) => s.step_index === step.step_index)
  if (idx >= 0) {
    steps[idx] = step
  } else {
    steps.push(step)
  }
  return { ...prev, steps }
}

function StatusBadge({ status }: { status: Run['status'] }) {
  if (status === 'success') {
    return (
      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-emerald-50 text-emerald-600 dark:bg-emerald-950/60 dark:text-emerald-400">
        <CheckCircle2 className="h-5 w-5" />
      </span>
    )
  }
  if (status === 'failed') {
    return (
      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-rose-50 text-rose-600 dark:bg-rose-950/60 dark:text-rose-400">
        <XCircle className="h-5 w-5" />
      </span>
    )
  }
  if (status === 'canceled') {
    return (
      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-slate-100 text-slate-500 dark:bg-slate-800 dark:text-slate-400">
        <Ban className="h-5 w-5" />
      </span>
    )
  }
  return (
    <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-indigo-50 text-indigo-600 dark:bg-indigo-950/60 dark:text-indigo-400">
      <Loader2 className="h-5 w-5 animate-spin" />
    </span>
  )
}

function StepDot({ status }: { status: RunStep['status'] }) {
  if (status === 'success') return <span className="h-2 w-2 rounded-full bg-emerald-500" />
  if (status === 'failed') return <span className="h-2 w-2 rounded-full bg-rose-500" />
  if (status === 'running') return <span className="h-2 w-2 rounded-full bg-indigo-500 animate-pulse" />
  if (status === 'canceled') return <span className="h-2 w-2 rounded-full bg-slate-400" />
  return <span className="h-2 w-2 rounded-full bg-slate-300 dark:bg-slate-600" />
}
