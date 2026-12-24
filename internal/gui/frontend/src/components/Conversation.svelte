<script lang="ts">
  // Conversation mode: talk with an AI agent about a task, to plan or
  // discuss it. The agent replies read-only from the project's folder; an
  // agent assigned to the task later gets the conversation in its prompt.
  // Without a task it is the assistant: a general chat, in the chat widget.
  import { tick, untrack, type Snippet } from 'svelte'
  import { app, toast, errorText, showError } from '../lib/state.svelte'
  import { api, type Conversation, type ChatMessage, type Task } from '../lib/api'
  import { clock } from '../lib/format'
  import Icon from './Icon.svelte'
  import MarkdownView from './MarkdownView.svelte'

  let {
    task,
    hasSource,
    focusSeq = 0,
    pending = $bindable(false),
    count = $bindable(0),
    actions,
  }: {
    task: Task | null
    hasSource: boolean
    focusSeq?: number
    pending?: boolean
    count?: number
    actions?: Snippet
  } = $props()

  // The assistant's conversation is stored under task 0.
  const taskId = $derived(task?.id ?? 0)
  const assistant = $derived(!task)
  const closed = $derived(task?.status === 'done')

  let convo = $state<Conversation | null>(null)
  let loadError = $state('')
  let draft = $state('')
  let picked = $state('')
  let sending = $state(false)
  let listEl: HTMLDivElement | undefined = $state()
  let inputEl: HTMLTextAreaElement | undefined = $state()
  let stuck = $state(true)
  // Messages present at first load don't animate in; later ones do. Replies
  // seen while pending reveal their answer when it arrives.
  let still = new Set<number>()
  let waited = new Set<number>()
  let loadedFor = 0
  let seq = 0

  const messages = $derived(convo?.messages ?? [])
  const busy = $derived(!!convo?.pending || sending)
  const agentId = $derived(convo?.locked ? convo.agent : picked || convo?.agent || '')
  const agentName = $derived(convo?.agents.find((a) => a.id === agentId)?.name ?? convo?.agent_name ?? 'the agent')
  const canSend = $derived(hasSource && !busy && draft.trim() !== '' && !!agentId && !closed)

  $effect(() => {
    pending = !!convo?.pending
    count = messages.filter((m) => m.role === 'user').length
  })

  const suggestions = $derived(
    assistant
      ? ['What should I work on today?', 'Summarize what my agents did recently.', 'Help me turn an idea into tasks.']
      : [
          'Help me plan how to approach this task.',
          'What is unclear or risky about this task?',
          'Break this task into concrete steps.',
        ],
  )

  function nearBottom(el: HTMLElement) {
    return el.scrollHeight - el.scrollTop - el.clientHeight < 48
  }

  async function scrollToEnd(force = false) {
    await tick()
    if (listEl && (force || stuck)) listEl.scrollTop = listEl.scrollHeight
  }

  async function load() {
    const id = taskId
    const mine = ++seq
    try {
      const next = await api.Conversation(id)
      if (mine !== seq || id !== taskId) return
      const first = loadedFor !== id
      if (first) {
        still.clear()
        for (const m of next.messages) still.add(m.id)
        loadedFor = id
      } else if (convo?.messages.some((m) => m.id < 0)) {
        // The messages shown before the send was stored already animated.
        const shown = convo.messages
        for (const m of next.messages) if (!shown.some((o) => o.id === m.id)) still.add(m.id)
      }
      for (const m of next.messages) if (m.status === 'pending') waited.add(m.id)
      if (!picked && !next.locked) picked = next.agent
      const grew = next.messages.length !== (convo?.messages.length ?? 0) || next.pending !== convo?.pending
      convo = next
      loadError = ''
      if (first) scrollToEnd(true)
      else if (grew) scrollToEnd()
    } catch (err) {
      if (mine === seq) loadError = errorText(err)
    }
  }

  // Load on open and whenever the database changes (the snapshot reloads);
  // poll while the agent replies so its activity line stays current.
  $effect(() => {
    const id = taskId
    void app.snap
    untrack(() => {
      if (loadedFor !== id) {
        convo = null
        stuck = true
      }
      load()
    })
  })
  $effect(() => {
    if (!convo?.pending) return
    const timer = setInterval(load, 900)
    return () => clearInterval(timer)
  })

  $effect(() => {
    if (focusSeq) untrack(() => tick().then(() => (inputEl?.focus(), scrollToEnd(true))))
  })

  function nameOf(id: string) {
    return app.snap?.agents.find((a) => a.id === id)?.name ?? convo?.agents.find((a) => a.id === id)?.name ?? id
  }

  async function send(text = draft) {
    const body = text.trim()
    if (!body || busy || !hasSource) return
    sending = true
    const keep = draft
    draft = ''
    // Show the message right away; the reload replaces it.
    const now = new Date().toISOString()
    if (convo) {
      convo.messages = [
        ...convo.messages,
        { id: -1, task_id: taskId, role: 'user', agent: agentId, body, status: 'done', created_at: now } as ChatMessage,
        { id: -2, task_id: taskId, role: 'agent', agent: agentId, body: '', status: 'pending', created_at: now } as ChatMessage,
      ]
    }
    scrollToEnd(true)
    try {
      await api.SendChat(taskId, agentId, body)
    } catch (err) {
      draft = keep
      showError(err)
    } finally {
      sending = false
      await load()
      scrollToEnd(true)
    }
  }

  async function stop() {
    try {
      toast(await api.StopChat(taskId))
    } catch (err) {
      showError(err)
    }
    load()
  }

  async function clear() {
    try {
      toast(await api.ClearChat(taskId))
      picked = ''
    } catch (err) {
      showError(err)
    }
    load()
  }

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
      e.preventDefault()
      if (canSend) send()
    }
  }

  // Grow the box with its text, up to a limit.
  $effect(() => {
    void draft
    if (!inputEl) return
    inputEl.style.height = 'auto'
    inputEl.style.height = Math.min(inputEl.scrollHeight, 180) + 'px'
  })

  function timeLabel(iso: string) {
    return iso ? clock(new Date(iso)) : ''
  }
