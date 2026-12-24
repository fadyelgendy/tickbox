<script lang="ts" module>
  export type MenuItem = { label: string; icon?: string; danger?: boolean; disabled?: boolean; run: () => void }
</script>

<script lang="ts">
  // A small popup menu anchored to a point (a ⋯ button or a right-click).
  import { onMount } from 'svelte'
  import Icon from './Icon.svelte'

  let { x, y, items, close }: { x: number; y: number; items: MenuItem[]; close: () => void } = $props()
  let el: HTMLDivElement

  let left = $state(0)
  let top = $state(0)

  onMount(() => {
    const r = el.getBoundingClientRect()
    left = Math.min(x, window.innerWidth - r.width - 8)
    top = Math.min(y, window.innerHeight - r.height - 8)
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

<div class="menu" bind:this={el} style:left="{left || x}px" style:top="{top || y}px" role="menu">
  {#each items as item}
    <button
      role="menuitem"
      class:danger={item.danger}
      disabled={item.disabled}
      onclick={() => {
        close()
        item.run()
      }}
    >
      {#if item.icon}<Icon name={item.icon} size={14} />{/if}
      {item.label}
    </button>
  {/each}
</div>

<style>
  .menu {
    position: fixed;
    z-index: 60;
    min-width: 190px;
    padding: 3px;
    border: 1px solid var(--border-strong);
    border-radius: var(--radius);
    background: var(--raised);
    box-shadow: var(--shadow);
  }
  button {
    display: flex;
    align-items: center;
    gap: 9px;
    width: 100%;
    height: 26px;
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
