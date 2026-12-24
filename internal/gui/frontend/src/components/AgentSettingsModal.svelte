<script lang="ts">
  import { app, reload, toast, errorText } from '../lib/state.svelte'
  import { api, AgentSettingsInput, type AgentKind } from '../lib/api'
  import Modal from './Modal.svelte'
  import Icon from './Icon.svelte'

  let { agent }: { agent: AgentKind } = $props()

  // svelte-ignore state_referenced_locally
  const initial = agent.settings ?? {
    agent_id: agent.id,
    enabled: true,
    binary_path: '',
    model: '',
    effort: '',
    extra_args: '',
    instructions: '',
  }
  // svelte-ignore state_referenced_locally
  let enabled = $state(initial.enabled !== false)
  // svelte-ignore state_referenced_locally
  let binaryPath = $state(initial.binary_path ?? '')
  // svelte-ignore state_referenced_locally
  let modelName = $state(initial.model ?? '')
  // svelte-ignore state_referenced_locally
  let effort = $state(initial.effort ?? '')
  // svelte-ignore state_referenced_locally
  let extraArgs = $state(initial.extra_args ?? '')
  // svelte-ignore state_referenced_locally
  let instructions = $state(initial.instructions ?? '')
  let error = $state('')
  let saving = $state(false)
  let resetting = $state(false)

  const modelPresets = $derived(
    agent.id === 'claude'
      ? ['sonnet', 'opus', 'haiku']
      : agent.id === 'codex'
        ? ['gpt-5.4', 'gpt-5.3-codex', 'o3']
        : [],
  )

  const effortOptions = $derived(
    agent.id === 'claude'
      ? [
          { value: '', label: 'CLI default' },
          { value: 'low', label: 'Low' },
          { value: 'medium', label: 'Medium' },
          { value: 'high', label: 'High' },
          { value: 'xhigh', label: 'Extra high' },
          { value: 'max', label: 'Max' },
        ]
      : [
          { value: '', label: 'CLI default' },
          { value: 'low', label: 'Low' },
          { value: 'medium', label: 'Medium' },
          { value: 'high', label: 'High' },
          { value: 'xhigh', label: 'Extra high' },
        ],
  )

  const hasOverrides = $derived(
    !enabled ||
      !!binaryPath.trim() ||
      !!modelName.trim() ||
      !!effort ||
      !!extraArgs.trim() ||
      !!instructions.trim(),
  )

  async function browseBinary() {
    try {
      const picked = await api.ChooseBinary(binaryPath || agent.path || '')
      if (picked) binaryPath = picked
    } catch (err) {
      error = errorText(err)
    }
  }

  async function save() {
    if (saving || resetting) return
    saving = true
    error = ''
    try {
      const msg = await api.SaveAgentSettings(
        new AgentSettingsInput({
          agentId: agent.id,
          enabled,
          binaryPath,
          model: modelName,
          effort,
          extraArgs,
          instructions,
        }),
      )
      app.modal = null
      toast(msg)
      await reload()
    } catch (err) {
      error = errorText(err)
    } finally {
      saving = false
    }
  }

  async function resetDefaults() {
    if (saving || resetting) return
    resetting = true
    error = ''
    try {
      const msg = await api.ResetAgentSettings(agent.id)
      app.modal = null
      toast(msg)
      await reload()
    } catch (err) {
      error = errorText(err)
    } finally {
      resetting = false
    }
  }
</script>

