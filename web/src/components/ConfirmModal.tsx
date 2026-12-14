import { useEffect } from 'react'
import { Play, ShieldAlert, SlidersHorizontal, X } from 'lucide-react'
import type { Command } from '../types'

interface ConfirmModalProps {
  command: Command
  onCancel: () => void
  onConfirm: () => void
  onConfigure: () => void
}

export function ConfirmModal({ command, onCancel, onConfirm, onConfigure }: ConfirmModalProps) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onCancel()
      if (e.key === 'Enter') {
        e.preventDefault()
        onConfirm()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onCancel, onConfirm])

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/50 p-4 backdrop-blur-[2px]"
      onClick={onCancel}
    >
      <div
        className="w-full max-w-md rounded-2xl border border-slate-200 bg-white p-6 shadow-2xl dark:border-slate-800 dark:bg-slate-900"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-start justify-between gap-3">
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-amber-50 text-amber-600 dark:bg-amber-950/60 dark:text-amber-400">
              <ShieldAlert className="h-5 w-5" />
            </div>
            <div>
              <h3 className="text-base font-semibold text-slate-900 dark:text-slate-100">
                确认运行「{command.name}」？
              </h3>
              <p className="font-mono text-xs text-slate-400">{command.id}</p>
            </div>
          </div>
          <button
            type="button"
            onClick={onCancel}
            className="rounded-lg p-1 text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-pointer"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        <p className="mt-4 text-sm leading-relaxed text-slate-600 dark:text-slate-300">
          {command.description}
        </p>

        {command.params && command.params.length > 0 && (
          <div className="mt-3 rounded-xl bg-slate-50 px-3.5 py-2.5 text-xs text-slate-600 dark:bg-slate-800/70 dark:text-slate-300">
            <div className="font-medium text-slate-500 dark:text-slate-400 mb-1">将使用默认参数：</div>
            <div className="flex flex-wrap gap-1.5 font-mono">
              {command.params.map((p) => (
                <span
                  key={p.name}
                  className="rounded bg-white px-2 py-0.5 border border-slate-200 dark:bg-slate-900 dark:border-slate-700"
                >
                  {p.name}={p.type === 'secret' ? '***' : String(p.default ?? '')}
                </span>
              ))}
            </div>
          </div>
        )}

        <div className="mt-6 flex items-center justify-between gap-2">
          <button
            type="button"
            onClick={onConfigure}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 px-3 py-2 text-xs font-medium text-slate-600 transition hover:border-indigo-300 hover:text-indigo-600 dark:border-slate-700 dark:text-slate-300 cursor-pointer"
          >
            <SlidersHorizontal className="h-3.5 w-3.5" />
            <span>调整参数</span>
          </button>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={onCancel}
              className="rounded-xl px-4 py-2 text-xs font-medium text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800 cursor-pointer"
            >
              取消
            </button>
            <button
              type="button"
              onClick={onConfirm}
              className="inline-flex items-center gap-1.5 rounded-xl bg-amber-600 px-4 py-2 text-xs font-semibold text-white shadow-sm transition hover:bg-amber-500 cursor-pointer"
            >
              <Play className="h-3.5 w-3.5 fill-current" />
              <span>确认运行</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  )
}
