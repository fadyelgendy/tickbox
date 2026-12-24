<script lang="ts">
  // Previews a task's attachments one at a time: pictures inline, text
  // files as text, anything else with a button to open it. ← → step
  // through the task's files.
  import { app, errorText, openAttachment, confirmRemoveAttachment } from '../lib/state.svelte'
  import { api, type Preview } from '../lib/api'
  import { fileSize } from '../lib/format'
  import Modal from './Modal.svelte'
  import Icon from './Icon.svelte'

  let { taskId, attachmentId }: { taskId: number; attachmentId: number } = $props()
  let currentId = $state(0)
  let preview = $state<Preview | null>(null)
  let error = $state('')

  const task = $derived(app.snap?.tasks.find((t) => t.id === taskId) ?? null)
  const files = $derived(task?.attachments ?? [])
  const index = $derived(files.findIndex((a) => a.id === currentId))

  $effect(() => {
    currentId = attachmentId
  })

  $effect(() => {
    const id = currentId
    if (!id) return
    let cancelled = false
    preview = null
    error = ''
    api
      .AttachmentPreview(id)
      .then((p) => !cancelled && (preview = p))
      .catch((err) => !cancelled && (error = errorText(err)))
    return () => {
      cancelled = true
    }
  })

  function step(delta: number) {
    if (files.length < 2) return
    const next = (Math.max(index, 0) + delta + files.length) % files.length
    currentId = files[next].id
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === 'ArrowRight') step(1)
    else if (e.key === 'ArrowLeft') step(-1)
    else if (e.key === 'o' && preview) openAttachment(preview.attachment)
    else return
    e.preventDefault()
  }

  const close = () => (app.modal = null)
</script>

<svelte:window onkeydown={onKey} />

<Modal
  title={preview?.attachment.name ?? 'Attachment'}
  subtitle={preview
    ? `${preview.attachment.mime} · ${fileSize(preview.attachment.size)}${files.length > 1 ? ` · ${index + 1} of ${files.length}` : ''}`
    : task
      ? `“${task.title}”`
      : ''}
  width={Math.min(1000, window.innerWidth - 60)}
  {close}
>
  <div class="stage">
    {#if files.length > 1}
      <button class="nav left icon-btn" title="Previous (←)" onclick={() => step(-1)}><Icon name="chevron-left" size={20} /></button>
    {/if}
    {#if error}
      <p class="danger-text">{error}</p>
    {:else if !preview}
      <p class="muted">Loading…</p>
    {:else if preview.kind === 'image'}
      <img src={preview.dataUrl} alt={preview.attachment.name} />
    {:else if preview.kind === 'text'}
      <pre class="text">{preview.text}{#if preview.truncated}<span class="muted">

… showing the start of the file; open it to see the rest.</span>{/if}</pre>
    {:else}
      <div class="other">
        <Icon name="file" size={48} />
        <p class="muted">{preview.note}</p>
      </div>
    {/if}
    {#if files.length > 1}
      <button class="nav right icon-btn" title="Next (→)" onclick={() => step(1)}><Icon name="chevron-right" size={20} /></button>
    {/if}
  </div>
  {#if preview}
    <div class="path muted mono" title="The agent reads the file here">{preview.attachment.path}</div>
  {/if}

  {#snippet footer()}
    {#if preview}
      {@const att = preview.attachment}
      <button class="btn danger" onclick={() => confirmRemoveAttachment(att)}><Icon name="trash" size={14} /> Remove</button>
      <span class="grow"></span>
      <button class="btn" onclick={close}>Close</button>
      <button class="btn primary" onclick={() => openAttachment(att)} title="Open with its app (o)"><Icon name="external" size={14} /> Open</button>
    {:else}
      <button class="btn" onclick={close}>Close</button>
    {/if}
  {/snippet}
</Modal>

<style>
  .stage {
    position: relative;
    display: grid;
    place-items: center;
    min-height: 240px;
    max-height: min(64vh, 680px);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--bg);
    overflow: hidden;
  }
  img {
    display: block;
    max-width: 100%;
    max-height: min(64vh, 680px);
    object-fit: contain;
  }
  .text {
    align-self: stretch;
    justify-self: stretch;
    margin: 0;
    padding: 14px 16px;
    max-height: min(64vh, 680px);
    overflow: auto;
    font: 12.5px/1.55 var(--mono);
    white-space: pre-wrap;
    word-break: break-word;
    user-select: text;
  }
  .other {
    display: grid;
    justify-items: center;
    gap: 6px;
    padding: 30px;
    color: var(--muted);
    text-align: center;
  }
  .nav {
    position: absolute;
    top: 50%;
    transform: translateY(-50%);
    z-index: 1;
    background: color-mix(in srgb, var(--surface) 85%, transparent);
  }
  .nav.left {
    left: 8px;
  }
  .nav.right {
    right: 8px;
  }
  .path {
    margin-top: 8px;
    font-size: 11.5px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    user-select: text;
  }
  .grow {
    flex: 1;
  }
</style>
