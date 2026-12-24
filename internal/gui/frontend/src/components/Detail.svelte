<script lang="ts">
  import {
    app,
    selectedTask,
    openTaskDetail,
    editTask,
    toggleDone,
    confirmDelete,
    moveTask,
    toggleTimer,
    unassignAgent,
    agentAction,
    resumeAgent,
    showLog,
    toggleSubtask,
    setPriority,
    attachFiles,
    dropFiles,
    previewAttachment,
    confirmRemoveAttachment,
  } from '../lib/state.svelte'
  import { api, type Attachment } from '../lib/api'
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
  } from '../lib/format'
  import Icon from './Icon.svelte'
  import MarkdownView from './MarkdownView.svelte'
  import AgentQuestion from './AgentQuestion.svelte'

  const task = $derived(selectedTask())
  const project = $derived(task ? app.snap?.projects.find((p) => p.id === task.project_id) : undefined)
  const run = $derived(task ? runningEntry(task) : null)
  const subsDone = $derived((task?.subtasks ?? []).filter((s) => s.done).length)

  // Small pictures get a thumbnail; the data URLs are kept per attachment.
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

  // Files dragged from the desktop are attached to the selected task.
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
</script>

<aside
  class="detail"
  class:dropping={dragging > 0}
  ondragenter={onDragEnter}
  ondragover={onDragOver}
  ondragleave={onDragLeave}
  ondrop={onDrop}
