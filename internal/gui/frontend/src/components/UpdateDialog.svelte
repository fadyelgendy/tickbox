<script lang="ts">
  // Offers a newer release: install it in place, then restart into it.
  import { app, toast, errorText } from '../lib/state.svelte'
  import { Browser } from '@wailsio/runtime'
  import { api, type UpdateInfo } from '../lib/api'
  import Modal from './Modal.svelte'
  import Icon from './Icon.svelte'

  let { info }: { info: UpdateInfo } = $props()
  let phase = $state<'offer' | 'installing' | 'installed'>('offer')
  let error = $state('')

  const close = () => (app.updateShown = false)

  async function install() {
    phase = 'installing'
    error = ''
    try {
      toast(await api.InstallUpdate())
      phase = 'installed'
    } catch (err) {
      error = errorText(err)
      phase = 'offer'
    }
  }

  async function restart() {
    try {
      await api.RestartApp()
    } catch (err) {
      error = errorText(err)
    }
  }

  async function skip() {
    try {
      await api.SkipUpdate(info.version)
    } catch {
      // Not remembered; it's offered again next time.
    }
    app.update = null
    close()
  }
</script>

<Modal title="Update available" subtitle="TickBox v{info.version} is out. You have v{info.current}." width={520} {close}>
  <div class="body">
    {#if phase === 'installed'}
      <p class="done"><Icon name="check" size={15} /> v{info.version} is installed. Restart TickBox to use it.</p>
    {:else if info.notes}
      <pre class="notes">{info.notes}</pre>
    {:else}
      <p class="muted">Install it now; TickBox restarts into the new version.</p>
    {/if}
    {#if info.url}
      <button class="link" onclick={() => Browser.OpenURL(info.url)}><Icon name="external" size={13} /> Release page on GitHub</button>
    {/if}
    {#if error}<div class="error">{error}</div>{/if}
  </div>
  {#snippet footer()}
    {#if phase === 'installed'}
      <button class="btn" onclick={close}>Later</button>
      <button class="btn primary" onclick={restart} data-autofocus>Restart now</button>
    {:else}
      <button class="btn" disabled={phase === 'installing'} onclick={skip}>Skip this version</button>
      <button class="btn" disabled={phase === 'installing'} onclick={close}>Later</button>
      <button class="btn primary" disabled={phase === 'installing'} onclick={install}>
        <Icon name="download" size={14} />
        {phase === 'installing' ? 'Updating…' : 'Update now'}
      </button>
    {/if}
  {/snippet}
</Modal>

<style>
  .body {
    display: grid;
    gap: 12px;
  }
  .notes {
    max-height: 260px;
    overflow: auto;
    margin: 0;
    padding: 10px 12px;
    border-radius: var(--radius-sm);
    background: var(--raised);
    color: var(--text);
    font: inherit;
    font-size: 13px;
    white-space: pre-wrap;
  }
  .done {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
  }
  .link {
    justify-self: start;
    padding: 0;
    border: 0;
    background: none;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 13px;
    color: var(--accent);
  }
  .error {
    padding: 8px 12px;
    border-radius: var(--radius-sm);
    background: var(--danger-soft);
    color: var(--danger);
  }
</style>
