// Formatting shared by the list, the detail pane and the dialogs. It
// follows the terminal app's wording.
import type { Task } from './api'

export const priorities = [
  { value: 0, marker: '·', label: 'None' },
  { value: 1, marker: '!', label: 'Low' },
  { value: 2, marker: '!!', label: 'Medium' },
  { value: 3, marker: '!!!', label: 'High' },
]

export const views = [
  { id: 'all', label: 'All', key: '1' },
  { id: 'today', label: 'Today', key: '2' },
  { id: 'upcoming', label: 'Upcoming', key: '3' },
  { id: 'done', label: 'Done', key: '4' },
] as const

export const sorts = [
  { id: 'due', label: 'Due date' },
  { id: 'priority', label: 'Priority' },
  { id: 'created', label: 'Created' },
  { id: 'title', label: 'Title' },
] as const

export function startOfDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate())
}

function dayDiff(due: Date, now: Date): number {
  return Math.round((startOfDay(due).getTime() - startOfDay(now).getTime()) / 86_400_000)
}

/** Short due label for the list: Today, Tomorrow, Yesterday or "Dec 14". */
export function dueLabel(iso: string | null | undefined, now = new Date()): string {
  if (!iso) return ''
  const due = new Date(iso)
  const days = dayDiff(due, now)
  if (days === 0) return 'Today'
  if (days === 1) return 'Tomorrow'
  if (days === -1) return 'Yesterday'
  const sameYear = due.getFullYear() === now.getFullYear()
  return due.toLocaleDateString(undefined, sameYear ? { month: 'short', day: 'numeric' } : { month: 'short', day: 'numeric', year: 'numeric' })
}

/** Full due date for the detail pane: "Mon, Dec 14 · 15:04". */
export function dueFull(iso: string | null | undefined): string {
  if (!iso) return 'None'
  const due = new Date(iso)
  const date = due.toLocaleDateString(undefined, { weekday: 'short', month: 'short', day: 'numeric' })
  return `${date} · ${clock(due)}`
}

export function clock(d: Date): string {
  return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
}

export function isOverdue(task: Task, now = new Date()): boolean {
  if (!task.due_at || task.status === 'done') return false
  return dayDiff(new Date(task.due_at), now) < 0
}

export function isDueToday(task: Task, now = new Date()): boolean {
  return !!task.due_at && task.status !== 'done' && dayDiff(new Date(task.due_at), now) === 0
}

export function statusLabel(status: string): string {
  return status === 'in_progress' ? 'In progress' : status === 'done' ? 'Done' : 'Todo'
}

/** Durations as the terminal app writes them: 45s, 12m, 1h 05m. */
export function duration(seconds: number): string {
  seconds = Math.max(0, Math.floor(seconds))
  if (seconds < 60) return `${seconds}s`
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m`
  const h = Math.floor(seconds / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  return `${h}h ${String(m).padStart(2, '0')}m`
}

/** Running timers read like a stopwatch: 4:05 or 1:02:09. */
export function stopwatch(seconds: number): string {
  seconds = Math.max(0, Math.floor(seconds))
  const h = Math.floor(seconds / 3600)
  const m = Math.floor((seconds % 3600) / 60)
  const s = seconds % 60
  const mm = h > 0 ? String(m).padStart(2, '0') : String(m)
  return `${h > 0 ? h + ':' : ''}${mm}:${String(s).padStart(2, '0')}`
}

export function trackedSeconds(task: Task, now = Date.now()): number {
  let total = 0
  for (const e of task.time_entries ?? []) {
    const start = new Date(e.started_at).getTime()
    const end = e.ended_at ? new Date(e.ended_at).getTime() : now
    total += Math.max(0, end - start) / 1000
  }
  return total
}

export function runningEntry(task: Task) {
  return (task.time_entries ?? []).find((e) => !e.ended_at) ?? null
}

export function agentStatusText(status: string): string {
  return (
    {
      starting: 'starting',
      running: 'working',
      needs_review: 'ready for review',
      failed: 'failed',
      cancelled: 'stopped',
    } as Record<string, string>
  )[status] ?? status
}

// agentQueued reports whether an agent waits for the task to be started.
export function agentQueued(task: Task): boolean {
  return !!task.pending_agent && task.status !== 'done' && !agentActive(task)
}

export function agentActive(task: Task): boolean {
  const s = task.agent_run?.status
  return s === 'starting' || s === 'running'
}

export function plural(n: number, one: string, many: string): string {
  return `${n} ${n === 1 ? one : many}`
}

export function createdLabel(iso: string): string {
  const d = new Date(iso)
  const sameYear = d.getFullYear() === new Date().getFullYear()
  return d.toLocaleDateString(undefined, sameYear ? { month: 'short', day: 'numeric' } : { month: 'short', day: 'numeric', year: 'numeric' })
}

export function fileSize(bytes: number): string {
  if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${bytes} B`
}