>
  {#if dragging > 0 && task}
    <div class="drop-hint"><Icon name="paperclip" size={22} /> Drop to attach to “{task.title}”</div>
  {/if}
  <div class="panel-head">Property Inspector</div>
  {#if task}
    <div class="scroll">
      <div class="top">
        <button class="check" class:on={task.status === 'done'} title="Toggle done (x)" onclick={() => toggleDone(task)}>
          {#if task.status === 'done'}<Icon name="check" size={13} />{/if}
        </button>
        <h2 class:done={task.status === 'done'}>{task.title}</h2>
      </div>

      <div class="actions">
        <button class="btn small" onclick={() => editTask(task)} title="Edit (e)"><Icon name="edit" size={13} /> Edit</button>
        <button class="btn small" class:live={!!run} onclick={() => toggleTimer(task)} title="Start or stop the timer (s)">
          <Icon name={run ? 'stop' : 'play'} size={12} />
          {run ? 'Stop timer' : 'Start timer'}
        </button>
        <button class="btn small" onclick={() => moveTask(task)} title="Move to project (m)"><Icon name="move" size={13} /> Move</button>
        <button class="icon-btn push-right" onclick={() => openTaskDetail(task)} title="Open task details screen">
          <Icon name="maximize" size={14} />
        </button>
        <button class="icon-btn" onclick={() => confirmDelete(task)} title="Delete (d)"><Icon name="trash" size={15} /></button>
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
        <dd>{task.project_name}</dd>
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

      <section class="agent-card">
        <div class="section-title">
          <span class="label">Agent</span>
        </div>
        {#if agentQueued(task)}
          <div class="agent-row">
            <span class="agent-status starting">
              <Icon name="bot" size={14} />
              {app.snap?.agents.find((a) => a.id === task.pending_agent)?.name ?? task.pending_agent} · queued
            </span>
          </div>
          <p class="agent-text muted">Starts when you start the task, so you can still edit it first.</p>
          <div class="agent-actions">
            <button class="btn small" onclick={() => toggleTimer(task)} title="Start the task (s)"><Icon name="play" size={13} /> Start task</button>
            <button class="btn small" onclick={() => unassignAgent(task)}>Unassign</button>
          </div>
        {:else if task.agent_run}
          {@const r = task.agent_run}
          <div class="agent-row">
            <span class="agent-status {r.status}">
              {#if agentActive(task)}<span class="spinner"></span>{:else}<Icon name="bot" size={14} />{/if}
              {app.snap?.agents.find((a) => a.id === r.agent)?.name ?? r.agent} · {agentStatusText(r.status)}
            </span>
          </div>
          {#if task.question}<AgentQuestion question={task.question} compact />{/if}
          {#if r.summary}<p class="agent-text">{r.summary}</p>{/if}
          {#if r.error}<p class="agent-text danger-text">{r.error}</p>{/if}
          <div class="agent-actions">
            <button class="btn small" onclick={() => showLog(task)} title="Agent log (L)"><Icon name="log" size={13} /> Log</button>
            {#if r.resumable && task.status !== 'done'}
              <button class="btn small" onclick={() => resumeAgent(task)} title="Continue where the agent left off">
                <Icon name="play" size={13} /> Resume
              </button>
            {/if}
            <button class="btn small" onclick={() => agentAction(task)} disabled={task.status === 'done' && !agentActive(task)} title="A">
              <Icon name={agentActive(task) ? 'stop' : 'bot'} size={13} />
              {agentActive(task) ? 'Stop agent' : 'Assign again'}
            </button>
          </div>
        {:else}
          {#if task.question}<AgentQuestion question={task.question} compact />{/if}
          <p class="muted small">
            {#if !project?.source_path}
              Set {project?.name}'s source folder to let an AI agent work on its tasks.
            {:else}
              No agent has worked on this task.
            {/if}
          </p>
          <button class="btn small" onclick={() => agentAction(task)} disabled={task.status === 'done'} title="A">
            <Icon name="bot" size={13} />
            {project?.source_path ? 'Assign agent…' : 'Agent settings…'}
          </button>
        {/if}
      </section>

      <section>
        <div class="section-title">
          <span class="label">Notes</span>
        </div>
        {#if task.notes?.trim()}
          <div class="notes"><MarkdownView content={task.notes} compact /></div>
        {:else}
          <p class="muted small">No notes</p>
        {/if}
      </section>

      <section>
        <div class="section-title">
          <span class="label">Subtasks</span>
          <span class="muted small">{subsDone}/{task.subtasks?.length ?? 0}</span>
        </div>
        {#if task.subtasks?.length}
          <div class="progress"><div style:width="{(subsDone / task.subtasks.length) * 100}%"></div></div>
          <ul class="subs">
            {#each task.subtasks as sub (sub.id)}
              <li>
                <label class:done={sub.done}>
                  <input type="checkbox" checked={sub.done} onchange={() => toggleSubtask(task, sub.id, !sub.done)} />
                  {sub.title}
                </label>
              </li>
            {/each}
          </ul>
        {:else}
          <p class="muted small">Add a checklist in the notes: <span class="mono">- [ ] item</span></p>
        {/if}
      </section>

      <section>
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
  {:else}
    <div class="none muted">
      {#if app.snap?.tasks.length === 0}
        No task selected.
      {:else}
        Select a task to see its details.
      {/if}
    </div>
  {/if}
</aside>

<style>
  .detail {
    container-type: inline-size;
    position: relative;
    min-width: 0;
    min-height: 0;
    display: flex;
    flex-direction: column;
    background: var(--surface);
  }
  .scroll {
    overflow-x: hidden;
    overflow-y: auto;
    padding: 12px 12px 24px;
  }
  .top {
    display: flex;
    align-items: flex-start;
    gap: 12px;
  }
  h2 {
    margin: 0;
    font-size: 15px;
    line-height: 1.35;
    font-weight: 650;
    color: var(--bright);
    user-select: text;
    word-break: break-word;
  }
  h2.done {
    color: var(--muted);
    text-decoration: line-through;
  }
  .check {
    flex: none;
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    margin-top: 2px;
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
    gap: 4px;
    margin: 12px 0 14px;
  }
  .actions .btn {
    padding: 0 6px;
  }
  .actions .icon-btn {
    width: 24px;
    height: 24px;
  }
  /* A narrow pane drops the labelled buttons' icons, so all fit on one line. */
  @container (max-width: 340px) {
    .actions .btn :global(svg) {
      display: none;
    }
  }
  .actions .push-right {
    margin-left: auto;
  }
  .btn.live {
    color: var(--accent);
    border-color: color-mix(in srgb, var(--accent) 45%, transparent);
  }
  .props {
    display: grid;
    grid-template-columns: 76px 1fr;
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
    color: var(--accent);
    font-weight: 600;
  }
  section {
    margin-top: 18px;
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
    user-select: text;
  }
  .agent-status {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    font-weight: 550;
  }
  .agent-status.running,
  .agent-status.starting {
    color: var(--info);
  }
  .agent-status.needs_review {
    color: var(--low);
  }
  .agent-status.failed {
    color: var(--danger);
  }
  .agent-status.cancelled {
    color: var(--muted);
  }
  .agent-text {
    margin: 8px 0 0;
    font-size: 12.5px;
    white-space: pre-wrap;
    word-break: break-word;
    max-height: 160px;
    overflow-y: auto;
    user-select: text;
  }
  .agent-actions {
    display: flex;
    gap: 6px;
    margin-top: 10px;
  }
  .spinner {
    width: 12px;
    height: 12px;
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
  .progress {
    height: 4px;
    margin-bottom: 8px;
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
    align-items: center;
    gap: 9px;
    padding: 5px 2px;
    cursor: pointer;
  }
  .subs label.done {
    color: var(--faint);
    text-decoration: line-through;
  }
  .subs input {
    accent-color: var(--accent);
    width: 15px;
    height: 15px;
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
    gap: 4px;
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
    background: transparent;
    color: var(--text);
    text-align: left;
    cursor: pointer;
  }
  .file:hover {
    border-color: var(--border-strong);
    background: var(--bg);
  }
  .thumb {
    flex: none;
    width: 34px;
    height: 34px;
    border-radius: var(--radius-sm);
    object-fit: cover;
    background: var(--bg);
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
  .none {
    margin: auto;
    padding: 20px;
    text-align: center;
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
