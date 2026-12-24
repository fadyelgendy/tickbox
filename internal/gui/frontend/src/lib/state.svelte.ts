// App state and the actions that change it. Every action calls the Go
// service, shows its message as a toast, and reloads the snapshot.
import { Events } from '@wailsio/runtime'
import {
  api,
  Query,
  TaskInput,
  type AgentKind,
  type Attachment,
  type Project,
  type Snapshot,
  type Tag,
  type Task,
  type UpdateInfo,
} from './api'
import { isOverdue, isDueToday, startOfDay } from './format'
import { playChime } from './sound.svelte'
import { syncNotifications } from './notify.svelte'

export const KANBAN_STATUSES = ['todo', 'in_progress', 'done'] as const
export type KanbanStatus = (typeof KANBAN_STATUSES)[number]
export type KanbanDueFilter = 'all' | 'overdue' | 'today' | 'upcoming'
export type KanbanDoneWindow = 'all' | '7d' | 'today'

export type Modal =
  | { kind: 'form'; input: TaskInput; agentLocked: string }
  | { kind: 'confirm'; title: string; text: string; confirm: string; run: () => Promise<void> }
  | { kind: 'move'; task: Task }
  | { kind: 'settings'; project: Project | null } // null: a new project
  | { kind: 'agent-settings'; agent: AgentKind }
  | { kind: 'agent'; task: Task }
  | { kind: 'log'; runId: number; title: string }
  | { kind: 'report' }
  | { kind: 'help' }
  | { kind: 'name'; target: 'new-project' | 'project' | 'tag'; id: number; value: string }
  | { kind: 'tag-filter' }
  | { kind: 'preview'; taskId: number; attachmentId: number }

export type Toast = { id: number; text: string; undo: boolean; error: boolean }

export const app = $state({
  snap: null as Snapshot | null,
  // projectId 0 is Home, where the app opens.
  query: { projectId: 0, tag: '', view: 'all', search: '', hideDone: false, sort: 'due' },
  agentsOpen: false,
  // kanbanOpen switches to the full-window Kanban board across projects.
  kanbanOpen: false,
  kanbanProjectId: 0,
  kanbanPriority: -1, // -1 = all, 0..3 = priority level
  kanbanTag: '',
  kanbanDue: 'all' as KanbanDueFilter,
  kanbanDoneWindow: 'all' as KanbanDoneWindow,
  kanbanCol: 0, // 0 = todo, 1 = in_progress, 2 = done
  // detailTaskId opens the full two-column task details screen for that task.
  detailTaskId: 0,
  detailTask: null as Task | null,
  // chatFocus counts requests (c) to open the task details screen's
  // conversation and focus its message box.
  chatFocus: 0,
  // The assistant: a chat widget with an AI agent outside of any task, open
  // from anywhere (ctrl+g). assistantFocus counts requests to focus its box;
  // assistantAnimate is set when it was opened with the mouse.
  assistantOpen: false,
  assistantFocus: 0,
  assistantAnimate: false,
  assistantPending: false,
  selectedId: 0,
  modal: null as Modal | null,
  toast: null as Toast | null,
  canUndo: false,
  now: Date.now(),
  loadError: '',
  // A newer release, found by checkForUpdate; updateShown opens its dialog.
  update: null as UpdateInfo | null,
  updateShown: false,
})

let toastTimer: ReturnType<typeof setTimeout> | undefined
let toastSeq = 0

export function toast(text: string, opts: { undo?: boolean; error?: boolean } = {}) {
  if (!text) return
  clearTimeout(toastTimer)
  app.toast = { id: ++toastSeq, text, undo: !!opts.undo, error: !!opts.error }
  toastTimer = setTimeout(() => (app.toast = null), opts.error ? 7000 : opts.undo ? 6000 : 3500)
}

export function errorText(err: unknown): string {
  if (err instanceof Error) return err.message
  if (typeof err === 'object' && err && 'message' in err) return String((err as { message: unknown }).message)
  return String(err)
}

export function showError(err: unknown) {
  toast(errorText(err), { error: true })
}

let loading: Promise<void> | null = null
let again = false

