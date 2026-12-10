<script lang="ts">
  import { app, reload, toast, errorText } from '../lib/state.svelte'
  import { api, TaskInput } from '../lib/api'
  import { priorities, agentStatusText } from '../lib/format'
  import Modal from './Modal.svelte'
  import Calendar from './Calendar.svelte'
  import Icon from './Icon.svelte'

  let { input, agentLocked }: { input: TaskInput; agentLocked: string } = $props()

  // svelte-ignore state_referenced_locally
  const original = JSON.stringify(input)
  // svelte-ignore state_referenced_locally
  let form = $state({ ...input })
  let error = $state('')
  let saving = $state(false)
  let confirmDiscard = $state(false)
  let calendarOpen = $state(false)
  let calendarAt = $state({ top: 0, left: 0 })
  let dueBox: HTMLDivElement | undefined = $state()

  // The calendar floats over the dialog, under the due field, or above it
  // when there's no room below.
  function openCalendar() {
    if (!dueBox) return
    const r = dueBox.getBoundingClientRect()
    const width = 320
    const height = 372
    const below = r.bottom + 6
    calendarAt = {
      top: below + height > window.innerHeight - 8 ? Math.max(8, r.top - height - 6) : below,
      left: Math.max(8, Math.min(r.right - width, window.innerWidth - width - 8)),
    }
    calendarOpen = true
  }
  let due = $state<{ text: string; at: string | null; error: string }>({ text: '', at: null, error: '' })

  const editing = form.id !== 0
  const task = editing ? app.snap?.tasks.find((t) => t.id === form.id) : undefined
  const projects = $derived(app.snap?.projects ?? [])
  const agents = $derived(app.snap?.agents ?? [])
  const project = $derived(projects.find((p) => p.id === form.projectId))
  const noSource = $derived(!!form.agent && !project?.source_path)
  const fullAccess = $derived(project?.agent_access !== 'guarded')
  // Agents only work on started tasks; on others the agent waits.
  const startsNow = task?.status === 'in_progress'
  const startsWhen = $derived(form.agent === input.agent && !!input.agent ? 'Queued: starts when you start the task' : startsNow ? 'Starts when you save' : 'Starts when you start the task')
  const dirty = $derived(JSON.stringify(form) !== original)

  let dueTimer: ReturnType<typeof setTimeout> | undefined
  $effect(() => {
    const text = form.due
    clearTimeout(dueTimer)
    if (!text.trim()) {
      due = { text: '', at: null, error: '' }
      return
    }
    dueTimer = setTimeout(async () => {
      const d = await api.ParseDue(text)
      if (form.due === text) due = { text: d.text, at: d.at, error: d.error }
    }, 120)
  })

  function close() {
    if (dirty && !confirmDiscard) {
      confirmDiscard = true
      return
    }
    app.modal = null
  }

  async function save() {
    if (saving) return
    if (!form.title.trim()) {
      error = 'Give the task a title'
      document.getElementById('task-title')?.focus()
      return
    }
    saving = true
    error = ''
    try {
      const res = await api.SaveTask(new TaskInput(form))
      app.modal = null
      app.selectedId = res.taskId
      if (!app.query.tag && app.query.projectId !== form.projectId) app.query.projectId = form.projectId
      if (res.agentError) toast(res.agentError, { error: true })
      else toast(res.message)
      await reload()
    } catch (err) {
      error = errorText(err)
    } finally {
      saving = false
    }
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape' && calendarOpen) {
      e.stopPropagation()
      calendarOpen = false
      return
    }
    if ((e.ctrlKey || e.metaKey) && (e.key === 's' || e.key === 'Enter')) {
      e.preventDefault()
      save()
    } else if (e.key === 'Enter' && !e.shiftKey && (e.target as HTMLElement).tagName === 'INPUT') {
      e.preventDefault()
      save()
    }
  }

  async function pickDate(d: Date) {
    form.due = await api.FormatDue(d.toISOString())
    calendarOpen = false
    document.getElementById('task-due')?.focus()
  }
</script>

