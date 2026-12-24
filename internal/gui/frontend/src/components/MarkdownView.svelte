<script lang="ts">
  // Renders Markdown task notes safely with TickBox styling and opens
  // external links in the user's browser instead of navigating the WebView.
  import { markdownToHtml } from '../lib/markdown'
  import { api } from '../lib/api'

  let { content = '', compact = false }: { content?: string; compact?: boolean } = $props()
  const html = $derived(markdownToHtml(content))

  function onClick(e: MouseEvent) {
    const target = (e.target as HTMLElement | null)?.closest('a')
    if (!target) return
    e.preventDefault()
    const href = target.getAttribute('href') ?? ''
    if (href.startsWith('http://') || href.startsWith('https://')) {
      api.OpenExternalURL(href).catch(() => {})
    }
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="md-view" class:compact onclick={onClick}>
  {@html html}
</div>

<style>
  .md-view {
    font-size: 13.5px;
    line-height: 1.6;
    color: var(--text);
    word-break: break-word;
    user-select: text;
  }
  .md-view.compact {
    font-size: 13px;
    line-height: 1.55;
  }
  .md-view :global(> :first-child) {
    margin-top: 0;
  }
  .md-view :global(> :last-child) {
    margin-bottom: 0;
  }
  .md-view :global(p) {
    margin: 0 0 8px;
  }
  .md-view :global(h1),
  .md-view :global(h2),
  .md-view :global(h3),
  .md-view :global(h4),
  .md-view :global(h5),
  .md-view :global(h6) {
    margin: 12px 0 6px;
    font-weight: 650;
    color: var(--bright);
    line-height: 1.3;
  }
  .md-view :global(h1) {
    font-size: 1.25em;
  }
  .md-view :global(h2) {
    font-size: 1.12em;
  }
  .md-view :global(h3) {
    font-size: 1.03em;
  }
  .md-view :global(strong) {
    color: var(--bright);
    font-weight: 650;
  }
  .md-view :global(s) {
    color: var(--muted);
  }
  .md-view :global(a) {
    color: var(--accent);
    text-decoration: underline;
    text-underline-offset: 2px;
    cursor: pointer;
  }
  .md-view :global(a:hover) {
    filter: brightness(1.15);
  }
  .md-view :global(code) {
    padding: 1px 5px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--raised);
    font-family: var(--mono);
    font-size: 0.88em;
    color: var(--bright);
  }
  .md-view :global(pre) {
    margin: 8px 0;
    padding: 10px 12px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--surface);
    overflow-x: auto;
  }
  .md-view :global(pre code) {
    padding: 0;
    border: 0;
    background: transparent;
    font-size: 12.5px;
    line-height: 1.5;
    color: var(--text);
  }
  .md-view :global(blockquote) {
    margin: 8px 0;
    padding: 2px 0 2px 12px;
    border-left: 3px solid var(--accent);
    color: var(--muted);
  }
  .md-view :global(ul),
  .md-view :global(ol) {
    margin: 6px 0;
    padding-left: 20px;
  }
  .md-view :global(li) {
    margin: 2px 0;
  }
  .md-view :global(li > p) {
    margin: 0;
  }
  .md-view :global(ul[data-type='taskList']) {
    list-style: none;
    padding-left: 2px;
  }
  .md-view :global(li[data-type='taskItem']) {
    display: flex;
    align-items: flex-start;
    gap: 7px;
  }
  .md-view :global(li[data-type='taskItem']::before) {
    content: '☐';
    color: var(--muted);
    flex: none;
  }
  .md-view :global(li[data-type='taskItem'][data-checked='true']::before) {
    content: '☑';
    color: var(--low);
  }
  .md-view :global(li[data-type='taskItem'][data-checked='true']) {
    color: var(--faint);
    text-decoration: line-through;
  }
  .md-view :global(hr) {
    margin: 12px 0;
    border: 0;
    border-top: 1px solid var(--border);
  }
</style>