/** Reloads everything the window shows, keeping the selected task. */
export async function reload(): Promise<void> {
  if (loading) {
    again = true
    return loading
  }
  loading = (async () => {
    do {
      again = false
      try {
        const q = app.kanbanOpen
          ? new Query({
              allProjects: true,
              projectId: app.kanbanProjectId,
              tag: app.kanbanTag,
              view: 'all',
              search: app.query.search,
              hideDone: false,
              sort: app.query.sort,
            })
          : new Query(app.query)
        const snap = await api.Snapshot(q)
        app.snap = snap
        app.loadError = ''
        if (app.kanbanOpen) {
          if (app.kanbanProjectId && !snap.projects.some((p) => p.id === app.kanbanProjectId)) {
            app.kanbanProjectId = 0
          }
          if (app.kanbanTag && !snap.tags.some((t) => t.name === app.kanbanTag)) {
            app.kanbanTag = ''
          }
        } else if (!app.query.tag) {
          app.query.projectId = snap.projectId
        }
        if (!snap.tasks.some((t) => t.id === app.selectedId)) {
          app.selectedId = snap.tasks[0]?.id ?? 0
        }
        if (app.detailTaskId) {
          try {
            app.detailTask = await api.Task(app.detailTaskId)
          } catch {
            // Task was deleted; return to the underlying screen.
            app.detailTaskId = 0
            app.detailTask = null
          }
        }
        app.canUndo = await api.CanUndo()
      } catch (err) {
        app.loadError = errorText(err)
      }
    } while (again)
  })()
  try {
    await loading
  } finally {
    loading = null
  }
}

/** Runs a service call, shows its message, and reloads. */
export async function act(call: () => Promise<string | void>, opts: { undo?: boolean } = {}) {
  try {
    const message: unknown = await call()
    // Methods without a message come back from Wails as {}, not undefined.
    if (typeof message === 'string' && message) toast(message, { undo: opts.undo })
  } catch (err) {
    showError(err)
  }
  await reload()
}

export function startWatching() {
  syncNotifications()
  // Another process (an agent, the terminal app) changed the database.
  Events.On('tickbox:changed', () => {
    if (!app.modal || app.modal.kind === 'log' || app.modal.kind === 'report' || app.modal.kind === 'help') reload()
  })
  // A task was done or an agent finished, here or in another process.
  Events.On('tickbox:done', () => playChime())
  setInterval(() => (app.now = Date.now()), 1000)
}

export function selectedTask(): Task | null {
  if (app.detailTaskId) {
    return (
      app.detailTask ??
      app.snap?.active.find((t) => t.id === app.detailTaskId) ??
      app.snap?.tasks.find((t) => t.id === app.detailTaskId) ??
      null
    )
  }
  if (app.kanbanOpen) {
    const cols = kanbanColumns()
    for (const col of cols) {
      const found = col.find((t) => t.id === app.selectedId)
      if (found) return found
    }
    return cols[app.kanbanCol]?.[0] ?? cols.find((c) => c.length > 0)?.[0] ?? null
  }
  return app.snap?.tasks.find((t) => t.id === app.selectedId) ?? null
}

export function currentProject(): Project | null {
  if (!app.snap) return null
  if (app.kanbanOpen) {
    return app.kanbanProjectId ? app.snap.projects.find((p) => p.id === app.kanbanProjectId) ?? null : null
  }
  if (app.query.tag) return null
  return app.snap.projects.find((p) => p.id === app.snap!.projectId) ?? null
}

/** Task details screen shows one task in two columns (details + live agent stream). */
export function isTaskDetail(): boolean {
  return app.detailTaskId > 0
}

/** Kanban board shows all tasks organized into To do, In progress and Done columns. */
export function isKanban(): boolean {
  return !app.detailTaskId && app.kanbanOpen
}

/** Agents lists all supported AI coding agents and their install status. */
export function isAgents(): boolean {
  return !app.detailTaskId && !app.kanbanOpen && app.agentsOpen
}

/** Home shows the stats cards and the running tasks instead of a project. */
export function isHome(): boolean {
  // Searching from Home lists the matches from every project.
  return !app.detailTaskId && !app.agentsOpen && !app.kanbanOpen && !app.query.tag && !app.query.projectId && !app.query.search
}

export function openTaskDetail(task: Task) {
  app.selectedId = task.id
  app.detailTaskId = task.id
  app.detailTask = task
  reload()
}

