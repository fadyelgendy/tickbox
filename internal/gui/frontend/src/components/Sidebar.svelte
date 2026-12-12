<script lang="ts">
  import {
    app,
    selectProject,
    filterTag,
    newProject,
    renameProject,
    confirmDeleteProject,
    renameTag,
    confirmDeleteTag,
    isHome,
    goHome,
    isAgents,
    openAgents,
    isKanban,
    openKanban,
  } from '../lib/state.svelte'
  import type { Project, Tag } from '../lib/api'
  import Icon from './Icon.svelte'
  import Menu, { type MenuItem } from './Menu.svelte'

  let menu = $state<{ x: number; y: number; items: MenuItem[] } | null>(null)
  const agentsTotal = $derived(app.snap?.agents.length ?? 0)
  const agentsInstalled = $derived(app.snap?.agents.filter((a) => a.installed).length ?? 0)

  // The tag list starts collapsed; the choice is remembered across launches.
  let showTags = $state(localStorage.getItem('tickbox-show-tags') === 'on')
  function toggleTags() {
    showTags = !showTags
    localStorage.setItem('tickbox-show-tags', showTags ? 'on' : 'off')
  }
  // While collapsed, an active tag filter stays visible so it can be seen and cleared.
  const visibleTags = $derived(
    showTags ? (app.snap?.tags ?? []) : (app.snap?.tags ?? []).filter((t) => t.name === app.query.tag),
  )

  function projectMenu(p: Project): MenuItem[] {
    return [
      { label: 'Agent settings…', icon: 'bot', run: () => (app.modal = { kind: 'settings', project: p }) },
      { label: 'Rename…', icon: 'rename', run: () => renameProject(p) },
      { label: 'Delete project', icon: 'trash', danger: true, run: () => confirmDeleteProject(p) },
    ]
  }

  function tagMenu(t: Tag): MenuItem[] {
    return [
      { label: app.query.tag === t.name ? 'Clear filter' : 'Filter by tag', icon: 'hash', run: () => filterTag(t) },
      { label: 'Rename…', icon: 'rename', run: () => renameTag(t) },
      { label: 'Delete tag', icon: 'trash', danger: true, run: () => confirmDeleteTag(t) },
    ]
  }

  function open(e: MouseEvent, items: MenuItem[]) {
    e.preventDefault()
    e.stopPropagation()
    const target = e.currentTarget as HTMLElement
    if (e.type === 'contextmenu') {
      menu = { x: e.clientX, y: e.clientY, items }
    } else {
      const r = target.getBoundingClientRect()
      menu = { x: r.left, y: r.bottom + 4, items }
    }
  }
</script>

