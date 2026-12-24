<script lang="ts">
  // Picks the agent skills (like "frontend-engineer") the agent working on
  // a task should use. Chips show the picked skills; typing filters the
  // installed ones: ↑/↓ choose, enter adds, backspace on an empty box
  // removes the last one.
  import { api } from '../lib/api'
  import type { Skill } from '../../bindings/github.com/fadyelgendy/tickbox/internal/agent/models'

  let {
    value = $bindable([]),
    projectId,
    id = 'task-skills',
  }: { value?: string[]; projectId: number; id?: string } = $props()

  let available = $state<Skill[]>([])
  let loaded = $state(false)
  let query = $state('')
  let focused = $state(false)
  let dismissed = $state(false)
  let active = $state(0)
  let input: HTMLInputElement | undefined = $state()

  $effect(() => {
    const pid = projectId
    api
      .Skills(pid)
      .then((list) => {
        if (pid === projectId) available = list ?? []
      })
      .catch(() => (available = []))
      .finally(() => (loaded = true))
  })

  const picked = $derived(new Set((value ?? []).map((v) => v.toLowerCase())))
  const suggestions = $derived.by(() => {
    const q = query.trim().replace(/^[/$]/, '').toLowerCase()
    return available
      .filter((s) => !picked.has(s.name.toLowerCase()))
      .filter((s) => !q || s.name.toLowerCase().includes(q) || (s.description ?? '').toLowerCase().includes(q))
      .sort((a, b) => Number(!a.name.toLowerCase().startsWith(q)) - Number(!b.name.toLowerCase().startsWith(q)))
  })
  const open = $derived(focused && !dismissed && suggestions.length > 0)
  $effect(() => {
    void query
    active = 0
    dismissed = false
  })

  function find(name: string): Skill | undefined {
    return available.find((s) => s.name.toLowerCase() === name.toLowerCase())
  }

  function add(name: string) {
    name = name.trim().replace(/^[/$]+/, '').trim()
    if (!name || picked.has(name.toLowerCase())) {
      query = ''
      return
    }
    value = [...(value ?? []), find(name)?.name ?? name]
    query = ''
    input?.focus()
  }

  function remove(name: string) {
    value = (value ?? []).filter((v) => v !== name)
    input?.focus()
  }

  function onKey(e: KeyboardEvent) {
    const n = suggestions.length
    if (e.key === 'ArrowDown' && open) {
      e.preventDefault()
      active = (active + 1) % n
    } else if (e.key === 'ArrowUp' && open) {
      e.preventDefault()
      active = active <= 0 ? n - 1 : active - 1
    } else if (e.key === 'Enter' && !e.ctrlKey && !e.metaKey && (open || query.trim())) {
      e.preventDefault()
      e.stopPropagation()
      add(open ? suggestions[Math.min(active, n - 1)].name : query)
    } else if (e.key === 'Backspace' && !query && value?.length) {
      e.preventDefault()
      value = value.slice(0, -1)
    } else if (e.key === 'Escape' && open) {
      e.stopPropagation()
      dismissed = true
    }
  }
</script>

<div class="skills">
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  <div class="box input" class:focused onclick={() => input?.focus()}>
    {#each value ?? [] as name (name)}
      {@const skill = find(name)}
      <span class="chip" class:missing={loaded && !skill} title={skill ? skill.description || skill.path : 'Not found among installed skills'}>
        {name}
        <button tabindex="-1" aria-label={`Remove ${name}`} onclick={(e) => (e.stopPropagation(), remove(name))}>×</button>
      </span>
    {/each}
    <input
      {id}
      bind:this={input}
      bind:value={query}
      placeholder={value?.length ? '' : available.length ? 'Pick skills the agent should use…' : loaded ? 'No skills installed; type a name' : 'Loading skills…'}
      autocomplete="off"
      role="combobox"
      aria-expanded={open}
      aria-controls={`${id}-list`}
      onfocus={() => (focused = true)}
      onblur={() => {
        focused = false
        if (query.trim()) add(query)
      }}
      onkeydown={onKey}
    />
  </div>
  {#if open}
    <ul class="pop" id={`${id}-list`} role="listbox">
      {#each suggestions as s, i (s.name)}
        <li role="option" aria-selected={i === active}>
          <button
            class:active={i === active}
            tabindex="-1"
            onmousedown={(e) => {
              e.preventDefault()
              add(s.name)
            }}
            onmouseenter={() => (active = i)}
          >
            <span class="name">{s.name}{#if s.scope === 'project'}<span class="scope">project</span>{/if}</span>
            {#if s.description}<span class="desc">{s.description}</span>{/if}
          </button>
        </li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .skills {
    position: relative;
  }
  .box {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 5px;
    height: auto;
    min-height: 36px;
    padding-top: 4px;
    padding-bottom: 4px;
    cursor: text;
  }
  .box input {
    flex: 1;
    min-width: 80px;
    border: 0;
    outline: 0;
    background: none;
    color: inherit;
    font: inherit;
    padding: 2px 0;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    padding: 1px 4px 1px 8px;
    border-radius: var(--radius-sm);
    background: var(--accent-soft, var(--surface));
    color: var(--accent);
    font-size: 12px;
    font-weight: 600;
  }
  .chip.missing {
    color: var(--medium);
  }
  .chip button {
    border: 0;
    background: none;
    color: inherit;
    cursor: pointer;
    padding: 0 3px;
    font-size: 14px;
    line-height: 1;
    opacity: 0.7;
  }
  .chip button:hover {
    opacity: 1;
  }
  .pop {
    position: absolute;
    z-index: 50;
    top: calc(100% + 4px);
    left: 0;
    right: 0;
    max-height: 220px;
    overflow-y: auto;
    margin: 0;
    padding: 4px;
    list-style: none;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--raised);
    box-shadow: 0 8px 24px rgb(0 0 0 / 0.25);
  }
  .pop button {
    display: flex;
    flex-direction: column;
    gap: 1px;
    width: 100%;
    padding: 5px 8px;
    border: 0;
    border-radius: var(--radius-sm);
    background: none;
    color: inherit;
    text-align: left;
    cursor: pointer;
  }
  .pop button.active {
    background: var(--surface);
  }
  .name {
    font-weight: 600;
  }
  .scope {
    margin-left: 6px;
    font-size: 11px;
    font-weight: 400;
    color: var(--muted);
  }
  .desc {
    font-size: 12px;
    color: var(--muted);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
</style>