export function openTaskDetailById(id: number) {
  if (!id) return
  const existing = app.snap?.active.find((t) => t.id === id) ?? app.snap?.tasks.find((t) => t.id === id) ?? null
  app.selectedId = id
  app.detailTaskId = id
  app.detailTask = existing
  reload()
}

// toggleAssistant opens the assistant chat widget and focuses its message
// box, or closes it. From the keyboard it appears at once; with the mouse it
// grows from its button.
export function toggleAssistant(fromMouse = false) {
  if (app.assistantOpen) {
    app.assistantOpen = false
    return
  }
  app.assistantAnimate = fromMouse
  app.assistantOpen = true
  app.assistantFocus++
}

// focusConversation opens the conversation with an agent about a task in
// the task details screen.
export function focusConversation(task: Task | null = selectedTask()) {
  if (!task) return
  if (isTaskDetail()) {
    app.chatFocus++
    return
  }
  openTaskDetail(task)
  // After the screen mounts, so it sees the request.
  setTimeout(() => app.chatFocus++, 0)
}

export function closeTaskDetail() {
  if (!app.detailTaskId) return
  app.detailTaskId = 0
  app.detailTask = null
  reload()
}

export function goHome() {
  app.detailTaskId = 0
  app.detailTask = null
  app.agentsOpen = false
  app.kanbanOpen = false
  app.query.projectId = 0
  app.query.tag = ''
  app.query.search = ''
  reload()
}

export function openKanban(projectId?: number) {
  app.detailTaskId = 0
  app.detailTask = null
  app.agentsOpen = false
  app.kanbanOpen = true
  if (projectId !== undefined) app.kanbanProjectId = projectId
  reload()
}

/** Opens the board on every project with only this due date or done window, as Home's numbers do. */
export function openKanbanFiltered(filter: { due?: KanbanDueFilter; done?: KanbanDoneWindow; col?: number }) {
  app.kanbanPriority = -1
  app.kanbanTag = ''
  app.kanbanDue = filter.due ?? 'all'
  app.kanbanDoneWindow = filter.done ?? 'all'
  app.kanbanCol = filter.col ?? 0
  openKanban(0)
}

export function closeKanban() {
  if (!app.kanbanOpen) return
  app.kanbanOpen = false
  reload()
}

export function openAgents() {
  app.detailTaskId = 0
  app.detailTask = null
  app.kanbanOpen = false
  app.agentsOpen = true
  reload()
}

export function setView(view: string) {
  app.detailTaskId = 0
  app.detailTask = null
  app.kanbanOpen = false
  app.agentsOpen = false
  app.query.view = view
  reload()
}

export function selectProject(id: number) {
  app.detailTaskId = 0
  app.detailTask = null
  app.kanbanOpen = false
  app.agentsOpen = false
  app.query.projectId = id
  app.query.tag = ''
  reload()
}

export function filterTag(tag: Tag | null) {
  app.detailTaskId = 0
  app.detailTask = null
  if (app.kanbanOpen) {
    app.kanbanTag = tag && app.kanbanTag !== tag.name ? tag.name : ''
    reload()
    return
  }
  app.agentsOpen = false
  app.query.tag = tag && app.query.tag !== tag.name ? tag.name : ''
  reload()
}

export function clearKanbanFilters() {
  app.kanbanProjectId = 0
  app.kanbanPriority = -1
  app.kanbanTag = ''
  app.kanbanDue = 'all'
  app.kanbanDoneWindow = 'all'
  app.query.search = ''
  reload()
}

/** Returns the three Kanban columns [todo, in_progress, done] with active board filters applied. */
export function kanbanColumns(): [Task[], Task[], Task[]] {
  const all = app.snap?.tasks ?? []
  const now = new Date(app.now)
  const todayStart = startOfDay(now).getTime()
  const weekAgo = todayStart - 6 * 86_400_000

  const todo: Task[] = []
  const inProgress: Task[] = []
  const done: Task[] = []

  for (const t of all) {
    if (app.kanbanPriority >= 0 && t.priority !== app.kanbanPriority) continue
    if (app.kanbanDue !== 'all') {
      if (app.kanbanDue === 'overdue' && !isOverdue(t, now)) continue
      if (app.kanbanDue === 'today' && !isDueToday(t, now)) continue
      if (app.kanbanDue === 'upcoming') {
        if (!t.due_at || t.status === 'done' || isOverdue(t, now) || isDueToday(t, now)) continue
      }
    }
    if (t.status === 'in_progress') {
      inProgress.push(t)
    } else if (t.status === 'done') {
      if (app.kanbanDoneWindow !== 'all') {
        const ts = new Date(t.completed_at ?? t.updated_at).getTime()
        if (app.kanbanDoneWindow === 'today' && ts < todayStart) continue
        if (app.kanbanDoneWindow === '7d' && ts < weekAgo) continue
      }
      done.push(t)
    } else {
      todo.push(t)
    }
  }

  // When using the default sort, show most recently completed tasks at the top of Done.
  if (app.query.sort === 'due' || !app.query.sort) {
    done.sort((a, b) => {
      const ta = new Date(a.completed_at ?? a.updated_at).getTime()
      const tb = new Date(b.completed_at ?? b.updated_at).getTime()
      return tb - ta || b.id - a.id
    })
  }

  return [todo, inProgress, done]
}

