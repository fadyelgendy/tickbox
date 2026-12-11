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
      <div class="cards">
        {#each tasks as t (t.id)}
          {@const entry = runningEntry(t)}
          {@const agent = agentName(t)}
          {@const working = agentActive(t)}
          {@const subs = t.subtasks ?? []}
          {@const subsDone = subs.filter((s) => s.done).length}
          {@const desc = shortDescription(t.notes)}
          {@const project = projectName(t)}
          <button class="card" class:selected={t.id === app.selectedId} onclick={() => show(t)} title={t.title}>
            <div class="top">
              <span class="state" class:timing={!!entry} class:agent={working && !entry}>
                {#if entry}<Icon name="play" size={11} />{:else if working}<Icon name="bot" size={13} />{:else}<Icon name="clock" size={13} />{/if}
              </span>
              <span class="title">{t.title}</span>
              {#if entry}
                <span class="timer mono live" title="Time tracked, timer running">{stopwatch(trackedSeconds(t, app.now))}</span>
              {:else}
                <span class="timer mono" title="Time tracked">{duration(trackedSeconds(t, app.now))}</span>
              {/if}
            </div>
            <div class="desc" class:none={!desc}>{desc || 'No description'}</div>
            <div class="foot">
              {#if agent}
                <span class="chip agent" class:working title={working ? `${agent} is working on it` : `${agent} starts when the task starts`}>
                  <Icon name="bot" size={12} />{agent}{working ? '' : ' · queued'}
                </span>
              {/if}
              {#if subs.length}
                <span class="chip subs" title="{subsDone} of {subs.length} subtasks done, {subs.length - subsDone} remaining">
                  <span class="meter"><span style="width: {(subsDone / subs.length) * 100}%"></span></span>
                  {subsDone}/{subs.length} done · {subs.length - subsDone} left
                </span>
              {/if}
              {#if project}<span class="chip project"><Icon name="folder" size={12} />{project}</span>{/if}
            </div>
          </button>
        {/each}
      </div>
    {/if}
  </section>
{/if}

<style>
  .running {
    flex: none;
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
  .cards {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(250px, 1fr));
    gap: 8px;
    max-height: 220px;
    overflow-y: auto;
    padding: 8px 0 10px;
  }
  .card {
    display: flex;
    flex-direction: column;
    gap: 5px;
    min-width: 0;
    padding: 9px 11px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--surface);
    color: var(--text);
    text-align: left;
    font: inherit;
    cursor: pointer;
  }
  .card:hover {
    background: var(--hover);
  }
  .card.selected {
    border-color: color-mix(in srgb, var(--accent) 45%, transparent);
  }
  .top {
    display: flex;
    align-items: center;
    gap: 7px;
    min-width: 0;
  }
  .state {
    flex: none;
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
  .title {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    font-weight: 600;
    color: var(--bright);
  }
  .timer {
    flex: none;
    font-size: 12.5px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .timer.live {
    color: var(--low);
    font-weight: 600;
  }
  .desc {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    font-size: 12.5px;
    color: var(--muted);
  }
  .desc.none {
    opacity: 0.6;
    font-style: italic;
  }
  .foot {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }
  .foot:empty {
    display: none;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 20px;
    padding: 0 7px;
    border-radius: 999px;
    font-size: 12px;
    color: var(--muted);
    background: var(--bg, transparent);
    border: 1px solid var(--border);
    white-space: nowrap;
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
    width: 28px;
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
