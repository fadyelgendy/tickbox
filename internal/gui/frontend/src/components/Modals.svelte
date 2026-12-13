<script lang="ts">
  import { app, act, filterTag } from '../lib/state.svelte'
  import { api, type AgentKind, type Project, type Tag, type Task } from '../lib/api'
  import TaskForm from './TaskForm.svelte'
  import Confirm from './Confirm.svelte'
  import NameDialog from './NameDialog.svelte'
  import Picker from './Picker.svelte'
  import ProjectSettings from './ProjectSettings.svelte'
  import AgentSettingsModal from './AgentSettingsModal.svelte'
  import LogViewer from './LogViewer.svelte'
  import TimeReport from './TimeReport.svelte'
  import Help from './Help.svelte'
  import AttachmentPreview from './AttachmentPreview.svelte'
  import Icon from './Icon.svelte'
  import UpdateDialog from './UpdateDialog.svelte'
  import SkillPicker from './SkillPicker.svelte'

  const close = () => (app.modal = null)

  // Skills picked in the assign dialog; saved on the task when an agent is
  // chosen.
  let agentSkills = $state<string[]>([])
  let agentSkillsFor = 0
  $effect(() => {
    const m = app.modal
    if (m?.kind === 'agent' && m.task.id !== agentSkillsFor) {
      agentSkillsFor = m.task.id
      agentSkills = [...(m.task.skills ?? [])]
    } else if (m?.kind !== 'agent') {
      agentSkillsFor = 0
    }
  })

  function sameSkills(a: string[], b: string[] | undefined): boolean {
    return JSON.stringify(a) === JSON.stringify(b ?? [])
  }

  // The agents to offer, led by resuming the last run when it was stopped
  // or interrupted part way.
  type AgentChoice = AgentKind & { resume?: boolean }
  function agentChoices(task: Task): AgentChoice[] {
    const agents = app.snap?.agents ?? []
    const run = task.agent_run
    if (!run?.resumable) return agents
    const kind = agents.find((a) => a.id === run.agent)
    return [{ ...(kind ?? { id: run.agent, name: run.agent, installed: false }), name: `Resume ${kind?.name ?? run.agent}`, resume: true } as AgentChoice, ...agents]
  }
</script>

{#if app.modal}
  {@const m = app.modal}
  {#if m.kind === 'form'}
    <TaskForm input={m.input} agentLocked={m.agentLocked} />
  {:else if m.kind === 'confirm'}
    <Confirm title={m.title} text={m.text} confirm={m.confirm} run={m.run} />
  {:else if m.kind === 'name'}
    <NameDialog target={m.target} id={m.id} value={m.value} />
  {:else if m.kind === 'settings'}
    <ProjectSettings project={m.project} />
  {:else if m.kind === 'agent-settings'}
    <AgentSettingsModal agent={m.agent} />
  {:else if m.kind === 'log'}
    <LogViewer runId={m.runId} title={m.title} />
  {:else if m.kind === 'report'}
    <TimeReport />
  {:else if m.kind === 'help'}
    <Help />
  {:else if m.kind === 'preview'}
    <AttachmentPreview taskId={m.taskId} attachmentId={m.attachmentId} />
  {:else if m.kind === 'move'}
    <Picker
      title="Move to project"
      subtitle={`“${m.task.title}”`}
      items={app.snap?.projects ?? []}
      label={(p: Project) => p.name}
      disabled={(p: Project) => p.id === m.task.project_id}
      pick={(p: Project) => {
        const id = m.task.id // read before closing clears the dialog state
        close()
        act(() => api.MoveTask(id, p.id), { undo: true })
      }}
      {close}
    >
      {#snippet row(p: Project)}
        <Icon name="folder" size={15} />
        <span class="grow">{p.name}</span>
        {#if p.id === m.task.project_id}<span class="muted small">current</span>{/if}
      {/snippet}
    </Picker>
  {:else if m.kind === 'agent'}
    <Picker
      title="Assign an agent"
      subtitle={`“${m.task.title}”`}
      items={agentChoices(m.task)}
      label={(a: AgentChoice) => a.name}
      disabled={(a: AgentChoice) => !a.installed || a.settings?.enabled === false}
      placeholder="Choose an agent…"
      pick={(a: AgentChoice) => {
        const id = m.task.id // read before closing clears the dialog state
        const skills = [...agentSkills]
        const changed = !sameSkills(skills, m.task.skills)
        close()
        act(async () => {
          if (changed) await api.SetTaskSkills(id, skills)
          return a.resume ? api.ResumeAgent(id) : api.StartAgent(id, a.id)
        })
      }}
      {close}
    >
      {#snippet row(a: AgentChoice)}
        <Icon name={a.resume ? 'play' : 'bot'} size={15} />
        <span class="grow">{a.name}</span>
        {#if !a.installed}<span class="muted small">not installed</span>{:else if a.settings?.enabled === false}<span class="muted small">disabled</span>{:else if a.resume}<span class="muted small">where it left off</span>{:else if a.id === m.task.pending_agent}<span class="muted small">queued</span>{:else if m.task.agent_run?.resumable}<span class="muted small">start over</span>{/if}
      {/snippet}
      {#snippet note()}
        {@const project = app.snap?.projects.find((p) => p.id === m.task.project_id)}
        <div class="skills-field">
          <label class="label" for="agent-skills">Skills</label>
          <SkillPicker bind:value={agentSkills} projectId={m.task.project_id} id="agent-skills" />
        </div>
        {#if m.task.status !== 'in_progress'}
          <p class="muted small">Starts when you start the task, so you can still edit it first.</p>
        {/if}
        {#if project?.agent_access === 'guarded'}
          <p class="muted small">Guarded: works on its own, but risky actions are blocked.</p>
        {:else}
          <p class="warning">
            <Icon name="alert" size={15} />
            <span
              >Runs with <strong>full access</strong>: no permission prompts or sandbox, so it can run any command and change
              any file you can. Change this in {project?.name ?? 'the project'}'s agent settings.</span
            >
          </p>
        {/if}
        {#if project?.agent_session === 'same'}
          <p class="muted small session-note">
            Runs in the <strong>same session</strong>: reuses this project's previous agent conversation across tasks.
            Change this in {project?.name ?? 'the project'}'s agent settings.
          </p>
        {:else}
          <p class="info-notice session-note">
            <Icon name="info" size={15} />
            <span
              >Runs in a <strong>separate session</strong> (default) to avoid context poisoning between tasks. Change
              this in {project?.name ?? 'the project'}'s agent settings.</span
            >
          </p>
        {/if}
      {/snippet}
    </Picker>
  {:else if m.kind === 'tag-filter'}
    <Picker
      title="Filter by tag"
      items={app.snap?.tags ?? []}
      label={(t: Tag) => t.name}
      pick={(t: Tag) => {
        close()
        const active = app.kanbanOpen ? app.kanbanTag : app.query.tag
        if (active !== t.name) filterTag(t)
      }}
      {close}
    >
      {#snippet row(t: Tag)}
        <span class="tag" style:--tag={t.color}>#{t.name}</span>
        {#if (app.kanbanOpen ? app.kanbanTag : app.query.tag) === t.name}<span class="muted small">current</span>{/if}
      {/snippet}
    </Picker>
  {/if}
{:else if app.update && app.updateShown}
  <UpdateDialog info={app.update} />
{/if}

<style>
  .grow {
    flex: 1;
  }
  .small {
    font-size: 12px;
  }
  .skills-field {
    margin-bottom: 10px;
  }
  .session-note {
    margin: 8px 0 0;
  }
</style>
