<script lang="ts">
  // A project's agent settings. With no project it creates one: a name on
  // top, then the same settings, so a new project is set up in one step.
  import { app, reload, toast, errorText, selectProject } from '../lib/state.svelte'
  import { api, type Project } from '../lib/api'
  import Modal from './Modal.svelte'
  import Icon from './Icon.svelte'

  let { project }: { project: Project | null } = $props()
  // svelte-ignore state_referenced_locally
  const creating = !project
  let name = $state('')
  // svelte-ignore state_referenced_locally
  let source = $state(project?.source_path ?? '')
  // svelte-ignore state_referenced_locally
  let access = $state<'full' | 'guarded'>(project?.agent_access === 'guarded' ? 'guarded' : 'full')
  // svelte-ignore state_referenced_locally
  let session = $state<'separate' | 'same'>(project?.agent_session === 'same' ? 'same' : 'separate')
  // svelte-ignore state_referenced_locally
  let rules = $state(project?.agent_rules ?? '')
  let nameError = $state('')
  let error = $state('')
  let saving = $state(false)

  async function browse() {
    try {
      const path = await api.ChooseFolder(source)
      if (path) source = path
    } catch (err) {
      error = errorText(err)
    }
  }

  async function save() {
    error = ''
    nameError = ''
    if (creating) {
      const trimmed = name.trim().replace(/\s+/g, ' ')
      if (!trimmed) {
        nameError = 'Enter a name'
        return
      }
      saving = true
      try {
        const created = await api.CreateProjectWithSettings(trimmed, source, rules, access, session)
        app.modal = null
        toast('✓ Created ' + created.name)
        selectProject(created.id)
      } catch (err) {
        const text = errorText(err)
        if (/name|exists/i.test(text)) nameError = text
        else error = text
      } finally {
        saving = false
      }
      return
    }
    if (!project) return
    saving = true
    try {
      toast(await api.SaveProjectSettings(project.id, source, rules, access, session))
      app.modal = null
      await reload()
    } catch (err) {
      error = errorText(err)
    } finally {
      saving = false
    }
  }
</script>

<Modal
  title={creating ? 'New project' : 'Agent settings'}
  subtitle={creating ? 'Agent settings are optional; you can change them later.' : project?.name}
  width={600}
  close={() => (app.modal = null)}
