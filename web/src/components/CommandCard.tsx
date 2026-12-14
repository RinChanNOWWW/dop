import {
  CheckCircle2,
  Clock,
  Layers,
  Loader2,
  Play,
  ShieldAlert,
  SlidersHorizontal,
  XCircle,
  Ban,
} from 'lucide-react'
import type { Command, RunStatus } from '../types'
import { canQuickRun, formatRelativeTime } from '../utils'

interface CommandCardProps {
  command: Command
  isStarting: boolean
  isRunningLive: boolean
  onQuickRun: (cmd: Command) => void
  onOpenDetail: (cmd: Command) => void
  onInspectRun: (runId: string) => void
}

function StatusPill({ status, startedAt, onClick }: { status: RunStatus; startedAt: string; onClick: () => void }) {
  const styles: Record<RunStatus, string> = {
    success: 'text-emerald-600 dark:text-emerald-400 bg-emerald-50 dark:bg-emerald-950/50 border-emerald-200/70 dark:border-emerald-800/60',
    failed: 'text-rose-600 dark:text-rose-400 bg-rose-50 dark:bg-rose-950/50 border-rose-200/70 dark:border-rose-800/60',
    running: 'text-indigo-600 dark:text-indigo-400 bg-indigo-50 dark:bg-indigo-950/50 border-indigo-200/70 dark:border-indigo-800/60',
    pending: 'text-amber-600 dark:text-amber-400 bg-amber-50 dark:bg-amber-950/50 border-amber-200/70 dark:border-amber-800/60',
    canceled: 'text-slate-600 dark:text-slate-400 bg-slate-100 dark:bg-slate-800/70 border-slate-200 dark:border-slate-700',
  }

  const Icon =
    status === 'success'
      ? CheckCircle2
      : status === 'failed'
        ? XCircle
        : status === 'canceled'
          ? Ban
          : Loader2

  return (
    <button
      type="button"
      onClick={(e) => {
        e.stopPropagation()
        onClick()
      }}
      title="查看最近一次执行日志"
      className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium transition hover:opacity-85 cursor-pointer ${styles[status]}`}
    >
      <Icon className={`h-3 w-3 ${status === 'running' || status === 'pending' ? 'animate-spin' : ''}`} />
      <span>{formatRelativeTime(startedAt) || status}</span>
    </button>
  )
}

export function CommandCard({
  command,
  isStarting,
  isRunningLive,
  onQuickRun,
  onOpenDetail,
  onInspectRun,
}: CommandCardProps) {
  const quickRunnable = canQuickRun(command)
  const paramCount = command.params?.length || 0
  const stepCount = command.steps?.length || 0
  const busy = isStarting || isRunningLive

  const handleCardClick = () => {
    if (busy) {
      if (command.last_run) {
        onInspectRun(command.last_run.id)
      }
      return
    }
    if (!quickRunnable) {
      onOpenDetail(command)
      return
    }
    onQuickRun(command)
  }

  return (
    <div
      role="button"
      tabIndex={0}
      onClick={handleCardClick}
      onKeyDown={(e) => {
        if (e.key === 'Enter' || e.key === ' ') {
          e.preventDefault()
          handleCardClick()
        }
      }}
      className={`group relative flex flex-col justify-between rounded-2xl border bg-white p-5 text-left transition-all duration-150 cursor-pointer select-none
        dark:bg-slate-900/90
        ${
          busy
            ? 'border-indigo-400/80 ring-2 ring-indigo-500/20 dark:border-indigo-500/70'
            : 'border-slate-200/90 hover:border-indigo-300 hover:shadow-lg hover:shadow-indigo-500/8 hover:-translate-y-0.5 dark:border-slate-800 dark:hover:border-indigo-500/60 dark:hover:shadow-indigo-950/50'
        }`}
    >
      {/* Top Row: Icon + Group + Configure Action */}
      <div>
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-center gap-3 min-w-0">
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-slate-100 text-lg shadow-inner dark:bg-slate-800/90 group-hover:bg-indigo-50 dark:group-hover:bg-indigo-950/60 transition-colors">
              {command.icon || '⚡'}
            </div>
            <div className="min-w-0">
              <div className="flex items-center gap-1.5">
                <h3 className="truncate text-[15px] font-semibold text-slate-900 dark:text-slate-100 group-hover:text-indigo-600 dark:group-hover:text-indigo-400 transition-colors">
                  {command.name}
                </h3>
                {command.confirm && (
                  <span
                    title="高影响操作，运行前需要确认"
                    className="inline-flex shrink-0 items-center text-amber-500"
                  >
                    <ShieldAlert className="h-3.5 w-3.5" />
                  </span>
                )}
              </div>
              <p className="truncate font-mono text-[11px] text-slate-400 dark:text-slate-500">
                {command.id}
              </p>
            </div>
          </div>

          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation()
              onOpenDetail(command)
            }}
            title="查看详情并自定义参数运行"
            className="inline-flex shrink-0 items-center gap-1.5 rounded-lg border border-slate-200/90 bg-slate-50/80 px-2.5 py-1.5 text-xs font-medium text-slate-600 transition hover:border-indigo-300 hover:bg-indigo-50 hover:text-indigo-700 dark:border-slate-700/80 dark:bg-slate-800/80 dark:text-slate-300 dark:hover:border-indigo-500/60 dark:hover:bg-indigo-950/60 dark:hover:text-indigo-300 cursor-pointer"
          >
            <SlidersHorizontal className="h-3.5 w-3.5" />
            <span>{paramCount > 0 ? '参数' : '详情'}</span>
          </button>
        </div>

        {/* Description */}
        <p className="mt-3 line-clamp-2 min-h-[2.5rem] text-[13px] leading-relaxed text-slate-600 dark:text-slate-400">
          {command.description}
        </p>

        {/* Tags */}
        {command.tags && command.tags.length > 0 && (
          <div className="mt-3 flex flex-wrap gap-1.5">
            {command.tags.slice(0, 4).map((tag) => (
              <span
                key={tag}
                className="rounded-md bg-slate-100 px-2 py-0.5 text-[11px] font-medium text-slate-500 dark:bg-slate-800 dark:text-slate-400"
              >
                #{tag}
              </span>
            ))}
          </div>
        )}
      </div>

      {/* Bottom Ergonomic Action Bar */}
      <div className="mt-4 flex items-center justify-between gap-2 border-t border-slate-100 pt-3 dark:border-slate-800/80">
        <div className="flex items-center gap-2 text-[11px] text-slate-500 dark:text-slate-400">
          <span className="inline-flex items-center gap-1 tabular-nums" title="执行步骤数">
            <Layers className="h-3.5 w-3.5 text-slate-400" />
            {stepCount} 步
          </span>
          {command.last_run ? (
            <StatusPill
              status={isRunningLive ? 'running' : command.last_run.status}
              startedAt={command.last_run.started_at}
              onClick={() => onInspectRun(command.last_run!.id)}
            />
          ) : (
            <span className="inline-flex items-center gap-1 text-slate-400 dark:text-slate-500">
              <Clock className="h-3 w-3" />
              未运行
            </span>
          )}
        </div>

        <span
          className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium transition-all ${
            busy
              ? 'bg-indigo-600 text-white shadow-sm'
              : quickRunnable
                ? 'bg-slate-100 text-slate-700 group-hover:bg-indigo-600 group-hover:text-white group-hover:shadow-sm dark:bg-slate-800 dark:text-slate-200 dark:group-hover:bg-indigo-500'
                : 'bg-amber-50 text-amber-700 group-hover:bg-amber-500 group-hover:text-white dark:bg-amber-950/60 dark:text-amber-300'
          }`}
        >
          {busy ? (
            <>
              <Loader2 className="h-3.5 w-3.5 animate-spin" />
              <span>运行中</span>
            </>
          ) : quickRunnable ? (
            <>
              <Play className="h-3 w-3 fill-current" />
              <span>一键运行</span>
            </>
          ) : (
            <>
              <SlidersHorizontal className="h-3 w-3" />
              <span>填写参数</span>
            </>
          )}
        </span>
      </div>
    </div>
  )
}
