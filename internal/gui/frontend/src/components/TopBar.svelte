<script lang="ts">
  import { app, reload, setView, openTaskDetailById, undo, toggleAssistant } from '../lib/state.svelte'
  import { views, stopwatch } from '../lib/format'
  import { theme, cycleTheme } from '../lib/theme.svelte'
  import { sound, toggleSound } from '../lib/sound.svelte'
  import { notifications, toggleNotifications } from '../lib/notify.svelte'
  import { api } from '../lib/api'
  import { act } from '../lib/state.svelte'
  import Icon from './Icon.svelte'

  let searchTimer: ReturnType<typeof setTimeout> | undefined

  function onSearch(e: Event) {
    app.query.search = (e.target as HTMLInputElement).value
    if (app.agentsOpen && app.query.search) app.agentsOpen = false
    if (app.detailTaskId && app.query.search) {
      app.detailTaskId = 0
      app.detailTask = null
    }
    clearTimeout(searchTimer)
    searchTimer = setTimeout(reload, 120)
  }

  function count(view: string): number {
    const s = app.snap?.stats
    if (!s) return 0
    return { all: s.total, today: s.dueToday + s.overdue, upcoming: s.upcoming, done: s.done }[view] ?? 0
  }

  // Several tasks can be timed at once; the most recently started leads.
  const timers = $derived(app.snap?.running ?? [])
  const running = $derived(timers.length ? timers[timers.length - 1] : null)
  const others = $derived(timers.length - 1)
  const elapsed = $derived(running ? (app.now - new Date(running.startedAt).getTime()) / 1000 : 0)
  const timerTitle = $derived(
    timers.length > 1
      ? 'Timers running on ' + timers.map((t) => '“' + t.title + '”').join(', ')
      : running
        ? 'Timer running on “' + running.title + '”'
        : '',
  )
</script>

