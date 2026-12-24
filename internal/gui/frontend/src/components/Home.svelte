<script lang="ts">
  // Home is where the app opens. It takes the whole window (no sidebar or
  // detail pane) and keeps its content centered: today's numbers, the tasks
  // being worked on in any project, and under them the projects and the last
  // two weeks.
  import { app, newProject, selectProject, openKanbanFiltered } from '../lib/state.svelte'
  import { duration } from '../lib/format'
  import Icon from './Icon.svelte'
  import RunningTasks from './RunningTasks.svelte'

  const today = $derived(
    new Date(app.now).toLocaleDateString(undefined, { weekday: 'long', day: 'numeric', month: 'long' }),
  )

  // Each number opens the board on the tasks it counts.
  const stats = $derived.by(() => {
    const st = app.snap?.stats
    return [
      { label: 'Overdue', value: st?.overdue ?? 0, tone: 'danger', open: () => openKanbanFiltered({ due: 'overdue' }) },
      { label: 'Due today', value: st?.dueToday ?? 0, tone: 'medium', open: () => openKanbanFiltered({ due: 'today' }) },
      { label: 'Upcoming', value: st?.upcoming ?? 0, tone: '', open: () => openKanbanFiltered({ due: 'upcoming' }) },
      { label: 'Open', value: st?.open ?? 0, tone: '', open: () => openKanbanFiltered({}) },
      { label: 'Done today', value: st?.doneToday ?? 0, tone: '', open: () => openKanbanFiltered({ done: 'today', col: 2 }) },
    ]
  })

  // ---- charts ----

  const days = $derived(app.snap?.charts?.days ?? [])

  function dayLabel(date: string, long = false): string {
    const [y, m, d] = date.split('-').map(Number)
    const day = new Date(y, m - 1, d)
    return day.toLocaleDateString(undefined, long ? { weekday: 'short', day: 'numeric', month: 'short' } : { day: 'numeric', month: 'short' })
  }

  type Column = { date: string; value: number; label: string }

  const doneCols = $derived<Column[]>(days.map((d) => ({ date: d.date, value: d.done, label: `${d.done} done` })))
  const trackedCols = $derived<Column[]>(days.map((d) => ({ date: d.date, value: d.tracked, label: duration(d.tracked) })))
  const totalDone = $derived(days.reduce((n, d) => n + d.done, 0))
  const totalCreated = $derived(days.reduce((n, d) => n + d.created, 0))
  const totalTracked = $derived(days.reduce((n, d) => n + d.tracked, 0))

  function peak(cols: Column[]): number {
    return Math.max(0, ...cols.map((c) => c.value))
  }

  // Every project, the ones with the most open tasks first; a click opens it.
  const projects = $derived(
    [...(app.snap?.projects ?? [])].sort((a, b) => b.open_count - a.open_count || a.position - b.position),
  )
</script>

