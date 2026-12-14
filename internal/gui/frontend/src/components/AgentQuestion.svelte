<script lang="ts">
  // The question an agent is waiting on: pick a choice, allow or deny an
  // action, or answer in your own words. The agent carries on once you do.
  import { app, answerQuestion } from '../lib/state.svelte'
  import type { AgentQuestion } from '../lib/api'
  import Icon from './Icon.svelte'

  let { question, compact = false }: { question: AgentQuestion; compact?: boolean } = $props()

  let text = $state('')
  let sending = $state(false)
  const approval = $derived(question.kind === 'approval')
  const agentName = $derived(
    question.agent ? (app.snap?.agents.find((a) => a.id === question.agent)?.name ?? question.agent) : 'The agent',
  )

  async function send(answer: string) {
    if (sending || !answer.trim()) return
    sending = true
    try {
      await answerQuestion(question.id, answer)
      text = ''
    } finally {
      sending = false
    }
  }

  function onKey(e: KeyboardEvent) {
    e.stopPropagation()
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault()
      send(text)
    }
  }
</script>

<div class="question" class:compact role="group" aria-label="{agentName} needs you">
  <div class="q-head">
    <span class="q-icon"><Icon name="alert" size={14} /></span>
    <span class="q-title">{agentName} needs your {approval ? 'approval' : 'answer'}</span>
  </div>
  <p class="q-text">{question.question}</p>
  {#if question.detail}
    <pre class="q-detail">{question.detail}</pre>
  {/if}
  {#if approval}
    <div class="q-choices">
      <button class="btn small primary" disabled={sending} onclick={() => send('Allow')}>Allow</button>
      <button class="btn small danger" disabled={sending} onclick={() => send('Deny')}>Deny</button>
    </div>
  {:else}
    {#if question.options?.length}
      <div class="q-choices">
        {#each question.options as option, i (i)}
          <button class="btn small" disabled={sending} onclick={() => send(option)}>{option}</button>
        {/each}
      </div>
    {/if}
    {#if question.allow_text}
      <div class="q-input">
        <textarea
          rows="2"
          bind:value={text}
          onkeydown={onKey}
          placeholder={question.options?.length ? 'Or type your own answer…' : 'Type your answer…'}
          disabled={sending}
        ></textarea>
        <button class="btn small primary" disabled={sending || !text.trim()} onclick={() => send(text)} title="Send (Enter)">
          <Icon name="play" size={12} /> Send
        </button>
      </div>
    {/if}
  {/if}
</div>

<style>
  .question {
    border: 1px solid var(--medium);
    background: color-mix(in srgb, var(--medium) 9%, transparent);
    border-radius: var(--radius);
    padding: 12px 14px;
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  .question.compact {
    padding: 10px 12px;
  }
  .q-head {
    display: flex;
    align-items: center;
    gap: 6px;
    color: var(--medium);
    font-weight: 600;
    font-size: 12px;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }
  .q-icon {
    display: inline-flex;
  }
  .q-text {
    margin: 0;
    color: var(--bright);
    white-space: pre-wrap;
    line-height: 1.45;
  }
  .q-detail {
    margin: 0;
    max-height: 180px;
    overflow: auto;
    padding: 8px 10px;
    border-radius: var(--radius-sm);
    background: var(--bg);
    border: 1px solid var(--border);
    color: var(--muted);
    font-family: var(--mono);
    font-size: 12px;
    white-space: pre-wrap;
    word-break: break-word;
  }
  .q-choices {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .q-input {
    display: flex;
    gap: 6px;
    align-items: flex-end;
  }
  .q-input textarea {
    flex: 1;
    resize: vertical;
    min-height: 36px;
    padding: 6px 8px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg);
    color: var(--text);
    font: inherit;
  }
  .q-input textarea:focus {
    outline: none;
    border-color: var(--accent);
  }
</style>
