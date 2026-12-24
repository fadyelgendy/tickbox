<script lang="ts">
  // The assistant: a chat with an AI agent outside of any task, in a panel
  // that floats over every screen. ctrl+g (or the top bar's button) opens
  // and closes it; esc closes it. It stays mounted while closed, so a reply
  // keeps arriving and the top bar can show that the agent is replying.
  import { untrack } from 'svelte'
  import { app } from '../lib/state.svelte'
  import Conversation from './Conversation.svelte'
  import Icon from './Icon.svelte'

  let pending = $state(false)
  let panel: HTMLElement | undefined = $state()
  // Where the panel grows from: the top bar's Ask AI button.
  let origin = $state('calc(100% - 280px) 0')
  // Focus goes back where it was when the panel closes.
  let returnFocus: HTMLElement | null = null

  $effect(() => {
    if (app.assistantOpen) {
      untrack(() => {
        const active = document.activeElement as HTMLElement | null
        returnFocus = active && !active.closest('.assistant') ? active : null
        const btn = document.querySelector<HTMLElement>('.assistant-btn')
        if (btn && panel) {
          const b = btn.getBoundingClientRect()
          const p = panel.getBoundingClientRect()
          origin = `${Math.round(b.left + b.width / 2 - p.left)}px 0`
        }
      })
    } else {
      untrack(() => {
        if (panel?.contains(document.activeElement)) (document.activeElement as HTMLElement).blur()
        if (returnFocus?.isConnected) returnFocus.focus()
        returnFocus = null
      })
    }
  })

  $effect(() => {
    app.assistantPending = pending
  })

  function close() {
    app.assistantOpen = false
  }

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && !e.isComposing) {
      e.preventDefault()
      e.stopPropagation()
      close()
    }
  }
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<section
  class="assistant"
  class:open={app.assistantOpen}
  class:animate={app.assistantAnimate}
  bind:this={panel}
  style:transform-origin={origin}
  aria-label="Assistant"
  aria-hidden={!app.assistantOpen}
  inert={!app.assistantOpen}
  onkeydown={onKeydown}
>
  <Conversation task={null} hasSource={true} focusSeq={app.assistantFocus} bind:pending>
    {#snippet actions()}
      <button class="icon-btn close" onclick={close} title="Close (Esc · Ctrl+G)" aria-label="Close the assistant">
        <Icon name="x" size={14} />
      </button>
    {/snippet}
  </Conversation>
</section>

<style>
  .assistant {
    --ease-out: cubic-bezier(0.23, 1, 0.32, 1);
    position: fixed;
    top: 38px;
    right: 14px;
    z-index: 40; /* over every screen, under dialogs (50) and toasts */
    display: flex;
    flex-direction: column;
    width: min(440px, calc(100vw - 28px));
    height: min(640px, calc(100vh - 68px));
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--raised);
    box-shadow: var(--shadow);
    overflow: hidden;
    /* Grows from the top bar's button (transform-origin set inline). */
    visibility: hidden;
    opacity: 0;
    transform: scale(0.97);
  }
  .assistant.open {
    visibility: visible;
    opacity: 1;
    transform: none;
  }
  /* Opened with the mouse it grows in; from the keyboard it just appears
     (a shortcut used often shouldn't wait on motion). Closing never animates. */
  .assistant.open.animate {
    transition:
      opacity 180ms var(--ease-out),
      transform 180ms var(--ease-out);
  }
  .assistant :global(.convo-bar) {
    padding-right: 10px;
  }
  .assistant :global(pre) {
    tab-size: 4;
  }
  .close {
    margin-left: 2px;
  }
  @media (prefers-reduced-motion: reduce) {
    .assistant {
      transform: none;
    }
    .assistant.open.animate {
      transition: opacity 140ms ease;
    }
  }
</style>
