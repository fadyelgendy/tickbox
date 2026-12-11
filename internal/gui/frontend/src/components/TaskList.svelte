<script lang="ts">
  import {
    app,
    currentProject,
    newTask,
    editTask,
    toggleDone,
    confirmDelete,
    moveTask,
    toggleTimer,
    agentAction,
    showLog,
    setPriority,
    reload,
  } from '../lib/state.svelte'
  import { dueLabel, isOverdue, isDueToday, priorities, agentStatusText, agentActive, agentQueued, runningEntry, views, sorts } from '../lib/format'
  import type { Task } from '../lib/api'
  import Icon from './Icon.svelte'
  import Menu, { type MenuItem } from './Menu.svelte'
  import RunningTasks from './RunningTasks.svelte'

  let menu = $state<{ x: number; y: number; items: MenuItem[] } | null>(null)
  let listEl: HTMLDivElement | undefined = $state()

  const tasks = $derived(app.snap?.tasks ?? [])
  const project = $derived(currentProject())
  const heading = $derived(app.query.tag ? '#' + app.query.tag : (project?.name ?? ''))
  const viewLabel = $derived(views.find((v) => v.id === app.query.view)?.label ?? 'All')

  // Keep the selected row in view when it moves by keyboard.
  $effect(() => {
    const id = app.selectedId
    listEl?.querySelector(`[data-id="${id}"]`)?.scrollIntoView({ block: 'nearest' })
  })

  function taskMenu(t: Task): MenuItem[] {
    const active = agentActive(t)
    return [
      { label: 'Edit…', icon: 'edit', run: () => editTask(t) },
      { label: t.status === 'done' ? 'Mark as todo' : 'Mark as done', icon: 'check', run: () => toggleDone(t) },
      { label: runningEntry(t) ? 'Stop timer' : 'Start timer', icon: runningEntry(t) ? 'stop' : 'play', run: () => toggleTimer(t) },
      ...priorities
        .filter((p) => p.value !== t.priority)
        .map((p) => ({ label: `Priority: ${p.label}`, icon: 'flag', run: () => setPriority(t, p.value) })),
      { label: 'Move to project…', icon: 'move', run: () => moveTask(t) },
      { label: active ? 'Stop agent' : 'Assign agent…', icon: 'bot', run: () => agentAction(t) },
      { label: 'Agent log', icon: 'log', disabled: !t.agent_run, run: () => showLog(t) },
      { label: 'Delete', icon: 'trash', danger: true, run: () => confirmDelete(t) },
    ]
  }

  function emptyText(): string {
    if (app.query.search) return `No tasks match “${app.query.search}”.`
    if (app.query.view === 'today') return 'Nothing due today.'
    if (app.query.view === 'upcoming') return 'Nothing coming up.'
    if (app.query.view === 'done') return 'No finished tasks yet.'
    return 'No tasks here yet.'
  }
</script>

<RunningTasks />