export function kanbanMoveSelection(dx: number, dy: number) {
  const cols = kanbanColumns()
  // Locate current task to keep column in sync.
  let col = app.kanbanCol
  let row = cols[col]?.findIndex((t) => t.id === app.selectedId) ?? -1
  if (row < 0) {
    for (let c = 0; c < cols.length; c++) {
      const idx = cols[c].findIndex((t) => t.id === app.selectedId)
      if (idx >= 0) {
        col = c
        row = idx
        break
      }
    }
  }
  if (dx !== 0) {
    const nextCol = Math.max(0, Math.min(2, col + dx))
    app.kanbanCol = nextCol
    const list = cols[nextCol]
    if (list.length > 0) {
      app.selectedId = list[Math.min(Math.max(row, 0), list.length - 1)].id
    } else {
      app.selectedId = 0
    }
    return
  }
  if (dy !== 0) {
    const list = cols[col]
    if (!list.length) return
    const nextRow = Math.max(0, Math.min(list.length - 1, (row < 0 ? 0 : row) + dy))
    app.kanbanCol = col
    app.selectedId = list[nextRow].id
  }
}

export async function kanbanMoveCard(task: Task | null, delta: number) {
  if (!task) return
  const cur = task.status === 'in_progress' ? 1 : task.status === 'done' ? 2 : 0
  const next = Math.max(0, Math.min(2, cur + delta))
  if (next === cur) return
  app.kanbanCol = next
  app.selectedId = task.id
  await setStatus(task, KANBAN_STATUSES[next])
}

export async function installAgent(agent: AgentKind) {
  try {
    toast(await api.OpenAgentInstall(agent.id))
  } catch (err) {
    showError(err)
  }
}

export async function refreshAgents() {
  await reload()
  const list = app.snap?.agents ?? []
  const count = list.filter((a) => a.installed).length
  toast(`✓ ${count} of ${list.length} ${list.length === 1 ? 'agent' : 'agents'} installed`)
}

export function moveSelection(delta: number) {
  const tasks = app.snap?.tasks ?? []
  if (!tasks.length) return
  const i = tasks.findIndex((t) => t.id === app.selectedId)
  const next = Math.max(0, Math.min(tasks.length - 1, (i < 0 ? 0 : i) + delta))
  app.selectedId = tasks[next].id
}

export function selectEdge(last: boolean) {
  const tasks = app.snap?.tasks ?? []
  if (tasks.length) app.selectedId = tasks[last ? tasks.length - 1 : 0].id
}

// ---- tasks ---------------------------------------------------------------

export function newTask() {
  const snap = app.snap
  if (!snap) return
  if (app.kanbanOpen) {
    newTaskInColumn(KANBAN_STATUSES[app.kanbanCol] ?? 'todo')
    return
  }
  // From Home or a tag filter, a new task goes to the first project; with
  // no projects at all, the service makes one.
  const projectId = currentProject()?.id ?? snap.projects[0]?.id ?? 0
  app.modal = {
    kind: 'form',
    agentLocked: '',
    input: new TaskInput({ projectId, priority: 0, title: '', due: '', tags: app.query.tag ? '#' + app.query.tag : '', notes: '', agent: '', status: 'todo' }),
  }
}

