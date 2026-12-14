export type ParamType = 'string' | 'number' | 'bool' | 'enum' | 'secret'

export type RunStatus = 'pending' | 'running' | 'success' | 'failed' | 'canceled'

export type TriggerSource = 'cli' | 'web'

export type LogStream = 'stdout' | 'stderr' | 'system'

export interface Param {
  name: string
  label?: string
  description?: string
  type?: ParamType
  default?: unknown
  required?: boolean
  options?: string[]
  placeholder?: string
}

export interface Step {
  id?: string
  name?: string
  type?: string
  run: string
  workdir?: string
  shell?: string
  env?: Record<string, string>
  timeout?: string
  continue_on_error?: boolean
}

export interface Command {
  id: string
  name: string
  description: string
  usage?: string
  group?: string
  tags?: string[]
  icon?: string
  scope?: string
  workdir?: string
  shell?: string
  env?: Record<string, string>
  confirm?: boolean
  timeout?: string
  params?: Param[]
  steps: Step[]
  source_path?: string
  updated_at?: string
  last_run?: Run
}

export interface RunStep {
  id?: number
  run_id: string
  step_index: number
  step_id: string
  step_name: string
  rendered_cmd: string
  status: RunStatus
  exit_code: number
  error?: string
  started_at?: string
  finished_at?: string
  duration_ms: number
}

export interface Run {
  id: string
  command_id: string
  command_name: string
  trigger: TriggerSource
  params?: Record<string, unknown>
  status: RunStatus
  exit_code: number
  error?: string
  started_at: string
  finished_at?: string
  duration_ms: number
  steps?: RunStep[]
}

export interface LogEntry {
  id?: number
  run_id: string
  step_index: number
  stream: LogStream
  content: string
  timestamp: string
}

export interface DryRunStep {
  step_index: number
  step_id: string
  step_name: string
  type: string
  shell: string
  workdir: string
  env?: Record<string, string>
  command: string
}

export interface DryRunResult {
  command_id: string
  command_name: string
  params: Record<string, unknown>
  steps: DryRunStep[]
}

export interface HealthInfo {
  status: string
  version: string
  commit: string
  workspace: string
  pid: number
  auth_required: boolean
  active_runs: string[]
}
