<script lang="ts">
  import { app } from '../lib/state.svelte'
  import Modal from './Modal.svelte'

  let { title, text, confirm, run }: { title: string; text: string; confirm: string; run: () => Promise<void> } = $props()
  let busy = $state(false)

  async function go() {
    busy = true
    app.modal = null
    await run()
  }
</script>

<Modal {title} width={420} close={() => (app.modal = null)}>
  <p class="text">{text}</p>
  {#snippet footer()}
    <button class="btn" onclick={() => (app.modal = null)}>Cancel</button>
    <button class="btn danger" data-autofocus disabled={busy} onclick={go}>{confirm}</button>
  {/snippet}
</Modal>

<style>
  .text {
    margin: 0;
    color: var(--text);
    word-break: break-word;
  }
</style>
