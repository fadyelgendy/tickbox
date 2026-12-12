<script lang="ts">
  // The tasks being worked on in any project: started, timed, or with an
  // agent at work, so it's clear at a glance what is running.
  import { app, selectProject } from '../lib/state.svelte'
  import { agentActive, duration, runningEntry, stopwatch, trackedSeconds } from '../lib/format'
  import type { Task } from '../lib/api'
  import Icon from './Icon.svelte'

  // It is Home's list: a click selects a task for the shortcuts (enter
  // edits it); a double click opens it in its project.
  const tasks = $derived(app.snap?.active ?? [])
  let tableEl: HTMLDivElement | undefined = $state()

  // Keep the selected row in view when it moves by keyboard.
  $effect(() => {
    const id = app.selectedId
    tableEl?.querySelector(`[data-id="${id}"]`)?.scrollIntoView({ block: 'nearest' })
  })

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

  // Opening a running task shows it in its project's list.
  function show(t: Task) {
    app.selectedId = t.id
    app.query.view = 'all'
    app.query.search = ''
    selectProject(t.project_id)
  }
</script>

<section class="running" aria-label="Running tasks">
  <div class="bar">
    {#if tasks.length}<span class="pulse"></span>{/if}
    <span class="label">Running</span>
    <span class="count">{tasks.length}</span>
  </div>
  {#if tasks.length}
    <div class="table" bind:this={tableEl} role="listbox" aria-label="Running tasks">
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
        <button
          class="row task"
          class:selected={t.id === app.selectedId}
          data-id={t.id}
          role="option"
          aria-selected={t.id === app.selectedId}
          onclick={() => (app.selectedId = t.id)}
          ondblclick={() => show(t)}
          title="{t.title} · double-click to open it in {project || 'its project'}"
        >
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
  {:else}
    <div class="empty">
      <div class="empty-icon"><Icon name="play" size={20} /></div>
      <p>Nothing is running.</p>
      <p class="muted">Start a task's timer (<kbd>s</kbd>) or hand it to an agent (<kbd>A</kbd>) and it shows up here.</p>
    </div>
  {/if}
</section>

<style>
  /* Laid out like the task list: same header, rows and spacing. It fills
     what Home's stats cards leave and scrolls. */
  .running {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    container-type: inline-size;
    padding: 4px 10px 0;
  }
  .bar {
    display: flex;
    align-items: center;
    gap: 7px;
    margin: 0 0 0 10px;
    color: var(--muted);
    font-size: 11.5px;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
  }
  .empty {
    display: grid;
    place-items: center;
    gap: 6px;
    margin: 48px auto;
    max-width: 360px;
    text-align: center;
  }
  .empty p {
    margin: 0;
  }
  .empty .muted {
    font-size: 12.5px;
  }
  .empty-icon {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    color: var(--accent);
    background: var(--accent-soft);
    margin-bottom: 6px;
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
  .table {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    margin-top: 6px;
    padding-bottom: 16px;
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
    background: transparent;
    color: var(--text);
    text-align: left;
    font: inherit;
    cursor: pointer;
  }
  .task + .task {
    margin-top: 4px;
  }
  .task:hover {
    background: var(--hover);
    border-color: var(--border);
  }
  .task.selected {
    background: var(--selected);
    border-color: color-mix(in srgb, var(--accent) 45%, transparent);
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
  }
</style>
