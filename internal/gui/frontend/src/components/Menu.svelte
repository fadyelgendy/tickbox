<script lang="ts" module>
  export type MenuItem = { label: string; icon?: string; danger?: boolean; disabled?: boolean; hint?: string; separated?: boolean; stay?: boolean; run: () => void }
</script>

<script lang="ts">
  // A small popup menu anchored to a point (a ⋯ button or a right-click).
  // With end, x is its right edge. Items can show a hint (a key or the current
  // value), start a new group (separated), or keep the menu open (stay).
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'

  let { x, y, items, end = false, close }: { x: number; y: number; items: MenuItem[]; end?: boolean; close: () => void } = $props()
  let el: HTMLDivElement

  let left = $state(0)
  let top = $state(0)

  onMount(() => {
    // Not getBoundingClientRect: the opening animation scales the menu.
    const width = el.offsetWidth
    left = Math.max(8, Math.min(end ? x - width : x, window.innerWidth - width - 8))
    top = Math.max(8, Math.min(y, window.innerHeight - el.offsetHeight - 8))
    el.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus()
    const away = (e: MouseEvent) => {
      if (!el.contains(e.target as Node)) close()
    }
    const key = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.stopPropagation()
        close()
      }
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault()
        const buttons = [...el.querySelectorAll<HTMLButtonElement>('button:not(:disabled)')]
        const i = buttons.indexOf(document.activeElement as HTMLButtonElement)
        buttons[(i + (e.key === 'ArrowDown' ? 1 : buttons.length - 1)) % buttons.length]?.focus()
      }
    }
    setTimeout(() => window.addEventListener('mousedown', away))
    window.addEventListener('keydown', key, true)
    window.addEventListener('blur', close)
    return () => {
      window.removeEventListener('mousedown', away)
      window.removeEventListener('keydown', key, true)
      window.removeEventListener('blur', close)
    }
  })
</script>

<div class="menu" class:end bind:this={el} style:left="{left || x}px" style:top="{top || y}px" role="menu">
  {#each items as item}
    <button
      role="menuitem"
      class:danger={item.danger}
      class:separated={item.separated}
      disabled={item.disabled}
      onclick={() => {
        if (!item.stay) close()
        item.run()
      }}
    >
      {#if item.icon}<Icon name={item.icon} size={14} />{/if}
      <span class="label-text">{item.label}</span>
      {#if item.hint}<span class="hint">{item.hint}</span>{/if}
    </button>
  {/each}
</div>

<style>
  .menu {
    position: fixed;
    z-index: 60;
    min-width: 190px;
    padding: 4px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--raised);
    box-shadow: var(--shadow);
    transform-origin: top left;
    animation: open 0.14s var(--ease-out);
  }
  .menu.end {
    transform-origin: top right;
  }
  @keyframes open {
    from {
      opacity: 0;
      transform: scale(0.97);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .menu {
      animation: none;
    }
  }
  .label-text {
    flex: 1;
  }
  .hint {
    color: var(--faint);
    font-size: 12px;
  }
  button.separated {
    position: relative;
    margin-top: 9px;
  }
  button.separated::before {
    content: '';
    position: absolute;
    top: -5px;
    left: 6px;
    right: 6px;
    border-top: 1px solid var(--border);
  }
  button {
    display: flex;
    align-items: center;
    gap: 9px;
    width: 100%;
    height: 30px;
    padding: 0 10px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    text-align: left;
    cursor: pointer;
    color: var(--text);
  }
  button :global(svg) {
    color: var(--muted);
  }
  button:hover,
  button:focus {
    background: var(--hover);
    outline: none;
  }
  button.danger,
  button.danger :global(svg) {
    color: var(--danger);
  }
  button:disabled {
    opacity: 0.4;
  }
</style>
