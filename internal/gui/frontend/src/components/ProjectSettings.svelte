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
        const created = await api.CreateProjectWithSettings(trimmed, source, rules, access)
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
      toast(await api.SaveProjectSettings(project.id, source, rules, access))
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
      <label class="label" for="rules">Rules for agents</label>
      <textarea
        id="rules"
        class="input"
        rows={creating ? 6 : 9}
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
  .error {
    padding: 8px 12px;
    border-radius: 7px;
    background: var(--danger-soft);
    color: var(--danger);
  }
</style>