<div class="head">
  <div>
    <h1>{heading}</h1>
    <div class="sub muted">
      {viewLabel} · {tasks.length} {tasks.length === 1 ? 'task' : 'tasks'}
      {#if app.query.search}· matching “{app.query.search}”{/if}
      {#if app.query.hideDone}· completed hidden{/if}
    </div>
  </div>
  <div class="tools">
    <label class="sort" title="Sort (o)">
      <Icon name="sort" size={15} />
      <select
        value={app.query.sort}
        onchange={(e) => {
          app.query.sort = (e.target as HTMLSelectElement).value
          reload()
        }}
      >
        {#each sorts as s}<option value={s.id}>{s.label}</option>{/each}
      </select>
    </label>
    <button
      class="icon-btn"
      class:active={app.query.hideDone}
      title={app.query.hideDone ? 'Show completed tasks (h)' : 'Hide completed tasks (h)'}
      onclick={() => {
        app.query.hideDone = !app.query.hideDone
        reload()
      }}
    >
      <Icon name={app.query.hideDone ? 'eye-off' : 'eye'} />
    </button>
    <button class="btn primary" onclick={newTask} title="Add task (a)"><Icon name="plus" size={15} /> Add task</button>
  </div>
</div>

<div class="list" bind:this={listEl} role="listbox" aria-label="Tasks">
  {#each tasks as t (t.id)}
    {@const overdue = isOverdue(t)}
    {@const done = t.status === 'done'}
    {@const subsDone = (t.subtasks ?? []).filter((s) => s.done).length}
    <!-- Rows are driven by the window-wide shortcuts (j/k, x, e…). -->
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div
      class="task"
      class:selected={t.id === app.selectedId}
      class:done
      data-id={t.id}
      role="option"
      aria-selected={t.id === app.selectedId}
      tabindex="-1"
      onclick={() => (app.selectedId = t.id)}
      ondblclick={() => editTask(t)}
      oncontextmenu={(e) => {
        e.preventDefault()
        app.selectedId = t.id
        menu = { x: e.clientX, y: e.clientY, items: taskMenu(t) }
      }}
    >
      <button
        class="check"
        class:on={done}
        title={done ? 'Mark as todo (x)' : 'Mark as done (x)'}
        onclick={(e) => {
          e.stopPropagation()
          toggleDone(t)
        }}
      >
        {#if done}<Icon name="check" size={12} />{/if}
      </button>
      <span class="prio mono p{t.priority}" title="{priorities[t.priority].label} priority">{priorities[t.priority].marker}</span>
      <div class="main">
        <div class="title">{t.title}</div>
        {#if t.tags?.length || t.subtasks?.length || t.agent_run || agentQueued(t) || runningEntry(t) || t.status === 'in_progress' || app.query.tag}
          <div class="meta">
            {#if runningEntry(t)}<span class="chip timing"><span class="dot"></span>timing</span>{/if}
            {#if t.status === 'in_progress' && !runningEntry(t)}<span class="chip progress">in progress</span>{/if}
            {#if agentQueued(t)}
              <span class="chip agent queued" title="Agent starts when you start the task">
                <Icon name="bot" size={12} />
                queued
              </span>
            {:else if t.agent_run}
              <span class="chip agent {t.agent_run.status}" title="Agent: {agentStatusText(t.agent_run.status)}">
                <Icon name="bot" size={12} />
                {agentStatusText(t.agent_run.status)}
              </span>
            {/if}
            {#if t.subtasks?.length}<span class="chip">☑ {subsDone}/{t.subtasks.length}</span>{/if}
            {#if app.query.tag}<span class="chip project">{t.project_name}</span>{/if}
            {#each t.tags ?? [] as tag}<span class="tag" style:--tag={tag.color}>#{tag.name}</span>{/each}
          </div>
        {/if}
      </div>
      {#if t.due_at}
        <span class="due" class:overdue class:today={isDueToday(t)}>
          <Icon name="calendar" size={12} />
          {dueLabel(t.due_at, new Date(app.now))}
        </span>
      {/if}
    </div>
  {:else}
    {#if app.snap}
      <div class="empty">
        <div class="empty-icon"><Icon name="check" size={22} /></div>
        <p>{emptyText()}</p>
        <button class="btn" onclick={newTask}><Icon name="plus" size={14} /> Add a task <kbd>a</kbd></button>
      </div>
    {/if}
  {/each}
</div>

{#if menu}
  <Menu {...menu} close={() => (menu = null)} />
{/if}

<style>
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 18px 20px 12px;
  }
  .tools {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .sort {
    display: flex;
    align-items: center;
    gap: 2px;
    color: var(--muted);
  }
  .sort select {
    appearance: none;
    height: 30px;
    padding: 0 6px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text);
    cursor: pointer;
  }
  .sort select:hover {
    background: var(--hover);
  }
  .sort option {
    background: var(--raised);
  }
  .icon-btn.active {
    color: var(--accent);
    background: var(--accent-soft);
  }
  h1 {
    margin: 0;
    font-size: 21px;
    font-weight: 700;
    color: var(--bright);
    letter-spacing: -0.01em;
  }
  .sub {
    margin-top: 2px;
    font-size: 12.5px;
  }
  .list {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 0 10px 16px;
    outline: none;
  }
  .task {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 46px;
    padding: 7px 12px 7px 10px;
    border-radius: 8px;
    border: 1px solid transparent;
    cursor: pointer;
    outline: none;
  }
  .task:hover {
    background: var(--hover);
  }
  .task.selected {
    background: var(--selected);
    border-color: color-mix(in srgb, var(--accent) 35%, transparent);
  }
  .check {
    flex: none;
    display: grid;
    place-items: center;
    width: 18px;
    height: 18px;
    padding: 0;
    border-radius: 5px;
    border: 1.5px solid var(--border-strong);
    background: transparent;
    color: var(--on-accent);
    cursor: pointer;
    transition: background 0.12s, border-color 0.12s;
  }
  .check:hover {
    border-color: var(--accent);
  }
  .check.on {
    background: var(--accent);
    border-color: var(--accent);
  }
  .prio {
    flex: none;
    width: 22px;
    font-size: 12px;
    font-weight: 700;
    text-align: center;
  }
  .main {
    flex: 1;
    min-width: 0;
  }
  .title {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text);
  }
  .selected .title {
    color: var(--bright);
  }
  .done .title {
    color: var(--faint);
    text-decoration: line-through;
  }
  .meta {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
    margin-top: 4px;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 20px;
    padding: 0 7px;
    border-radius: 999px;
    font-size: 12px;
    color: var(--muted);
    background: var(--surface);
    border: 1px solid var(--border);
  }
  .chip.timing,
  .chip.progress {
    color: var(--accent);
    border-color: transparent;
    background: var(--accent-soft);
  }
  .chip .dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: currentColor;
    animation: blink 1.6s ease-in-out infinite;
  }
  @keyframes blink {
    50% {
      opacity: 0.3;
    }
  }
  .chip.agent.queued {
    color: var(--info);
    border-color: color-mix(in srgb, var(--info) 40%, transparent);
  }
  .chip.agent.running,
  .chip.agent.starting {
    color: var(--info);
    background: color-mix(in srgb, var(--info) 14%, transparent);
    border-color: transparent;
  }
  .chip.agent.needs_review {
    color: var(--low);
    background: color-mix(in srgb, var(--low) 14%, transparent);
    border-color: transparent;
  }
  .chip.agent.failed {
    color: var(--danger);
    background: var(--danger-soft);
    border-color: transparent;
  }
  .due {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: 12.5px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .due.today {
    color: var(--medium);
  }
  .due.overdue {
    color: var(--danger);
  }
  .done .due {
    color: var(--faint);
  }
  .empty {
    display: grid;
    justify-items: center;
    gap: 6px;
    margin-top: 12vh;
    color: var(--muted);
  }
  .empty-icon {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    border-radius: 14px;
    background: var(--accent-soft);
    color: var(--accent);
  }
  .empty p {
    margin: 6px 0 10px;
  }
</style>
