<script lang="ts">
  import { app, undo } from '../lib/state.svelte'
  import Icon from './Icon.svelte'
</script>

{#if app.toast}
  {#key app.toast.id}
    <div class="toast" class:error={app.toast.error} role="status">
      <span class="text">{app.toast.text}</span>
      {#if app.toast.undo}
        <button
          class="btn small"
          onclick={() => {
            app.toast = null
            undo()
          }}><Icon name="undo" size={13} /> Undo <kbd>u</kbd></button
        >
      {/if}
      <button class="icon-btn" title="Dismiss" onclick={() => (app.toast = null)}><Icon name="x" size={14} /></button>
    </div>
  {/key}
{/if}

<style>
  .toast {
    position: fixed;
    left: 50%;
    bottom: 20px;
    z-index: 70;
    display: flex;
    align-items: center;
    gap: 10px;
    max-width: min(640px, calc(100vw - 40px));
    padding: 8px 8px 8px 16px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--raised);
    box-shadow: var(--shadow);
    transform: translateX(-50%);
    animation: rise 0.24s var(--ease-out);
  }
  .toast.error {
    border-color: color-mix(in srgb, var(--danger) 55%, transparent);
  }
  .toast.error .text {
    color: var(--danger);
  }
  .text {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  @keyframes rise {
    from {
      opacity: 0;
      transform: translate(-50%, 12px);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .toast {
      animation: none;
    }
  }
</style>
