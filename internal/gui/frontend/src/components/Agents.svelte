<script lang="ts">
  import { app, reload, installAgent, refreshAgents, openAgentSettings } from '../lib/state.svelte'
  import type { AgentKind } from '../lib/api'
  import Icon from './Icon.svelte'

  const agents = $derived(app.snap?.agents ?? [])
  const installedCount = $derived(agents.filter((a) => a.installed).length)
  const configuredCount = $derived(
    agents.filter((a) => isConfigured(a)).length,
  )

  function hostOf(rawUrl: string): string {
    try {
      const u = new URL(rawUrl)
      return u.host + (u.pathname === '/' ? '' : u.pathname)
    } catch {
      return rawUrl
    }
  }

  function openInstall(agent: AgentKind) {
    installAgent(agent)
  }

  function settingsFor(agent: AgentKind) {
    openAgentSettings(agent)
  }

  function isConfigured(agent: AgentKind): boolean {
    const s = agent.settings
    if (!s) return false
    return (
      s.enabled === false ||
      !!s.binary_path?.trim() ||
      !!s.model?.trim() ||
      !!s.effort?.trim() ||
      !!s.extra_args?.trim() ||
      !!s.instructions?.trim()
    )
  }
</script>

<svelte:window onfocus={() => reload()} />

