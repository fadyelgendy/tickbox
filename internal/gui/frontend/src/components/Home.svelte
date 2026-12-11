<script lang="ts">
  // Home is where the app opens: today's numbers as stats cards, over the
  // tasks being worked on in any project.
  import { app, newTask } from '../lib/state.svelte'
  import Icon from './Icon.svelte'
  import RunningTasks from './RunningTasks.svelte'

  const today = $derived(
    new Date(app.now).toLocaleDateString(undefined, { weekday: 'long', day: 'numeric', month: 'long' }),
  )

  const cards = $derived.by(() => {
    const st = app.snap?.stats
    const running = app.snap?.active.length ?? 0
    return [
      { label: 'Open', value: st?.open ?? 0, hint: `${st?.total ?? 0} tasks in all`, tone: 'bright', icon: 'check' },
      { label: 'Due today', value: st?.dueToday ?? 0, hint: 'still to do today', tone: 'medium', icon: 'calendar' },
      { label: 'Overdue', value: st?.overdue ?? 0, hint: 'past their due date', tone: st?.overdue ? 'danger' : 'muted', icon: 'alert' },
      { label: 'Upcoming', value: Math.max(st?.upcoming ?? 0, 0), hint: 'due later', tone: 'info', icon: 'clock' },
      { label: 'Running', value: running, hint: 'started, timed or with an agent', tone: 'accent', icon: 'play' },
      { label: 'Done today', value: st?.doneToday ?? 0, hint: `${st?.done ?? 0} done in all`, tone: 'low', icon: 'chart' },
    ]
  })
</script>

<div class="head">
  <div>
    <h1>Home</h1>
    <div class="sub muted">{today}</div>
  </div>
  <button class="btn primary" onclick={newTask} title="Add task (a)"><Icon name="plus" size={15} /> Add task</button>
</div>

<div class="cards" role="list" aria-label="Stats">
  {#each cards as card (card.label)}
    <div class="card tone-{card.tone}" role="listitem" title={card.hint}>
      <div class="card-head">
        <span class="label">{card.label}</span>
        <span class="ico"><Icon name={card.icon} size={14} /></span>
      </div>
      <div class="value mono">{card.value}</div>
      <div class="hint">{card.hint}</div>
    </div>
  {/each}
</div>

<RunningTasks />

<style>
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 18px 20px 12px;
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
  .cards {
    flex: none;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
    gap: 10px;
    padding: 0 20px 18px;
  }
  .card {
    --tone: var(--text);
    min-width: 0;
    padding: 12px 14px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }
  .card-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
  }
  .label {
    font-size: 11.5px;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .ico {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    color: var(--tone);
    background: color-mix(in srgb, var(--tone) 14%, transparent);
  }
  .value {
    margin-top: 6px;
    font-size: 28px;
    font-weight: 700;
    line-height: 1.1;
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
</style>
