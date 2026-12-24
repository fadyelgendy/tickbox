<script lang="ts">
  import { onMount } from 'svelte'
  import {
    app,
    reload,
    startWatching,
    newTask,
    editTask,
    toggleDone,
    confirmDelete,
    cyclePriority,
    moveTask,
    undo,
    toggleTimer,
    agentAction,
    showLog,
    focusConversation,
    toggleAssistant,
    attachFiles,
    setView,
    moveSelection,
    selectEdge,
    newProject,
    selectedTask,
    isHome,
    isAgents,
    isKanban,
    isTaskDetail,
    openKanban,
    closeKanban,
    kanbanColumns,
    kanbanMoveSelection,
    kanbanMoveCard,
    openTaskDetail,
    closeTaskDetail,
    refreshAgents,
    checkForUpdate,
  } from './lib/state.svelte'
  import { theme, applyTheme } from './lib/theme.svelte'
  import { sorts } from './lib/format'
  import TopBar from './components/TopBar.svelte'
  import ExplorerBar from './components/ExplorerBar.svelte'
  import StatusBar from './components/StatusBar.svelte'
  import Sidebar from './components/Sidebar.svelte'
  import TaskList from './components/TaskList.svelte'
  import Home from './components/Home.svelte'
  import Agents from './components/Agents.svelte'
  import KanbanBoard from './components/KanbanBoard.svelte'
  import TaskDetailScreen from './components/TaskDetailScreen.svelte'
  import Detail from './components/Detail.svelte'
  import Toast from './components/Toast.svelte'
  import Modals from './components/Modals.svelte'
  import ChatWidget from './components/ChatWidget.svelte'

  onMount(() => {
    applyTheme()
    startWatching()
    reload()
    // Look for a new release now and twice a day while the window is open.
    checkForUpdate()
    const updates = setInterval(checkForUpdate, 12 * 60 * 60 * 1000)
    return () => clearInterval(updates)
  })

  function typing(target: EventTarget | null): boolean {
    const el = target as HTMLElement | null
    return !!el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || el.isContentEditable)
  }

  // tab moves between the sidebar and the task list, like the terminal
  // app's panes; in the sidebar ↑/↓ (or j/k) move and enter selects.
  function sidebarKey(e: KeyboardEvent): boolean {
    // Home, Kanban board and Task details have no sidebar; tab moves through controls as usual.
    if (isHome() || isKanban() || isTaskDetail()) return false
    const rows = [...document.querySelectorAll<HTMLElement>('.sidebar .row')]
    const inSidebar = rows.includes(document.activeElement as HTMLElement)
    if (e.key === 'Tab' && !e.ctrlKey && !e.altKey) {
      if (inSidebar) {
        ;(document.activeElement as HTMLElement).blur()
      } else {
        ;(document.querySelector<HTMLElement>('.sidebar .row.on') ?? rows[0])?.focus()
      }
      return true
    }
    if (!inSidebar) return false
    const i = rows.indexOf(document.activeElement as HTMLElement)
    if (e.key === 'ArrowDown' || e.key === 'j') rows[Math.min(rows.length - 1, i + 1)]?.focus()
    else if (e.key === 'ArrowUp' || e.key === 'k') rows[Math.max(0, i - 1)]?.focus()
    else if (e.key === 'Escape') (document.activeElement as HTMLElement).blur()
    // Other keys belong to the row (enter, r, d, e); task shortcuts don't
    // apply while the sidebar has focus.
    return ['ArrowDown', 'ArrowUp', 'Escape', 'Enter', 'Delete', 'Home', 'End'].includes(e.key) || 'exdpmsALugGrf '.includes(e.key)
  }

  // The same keys as the terminal app. Dialogs handle their own keys.
  function onKey(e: KeyboardEvent) {
    if (app.modal || app.updateShown) return
    // ctrl+g opens or closes the assistant from anywhere, even while typing.
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'g') {
      e.preventDefault()
      toggleAssistant()
      return
    }
    // Keys typed in the assistant belong to it.
    if ((e.target as HTMLElement | null)?.closest?.('.assistant')) return
    if (!typing(e.target) && sidebarKey(e)) {
      e.preventDefault()
      return
    }
    if (e.key === 'Escape') {
      if (typing(e.target)) {
        ;(e.target as HTMLElement).blur()
      } else if (isTaskDetail()) {
        closeTaskDetail()
      } else if (app.query.search) {
        app.query.search = ''
        reload()
      } else if (isKanban()) {
        closeKanban()
      } else if (app.query.tag) {
        app.query.tag = ''
        reload()
      }
      return
    }
    if (typing(e.target) || e.ctrlKey || e.metaKey || e.altKey) return
    const onAgents = isAgents()
    const onKanban = isKanban()
    const onDetail = isTaskDetail()
    const task = onAgents ? null : selectedTask()
    const handled = (() => {
      switch (e.key) {
        case 'K':
          if (onDetail) return false
          if (!onKanban) openKanban(!isHome() && !onAgents && !app.query.tag ? app.query.projectId : 0)
          return true
        case 'j':
        case 'ArrowDown':
          if (onAgents || onDetail) return false
          if (onKanban) {
            kanbanMoveSelection(0, 1)
            return true
          }
          moveSelection(1)
          return true
        case 'k':
        case 'ArrowUp':
          if (onAgents || onDetail) return false
          if (onKanban) {
            kanbanMoveSelection(0, -1)
            return true
          }
          moveSelection(-1)
          return true
        case 'ArrowLeft':
          if (!onKanban) return false
          if (e.shiftKey) kanbanMoveCard(task, -1)
          else kanbanMoveSelection(-1, 0)
          return true
        case 'ArrowRight':
          if (!onKanban) return false
          if (e.shiftKey) kanbanMoveCard(task, 1)
          else kanbanMoveSelection(1, 0)
          return true
        case 'l':
          if (!onKanban) return false
          kanbanMoveSelection(1, 0)
          return true
        case '[':
        case '<':
          if (!onKanban) return false
          kanbanMoveCard(task, -1)
          return true
        case ']':
        case '>':
          if (!onKanban) return false
          kanbanMoveCard(task, 1)
          return true
        case 'g':
        case 'Home':
          if (onAgents || onDetail) return false
          if (onKanban) {
            const list = kanbanColumns()[app.kanbanCol]
            if (list?.length) app.selectedId = list[0].id
            return true
          }
          selectEdge(false)
          return true
        case 'G':
        case 'End':
          if (onAgents || onDetail) return false
          if (onKanban) {
            const list = kanbanColumns()[app.kanbanCol]
            if (list?.length) app.selectedId = list[list.length - 1].id
            return true
          }
          selectEdge(true)
          return true
        case '1':
        case '2':
        case '3':
        case '4':
          setView(['all', 'today', 'upcoming', 'done'][Number(e.key) - 1])
          return true
        case 'a':
          newTask()
          return true
        case 'n':
          newProject()
          return true
        case '/':
          document.getElementById('search')?.focus()
          return true
        case '#':
          app.modal = { kind: 'tag-filter' }
          return true
        case 'o': {
          if (onAgents || onDetail) return false
          const i = sorts.findIndex((s) => s.id === app.query.sort)
          app.query.sort = sorts[(i + 1) % sorts.length].id
          reload()
          return true
        }
        case 'h':
          if (onAgents || onDetail) return false
          if (onKanban) {
            kanbanMoveSelection(-1, 0)
            return true
          }
          app.query.hideDone = !app.query.hideDone
          reload()
          return true
        case 'u':
          undo()
          return true
        case 'r':
          if (!onAgents) return false
          refreshAgents()
          return true
        case 't':
          app.modal = { kind: 'report' }
          return true
        case '?':
          app.modal = { kind: 'help' }
          return true
      }
      if (!task) return false
      switch (e.key) {
        case 'e':
          editTask(task)
          return true
        case 'Enter': {
          if (onDetail) return false
          if (isHome() || onKanban) {
            const el = e.target as HTMLElement | null
            if (el?.tagName === 'BUTTON' && !el.classList.contains('task') && !el.classList.contains('kanban-card')) return false
            openTaskDetail(task)
            return true
          }
          editTask(task)
          return true
        }
        case 'x':
        case ' ':
          if (onDetail && (e.target as HTMLElement | null)?.tagName === 'BUTTON') return false
          toggleDone(task)
          return true
        case 'd':
        case 'Delete':
          confirmDelete(task)
          return true
        case 'p':
          cyclePriority(task)
          return true
        case 'm':
          moveTask(task)
          return true
        case 's':
          toggleTimer(task)
          return true
        case 'A':
          agentAction(task)
          return true
        case 'L':
          showLog(task)
          return true
        case 'c':
          focusConversation(task)
          return true
        case 'f':
          attachFiles(task)
          return true
      }
      return false
    })()
    if (handled) e.preventDefault()
  }

  $effect(() => {
    applyTheme(theme.mode)
  })