export function newTaskInColumn(status: KanbanStatus, title = '') {
  const snap = app.snap
  if (!snap) return
  const projectId = app.kanbanProjectId || snap.projects[0]?.id || 0
  const tag = app.kanbanTag ? '#' + app.kanbanTag : ''
  const priority = app.kanbanPriority > 0 ? app.kanbanPriority : 0
  app.modal = {
    kind: 'form',
    agentLocked: status === 'done' ? 'done' : '',
    input: new TaskInput({ projectId, priority, title, due: '', tags: tag, notes: '', agent: '', status }),
  }
}

export async function quickCreateTask(status: KanbanStatus, title: string): Promise<boolean> {
  const trimmed = title.trim()
  if (!trimmed) return false
  const snap = app.snap
  const projectId = app.kanbanProjectId || snap?.projects[0]?.id || 0
  const tags = app.kanbanTag ? '#' + app.kanbanTag : ''
  const priority = app.kanbanPriority > 0 ? app.kanbanPriority : 0
  try {
    const res = await api.SaveTask(
      new TaskInput({ projectId, priority, title: trimmed, due: '', tags, notes: '', agent: '', status }),
    )
    if (res.message) toast(res.message)
    app.kanbanCol = KANBAN_STATUSES.indexOf(status)
    app.selectedId = res.taskId
    await reload()
    return true
  } catch (err) {
    showError(err)
    return false
  }
}

export async function setStatus(task: Task, status: KanbanStatus) {
  if (task.status === status) return
  app.kanbanCol = KANBAN_STATUSES.indexOf(status)
  app.selectedId = task.id
  await act(() => api.SetStatus(task.id, status), { undo: true })
}

export async function editTask(task: Task | null = selectedTask()) {
  if (!task) return
  try {
    const input = await api.EditInput(task.id)
    let agentLocked = ''
    if (task.agent_run && (task.agent_run.status === 'starting' || task.agent_run.status === 'running')) {
      agentLocked = 'working'
    } else if (task.status === 'done') {
      agentLocked = 'done'
    }
    app.modal = { kind: 'form', input, agentLocked }
  } catch (err) {
    showError(err)
  }
}

export async function toggleDone(task: Task | null = selectedTask()) {
  if (task) await act(() => api.ToggleDone(task.id), { undo: true })
}

export function confirmDelete(task: Task | null = selectedTask()) {
  if (!task) return
  app.modal = {
    kind: 'confirm',
    title: 'Delete task?',
    text: `“${task.title}” will be deleted. You can undo this.`,
    confirm: 'Delete',
    run: () => act(() => api.DeleteTask(task.id), { undo: true }),
  }
}

export async function cyclePriority(task: Task | null = selectedTask()) {
  if (task) await act(() => api.SetPriority(task.id, (task.priority + 1) % 4), { undo: true })
}

export async function setPriority(task: Task, priority: number) {
  if (task.priority !== priority) await act(() => api.SetPriority(task.id, priority), { undo: true })
}

export function moveTask(task: Task | null = selectedTask()) {
  if (task) app.modal = { kind: 'move', task }
}

export async function undo() {
  await act(() => api.Undo())
}

export async function toggleTimer(task: Task | null = selectedTask()) {
  if (task) await act(() => api.ToggleTimer(task.id))
}

export async function toggleSubtask(task: Task, subtaskId: number, done: boolean) {
  await act(() => api.SetSubtaskDone(task.id, subtaskId, done), { undo: true })
}

// ---- agents --------------------------------------------------------------

export function agentAction(task: Task | null = selectedTask()) {
  if (!task) return
  const run = task.agent_run
  if (run && (run.status === 'starting' || run.status === 'running')) {
    app.modal = {
      kind: 'confirm',
      title: 'Stop the agent?',
      text: `The agent working on “${task.title}” will be stopped.`,
      confirm: 'Stop agent',
      run: () => act(() => api.StopAgent(task.id)),
    }
    return
  }
  if (task.status === 'done') return toast('Task is done; reopen it to assign an agent', { error: true })
  const project = app.snap?.projects.find((p) => p.id === task.project_id)
  if (!project?.source_path) {
    toast(`Set ${project?.name ?? 'the project'}'s source folder first, in its agent settings`, { error: true })
    if (project) app.modal = { kind: 'settings', project }
    return
  }
  app.modal = { kind: 'agent', task }
}

export async function resumeAgent(task: Task | null = selectedTask()) {
  if (task) await act(() => api.ResumeAgent(task.id))
}

