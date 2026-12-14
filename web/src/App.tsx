import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  Activity,
  History,
  KeyRound,
  LayoutGrid,
  Moon,
  RefreshCw,
  Search,
  Sun,
  Terminal,
  Zap,
} from 'lucide-react'
import { ApiError, api, getAuthToken, setAuthToken } from './api'
import { CommandCard } from './components/CommandCard'
import { CommandDrawer } from './components/CommandDrawer'
import { ConfirmModal } from './components/ConfirmModal'
import { HistoryView } from './components/HistoryView'
import { RunTerminalDrawer } from './components/RunTerminalDrawer'
import type { Command, HealthInfo, Run } from './types'

type Tab = 'shortcuts' | 'history'

export default function App() {
  const [dark, setDark] = useState<boolean>(() => {
    const saved = localStorage.getItem('dop_theme')
    if (saved) return saved === 'dark'
    return window.matchMedia('(prefers-color-scheme: dark)').matches
  })
  const [tab, setTab] = useState<Tab>('shortcuts')
  const [health, setHealth] = useState<HealthInfo | null>(null)
  const [needsAuth, setNeedsAuth] = useState(false)
  const [tokenInput, setTokenInput] = useState('')
  const [authError, setAuthError] = useState<string | null>(null)

  const [commands, setCommands] = useState<Command[]>([])
  const [workspacePath, setWorkspacePath] = useState('')
  const [runs, setRuns] = useState<Run[]>([])
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [toast, setToast] = useState<{ type: 'error' | 'info'; message: string } | null>(null)

  const [search, setSearch] = useState('')
  const [selectedGroup, setSelectedGroup] = useState<string>('ALL')
  const [historyStatus, setHistoryStatus] = useState('')

  const [startingCmdIds, setStartingCmdIds] = useState<Set<string>>(new Set())
  const [liveCommandIds, setLiveCommandIds] = useState<Set<string>>(new Set())
  const [detailCommand, setDetailCommand] = useState<Command | null>(null)
  const [confirmCommand, setConfirmCommand] = useState<Command | null>(null)
  const [activeRunId, setActiveRunId] = useState<string | null>(null)

  const [draggingId, setDraggingId] = useState<string | null>(null)
  const [dragOverId, setDragOverId] = useState<string | null>(null)
  const commandsRef = useRef<Command[]>([])
  const dragDirtyRef = useRef(false)

  const searchRef = useRef<HTMLInputElement | null>(null)

  useEffect(() => {
    commandsRef.current = commands
  }, [commands])

  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark)
    localStorage.setItem('dop_theme', dark ? 'dark' : 'light')
  }, [dark])

  const showToast = useCallback((type: 'error' | 'info', message: string) => {
    setToast({ type, message })
    setTimeout(() => {
      setToast((prev) => (prev?.message === message ? null : prev))
    }, 3500)
  }, [])

  const loadData = useCallback(async (silent = false) => {
    if (!silent) setRefreshing(true)
    try {
      const h = await api.health()
      setHealth(h)
      if (h.auth_required && !getAuthToken()) {
        setNeedsAuth(true)
        setLoading(false)
        setRefreshing(false)
        return
      }
      const [cmdRes, runRes] = await Promise.all([
        api.listCommands(),
        api.listRuns({ status: historyStatus || undefined, limit: 80 }),
      ])
      setCommands(cmdRes.commands || [])
      setWorkspacePath(cmdRes.workspace || h.workspace || '')
      setRuns(runRes.runs || [])
      setNeedsAuth(false)

      const live = new Set<string>()
      for (const r of runRes.runs || []) {
        if (r.status === 'running' || r.status === 'pending') {
          live.add(r.command_id)
        }
      }
      setLiveCommandIds(live)
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setNeedsAuth(true)
        setAuthError('Token 无效或已过期，请重新输入。')
      } else {
        showToast('error', err instanceof Error ? err.message : '加载数据失败')
      }
    } finally {
      setLoading(false)
      setRefreshing(false)
    }
  }, [historyStatus, showToast])

  useEffect(() => {
    void loadData()
  }, [loadData])

  // Subscribe to global run lifecycle events so cards & history auto-refresh in real time.
  useEffect(() => {
    if (needsAuth) return
    const es = new EventSource(api.globalEventsUrl())
    const refresh = () => void loadData(true)
    es.addEventListener('run_started', refresh)
    es.addEventListener('run_finished', refresh)
    return () => es.close()
  }, [needsAuth, loadData])

  // Keyboard shortcut: Cmd/Ctrl+K or '/' focuses search.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setTab('shortcuts')
        searchRef.current?.focus()
      } else if (
        e.key === '/' &&
        document.activeElement?.tagName !== 'INPUT' &&
        document.activeElement?.tagName !== 'TEXTAREA' &&
        !detailCommand &&
        !activeRunId
      ) {
        e.preventDefault()
        setTab('shortcuts')
        searchRef.current?.focus()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [detailCommand, activeRunId])

  const groups = useMemo(() => {
    const counts = new Map<string, number>()
    for (const cmd of commands) {
      const g = cmd.group || 'General'
      counts.set(g, (counts.get(g) || 0) + 1)
    }
    return Array.from(counts.entries())
  }, [commands])

  const filteredCommands = useMemo(() => {
    const q = search.trim().toLowerCase()
    return commands.filter((cmd) => {
      const g = cmd.group || 'General'
      if (selectedGroup !== 'ALL' && g !== selectedGroup) return false
      if (!q) return true
      return (
        cmd.name.toLowerCase().includes(q) ||
        cmd.id.toLowerCase().includes(q) ||
        cmd.description.toLowerCase().includes(q) ||
        g.toLowerCase().includes(q) ||
        (cmd.tags || []).some((t) => t.toLowerCase().includes(q))
      )
    })
  }, [commands, selectedGroup, search])

  const groupedCommands = useMemo(() => {
    const map = new Map<string, Command[]>()
    for (const cmd of filteredCommands) {
      const g = cmd.group || 'General'
      if (!map.has(g)) map.set(g, [])
      map.get(g)!.push(cmd)
    }
    return Array.from(map.entries())
  }, [filteredCommands])

  const executeRun = async (cmdId: string, params: Record<string, unknown> = {}) => {
    setStartingCmdIds((prev) => new Set(prev).add(cmdId))
    try {
      const run = await api.runCommand(cmdId, params)
      setActiveRunId(run.id)
      void loadData(true)
    } catch (err) {
      showToast('error', err instanceof Error ? err.message : '启动执行失败')
    } finally {
      setStartingCmdIds((prev) => {
        const next = new Set(prev)
        next.delete(cmdId)
        return next
      })
    }
  }

  const handleQuickRun = (cmd: Command) => {
    if (cmd.confirm) {
      setConfirmCommand(cmd)
      return
    }
    void executeRun(cmd.id, {})
  }

  const canDragCards = search.trim() === ''

  const handleCardDragStart = (e: React.DragEvent, cmd: Command) => {
    setDraggingId(cmd.id)
    setDragOverId(null)
    dragDirtyRef.current = false
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('text/plain', cmd.id)
  }

  const handleCardDragOver = (e: React.DragEvent, target: Command) => {
    e.preventDefault()
    if (!draggingId || draggingId === target.id) return

    const current = commandsRef.current
    const fromIdx = current.findIndex((c) => c.id === draggingId)
    const toIdx = current.findIndex((c) => c.id === target.id)
    if (fromIdx < 0 || toIdx < 0) return

    // Constrain drag reordering within the same group so group assignment stays clear.
    const fromGroup = current[fromIdx].group || 'General'
    const toGroup = current[toIdx].group || 'General'
    if (fromGroup !== toGroup) return

    e.dataTransfer.dropEffect = 'move'
    setDragOverId(target.id)

    const next = [...current]
    const [moved] = next.splice(fromIdx, 1)
    next.splice(toIdx, 0, moved)
    commandsRef.current = next
    dragDirtyRef.current = true
    setCommands(next)
  }

  const persistCardOrder = () => {
    if (!dragDirtyRef.current) return
    dragDirtyRef.current = false
    const orderedIds = commandsRef.current.map((c) => c.id)
    api.saveCommandOrder(orderedIds).catch((err) => {
      showToast('error', err instanceof Error ? err.message : '保存卡片排序失败')
    })
  }

  const handleCardDrop = (e: React.DragEvent) => {
    e.preventDefault()
    setDraggingId(null)
    setDragOverId(null)
    persistCardOrder()
  }

  const handleCardDragEnd = () => {
    setDraggingId(null)
    setDragOverId(null)
    persistCardOrder()
  }

  const handleUnlock = async (e: React.FormEvent) => {
    e.preventDefault()
    setAuthError(null)
    setAuthToken(tokenInput)
    await loadData()
  }

  if (needsAuth) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-slate-50 px-4 dark:bg-slate-950">
        <form
          onSubmit={handleUnlock}
          className="w-full max-w-sm rounded-2xl border border-slate-200 bg-white p-7 shadow-xl dark:border-slate-800 dark:bg-slate-900"
        >
          <div className="flex items-center gap-3">
            <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-indigo-600 text-white">
              <KeyRound className="h-5 w-5" />
            </div>
            <div>
              <h1 className="text-lg font-semibold text-slate-900 dark:text-slate-100">dop 认证</h1>
              <p className="text-xs text-slate-500">该服务端已启用 Bearer Token 保护</p>
            </div>
          </div>
          <input
            type="password"
            value={tokenInput}
            onChange={(e) => setTokenInput(e.target.value)}
            placeholder="输入 DOP_AUTH_TOKEN"
            autoFocus
            className="mt-5 w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-sm outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-500/20 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100"
          />
          {authError && <p className="mt-2 text-xs text-rose-500">{authError}</p>}
          <button
            type="submit"
            className="mt-4 w-full rounded-xl bg-indigo-600 py-2.5 text-sm font-semibold text-white transition hover:bg-indigo-500 cursor-pointer"
          >
            进入控制台
          </button>
        </form>
      </div>
    )
  }

  return (
    <div className="min-h-screen bg-[#f8fafc] text-slate-900 transition-colors dark:bg-[#0b1120] dark:text-slate-100">
      {/* Top Studio Header */}
      <header className="sticky top-0 z-30 border-b border-slate-200/80 bg-white/85 backdrop-blur-md dark:border-slate-800/80 dark:bg-slate-950/80">
        <div className="mx-auto flex max-w-7xl items-center justify-between gap-4 px-4 py-3.5 sm:px-6">
          {/* Brand */}
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-indigo-600 text-white shadow-sm shadow-indigo-500/30">
              <Zap className="h-5 w-5 fill-current" />
            </div>
            <div>
              <div className="flex items-center gap-2">
                <span className="text-base font-bold tracking-tight">dop</span>
                {health && (
                  <span className="rounded-md bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] text-slate-500 dark:bg-slate-800 dark:text-slate-400">
                    {health.version}
                  </span>
                )}
              </div>
              {workspacePath && (
                <p className="hidden max-w-xs truncate font-mono text-[11px] text-slate-400 md:block">
                  {workspacePath}
                </p>
              )}
            </div>
          </div>

          {/* Search Bar */}
          <div className="relative hidden flex-1 max-w-md sm:block">
            <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
            <input
              ref={searchRef}
              type="text"
              value={search}
              onChange={(e) => {
                setSearch(e.target.value)
                if (tab !== 'shortcuts') setTab('shortcuts')
              }}
              placeholder="搜索快捷指令、标签或 ID..."
              className="w-full rounded-xl border border-slate-200/90 bg-slate-50/90 py-2 pl-10 pr-14 text-sm text-slate-800 outline-none transition placeholder:text-slate-400 focus:border-indigo-400 focus:bg-white focus:ring-2 focus:ring-indigo-500/15 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-100 dark:focus:border-indigo-500"
            />
            <kbd className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 rounded-md border border-slate-200 bg-white px-1.5 py-0.5 font-mono text-[10px] text-slate-400 dark:border-slate-700 dark:bg-slate-800">
              ⌘K
            </kbd>
          </div>

          {/* Right Controls */}
          <div className="flex items-center gap-2">
            {/* Navigation Switch */}
            <div className="inline-flex rounded-xl border border-slate-200/90 bg-slate-100/80 p-1 dark:border-slate-800 dark:bg-slate-900">
              <button
                type="button"
                onClick={() => setTab('shortcuts')}
                className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition cursor-pointer ${
                  tab === 'shortcuts'
                    ? 'bg-white text-slate-900 shadow-xs dark:bg-slate-800 dark:text-white'
                    : 'text-slate-500 hover:text-slate-800 dark:text-slate-400 dark:hover:text-slate-200'
                }`}
              >
                <LayoutGrid className="h-3.5 w-3.5" />
                <span>指令</span>
              </button>
              <button
                type="button"
                onClick={() => setTab('history')}
                className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition cursor-pointer ${
                  tab === 'history'
                    ? 'bg-white text-slate-900 shadow-xs dark:bg-slate-800 dark:text-white'
                    : 'text-slate-500 hover:text-slate-800 dark:text-slate-400 dark:hover:text-slate-200'
                }`}
              >
                <History className="h-3.5 w-3.5" />
                <span>历史</span>
                {liveCommandIds.size > 0 && (
                  <span className="inline-flex h-4 min-w-4 items-center justify-center rounded-full bg-indigo-600 px-1 text-[10px] font-semibold text-white">
                    {liveCommandIds.size}
                  </span>
                )}
              </button>
            </div>

            <button
              type="button"
              onClick={() => void loadData()}
              title="刷新指令与记录"
              className="rounded-xl border border-slate-200/90 bg-white p-2 text-slate-500 transition hover:border-slate-300 hover:text-slate-800 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-400 dark:hover:text-slate-200 cursor-pointer"
            >
              <RefreshCw className={`h-4 w-4 ${refreshing ? 'animate-spin text-indigo-500' : ''}`} />
            </button>

            <button
              type="button"
              onClick={() => setDark((d) => !d)}
              title="切换深色/浅色主题"
              className="rounded-xl border border-slate-200/90 bg-white p-2 text-slate-500 transition hover:border-slate-300 hover:text-slate-800 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-400 dark:hover:text-slate-200 cursor-pointer"
            >
              {dark ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            </button>
          </div>
        </div>
      </header>

      {/* Main Content */}
      <main className="mx-auto max-w-7xl px-4 py-6 sm:px-6 sm:py-8">
        {/* Toast */}
        {toast && (
          <div
            className={`mb-5 flex items-center justify-between rounded-xl border px-4 py-3 text-sm shadow-sm ${
              toast.type === 'error'
                ? 'border-rose-200 bg-rose-50 text-rose-700 dark:border-rose-900/60 dark:bg-rose-950/60 dark:text-rose-200'
                : 'border-indigo-200 bg-indigo-50 text-indigo-700 dark:border-indigo-900/60 dark:bg-indigo-950/60 dark:text-indigo-200'
            }`}
          >
            <span>{toast.message}</span>
          </div>
        )}

        {tab === 'shortcuts' ? (
          <div className="space-y-6">
            {/* Mobile Search */}
            <div className="relative sm:hidden">
              <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-slate-400" />
              <input
                type="text"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="搜索快捷指令..."
                className="w-full rounded-xl border border-slate-200 bg-white py-2.5 pl-10 pr-4 text-sm outline-none dark:border-slate-800 dark:bg-slate-900"
              />
            </div>

            {/* Group Filter Pills + Quick Tip */}
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  onClick={() => setSelectedGroup('ALL')}
                  className={`rounded-full px-3.5 py-1.5 text-xs font-medium transition cursor-pointer ${
                    selectedGroup === 'ALL'
                      ? 'bg-slate-900 text-white shadow-xs dark:bg-indigo-600'
                      : 'border border-slate-200 bg-white text-slate-600 hover:border-slate-300 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-300'
                  }`}
                >
                  全部 ({commands.length})
                </button>
                {groups.map(([groupName, count]) => (
                  <button
                    key={groupName}
                    type="button"
                    onClick={() => setSelectedGroup(groupName)}
                    className={`rounded-full px-3.5 py-1.5 text-xs font-medium transition cursor-pointer ${
                      selectedGroup === groupName
                        ? 'bg-slate-900 text-white shadow-xs dark:bg-indigo-600'
                        : 'border border-slate-200 bg-white text-slate-600 hover:border-slate-300 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-300'
                    }`}
                  >
                    {groupName} ({count})
                  </button>
                ))}
              </div>

              <div className="hidden items-center gap-1.5 text-xs text-slate-400 lg:flex">
                <Activity className="h-3.5 w-3.5" />
                <span>点击卡片查看详情 · 拖拽调整顺序 · 点击「一键运行」按默认参数执行</span>
              </div>
            </div>

            {/* Command Cards */}
            {loading ? (
              <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
                {[1, 2, 3].map((n) => (
                  <div
                    key={n}
                    className="h-44 animate-pulse rounded-2xl border border-slate-200/80 bg-white dark:border-slate-800 dark:bg-slate-900"
                  />
                ))}
              </div>
            ) : groupedCommands.length === 0 ? (
              <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-slate-200 bg-white/70 px-6 py-20 text-center dark:border-slate-800 dark:bg-slate-900/50">
                <Terminal className="h-9 w-9 text-slate-300 dark:text-slate-600" />
                <h3 className="mt-3 text-base font-semibold text-slate-700 dark:text-slate-200">
                  {commands.length === 0 ? '还没有注册任何快捷指令' : '没有匹配的快捷指令'}
                </h3>
                <p className="mt-1.5 max-w-md text-xs leading-relaxed text-slate-500 dark:text-slate-400">
                  {commands.length === 0
                    ? `在 ${workspacePath || '~/.local/dop'}/commands/ 下添加 YAML 文件，或运行 dop add --json '...' 快速创建。`
                    : '尝试调整搜索关键词或切换分组筛选。'}
                </p>
              </div>
            ) : (
              <div className="space-y-8">
                {groupedCommands.map(([groupName, items]) => (
                  <section key={groupName} className="space-y-3.5">
                    {selectedGroup === 'ALL' && (
                      <div className="flex items-center gap-2">
                        <h2 className="text-xs font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
                          {groupName}
                        </h2>
                        <span className="h-px flex-1 bg-slate-200/70 dark:bg-slate-800/80" />
                      </div>
                    )}
                    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
                      {items.map((cmd) => (
                        <CommandCard
                          key={cmd.id}
                          command={cmd}
                          isStarting={startingCmdIds.has(cmd.id)}
                          isRunningLive={liveCommandIds.has(cmd.id)}
                          draggableEnabled={canDragCards}
                          isDragging={draggingId === cmd.id}
                          isDragOver={dragOverId === cmd.id && draggingId !== cmd.id}
                          onDragStart={handleCardDragStart}
                          onDragOver={handleCardDragOver}
                          onDrop={handleCardDrop}
                          onDragEnd={handleCardDragEnd}
                          onQuickRun={handleQuickRun}
                          onOpenDetail={setDetailCommand}
                          onInspectRun={(runId) => setActiveRunId(runId)}
                        />
                      ))}
                    </div>
                  </section>
                ))}
              </div>
            )}
          </div>
        ) : (
          <HistoryView
            runs={runs}
            statusFilter={historyStatus}
            onStatusFilterChange={setHistoryStatus}
            onSelectRun={(runId) => setActiveRunId(runId)}
          />
        )}
      </main>

      {/* Command Detail & Custom Parameter Drawer */}
      {detailCommand && (
        <CommandDrawer
          command={detailCommand}
          onClose={() => setDetailCommand(null)}
          onRunStarted={(run) => {
            setDetailCommand(null)
            setActiveRunId(run.id)
            void loadData(true)
          }}
          onInspectRun={(runId) => {
            setDetailCommand(null)
            setActiveRunId(runId)
          }}
        />
      )}

      {/* Confirmation Modal for confirm=true cards */}
      {confirmCommand && (
        <ConfirmModal
          command={confirmCommand}
          onCancel={() => setConfirmCommand(null)}
          onConfirm={() => {
            const cmd = confirmCommand
            setConfirmCommand(null)
            void executeRun(cmd.id, {})
          }}
          onConfigure={() => {
            const cmd = confirmCommand
            setConfirmCommand(null)
            setDetailCommand(cmd)
          }}
        />
      )}

      {/* Live Execution Terminal Drawer */}
      {activeRunId && (
        <RunTerminalDrawer
          runId={activeRunId}
          onClose={() => setActiveRunId(null)}
          onRerun={(cmdId, params) => {
            void executeRun(cmdId, params)
          }}
          onRunFinished={() => void loadData(true)}
        />
      )}
    </div>
  )
}