<Modal
  title="{agent.name} settings"
  subtitle="Leave fields blank to use {agent.binary}'s own defaults."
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
    <label class="toggle-card">
      <div>
        <div class="toggle-title">Enable {agent.name}</div>
        <div class="muted small">Offer this agent in the task form and assign picker.</div>
      </div>
      <input type="checkbox" class="switch" bind:checked={enabled} />
    </label>

    <div class="field">
      <label class="label" for="agent-binary">Binary path</label>
      <div class="path-row">
        <input
          id="agent-binary"
          class="input mono"
          bind:value={binaryPath}
          placeholder={agent.detectedPath || agent.binary}
          autocomplete="off"
        />
        <button type="button" class="btn" onclick={browseBinary}>
          <Icon name="folder" size={14} /> Browse…
        </button>
      </div>
      <div class="hint muted">
        {#if agent.detectedPath}
          Leave blank to auto-detect on PATH (<span class="mono">{agent.detectedPath}</span>).
        {:else}
          Not found on PATH — leave blank for auto-detection or point to a custom executable.
        {/if}
      </div>
    </div>

    <div class="row">
      <div class="field">
        <label class="label" for="agent-model">Model</label>
        <input
          id="agent-model"
          class="input mono"
          bind:value={modelName}
          placeholder={agent.id === 'claude' ? 'e.g. sonnet, opus' : 'e.g. gpt-5.4, o3'}
          autocomplete="off"
        />
        {#if modelPresets.length}
          <div class="chips">
            <button type="button" class="chip" class:on={!modelName.trim()} onclick={() => (modelName = '')}>Default</button>
            {#each modelPresets as preset}
              <button
                type="button"
                class="chip mono"
                class:on={modelName.trim() === preset}
                onclick={() => (modelName = preset)}>{preset}</button
              >
            {/each}
          </div>
        {/if}
      </div>
      <div class="field">
        <label class="label" for="agent-effort">Reasoning effort</label>
        <select id="agent-effort" class="input" bind:value={effort}>
          {#each effortOptions as opt}
            <option value={opt.value}>{opt.label}</option>
          {/each}
        </select>
        <div class="hint muted">
          {agent.id === 'claude' ? 'Passed via --effort.' : 'Passed via model_reasoning_effort.'}
        </div>
      </div>
    </div>

    <div class="field">
      <label class="label" for="agent-extra">Extra CLI flags</label>
      <input
        id="agent-extra"
        class="input mono"
        bind:value={extraArgs}
        placeholder={agent.id === 'claude' ? '--max-budget-usd 5' : '--profile work'}
        autocomplete="off"
      />
      <div class="hint muted">Optional space-separated arguments appended when TickBox runs {agent.name}. Quotes are supported.</div>
    </div>

    <div class="field">
      <label class="label" for="agent-instructions">Default instructions</label>
      <textarea
        id="agent-instructions"
        class="input"
        rows="5"
        bind:value={instructions}
        placeholder="Optional instructions for {agent.name} across all projects (project rules take precedence)…"
      ></textarea>
    </div>

    {#if error}<div class="error">{error}</div>{/if}
  </div>

  {#snippet footer()}
    {#if hasOverrides}
      <button type="button" class="btn ghost reset-btn" disabled={saving || resetting} onclick={resetDefaults}>
        <Icon name="rotate-ccw" size={13} /> Reset defaults
      </button>
    {/if}
    <span class="keys muted"><kbd>ctrl</kbd>+<kbd>s</kbd> save</span>
    <button type="button" class="btn" onclick={() => (app.modal = null)}>Cancel</button>
    <button type="button" class="btn primary" disabled={saving || resetting} onclick={save}>
      {saving ? 'Saving…' : 'Save'}
    </button>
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
  .toggle-card {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 11px 13px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface);
    cursor: pointer;
  }
  .toggle-title {
    font-size: 13.5px;
    font-weight: 600;
    color: var(--bright);
  }
  .small {
    font-size: 12px;
    margin-top: 2px;
  }
  .switch {
    appearance: none;
    position: relative;
    flex: none;
    width: 38px;
    height: 22px;
    margin: 0;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border-strong);
    background: var(--bg);
    cursor: pointer;
    transition: background 0.14s, border-color 0.14s;
  }
  .switch::after {
    content: '';
    position: absolute;
    top: 2px;
    left: 2px;
    width: 16px;
    height: 16px;
    border-radius: 50%;
    background: var(--muted);
    transition: transform 0.14s, background 0.14s;
  }
  .switch:checked {
    background: var(--accent);
    border-color: var(--accent);
  }
  .switch:checked::after {
    transform: translateX(16px);
    background: var(--on-accent);
  }
  .path-row {
    display: flex;
    gap: 8px;
  }
  .path-row .input {
    flex: 1;
    min-width: 0;
  }
  .hint {
    margin-top: 5px;
    font-size: 12px;
    line-height: 1.4;
    word-break: break-all;
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
    margin-top: 6px;
  }
  .chip {
    height: 22px;
    padding: 0 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface);
    color: var(--muted);
    font-size: 11.5px;
    cursor: pointer;
  }
  .chip:hover {
    color: var(--text);
    border-color: var(--border-strong);
  }
  .chip.on {
    border-color: var(--accent);
    background: var(--accent-soft);
    color: var(--accent);
  }
  .error {
    padding: 8px 12px;
    border-radius: var(--radius-sm);
    background: var(--danger-soft);
    color: var(--danger);
    font-size: 13px;
  }
  .reset-btn {
    color: var(--muted);
  }
  .keys {
    margin-right: auto;
    font-size: 12px;
  }
</style>
