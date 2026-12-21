<script lang="ts">
  import { app } from '../lib/state.svelte'
  import Modal from './Modal.svelte'

  const groups: { title: string; keys: [string, string][] }[] = [
    {
      title: 'Navigation',
      keys: [
        ['↑ ↓ / k j', 'Move up / down'],
        ['← → / h l', 'Switch Kanban columns'],
        ['K', 'Open Kanban board'],
        ['g / G', 'First / last task'],
        ['1 2 3 4', 'All / Today / Upcoming / Done'],
        ['/', 'Filter tasks'],
        ['#', 'Filter by tag'],
        ['o', 'Change sort'],
        ['h', 'Hide / show completed'],
        ['esc', 'Back / clear filter'],
      ],
    },
    {
      title: 'Tasks',
      keys: [
        ['a', 'Add task'],
        ['click / enter', 'Open task details from Home'],
        ['[ ] / shift+← →', 'Move card across Kanban columns'],
        ['e / enter', 'Edit task (or double-click)'],
        ['x / space', 'Toggle done'],
        ['d', 'Delete'],
        ['p', 'Cycle priority'],
        ['m', 'Move to project'],
        ['f', 'Attach files (or drop them on the task)'],
        ['u', 'Undo'],
        ['ctrl+s', 'Save the form'],
      ],
    },
    {
      title: 'Time and agents',
      keys: [
        ['s', 'Start / stop the timer'],
        ['t', 'Time report'],
        ['A', 'Assign / stop an AI agent'],
        ['L', "Agent's log"],
        ['c', 'Talk with an agent about the task'],
        ['ctrl+g', 'Ask the assistant, from anywhere'],
      ],
    },
    {
      title: 'Projects',
      keys: [
        ['n', 'New project'],
        ['right-click', 'Rename, agent settings, delete'],
      ],
    },
  ]
</script>

<Modal title="Keyboard shortcuts" subtitle={`TickBox ${app.snap?.version ?? ''} · ${app.snap?.dbPath ?? ''}`} width={720} close={() => (app.modal = null)}>
  <div class="grid">
    {#each groups as g}
      <section>
        <h4 class="label">{g.title}</h4>
        <dl>
          {#each g.keys as [k, what]}
            <dt>{#each k.split(' / ') as part, i}{#if i}<span class="muted"> / </span>{/if}<kbd>{part}</kbd>{/each}</dt>
            <dd>{what}</dd>
          {/each}
        </dl>
      </section>
    {/each}
  </div>
  <p class="muted note">
    Due dates understand <span class="mono">today 9am</span>, <span class="mono">fri 15:00</span>, <span class="mono">in 3d</span> and
    <span class="mono">dec 20</span>. Changes made in the terminal app or by an agent show up here right away.
  </p>
</Modal>

<style>
  .grid {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 6px 28px;
  }
  h4 {
    margin: 10px 0 8px;
  }
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 6px 14px;
    margin: 0;
    align-items: center;
  }
  dt {
    white-space: nowrap;
  }
  dd {
    margin: 0;
  }
  .note {
    margin: 18px 0 0;
    font-size: 12.5px;
  }
</style>