</script>

<div class="convo">
  <div class="convo-bar">
    <div class="with">
      <span class="muted">Talking with</span>
      {#if convo && !convo.locked && convo.agents.length > 1}
        <select class="agent-pick" bind:value={picked} title="Agent to talk with">
          {#each convo.agents as a (a.id)}
            <option value={a.id}>{a.name}</option>
          {/each}
        </select>
      {:else}
        <strong>{convo ? agentName : '…'}</strong>
      {/if}
      <span class="ro-chip" title="In a conversation the agent reads and researches but doesn't change files">
        <Icon name="eye" size={11} /> Read-only
      </span>
    </div>
    <div class="bar-actions">
      {#if messages.length && !busy}
        <button class="btn small ghost" onclick={clear} title="Clear the conversation and start over">
          <Icon name="rotate-ccw" size={12} /> {assistant ? 'New chat' : 'New conversation'}
        </button>
      {/if}
      {@render actions?.()}
    </div>
  </div>

  <div class="messages" bind:this={listEl} onscroll={() => listEl && (stuck = nearBottom(listEl))}>
    {#if loadError}
      <div class="convo-error danger-text">{loadError}</div>
    {:else if convo && messages.length === 0}
      <div class="empty">
        <div class="empty-icon"><Icon name="message" size={20} /></div>
        <h3>{assistant ? 'Ask anything' : 'Talk it through'}</h3>
        {#if !agentId}
          <p class="muted">No AI agent is available. Install Claude Code or Codex, or enable one in Agents settings.</p>
        {:else if hasSource}
          <p class="muted">
            {#if assistant}
              Chat with {agentName} about anything: your tasks and projects, ideas, code or writing. It can read your files
              and tasks to answer, but won't change files.
            {:else}
              Plan or discuss this task with {agentName}. It can read the project to answer, but won't change anything.
              When you assign an agent, it gets this conversation.
            {/if}
          </p>
          <div class="suggestions">
            {#each suggestions as s}
              <button class="suggestion" onclick={() => send(s)} disabled={!agentId || closed}>{s}</button>
            {/each}
          </div>
        {:else}
          <p class="muted">Set the project's source folder in its agent settings to talk with an agent about this task.</p>
        {/if}
      </div>
    {:else}
      {#each messages as m (m.id)}
        {#if m.role === 'user'}
          <div class="row user" class:enter={!still.has(m.id)}>
            <div class="bubble">{m.body}</div>
            <span class="meta muted">{timeLabel(m.created_at)}</span>
          </div>
        {:else}
          <div class="row agent" class:enter={!still.has(m.id)}>
            <div class="who">
              <span class="avatar" class:thinking={m.status === 'pending'}>
                {#if m.status === 'pending'}<span class="spinner"></span>{:else}<Icon name="bot" size={13} />{/if}
              </span>
              <span class="name">{nameOf(m.agent)}</span>
              {#if m.status !== 'pending'}<span class="meta muted">{timeLabel(m.ended_at ?? m.created_at)}</span>{/if}
            </div>
            {#if m.status === 'pending'}
              <div class="thinking-line">
                <span class="dots"><i></i><i></i><i></i></span>
                <span class="activity muted">{m.activity || 'Thinking'}</span>
                <button class="btn small ghost stop" onclick={stop} title="Stop the agent">
                  <Icon name="stop" size={10} /> Stop
                </button>
              </div>
            {:else if m.status === 'done'}
              <div class="answer" class:reveal={waited.has(m.id)}><MarkdownView content={m.body} compact /></div>
            {:else if m.status === 'cancelled'}
              <p class="note muted">Stopped before it replied.</p>
            {:else}
              <p class="note danger-text"><Icon name="alert" size={13} /> {m.error || 'The agent failed to reply.'}</p>
            {/if}
          </div>
        {/if}
      {/each}
    {/if}
  </div>

  {#if !stuck && messages.length}
    <button class="to-latest" onclick={() => scrollToEnd(true).then(() => (stuck = true))} title="Scroll to the latest message">
      <Icon name="arrow-down" size={13} />
    </button>
  {/if}

  <form class="composer" class:disabled={!hasSource} onsubmit={(e) => (e.preventDefault(), send())}>
    <textarea
      bind:this={inputEl}
      bind:value={draft}
      onkeydown={onKeydown}
      rows="1"
      placeholder={!hasSource
        ? 'Set a source folder to start a conversation'
        : closed
          ? 'Reopen the task to keep talking'
          : messages.length
            ? `Reply to ${agentName}…`
            : assistant
              ? `Ask ${agentName} anything…`
              : `Ask ${agentName} about this task…`}
      disabled={!hasSource}
    ></textarea>
    <button class="send" type="submit" disabled={!canSend} title="Send (Enter)">
      <Icon name="arrow-up" size={15} />
    </button>
  </form>
  <div class="composer-hint muted">
    {#if busy}{agentName} is replying…{:else}<kbd>Enter</kbd> to send · <kbd>Shift</kbd>+<kbd>Enter</kbd> for a new line{/if}
  </div>
</div>

<style>
  .convo {
    --ease-out: cubic-bezier(0.23, 1, 0.32, 1);
    position: relative;
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .convo-bar {
    flex: none;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 10px;
    min-height: 40px;
    padding: 6px 20px;
    border-bottom: 1px solid var(--border);
    font-size: 12.5px;
  }
  .with {
    display: flex;
    align-items: center;
    gap: 7px;
    min-width: 0;
  }
  .with strong {
    color: var(--bright);
    font-weight: 600;
  }
  .agent-pick {
    height: 24px;
    padding: 0 6px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface);
    color: var(--bright);
    font-size: 12.5px;
    font-weight: 600;
  }
  .bar-actions {
    display: flex;
    align-items: center;
    gap: 4px;
    flex: none;
  }
  .ro-chip {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    height: 19px;
    padding: 0 7px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    color: var(--muted);
    font-size: 11px;
    font-weight: 600;
  }

  .messages {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 18px 20px 12px;
    display: flex;
    flex-direction: column;
    gap: 16px;
  }
  .convo-error {
    padding: 8px 0;
    font-size: 13px;
  }

  .row {
    display: flex;
    flex-direction: column;
    max-width: 100%;
  }
  .row.enter {
    animation: rise 220ms var(--ease-out);
  }
  @keyframes rise {
    from {
      opacity: 0;
      transform: translateY(6px);
    }
  }
  .row.user {
    align-items: flex-end;
  }
  .bubble {
    max-width: min(82%, 560px);
    padding: 9px 13px;
    border-radius: var(--radius);
    background: var(--accent-soft);
    color: var(--bright);
    font-size: 13.5px;
    line-height: 1.5;
    white-space: pre-wrap;
    word-break: break-word;
    user-select: text;
  }
  .meta {
    margin-top: 3px;
    font-size: 11px;
    font-variant-numeric: tabular-nums;
  }
  .who {
    display: flex;
    align-items: center;
    gap: 7px;
    margin-bottom: 6px;
    font-size: 12px;
  }
  .who .meta {
    margin: 0;
  }
  .name {
    color: var(--bright);
    font-weight: 600;
  }
  .avatar {
    display: grid;
    place-items: center;
    width: 22px;
    height: 22px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--surface);
    color: var(--muted);
  }
  .avatar.thinking {
    color: var(--info);
    border-color: color-mix(in srgb, var(--info) 45%, transparent);
    background: color-mix(in srgb, var(--info) 12%, transparent);
  }
  .answer {
    padding-left: 29px;
  }
  .answer.reveal {
    animation: reveal 240ms var(--ease-out);
  }
  @keyframes reveal {
    from {
      opacity: 0;
      filter: blur(2px);
    }
  }
  .note {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 0;
    padding-left: 29px;
    font-size: 13px;
  }
  .thinking-line {
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 26px;
    padding-left: 29px;
    font-size: 13px;
  }
  .activity {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .stop {
    margin-left: auto;
    color: var(--muted);
  }
  .dots {
    display: inline-flex;
    gap: 3px;
  }
  .dots i {
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--info);
    animation: blink 1.2s ease-in-out infinite;
  }
  .dots i:nth-child(2) {
    animation-delay: 0.15s;
  }
  .dots i:nth-child(3) {
    animation-delay: 0.3s;
  }
  @keyframes blink {
    0%,
    80%,
    100% {
      opacity: 0.25;
    }
    40% {
      opacity: 1;
    }
  }
  .spinner {
    width: 11px;
    height: 11px;
    border-radius: 50%;
    border: 2px solid currentColor;
    border-right-color: transparent;
    animation: spin 0.7s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }

  .empty {
    margin: auto;
    max-width: 400px;
    display: grid;
    justify-items: center;
    gap: 8px;
    padding: 24px 8px;
    text-align: center;
  }
  .empty h3 {
    margin: 4px 0 0;
    font-size: 16px;
    color: var(--bright);
  }
  .empty p {
    margin: 0 0 6px;
    font-size: 13px;
    line-height: 1.5;
  }
  .empty-icon {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    color: var(--accent);
    background: var(--accent-soft);
  }
  .suggestions {
    display: grid;
    gap: 6px;
    width: 100%;
  }
  .suggestion {
    padding: 8px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface);
    color: var(--text);
    font-size: 13px;
    text-align: left;
    cursor: pointer;
    transition:
      background 0.12s,
      border-color 0.12s,
      transform 140ms var(--ease-out);
  }
  .suggestion:active:not(:disabled) {
    transform: scale(0.98);
  }
  .suggestion:disabled {
    opacity: 0.5;
    cursor: not-allowed;
  }
  @media (hover: hover) and (pointer: fine) {
    .suggestion:hover:not(:disabled) {
      background: var(--hover);
      border-color: var(--border-strong);
      color: var(--bright);
    }
  }

  .to-latest {
    position: absolute;
    right: 22px;
    bottom: 96px;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    border: 1px solid var(--border);
    background: var(--raised);
    color: var(--text);
    cursor: pointer;
    box-shadow: 0 4px 14px rgba(0, 0, 0, 0.18);
  }

  .composer {
    flex: none;
    display: flex;
    align-items: flex-end;
    gap: 8px;
    margin: 4px 20px 0;
    padding: 7px 7px 7px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    transition:
      border-color 0.12s,
      box-shadow 0.12s;
  }
  .composer:focus-within {
    border-color: var(--accent);
    box-shadow: 0 0 0 1px var(--accent);
  }
  .composer.disabled {
    opacity: 0.6;
  }
  .composer textarea {
    flex: 1;
    min-height: 26px;
    max-height: 180px;
    padding: 4px 0;
    border: 0;
    outline: 0;
    background: transparent;
    resize: none;
    font-size: 13.5px;
    line-height: 1.45;
  }
  .composer textarea:focus-visible {
    outline: none;
  }
  .send {
    flex: none;
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border: 0;
    border-radius: var(--radius);
    background: var(--accent);
    color: var(--on-accent);
    cursor: pointer;
    transition:
      opacity 0.12s,
      transform 140ms var(--ease-out);
  }
  .send:active:not(:disabled) {
    transform: scale(0.94);
  }
  .send:disabled {
    opacity: 0.35;
    cursor: not-allowed;
  }
  .composer-hint {
    flex: none;
    padding: 6px 22px 12px;
    font-size: 11.5px;
  }
  .composer-hint kbd {
    font-family: var(--mono);
    font-size: 10.5px;
  }

  @media (prefers-reduced-motion: reduce) {
    .row.enter,
    .answer.reveal {
      animation: fade 160ms ease;
    }
    .dots i,
    .spinner {
      animation: none;
    }
    .dots i {
      opacity: 0.6;
    }
  }
  @keyframes fade {
    from {
      opacity: 0;
    }
  }
</style>