<Modal title={editing ? 'Edit task' : 'New task'} width={600} {close}>
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="form" onkeydown={onKey}>
    <div class="field">
      <label class="label" for="task-title">Title</label>
      <input
        id="task-title"
        class="input big"
        class:invalid={error && !form.title.trim()}
        bind:value={form.title}
        placeholder="What needs doing?"
        autocomplete="off"
        data-autofocus
      />
    </div>

    <div class="row">
      <div class="field">
        <label class="label" for="task-project">Project</label>
        <select id="task-project" class="input" bind:value={form.projectId}>
          {#each projects as p}<option value={p.id}>{p.name}</option>{/each}
        </select>
      </div>
      <div class="field due-field">
        <label class="label" for="task-due">Due</label>
        <div class="due-input" bind:this={dueBox}>
          <input
            id="task-due"
            class="input"
            class:invalid={!!due.error}
            bind:value={form.due}
            placeholder="today 9am, fri 15:00, in 3d…"
            autocomplete="off"
            onkeydown={(e) => {
              if (e.key === 'ArrowDown' && e.altKey) {
                e.preventDefault()
                openCalendar()
              }
            }}
          />
          <button class="icon-btn cal-btn" title="Open the calendar (alt+↓)" onclick={() => (calendarOpen ? (calendarOpen = false) : openCalendar())}>
            <Icon name="calendar" size={15} />
          </button>
          {#if calendarOpen}
            <div class="cal-pop" style:top="{calendarAt.top}px" style:left="{calendarAt.left}px">
              <Calendar
                value={due.at ? new Date(due.at) : null}
                pick={pickDate}
                clear={() => {
                  form.due = ''
                  calendarOpen = false
                  document.getElementById('task-due')?.focus()
                }}
                close={() => {
                  calendarOpen = false
                  document.getElementById('task-due')?.focus()
                }}
              />
            </div>
          {/if}
        </div>
        <div class="hint" class:danger-text={!!due.error}>{due.error || due.text || ' '}</div>
      </div>
    </div>

    <div class="field">
      <span class="label">Priority</span>
      <div class="segmented">
        {#each priorities as p}
          <button class:on={form.priority === p.value} onclick={() => (form.priority = p.value)}>
            <span class="mono p{p.value}">{p.marker}</span>
            {p.label}
          </button>
        {/each}
      </div>
    </div>

    <div class="row">
      <div class="field">
        <label class="label" for="task-tags">Tags</label>
        <input id="task-tags" class="input" bind:value={form.tags} placeholder="#work #home" autocomplete="off" />
      </div>
      <div class="field">
        <label class="label" for="task-agent">Agent</label>
        {#if agentLocked}
          <div class="input locked">
            {#if agentLocked === 'working' && task?.agent_run}
              {agents.find((a) => a.id === task.agent_run?.agent)?.name ?? task.agent_run.agent} · {agentStatusText(task.agent_run.status)}
            {:else}
              Task is done
            {/if}
          </div>
        {:else if !agents.some((a) => a.installed)}
          <div class="input locked">None installed</div>
        {:else}
          <select id="task-agent" class="input" class:invalid={noSource} bind:value={form.agent}>
            <option value="">None</option>
            {#each agents as a}
              <option value={a.id} disabled={!a.installed}>{a.name}{a.installed ? '' : ' (not installed)'}</option>
            {/each}
          </select>
        {/if}
        <div class="hint" class:danger-text={noSource} class:warn-text={!noSource && !!form.agent && fullAccess}>
          {#if noSource}
            {project?.name} has no source folder yet
          {:else if form.agent && fullAccess}
            <span title="Agents run with no permission prompts or sandbox. Change this in the project's agent settings."
              >⚠ {startsWhen}, with full access</span
            >
          {:else if form.agent}
            {startsWhen}
          {:else}
            {' '}
          {/if}
        </div>
      </div>
    </div>

    <div class="field">
      <label class="label" for="task-notes">Notes</label>
      <textarea id="task-notes" class="input" rows="6" bind:value={form.notes} placeholder="Details, links, a checklist (- [ ] item)…"></textarea>
    </div>

    {#if error}<div class="error">{error}</div>{/if}
  </div>

  {#snippet footer()}
    {#if confirmDiscard}
      <span class="discard">Discard your changes?</span>
      <button class="btn" onclick={() => (confirmDiscard = false)}>Keep editing</button>
      <button class="btn danger" onclick={() => (app.modal = null)}>Discard</button>
    {:else}
      <span class="keys muted"><kbd>ctrl</kbd>+<kbd>s</kbd> save · <kbd>esc</kbd> cancel</span>
      <button class="btn" onclick={close}>Cancel</button>
      <button class="btn primary" disabled={saving || noSource} onclick={save}>{saving ? 'Saving…' : form.agent && !agentLocked && startsNow && form.agent !== input.agent ? 'Save and start agent' : 'Save'}</button>
    {/if}
  {/snippet}
</Modal>

<style>
  .form {
    display: grid;
    gap: 14px;
  }
  .row {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 14px;
  }
  .input.big {
    height: 42px;
    font-size: 16px;
  }
  select.input {
    cursor: pointer;
  }
  select.input option {
    background: var(--raised);
  }
  .due-input {
    position: relative;
  }
  .due-input .input {
    padding-right: 38px;
  }
  .cal-btn {
    position: absolute;
    right: 4px;
    top: 4px;
  }
  .cal-pop {
    position: fixed;
    z-index: 55;
  }
  .hint {
    min-height: 18px;
    margin-top: 4px;
    font-size: 12px;
    color: var(--muted);
    white-space: pre;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  /* The scoped .hint colour would otherwise win over the global classes. */
  .hint.danger-text {
    color: var(--danger);
  }
  .hint.warn-text {
    color: var(--medium);
  }
  .locked {
    display: flex;
    align-items: center;
    color: var(--muted);
    background: var(--surface);
  }
  .segmented button {
    display: inline-flex;
    gap: 6px;
  }
  .error {
    padding: 8px 12px;
    border-radius: 7px;
    background: var(--danger-soft);
    color: var(--danger);
  }
  .keys {
    margin-right: auto;
    font-size: 12px;
  }
  .discard {
    margin-right: auto;
    color: var(--medium);
  }
</style>
