<script lang="ts">
  // The tasks being worked on in any project: started, timed, or with an
  // agent at work, so it's clear at a glance what is running.
  import { app, openTaskDetail } from '../lib/state.svelte'
  import { agentActive, duration, runningEntry, stopwatch, trackedSeconds } from '../lib/format'
  import type { Task } from '../lib/api'
  import Icon from './Icon.svelte'

  // It is Home's list: a single click opens the task details screen;
  // arrow keys move selection and enter opens it too.
  const tasks = $derived(app.snap?.active ?? [])
  let tableEl: HTMLDivElement | undefined = $state()

  // Keep the selected row in view when it moves by keyboard. The row selected
  // when Home opens is left alone, so Home starts at the top.
  let shownId = 0
  $effect(() => {
    const id = app.selectedId
    if (shownId && id !== shownId) {
      tableEl?.querySelector(`[data-id="${id}"]`)?.scrollIntoView({ block: 'nearest' })
    }
    shownId = id
  })

  // shortDescription is the first line of the notes, without markdown
  // heading and list markers.
  function shortDescription(notes: string): string {
    for (const line of (notes ?? '').split('\n')) {
      const text = line.trim().replace(/^([#>]+|[-*+]) +/, '').replace(/\*\*|__|`/g, '').trim()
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
</script>

<section class="running" aria-label="Running tasks">
  <h2>Running</h2>
  {#if tasks.length}
    <div class="table" bind:this={tableEl} role="listbox" aria-label="Running tasks">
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
          onclick={() => openTaskDetail(t)}
          title="{t.title} · click to open task details"
        >
          <span class="state" class:timing={!!entry} class:agent={working && !entry}>
            {#if entry}<Icon name="play" size={11} />{:else if working}<Icon name="bot" size={13} />{:else}<Icon name="clock" size={13} />{/if}
          </span>
          <span class="c-task">
            <span class="title">{t.title}</span>
            {#if t.question}
              <span class="desc needs-you">Needs you: {t.question.question}</span>
            {:else if desc}<span class="desc">{desc}</span>{/if}
          </span>
          <span class="c-agent">
            {#if agent}
              <span class="chip agent" class:working title={working ? `${agent} is working on it` : `${agent} starts when the task starts`}>
                <Icon name="bot" size={12} />{agent}{working ? '' : ' · queued'}
              </span>
            {/if}
          </span>
          <span class="c-subs" title={subs.length ? `${subsDone} of ${subs.length} subtasks done, ${subs.length - subsDone} remaining` : 'No subtasks'}>
            {#if subs.length}
              <span class="meter"><span style="width: {(subsDone / subs.length) * 100}%"></span></span>
              <span class="mono">{subsDone}/{subs.length}</span>
            {/if}
          </span>
          <span class="c-project" title={project}>
            {#if project}<Icon name="folder" size={12} /><span class="ellipsis">{project}</span>{/if}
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
    <p class="empty muted">Nothing is running. Start a task's timer (<kbd>s</kbd>) or hand it to an agent (<kbd>A</kbd>).</p>
  {/if}
</section>

<style>
  .desc.needs-you {
    color: var(--medium);
  }
  .running {
    container-type: inline-size;
  }
  h2 {
    margin: 0 0 8px;
    font-size: 13px;
    font-weight: 600;
    color: var(--text);
  }
  .empty {
    margin: 0;
    padding: 16px 14px;
    border: 1px dashed var(--border-strong);
    border-radius: var(--radius);
    font-size: 12.5px;
  }
  .table {
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--raised);
  }
  /* Every row shares one column template so the cells line up. */
  .row {
    display: grid;
    grid-template-columns: 20px minmax(0, 1fr) minmax(0, 150px) 64px minmax(0, 120px) 80px;
    align-items: center;
    column-gap: 12px;
    width: 100%;
    padding: 0 14px 0 12px;
  }
  .task {
    min-height: 40px;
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
  }
  .task:focus-visible {
    outline-offset: -2px;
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
    border-radius: var(--radius-sm);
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
      grid-template-columns: 20px minmax(0, 1fr) minmax(0, 140px) minmax(0, 120px) 96px;
    }
    .c-subs {
      display: none;
    }
  }
  @container (max-width: 560px) {
    .row {
      grid-template-columns: 20px minmax(0, 1fr) minmax(0, 110px) 84px;
    }
    .c-agent {
      display: none;
    }
  }
  @container (max-width: 400px) {
    .row {
      grid-template-columns: 20px minmax(0, 1fr) 84px;
    }
    .c-project {
      display: none;
    }
  }
</style>
