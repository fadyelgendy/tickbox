<script lang="ts">
  // An agent log with syntax highlighting. The backend splits the log into
  // spans (tickbox notes, tool calls, commands, errors, diffs, code); each
  // kind gets a colour here. Falls back to plain text when there are none.
  import type { AgentLog } from '../lib/api'

  let { log, placeholder }: { log: AgentLog | null; placeholder: string } = $props()
</script>

{#if !log}{placeholder}{:else if log.spans?.length}{#each log.spans as span}{#if span.k}<span class="k-{span.k}">{span.t}</span>{:else}{span.t}{/if}{/each}{:else}{log.content}{/if}

<style>
  .k-meta,
  .k-tool,
  .k-section {
    color: var(--accent);
    font-weight: 600;
  }
  .k-note,
  .k-output {
    color: var(--muted);
  }
  .k-ok,
  .k-added {
    color: var(--low);
  }
  .k-warn,
  .k-code {
    color: var(--medium);
  }
  .k-error,
  .k-removed {
    color: var(--danger);
  }
  .k-command,
  .k-hunk {
    color: var(--info);
  }
  .k-arg {
    color: var(--text);
  }
  .k-strong {
    color: var(--bright);
    font-weight: 600;
  }
  .k-added {
    background: color-mix(in srgb, var(--low) 9%, transparent);
  }
  .k-removed {
    background: color-mix(in srgb, var(--danger) 9%, transparent);
  }
  .k-error {
    font-weight: 500;
  }
</style>
