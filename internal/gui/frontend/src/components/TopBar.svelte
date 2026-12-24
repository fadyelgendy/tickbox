<script lang="ts">
  // The toolstrip: a tab strip with the screens, search and quick access, and
  // under it a ribbon of labelled groups that can be folded away.
  import {
    app,
    act,
    reload,
    setView,
    openTaskDetailById,
    undo,
    toggleAssistant,
    goHome,
    openKanban,
    openAgents,
    selectProject,
    selectedTask,
    isHome,
    isAgents,
    isTaskDetail,
    newTask,
    newProject,
    editTask,
    attachFiles,
    toggleTimer,
    toggleDone,
    agentAction,
    showLog,
    focusConversation,
  } from '../lib/state.svelte'
  import { views, stopwatch, runningEntry, agentActive } from '../lib/format'
  import { theme, cycleTheme } from '../lib/theme.svelte'
  import { sound, toggleSound } from '../lib/sound.svelte'
  import { notifications, toggleNotifications } from '../lib/notify.svelte'
  import { api } from '../lib/api'
  import Icon from './Icon.svelte'

  // Starts folded in a short window, where the content needs the room.
  let folded = $state((localStorage.getItem('tickbox-ribbon') ?? (window.innerHeight < 620 ? 'folded' : 'open')) === 'folded')
  function toggleRibbon() {
    folded = !folded
    localStorage.setItem('tickbox-ribbon', folded ? 'folded' : 'open')
  }

  // The task details screen belongs to the screen it was opened from.
  const tab = $derived(
    app.kanbanOpen ? 'kanban' : app.agentsOpen ? 'agents' : app.query.tag || app.query.projectId ? 'tasks' : 'home',
  )

  // The Tasks tab returns to the project that was open last.
  let lastProject = $state(0)
  $effect(() => {
    if (app.query.projectId) lastProject = app.query.projectId
  })
  function openTasks() {
    const projects = app.snap?.projects ?? []
    const id = projects.find((p) => p.id === lastProject)?.id ?? projects[0]?.id
    if (id) selectProject(id)
    else newProject()
  }

  const tabs = [
    { id: 'home', label: 'Home', title: 'Home', open: goHome },
    { id: 'tasks', label: 'Tasks', title: 'Tasks by project', open: openTasks },
    { id: 'kanban', label: 'Kanban', title: 'Kanban board (K)', open: () => openKanban() },
    { id: 'agents', label: 'Agents', title: 'AI agents', open: openAgents },
  ]

  // The ribbon only acts on a task the user can see is selected.
  const task = $derived.by(() => {
    if (isAgents()) return null
    const t = selectedTask()
    if (!t || isTaskDetail()) return t
    if (t.id !== app.selectedId) return null
    if (isHome() && !app.snap?.active.some((a) => a.id === t.id)) return null
    return t
  })
  const timing = $derived(!!task && !!runningEntry(task))
  const working = $derived(!!task && agentActive(task))
  const on = $derived(task ? ` “${task.title}”` : '')

  let searchTimer: ReturnType<typeof setTimeout> | undefined

  function onSearch(e: Event) {
    app.query.search = (e.target as HTMLInputElement).value
    if (app.agentsOpen && app.query.search) app.agentsOpen = false
    if (app.detailTaskId && app.query.search) {
      app.detailTaskId = 0
      app.detailTask = null
    }
    clearTimeout(searchTimer)
    searchTimer = setTimeout(reload, 120)
  }

  function count(view: string): number {
    const s = app.snap?.stats
    if (!s) return 0
    return { all: s.total, today: s.dueToday + s.overdue, upcoming: s.upcoming, done: s.done }[view] ?? 0
  }

  // Several tasks can be timed at once; the most recently started leads.
  const timers = $derived(app.snap?.running ?? [])
  const running = $derived(timers.length ? timers[timers.length - 1] : null)
  const others = $derived(timers.length - 1)
  const elapsed = $derived(running ? (app.now - new Date(running.startedAt).getTime()) / 1000 : 0)
  const timerTitle = $derived(
    timers.length > 1
      ? 'Timers running on ' + timers.map((t) => '“' + t.title + '”').join(', ')
      : running
        ? 'Timer running on “' + running.title + '”'
        : '',
  )
</script>

