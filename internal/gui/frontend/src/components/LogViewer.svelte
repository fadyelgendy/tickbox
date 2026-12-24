<script lang="ts">
  // The agent's log, refreshed every second while it works. It follows
  // the end unless you scroll up.
  import { onMount } from 'svelte'
  import { app, errorText } from '../lib/state.svelte'
  import { api, type AgentLog } from '../lib/api'
  import { agentStatusText } from '../lib/format'
  import Modal from './Modal.svelte'
  import LogText from './LogText.svelte'

  let { runId, title }: { runId: number; title: string } = $props()
  let log = $state<AgentLog | null>(null)
  let error = $state('')
  let pre: HTMLPreElement | undefined = $state()

  async function load() {
    try {
      const atBottom = !pre || pre.scrollHeight - pre.scrollTop - pre.clientHeight < 24
      log = await api.AgentLog(runId)
      error = ''
      if (atBottom) requestAnimationFrame(() => pre && (pre.scrollTop = pre.scrollHeight))
    } catch (err) {
      error = errorText(err)
    }
  }

  onMount(() => {
    load()
    const timer = setInterval(load, 1000)
    return () => clearInterval(timer)
  })
</script>

<Modal
  title={log ? `${log.name} log` : 'Agent log'}
  subtitle={`“${title}”${log ? ' · ' + agentStatusText(log.run.status) : ''}`}
  width={Math.min(980, window.innerWidth - 60)}
  close={() => (app.modal = null)}
>
  {#if error}
    <p class="danger-text">{error}</p>
  {:else}
    <pre bind:this={pre} class="log" tabindex="-1"><LogText {log} placeholder="Loading…" /></pre>
    {#if log?.run.workdir}<div class="where muted">Working in <span class="mono">{log.run.workdir}</span></div>{/if}
  {/if}
</Modal>

<style>
  .log {
    height: min(62vh, 640px);
    margin: 0;
    padding: 14px 16px;
    overflow: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg);
    font: 12.5px/1.55 var(--mono);
    white-space: pre-wrap;
    word-break: break-word;
    user-select: text;
    outline: none;
  }
  .where {
    margin-top: 8px;
    font-size: 12px;
  }
</style>