<header class="topbar">
  <div class="brand">
    <span class="logo"><Icon name="check" size={14} /></span>
    TickBox
  </div>

  <nav class="segmented views" aria-label="Views">
    {#each views as v}
      <button class:on={app.query.view === v.id} onclick={() => setView(v.id)} title="{v.label} ({v.key})">
        {v.label}
        <span class="count">{count(v.id)}</span>
      </button>
    {/each}
  </nav>

  <div class="search">
    <Icon name="search" size={15} />
    <input
      id="search"
      type="search"
      placeholder="Filter tasks…"
      value={app.query.search}
      oninput={onSearch}
      autocomplete="off"
      spellcheck="false"
    />
    {#if !app.query.search}<kbd>/</kbd>{/if}
  </div>

  <div class="spacer"></div>

  {#if running}
    <div class="timer" title={timerTitle}>
      <button class="timer-open" onclick={() => openTaskDetailById(running.taskId)} title="{timerTitle} · click to open task details">
        <span class="pulse"></span>
        <span class="timer-title">{running.title}</span>
        <span class="mono">{stopwatch(elapsed)}</span>
        {#if others > 0}<span class="more">+{others}</span>{/if}
      </button>
      <button
        class="icon-btn"
        title={others > 0 ? 'Stop all ' + timers.length + ' timers' : 'Stop the timer'}
        onclick={() => act(() => api.StopTimer())}
      >
        <Icon name="stop" size={13} />
      </button>
    </div>
  {/if}

  {#if app.update}
    <button class="update-btn" title="TickBox v{app.update.version} is available" onclick={() => (app.updateShown = true)}>
      <Icon name="download" size={14} /> Update
    </button>
  {/if}
  <button
    class="assistant-btn"
    class:on={app.assistantOpen}
    title={app.assistantPending && !app.assistantOpen ? 'The assistant is replying (Ctrl+G)' : 'Ask the assistant (Ctrl+G)'}
    aria-pressed={app.assistantOpen}
    onclick={() => toggleAssistant(true)}
  >
    <Icon name="sparkles" size={14} /> Ask AI
    {#if app.assistantPending && !app.assistantOpen}<span class="replying"></span>{/if}
  </button>
  <button class="icon-btn" title="Undo (u)" disabled={!app.canUndo} onclick={undo}><Icon name="undo" /></button>
  <button class="icon-btn" title="Time report (t)" onclick={() => (app.modal = { kind: 'report' })}><Icon name="chart" /></button>
  <button
    class="icon-btn"
    title={sound.on ? 'Sound on when a task is done or an agent finishes' : 'Sound off'}
    aria-pressed={sound.on}
    onclick={toggleSound}
  >
    <Icon name={sound.on ? 'bell' : 'bell-off'} />
  </button>
  <button
    class="icon-btn"
    title={notifications.on ? 'Notifications on when a task is done or an agent finishes' : 'Notifications off'}
    aria-pressed={notifications.on}
    onclick={toggleNotifications}
  >
    <Icon name={notifications.on ? 'message' : 'message-off'} />
  </button>
  <button class="icon-btn" title="Theme: {theme.mode}" onclick={cycleTheme}>
    <Icon name={theme.mode === 'light' ? 'sun' : theme.mode === 'dark' ? 'moon' : 'settings'} />
  </button>
  <button class="icon-btn" title="Keyboard shortcuts (?)" onclick={() => (app.modal = { kind: 'help' })}><Icon name="help" /></button>
</header>

<style>
  .assistant-btn {
    position: relative;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 30px;
    padding: 0 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text);
    font: inherit;
    font-size: 13px;
    cursor: pointer;
    transition:
      background 0.12s,
      border-color 0.12s,
      color 0.12s,
      transform 140ms cubic-bezier(0.23, 1, 0.32, 1);
  }
  .assistant-btn :global(svg) {
    color: var(--accent);
  }
  .assistant-btn:active {
    transform: scale(0.97);
  }
  .assistant-btn.on {
    border-color: var(--accent);
    background: var(--accent-soft);
    color: var(--bright);
  }
  @media (hover: hover) and (pointer: fine) {
    .assistant-btn:hover:not(.on) {
      background: var(--hover);
      border-color: var(--border-strong);
    }
  }
  .replying {
    position: absolute;
    top: -3px;
    right: -3px;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--info);
    box-shadow: 0 0 0 2px var(--surface);
  }
  .update-btn {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 30px;
    padding: 0 10px;
    border: 1px solid var(--accent);
    border-radius: var(--radius-sm);
    background: var(--accent-soft);
    color: var(--accent);
    font: inherit;
    font-size: 13px;
    cursor: pointer;
  }
  .topbar {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 54px;
    min-width: 0;
    padding: 0 14px;
    border-bottom: 1px solid var(--border);
    background: var(--surface);
    --wails-draggable: drag;
  }
  .topbar :global(button),
  .topbar input {
    --wails-draggable: no-drag;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 8px;
    flex: none;
    width: calc(clamp(200px, 19vw, 280px) - 26px);
    font-weight: 700;
    font-size: 15px;
    letter-spacing: 0.02em;
    color: var(--bright);
  }
  .logo {
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: 6px;
    background: var(--accent);
    color: var(--on-accent);
  }
  .views {
    flex: none;
  }
  .topbar > .icon-btn {
    flex: none;
  }
  .count {
    margin-left: 4px;
    font-size: 11.5px;
    color: var(--faint);
    font-variant-numeric: tabular-nums;
  }
  .views button.on .count {
    color: var(--accent);
  }
  .search {
    display: flex;
    align-items: center;
    gap: 7px;
    flex: 1 1 220px;
    min-width: 110px;
    max-width: 380px;
    height: 34px;
    padding: 0 10px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--bg);
    color: var(--muted);
  }
  .search:focus-within {
    border-color: var(--accent);
    box-shadow: 0 0 0 3px var(--accent-soft);
  }
  .search input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: 0;
    background: transparent;
    color: var(--text);
  }
  .search input::-webkit-search-cancel-button {
    filter: grayscale(1);
  }
  .spacer {
    flex: 1;
  }
  .icon-btn:disabled {
    opacity: 0.35;
    pointer-events: none;
  }
  .timer {
    display: flex;
    align-items: center;
    gap: 4px;
    flex: 0 1 auto;
    min-width: 128px;
    max-width: 240px;
    height: 32px;
    padding: 0 4px 0 10px;
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--accent);
    font-weight: 600;
  }
  .timer-open {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
    padding: 0 4px 0 2px;
    border: 0;
    background: transparent;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  .timer-title {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--text);
    font-weight: 500;
  }
  .more {
    flex: none;
    padding: 1px 6px;
    border-radius: 999px;
    background: var(--accent);
    color: var(--on-accent);
    font-size: 11px;
    font-variant-numeric: tabular-nums;
  }
  .timer .mono,
  .timer .icon-btn {
    flex: none;
  }
  .timer .icon-btn {
    width: 24px;
    height: 24px;
    color: var(--accent);
  }
  .pulse {
    flex: none;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--accent);
    animation: pulse 1.6s ease-in-out infinite;
  }
  @keyframes pulse {
    50% {
      opacity: 0.3;
    }
  }
  @media (max-width: 1080px) {
    .timer-title {
      display: none;
    }
  }
</style>
