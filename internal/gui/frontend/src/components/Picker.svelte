<script lang="ts" generics="T">
  // A filterable list: type to narrow it, ↑/↓ to choose, Enter to pick.
  import Modal from './Modal.svelte'
  import type { Snippet } from 'svelte'

  let {
    title,
    subtitle,
    items,
    label,
    disabled = () => false,
    pick,
    close,
    row,
    note,
    placeholder = 'Type to filter…',
  }: {
    title: string
    subtitle?: string
    items: T[]
    label: (item: T) => string
    disabled?: (item: T) => boolean
    pick: (item: T) => void
    close: () => void
    row?: Snippet<[T]>
    note?: Snippet // shown under the list
    placeholder?: string
  } = $props()

  let filter = $state('')
  let cursor = $state(0)
  const shown = $derived(items.filter((i) => label(i).toLowerCase().includes(filter.trim().toLowerCase())))

  $effect(() => {
    void filter
    cursor = Math.max(0, shown.findIndex((i) => !disabled(i)))
  })

  function step(delta: number) {
    for (let n = 1; n <= shown.length; n++) {
      const i = (cursor + delta * n + shown.length * n) % shown.length
      if (!disabled(shown[i])) {
        cursor = i
        return
      }
    }
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      step(1)
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      step(-1)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      const item = shown[cursor]
      if (item && !disabled(item)) pick(item)
    }
  }
</script>

<Modal {title} {subtitle} width={420} {close}>
  <input class="input" bind:value={filter} {placeholder} onkeydown={onKey} data-autofocus autocomplete="off" />
  <ul>
    {#each shown as item, i}
      <li>
        <button class:on={i === cursor} disabled={disabled(item)} onmouseenter={() => !disabled(item) && (cursor = i)} onclick={() => pick(item)}>
          {#if row}{@render row(item)}{:else}{label(item)}{/if}
        </button>
      </li>
    {:else}
      <li class="none muted">Nothing matches.</li>
    {/each}
  </ul>
  {#if note}<div class="note">{@render note()}</div>{/if}
</Modal>

<style>
  .note {
    margin-top: 12px;
  }
  ul {
    list-style: none;
    margin: 10px 0 0;
    padding: 0;
    max-height: 320px;
    overflow-y: auto;
  }
  button {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    min-height: 36px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    text-align: left;
    cursor: pointer;
  }
  button.on {
    background: var(--selected);
    color: var(--bright);
  }
  button:disabled {
    opacity: 0.45;
    cursor: not-allowed;
  }
  .none {
    padding: 10px 12px;
  }
</style>
