<script lang="ts">
  // Full-window Kanban board across all projects (or filtered to one),
  // with drag-and-drop between To do, In progress, and Done, rich cards,
  // inline quick-add, filters, sorting, context menus, and keyboard nav.
  import { tick } from 'svelte'
  import {
    app,
    reload,
    clearKanbanFilters,
    kanbanColumns,
    kanbanMoveCard,
    setStatus,
    openTaskDetail,
    editTask,
    confirmDelete,
    cyclePriority,
    moveTask,
    toggleTimer,
    agentAction,
    resumeAgent,
    showLog,
    attachFiles,
    newTaskInColumn,
    quickCreateTask,
    KANBAN_STATUSES,
    type KanbanStatus,
    type KanbanDueFilter,
    type KanbanDoneWindow,
  } from '../lib/state.svelte'
  import type { Task } from '../lib/api'
  import {
    priorities,
    sorts,
    dueLabel,
    isOverdue,
    isDueToday,
    trackedSeconds,
    runningEntry,
    duration,
    stopwatch,
    agentActive,
    agentQueued,
    agentStatusText,
    plural,
  } from '../lib/format'
  import Icon from './Icon.svelte'
  import Menu, { type MenuItem } from './Menu.svelte'

  type ColumnMeta = {
    id: KanbanStatus
    index: number
    title: string
    emptyHint: string
  }

  const colDefs: ColumnMeta[] = [
    { id: 'todo', index: 0, title: 'To do', emptyHint: 'Drag a card here or add a task to plan.' },
    { id: 'in_progress', index: 1, title: 'In progress', emptyHint: 'Drag a task here or start a timer to begin.' },
    { id: 'done', index: 2, title: 'Done', emptyHint: 'Completed tasks appear here.' },
  ]

  const columns = $derived(kanbanColumns())
  const allDoneLoaded = $derived((app.snap?.tasks ?? []).filter((t) => t.status === 'done').length)

  const hasFilters = $derived(
    app.kanbanProjectId !== 0 ||
      app.kanbanPriority >= 0 ||
      app.kanbanTag !== '' ||
      app.kanbanDue !== 'all' ||
      app.kanbanDoneWindow !== 'all' ||
      app.query.search.trim() !== '',
  )

  const projects = $derived(app.snap?.projects ?? [])
  const tags = $derived(app.snap?.tags ?? [])
  const showProjectChip = $derived(app.kanbanProjectId === 0)

  // ---- inline quick-add per column ----------------------------------------

  let addingCol = $state<KanbanStatus | null>(null)
  let draftTitle = $state('')
  let addingBusy = $state(false)
  let addInputEl: HTMLInputElement | undefined = $state()

  async function openQuickAdd(col: KanbanStatus) {
    addingCol = col
    draftTitle = ''
    app.kanbanCol = KANBAN_STATUSES.indexOf(col)
    await tick()
    addInputEl?.focus()
  }

  function cancelQuickAdd() {
    addingCol = null
    draftTitle = ''
  }

  async function submitQuickAdd(col: KanbanStatus) {
    if (addingBusy) return
    const title = draftTitle.trim()
    if (!title) {
      cancelQuickAdd()
      return
    }
    addingBusy = true
    const ok = await quickCreateTask(col, title)
    addingBusy = false
    if (ok) {
      draftTitle = ''
      await tick()
      addInputEl?.focus()
    }
  }

  function openFullFormFromQuickAdd(col: KanbanStatus) {
    const title = draftTitle.trim()
    cancelQuickAdd()
    newTaskInColumn(col, title)
  }

  // ---- context menu -------------------------------------------------------

  let menu = $state<{ x: number; y: number; items: MenuItem[] } | null>(null)

  function taskMenu(task: Task): MenuItem[] {
    const run = runningEntry(task)
    const active = agentActive(task)
    const items: MenuItem[] = [
      { label: 'Open details', icon: 'maximize', run: () => openTaskDetail(task) },
      { label: 'Edit task…', icon: 'edit', run: () => editTask(task) },
    ]
    if (task.status !== 'todo') {
      items.push({ label: 'Move to To do', icon: 'arrow-left', run: () => setStatus(task, 'todo') })
    }
    if (task.status !== 'in_progress') {
      items.push({
        label: 'Move to In progress',
        icon: task.status === 'todo' ? 'arrow-right' : 'arrow-left',
        run: () => setStatus(task, 'in_progress'),
      })
    }
    if (task.status !== 'done') {
      items.push({ label: 'Mark Done', icon: 'check', run: () => setStatus(task, 'done') })
    }
    if (task.status !== 'done') {
      items.push({
        label: run ? 'Stop timer' : 'Start timer',
        icon: run ? 'stop' : 'play',
        run: () => toggleTimer(task),
      })
    }
    if (task.status !== 'done') {
      items.push({
        label: active ? 'Stop agent' : 'Assign agent…',
        icon: 'bot',
        run: () => agentAction(task),
      })
      if (task.agent_run?.resumable && !active) {
        items.push({ label: 'Resume agent', icon: 'play', run: () => resumeAgent(task) })
      }
    }
    if (task.agent_run) {
      items.push({ label: 'View agent log', icon: 'log', run: () => showLog(task) })
    }
    items.push(
      { label: 'Cycle priority', icon: 'flag', run: () => cyclePriority(task) },
      { label: 'Move to project…', icon: 'folder', run: () => moveTask(task) },
      { label: 'Attach files…', icon: 'paperclip', run: () => attachFiles(task) },
      { label: 'Delete task', icon: 'trash', danger: true, run: () => confirmDelete(task) },
    )
    return items
  }

  function openMenu(e: MouseEvent, task: Task) {
    e.preventDefault()
    e.stopPropagation()
    app.selectedId = task.id
    app.kanbanCol = task.status === 'in_progress' ? 1 : task.status === 'done' ? 2 : 0
    if (e.type === 'contextmenu') {
      menu = { x: e.clientX, y: e.clientY, items: taskMenu(task) }
    } else {
      const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
      menu = { x: r.left, y: r.bottom + 4, items: taskMenu(task) }
    }
  }

  // ---- pointer-based drag-and-drop (reliable across WebKitGTK/WKWebView/WebView2) ----

  let colEls: (HTMLElement | undefined)[] = [undefined, undefined, undefined]
  let dragging = $state<{
    task: Task
    fromCol: KanbanStatus
    x: number
    y: number
    offsetX: number
    offsetY: number
    width: number
    overCol: KanbanStatus | null
  } | null>(null)

  let justDragged = false

  function columnAtPoint(x: number, y: number): KanbanStatus | null {
    for (let i = 0; i < colEls.length; i++) {
      const el = colEls[i]
      if (!el) continue
      const r = el.getBoundingClientRect()
      if (x >= r.left && x <= r.right && y >= r.top && y <= r.bottom) {
        return colDefs[i].id
      }
    }
    return null
  }

  function startCardPointerDown(e: PointerEvent, task: Task, colId: KanbanStatus) {
    if (e.button !== 0) return
    const target = e.target as HTMLElement | null
    if (target?.closest('button, a, input, textarea, select')) return

    const cardEl = e.currentTarget as HTMLElement
    const rect = cardEl.getBoundingClientRect()
    const startX = e.clientX
    const startY = e.clientY
    const offsetX = startX - rect.left
    const offsetY = startY - rect.top
    let activeDrag = false

    function cleanup() {
      window.removeEventListener('pointermove', onMove)
      window.removeEventListener('pointerup', onUp)
      window.removeEventListener('pointercancel', onCancel)
      window.removeEventListener('keydown', onDragKey)
    }

    function onMove(ev: PointerEvent) {
      const dx = ev.clientX - startX
      const dy = ev.clientY - startY
      if (!activeDrag) {
        if (Math.hypot(dx, dy) < 6) return
        activeDrag = true
        menu = null
        app.selectedId = task.id
        app.kanbanCol = KANBAN_STATUSES.indexOf(colId)
      }
      const over = columnAtPoint(ev.clientX, ev.clientY)
      dragging = {
        task,
        fromCol: colId,
        x: ev.clientX - offsetX,
        y: ev.clientY - offsetY,
        offsetX,
        offsetY,
        width: rect.width,
        overCol: over,
      }
    }

    function onUp(ev: PointerEvent) {
      cleanup()
      if (!activeDrag) return
      const targetCol = columnAtPoint(ev.clientX, ev.clientY)
      dragging = null
      justDragged = true
      setTimeout(() => (justDragged = false), 80)
      if (targetCol && targetCol !== colId) {
        setStatus(task, targetCol)
      }
    }

    function onCancel() {
      cleanup()
      if (activeDrag) {
        dragging = null
        justDragged = true
        setTimeout(() => (justDragged = false), 80)
      }
    }

    function onDragKey(ev: KeyboardEvent) {
      if (ev.key === 'Escape' && activeDrag) {
        ev.preventDefault()
        ev.stopPropagation()
        onCancel()
      }
    }

    window.addEventListener('pointermove', onMove)
    window.addEventListener('pointerup', onUp)
    window.addEventListener('pointercancel', onCancel)
    window.addEventListener('keydown', onDragKey)
  }

  function onCardClick(task: Task, colIndex: number) {
    if (justDragged) return
    app.kanbanCol = colIndex
    app.selectedId = task.id
    openTaskDetail(task)
  }

  // ---- helpers ------------------------------------------------------------

  function priorityTone(p: number): string {
    return p === 3 ? 'high' : p === 2 ? 'medium' : p === 1 ? 'low' : 'none'
  }

  function agentName(id: string): string {
    return app.snap?.agents.find((a) => a.id === id)?.name ?? id
  }

  function onProjectChange(e: Event) {
    app.kanbanProjectId = Number((e.target as HTMLSelectElement).value) || 0
    reload()
  }

  function onTagChange(e: Event) {
    app.kanbanTag = (e.target as HTMLSelectElement).value
    reload()
  }

  function onDueChange(e: Event) {
    app.kanbanDue = (e.target as HTMLSelectElement).value as KanbanDueFilter
  }

  function onSortChange(e: Event) {
    app.query.sort = (e.target as HTMLSelectElement).value
    reload()
  }

  function setDoneWindow(win: KanbanDoneWindow) {
    app.kanbanDoneWindow = win
  }

  // Keep the keyboard-selected card scrolled into view.
  $effect(() => {
    const id = app.selectedId
    if (!id || dragging) return
    const el = document.querySelector<HTMLElement>(`.kanban-card[data-task-id="${id}"]`)
    el?.scrollIntoView({ block: 'nearest' })
  })