{#snippet columns(cols: Column[], tone: string, name: string)}
  {@const top = peak(cols)}
  <div class="columns tone-{tone}" role="list" aria-label={name}>
    {#each cols as col, i (col.date)}
      <div
        class="col"
        role="listitem"
        aria-label="{dayLabel(col.date, true)}: {col.label}"
        title="{dayLabel(col.date, true)}: {col.label}"
      >
        <span class="tip">
          <span class="tip-value">{col.label}</span>
          <span class="tip-date">{i === cols.length - 1 ? 'Today' : dayLabel(col.date, true)}</span>
        </span>
        {#if col.value > 0 && top > 0}
          <span class="bar" style="height: {Math.max((col.value / top) * 100, 4)}%"></span>
        {:else}
          <span class="bar zero"></span>
        {/if}
      </div>
    {/each}
  </div>
  {#if cols.length}
    <div class="axis">
      <span>{dayLabel(cols[0].date)}</span>
      <span>Today</span>
    </div>
  {/if}
{/snippet}

<div class="home">
  <div class="wrap">
    <h1>{today}</h1>

    <div class="stats" aria-label="Stats">
      {#each stats as s (s.label)}
        <button class="stat {s.value ? 'tone-' + s.tone : 'zero'}" onclick={s.open} title="Show on the board">
          <span class="value">{s.value}</span>
          <span class="stat-label">{s.label}</span>
        </button>
      {/each}
    </div>

    <RunningTasks />

    <div class="charts">
      <section class="chart" aria-label="Projects">
        <header>
          <h2>Projects</h2>
          <button class="icon-btn add" onclick={newProject} title="New project (n)"><Icon name="plus" size={14} /></button>
        </header>
        {#if projects.length}
          <div class="projects">
            {#each projects as p (p.id)}
              <button class="project" onclick={() => selectProject(p.id)} title="Open {p.name}: {p.open_count} open, {p.task_count - p.open_count} done">
                <span class="name">{p.name}</span>
                <span class="num">{p.open_count || ''}</span>
              </button>
            {/each}
          </div>
        {:else}
          <p class="none muted">No projects yet. Press <kbd>n</kbd> to add one.</p>
        {/if}
      </section>

      <section class="chart" aria-label="Tasks done in the last {days.length} days">
        <header>
          <h2>Done</h2>
          <span class="total" title="{totalCreated} added in the same days">{totalDone} in {days.length} days</span>
        </header>
        {@render columns(doneCols, 'low', 'Tasks done per day')}
      </section>

      <section class="chart" aria-label="Time tracked in the last {days.length} days">
        <header>
          <h2>Time tracked</h2>
          <span class="total">{duration(totalTracked)} in {days.length} days</span>
        </header>
        {@render columns(trackedCols, 'accent', 'Time tracked per day')}
      </section>
    </div>
  </div>
</div>

<style>
  .home {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }
  /* On large screens the content stays centered instead of stretching. */
  .wrap {
    container-type: inline-size;
    display: flex;
    flex-direction: column;
    gap: 24px;
    max-width: 1040px;
    margin: 0 auto;
    padding: 28px 24px 32px;
  }
  h1 {
    margin: 0;
    font-size: 20px;
    font-weight: 650;
    color: var(--bright);
    letter-spacing: -0.015em;
  }
  h2 {
    margin: 0;
    font-size: 13px;
    font-weight: 600;
    color: var(--text);
  }

  /* ---- numbers ---- */
  .stats {
    display: grid;
    grid-template-columns: repeat(5, minmax(0, 1fr));
    gap: 10px;
  }
  .stat {
    --tone: var(--bright);
    display: grid;
    gap: 4px;
    min-width: 0;
    padding: 12px 14px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--raised);
    text-align: left;
    cursor: pointer;
    transition: border-color 0.12s, transform 0.14s var(--ease-out);
  }
  .stat:hover {
    border-color: var(--border-strong);
  }
  .stat:active {
    transform: scale(0.98);
  }
  .value {
    font-size: 24px;
    font-weight: 600;
    line-height: 1.1;
    letter-spacing: -0.02em;
    color: var(--tone);
    font-variant-numeric: tabular-nums;
  }
  .stat.zero {
    --tone: var(--faint);
  }
  .stat-label {
    font-size: 12.5px;
    color: var(--muted);
  }

  /* ---- projects and charts ---- */
  .charts {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 10px;
  }
  .chart {
    display: flex;
    flex-direction: column;
    gap: 8px;
    min-width: 0;
    height: 190px;
    padding: 10px 14px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--raised);
  }
  .chart header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex: none;
    height: 24px;
  }
  .add {
    width: 24px;
    height: 24px;
    margin-right: -6px;
  }
  .total {
    font-size: 12px;
    color: var(--muted);
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .projects {
    flex: 1;
    min-height: 0;
    margin: 0 -8px;
    overflow-y: auto;
  }
  .project {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    width: 100%;
    height: 28px;
    padding: 0 8px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    text-align: left;
    cursor: pointer;
  }
  .project:hover {
    background: var(--hover);
  }
  .project:focus-visible {
    outline-offset: -2px;
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .num {
    flex: none;
    font-size: 12.5px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .none {
    margin: 0;
    font-size: 12.5px;
  }
  .columns {
    flex: 1;
    min-height: 0;
    display: flex;
    align-items: flex-end;
    padding-top: 8px;
    border-bottom: 1px solid var(--border);
  }
  .col {
    position: relative;
    flex: 1;
    min-width: 0;
    height: 100%;
    display: flex;
    align-items: flex-end;
    justify-content: center;
  }
  .bar {
    width: min(70%, 14px);
    border-radius: 3px 3px 0 0;
    background: var(--tone);
    opacity: 0.8;
  }
  .bar.zero {
    height: 0;
  }
  .col:hover .bar {
    opacity: 1;
  }
  .col:hover {
    background: var(--hover);
  }
  .tip {
    position: absolute;
    bottom: calc(100% + 2px);
    left: 50%;
    transform: translateX(-50%);
    z-index: 2;
    display: none;
    flex-direction: column;
    align-items: center;
    padding: 4px 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--raised);
    box-shadow: var(--shadow);
    white-space: nowrap;
    pointer-events: none;
  }
  .col:hover .tip {
    display: flex;
  }
  .col:nth-child(-n + 3) .tip {
    left: 0;
    transform: none;
  }
  .col:nth-last-child(-n + 3) .tip {
    left: auto;
    right: 0;
    transform: none;
  }
  .tip-value {
    font-size: 12.5px;
    font-weight: 600;
    color: var(--bright);
  }
  .tip-date {
    font-size: 11px;
    color: var(--muted);
  }
  .axis {
    display: flex;
    justify-content: space-between;
    flex: none;
    font-size: 11px;
    color: var(--faint);
  }
  .tone-medium {
    --tone: var(--medium);
  }
  .tone-danger {
    --tone: var(--danger);
  }
  .tone-accent {
    --tone: var(--accent);
  }
  .tone-low {
    --tone: var(--low);
  }
  @container (max-width: 700px) {
    .stats {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
    .charts {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .stat:active {
      transform: none;
    }
  }
</style>
