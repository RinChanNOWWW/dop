import { Ban, CheckCircle2, Loader2, Terminal, XCircle } from 'lucide-react'
import type { Run, RunStatus } from '../types'
import { formatDuration, formatRelativeTime } from '../utils'

interface HistoryViewProps {
  runs: Run[]
  statusFilter: string
  onStatusFilterChange: (s: string) => void
  onSelectRun: (runId: string) => void
}

const STATUS_OPTIONS = [
  { key: '', label: '全部' },
  { key: 'running', label: '运行中' },
  { key: 'success', label: '成功' },
  { key: 'failed', label: '失败' },
  { key: 'canceled', label: '已取消' },
]

export function HistoryView({
  runs,
  statusFilter,
  onStatusFilterChange,
  onSelectRun,
}: HistoryViewProps) {
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-1.5">
          {STATUS_OPTIONS.map((opt) => (
            <button
              key={opt.key}
              type="button"
              onClick={() => onStatusFilterChange(opt.key)}
              className={`rounded-full px-3 py-1.5 text-xs font-medium transition cursor-pointer ${
                statusFilter === opt.key
                  ? 'bg-slate-900 text-white dark:bg-indigo-600'
                  : 'bg-white text-slate-600 border border-slate-200 hover:border-slate-300 dark:bg-slate-900 dark:border-slate-800 dark:text-slate-300'
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>
        <span className="text-xs text-slate-400 tabular-nums">共 {runs.length} 条记录</span>
      </div>

      {runs.length === 0 ? (
        <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-slate-200 bg-white/60 py-16 text-center dark:border-slate-800 dark:bg-slate-900/40">
          <Terminal className="h-8 w-8 text-slate-300 dark:text-slate-600" />
          <p className="mt-3 text-sm font-medium text-slate-600 dark:text-slate-400">暂无执行记录</p>
          <p className="mt-1 text-xs text-slate-400">通过前端卡片或 dop cli 运行的指令都会自动记录在这里</p>
        </div>
      ) : (
        <div className="overflow-hidden rounded-2xl border border-slate-200/90 bg-white dark:border-slate-800 dark:bg-slate-900/90">
          <div className="divide-y divide-slate-100 dark:divide-slate-800/80">
            {runs.map((run) => (
              <button
                key={run.id}
                type="button"
                onClick={() => onSelectRun(run.id)}
                className="flex w-full items-center justify-between gap-4 px-5 py-3.5 text-left transition hover:bg-slate-50/90 dark:hover:bg-slate-800/50 cursor-pointer"
              >
                <div className="flex items-center gap-3.5 min-w-0">
                  <RunStatusIcon status={run.status} />
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="truncate text-sm font-semibold text-slate-900 dark:text-slate-100">
                        {run.command_name}
                      </span>
                      <span className="hidden font-mono text-[11px] text-slate-400 sm:inline">
                        {run.command_id}
                      </span>
                      <span
                        className={`rounded px-1.5 py-0.5 font-mono text-[10px] font-medium uppercase ${
                          run.trigger === 'cli'
                            ? 'bg-sky-50 text-sky-700 dark:bg-sky-950/60 dark:text-sky-300'
                            : 'bg-indigo-50 text-indigo-700 dark:bg-indigo-950/60 dark:text-indigo-300'
                        }`}
                      >
                        {run.trigger}
                      </span>
                    </div>
                    <div className="mt-0.5 flex flex-wrap items-center gap-2 text-xs text-slate-400">
                      <span className="font-mono">{run.id.slice(0, 8)}</span>
                      {run.params && Object.keys(run.params).length > 0 && (
                        <span className="truncate max-w-md font-mono text-[11px] text-slate-500 dark:text-slate-400">
                          {Object.entries(run.params)
                            .map(([k, v]) => `${k}=${String(v)}`)
                            .join(' · ')}
                        </span>
                      )}
                    </div>
                  </div>
                </div>

                <div className="flex shrink-0 items-center gap-4 text-xs text-slate-500 dark:text-slate-400 tabular-nums">
                  <span>{formatDuration(run.duration_ms)}</span>
                  <span className="w-16 text-right text-slate-400">
                    {formatRelativeTime(run.started_at)}
                  </span>
                </div>
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}

function RunStatusIcon({ status }: { status: RunStatus }) {
  if (status === 'success') {
    return <CheckCircle2 className="h-5 w-5 shrink-0 text-emerald-500" />
  }
  if (status === 'failed') {
    return <XCircle className="h-5 w-5 shrink-0 text-rose-500" />
  }
  if (status === 'canceled') {
    return <Ban className="h-5 w-5 shrink-0 text-slate-400" />
  }
  return <Loader2 className="h-5 w-5 shrink-0 animate-spin text-indigo-500" />
}