</script>

<section class="kanban" class:is-dragging={!!dragging} aria-label="Kanban board">
  <div class="toolbar" role="region" aria-label="Board filters">
    <div class="filter-group">
      <label class="select-wrap" title="Filter by project">
        <Icon name="folder" size={14} />
        <select aria-label="Project filter" value={String(app.kanbanProjectId)} onchange={onProjectChange}>
          <option value="0">All projects</option>
          {#each projects as p (p.id)}
            <option value={String(p.id)}>{p.name}{p.open_count ? ` (${p.open_count})` : ''}</option>
          {/each}
        </select>
      </label>

      <label class="select-wrap" title="Filter by priority">
        <Icon name="flag" size={14} />
        <select
          aria-label="Priority filter"
          value={String(app.kanbanPriority)}
          onchange={(e) => (app.kanbanPriority = Number((e.target as HTMLSelectElement).value))}
        >
          <option value="-1">Any priority</option>
          <option value="3">High</option>
          <option value="2">Medium</option>
          <option value="1">Low</option>
          <option value="0">None</option>
        </select>
      </label>

      {#if tags.length > 0}
        <label class="select-wrap" title="Filter by tag (#)">
          <Icon name="hash" size={14} />
          <select aria-label="Tag filter" value={app.kanbanTag} onchange={onTagChange}>
            <option value="">All tags</option>
            {#each tags as t (t.id)}
              <option value={t.name}>#{t.name}</option>
            {/each}
          </select>
        </label>
      {/if}

      <label class="select-wrap" title="Filter by due date">
        <Icon name="calendar" size={14} />
        <select aria-label="Due date filter" value={app.kanbanDue} onchange={onDueChange}>
          <option value="all">Any due date</option>
          <option value="overdue">Overdue</option>
          <option value="today">Due today</option>
          <option value="upcoming">Upcoming</option>
        </select>
      </label>
    </div>

    <div class="filter-right">
      {#if hasFilters}
        <button class="btn ghost small clear-btn" onclick={clearKanbanFilters} title="Clear all filters">
          <Icon name="x" size={13} /> Clear filters
        </button>
      {/if}
      <label class="select-wrap" title="Sort cards within columns (o)">
        <Icon name="sort" size={14} />
        <select aria-label="Sort order" value={app.query.sort} onchange={onSortChange}>
          {#each sorts as s (s.id)}
            <option value={s.id}>Sort: {s.label}</option>
          {/each}
        </select>
      </label>
    </div>
  </div>

  <div class="board">
    {#each colDefs as col (col.id)}
      {@const list = columns[col.index]}
      {@const isDropTarget = !!dragging && dragging.overCol === col.id && dragging.fromCol !== col.id}
      {@const colLive = col.id === 'in_progress' ? list.filter((t) => !!runningEntry(t) || agentActive(t)).length : 0}
      <div
        class="column"
        class:drop-target={isDropTarget}
        data-kanban-col={col.id}
        bind:this={colEls[col.index]}
        role="region"
        aria-label="{col.title} column, {list.length} tasks"
      >
        <div class="col-head">
          <div class="col-title">
            <h2>{col.title}</h2>
            <span class="col-count">{list.length}</span>
            {#if colLive > 0}
              <span class="col-live mono" title="{colLive} running timer or agent">
                <span class="pulse"></span>{colLive}
              </span>
            {/if}
          </div>

          <div class="col-tools">
            {#if col.id === 'done' && allDoneLoaded > 0}
              <div class="window-pills" role="group" aria-label="Done time window">
                <button class:on={app.kanbanDoneWindow === 'all'} onclick={() => setDoneWindow('all')} title="Show all done tasks">All</button>
                <button class:on={app.kanbanDoneWindow === '7d'} onclick={() => setDoneWindow('7d')} title="Completed in the last 7 days">7d</button>
                <button class:on={app.kanbanDoneWindow === 'today'} onclick={() => setDoneWindow('today')} title="Completed today">Today</button>
              </div>
            {/if}
          </div>
        </div>

        {#if isDropTarget}
          <div class="drop-banner">
            <Icon name="arrow-down" size={13} />
            Drop to move to <strong>{col.title}</strong>
          </div>
        {/if}

        <div class="cards" role="list">
          {#each list as task (task.id)}
            {@const run = runningEntry(task)}
            {@const active = agentActive(task)}
            {@const queued = agentQueued(task)}
            {@const subs = task.subtasks ?? []}
            {@const subsDone = subs.filter((s) => s.done).length}
            {@const secs = trackedSeconds(task, app.now)}
            {@const overdue = isOverdue(task, new Date(app.now))}
            {@const dueToday = isDueToday(task, new Date(app.now))}
            {@const pri = priorities[task.priority] ?? priorities[0]}
            {@const isSelected = app.selectedId === task.id}
            {@const isGhostSource = dragging?.task.id === task.id}
            <!-- svelte-ignore a11y_no_noninteractive_element_to_interactive_role -->
            <article
              class="kanban-card"
              class:done={task.status === 'done'}
              class:selected={isSelected}
              class:ghost-source={isGhostSource}
              data-task-id={task.id}
              role="button"
              tabindex="0"
              onpointerdown={(e) => startCardPointerDown(e, task, col.id)}
              onclick={() => onCardClick(task, col.index)}
              oncontextmenu={(e) => openMenu(e, task)}
              onkeydown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault()
                  onCardClick(task, col.index)
                }
              }}
            >
              <div class="card-title">{task.title}</div>

              <div class="card-actions">
                {#if col.index > 0}
                  <button
                    class="card-btn"
                    title="Move to {colDefs[col.index - 1].title} ([)"
                    onclick={(e) => {
                      e.stopPropagation()
                      kanbanMoveCard(task, -1)
                    }}
                  >
                    <Icon name="arrow-left" size={13} />
                  </button>
                {/if}
                {#if col.index < 2}
                  <button
                    class="card-btn"
                    title="Move to {colDefs[col.index + 1].title} (])"
                    onclick={(e) => {
                      e.stopPropagation()
                      kanbanMoveCard(task, 1)
                    }}
                  >
                    <Icon name="arrow-right" size={13} />
                  </button>
                {/if}
                {#if task.status !== 'done'}
                  <button
                    class="card-btn"
                    class:timing={!!run}
                    title={run ? 'Stop timer (s)' : 'Start timer (s)'}
                    onclick={(e) => {
                      e.stopPropagation()
                      toggleTimer(task)
                    }}
                  >
                    <Icon name={run ? 'stop' : 'play'} size={12} />
                  </button>
                {/if}
                <button
                  class="card-btn"
                  title="More actions"
                  onclick={(e) => openMenu(e, task)}
                >
                  <Icon name="more" size={13} />
                </button>
              </div>

              {#if subs.length > 0}
                <div class="subtasks-row" title="{subsDone} of {subs.length} subtasks done">
                  <div class="sub-track">
                    <div class="sub-fill" style="width: {Math.round((subsDone / subs.length) * 100)}%"></div>
                  </div>
                  <span class="sub-count mono" class:complete={subsDone === subs.length}>
                    {subsDone}/{subs.length}
                  </span>
                </div>
              {/if}

              {#if task.priority > 0 || showProjectChip || task.due_at || run || secs >= 1 || active || queued || task.agent_run || (task.attachments?.length ?? 0) > 0 || (task.tags?.length ?? 0) > 0}
                <div class="card-meta">
                  {#if task.priority > 0}
                    <span class="meta-chip" title="{pri.label} priority">
                      <span class="p-dot {priorityTone(task.priority)}"></span>{pri.label}
                    </span>
                  {/if}
                  {#if showProjectChip && task.project_name}
                    <span class="meta-chip proj" title="Project: {task.project_name}">{task.project_name}</span>
                  {/if}
                  {#if task.due_at}
                    <span class="meta-chip" class:danger={overdue} class:warn={dueToday}>
                      <Icon name="calendar" size={11} />
                      {dueLabel(task.due_at, new Date(app.now))}
                    </span>
                  {/if}

                  {#if run}
                    <span class="meta-chip live-time mono">
                      <span class="pulse"></span>
                      {stopwatch(secs)}
                    </span>
                  {:else if secs >= 1}
                    <span class="meta-chip mono" title="Time tracked">
                      <Icon name="clock" size={11} />
                      {duration(secs)}
                    </span>
                  {/if}

                  {#if task.question}
                    <span class="meta-chip needs-you" title="An agent is waiting for you: {task.question.question}">
                      <Icon name="alert" size={11} />
                      needs you
                    </span>
                  {:else if active && task.agent_run}
                    <span class="meta-chip agent-active" title="{agentName(task.agent_run.agent)} · {agentStatusText(task.agent_run.status)}">
                      <Icon name="bot" size={11} />
                      {agentName(task.agent_run.agent)}
                    </span>
                  {:else if queued && task.pending_agent}
                    <span class="meta-chip" title="Queued: starts when task moves to In progress">
                      <Icon name="bot" size={11} />
                      {agentName(task.pending_agent)}
                    </span>
                  {:else if task.agent_run}
                    <span
                      class="meta-chip"
                      class:agent-review={task.agent_run.status === 'needs_review'}
                      class:danger={task.agent_run.status === 'failed'}
                      title="{agentName(task.agent_run.agent)} · {agentStatusText(task.agent_run.status)}"
                    >
                      <Icon name="bot" size={11} />
                      {agentStatusText(task.agent_run.status)}
                    </span>
                  {/if}

                  {#if (task.attachments?.length ?? 0) > 0}
                    <span class="meta-chip mono" title="{plural(task.attachments!.length, 'attachment', 'attachments')}">
                      <Icon name="paperclip" size={11} />
                      {task.attachments!.length}
                    </span>
                  {/if}

                  {#each (task.tags ?? []).slice(0, 3) as tg (tg.id)}
                    <span class="tag card-tag" style:--tag={tg.color}>#{tg.name}</span>
                  {/each}
                  {#if (task.tags?.length ?? 0) > 3}
                    <span class="meta-chip mono">+{(task.tags?.length ?? 0) - 3}</span>
                  {/if}
                </div>
              {/if}
            </article>
          {:else}
            <div class="col-empty">
              <p class="empty-title">{hasFilters ? 'No matching tasks' : `No tasks in ${col.title}`}</p>
              <p class="muted">{hasFilters ? 'Try clearing or adjusting your filters.' : col.emptyHint}</p>
            </div>
          {/each}
        </div>

        <div class="col-foot">
          {#if addingCol === col.id}
            <form
              class="quick-add"
              onsubmit={(e) => {
                e.preventDefault()
                submitQuickAdd(col.id)
              }}
            >
              <input
                bind:this={addInputEl}
                class="input"
                type="text"
                placeholder="Task title…"
                bind:value={draftTitle}
                onkeydown={(e) => {
                  if (e.key === 'Escape') {
                    e.preventDefault()
                    e.stopPropagation()
                    cancelQuickAdd()
                  }
                }}
              />
              <div class="quick-actions">
                <button type="submit" class="btn primary small" disabled={addingBusy || !draftTitle.trim()}>
                  {addingBusy ? 'Adding…' : 'Add'}
                </button>
                <button
                  type="button"
                  class="btn ghost small"
                  onclick={() => openFullFormFromQuickAdd(col.id)}
                  title="Open full task form with due date, notes, tags and agent"
                >
                  Full form…
                </button>
                <button type="button" class="icon-btn" title="Cancel (esc)" onclick={cancelQuickAdd}>
                  <Icon name="x" size={14} />
                </button>
              </div>
            </form>
          {:else}
            <button class="add-card-btn" onclick={() => openQuickAdd(col.id)}>
              <Icon name="plus" size={14} />
              <span>Add task</span>
            </button>
          {/if}
        </div>
      </div>
    {/each}
  </div>
</section>

{#if dragging}
  <div
    class="drag-ghost"
    style="left: {dragging.x}px; top: {dragging.y}px; width: {dragging.width}px;"
    aria-hidden="true"
  >
    <div class="ghost-title">{dragging.task.title}</div>
    <div class="ghost-sub">
      {#if dragging.overCol && dragging.overCol !== dragging.fromCol}
        Move to <strong>{colDefs.find((c) => c.id === dragging?.overCol)?.title}</strong>
      {:else}
        Drag onto another column · <kbd>esc</kbd> cancel
      {/if}
    </div>
  </div>
{/if}

{#if menu}
  <Menu x={menu.x} y={menu.y} items={menu.items} close={() => (menu = null)} />
{/if}

<style>
  .meta-chip.needs-you {
    color: var(--medium);
  }
  .kanban {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-height: 0;
    background: var(--bg);
    overflow: hidden;
  }
  .kanban.is-dragging {
    cursor: grabbing;
  }

  /* ---- filter toolbar ---------------------------------------------------- */

  .toolbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    flex-wrap: wrap;
    gap: 8px 12px;
    padding: 12px 20px 0;
    flex: none;
  }
  .filter-group,
  .filter-right {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 8px;
  }
  .select-wrap {
    position: relative;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 30px;
    padding: 0 6px 0 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--raised);
    color: var(--muted);
    font-size: 12.5px;
  }
  .select-wrap:focus-within {
    border-color: var(--accent);
  }
  .select-wrap select {
    border: 0;
    outline: 0;
    background: transparent;
    color: var(--text);
    cursor: pointer;
    padding-right: 4px;
  }
  .select-wrap select option {
    background: var(--raised);
    color: var(--text);
  }
  .p-dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    flex: none;
  }
  .p-dot.high {
    background: var(--danger);
  }
  .p-dot.medium {
    background: var(--medium);
  }
  .p-dot.low {
    background: var(--low);
  }
  .clear-btn {
    color: var(--accent);
  }

  /* ---- columns ----------------------------------------------------------- */

  .board {
    display: grid;
    grid-template-columns: repeat(3, minmax(220px, 1fr));
    gap: 14px;
    flex: 1;
    min-height: 0;
    padding: 12px 20px 18px;
    overflow-x: auto;
    overflow-y: hidden;
  }
  .column {
    display: flex;
    flex-direction: column;
    min-width: 0;
    min-height: 0;
    position: relative;
    border: 1px solid transparent;
    border-radius: 10px;
    background: var(--surface);
    transition: border-color 0.14s, background 0.14s;
  }
  .column.drop-target {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--surface) 88%, var(--accent) 12%);
  }

  .col-head {
    min-height: 42px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 6px 8px 2px 14px;
    flex: none;
  }
  .col-title {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }
  .col-head h2 {
    margin: 0;
    font-size: 13px;
    font-weight: 600;
    color: var(--bright);
    white-space: nowrap;
  }
  .col-count {
    font-size: 12.5px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .col-live {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 20px;
    padding: 0 7px;
    border-radius: var(--radius-sm);
    background: var(--accent-soft);
    color: var(--accent);
    font-size: 11px;
    font-weight: 600;
  }
  .col-tools {
    display: flex;
    align-items: center;
    gap: 4px;
    flex: none;
  }
  .window-pills {
    display: inline-flex;
  }
  .window-pills button {
    border: 0;
    background: transparent;
    color: var(--muted);
    font-size: 11px;
    padding: 2px 6px;
    border-radius: var(--radius-sm);
    cursor: pointer;
  }
  .window-pills button:hover {
    color: var(--text);
  }
  .window-pills button.on {
    background: var(--hover);
    color: var(--bright);
  }
  .drop-banner {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 6px;
    margin: 10px 10px 0;
    padding: 7px 10px;
    border: 1px dashed var(--accent);
    border-radius: var(--radius-sm);
    background: var(--accent-soft);
    color: var(--accent);
    font-size: 12px;
    flex: none;
  }

  /* ---- cards list -------------------------------------------------------- */

  .cards {
    display: flex;
    flex-direction: column;
    gap: 8px;
    flex: 1;
    min-height: 0;
    padding: 8px;
    overflow-y: auto;
  }

  .kanban-card {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 11px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--raised);
    cursor: grab;
    transition: border-color 0.12s, opacity 0.12s;
  }
  .kanban-card:hover {
    border-color: var(--border-strong);
  }
  .kanban-card.selected {
    border-color: var(--accent);
    outline: 1px solid var(--accent);
  }
  .kanban-card.ghost-source {
    opacity: 0.32;
    border-style: dashed;
  }

  .card-actions {
    display: flex;
    position: absolute;
    top: 6px;
    right: 6px;
    align-items: center;
    padding: 2px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--raised);
    opacity: 0;
    pointer-events: none;
    transition: opacity 0.12s;
  }
  .kanban-card:hover .card-actions,
  .kanban-card:focus-within .card-actions {
    opacity: 1;
    pointer-events: auto;
  }
  .card-btn {
    display: inline-grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--muted);
    cursor: pointer;
  }
  .card-btn:hover {
    background: var(--selected);
    color: var(--bright);
  }
  .card-btn.timing {
    color: var(--accent);
  }

  .card-title {
    font-size: 13.5px;
    font-weight: 500;
    line-height: 1.35;
    color: var(--bright);
    display: -webkit-box;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    -webkit-box-orient: vertical;
    overflow: hidden;
    word-break: break-word;
  }
  .kanban-card.done .card-title {
    color: var(--muted);
    text-decoration: line-through;
  }
  .subtasks-row {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .sub-track {
    flex: 1;
    height: 4px;
    border-radius: var(--radius-sm);
    background: var(--border);
    overflow: hidden;
  }
  .sub-fill {
    height: 100%;
    border-radius: var(--radius-sm);
    background: var(--low);
    transition: width 0.2s ease;
  }
  .sub-count {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    font-size: 11px;
    color: var(--muted);
  }
  .sub-count.complete {
    color: var(--low);
  }

  .card-meta {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 4px 10px;
  }
  .meta-chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    color: var(--muted);
    font-size: 12px;
  }
  .meta-chip.proj {
    display: block;
    max-width: 140px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .meta-chip.danger {
    color: var(--danger);
  }
  .meta-chip.warn {
    color: var(--medium);
  }
  .meta-chip.live-time {
    color: var(--accent);
  }
  .meta-chip.agent-active {
    color: var(--info);
  }
  .meta-chip.agent-review {
    color: var(--low);
  }
  .card-tag {
    font-size: 11px;
    padding: 1px 6px;
  }

  .pulse {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: currentColor;
    flex: none;
    animation: kb-pulse 1.5s ease-in-out infinite;
  }
  @keyframes kb-pulse {
    50% {
      opacity: 0.25;
    }
  }

  .col-empty {
    padding: 26px 14px;
    text-align: center;
  }
  .empty-title {
    margin: 0 0 4px;
    font-size: 13px;
    font-weight: 600;
    color: var(--text);
  }
  .col-empty .muted {
    margin: 0;
    font-size: 12px;
  }

  /* ---- column footer / inline add ---------------------------------------- */

  .col-foot {
    padding: 0 8px 8px;
    flex: none;
  }
  .add-card-btn {
    display: flex;
    align-items: center;
    gap: 6px;
    width: 100%;
    height: 32px;
    padding: 0 8px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--muted);
    font-size: 12.5px;
    cursor: pointer;
    transition: background 0.12s, color 0.12s;
  }
  .add-card-btn:hover {
    background: var(--hover);
    color: var(--bright);
  }
  .quick-add {
    display: flex;
    flex-direction: column;
    gap: 7px;
  }
  .quick-add .input {
    height: 32px;
    font-size: 13px;
  }
  .quick-actions {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .quick-actions .icon-btn {
    margin-left: auto;
    width: 26px;
    height: 26px;
  }

  /* ---- floating drag ghost ----------------------------------------------- */

  .drag-ghost {
    position: fixed;
    z-index: 95;
    pointer-events: none;
    padding: 10px 12px;
    border: 1px solid var(--accent);
    border-radius: var(--radius);
    background: var(--raised);
    box-shadow: var(--shadow);
    transform: rotate(1.2deg);
  }
  .ghost-title {
    font-size: 13.5px;
    font-weight: 600;
    color: var(--bright);
    margin-bottom: 4px;
  }
  .ghost-sub {
    font-size: 11.5px;
    color: var(--muted);
  }
  .ghost-sub strong {
    color: var(--accent);
  }
</style>
