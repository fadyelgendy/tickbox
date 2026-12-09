<script lang="ts">
  // Names a new project, or renames a project or tag.
  import { app, reload, toast, errorText, selectProject } from '../lib/state.svelte'
  import { api } from '../lib/api'
  import Modal from './Modal.svelte'

  let { target, id, value }: { target: 'new-project' | 'project' | 'tag'; id: number; value: string } = $props()
  // svelte-ignore state_referenced_locally
  let name = $state(value)
  let error = $state('')

  // svelte-ignore state_referenced_locally
  const title = { 'new-project': 'New project', project: 'Rename project', tag: 'Rename tag' }[target]

  async function save() {
    const trimmed = name.trim().replace(/^#/, '')
    if (!trimmed) {
      error = 'Enter a name'
      return
    }
    try {
      if (target === 'new-project') {
        const project = await api.CreateProject(trimmed)
        app.modal = null
        toast('✓ Created ' + project.name)
        selectProject(project.id)
        return
      }
      if (target === 'project') {
        const msg = await api.RenameProject(id, trimmed)
        app.modal = null
        toast(msg)
      } else {
        const old = app.snap?.tags.find((t) => t.id === id)?.name
        const msg = await api.RenameTag(id, trimmed)
        if (old && app.query.tag === old) app.query.tag = trimmed.toLowerCase()
        app.modal = null
        toast(msg)
      }
      await reload()
    } catch (err) {
      error = errorText(err)
    }
  }
</script>

<Modal {title} width={400} close={() => (app.modal = null)}>
  <input
    class="input"
    class:invalid={!!error}
    bind:value={name}
    placeholder={target === 'tag' ? 'tag-name' : 'Project name'}
    maxlength={40}
    onkeydown={(e) => e.key === 'Enter' && save()}
    data-autofocus
  />
  {#if error}<div class="err danger-text">{error}</div>{/if}
  {#snippet footer()}
    <button class="btn" onclick={() => (app.modal = null)}>Cancel</button>
    <button class="btn primary" onclick={save}>{target === 'new-project' ? 'Create' : 'Rename'}</button>
  {/snippet}
</Modal>

<style>
  .err {
    margin-top: 8px;
    font-size: 13px;
  }
</style>