>
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div
    class="form"
    onkeydown={(e) => {
      if ((e.ctrlKey || e.metaKey) && e.key === 's') {
        e.preventDefault()
        save()
      }
    }}
  >
    {#if creating}
      <div>
        <label class="label" for="name">Name</label>
        <input
          id="name"
          class="input"
          class:invalid={!!nameError}
          bind:value={name}
          placeholder="Project name"
          maxlength={40}
          autocomplete="off"
          onkeydown={(e) => e.key === 'Enter' && save()}
          data-autofocus
        />
        {#if nameError}<p class="hint danger-text">{nameError}</p>{/if}
      </div>
    {/if}
    <div>
      <label class="label" for="source">Source folder</label>
      <div class="pick">
        <input
          id="source"
          class="input mono"
          bind:value={source}
          placeholder="~/code/my-project"
          autocomplete="off"
          spellcheck="false"
          data-autofocus={!creating || undefined}
        />
        <button class="btn" onclick={browse}><Icon name="folder" size={14} /> Browse…</button>
      </div>
      <p class="hint">The folder holding the project's code. Agents assigned to its tasks work here.</p>
    </div>
    <div>
      <span class="label" id="access-label">Agent access</span>
      <div class="segmented" role="radiogroup" aria-labelledby="access-label">
        <button role="radio" aria-checked={access === 'full'} class:on={access === 'full'} onclick={() => (access = 'full')}>
          Full access
        </button>
        <button role="radio" aria-checked={access === 'guarded'} class:on={access === 'guarded'} onclick={() => (access = 'guarded')}>
          Guarded
        </button>
      </div>
      {#if access === 'full'}
        <p class="warning access-note">
          <Icon name="alert" size={15} />
          <span>
            Agents run with no permission prompts and no sandbox: they can run any command and change any file you can,
            inside or outside the source folder. This is the default. Choose Guarded to have risky actions blocked.
          </span>
        </p>
      {:else}
        <p class="hint">
          Agents work on their own, but risky actions are blocked: Claude Code uses its auto permission mode, Codex its
          workspace sandbox. Some tasks may stop short when an action is refused.
        </p>
      {/if}
    </div>
    <div>
      <span class="label" id="session-label">Agent session</span>
      <div class="session-options" role="radiogroup" aria-labelledby="session-label">
        <button
          type="button"
          class="session-card"
          role="radio"
          aria-checked={session === 'separate'}
          class:on={session === 'separate'}
          onclick={() => (session = 'separate')}
        >
          <div class="session-card-head">
            <span class="radio-dot" aria-hidden="true"></span>
            <strong>Separate session</strong>
            <span class="default-pill">Default</span>
          </div>
          <p>
            Starts a fresh agent session for each task so earlier tasks don't leak into or poison the context of new
            ones. Stopped or interrupted tasks still resume their own session.
          </p>
        </button>
        <button
          type="button"
          class="session-card"
          role="radio"
          aria-checked={session === 'same'}
          class:on={session === 'same'}
          onclick={() => (session = 'same')}
        >
          <div class="session-card-head">
            <span class="radio-dot" aria-hidden="true"></span>
            <strong>Same session</strong>
          </div>
          <p>
            Reuses one shared session per agent across tasks in this project so the agent retains previous conversation
            context and decisions (may accumulate or drift context over time).
          </p>
        </button>
      </div>
      {#if session === 'separate'}
        <p class="info-notice access-note">
          <Icon name="info" size={15} />
          <span>
            Session separation is enabled by default so every task starts with clean context and avoids context
            poisoning.
          </span>
        </p>
      {/if}
    </div>
    <div>
      <label class="label" for="rules">Rules for agents</label>
      <textarea
        id="rules"
        class="input"
        rows={creating ? 4 : 6}
        bind:value={rules}
        placeholder={'Run the tests before finishing.\nDon\'t touch the migrations folder.'}
      ></textarea>
      <p class="hint">Included with every task an agent works on in this project.</p>
    </div>
    {#if error}<div class="error">{error}</div>{/if}
  </div>
  {#snippet footer()}
    <button class="btn" onclick={() => (app.modal = null)}>Cancel</button>
    <button class="btn primary" disabled={saving} onclick={save}>{creating ? 'Create project' : 'Save'}</button>
  {/snippet}
</Modal>

<style>
  .form {
    display: grid;
    gap: 16px;
  }
  .pick {
    display: flex;
    gap: 8px;
  }
  .pick .btn {
    height: 36px;
  }
  .hint {
    margin: 6px 0 0;
    font-size: 12.5px;
    color: var(--muted);
  }
  .access-note {
    margin: 8px 0 0;
  }
  .session-options {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
  }
  .session-card {
    display: flex;
    flex-direction: column;
    gap: 6px;
    padding: 10px 12px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface);
    color: var(--text);
    text-align: left;
    cursor: pointer;
    transition: border-color 0.14s ease, background 0.14s ease;
  }
  .session-card:hover {
    border-color: var(--border-strong);
  }
  .session-card.on {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent) 8%, var(--surface));
  }
  .session-card-head {
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: 13px;
    color: var(--bright);
  }
  .radio-dot {
    flex: none;
    width: 12px;
    height: 12px;
    border-radius: 50%;
    border: 2px solid var(--muted);
  }
  .session-card.on .radio-dot {
    border-color: var(--accent);
    background: var(--accent);
    box-shadow: inset 0 0 0 2px var(--surface);
  }
  .default-pill {
    margin-left: auto;
    padding: 1px 6px;
    border-radius: var(--radius-sm);
    font-size: 10.5px;
    font-weight: 600;
    color: var(--info);
    background: color-mix(in srgb, var(--info) 16%, transparent);
    border: 1px solid color-mix(in srgb, var(--info) 35%, transparent);
  }
  .session-card p {
    margin: 0;
    font-size: 12px;
    line-height: 1.45;
    color: var(--muted);
  }
  .session-card.on p {
    color: var(--text);
  }
  .error {
    padding: 8px 12px;
    border-radius: var(--radius-sm);
    background: var(--danger-soft);
    color: var(--danger);
  }
</style>
