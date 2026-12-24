<script lang="ts">
  // Month grid with an hour and minute picker, like the terminal app's
  // calendar. Arrow keys move by day and week, [ ] change month, t is today.
  import { onMount } from 'svelte'
  import { startOfDay } from '../lib/format'
  import Icon from './Icon.svelte'

  let {
    value,
    pick,
    clear,
    close,
  }: { value: Date | null; pick: (d: Date) => void; clear: () => void; close: () => void } = $props()

  // svelte-ignore state_referenced_locally
  const initial = value ?? (() => {
    const d = new Date()
    d.setHours(17, 0, 0, 0)
    return d
  })()
  let cursor = $state(startOfDay(initial))
  let hour = $state(initial.getHours())
  let minute = $state(initial.getMinutes() - (initial.getMinutes() % 5))
  let grid: HTMLDivElement

  const today = startOfDay(new Date())
  const weekdays = ['Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa', 'Su']

  const days = $derived.by(() => {
    const first = new Date(cursor.getFullYear(), cursor.getMonth(), 1)
    const offset = (first.getDay() + 6) % 7
    return Array.from({ length: 42 }, (_, i) => new Date(cursor.getFullYear(), cursor.getMonth(), 1 - offset + i))
  })

  onMount(() => grid.focus())

  function same(a: Date, b: Date | null) {
    return !!b && a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate()
  }

  function shift(daysBy: number, months = 0) {
    const d = new Date(cursor)
    if (months) {
      const day = d.getDate()
      d.setDate(1)
      d.setMonth(d.getMonth() + months)
      d.setDate(Math.min(day, new Date(d.getFullYear(), d.getMonth() + 1, 0).getDate()))
    }
    d.setDate(d.getDate() + daysBy)
    cursor = d
  }

  function choose(d: Date = cursor) {
    const out = new Date(d)
    out.setHours(hour, minute, 0, 0)
    pick(out)
  }

  function onKey(e: KeyboardEvent) {
    const keys: Record<string, () => void> = {
      ArrowLeft: () => shift(-1),
      h: () => shift(-1),
      ArrowRight: () => shift(1),
      l: () => shift(1),
      ArrowUp: () => shift(-7),
      k: () => shift(-7),
      ArrowDown: () => shift(7),
      j: () => shift(7),
      '[': () => shift(0, -1),
      ']': () => shift(0, 1),
      t: () => (cursor = new Date(today)),
      Enter: () => choose(),
      Backspace: () => clear(),
      Escape: () => close(),
    }
    const fn = keys[e.key]
    if (fn) {
      e.preventDefault()
      e.stopPropagation()
      fn()
    }
  }
</script>

<div class="cal">
  <div class="month">
    <button class="icon-btn" title="Previous month ([)" onclick={() => shift(0, -1)}><Icon name="chevron-left" /></button>
    <strong>{cursor.toLocaleDateString(undefined, { month: 'long', year: 'numeric' })}</strong>
    <button class="icon-btn" title="Next month (])" onclick={() => shift(0, 1)}><Icon name="chevron-right" /></button>
  </div>
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="grid" tabindex="0" bind:this={grid} onkeydown={onKey} role="grid" aria-label="Choose a date">
    {#each weekdays as w}<span class="wd">{w}</span>{/each}
    {#each days as d}
      <button
        tabindex="-1"
        class:other={d.getMonth() !== cursor.getMonth()}
        class:today={same(d, today)}
        class:cursor={same(d, cursor)}
        class:chosen={same(d, value)}
        onclick={() => {
          cursor = d
          choose(d)
        }}>{d.getDate()}</button
      >
    {/each}
  </div>
  <div class="time">
    <span class="muted">Time</span>
    <select bind:value={hour} aria-label="Hour">
      {#each Array.from({ length: 24 }, (_, i) => i) as h}<option value={h}>{String(h).padStart(2, '0')}</option>{/each}
    </select>
    :
    <select bind:value={minute} aria-label="Minute">
      {#each Array.from({ length: 12 }, (_, i) => i * 5) as m}<option value={m}>{String(m).padStart(2, '0')}</option>{/each}
    </select>
    <div class="spacer"></div>
    <button class="btn small ghost" onclick={() => (cursor = new Date(today))}>Today</button>
    <button class="btn small ghost" onclick={clear}>Clear</button>
    <button class="btn small primary" onclick={() => choose()}>Set</button>
  </div>
</div>

<style>
  .cal {
    width: 320px;
    padding: 10px;
    border: 1px solid var(--border-strong);
    border-radius: var(--radius);
    background: var(--raised);
    box-shadow: var(--shadow);
  }
  .month {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 6px;
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(7, 1fr);
    gap: 2px;
    outline: none;
    border-radius: var(--radius-sm);
    padding: 2px;
  }
  .grid:focus-visible {
    box-shadow: 0 0 0 2px var(--accent-soft);
  }
  .wd {
    padding: 4px 0;
    font-size: 11px;
    text-align: center;
    color: var(--faint);
  }
  .grid button {
    height: 32px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    cursor: pointer;
    font-variant-numeric: tabular-nums;
  }
  .grid button:hover {
    background: var(--hover);
  }
  .grid button.other {
    color: var(--faint);
  }
  .grid button.today {
    color: var(--accent);
    font-weight: 700;
  }
  .grid button.cursor {
    box-shadow: inset 0 0 0 1.5px var(--accent);
  }
  .grid button.chosen {
    background: var(--accent);
    color: var(--on-accent);
  }
  .time {
    display: flex;
    align-items: center;
    gap: 5px;
    margin-top: 8px;
    padding-top: 8px;
    border-top: 1px solid var(--border);
  }
  .time select {
    appearance: none;
    height: 28px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg);
    padding: 0 8px;
    font-variant-numeric: tabular-nums;
    cursor: pointer;
  }
  .time select option {
    background: var(--raised);
  }
  .spacer {
    flex: 1;
  }
</style>
