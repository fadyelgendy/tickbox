<script lang="ts">
  // Home is where the app opens. It takes the whole window (no sidebar or
  // detail pane) and keeps its content centered: today's numbers as stats
  // cards, charts of the last two weeks and of the open tasks, and the
  // tasks being worked on in any project.
  import { app, newTask, newProject, selectProject, openAgents, openKanban } from '../lib/state.svelte'
  import { duration } from '../lib/format'
  import Icon from './Icon.svelte'
  import RunningTasks from './RunningTasks.svelte'

  const today = $derived(
    new Date(app.now).toLocaleDateString(undefined, { weekday: 'long', day: 'numeric', month: 'long' }),
  )

  // Two signal paths of three blocks: open tasks get started and done, and
  // upcoming ones fall due and then overdue.
  const cards = $derived.by(() => {
    const st = app.snap?.stats
    const running = app.snap?.active.length ?? 0
    return [
      { label: 'Open', value: st?.open ?? 0, hint: `${st?.total ?? 0} tasks in all`, tone: 'bright', icon: 'check' },
      { label: 'Running', value: running, hint: 'started, timed or with an agent', tone: 'accent', icon: 'play' },
      { label: 'Done today', value: st?.doneToday ?? 0, hint: `${st?.done ?? 0} done in all`, tone: 'low', icon: 'chart' },
      { label: 'Upcoming', value: Math.max(st?.upcoming ?? 0, 0), hint: 'due later', tone: 'info', icon: 'clock' },
      { label: 'Due today', value: st?.dueToday ?? 0, hint: 'still to do today', tone: 'medium', icon: 'calendar' },
      { label: 'Overdue', value: st?.overdue ?? 0, hint: 'past their due date', tone: st?.overdue ? 'danger' : 'muted', icon: 'alert' },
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
  const projectPeak = $derived(Math.max(1, ...projects.map((p) => p.open_count)))

  const priorities = $derived.by(() => {
    const open = app.snap?.charts?.openByPriority ?? []
    return [
      { label: 'High', value: open[3] ?? 0, tone: 'danger' },
      { label: 'Medium', value: open[2] ?? 0, tone: 'medium' },
      { label: 'Low', value: open[1] ?? 0, tone: 'low' },
      { label: 'None', value: open[0] ?? 0, tone: 'muted' },
    ]
  })
  const priorityPeak = $derived(Math.max(1, ...priorities.map((p) => p.value)))
</script>

{#snippet columns(cols: Column[], tone: string, name: string)}
  {@const top = peak(cols)}
  <div class="columns scope-{tone}" role="list" aria-label={name}>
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
    <div class="head">
      <div>
        <h1>Home</h1>
        <div class="sub muted">{today}</div>
      </div>
      <div class="head-actions">
        <button class="btn" onclick={() => openKanban()} title="Open Kanban board (K)"><Icon name="kanban" size={15} /> Kanban board</button>
        <button class="btn" onclick={openAgents} title="Available AI agents"><Icon name="bot" size={15} /> Agents</button>
        <button class="btn primary" onclick={newTask} title="Add task (a)"><Icon name="plus" size={15} /> Add task</button>
      </div>
    </div>

    <div class="cards" role="list" aria-label="Stats">
      {#each cards as card, i (card.label)}
        <div class="card tone-{card.tone}" role="listitem" title={card.hint}>
          <div class="display">
            <span class="ico"><Icon name={card.icon} size={13} /></span>
            <span class="value mono">{card.value}</span>
            {#if i % 3 < 2}<span class="wire" aria-hidden="true"></span>{/if}
          </div>
          <div class="label">{card.label}</div>
          <div class="hint">{card.hint}</div>
        </div>
      {/each}
    </div>

    <div class="charts">
      <section class="chart" aria-label="Tasks done in the last {days.length} days">
        <header>
          <span class="label">Done · {days.length} days</span>
          <span class="total mono" title="{totalCreated} added in the same days">{totalDone} done · {totalCreated} added</span>
        </header>
        {@render columns(doneCols, 'low', 'Tasks done per day')}
      </section>

      <section class="chart" aria-label="Time tracked in the last {days.length} days">
        <header>
          <span class="label">Time tracked · {days.length} days</span>
          <span class="total mono">{duration(totalTracked)}</span>
        </header>
        {@render columns(trackedCols, 'accent', 'Time tracked per day')}
      </section>

      <section class="chart" aria-label="Projects">
        <header>
          <span class="label">Projects · open tasks</span>
          <button class="link" onclick={newProject} title="New project (n)"><Icon name="plus" size={13} /> New</button>
        </header>
        {#if projects.length}
          <div class="hbars projects">
            {#each projects as p (p.id)}
              <button class="hrow" onclick={() => selectProject(p.id)} title="Open {p.name}: {p.open_count} open, {p.task_count - p.open_count} done">
                <span class="name">{p.name}</span>
                <span class="track">
                  {#if p.open_count > 0}
                    <span class="fill tone-info" style="width: {(p.open_count / projectPeak) * 100}%"></span>
                  {/if}
                </span>
                <span class="num mono">{p.open_count}</span>
                <span class="go"><Icon name="chevron-right" size={13} /></span>
              </button>
            {/each}
          </div>
        {:else}
          <p class="none muted">No projects yet.</p>
        {/if}
      </section>

      <section class="chart" aria-label="Open tasks by priority">
        <header>
          <span class="label">Open by priority</span>
          <span class="total mono">{app.snap?.stats.open ?? 0} open</span>
        </header>
        <div class="hbars">
          {#each priorities as p (p.label)}
            <div class="hrow static" title="{p.value} open with {p.label.toLowerCase()} priority">
              <span class="name">{p.label}</span>
              <span class="track">
                {#if p.value > 0}
                  <span class="fill tone-{p.tone}" style="width: {(p.value / priorityPeak) * 100}%"></span>
                {/if}
              </span>
              <span class="num mono">{p.value}</span>
            </div>
          {/each}
        </div>
      </section>
    </div>

    <div class="running">
      <RunningTasks />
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
    max-width: 1180px;
    margin: 0 auto;
    padding: 0 12px 8px;
    display: flex;
    flex-direction: column;
    min-height: 100%;
  }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 14px 20px 12px;
  }
  .head-actions {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  h1 {
    margin: 0;
    font-size: 16px;
    font-weight: 700;
    color: var(--bright);
    letter-spacing: -0.01em;
  }
  .sub {
    margin-top: 2px;
    font-size: 12.5px;
  }
  .cards {
    --wire: 34px;
    flex: none;
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    gap: 14px var(--wire);
    padding: 6px 20px 22px;
  }
  .running {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    padding: 0 10px;
  }
  .card {
    --tone: var(--text);
    min-width: 0;
    text-align: center;
  }
  .display {
    position: relative;
    display: grid;
    place-items: center;
    height: 58px;
    margin-bottom: 6px;
    border: 1px solid var(--block-line);
    background: var(--block);
    box-shadow: var(--block-shadow);
  }
  .chart {
    --tone: var(--text);
    min-width: 0;
    padding: 0 0 10px;
    border: 1px solid var(--border-strong);
    background: var(--surface);
  }
  .chart header {
    height: 26px;
    padding: 0 10px;
    border-bottom: 1px solid var(--border);
    background: var(--panel-head);
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
  }
  .label {
    margin: 0;
    font-size: 12px;
    font-weight: 600;
    color: var(--text);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .ico {
    position: absolute;
    top: 5px;
    left: 5px;
    display: grid;
    color: var(--tone);
  }
  .value {
    font-size: 24px;
    font-weight: 600;
    line-height: 1;
    color: var(--tone);
    font-variant-numeric: tabular-nums;
  }
  .hint {
    margin-top: 2px;
    font-size: 12px;
    color: var(--faint);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* ---- charts ---- */
  .charts {
    flex: none;
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 10px;
    padding: 0 20px 18px;
  }
  .chart {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }
  .total {
    font-size: 12px;
    color: var(--muted);
    white-space: nowrap;
  }
  .columns {
    display: flex;
    align-items: flex-end;
    gap: 4px;
    height: 122px;
    margin: 0 10px;
    padding: 10px 8px 0;
    border: 1px solid var(--block-line);
    border-bottom: 0;
    background: repeating-linear-gradient(to top, var(--scope-grid) 0 1px, transparent 1px 28px) var(--scope);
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
    width: min(100%, 22px);
    border-radius: 0;
    background: var(--tone);
    opacity: 0.85;
    transition: opacity 0.12s;
  }
  .bar.zero {
    height: 2px;
    background: var(--scope-text);
    opacity: 1;
  }
  .col:hover .bar {
    opacity: 1;
  }
  .col:hover {
    background: color-mix(in srgb, var(--tone) 16%, transparent);
    border-radius: 0;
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
    border: 1px solid var(--border-strong);
    border-radius: var(--radius-sm);
    background: var(--raised);
    box-shadow: var(--shadow);
    white-space: nowrap;
    pointer-events: none;
  }
  .col:hover .tip {
    display: flex;
  }
  .col:first-child .tip {
    left: 0;
    transform: none;
  }
  .col:last-child .tip {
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
    margin: -10px 10px 0;
    padding: 2px 8px 4px;
    border: 1px solid var(--block-line);
    border-top: 0;
    background: var(--scope);
    font-size: 11px;
    color: var(--scope-text);
  }
  .hbars {
    padding: 0 6px;
    display: flex;
    flex-direction: column;
    gap: 2px;
  }
  .hbars.projects {
    max-height: 150px;
    overflow-y: auto;
  }
  .hrow {
    display: grid;
    grid-template-columns: minmax(70px, 34%) minmax(0, 1fr) 3ch 14px;
    align-items: center;
    gap: 10px;
    width: 100%;
    padding: 4px 6px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text);
    font: inherit;
    text-align: left;
  }
  .hrow.static {
    grid-template-columns: minmax(70px, 34%) minmax(0, 1fr) 3ch;
  }
  button.hrow {
    cursor: pointer;
  }
  button.hrow:hover,
  button.hrow:focus-visible {
    background: var(--hover);
  }
  .name {
    font-size: 13px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .track {
    height: 8px;
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--border) 60%, transparent);
    overflow: hidden;
  }
  .fill {
    display: block;
    height: 100%;
    border-radius: var(--radius-sm);
    background: var(--tone);
  }
  .num {
    font-size: 12.5px;
    color: var(--muted);
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .go {
    display: grid;
    color: var(--faint);
    opacity: 0;
  }
  button.hrow:hover .go,
  button.hrow:focus-visible .go {
    opacity: 1;
  }
  .link {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    padding: 2px 6px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--muted);
    font: inherit;
    font-size: 12px;
    cursor: pointer;
  }
  .link:hover {
    background: var(--hover);
    color: var(--text);
  }
  .none {
    margin: 0 10px;
    font-size: 12.5px;
  }

  /* Traces keep their colours in both themes: a scope is always dark. */
  .scope-low {
    --tone: #f2e34c;
  }
  .scope-accent {
    --tone: #4dbeee;
  }
  .tone-bright {
    --tone: var(--bright);
  }
  .tone-medium {
    --tone: var(--medium);
  }
  .tone-danger {
    --tone: var(--danger);
  }
  .tone-muted {
    --tone: var(--muted);
  }
  .tone-info {
    --tone: var(--info);
  }
  .tone-accent {
    --tone: var(--accent);
  }
  .tone-low {
    --tone: var(--low);
  }
  /* Six cards in a row, then three, then two; the charts two by two, then
     one under the other. */
  @container (max-width: 900px) {
    .cards {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
  }
  @container (max-width: 640px) {
    .cards {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
    .wire {
      display: none;
    }
    .charts {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .bar {
      transition: none;
    }
  }
</style>
