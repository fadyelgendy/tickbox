<script lang="ts">
  // Dialog shell: a dimmed backdrop, Escape and clicks outside close it,
  // and Tab stays inside.
  import { onMount, type Snippet } from 'svelte'
  import Icon from './Icon.svelte'

  let {
    title,
    width = 520,
    close,
    children,
    footer,
    subtitle,
  }: { title: string; width?: number; close: () => void; children: Snippet; footer?: Snippet; subtitle?: string } = $props()
  let box: HTMLDivElement

  onMount(() => {
    const first = box.querySelector<HTMLElement>('[data-autofocus], input:not([type=hidden]), textarea, select, button.primary')
    first?.focus()
  })

  function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      close()
    }
    if (e.key === 'Tab') {
      if (!box.contains(document.activeElement)) {
        e.preventDefault()
        box.querySelector<HTMLElement>('input, textarea, select, button')?.focus()
        return
      }
      const items = [...box.querySelectorAll<HTMLElement>('button:not(:disabled), input:not(:disabled), textarea, select, [tabindex="0"]')].filter(
        (el) => el.offsetParent !== null,
      )
      if (!items.length) return
      const first = items[0]
      const last = items[items.length - 1]
      if (e.shiftKey && document.activeElement === first) {
        e.preventDefault()
        last.focus()
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault()
        first.focus()
      }
    }
  }
</script>

<svelte:window onkeydown={onKey} />

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="backdrop" onmousedown={(e) => e.target === e.currentTarget && close()}>
  <div class="dialog" bind:this={box} style:width="{width}px" role="dialog" aria-modal="true" aria-label={title}>
    <header>
      <div>
        <h3>{title}</h3>
        {#if subtitle}<div class="subtitle muted">{subtitle}</div>{/if}
      </div>
      <button class="icon-btn" title="Close (esc)" onclick={close}><Icon name="x" /></button>
    </header>
    <div class="content">
      {@render children()}
    </div>
    {#if footer}
      <footer>{@render footer()}</footer>
    {/if}
  </div>
</div>

<style>
  .backdrop {
    position: fixed;
    inset: 0;
    z-index: 50;
    display: grid;
    place-items: center;
    padding: 24px;
    background: rgba(5, 5, 10, 0.55);
    animation: fade 0.16s ease;
  }
  :global([data-theme='light']) .backdrop {
    background: rgba(30, 30, 50, 0.25);
  }
  .dialog {
    display: flex;
    flex-direction: column;
    max-width: 100%;
    max-height: calc(100vh - 48px);
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--raised);
    box-shadow: var(--shadow);
    animation: pop 0.2s var(--ease-out);
  }
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 14px 12px 6px 20px;
  }
  h3 {
    margin: 0;
    font-size: 16px;
    font-weight: 650;
    letter-spacing: -0.01em;
    color: var(--bright);
  }
  .subtitle {
    margin-top: 2px;
    font-size: 12.5px;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .content {
    min-height: 0;
    overflow-y: auto;
    padding: 8px 20px 18px;
  }
  footer {
    display: flex;
    align-items: center;
    justify-content: flex-end;
    gap: 8px;
    padding: 12px 20px;
    border-top: 1px solid var(--border);
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
  @keyframes pop {
    from {
      opacity: 0;
      transform: scale(0.97);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .dialog {
      animation: fade 0.16s ease;
    }
  }
</style>