/** Sends an answer to the question the task's agent is waiting on. */
export async function answerQuestion(questionId: number, answer: string) {
  if (answer.trim()) await act(() => api.AnswerQuestion(questionId, answer))
}

export async function unassignAgent(task: Task | null = selectedTask()) {
  if (task) await act(() => api.UnassignAgent(task.id))
}

export function showLog(task: Task | null = selectedTask()) {
  if (!task) return
  if (!task.agent_run) return toast('No agent has worked on this task yet')
  app.modal = { kind: 'log', runId: task.agent_run.id, title: task.title }
}

// ---- attachments ---------------------------------------------------------

/** Asks for files with the system picker and attaches them. */
export async function attachFiles(task: Task | null = selectedTask()) {
  if (!task) return
  try {
    const paths = await api.ChooseFiles()
    if (!paths?.length) return
    await act(() => api.AttachFiles(task.id, paths))
  } catch (err) {
    showError(err)
  }
}

function readBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      const url = String(reader.result)
      resolve(url.slice(url.indexOf(',') + 1))
    }
    reader.onerror = () => reject(reader.error ?? new Error(`Couldn't read ${file.name}`))
    reader.readAsDataURL(file)
  })
}

/** Attaches files dropped on the window. */
export async function dropFiles(task: Task, files: FileList | File[]) {
  const list = [...files]
  if (!list.length) return
  let attached = 0
  const errors: string[] = []
  for (const file of list) {
    try {
      if (file.size > 100 * 1024 * 1024) throw new Error(`${file.name} is larger than 100 MB`)
      await api.AttachData(task.id, file.name, await readBase64(file))
      attached++
    } catch (err) {
      errors.push(errorText(err))
    }
  }
  if (errors.length) showError(errors.join('; '))
  else toast(attached === 1 ? `✓ Attached ${list[0].name}` : `✓ Attached ${attached} files`)
  await reload()
}

export function previewAttachment(task: Task, att: Attachment) {
  app.modal = { kind: 'preview', taskId: task.id, attachmentId: att.id }
}

export async function openAttachment(att: Attachment) {
  try {
    toast(await api.OpenAttachment(att.id))
  } catch (err) {
    showError(err)
  }
}

export function confirmRemoveAttachment(att: Attachment) {
  app.modal = {
    kind: 'confirm',
    title: 'Remove attachment?',
    text: `“${att.name}” will be removed from the task and its copy deleted.`,
    confirm: 'Remove',
    run: () => act(() => api.RemoveAttachment(att.id)),
  }
}

// ---- projects and tags ---------------------------------------------------

export function newProject() {
  app.modal = { kind: 'settings', project: null }
}

export function openProjectSettings(project: Project) {
  app.modal = { kind: 'settings', project }
}

export function openAgentSettings(agent: AgentKind) {
  app.modal = { kind: 'agent-settings', agent }
}

export function renameProject(project: Project) {
  app.modal = { kind: 'name', target: 'project', id: project.id, value: project.name }
}

export function confirmDeleteProject(project: Project) {
  app.modal = {
    kind: 'confirm',
    title: `Delete ${project.name}?`,
    text: project.task_count
      ? `Its ${project.task_count === 1 ? 'task is' : `${project.task_count} tasks are`} deleted with it. This can't be undone.`
      : `This can't be undone.`,
    confirm: 'Delete project',
    run: () => act(() => api.DeleteProject(project.id)),
  }
}

export function renameTag(tag: Tag) {
  app.modal = { kind: 'name', target: 'tag', id: tag.id, value: tag.name }
}

export function confirmDeleteTag(tag: Tag) {
  app.modal = {
    kind: 'confirm',
    title: `Delete #${tag.name}?`,
    text: 'The tag is removed from its tasks; the tasks are kept.',
    confirm: 'Delete tag',
    run: async () => {
      if (app.query.tag === tag.name) app.query.tag = ''
      await act(() => api.DeleteTag(tag.id))
    },
  }
}

// ---- updates ---------------------------------------------------------------

// checkForUpdate asks GitHub for a newer release and, the first time one
// is found, offers it. Failures (offline, rate limits) stay quiet.
export async function checkForUpdate() {
  try {
    const info = await api.CheckForUpdate()
    if (!info) return
    const isNew = info.version !== app.update?.version
    app.update = info
    if (isNew) app.updateShown = true
  } catch {
    // Try again at the next check.
  }
}