{#snippet tool(icon: string, label: string, title: string, run: () => void, tone = '', disabled = false)}
  <button class="tool {tone}" {title} {disabled} onclick={run}>
    <Icon name={icon} size={24} />
    <span>{label}</span>
  </button>
{/snippet}

{#snippet mini(icon: string, label: string, title: string, run: () => void, disabled = false, pressed: boolean | undefined = undefined)}
  <button class="mini" {title} {disabled} aria-label={label} aria-pressed={pressed} onclick={run}>
    <Icon name={icon} size={14} />
    <span>{label}</span>
  </button>
{/snippet}

<header class="topbar">
  <div class="strip">
    <div class="brand">
      <span class="logo"><Icon name="check" size={12} /></span>
      <span class="brand-name">TickBox</span>
    </div>

    <nav class="tabs" aria-label="Screens">
      {#each tabs as t (t.id)}
        <button
          class:on={tab === t.id}
          aria-current={tab === t.id ? 'page' : undefined}
          title={t.title}
          onclick={t.open}
        >
          {t.label}
        </button>
      {/each}
    </nav>

    <div class="spacer"></div>

    {#if running}
      <div class="timer" title={timerTitle}>
        <button class="timer-open" onclick={() => openTaskDetailById(running.taskId)} title="{timerTitle} · click to open task details">
          <span class="pulse"></span>
          <span class="timer-title">{running.title}</span>
          <span class="mono">{stopwatch(elapsed)}</span>
          {#if others > 0}<span class="more">+{others}</span>{/if}
        </button>
        <button
          class="quick"
          title={others > 0 ? 'Stop all ' + timers.length + ' timers' : 'Stop the timer'}
          onclick={() => act(() => api.StopTimer())}
        >
          <Icon name="stop" size={12} />
        </button>
      </div>
    {/if}

    {#if app.update}
      <button class="quick wide" title="TickBox v{app.update.version} is available" onclick={() => (app.updateShown = true)}>
        <Icon name="download" size={14} /> Update
      </button>
    {/if}

    <div class="search">
      <Icon name="search" size={13} />
      <input
        id="search"
        type="search"
        placeholder="Filter tasks…"
        value={app.query.search}
        oninput={onSearch}
        autocomplete="off"
        spellcheck="false"
      />
      {#if !app.query.search}<kbd>/</kbd>{/if}
    </div>

    <button
      class="quick wide assistant-btn"
      class:on={app.assistantOpen}
      title={app.assistantPending && !app.assistantOpen ? 'The assistant is replying (Ctrl+G)' : 'Ask the assistant (Ctrl+G)'}
      aria-label="Ask AI"
      aria-pressed={app.assistantOpen}
      onclick={() => toggleAssistant(true)}
    >
      <Icon name="sparkles" size={14} /> <span class="ask">Ask AI</span>
      {#if app.assistantPending && !app.assistantOpen}<span class="replying"></span>{/if}
    </button>
    <button class="quick" title="Undo (u)" disabled={!app.canUndo} onclick={undo}><Icon name="undo" size={15} /></button>
    <button class="quick" title="Keyboard shortcuts (?)" onclick={() => (app.modal = { kind: 'help' })}><Icon name="help" size={15} /></button>
    <button class="quick" title={folded ? 'Show the toolstrip' : 'Hide the toolstrip'} aria-expanded={!folded} onclick={toggleRibbon}>
      <Icon name={folded ? 'chevron-down' : 'chevron-up'} size={15} />
    </button>
  </div>

  {#if !folded}
    <div class="ribbon">
      <section class="group" aria-label="Task">
        <div class="group-body">
          {@render tool('plus', 'New task', 'Add task (a)', newTask, 'blue')}
          <div class="stack">
            {@render mini('folder', 'New project', 'New project (n)', newProject)}
            {@render mini('edit', 'Edit', task ? `Edit${on} (e)` : 'Select a task to edit it', () => editTask(task!), !task)}
            {@render mini('paperclip', 'Attach', task ? `Attach files to${on} (f)` : 'Select a task to attach files', () => attachFiles(task), !task)}
          </div>
        </div>
        <div class="group-name">Task</div>
      </section>

      <section class="group" aria-label="View">
        <div class="group-body">
          <nav class="views" aria-label="Views">
            {#each views as v}
              <button class="mini" class:on={app.query.view === v.id} aria-pressed={app.query.view === v.id} onclick={() => setView(v.id)} title="{v.label} ({v.key})">
                {v.label}
                <span class="count">{count(v.id)}</span>
              </button>
            {/each}
          </nav>
        </div>
        <div class="group-name">View</div>
      </section>

      <section class="group" aria-label="Run">
        <div class="group-body">
          {@render tool(
            timing ? 'stop' : 'play',
            timing ? 'Stop' : 'Run',
            task ? `${timing ? 'Stop' : 'Start'} the timer on${on} (s)` : 'Select a task to start its timer',
            () => toggleTimer(task!),
            timing ? 'red solid' : 'green solid',
            !task,
          )}
          {@render tool(
            task?.status === 'done' ? 'rotate-ccw' : 'check',
            task?.status === 'done' ? 'Reopen' : 'Done',
            task ? `Mark${on} as ${task.status === 'done' ? 'todo' : 'done'} (x)` : 'Select a task to mark it done',
            () => toggleDone(task!),
            'green',
            !task,
          )}
        </div>
        <div class="group-name">Run</div>
      </section>

      <section class="group" aria-label="Agent">
        <div class="group-body">
          {@render tool(
            'bot',
            working ? 'Stop agent' : 'Assign',
            task ? (working ? `Stop the agent working on${on} (A)` : `Assign an agent to${on} (A)`) : 'Select a task to assign an agent',
            () => agentAction(task),
            working ? 'red' : 'teal',
            !task,
          )}
          <div class="stack">
            {@render mini('message', 'Discuss', task ? `Talk${on} through with an agent (c)` : 'Select a task to discuss it', () => focusConversation(task), !task)}
            {@render mini('log', 'Log', task?.agent_run ? `Agent log of${on} (L)` : 'No agent log', () => showLog(task), !task?.agent_run)}
          </div>
        </div>
        <div class="group-name">Agent</div>
      </section>

      <section class="group" aria-label="Review">
        <div class="group-body">
          {@render tool('chart', 'Time report', 'Time report (t)', () => (app.modal = { kind: 'report' }), 'amber')}
        </div>
        <div class="group-name">Review</div>
      </section>

      <section class="group prefs" aria-label="Preferences">
        <div class="group-body">
          <div class="stack">
            {@render mini(
              sound.on ? 'bell' : 'bell-off',
              sound.on ? 'Sound on' : 'Sound off',
              sound.on ? 'Sound on when a task is done or an agent finishes' : 'Sound off',
              toggleSound,
              false,
              sound.on,
            )}
            {@render mini(
              notifications.on ? 'message' : 'message-off',
              notifications.on ? 'Notifications on' : 'Notifications off',
              notifications.on ? 'Notifications on when a task is done or an agent finishes' : 'Notifications off',
              toggleNotifications,
              false,
              notifications.on,
            )}
            {@render mini(
              theme.mode === 'light' ? 'sun' : theme.mode === 'dark' ? 'moon' : 'settings',
              `Theme: ${theme.mode}`,
              `Theme: ${theme.mode}`,
              cycleTheme,
            )}
          </div>
        </div>
        <div class="group-name">Preferences</div>
      </section>
    </div>
  {/if}
</header>

<style>
  .topbar {
    min-width: 0;
    --wails-draggable: drag;
  }
  .topbar button,
  .topbar input {
    --wails-draggable: no-drag;
  }

  /* ---- tab strip ---- */
  .strip {
    display: flex;
    align-items: center;
    gap: 4px;
    height: 32px;
    padding: 0 6px 0 10px;
    background: var(--strip);
    color: var(--strip-text);
  }
  .strip :focus-visible {
    outline-color: var(--strip-text);
    outline-offset: -2px;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 7px;
    flex: none;
    margin-right: 12px;
    font-weight: 700;
  }
  .logo {
    display: grid;
    place-items: center;
    width: 17px;
    height: 17px;
    border: 1.5px solid currentColor;
    border-radius: var(--radius-sm);
  }
  .tabs {
    display: flex;
    align-self: flex-end;
    flex: none;
  }
  .tabs button {
    height: 28px;
    padding: 0 14px;
    border: 0;
    background: transparent;
    color: var(--strip-text);
    font-size: 12px;
    text-transform: uppercase;
    cursor: pointer;
  }
  .tabs button:hover {
    background: var(--strip-hover);
  }
  .tabs button.on {
    background: var(--surface);
    color: var(--bright);
  }
  .tabs button.on:focus-visible {
    outline-color: var(--accent);
  }
  .spacer {
    flex: 1;
  }
  .quick {
    position: relative;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    flex: none;
    width: 26px;
    height: 24px;
    padding: 0;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: inherit;
    font-size: 12px;
    cursor: pointer;
  }
  .quick.wide {
    width: auto;
    padding: 0 8px;
  }
  .quick:hover,
  .quick.on {
    background: var(--strip-hover);
  }
  .quick:disabled {
    opacity: 0.4;
    pointer-events: none;
  }
  .replying {
    position: absolute;
    top: 1px;
    right: 1px;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: #ffd34d;
  }
  .search {
    display: flex;
    align-items: center;
    gap: 6px;
    flex: 0 1 220px;
    min-width: 100px;
    height: 22px;
    padding: 0 6px;
    border-radius: var(--radius-sm);
    background: var(--bg);
    color: var(--muted);
  }
  .search:focus-within {
    box-shadow: 0 0 0 2px var(--accent);
  }
  .search input {
    flex: 1;
    min-width: 0;
    padding: 0;
    border: 0;
    outline: 0;
    background: transparent;
    color: var(--text);
    font-size: 12px;
  }
  .search input::-webkit-search-cancel-button {
    filter: grayscale(1);
  }
  .timer {
    display: flex;
    align-items: center;
    flex: 0 1 auto;
    min-width: 0;
    max-width: 260px;
    height: 24px;
    padding-left: 8px;
    border-radius: var(--radius-sm);
    background: var(--strip-hover);
    font-size: 12px;
  }
  .timer-open {
    display: flex;
    align-items: center;
    gap: 7px;
    min-width: 0;
    padding: 0;
    border: 0;
    background: transparent;
    color: inherit;
    cursor: pointer;
  }
  .timer-title {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .more {
    flex: none;
    padding: 0 5px;
    border-radius: var(--radius-sm);
    background: var(--strip-text);
    color: var(--strip);
    font-size: 11px;
  }
  .timer .mono {
    flex: none;
  }
  .pulse {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: #8fe05a;
    animation: pulse 1.6s ease-in-out infinite;
  }
  @keyframes pulse {
    50% {
      opacity: 0.3;
    }
  }

  /* ---- ribbon ---- */
  .ribbon {
    display: flex;
    height: 88px;
    overflow-x: auto;
    overflow-y: hidden;
    scrollbar-width: none;
    border-bottom: 1px solid var(--border-strong);
    background: var(--surface);
  }
  .ribbon::-webkit-scrollbar {
    display: none;
  }
  .group {
    display: flex;
    flex-direction: column;
    flex: none;
    padding: 4px 8px 0;
    border-right: 1px solid var(--border);
  }
  .group-body {
    flex: 1;
    min-height: 0;
    display: flex;
    align-items: stretch;
    justify-content: center;
    gap: 2px;
  }
  .group-name {
    height: 17px;
    font-size: 10px;
    line-height: 17px;
    text-align: center;
    text-transform: uppercase;
    color: var(--muted);
  }
  .tool,
  .mini {
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text);
    font-size: 12px;
    white-space: nowrap;
    cursor: pointer;
  }
  .tool:hover,
  .mini:hover {
    background: var(--hover);
    border-color: color-mix(in srgb, var(--accent) 45%, transparent);
  }
  .tool:disabled,
  .mini:disabled {
    opacity: 0.4;
    background: transparent;
    border-color: transparent;
    cursor: default;
  }
  .tool {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 5px;
    min-width: 60px;
    padding: 0 6px;
  }
  .tool :global(svg) {
    color: var(--tone);
  }
  .tool.solid :global(svg) {
    fill: currentColor;
  }
  .tool.blue {
    --tone: var(--accent);
  }
  .tool.green {
    --tone: var(--low);
  }
  .tool.red {
    --tone: var(--danger);
  }
  .tool.teal {
    --tone: var(--info);
  }
  .tool.amber {
    --tone: var(--medium);
  }
  .stack {
    display: flex;
    flex-direction: column;
    justify-content: center;
  }
  .mini {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 21px;
    padding: 0 6px;
  }
  .mini :global(svg) {
    flex: none;
    color: var(--muted);
  }
  .views {
    display: grid;
    grid-template-columns: auto auto;
    align-content: center;
    gap: 3px;
  }
  .views .mini {
    justify-content: space-between;
    gap: 10px;
    height: 26px;
    padding: 0 8px;
  }
  .views .mini.on {
    background: var(--selected);
    border-color: var(--accent);
    color: var(--bright);
  }
  .count {
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .views .on .count {
    color: inherit;
  }
  .prefs {
    margin-left: auto;
    border-left: 1px solid var(--border);
    border-right: 0;
  }

  @media (max-width: 1080px) {
    .timer-title {
      display: none;
    }
  }
  @media (max-width: 900px) {
    .brand-name,
    .ask,
    .prefs .mini span {
      display: none;
    }
    /* Only its icons are left, too narrow for a name. */
    .prefs .group-name {
      font-size: 0;
    }
    .tabs button {
      padding: 0 10px;
    }
    .group {
      padding: 4px 4px 0;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .pulse {
      animation: none;
    }
  }
</style>