</script>

<svelte:window onkeydown={onKey} />

<div class="shell">
  <TopBar />
  <ExplorerBar />
  {#if isTaskDetail()}
    <main class="home-pane">
      <TaskDetailScreen />
    </main>
  {:else if isKanban()}
    <!-- Kanban board takes the whole window so all three columns have room. -->
    <main class="home-pane">
      <KanbanBoard />
    </main>
  {:else if isHome()}
    <!-- Home takes the whole window, without the sidebar or detail pane. -->
    <main class="home-pane">
      <Home />
    </main>
  {:else if isAgents()}
    <div class="body agents-body">
      <Sidebar />
      <main class="agents-pane">
        <Agents />
      </main>
    </div>
  {:else}
    <div class="body">
      <Sidebar />
      <main class="list-pane">
        <TaskList />
      </main>
      <Detail />
    </div>
  {/if}
  <StatusBar />
</div>

<ChatWidget />
<Modals />
<Toast />

{#if app.loadError && !app.snap}
  <div class="fatal">
    <h2>Couldn't open the task database</h2>
    <p class="muted">{app.loadError}</p>
    <button class="btn" onclick={() => reload()}>Try again</button>
  </div>
{/if}

<style>
  .shell {
    display: grid;
    grid-template-rows: auto auto minmax(0, 1fr) auto;
    grid-template-columns: minmax(0, 1fr);
    height: 100%;
  }
  .body {
    display: grid;
    grid-template-columns: clamp(200px, 19vw, 280px) minmax(0, 1fr) clamp(300px, 32vw, 460px);
    min-height: 0;
  }
  .body.agents-body {
    grid-template-columns: clamp(200px, 19vw, 280px) minmax(0, 1fr);
  }
  .home-pane {
    min-width: 0;
    background: var(--bg);
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .agents-pane {
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    border-left: 1px solid var(--border);
  }
  .list-pane {
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    border-left: 1px solid var(--border);
    border-right: 1px solid var(--border);
  }
  @media (max-width: 1000px) {
    .body {
      grid-template-columns: 200px minmax(0, 1fr) 290px;
    }
    .body.agents-body {
      grid-template-columns: 200px minmax(0, 1fr);
    }
  }
  .fatal {
    position: fixed;
    inset: 0;
    display: grid;
    place-content: center;
    gap: 8px;
    text-align: center;
    background: var(--bg);
  }
</style>
