<script lang="ts">
  import {
    app,
    currentProject,
    openTaskDetail,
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

  let menu = $state<{ x: number; y: number; items: MenuItem[] } | null>(null)
  let listEl: HTMLDivElement | undefined = $state()

  const tasks = $derived(app.snap?.tasks ?? [])
  // Tasks in the running table get a tinted row here too.
  const runningIds = $derived(new Set((app.snap?.active ?? []).map((t) => t.id)))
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
      { label: 'Open details', icon: 'maximize', run: () => openTaskDetail(t) },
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
  {#if tasks.length}
    <div class="row header" aria-hidden="true">
      <span></span>
      <span class="c-prio" title="Priority">Pri</span>
      <span>Task</span>
      <span class="c-tags">Tags</span>
      <span class="c-status">Status</span>
      <span class="c-subs">Subtasks</span>
      <span class="c-due">Due</span>
    </div>
  {/if}
  {#each tasks as t (t.id)}
    {@const overdue = isOverdue(t)}
    {@const done = t.status === 'done'}
    {@const subs = t.subtasks ?? []}
    {@const subsDone = subs.filter((s) => s.done).length}
    {@const timing = !!runningEntry(t)}
    <!-- Rows are driven by the window-wide shortcuts (j/k, x, e…). -->
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div
      class="row task"
      class:selected={t.id === app.selectedId}
      class:done
      class:running={runningIds.has(t.id)}
      data-id={t.id}
      role="option"
      aria-selected={t.id === app.selectedId}
      tabindex="-1"
      title={t.title}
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
      <span class="c-prio prio mono p{t.priority}" title="{priorities[t.priority].label} priority">{priorities[t.priority].marker}</span>
      <span class="c-title">
        <span class="title">{t.title}</span>
        {#if app.query.tag && t.project_name}<span class="project muted">{t.project_name}</span>{/if}
      </span>
      <span class="c-tags">
        {#each t.tags ?? [] as tag}<span class="tag" style:--tag={tag.color}>#{tag.name}</span>{/each}
      </span>
      <span class="c-status">
        {#if t.question}
          <span class="chip agent needs-you" title="An agent is waiting for you: {t.question.question}">
            <Icon name="alert" size={12} />needs you
          </span>
        {:else if t.agent_run && agentActive(t)}
          <span class="chip agent {t.agent_run.status}" title="Agent: {agentStatusText(t.agent_run.status)}{timing ? ', timer running' : ''}">
            <Icon name="bot" size={12} />{agentStatusText(t.agent_run.status)}
          </span>
        {:else if timing}
          <span class="chip timing"><span class="dot"></span>timing</span>
        {:else if agentQueued(t)}
          <span class="chip agent queued" title="Agent starts when you start the task"><Icon name="bot" size={12} />queued</span>
        {:else if t.agent_run}
          <span class="chip agent {t.agent_run.status}" title="Agent: {agentStatusText(t.agent_run.status)}">
            <Icon name="bot" size={12} />{agentStatusText(t.agent_run.status)}
          </span>
        {:else if t.status === 'in_progress'}
          <span class="chip progress">in progress</span>
        {:else if done}
          <span class="faint">done</span>
        {:else}
          <span class="faint">todo</span>
        {/if}
      </span>
      <span class="c-subs" title={subs.length ? `${subsDone} of ${subs.length} subtasks done` : 'No subtasks'}>
        {#if subs.length}
          <span class="meter"><span style="width: {(subsDone / subs.length) * 100}%"></span></span>
          <span class="mono">{subsDone}/{subs.length}</span>
        {:else}
          <span class="faint">—</span>
        {/if}
      </span>
      <span class="c-due due" class:overdue={overdue && !done} class:today={isDueToday(t)}>
        {#if t.due_at}{dueLabel(t.due_at, new Date(app.now))}{:else}<span class="faint">—</span>{/if}
      </span>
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
  .chip.needs-you {
    color: var(--medium);
    background: color-mix(in srgb, var(--medium) 14%, transparent);
  }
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
    container-type: inline-size;
  }
  /* Every row shares one column template so the cells line up. */
  .row {
    display: grid;
    grid-template-columns: 18px 24px minmax(0, 1fr) minmax(0, 150px) 132px 74px 96px;
    align-items: center;
    column-gap: 10px;
    padding: 0 12px 0 10px;
  }
  .header {
    position: sticky;
    top: 0;
    z-index: 1;
    height: 30px;
    background: var(--bg);
    border-bottom: 1px solid var(--border);
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--faint);
    margin-bottom: 6px;
  }
  .header > span {
    font-size: 11px;
    color: var(--faint);
  }
  .task {
    min-height: 38px;
    scroll-margin-top: 36px;
    padding-top: 4px;
    padding-bottom: 4px;
    border-radius: 8px;
    border: 1px solid color-mix(in srgb, var(--border) 65%, transparent);
    cursor: pointer;
    outline: none;
  }
  .task + .task {
    margin-top: 4px;
  }
  .task:hover {
    background: var(--hover);
    border-color: var(--border);
  }
  .task.running {
    background: color-mix(in srgb, var(--accent) 9%, transparent);
    border-color: color-mix(in srgb, var(--accent) 22%, transparent);
  }
  .task.running:hover {
    background: color-mix(in srgb, var(--accent) 14%, transparent);
    border-color: color-mix(in srgb, var(--accent) 32%, transparent);
  }
  .task.selected,
  .task.running.selected {
    background: var(--selected);
    border-color: color-mix(in srgb, var(--accent) 45%, transparent);
  }
  .check {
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
  .c-prio {
    text-align: center;
  }
  .prio {
    font-size: 12px;
    font-weight: 700;
  }
  .c-title {
    display: flex;
    align-items: baseline;
    gap: 8px;
    min-width: 0;
  }
  .title {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text);
  }
  .project {
    flex: none;
    font-size: 12px;
  }
  .selected .title {
    color: var(--bright);
  }
  .done .title {
    color: var(--faint);
    text-decoration: line-through;
  }
  .c-tags {
    display: flex;
    gap: 4px;
    min-width: 0;
    overflow: hidden;
    mask-image: linear-gradient(to right, #000 85%, transparent);
  }
  .header .c-tags {
    mask-image: none;
  }
  .done .c-tags {
    opacity: 0.55;
  }
  .c-status {
    display: flex;
    min-width: 0;
    font-size: 12px;
  }
  .c-subs {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 12px;
    color: var(--muted);
  }
  .c-due {
    text-align: right;
  }
  .faint {
    color: var(--faint);
  }
  .meter {
    flex: none;
    width: 24px;
    height: 4px;
    border-radius: 2px;
    background: var(--border);
    overflow: hidden;
  }
  .meter span {
    display: block;
    height: 100%;
    background: var(--low);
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
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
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
  @media (prefers-reduced-motion: reduce) {
    .chip .dot {
      animation: none;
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
    font-size: 12.5px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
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
  /* Narrow columns drop the least important cells first. */
  @container (max-width: 780px) {
    .row {
      grid-template-columns: 18px 24px minmax(0, 1fr) 132px 74px 96px;
    }
    .c-tags {
      display: none;
    }
  }
  @container (max-width: 540px) {
    .row {
      grid-template-columns: 18px 24px minmax(0, 1fr) 128px 84px;
    }
    .c-subs {
      display: none;
    }
  }
  @container (max-width: 400px) {
    .row {
      grid-template-columns: 18px 24px minmax(0, 1fr) 84px;
    }
    .c-status {
      display: none;
    }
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