<div class="agents-screen">
  <div class="wrap">
    <div class="head">
      <div>
        <h1>Agents</h1>
        <div class="sub muted">
          AI coding agents available in TickBox · {installedCount} of {agents.length} installed
          {#if configuredCount > 0}· {configuredCount} configured{/if}
        </div>
      </div>
      <div class="actions">
        <button class="btn" onclick={refreshAgents} title="Re-check which agents are installed on this machine (r)">
          <Icon name="refresh" size={14} /> Check again
        </button>
      </div>
    </div>

    <div class="cards" role="list" aria-label="Available agents">
      {#each agents as agent (agent.id)}
        <article class="card" class:installed={agent.installed} role="listitem">
          <div class="card-top">
            <div class="identity">
              <span class="avatar" class:installed={agent.installed}>
                <Icon name="bot" size={18} />
              </span>
              <div class="title-block">
                <h2>{agent.name}</h2>
                <span class="cmd mono">{agent.binary}</span>
              </div>
            </div>

            <div class="card-actions">
              {#if agent.settings?.enabled === false}
                <span class="badge off" title="Disabled in agent settings">
                  <Icon name="x" size={13} /> Disabled
                </span>
              {:else if agent.installed}
                <span class="badge" title="Found on this machine">
                  <Icon name="check" size={13} /> Installed
                </span>
              {:else}
                <button
                  class="btn primary"
                  onclick={() => openInstall(agent)}
                  title="Open {agent.installUrl}"
                >
                  <Icon name="external" size={14} /> Install
                </button>
              {/if}
              <button
                class="btn small settings-btn"
                onclick={() => settingsFor(agent)}
                title="Configure {agent.name}: model, effort, binary, instructions"
              >
                <Icon name="sliders" size={13} /> Settings
              </button>
            </div>
          </div>

          <p class="desc">{agent.description}</p>

          <div class="meta">
            {#if agent.installed}
              <span class="meta-label">Location</span>
              <span class="mono path" title={agent.path || agent.binary}>{agent.path || `Found on PATH (${agent.binary})`}</span>
            {:else}
              <span class="meta-label">Status</span>
              <span class="muted">Not found on PATH</span>
              {#if agent.installUrl}
                <span class="dot" aria-hidden="true">·</span>
                <span class="mono url" title={agent.installUrl}>{hostOf(agent.installUrl)}</span>
              {/if}
            {/if}
          </div>

          {#if isConfigured(agent)}
            <div class="config-chips">
              {#if agent.settings.model}<span class="chip mono" title="Model">model: {agent.settings.model}</span>{/if}
              {#if agent.settings.effort}<span class="chip mono" title="Reasoning effort">effort: {agent.settings.effort}</span>{/if}
              {#if agent.settings.binary_path}<span class="chip mono" title="Custom binary">custom binary</span>{/if}
              {#if agent.settings.instructions}<span class="chip" title="Has default instructions">instructions</span>{/if}
              {#if agent.settings.extra_args}<span class="chip mono" title={agent.settings.extra_args}>+ flags</span>{/if}
            </div>
          {/if}
        </article>
      {/each}
    </div>

    <p class="info-notice session-banner">
      <Icon name="info" size={15} />
      <span>
        <strong>Session separation is enabled by default:</strong> each task runs in its own separate agent session to
        avoid context poisoning across tasks. You can choose between <strong>Separate session</strong> and
        <strong>Same session</strong> in each project's <strong>Agent settings</strong>.
      </span>
    </p>

    <p class="tip muted">
      Agents can be assigned to tasks with <kbd>A</kbd> or in the task form once the project has a source folder in its agent
      settings. Each agent's <strong>Settings</strong> lets you pick a model, reasoning effort, a custom binary, extra CLI
      flags and default instructions. After installing a new agent, click <strong>Check again</strong>.
    </p>
  </div>
</div>

<style>
  .agents-screen {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
  }
  .wrap {
    max-width: 860px;
    margin: 0 auto;
    padding: 0 24px 28px;
  }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    padding: 24px 0 18px;
  }
  .actions {
    display: flex;
    gap: 8px;
    align-items: center;
  }
  h1 {
    margin: 0;
    font-size: 21px;
    font-weight: 700;
    color: var(--bright);
    letter-spacing: -0.01em;
  }
  .sub {
    margin-top: 3px;
    font-size: 13px;
  }
  .cards {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
    gap: 14px;
  }
  .card {
    display: flex;
    flex-direction: column;
    gap: 12px;
    padding: 18px;
    border-radius: var(--radius);
    border: 1px solid var(--border);
    background: var(--surface);
    transition: border-color 0.14s ease;
  }
  .card:hover {
    border-color: var(--border-strong);
  }
  .card.installed {
    border-color: color-mix(in srgb, var(--low) 35%, var(--border));
  }
  .card-top {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }
  .card-actions {
    display: flex;
    align-items: center;
    gap: 6px;
    flex: none;
  }
  .settings-btn {
    height: 26px;
    padding: 0 8px;
  }
  .identity {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .avatar {
    flex: none;
    display: grid;
    place-items: center;
    width: 38px;
    height: 38px;
    border-radius: 9px;
    background: var(--raised);
    border: 1px solid var(--border);
    color: var(--muted);
  }
  .avatar.installed {
    background: color-mix(in srgb, var(--low) 14%, var(--raised));
    border-color: color-mix(in srgb, var(--low) 35%, var(--border));
    color: var(--low);
  }
  .title-block {
    min-width: 0;
  }
  h2 {
    margin: 0;
    font-size: 15.5px;
    font-weight: 650;
    color: var(--bright);
    line-height: 1.25;
  }
  .cmd {
    font-size: 12px;
    color: var(--muted);
  }
  .badge {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 28px;
    padding: 0 10px;
    border-radius: 999px;
    border: 1px solid color-mix(in srgb, var(--low) 40%, var(--border));
    background: color-mix(in srgb, var(--low) 14%, transparent);
    color: var(--low);
    font-size: 12.5px;
    font-weight: 600;
    white-space: nowrap;
  }
  .badge.off {
    border-color: var(--border);
    background: var(--surface);
    color: var(--muted);
  }
  .desc {
    margin: 0;
    color: var(--text);
    font-size: 13.5px;
    line-height: 1.5;
  }
  .meta {
    display: flex;
    align-items: center;
    gap: 7px;
    min-width: 0;
    margin-top: auto;
    padding-top: 10px;
    border-top: 1px solid var(--border);
    font-size: 12px;
  }
  .meta-label {
    flex: none;
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--faint);
  }
  .path,
  .url {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--muted);
  }
  .dot {
    color: var(--faint);
  }
  .tip {
    margin: 18px 0 0;
    font-size: 12.5px;
    line-height: 1.55;
  }
  .session-banner {
    margin: 16px 0 0;
  }
  .tip strong {
    color: var(--text);
    font-weight: 600;
  }
  .config-chips {
    display: flex;
    flex-wrap: wrap;
    gap: 5px;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    height: 20px;
    padding: 0 7px;
    border-radius: 999px;
    border: 1px solid color-mix(in srgb, var(--accent) 30%, transparent);
    background: color-mix(in srgb, var(--accent) 10%, transparent);
    color: var(--accent);
    font-size: 11px;
    white-space: nowrap;
  }
</style>
