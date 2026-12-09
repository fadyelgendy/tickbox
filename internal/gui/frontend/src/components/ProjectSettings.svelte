<script lang="ts">
  import { app, reload, toast, errorText } from '../lib/state.svelte'
  import { api, type Project } from '../lib/api'
  import Modal from './Modal.svelte'
  import Icon from './Icon.svelte'

  let { project }: { project: Project } = $props()
  // svelte-ignore state_referenced_locally
  let source = $state(project.source_path ?? '')
  // svelte-ignore state_referenced_locally
  let rules = $state(project.agent_rules ?? '')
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
    saving = true
    error = ''
    try {
      toast(await api.SaveProjectSettings(project.id, source, rules))
      app.modal = null
      await reload()
    } catch (err) {
      error = errorText(err)
    } finally {
      saving = false
    }
  }
</script>

<Modal title="Agent settings" subtitle={project.name} width={600} close={() => (app.modal = null)}>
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
          data-autofocus
        />
        <button class="btn" onclick={browse}><Icon name="folder" size={14} /> Browse…</button>
      </div>
      <p class="hint">The folder holding the project's code. Agents assigned to its tasks work here.</p>
    </div>
    <div>
      <label class="label" for="rules">Rules for agents</label>
      <textarea
        id="rules"
        class="input"
        rows="9"
        bind:value={rules}
        placeholder={'Run the tests before finishing.\nDon\'t touch the migrations folder.'}
      ></textarea>
      <p class="hint">Included with every task an agent works on in this project.</p>
    </div>
    {#if error}<div class="error">{error}</div>{/if}
  </div>
  {#snippet footer()}
    <button class="btn" onclick={() => (app.modal = null)}>Cancel</button>
    <button class="btn primary" disabled={saving} onclick={save}>Save</button>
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
  .error {
    padding: 8px 12px;
    border-radius: 7px;
    background: var(--danger-soft);
    color: var(--danger);
  }
</style>
