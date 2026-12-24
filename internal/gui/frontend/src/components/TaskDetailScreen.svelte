<script lang="ts">
  // Full-window, two-column task details screen: all task details on the left
  // and the agent's live, realtime stream on the right.
  import { untrack } from 'svelte'
  import {
    app,
    selectedTask,
    closeTaskDetail,
    selectProject,
    editTask,
    toggleDone,
    confirmDelete,
    moveTask,
    toggleTimer,
    unassignAgent,
    agentAction,
    resumeAgent,
    toggleSubtask,
    setPriority,
    attachFiles,
    dropFiles,
    previewAttachment,
    confirmRemoveAttachment,
    errorText,
  } from '../lib/state.svelte'
  import { api, type AgentLog, type Attachment } from '../lib/api'
  import {
    dueFull,
    isOverdue,
    priorities,
    statusLabel,
    createdLabel,
    trackedSeconds,
    runningEntry,
    duration,
    stopwatch,
    agentStatusText,
    agentActive,
    agentQueued,
    fileSize,
    clock,
  } from '../lib/format'
  import Icon from './Icon.svelte'
  import MarkdownView from './MarkdownView.svelte'
  import LogText from './LogText.svelte'
  import AgentQuestion from './AgentQuestion.svelte'
  import Conversation from './Conversation.svelte'

  const task = $derived(selectedTask())
  const project = $derived(task ? app.snap?.projects.find((p) => p.id === task.project_id) : undefined)
  const run = $derived(task ? runningEntry(task) : null)
  const subsDone = $derived((task?.subtasks ?? []).filter((s) => s.done).length)
  const backLabel = $derived(
    app.kanbanOpen ? 'Back to Kanban' : !app.agentsOpen && !app.query.tag && !app.query.projectId ? 'Back to Home' : 'Back',
  )

  const agentRun = $derived(task?.agent_run ?? null)
  const active = $derived(task ? agentActive(task) : false)
  const queued = $derived(task ? agentQueued(task) : false)
  const agentName = $derived.by(() => {
    const id = agentRun?.agent || task?.pending_agent || ''
    if (!id) return ''
    return app.snap?.agents.find((a) => a.id === id)?.name ?? id
  })

  // ---- right column tabs: agent run / conversation -------------------------

  let tab = $state<'run' | 'chat'>('run')
  let chatPending = $state(false)
  let chatCount = $state(0)
  let chatFocus = $state(0)
  let tabFor = 0
  // Open on the agent run when there is one, else on the conversation.
  $effect(() => {
    const id = task?.id ?? 0
    if (!id || id === tabFor) return
    tabFor = id
    tab = untrack(() => (task?.agent_run || task?.pending_agent ? 'run' : 'chat'))
  })
  // c (or the menu) opens the conversation and focuses its box.
  let focusSeen = untrack(() => app.chatFocus)
  $effect(() => {
    const seq = app.chatFocus
    if (seq === focusSeen) return
    focusSeen = seq
    untrack(() => {
      tab = 'chat'
      chatFocus = seq
    })
  })

  // ---- realtime agent stream ---------------------------------------------

  let log = $state<AgentLog | null>(null)
  let logError = $state('')
  let logEl: HTMLPreElement | undefined = $state()
  let autoFollow = $state(true)
  let summaryOpen = $state(true)
  let lastRunId = 0
  let loadSeq = 0

  function isNearBottom(el: HTMLElement): boolean {
    return el.scrollHeight - el.scrollTop - el.clientHeight < 32
  }

  function onLogScroll() {
    if (!logEl) return
    autoFollow = isNearBottom(logEl)
  }

  function jumpToLatest() {
    autoFollow = true
    if (logEl) logEl.scrollTop = logEl.scrollHeight
  }

  async function fetchLog(runId: number) {
    const seq = ++loadSeq
    try {
      const next = await api.AgentLog(runId)
      if (seq !== loadSeq) return
      const shouldScroll = autoFollow || !logEl || isNearBottom(logEl)
      log = next
      logError = ''
      if (shouldScroll) {
        requestAnimationFrame(() => {
          if (logEl) logEl.scrollTop = logEl.scrollHeight
        })
      }
    } catch (err) {
      if (seq !== loadSeq) return
      logError = errorText(err)
    }
  }

  // Stream the agent log in real time while the run is active, and do a
  // final refresh when its status settles so the closing lines appear.
  $effect(() => {
    const runId = agentRun?.id ?? 0
    // Read status so the effect re-runs when the run changes state.
    const isActive = agentRun?.status === 'starting' || agentRun?.status === 'running'
    if (!runId) {
      lastRunId = 0
      log = null
      logError = ''
      return
    }
    if (runId !== lastRunId) {
      lastRunId = runId
      autoFollow = true
      summaryOpen = true
      log = null
      logError = ''
    }
    untrack(() => fetchLog(runId))
    if (isActive) {
      const timer = setInterval(() => fetchLog(runId), 500)
      return () => clearInterval(timer)
    }
    // One follow-up read catches bytes flushed just as the process exited.
    const flush = setTimeout(() => fetchLog(runId), 600)
    return () => clearTimeout(flush)
  })

  // ---- attachment thumbnails & drag-and-drop -----------------------------

  const thumbLimit = 3 * 1024 * 1024
  let thumbs = $state<Record<number, string>>({})
  $effect(() => {
    for (const att of task?.attachments ?? []) {
      if (!isImage(att) || att.size > thumbLimit || att.id in thumbs) continue
      thumbs[att.id] = ''
      api
        .AttachmentPreview(att.id)
        .then((p) => (thumbs[att.id] = p.dataUrl ?? ''))
        .catch(() => {})
    }
  })

  function isImage(att: Attachment): boolean {
    return att.mime.startsWith('image/')
  }

  let dragging = $state(0)
  const hasFiles = (e: DragEvent) => !!e.dataTransfer?.types.includes('Files')
  function onDragEnter(e: DragEvent) {
    if (!task || !hasFiles(e)) return
    e.preventDefault()
    dragging++
  }
  function onDragOver(e: DragEvent) {
    if (!task || !hasFiles(e)) return
    e.preventDefault()
    if (e.dataTransfer) e.dataTransfer.dropEffect = 'copy'
  }
  function onDragLeave(e: DragEvent) {
    if (hasFiles(e)) dragging = Math.max(0, dragging - 1)
  }
  function onDrop(e: DragEvent) {
    dragging = 0
    if (!task || !e.dataTransfer?.files.length) return
    e.preventDefault()
    dropFiles(task, e.dataTransfer.files)
  }

  function openInProject() {
    if (!task) return
    app.selectedId = task.id
    app.query.view = 'all'
    app.query.search = ''
    selectProject(task.project_id)
  }

  function startedLabel(iso: string | undefined): string {
    if (!iso) return ''
    return clock(new Date(iso))
  }
