<script lang="ts">
  // The bar over the canvas: a way up, and the path to what is open.
  import {
    app,
    currentProject,
    goHome,
    openKanban,
    openAgents,
    selectProject,
    closeTaskDetail,
    isHome,
    isTaskDetail,
  } from '../lib/state.svelte'
  import Icon from './Icon.svelte'

  type Crumb = { label: string; icon: string; open: () => void }

  const crumbs = $derived.by(() => {
    const list: Crumb[] = [{ label: 'TickBox', icon: 'home', open: goHome }]
    if (app.kanbanOpen) {
      list.push({ label: 'Kanban board', icon: 'kanban', open: () => openKanban() })
      const p = currentProject()
      if (p) list.push({ label: p.name, icon: 'folder', open: () => openKanban(p.id) })
    } else if (app.agentsOpen) {
      list.push({ label: 'Agents', icon: 'bot', open: openAgents })
    } else if (app.query.tag) {
      list.push({ label: app.query.tag, icon: 'hash', open: closeTaskDetail })
    } else if (app.query.projectId) {
      const p = currentProject()
      if (p) list.push({ label: p.name, icon: 'folder', open: () => selectProject(p.id) })
    }
    if (isTaskDetail() && app.detailTask) {
      list.push({ label: app.detailTask.title, icon: 'check', open: () => {} })
    }
    return list
  })

  function up() {
    crumbs[crumbs.length - 2]?.open()
  }
</script>

<nav class="explorer" aria-label="Location">
  <button class="up" title="Up one level" disabled={isHome() || crumbs.length < 2} onclick={up}><Icon name="arrow-up" size={14} /></button>
  <ol>
    {#each crumbs as c, i}
      <li>
        {#if i > 0}<span class="sep"><Icon name="chevron-right" size={11} /></span>{/if}
        {#if i === crumbs.length - 1}
          <span class="crumb here" aria-current="location"><Icon name={c.icon} size={13} /><span>{c.label}</span></span>
        {:else}
          <button class="crumb" onclick={c.open}><Icon name={c.icon} size={13} /><span>{c.label}</span></button>
        {/if}
      </li>
    {/each}
  </ol>
</nav>

<style>
  .explorer {
    display: flex;
    align-items: center;
    gap: 6px;
    height: 27px;
    min-width: 0;
    padding: 0 6px;
    border-bottom: 1px solid var(--border);
    background: var(--surface);
    font-size: 12px;
  }
  .up {
    display: grid;
    place-items: center;
    flex: none;
    width: 24px;
    height: 21px;
    padding: 0;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--accent);
    cursor: pointer;
  }
  .up:hover {
    background: var(--hover);
  }
  .up:disabled {
    color: var(--faint);
    opacity: 0.5;
    pointer-events: none;
  }
  ol {
    flex: 1;
    display: flex;
    align-items: center;
    min-width: 0;
    height: 21px;
    margin: 0;
    padding: 0 4px;
    border: 1px solid var(--border);
    background: var(--bg);
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    flex: none;
    min-width: 0;
  }
  li:last-child {
    flex: 0 1 auto;
  }
  .sep {
    display: grid;
    color: var(--muted);
  }
  .crumb {
    display: flex;
    align-items: center;
    gap: 5px;
    min-width: 0;
    height: 19px;
    padding: 0 5px;
    border: 0;
    background: transparent;
    color: var(--text);
  }
  .crumb :global(svg) {
    flex: none;
    color: var(--muted);
  }
  .crumb span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  button.crumb {
    cursor: pointer;
  }
  button.crumb:hover {
    background: var(--hover);
  }
  .here {
    font-weight: 600;
  }
</style>
