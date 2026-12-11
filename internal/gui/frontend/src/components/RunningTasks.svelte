<script lang="ts">
  // The tasks being worked on in any project: started, timed, or with an
  // agent at work, so it's clear at a glance what is running.
  import { app, selectProject } from '../lib/state.svelte'
  import { agentActive, duration, runningEntry, stopwatch, trackedSeconds } from '../lib/format'
  import type { Task } from '../lib/api'
  import Icon from './Icon.svelte'

  let open = $state(localStorage.getItem('tickbox-running') !== 'closed')

  const tasks = $derived(app.snap?.active ?? [])

  function toggle() {
    open = !open
    localStorage.setItem('tickbox-running', open ? 'open' : 'closed')
  }

  // shortDescription is the first line of the notes, without markdown
  // heading and list markers.
  function shortDescription(notes: string): string {
    for (const line of (notes ?? '').split('\n')) {
      const text = line.trim().replace(/^[#\-*> ]+/, '').trim()
      if (text) return text.replace(/\s+/g, ' ')
    }
    return ''
  }

  function agentName(t: Task): string {
    const id = agentActive(t) ? t.agent_run!.agent : t.pending_agent
    if (!id) return ''
    return app.snap?.agents.find((a) => a.id === id)?.name ?? id
  }

  function projectName(t: Task): string {
    return t.project_name || (app.snap?.projects.find((p) => p.id === t.project_id)?.name ?? '')
  }

  // The table's height is picked by dragging the handle under it (or with
  // the arrow keys on it), and kept across restarts; 0 is the default.
  const minHeight = 70
  const defaultHeight = 240
  let height = $state(Number(localStorage.getItem('tickbox-running-height')) || 0)
  let tableEl: HTMLDivElement | undefined = $state()
  let dragging = $state(false)

  function maxHeight(): number {
    const parent = tableEl?.closest('section')?.parentElement
    return Math.max(minHeight, (parent?.clientHeight ?? 600) * 0.7)
  }

  function setHeight(h: number) {
    height = Math.round(Math.min(Math.max(h, minHeight), maxHeight()))
    localStorage.setItem('tickbox-running-height', String(height))
  }

  function startResize(e: PointerEvent) {
    if (!tableEl || e.button !== 0) return
    e.preventDefault()
    const handle = e.currentTarget as HTMLElement
    handle.setPointerCapture(e.pointerId)
    const top = tableEl.getBoundingClientRect().top
    dragging = true
    const move = (ev: PointerEvent) => setHeight(ev.clientY - top)
    const end = () => {
      dragging = false
      handle.removeEventListener('pointermove', move)
      handle.removeEventListener('pointerup', end)
      handle.removeEventListener('pointercancel', end)
    }
    handle.addEventListener('pointermove', move)
    handle.addEventListener('pointerup', end)
    handle.addEventListener('pointercancel', end)
  }

  function resizeKey(e: KeyboardEvent) {
    const step = e.shiftKey ? 80 : 20
    const current = tableEl?.clientHeight ?? defaultHeight
    if (e.key === 'ArrowUp') setHeight(current - step)
    else if (e.key === 'ArrowDown') setHeight(current + step)
    else return
    e.preventDefault()
    e.stopPropagation()
  }

  function resetHeight() {
    height = 0
    localStorage.removeItem('tickbox-running-height')
  }

  // Opening a running task shows it in its project's list.
  function show(t: Task) {
    app.selectedId = t.id
    if (app.snap?.tasks.some((x) => x.id === t.id)) return
    app.query.view = 'all'
    app.query.search = ''
    selectProject(t.project_id)
  }
</script>

{#if tasks.length}
  <section class="running" aria-label="Running tasks">
    <button class="bar" onclick={toggle} aria-expanded={open} title={open ? 'Hide running tasks' : 'Show running tasks'}>
      <span class="pulse"></span>
      <span class="label">Running</span>
      <span class="count">{tasks.length}</span>
      <span class="chev" class:open><Icon name="chevron-down" size={14} /></span>
    </button>
    {#if open}
      <div class="table" bind:this={tableEl} style:max-height="{height || defaultHeight}px">
        <div class="row header" aria-hidden="true">
          <span></span>
          <span>Task</span>
          <span class="c-agent">Agent</span>
          <span class="c-subs">Subtasks</span>
          <span class="c-project">Project</span>
          <span class="c-time">Time</span>
        </div>
        {#each tasks as t (t.id)}
          {@const entry = runningEntry(t)}
          {@const agent = agentName(t)}
          {@const working = agentActive(t)}
          {@const subs = t.subtasks ?? []}
          {@const subsDone = subs.filter((s) => s.done).length}
          {@const desc = shortDescription(t.notes)}
          {@const project = projectName(t)}
          <button class="row task" class:selected={t.id === app.selectedId} onclick={() => show(t)} title={t.title}>
            <span class="state" class:timing={!!entry} class:agent={working && !entry}>
              {#if entry}<Icon name="play" size={11} />{:else if working}<Icon name="bot" size={13} />{:else}<Icon name="clock" size={13} />{/if}
            </span>
            <span class="c-task">
              <span class="title">{t.title}</span>
              {#if desc}<span class="desc">{desc}</span>{/if}
            </span>
            <span class="c-agent">
              {#if agent}
                <span class="chip agent" class:working title={working ? `${agent} is working on it` : `${agent} starts when the task starts`}>
                  <Icon name="bot" size={12} />{agent}{working ? '' : ' · queued'}
                </span>
              {:else}
                <span class="faint">—</span>
              {/if}
            </span>
            <span class="c-subs" title={subs.length ? `${subsDone} of ${subs.length} subtasks done, ${subs.length - subsDone} remaining` : 'No subtasks'}>
              {#if subs.length}
                <span class="meter"><span style="width: {(subsDone / subs.length) * 100}%"></span></span>
                <span class="mono">{subsDone}/{subs.length}</span>
              {:else}
                <span class="faint">—</span>
              {/if}
            </span>
            <span class="c-project" title={project}>
              {#if project}<Icon name="folder" size={12} /><span class="ellipsis">{project}</span>{:else}<span class="faint">—</span>{/if}
            </span>
            <span class="c-time">
              {#if entry}
                <span class="timer mono live" title="Time tracked, timer running">{stopwatch(trackedSeconds(t, app.now))}</span>
              {:else}
                <span class="timer mono" title="Time tracked">{duration(trackedSeconds(t, app.now))}</span>
              {/if}
            </span>
          </button>
        {/each}
      </div>
      <!-- A focusable separator is a resize handle; arrow keys move it. -->
      <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
      <div
        class="resize"
        class:dragging
        role="separator"
        aria-orientation="horizontal"
        aria-label="Resize running tasks"
        tabindex="0"
        title="Drag to resize, double-click to reset"
        onpointerdown={startResize}
        ondblclick={resetHeight}
        onkeydown={resizeKey}
      ></div>
    {/if}
  </section>
{/if}

<style>
  /* Laid out like the task list below it: same header, rows and spacing. */
  .running {
    flex: none;
    container-type: inline-size;
    padding: 12px 10px 0;
    border-bottom: 1px solid var(--border);
  }
  .bar {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    margin-left: 8px;
    padding: 2px 6px 2px 2px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--muted);
    font-size: 11.5px;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    cursor: pointer;
  }
  .bar:hover {
    color: var(--text);
  }
  .pulse {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--accent);
    animation: blink 1.6s ease-in-out infinite;
  }
  .count {
    padding: 0 6px;
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--accent);
    letter-spacing: 0;
  }
  .chev {
    display: inline-flex;
    transform: rotate(-90deg);
    transition: transform 150ms ease;
  }
  .chev.open {
    transform: none;
  }
  .table {
    overflow-y: auto;
    margin-top: 6px;
    padding-bottom: 4px;
  }
  /* Every row shares one column template so the cells line up. */
  .row {
    display: grid;
    grid-template-columns: 18px minmax(0, 1fr) minmax(0, 150px) 74px minmax(0, 130px) 96px;
    align-items: center;
    column-gap: 10px;
    width: 100%;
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
    margin-bottom: 4px;
  }
  .header > span {
    font-size: 11px;
    color: var(--faint);
  }
  .task {
    min-height: 38px;
    padding-top: 4px;
    padding-bottom: 4px;
    border-radius: 8px;
    border: 1px solid transparent;
    background: transparent;
    color: var(--text);
    text-align: left;
    font: inherit;
    cursor: pointer;
  }
  .task + .task {
    margin-top: 1px;
  }
  .task:hover {
    background: var(--hover);
  }
  .task.selected {
    background: var(--selected);
    border-color: color-mix(in srgb, var(--accent) 35%, transparent);
  }
  .state {
    display: grid;
    place-items: center;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    color: var(--accent);
    background: var(--accent-soft);
  }
  .state.timing {
    color: var(--low);
    background: color-mix(in srgb, var(--low) 16%, transparent);
  }
  .state.agent {
    color: var(--info);
    background: color-mix(in srgb, var(--info) 14%, transparent);
  }
  .c-task {
    display: flex;
    align-items: baseline;
    gap: 8px;
    min-width: 0;
  }
  .title,
  .desc,
  .ellipsis {
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .title {
    flex: none;
    max-width: 100%;
    color: var(--text);
  }
  .selected .title {
    color: var(--bright);
  }
  .desc {
    flex: 1;
    font-size: 12px;
    color: var(--muted);
  }
  .c-agent {
    display: flex;
    min-width: 0;
  }
  .c-subs,
  .c-project {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    font-size: 12px;
    color: var(--muted);
  }
  .c-time {
    text-align: right;
  }
  .faint {
    color: var(--faint);
    font-size: 12px;
  }
  .timer {
    font-size: 12.5px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .timer.live {
    color: var(--low);
    font-weight: 600;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    max-width: 100%;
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
  .chip.agent {
    color: var(--info);
    border-color: color-mix(in srgb, var(--info) 40%, transparent);
  }
  .chip.agent.working {
    background: color-mix(in srgb, var(--info) 14%, transparent);
    border-color: transparent;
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
  /* The drag handle sits on the pane's bottom edge. */
  .resize {
    position: relative;
    height: 8px;
    margin: 0 -10px -1px;
    cursor: row-resize;
    touch-action: none;
    outline: none;
  }
  .resize::after {
    content: '';
    position: absolute;
    left: 50%;
    top: 2px;
    width: 36px;
    height: 3px;
    margin-left: -18px;
    border-radius: 2px;
    background: var(--border);
    transition: background 0.12s;
  }
  .resize:hover::after,
  .resize:focus-visible::after,
  .resize.dragging::after {
    background: var(--accent);
  }
  /* Narrow columns drop the least important cells first. */
  @container (max-width: 760px) {
    .row {
      grid-template-columns: 18px minmax(0, 1fr) minmax(0, 140px) minmax(0, 120px) 96px;
    }
    .c-subs {
      display: none;
    }
  }
  @container (max-width: 560px) {
    .row {
      grid-template-columns: 18px minmax(0, 1fr) minmax(0, 110px) 84px;
    }
    .c-agent {
      display: none;
    }
  }
  @container (max-width: 400px) {
    .row {
      grid-template-columns: 18px minmax(0, 1fr) 84px;
    }
    .c-project {
      display: none;
    }
  }
  @keyframes blink {
    50% {
      opacity: 0.3;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .pulse {
      animation: none;
    }
    .chev {
      transition: none;
    }
  }
</style>
