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
    if (!app.query.tag && t.project_id === app.snap?.projectId) return ''
    return t.project_name || (app.snap?.projects.find((p) => p.id === t.project_id)?.name ?? '')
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
      {@const showProject = tasks.some((t) => projectName(t))}
      <div class="table" class:with-project={showProject}>
        <div class="row header" aria-hidden="true">
          <span></span>
          <span>Task</span>
          <span class="c-agent">Agent</span>
          <span class="c-subs">Subtasks</span>
          {#if showProject}<span class="c-project">Project</span>{/if}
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
              <span class="desc" class:none={!desc}>{desc || 'No description'}</span>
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
            {#if showProject}
              <span class="c-project">
                {#if project}<Icon name="folder" size={12} /><span class="ellipsis">{project}</span>{:else}<span class="faint">—</span>{/if}
              </span>
            {/if}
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
    {/if}
  </section>
{/if}

<style>
  .running {
    flex: none;
    container-type: inline-size;
    padding: 12px 20px 4px;
    border-bottom: 1px solid var(--border);
  }
  .bar {
    display: inline-flex;
    align-items: center;
    gap: 7px;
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
    --cols: 20px minmax(0, 1fr) minmax(0, 150px) 74px 76px;
    max-height: 240px;
    overflow-y: auto;
    margin: 6px 0 8px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--surface);
  }
  .table.with-project {
    --cols: 20px minmax(0, 1fr) minmax(0, 150px) 74px minmax(0, 120px) 76px;
  }
  .row {
    display: grid;
    grid-template-columns: var(--cols);
    align-items: center;
    column-gap: 10px;
    width: 100%;
    padding: 0 11px;
  }
  .header {
    position: sticky;
    top: 0;
    z-index: 1;
    height: 26px;
    background: var(--surface);
    border-bottom: 1px solid var(--border);
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--faint);
  }
  .header > span {
    font-size: 11px;
    color: var(--faint);
  }
  .task {
    min-height: 42px;
    padding-top: 5px;
    padding-bottom: 5px;
    border: 0;
    border-bottom: 1px solid var(--border);
    background: transparent;
    color: var(--text);
    text-align: left;
    font: inherit;
    cursor: pointer;
  }
  .task:last-child {
    border-bottom: 0;
  }
  .task:hover {
    background: var(--hover);
  }
  .task.selected {
    background: var(--selected);
    box-shadow: inset 2px 0 0 var(--accent);
  }
  .state {
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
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
    flex-direction: column;
    gap: 1px;
    min-width: 0;
  }
  .title,
  .desc,
  .ellipsis {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .title {
    font-weight: 600;
    color: var(--bright);
  }
  .desc {
    font-size: 12px;
    color: var(--muted);
  }
  .desc.none {
    opacity: 0.6;
    font-style: italic;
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
    gap: 5px;
    max-width: 100%;
    height: 20px;
    padding: 0 7px;
    border-radius: 999px;
    font-size: 12px;
    color: var(--muted);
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
  /* Narrow columns drop the project, then the subtasks. */
  @container (max-width: 620px) {
    .table.with-project {
      --cols: 20px minmax(0, 1fr) minmax(0, 140px) 74px 76px;
    }
    .c-project {
      display: none;
    }
  }
  @container (max-width: 460px) {
    .table,
    .table.with-project {
      --cols: 20px minmax(0, 1fr) minmax(0, 120px) 76px;
    }
    .c-subs {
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
