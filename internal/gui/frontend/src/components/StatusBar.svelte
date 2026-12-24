<script lang="ts">
  // The line along the bottom: whether anything is running, and the totals.
  import { app } from '../lib/state.svelte'
  import { plural, sorts, views } from '../lib/format'

  const running = $derived(app.snap?.active.length ?? 0)
  const view = $derived(views.find((v) => v.id === app.query.view)?.label ?? 'All')
  const sort = $derived(sorts.find((s) => s.id === app.query.sort)?.label ?? '')
</script>

<footer class="status">
  <span class="state" class:live={running > 0}>{running ? `Running ${plural(running, 'task', 'tasks')}` : 'Ready'}</span>
  {#if app.snap}
    <span>{plural(app.snap.stats.total, 'task', 'tasks')}</span>
    <span class:late={app.snap.stats.overdue > 0}>{app.snap.stats.overdue} overdue</span>
    <span>{app.snap.stats.done} done</span>
  {/if}
  <span class="right">View: {view}</span>
  <span>Sort: {sort}</span>
</footer>

<style>
  .status {
    display: flex;
    align-items: center;
    height: 22px;
    min-width: 0;
    overflow: hidden;
    border-top: 1px solid var(--border);
    background: var(--surface);
    color: var(--muted);
    font-size: 11.5px;
    white-space: nowrap;
  }
  span {
    padding: 0 10px;
    border-right: 1px solid var(--border);
    line-height: 14px;
    font-variant-numeric: tabular-nums;
  }
  .state {
    min-width: 110px;
    color: var(--text);
  }
  .state.live {
    color: var(--low);
    font-weight: 600;
  }
  .late {
    color: var(--danger);
  }
  .right {
    margin-left: auto;
    border-left: 1px solid var(--border);
  }
  span:last-child {
    border-right: 0;
  }
</style>
