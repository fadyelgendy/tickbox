<script lang="ts">
  import { onMount } from 'svelte'
  import { app, errorText } from '../lib/state.svelte'
  import { api, type ReportRow } from '../lib/api'
  import { duration } from '../lib/format'
  import Modal from './Modal.svelte'

  const periods = [
    { id: 'today', label: 'Today' },
    { id: 'week', label: 'This week' },
    { id: 'all', label: 'All time' },
  ]
  let period = $state('today')
  let rows = $state<ReportRow[]>([])
  let error = $state('')

  async function load() {
    try {
      rows = await api.TimeReport(period)
      error = ''
    } catch (err) {
      error = errorText(err)
    }
  }

  function total(r: ReportRow): number {
    return r.loggedSeconds + (r.runningSince ? Math.max(0, (app.now - new Date(r.runningSince).getTime()) / 1000) : 0)
  }

  const sorted = $derived([...rows].sort((a, b) => total(b) - total(a)))
  const grand = $derived(rows.reduce((sum, r) => sum + total(r), 0))

  $effect(() => {
    void period
    load()
  })

  onMount(() => {
    const key = (e: KeyboardEvent) => {
      if (e.key === 'ArrowLeft' || e.key === 'ArrowRight') {
        const i = periods.findIndex((p) => p.id === period)
        period = periods[(i + (e.key === 'ArrowRight' ? 1 : periods.length - 1)) % periods.length].id
      } else if (e.key === 't') {
        app.modal = null
      }
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  })
</script>

<Modal title="Time report" width={680} close={() => (app.modal = null)}>
  <div class="segmented" role="tablist">
    {#each periods as p}
      <button class:on={period === p.id} onclick={() => (period = p.id)}>{p.label}</button>
    {/each}
  </div>
  {#if error}
    <p class="danger-text">{error}</p>
  {:else if !rows.length}
    <p class="muted empty">No time logged {period === 'today' ? 'today' : period === 'week' ? 'this week' : 'yet'}. Start a timer on a task with <kbd>s</kbd>.</p>
  {:else}
    <table>
      <thead>
        <tr><th>Task</th><th>Project</th><th class="num">Sessions</th><th class="num">Time</th></tr>
      </thead>
      <tbody>
        {#each sorted as r (r.taskId)}
          <tr>
            <td class="title">
              {#if r.runningSince}<span class="live" title="Timer running"></span>{/if}
              <span class:done={r.status === 'done'}>{r.title}</span>
            </td>
            <td class="muted">{r.project}</td>
            <td class="num muted">{r.sessions}</td>
            <td class="num mono">{duration(total(r))}</td>
          </tr>
        {/each}
      </tbody>
      <tfoot>
        <tr><td colspan="3">Total</td><td class="num mono">{duration(grand)}</td></tr>
      </tfoot>
    </table>
  {/if}
</Modal>

<style>
  .empty {
    margin: 20px 0 6px;
  }
  table {
    width: 100%;
    margin-top: 14px;
    border-collapse: collapse;
  }
  th {
    padding: 6px 8px;
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.08em;
    text-transform: uppercase;
    color: var(--muted);
    text-align: left;
    border-bottom: 1px solid var(--border);
  }
  td {
    padding: 8px;
    border-bottom: 1px solid var(--border);
  }
  .num {
    text-align: right;
    white-space: nowrap;
  }
  .title {
    max-width: 320px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .done {
    color: var(--muted);
    text-decoration: line-through;
  }
  .live {
    display: inline-block;
    width: 7px;
    height: 7px;
    margin-right: 6px;
    border-radius: 50%;
    background: var(--accent);
  }
  tfoot td {
    border-bottom: 0;
    font-weight: 650;
    color: var(--bright);
  }
</style>