</script>

<section class="detail-screen" aria-label="Task details">
  <div class="screen-bar">
    <button class="back-btn" onclick={closeTaskDetail} title="Back (esc)">
      <Icon name="arrow-left" size={15} />
      <span>{backLabel}</span>
      <kbd>esc</kbd>
    </button>

    {#if task}
      <div class="bar-meta">
        {#if run}
          <span class="live-pill mono" title="Timer running">
            <span class="pulse"></span>
            {stopwatch((app.now - new Date(run.started_at).getTime()) / 1000)}
          </span>
        {/if}
        {#if task.project_name}
          <button class="project-link" onclick={openInProject} title="Open in {task.project_name}">
            <Icon name="folder" size={13} />
            <span>{task.project_name}</span>
            <Icon name="chevron-right" size={13} />
          </button>
        {/if}
      </div>
    {/if}
  </div>

  {#if task}
    <div class="columns">
      <!-- Left column: all task details -->
      <aside
        class="details-col"
        class:dropping={dragging > 0}
        aria-label="Task information"
        ondragenter={onDragEnter}
        ondragover={onDragOver}
        ondragleave={onDragLeave}
        ondrop={onDrop}
      >
        {#if dragging > 0}
          <div class="drop-hint"><Icon name="paperclip" size={22} /> Drop to attach to “{task.title}”</div>
        {/if}

        <div class="details-scroll">
          <div class="top">
            <button class="check" class:on={task.status === 'done'} title="Toggle done (x)" onclick={() => toggleDone(task)}>
              {#if task.status === 'done'}<Icon name="check" size={13} />{/if}
            </button>
            <h1 class:done={task.status === 'done'}>{task.title}</h1>
          </div>

          <div class="actions">
            <button class="btn small" onclick={() => editTask(task)} title="Edit (e)"><Icon name="edit" size={13} /> Edit</button>
            <button class="btn small" class:live={!!run} onclick={() => toggleTimer(task)} title="Start or stop the timer (s)">
              <Icon name={run ? 'stop' : 'play'} size={12} />
              {run ? 'Stop timer' : 'Start timer'}
            </button>
            <button class="btn small" onclick={() => moveTask(task)} title="Move to project (m)"><Icon name="move" size={13} /> Move</button>
            <button class="icon-btn delete-btn" onclick={() => confirmDelete(task)} title="Delete (d)"><Icon name="trash" size={15} /></button>
          </div>

          <dl class="props">
            <dt>Status</dt>
            <dd><span class="status {task.status}">● {statusLabel(task.status)}</span></dd>
            <dt>Priority</dt>
            <dd>
              <div class="prio-pick">
                {#each priorities as p}
                  <button
                    class="mono p{p.value}"
                    class:on={task.priority === p.value}
                    title="{p.label} (p cycles)"
                    onclick={() => setPriority(task, p.value)}>{p.marker}</button
                  >
                {/each}
                <span class="muted">{priorities[task.priority].label}</span>
              </div>
            </dd>
            <dt>Due</dt>
            <dd class:danger-text={isOverdue(task)}>{dueFull(task.due_at)}{isOverdue(task) ? ' · overdue' : ''}</dd>
            <dt>Project</dt>
            <dd>
              <button class="inline-link" onclick={openInProject}>{task.project_name}</button>
            </dd>
            <dt>Tags</dt>
            <dd class="tags">
              {#each task.tags ?? [] as tag}<span class="tag" style:--tag={tag.color}>#{tag.name}</span>{:else}<span class="muted">None</span>{/each}
            </dd>
            <dt>Skills</dt>
            <dd class="tags">
              {#each task.skills ?? [] as skill}<span class="skill-chip">{skill}</span>{:else}<span class="muted">None</span>{/each}
            </dd>
            <dt>Created</dt>
            <dd class="muted">{createdLabel(task.created_at)}</dd>
            <dt>Time</dt>
            <dd>
              {#if run}
                <span class="live-text mono">{stopwatch((app.now - new Date(run.started_at).getTime()) / 1000)}</span>
                <span class="muted"> · {duration(trackedSeconds(task, app.now))} total</span>
              {:else if task.time_entries?.length}
                {duration(trackedSeconds(task, app.now))}
                <span class="muted"> · {task.time_entries.length} {task.time_entries.length === 1 ? 'session' : 'sessions'}</span>
              {:else}
                <span class="muted">Not tracked</span>
              {/if}
            </dd>
          </dl>

          <section class="block">
            <div class="section-title">
              <span class="label">Notes</span>
              <span class="muted small">Markdown</span>
            </div>
            {#if task.notes?.trim()}
              <div class="notes"><MarkdownView content={task.notes} /></div>
            {:else}
              <p class="muted small">No notes</p>
            {/if}
          </section>

          <section class="block">
            <div class="section-title">
              <span class="label">Subtasks</span>
              <span class="muted small mono">{subsDone}/{task.subtasks?.length ?? 0}</span>
            </div>
            {#if task.subtasks?.length}
              <div class="progress"><div style:width="{(subsDone / task.subtasks.length) * 100}%"></div></div>
              <ul class="subs">
                {#each task.subtasks as sub (sub.id)}
                  <li>
                    <label class:done={sub.done}>
                      <input type="checkbox" checked={sub.done} onchange={() => toggleSubtask(task, sub.id, !sub.done)} />
                      <span>{sub.title}</span>
                    </label>
                  </li>
                {/each}
              </ul>
            {:else}
              <p class="muted small">Add a checklist in the notes: <span class="mono">- [ ] item</span></p>
            {/if}
          </section>

          <section class="block">
            <div class="section-title">
              <span class="label">Attachments</span>
              <button class="btn small ghost" onclick={() => attachFiles(task)} title="Attach files (f)"><Icon name="paperclip" size={13} /> Attach</button>
            </div>
            {#if task.attachments?.length}
              <ul class="files">
                {#each task.attachments as att (att.id)}
                  <li>
                    <button class="file" onclick={() => previewAttachment(task, att)} title="Preview {att.name}">
                      {#if thumbs[att.id]}
                        <img class="thumb" src={thumbs[att.id]} alt="" />
                      {:else}
                        <span class="thumb icon"><Icon name={isImage(att) ? 'image' : 'file'} size={16} /></span>
                      {/if}
                      <span class="file-name">{att.name}</span>
                      <span class="muted small">{fileSize(att.size)}</span>
                    </button>
                    <button class="icon-btn remove" title="Remove" onclick={() => confirmRemoveAttachment(att)}><Icon name="x" size={13} /></button>
                  </li>
                {/each}
              </ul>
            {:else}
              <p class="muted small">Drop files here or press <span class="mono">f</span> to attach them. Agents can read them.</p>
            {/if}
          </section>
        </div>
      </aside>

      <!-- Right column: realtime agent output -->
      <div class="agent-col" aria-label="Agent">
        <div class="col-tabs" role="tablist" aria-label="Agent views">
          <button role="tab" class="col-tab" class:on={tab === 'run'} aria-selected={tab === 'run'} onclick={() => (tab = 'run')}>
            <Icon name="bot" size={13} /> Agent run
            {#if active}<span class="tab-dot live"></span>{:else if queued}<span class="tab-dot queued"></span>{/if}
          </button>
          <button
            role="tab"
            class="col-tab"
            class:on={tab === 'chat'}
            aria-selected={tab === 'chat'}
            onclick={() => (tab = 'chat')}
            title="Talk with an agent about this task (c)"
          >
            <Icon name="message" size={13} /> Conversation
            {#if chatPending}<span class="tab-dot live"></span>{:else if chatCount}<span class="tab-count mono">{chatCount}</span>{/if}
          </button>
        </div>

        <div class="chat-pane" class:hidden={tab !== 'chat'}>
          <Conversation {task} hasSource={!!project?.source_path} focusSeq={chatFocus} bind:pending={chatPending} bind:count={chatCount} />
        </div>

        {#if tab === 'run'}
        <div class="agent-head">
          <div class="agent-identity">
            <span class="agent-icon" class:active={active} class:done={agentRun?.status === 'needs_review'} class:failed={agentRun?.status === 'failed'}>
              {#if active}
                <span class="spinner"></span>
              {:else}
                <Icon name="bot" size={16} />
              {/if}
            </span>
            <div class="agent-title">
              <div class="agent-name-row">
                <h2>{agentName || 'Agent'}</h2>
                {#if active}
                  <span class="status-badge live">
                    <span class="pulse"></span>
                    LIVE · {agentStatusText(agentRun!.status)}
                  </span>
                {:else if queued}
                  <span class="status-badge queued">Queued</span>
                {:else if agentRun}
                  <span class="status-badge {agentRun.status}">{agentStatusText(agentRun.status)}</span>
                {:else}
                  <span class="status-badge idle">Idle</span>
                {/if}
              </div>
              <div class="agent-sub muted">
                {#if active}
                  Realtime agent stream
                {:else if queued}
                  Starts when you start this task
                {:else if agentRun}
                  Run #{agentRun.id} · started {startedLabel(agentRun.started_at)}
                {:else}
                  Realtime agent activity appears here
                {/if}
              </div>
            </div>
          </div>

          <div class="agent-controls">
            {#if queued}
              <button class="btn small primary" onclick={() => toggleTimer(task)} title="Start task (s)">
                <Icon name="play" size={12} /> Start task
              </button>
              <button class="btn small" onclick={() => unassignAgent(task)}>Unassign</button>
            {:else if agentRun}
              {#if agentRun.resumable && task.status !== 'done'}
                <button class="btn small" onclick={() => resumeAgent(task)} title="Continue where the agent left off">
                  <Icon name="play" size={12} /> Resume
                </button>
              {/if}
              <button
                class="btn small"
                class:danger={active}
                onclick={() => agentAction(task)}
                disabled={task.status === 'done' && !active}
                title="A"
              >
                <Icon name={active ? 'stop' : 'bot'} size={12} />
                {active ? 'Stop agent' : 'Assign again'}
              </button>
            {:else}
              <button class="btn small primary" onclick={() => agentAction(task)} disabled={task.status === 'done'} title="A">
                <Icon name="bot" size={13} />
                {project?.source_path ? 'Assign agent…' : 'Agent settings…'}
              </button>
            {/if}
          </div>
        </div>

        {#if task.question}
          {#key task.question.id}
            <div class="question-wrap"><AgentQuestion question={task.question} /></div>
          {/key}
        {/if}

        {#if agentRun?.error}
          <div class="callout error">
            <Icon name="alert" size={15} />
            <span>{agentRun.error}</span>
          </div>
        {/if}

        {#if agentRun?.summary}
          <div class="callout summary">
            <button class="callout-toggle" onclick={() => (summaryOpen = !summaryOpen)}>
              <span class="label">Run summary</span>
              <span class="chev" class:open={summaryOpen}><Icon name="chevron-right" size={13} /></span>
            </button>
            {#if summaryOpen}
              <p class="summary-text">{agentRun.summary}</p>
            {/if}
          </div>
        {/if}

        {#if agentRun}
          <div class="stream-wrap">
            {#if logError}
              <div class="stream-error danger-text">{logError}</div>
            {:else}
              <pre bind:this={logEl} class="stream" onscroll={onLogScroll} tabindex="-1"><LogText {log} placeholder="Loading agent stream…" /></pre>
              {#if !autoFollow}
                <button class="follow-btn" onclick={jumpToLatest} title="Scroll to latest output">
                  <Icon name="arrow-down" size={13} /> Jump to latest
                </button>
              {/if}
            {/if}
          </div>

          <div class="agent-foot">
            <span class="workdir muted" title={agentRun.workdir}>
              {#if agentRun.workdir}Working in <span class="mono">{agentRun.workdir}</span>{/if}
            </span>
            <span class="stream-state">
              {#if active}
                {#if autoFollow}
                  <span class="live-dot"></span> Streaming live
                {:else}
                  Auto-follow paused
                {/if}
              {:else if agentRun.exit_code !== null && agentRun.exit_code !== undefined}
                <span class="muted mono">exit {agentRun.exit_code}</span>
              {/if}
            </span>
          </div>
        {:else if queued}
          <div class="stream-empty">
            <div class="empty-icon"><Icon name="bot" size={22} /></div>
            <h3>{agentName} is queued</h3>
            <p class="muted">It will start automatically as soon as you start this task, so you can edit details first.</p>
            <div class="empty-actions">
              <button class="btn primary" onclick={() => toggleTimer(task)} title="Start task (s)">
                <Icon name="play" size={14} /> Start task
              </button>
              <button class="btn" onclick={() => unassignAgent(task)}>Unassign</button>
            </div>
          </div>
        {:else}
          <div class="stream-empty">
            <div class="empty-icon"><Icon name="bot" size={22} /></div>
            <h3>No agent output yet</h3>
            <p class="muted">
              {#if !project?.source_path}
                Set {project?.name ?? 'the project'}'s source folder to let an AI agent work on this task and stream its progress here.
              {:else}
                Assign an AI coding agent to watch its work stream live in this column.
              {/if}
            </p>
            <button class="btn primary" onclick={() => agentAction(task)} disabled={task.status === 'done'} title="A">
              <Icon name="bot" size={14} />
              {project?.source_path ? 'Assign agent…' : 'Agent settings…'}
            </button>
          </div>
        {/if}
        {/if}
      </div>
    </div>
  {:else}
    <div class="loading muted">Loading task…</div>
  {/if}
</section>

<style>
  .detail-screen {
    flex: 1;
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    background: var(--bg);
  }
  .screen-bar {
    flex: none;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    height: 38px;
    padding: 0 16px;
    border-bottom: 1px solid var(--border);
    background: var(--surface);
  }
  .back-btn {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 30px;
    padding: 0 10px 0 8px;
    border: 1px solid transparent;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--text);
    font: inherit;
    font-size: 13px;
    font-weight: 500;
    cursor: pointer;
  }
  .back-btn:hover {
    background: var(--hover);
    border-color: var(--border);
    color: var(--bright);
  }
  .bar-meta {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .live-pill {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 24px;
    padding: 0 9px;
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--low) 15%, transparent);
    color: var(--low);
    font-size: 12px;
    font-weight: 600;
    font-variant-numeric: tabular-nums;
  }
  .live-pill .pulse {
    background: var(--low);
  }
  .project-link {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    padding: 0 8px 0 10px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg);
    color: var(--muted);
    font: inherit;
    font-size: 12.5px;
    cursor: pointer;
  }
  .project-link:hover {
    border-color: var(--border-strong);
    color: var(--bright);
    background: var(--hover);
  }

  /* ---- two-column body ---- */
  .columns {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: minmax(340px, 44%) minmax(0, 1fr);
  }
  .details-col {
    position: relative;
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    background: var(--surface);
    border-right: 1px solid var(--border);
  }
  .details-scroll {
    flex: 1;
    min-height: 0;
    overflow-x: hidden;
    overflow-y: auto;
    padding: 14px 16px 28px;
  }

  /* ---- left column: task details ---- */
  .top {
    display: flex;
    align-items: flex-start;
    gap: 12px;
  }
  h1 {
    margin: 0;
    font-size: 16px;
    line-height: 1.32;
    font-weight: 650;
    color: var(--bright);
    user-select: text;
    word-break: break-word;
  }
  h1.done {
    color: var(--muted);
    text-decoration: line-through;
  }
  .check {
    flex: none;
    display: grid;
    place-items: center;
    width: 21px;
    height: 21px;
    margin-top: 3px;
    padding: 0;
    border-radius: var(--radius-sm);
    border: 1.5px solid var(--border-strong);
    background: transparent;
    color: var(--on-accent);
    cursor: pointer;
  }
  .check:hover {
    border-color: var(--accent);
  }
  .check.on {
    background: var(--accent);
    border-color: var(--accent);
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin: 12px 0 14px;
  }
  .delete-btn {
    margin-left: auto;
  }
  .btn.live {
    color: var(--accent);
    border-color: color-mix(in srgb, var(--accent) 45%, transparent);
  }
  .btn.danger {
    background: transparent;
    border-color: color-mix(in srgb, var(--danger) 45%, transparent);
    color: var(--danger);
    font-weight: 500;
  }
  .btn.danger:hover {
    background: var(--danger-soft);
  }
  .props {
    display: grid;
    grid-template-columns: 78px 1fr;
    margin: 0 0 18px;
    border: 1px solid var(--border);
    border-bottom: 0;
    background: var(--bg);
  }
  dt,
  dd {
    min-width: 0;
    min-height: 26px;
    margin: 0;
    padding: 4px 8px;
    border-bottom: 1px solid var(--border);
    font-size: 12.5px;
  }
  dt {
    border-right: 1px solid var(--border);
    background: var(--surface);
    color: var(--muted);
  }
  .inline-link {
    padding: 0;
    border: 0;
    background: transparent;
    color: var(--text);
    font: inherit;
    cursor: pointer;
    text-align: left;
  }
  .inline-link:hover {
    color: var(--accent);
    text-decoration: underline;
  }
  .tags {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }
  .status.todo {
    color: var(--text);
  }
  .status.in_progress {
    color: var(--accent);
  }
  .status.done {
    color: var(--low);
  }
  .prio-pick {
    display: flex;
    align-items: center;
    gap: 3px;
  }
  .prio-pick button {
    width: 30px;
    height: 22px;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: transparent;
    font-size: 11.5px;
    font-weight: 700;
    cursor: pointer;
    opacity: 0.55;
  }
  .prio-pick button:hover {
    opacity: 1;
  }
  .prio-pick button.on {
    opacity: 1;
    background: var(--raised);
    border-color: currentColor;
  }
  .prio-pick .muted {
    margin-left: 6px;
  }
  .live-text {
    color: var(--low);
    font-weight: 600;
  }
  .block {
    margin-top: 20px;
  }
  .section-title {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: 24px;
    margin-bottom: 8px;
    padding: 0 8px;
    background: var(--panel-head);
  }
  .section-title .label {
    margin: 0;
  }
  .small {
    font-size: 12.5px;
  }
  p.small {
    margin: 2px 0 8px;
  }
  .notes {
    margin: 0;
    padding: 12px 14px;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg);
    user-select: text;
  }
  .progress {
    height: 4px;
    margin-bottom: 10px;
    border-radius: var(--radius-sm);
    background: var(--border);
    overflow: hidden;
  }
  .progress div {
    height: 100%;
    background: var(--low);
    transition: width 0.2s;
  }
  .subs {
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .subs label {
    display: flex;
    align-items: flex-start;
    gap: 9px;
    padding: 5px 2px;
    cursor: pointer;
  }
  .subs label.done {
    color: var(--faint);
    text-decoration: line-through;
  }
  .subs input {
    flex: none;
    accent-color: var(--accent);
    width: 15px;
    height: 15px;
    margin-top: 2px;
  }
  .drop-hint {
    position: absolute;
    inset: 10px;
    z-index: 5;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 10px;
    padding: 20px;
    border: 2px dashed var(--accent);
    border-radius: var(--radius);
    background: color-mix(in srgb, var(--surface) 88%, var(--accent));
    color: var(--accent);
    font-weight: 600;
    text-align: center;
    pointer-events: none;
  }
  .files {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 5px;
  }
  .files li {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .file {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 5px 8px 5px 5px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg);
    color: var(--text);
    text-align: left;
    cursor: pointer;
  }
  .file:hover {
    border-color: var(--border-strong);
    background: var(--hover);
  }
  .thumb {
    flex: none;
    width: 34px;
    height: 34px;
    border-radius: var(--radius-sm);
    object-fit: cover;
    background: var(--surface);
  }
  .thumb.icon {
    display: grid;
    place-items: center;
    color: var(--muted);
  }
  .file-name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .remove {
    opacity: 0.5;
  }
  .files li:hover .remove {
    opacity: 1;
  }

  /* ---- right column tabs ---- */
  .col-tabs {
    flex: none;
    display: flex;
    gap: 2px;
    padding: 0 14px;
    border-bottom: 1px solid var(--border);
    background: var(--surface);
  }
  .col-tab {
    position: relative;
    display: inline-flex;
    align-items: center;
    gap: 7px;
    height: 38px;
    padding: 0 10px;
    border: 0;
    background: transparent;
    color: var(--muted);
    font-size: 12.5px;
    font-weight: 600;
    cursor: pointer;
  }
  .col-tab:hover {
    color: var(--text);
  }
  .col-tab.on {
    color: var(--bright);
  }
  .col-tab.on::after {
    content: '';
    position: absolute;
    left: 8px;
    right: 8px;
    bottom: -1px;
    height: 2px;
    border-radius: 2px 2px 0 0;
    background: var(--accent);
  }
  .tab-dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
  }
  .tab-dot.live {
    background: var(--info);
    animation: pulse 1.6s ease-in-out infinite;
  }
  .tab-dot.queued {
    background: var(--accent);
  }
  .tab-count {
    min-width: 18px;
    height: 17px;
    padding: 0 5px;
    border-radius: var(--radius-sm);
    background: var(--hover);
    color: var(--muted);
    font-size: 10.5px;
    line-height: 17px;
    text-align: center;
  }
  .chat-pane {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .chat-pane.hidden {
    display: none;
  }

  /* ---- right column: realtime agent stream ---- */
  .agent-col {
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    background: var(--bg);
  }
  .agent-head {
    flex: none;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 14px 20px;
    border-bottom: 1px solid var(--border);
    background: color-mix(in srgb, var(--surface) 55%, var(--bg));
  }
  .agent-identity {
    display: flex;
    align-items: center;
    gap: 11px;
    min-width: 0;
  }
  .agent-icon {
    flex: none;
    display: grid;
    place-items: center;
    width: 34px;
    height: 34px;
    border-radius: var(--radius);
    border: 1px solid var(--border);
    background: var(--surface);
    color: var(--muted);
  }
  .agent-icon.active {
    border-color: color-mix(in srgb, var(--info) 45%, transparent);
    background: color-mix(in srgb, var(--info) 14%, transparent);
    color: var(--info);
  }
  .agent-icon.done {
    border-color: color-mix(in srgb, var(--low) 40%, transparent);
    background: color-mix(in srgb, var(--low) 14%, transparent);
    color: var(--low);
  }
  .agent-icon.failed {
    border-color: color-mix(in srgb, var(--danger) 40%, transparent);
    background: var(--danger-soft);
    color: var(--danger);
  }
  .agent-title {
    min-width: 0;
  }
  .agent-name-row {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-wrap: wrap;
  }
  h2 {
    margin: 0;
    font-size: 15px;
    font-weight: 650;
    color: var(--bright);
  }
  .agent-sub {
    margin-top: 1px;
    font-size: 12px;
  }
  .status-badge {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 21px;
    padding: 0 8px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--surface);
    color: var(--muted);
    font-size: 11.5px;
    font-weight: 600;
    white-space: nowrap;
  }
  .status-badge.live {
    color: var(--info);
    border-color: color-mix(in srgb, var(--info) 45%, transparent);
    background: color-mix(in srgb, var(--info) 14%, transparent);
  }
  .status-badge.live .pulse {
    background: var(--info);
  }
  .status-badge.queued {
    color: var(--accent);
    border-color: color-mix(in srgb, var(--accent) 40%, transparent);
    background: var(--accent-soft);
  }
  .status-badge.needs_review {
    color: var(--low);
    border-color: color-mix(in srgb, var(--low) 40%, transparent);
    background: color-mix(in srgb, var(--low) 14%, transparent);
  }
  .status-badge.failed {
    color: var(--danger);
    border-color: color-mix(in srgb, var(--danger) 40%, transparent);
    background: var(--danger-soft);
  }
  .agent-controls {
    flex: none;
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .question-wrap {
    flex: none;
    margin: 12px 18px 0;
  }
  .callout {
    flex: none;
    margin: 12px 18px 0;
    padding: 10px 13px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    font-size: 12.5px;
    line-height: 1.5;
  }
  .callout.error {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    border-color: color-mix(in srgb, var(--danger) 45%, transparent);
    background: var(--danger-soft);
    color: var(--danger);
  }
  .callout.summary {
    background: var(--surface);
  }
  .callout-toggle {
    display: flex;
    align-items: center;
    justify-content: space-between;
    width: 100%;
    padding: 0;
    border: 0;
    background: transparent;
    cursor: pointer;
  }
  .callout-toggle .label {
    margin: 0;
  }
  .chev {
    display: inline-flex;
    color: var(--muted);
    transition: transform 0.14s ease;
  }
  .chev.open {
    transform: rotate(90deg);
  }
  .summary-text {
    margin: 8px 0 0;
    max-height: 140px;
    overflow-y: auto;
    white-space: pre-wrap;
    word-break: break-word;
    user-select: text;
    color: var(--text);
  }
  .stream-wrap {
    position: relative;
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    padding: 14px 18px 10px;
  }
  .stream {
    flex: 1;
    min-height: 0;
    margin: 0;
    padding: 14px 16px;
    overflow: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: color-mix(in srgb, var(--bg) 70%, var(--surface));
    font: 12.5px/1.6 var(--mono);
    color: var(--text);
    white-space: pre-wrap;
    word-break: break-word;
    user-select: text;
    outline: none;
  }
  .stream-error {
    padding: 14px;
    border: 1px solid color-mix(in srgb, var(--danger) 40%, transparent);
    border-radius: var(--radius);
    background: var(--danger-soft);
    font-size: 13px;
  }
  .follow-btn {
    position: absolute;
    right: 32px;
    bottom: 24px;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 30px;
    padding: 0 12px;
    border: 1px solid var(--accent);
    border-radius: var(--radius-sm);
    background: var(--raised);
    color: var(--accent);
    box-shadow: var(--shadow);
    font: inherit;
    font-size: 12px;
    font-weight: 600;
    cursor: pointer;
  }
  .follow-btn:hover {
    background: var(--accent);
    color: var(--on-accent);
  }
  .agent-foot {
    flex: none;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 6px 18px 12px;
    font-size: 12px;
  }
  .workdir {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .stream-state {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    color: var(--muted);
  }
  .live-dot {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--low);
    animation: pulse 1.6s ease-in-out infinite;
  }
  .stream-empty {
    flex: 1;
    display: grid;
    place-content: center;
    justify-items: center;
    gap: 8px;
    max-width: 380px;
    margin: 0 auto;
    padding: 32px 20px;
    text-align: center;
  }
  .stream-empty h3 {
    margin: 4px 0 0;
    font-size: 16px;
    color: var(--bright);
  }
  .stream-empty p {
    margin: 0 0 8px;
    font-size: 13px;
    line-height: 1.5;
  }
  .empty-icon {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    border-radius: 50%;
    color: var(--accent);
    background: var(--accent-soft);
  }
  .empty-actions {
    display: flex;
    gap: 8px;
  }
  .loading {
    margin: auto;
    padding: 24px;
  }
  .pulse {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--accent);
    animation: pulse 1.6s ease-in-out infinite;
  }
  .spinner {
    width: 14px;
    height: 14px;
    border-radius: 50%;
    border: 2px solid currentColor;
    border-right-color: transparent;
    animation: spin 0.8s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
  @keyframes pulse {
    50% {
      opacity: 0.3;
    }
  }
  @media (max-width: 860px) {
    .columns {
      grid-template-columns: minmax(0, 1fr);
      grid-template-rows: minmax(0, 1fr) minmax(0, 1fr);
    }
    .details-col {
      border-right: 0;
      border-bottom: 1px solid var(--border);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .pulse,
    .live-dot,
    .tab-dot,
    .spinner {
      animation: none;
    }
  }
  .skill-chip {
    display: inline-block;
    padding: 1px 8px;
    border-radius: var(--radius-sm);
    background: var(--accent-soft);
    color: var(--accent);
    font-size: 12px;
    font-weight: 600;
  }
</style>