<aside class="sidebar">
  <ul class="home">
    <li>
      <div
        class="row"
        class:on={isHome()}
        role="button"
        tabindex="0"
        onclick={goHome}
        onkeydown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            goHome()
            e.preventDefault()
          }
        }}
      >
        <span class="ico"><Icon name="home" size={15} /></span>
        <span class="name">Home</span>
        {#if app.snap?.active.length}<span class="n running" title="{app.snap.active.length} running">{app.snap.active.length}</span>{/if}
      </div>
    </li>
    <li>
      <div
        class="row"
        class:on={isKanban()}
        role="button"
        tabindex="0"
        onclick={() => openKanban()}
        onkeydown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            openKanban()
            e.preventDefault()
          }
        }}
      >
        <span class="ico"><Icon name="kanban" size={15} /></span>
        <span class="name">Kanban board</span>
        {#if app.snap?.stats.open}<span class="n" title="{app.snap.stats.open} open tasks">{app.snap.stats.open}</span>{/if}
      </div>
    </li>
    <li>
      <div
        class="row"
        class:on={isAgents()}
        role="button"
        tabindex="0"
        onclick={openAgents}
        onkeydown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            openAgents()
            e.preventDefault()
          }
        }}
      >
        <span class="ico"><Icon name="bot" size={15} /></span>
        <span class="name">Agents</span>
        {#if agentsTotal > 0}
          <span class="n" title="{agentsInstalled} of {agentsTotal} installed">{agentsInstalled}/{agentsTotal}</span>
        {/if}
      </div>
    </li>
  </ul>

  <hr class="sep" />

  <div class="section-head">
    <span class="label">Projects</span>
    <button class="icon-btn" title="New project (n)" onclick={newProject}><Icon name="plus" size={15} /></button>
  </div>
  <ul>
    {#each app.snap?.projects ?? [] as p (p.id)}
      <li>
        <div
          class="row"
          class:on={!isAgents() && !app.query.tag && app.query.projectId === p.id}
          role="button"
          tabindex="0"
          onclick={() => selectProject(p.id)}
          oncontextmenu={(e) => open(e, projectMenu(p))}
          onkeydown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') selectProject(p.id)
            else if (e.key === 'e') app.modal = { kind: 'settings', project: p }
            else if (e.key === 'r') renameProject(p)
            else if (e.key === 'd') confirmDeleteProject(p)
            else return
            e.preventDefault()
          }}
        >
          <span class="ico"><Icon name="folder" size={15} /></span>
          <span class="name">{p.name}</span>
          {#if p.source_path}<span class="agent-dot" title="Agents work in {p.source_path}"><Icon name="bot" size={12} /></span>{/if}
          <span class="n">{p.open_count || ''}</span>
          <button class="icon-btn more" title="Project actions" onclick={(e) => open(e, projectMenu(p))}>
            <Icon name="more" size={15} />
          </button>
        </div>
      </li>
    {:else}
      <li><p class="empty">No projects yet. Press <kbd>n</kbd> to add one.</p></li>
    {/each}
  </ul>

  <hr class="sep" />

  <div class="section-head">
    <button class="label toggle" aria-expanded={showTags} title={showTags ? 'Hide tags' : 'Show tags'} onclick={toggleTags}>
      <span class="chev" class:open={showTags}><Icon name="chevron-right" size={12} /></span>
      Tags
      {#if !showTags && app.snap?.tags.length}<span class="count">{app.snap.tags.length}</span>{/if}
    </button>
    {#if app.query.tag}
      <button class="btn ghost small" onclick={() => filterTag(null)}>Clear</button>
    {/if}
  </div>
  {#if visibleTags.length}
    <ul>
      {#each visibleTags as t (t.id)}
        <li>
          <div
            class="row"
            class:on={!isAgents() && app.query.tag === t.name}
            role="button"
            tabindex="0"
            onclick={() => filterTag(t)}
            oncontextmenu={(e) => open(e, tagMenu(t))}
            onkeydown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') filterTag(t)
              else if (e.key === 'r') renameTag(t)
              else if (e.key === 'd') confirmDeleteTag(t)
              else return
              e.preventDefault()
            }}
          >
            <span class="ico tag-ico" style:--tag={t.color} style:color={t.color}><Icon name="hash" size={14} /></span>
            <span class="name">{t.name}</span>
            <button class="icon-btn more" title="Tag actions" onclick={(e) => open(e, tagMenu(t))}>
              <Icon name="more" size={15} />
            </button>
          </div>
        </li>
      {/each}
    </ul>
  {:else if showTags}
    <p class="empty">Tags you add to tasks (#work) show up here.</p>
  {/if}

  <div class="spacer" aria-hidden="true"></div>
  {#if app.snap}
    <hr class="sep foot-sep" />
    <div class="foot muted">
      {app.snap.stats.total} tasks · {app.snap.stats.overdue} overdue · {app.snap.stats.done} done
    </div>
  {/if}
</aside>

{#if menu}
  <Menu {...menu} close={() => (menu = null)} />
{/if}

<style>
  .sidebar {
    display: flex;
    flex-direction: column;
    min-height: 0;
    overflow-y: auto;
    padding: 12px 8px 0;
    background: var(--surface);
  }
  .section-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    height: 30px;
    padding: 0 6px 0 10px;
  }
  .section-head .label {
    margin: 0;
  }
  .toggle {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    color: inherit;
    letter-spacing: inherit;
    text-transform: inherit;
    cursor: pointer;
  }
  .toggle:hover {
    color: var(--text);
  }
  .chev {
    display: inline-flex;
    transition: transform 0.15s ease;
  }
  .chev.open {
    transform: rotate(90deg);
  }
  .count {
    margin-left: 2px;
    font-weight: 400;
  }
  .sep {
    flex: none;
    align-self: stretch;
    border: 0;
    border-top: 1px solid var(--border);
    margin: 12px 6px 10px;
  }
  .spacer {
    flex: 1;
    min-height: 12px;
  }
  .foot-sep {
    margin: 0 6px;
  }
  .n.running {
    color: var(--accent);
    font-weight: 600;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .row {
    position: relative;
    display: flex;
    align-items: center;
    gap: 9px;
    height: 34px;
    padding: 0 4px 0 10px;
    border-radius: 7px;
    cursor: pointer;
    color: var(--text);
  }
  .row:hover {
    background: var(--hover);
  }
  .row.on {
    background: var(--selected);
    color: var(--bright);
  }
  .row.on .ico {
    color: var(--accent);
  }
  .ico {
    display: grid;
    color: var(--muted);
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .n {
    min-width: 18px;
    text-align: right;
    font-size: 12px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .agent-dot {
    display: grid;
    color: var(--info);
    opacity: 0.8;
  }
  .n {
    padding-right: 6px;
  }
  .more {
    position: absolute;
    right: 4px;
    width: 26px;
    height: 26px;
    opacity: 0;
    background: inherit;
  }
  .row:hover .more,
  .row:focus-within .more {
    opacity: 1;
    background: var(--hover);
  }
  .row.on:hover .more {
    background: var(--selected);
  }
  .empty {
    margin: 4px 10px;
    font-size: 12.5px;
    color: var(--faint);
  }
  .foot {
    line-height: 1.6;
    padding: 12px 10px 14px;
    font-size: 12px;
  }
</style>
