<script lang="ts">
  // The bar along the top: the screens, the running timer, search, the
  // assistant and New task. Everything used less often is in the ⋯ menu.
  import {
    app,
    act,
    reload,
    openTaskDetailById,
    undo,
    toggleAssistant,
    goHome,
    openKanban,
    openAgents,
    selectProject,
    newTask,
    newProject,
  } from '../lib/state.svelte'
  import { stopwatch } from '../lib/format'
  import { theme, cycleTheme } from '../lib/theme.svelte'
  import { sound, toggleSound } from '../lib/sound.svelte'
  import { notifications, toggleNotifications } from '../lib/notify.svelte'
  import { api } from '../lib/api'
  import Icon from './Icon.svelte'
  import Menu, { type MenuItem } from './Menu.svelte'

  let menuAt = $state<{ x: number; y: number } | null>(null)
  const menuItems = $derived<MenuItem[]>([
    { label: 'Undo', icon: 'undo', hint: 'u', disabled: !app.canUndo, run: undo },
    { label: 'New project…', icon: 'folder', hint: 'n', run: newProject },
    { label: 'Time report', icon: 'chart', hint: 't', run: () => (app.modal = { kind: 'report' }) },
    { label: 'Theme', icon: theme.mode === 'light' ? 'sun' : theme.mode === 'dark' ? 'moon' : 'settings', hint: theme.mode, separated: true, stay: true, run: cycleTheme },
    { label: 'Sound', icon: sound.on ? 'bell' : 'bell-off', hint: sound.on ? 'on' : 'off', stay: true, run: toggleSound },
    { label: 'Notifications', icon: notifications.on ? 'message' : 'message-off', hint: notifications.on ? 'on' : 'off', stay: true, run: toggleNotifications },
    { label: 'Keyboard shortcuts', icon: 'help', hint: '?', separated: true, run: () => (app.modal = { kind: 'help' }) },
  ])
  function openMenu(e: MouseEvent) {
    const r = (e.currentTarget as HTMLElement).getBoundingClientRect()
    menuAt = menuAt ? null : { x: r.right, y: r.bottom + 12 }
  }

  // The task details screen belongs to the screen it was opened from.
  const tab = $derived(
    app.kanbanOpen ? 'kanban' : app.agentsOpen ? 'agents' : app.query.tag || app.query.projectId || app.query.search ? 'tasks' : 'home',
  )

  // The Tasks tab returns to the project that was open last.
  let lastProject = $state(0)
  $effect(() => {
    if (app.query.projectId) lastProject = app.query.projectId
  })
  function openTasks() {
    const projects = app.snap?.projects ?? []
    const id = projects.find((p) => p.id === lastProject)?.id ?? projects[0]?.id
    if (id) selectProject(id)
    else newProject()
  }

  const tabs = [
    { id: 'home', label: 'Home', title: 'Home', open: goHome },
    { id: 'tasks', label: 'Tasks', title: 'Tasks by project', open: openTasks },
    { id: 'kanban', label: 'Kanban', title: 'Kanban board (K)', open: () => openKanban() },
    { id: 'agents', label: 'Agents', title: 'AI agents', open: openAgents },
  ]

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
    <span class="logo"><Icon name="check" size={12} /></span>
    <span class="brand-name">TickBox</span>
  </div>

  <nav class="tabs" aria-label="Screens">
    {#each tabs as t (t.id)}
      <button
        class:on={tab === t.id}
        aria-current={tab === t.id ? 'page' : undefined}
        title={t.title}
        onclick={t.open}
      >
        {t.label}
      </button>
    {/each}
  </nav>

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
        class="quick"
        title={others > 0 ? 'Stop all ' + timers.length + ' timers' : 'Stop the timer'}
        onclick={() => act(() => api.StopTimer())}
      >
        <Icon name="stop" size={12} />
      </button>
    </div>
  {/if}

  {#if app.update}
    <button class="quick wide" title="TickBox v{app.update.version} is available" onclick={() => (app.updateShown = true)}>
      <Icon name="download" size={14} /> Update
    </button>
  {/if}

  <div class="search">
    <Icon name="search" size={13} />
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

  <button
    class="quick wide assistant-btn"
    class:on={app.assistantOpen}
    title={app.assistantPending && !app.assistantOpen ? 'The assistant is replying (Ctrl+G)' : 'Ask the assistant (Ctrl+G)'}
    aria-label="Ask AI"
    aria-pressed={app.assistantOpen}
    onclick={() => toggleAssistant(true)}
  >
    <Icon name="sparkles" size={14} /> <span class="ask">Ask AI</span>
    {#if app.assistantPending && !app.assistantOpen}<span class="replying"></span>{/if}
  </button>
  <button class="quick" title="More" aria-label="More" aria-haspopup="menu" aria-expanded={!!menuAt} onmousedown={(e) => menuAt && e.stopPropagation()} onclick={openMenu}><Icon name="more" size={16} /></button>
  <button class="new" onclick={newTask} title="New task (a)"><Icon name="plus" size={14} /> <span>New task</span></button>
</header>

{#if menuAt}
  <Menu {...menuAt} items={menuItems} end close={() => (menuAt = null)} />
{/if}

<style>
  .topbar {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    height: 46px;
    padding: 0 10px 0 14px;
    background: var(--strip);
    color: var(--strip-text);
    --wails-draggable: drag;
  }
  .topbar button,
  .topbar input {
    --wails-draggable: no-drag;
  }

  .topbar :focus-visible {
    outline-color: var(--strip-text);
    outline-offset: -2px;
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 7px;
    flex: none;
    margin-right: 14px;
    font-weight: 650;
  }
  .logo {
    display: grid;
    place-items: center;
    width: 17px;
    height: 17px;
    border: 1.5px solid currentColor;
    border-radius: 5px;
  }
  .tabs {
    display: flex;
    gap: 2px;
    flex: none;
  }
  .tabs button {
    height: 30px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: color-mix(in srgb, var(--strip-text) 78%, var(--strip));
    font-weight: 500;
    cursor: pointer;
    transition: background 0.12s, color 0.12s;
  }
  .tabs button:hover {
    color: var(--strip-text);
  }
  .tabs button.on {
    background: var(--strip-hover);
    color: var(--strip-text);
  }
  .spacer {
    flex: 1;
  }
  .quick {
    position: relative;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    flex: none;
    width: 30px;
    height: 30px;
    padding: 0;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: inherit;
    font-size: 12.5px;
    cursor: pointer;
    transition: background 0.12s, transform 0.14s var(--ease-out);
  }
  .quick:active,
  .new:active {
    transform: scale(0.97);
  }
  .quick.wide {
    width: auto;
    padding: 0 8px;
  }
  .quick:hover,
  .quick.on {
    background: var(--strip-hover);
  }
  .new {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    flex: none;
    height: 30px;
    margin-left: 4px;
    padding: 0 12px 0 10px;
    border: 0;
    border-radius: var(--radius-sm);
    background: var(--strip-text);
    color: var(--strip);
    font-weight: 600;
    cursor: pointer;
    transition: opacity 0.12s, transform 0.14s var(--ease-out);
  }
  .new:hover {
    opacity: 0.92;
  }
  .replying {
    position: absolute;
    top: 1px;
    right: 1px;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: #ffd34d;
  }
  .search {
    display: flex;
    align-items: center;
    gap: 6px;
    flex: 0 1 220px;
    min-width: 100px;
    height: 30px;
    padding: 0 8px;
    border-radius: var(--radius-sm);
    background: var(--strip-hover);
    color: var(--strip-text);
  }
  .search:focus-within {
    box-shadow: 0 0 0 1.5px var(--strip-text);
  }
  .search input {
    flex: 1;
    min-width: 0;
    padding: 0;
    border: 0;
    outline: 0;
    background: transparent;
    color: inherit;
    font-size: 12.5px;
  }
  .search input::placeholder {
    color: color-mix(in srgb, var(--strip-text) 75%, var(--strip-hover));
  }
  .search kbd {
    border-color: color-mix(in srgb, var(--strip-text) 35%, transparent);
    background: transparent;
    color: inherit;
  }
  .search input::-webkit-search-cancel-button {
    filter: grayscale(1);
  }
  .timer {
    display: flex;
    align-items: center;
    flex: 0 1 auto;
    min-width: 0;
    max-width: 260px;
    height: 30px;
    padding-left: 10px;
    border-radius: var(--radius-sm);
    background: var(--strip-hover);
    font-size: 12px;
  }
  .timer-open {
    display: flex;
    align-items: center;
    gap: 7px;
    min-width: 0;
    padding: 0;
    border: 0;
    background: transparent;
    color: inherit;
    cursor: pointer;
  }
  .timer-title {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .more {
    flex: none;
    padding: 0 5px;
    border-radius: var(--radius-sm);
    background: var(--strip-text);
    color: var(--strip);
    font-size: 11px;
  }
  .timer .mono {
    flex: none;
  }
  .pulse {
    flex: none;
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: #8fe05a;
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
    .timer {
      flex: none;
    }
  }
  @media (max-width: 900px) {
    .brand-name,
    .ask,
    .new span {
      display: none;
    }
    .new {
      padding: 0 8px;
    }
    .tabs button {
      padding: 0 9px;
    }
    .search kbd {
      display: none;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .pulse {
      animation: none;
    }
    .quick:active,
    .new:active {
      transform: none;
    }
  }
</style>
