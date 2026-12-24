<script lang="ts">
  // Rich WYSIWYG notes editor backed by TipTap with full Markdown support
  // (live Markdown shortcuts, formatting toolbar, checklists that sync to
  // subtasks, and an instant Rich / Markdown source toggle).
  import { onDestroy, onMount, tick as svelteTick } from 'svelte'
  import { Editor } from '@tiptap/core'
  import StarterKit from '@tiptap/starter-kit'
  import TaskList from '@tiptap/extension-task-list'
  import TaskItem from '@tiptap/extension-task-item'
  import Placeholder from '@tiptap/extension-placeholder'
  import { markdownToHtml, docToMarkdown, sanitizeHref } from '../lib/markdown'
  import Icon from './Icon.svelte'

  let {
    value = $bindable(''),
    id = 'task-notes',
    placeholder = 'Write details, Markdown (**bold**, `code`, # heading), or checklists (- [ ] item)…',
  }: {
    value?: string
    id?: string
    placeholder?: string
  } = $props()

  let mode = $state<'rich' | 'markdown'>('rich')
  let host: HTMLDivElement | undefined = $state()
  let sourceEl: HTMLTextAreaElement | undefined = $state()
  let editor: Editor | null = null
  // Bumped on editor transactions so active toolbar states stay reactive.
  let rev = $state(0)
  let focused = $state(false)
  let syncing = false
  // Tracks whether the user has edited in Rich mode so untouched tasks keep
  // their exact original string (no accidental dirty state).
  let richDirty = false

  // Inline link popover state (avoids browser prompt()).
  let linkOpen = $state(false)
  let linkUrl = $state('')
  let linkInput: HTMLInputElement | undefined = $state()

  function looksLikeMarkdown(text: string): boolean {
    return /(^|\n)\s*(#{1,6}\s|[-*+]\s+\[[ xX]\]\s|[-*+]\s|\d+\.\s|>\s|```|---)|\*\*[^*]+\*\*|~~[^~]+~~|`[^`]+`|\[[^\]]+\]\(https?:\/\//.test(text)
  }

  function mountEditor(initialMarkdown: string) {
    if (!host) return
    editor?.destroy()
    syncing = true
    editor = new Editor({
      element: host,
      extensions: [
        StarterKit.configure({
          heading: { levels: [1, 2, 3] },
          link: {
            openOnClick: false,
            autolink: true,
            linkOnPaste: true,
            HTMLAttributes: { rel: 'noopener noreferrer' },
          },
          underline: false,
        }),
        TaskList,
        TaskItem.configure({ nested: true }),
        Placeholder.configure({ placeholder }),
      ],
      content: markdownToHtml(initialMarkdown),
      editorProps: {
        attributes: {
          id,
          class: 'md-prosemirror',
          tabindex: '0',
          role: 'textbox',
          'aria-multiline': 'true',
          'aria-label': 'Notes',
        },
        handlePaste(view, event) {
          const html = event.clipboardData?.getData('text/html')
          const text = event.clipboardData?.getData('text/plain') ?? ''
          if (!html && text && looksLikeMarkdown(text) && editor) {
            const parsed = markdownToHtml(text)
            if (parsed) {
              event.preventDefault()
              editor.chain().focus().insertContent(parsed).run()
              return true
            }
          }
          return false
        },
        handleKeyDown(_view, event) {
          // Ctrl/Cmd+K opens the inline link bar.
          if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
            event.preventDefault()
            openLinkBar()
            return true
          }
          // Convert "- " bullet list item containing "[ ]" or "[x]" + Space into a TaskItem.
          if (event.key === ' ' && editor && editor.isActive('bulletList')) {
            const selFrom = editor.state.selection.$from
            const before = selFrom.parent.textBetween(0, selFrom.parentOffset, undefined, '\ufffc')
            const m = before.match(/^\[([ xX])?\]$/)
            if (m) {
              event.preventDefault()
              const checked = (m[1] ?? '').toLowerCase() === 'x'
              const from = selFrom.pos - before.length
              editor
                .chain()
                .focus()
                .deleteRange({ from, to: selFrom.pos })
                .toggleTaskList()
                .updateAttributes('taskItem', { checked })
                .run()
              return true
            }
          }
          return false
        },
      },
      onFocus() {
        focused = true
      },
      onBlur() {
        focused = false
      },
      onTransaction() {
        rev++
      },
      onUpdate({ editor: ed }) {
        if (syncing) return
        richDirty = true
        value = docToMarkdown(ed.getJSON())
      },
    })
    syncing = false
    rev++
  }

  onMount(() => {
    mountEditor(value)
  })

  onDestroy(() => {
    editor?.destroy()
    editor = null
  })

  async function switchMode(next: 'rich' | 'markdown') {
    if (next === mode) return
    linkOpen = false
    if (next === 'markdown') {
      if (editor && richDirty) {
        value = docToMarkdown(editor.getJSON())
      }
      mode = 'markdown'
      await svelteTick()
      sourceEl?.focus()
    } else {
      mode = 'rich'
      await svelteTick()
      if (editor) {
        syncing = true
        editor.commands.setContent(markdownToHtml(value), { emitUpdate: false })
        syncing = false
        rev++
        editor.commands.focus('end')
      } else {
        mountEditor(value)
      }
    }
  }

  function isActive(name: string, attrs?: Record<string, unknown>): boolean {
    void rev
    if (mode !== 'rich' || !editor) return false
    return editor.isActive(name, attrs)
  }

  // ---- Markdown-mode text helpers -----------------------------------------

  function wrapSelection(before: string, after = before, fallback = 'text') {
    const el = sourceEl
    if (!el) return
    const start = el.selectionStart
    const end = el.selectionEnd
    const selected = value.slice(start, end)
    const inner = selected || fallback
    value = value.slice(0, start) + before + inner + after + value.slice(end)
    richDirty = true
    svelteTick().then(() => {
      el.focus()
      el.setSelectionRange(start + before.length, start + before.length + inner.length)
    })
  }

  function prefixLines(prefix: string) {
    const el = sourceEl
    if (!el) return
    const start = el.selectionStart
    const end = el.selectionEnd
    const lineStart = value.lastIndexOf('\n', start - 1) + 1
    const lineEndIdx = value.indexOf('\n', end)
    const lineEnd = lineEndIdx === -1 ? value.length : lineEndIdx
    const block = value.slice(lineStart, lineEnd)
    const lines = block.split('\n')
    const allPrefixed = lines.every((l) => l.startsWith(prefix))
    const next = lines.map((l) => (allPrefixed ? l.slice(prefix.length) : prefix + l)).join('\n')
    value = value.slice(0, lineStart) + next + value.slice(lineEnd)
    richDirty = true
    svelteTick().then(() => {
      el.focus()
      el.setSelectionRange(lineStart, lineStart + next.length)
    })
  }

  function insertBlock(snippet: string) {
    const el = sourceEl
    if (!el) return
    const start = el.selectionStart
    const end = el.selectionEnd
    const needsBefore = start > 0 && value[start - 1] !== '\n' ? '\n' : ''
    const needsAfter = end < value.length && value[end] !== '\n' ? '\n' : ''
    const inserted = needsBefore + snippet + needsAfter
    value = value.slice(0, start) + inserted + value.slice(end)
    richDirty = true
    const pos = start + inserted.length
    svelteTick().then(() => {
      el.focus()
      el.setSelectionRange(pos, pos)
    })
  }

  // ---- Unified toolbar actions -------------------------------------------

  function toggleHeading(level: 1 | 2 | 3) {
    if (mode === 'rich') {
      editor?.chain().focus().toggleHeading({ level }).run()
    } else {
      prefixLines('#'.repeat(level) + ' ')
    }
  }

  function toggleBold() {
    if (mode === 'rich') editor?.chain().focus().toggleBold().run()
    else wrapSelection('**', '**', 'bold')
  }

  function toggleItalic() {
    if (mode === 'rich') editor?.chain().focus().toggleItalic().run()
    else wrapSelection('*', '*', 'italic')
  }

  function toggleStrike() {
    if (mode === 'rich') editor?.chain().focus().toggleStrike().run()
    else wrapSelection('~~', '~~', 'strikethrough')
  }

  function toggleCode() {
    if (mode === 'rich') editor?.chain().focus().toggleCode().run()
    else wrapSelection('`', '`', 'code')
  }

  function toggleCodeBlock() {
    if (mode === 'rich') editor?.chain().focus().toggleCodeBlock().run()
    else wrapSelection('```\n', '\n```', 'code')
  }

  function toggleBulletList() {
    if (mode === 'rich') editor?.chain().focus().toggleBulletList().run()
    else prefixLines('- ')
  }

  function toggleOrderedList() {
    if (mode === 'rich') editor?.chain().focus().toggleOrderedList().run()
    else prefixLines('1. ')
  }

  function toggleTaskList() {
    if (mode === 'rich') editor?.chain().focus().toggleTaskList().run()
    else prefixLines('- [ ] ')
  }

  function toggleBlockquote() {
    if (mode === 'rich') editor?.chain().focus().toggleBlockquote().run()
    else prefixLines('> ')
  }

  function insertRule() {
    if (mode === 'rich') editor?.chain().focus().setHorizontalRule().run()
    else insertBlock('---')
  }

  async function openLinkBar() {
    if (mode === 'rich' && editor) {
      linkUrl = String(editor.getAttributes('link').href ?? '')
    } else {
      linkUrl = ''
    }
    linkOpen = true
    await svelteTick()
    linkInput?.focus()
    linkInput?.select()
  }

  function applyLink() {
    const raw = linkUrl.trim()
    linkOpen = false
    if (mode === 'rich' && editor) {
      if (!raw) {
        editor.chain().focus().extendMarkRange('link').unsetLink().run()
        return
      }
      const normalized = /^[a-z]+:/i.test(raw) || raw.startsWith('/') || raw.startsWith('#') ? raw : `https://${raw}`
      const safe = sanitizeHref(normalized)
      if (!safe) {
        editor.commands.focus()
        return
      }
      if (editor.state.selection.empty && !editor.isActive('link')) {
        editor.chain().focus().insertContent(`<a href="${safe}">${raw}</a>`).run()
      } else {
        editor.chain().focus().extendMarkRange('link').setLink({ href: safe }).run()
      }
    } else if (raw) {
      const normalized = /^[a-z]+:/i.test(raw) || raw.startsWith('/') || raw.startsWith('#') ? raw : `https://${raw}`
      wrapSelection('[', `](${normalized})`, 'link')
    }
  }

  function onSourceKeyDown(e: KeyboardEvent) {
    const mod = e.ctrlKey || e.metaKey
    if (mod && !e.shiftKey) {
      const k = e.key.toLowerCase()
      if (k === 'b') {
        e.preventDefault()
        toggleBold()
      } else if (k === 'i') {
        e.preventDefault()
        toggleItalic()
      } else if (k === 'e') {
        e.preventDefault()
        toggleCode()
      } else if (k === 'k') {
        e.preventDefault()
        openLinkBar()
      }
    } else if (mod && e.shiftKey && e.key.toLowerCase() === 'x') {
      e.preventDefault()
      toggleStrike()
    } else if (e.key === 'Enter' && !mod && !e.shiftKey && sourceEl) {
      // Smart list / checklist continuation in Markdown mode.
      const pos = sourceEl.selectionStart
      if (pos === sourceEl.selectionEnd) {
        const lineStart = value.lastIndexOf('\n', pos - 1) + 1
        const line = value.slice(lineStart, pos)
        const taskMatch = line.match(/^(\s*[-*+]\s+\[[ xX]\]\s+)(.*)$/)
        const bulletMatch = !taskMatch ? line.match(/^(\s*[-*+]\s+)(.*)$/) : null
        const ordMatch = line.match(/^(\s*)(\d+)([.)]\s+)(.*)$/)
        const quoteMatch = line.match(/^(\s*>\s+)(.*)$/)
        if (taskMatch || bulletMatch || ordMatch || quoteMatch) {
          e.preventDefault()
          const body = taskMatch ? taskMatch[2] : bulletMatch ? bulletMatch[2] : ordMatch ? ordMatch[4] : quoteMatch![2]
          if (!body.trim()) {
            // Exit empty list item cleanly.
            value = value.slice(0, lineStart) + value.slice(pos)
            richDirty = true
            svelteTick().then(() => {
              sourceEl?.setSelectionRange(lineStart, lineStart)
            })
          } else {
            const nextPrefix = taskMatch
              ? taskMatch[1].replace(/\[[xX]\]/, '[ ]')
              : bulletMatch
                ? bulletMatch[1]
                : ordMatch
                  ? `${ordMatch[1]}${Number(ordMatch[2]) + 1}${ordMatch[3]}`
                  : quoteMatch![1]
            const insert = '\n' + nextPrefix
            value = value.slice(0, pos) + insert + value.slice(pos)
            richDirty = true
            const nextPos = pos + insert.length
            svelteTick().then(() => {
              sourceEl?.setSelectionRange(nextPos, nextPos)
            })
          }
        }
      }
    }
  }

  function keepFocus(e: MouseEvent) {
    e.preventDefault()
  }
</script>

<div class="editor-shell" class:focused>
  <div class="toolbar" role="toolbar" aria-label="Formatting">
    <div class="tools">
      <button
        type="button"
        class="tool text"
        class:on={isActive('heading', { level: 1 })}
        tabindex="-1"
        title="Heading 1 (# )"
        onmousedown={keepFocus}
        onclick={() => toggleHeading(1)}>H1</button
      >
      <button
        type="button"
        class="tool text"
        class:on={isActive('heading', { level: 2 })}
        tabindex="-1"
        title="Heading 2 (## )"
        onmousedown={keepFocus}
        onclick={() => toggleHeading(2)}>H2</button
      >
      <button
        type="button"
        class="tool text"
        class:on={isActive('heading', { level: 3 })}
        tabindex="-1"
        title="Heading 3 (### )"
        onmousedown={keepFocus}
        onclick={() => toggleHeading(3)}>H3</button
      >
      <span class="sep" aria-hidden="true"></span>
      <button
        type="button"
        class="tool"
        class:on={isActive('bold')}
        tabindex="-1"
        title="Bold (Ctrl+B)"
        onmousedown={keepFocus}
        onclick={toggleBold}><Icon name="bold" size={14} /></button
      >
      <button
        type="button"
        class="tool"
        class:on={isActive('italic')}
        tabindex="-1"
        title="Italic (Ctrl+I)"
        onmousedown={keepFocus}
        onclick={toggleItalic}><Icon name="italic" size={14} /></button
      >
      <button
        type="button"
        class="tool"
        class:on={isActive('strike')}
        tabindex="-1"
        title="Strikethrough (Ctrl+Shift+X)"
        onmousedown={keepFocus}
        onclick={toggleStrike}><Icon name="strikethrough" size={14} /></button
      >
      <button
        type="button"
        class="tool"
        class:on={isActive('code')}
        tabindex="-1"
        title="Inline code (Ctrl+E)"
        onmousedown={keepFocus}
        onclick={toggleCode}><Icon name="code" size={14} /></button
      >
      <span class="sep" aria-hidden="true"></span>
      <button
        type="button"
        class="tool"
        class:on={isActive('bulletList')}
        tabindex="-1"
        title="Bullet list (- )"
        onmousedown={keepFocus}
        onclick={toggleBulletList}><Icon name="list" size={14} /></button
      >
      <button
        type="button"
        class="tool"
        class:on={isActive('orderedList')}
        tabindex="-1"
        title="Numbered list (1. )"
        onmousedown={keepFocus}
        onclick={toggleOrderedList}><Icon name="list-ordered" size={14} /></button
      >
      <button
        type="button"
        class="tool"
        class:on={isActive('taskList')}
        tabindex="-1"
        title="Checklist / subtasks (- [ ] )"
        onmousedown={keepFocus}
        onclick={toggleTaskList}><Icon name="list-checks" size={14} /></button
      >
      <span class="sep" aria-hidden="true"></span>
      <button
        type="button"
        class="tool"
        class:on={isActive('blockquote')}
        tabindex="-1"
        title="Blockquote (> )"
        onmousedown={keepFocus}
        onclick={toggleBlockquote}><Icon name="quote" size={14} /></button
      >
      <button
        type="button"
        class="tool"
        class:on={isActive('codeBlock')}
        tabindex="-1"
        title="Code block (```)"
        onmousedown={keepFocus}
        onclick={toggleCodeBlock}><Icon name="code-block" size={14} /></button
      >
      <button
        type="button"
        class="tool"
        class:on={isActive('link') || linkOpen}
        tabindex="-1"
        title="Link (Ctrl+K)"
        onmousedown={keepFocus}
        onclick={openLinkBar}><Icon name="link" size={14} /></button
      >
      <button
        type="button"
        class="tool"
        tabindex="-1"
        title="Divider (---)"
        onmousedown={keepFocus}
        onclick={insertRule}><Icon name="minus" size={14} /></button
      >
    </div>

    <div class="mode-switch" role="tablist" aria-label="Editor mode">
      <button
        type="button"
        role="tab"
        aria-selected={mode === 'rich'}
        class:on={mode === 'rich'}
        tabindex="-1"
        onclick={() => switchMode('rich')}>Rich</button
      >
      <button
        type="button"
        role="tab"
        aria-selected={mode === 'markdown'}
        class:on={mode === 'markdown'}
        tabindex="-1"
        onclick={() => switchMode('markdown')}>Markdown</button
      >
    </div>
  </div>

  {#if linkOpen}
    <div class="link-bar">
      <Icon name="link" size={13} />
      <input
        bind:this={linkInput}
        class="link-input"
        type="url"
        bind:value={linkUrl}
        placeholder="https://example.com"
        onkeydown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault()
            e.stopPropagation()
            applyLink()
          } else if (e.key === 'Escape') {
            e.preventDefault()
            e.stopPropagation()
            linkOpen = false
            if (mode === 'rich') editor?.commands.focus()
            else sourceEl?.focus()
          }
        }}
      />
      <button type="button" class="btn small primary" onclick={applyLink}>Apply</button>
      <button
        type="button"
        class="btn small"
        onclick={() => {
          linkOpen = false
          if (mode === 'rich') editor?.commands.focus()
          else sourceEl?.focus()
        }}>Cancel</button
      >
    </div>
  {/if}

  <div class="body">
    <div class="rich-wrap" class:hidden={mode !== 'rich'} bind:this={host}></div>
    {#if mode === 'markdown'}
      <textarea
        {id}
        bind:this={sourceEl}
        class="md-source mono"
        rows="8"
        bind:value
        {placeholder}
        onfocus={() => (focused = true)}
        onblur={() => (focused = false)}
        oninput={() => (richDirty = true)}
        onkeydown={onSourceKeyDown}
      ></textarea>
    {/if}
  </div>
</div>

<style>
  .editor-shell {
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg);
    overflow: hidden;
    transition: border-color 0.12s, box-shadow 0.12s;
  }
  .editor-shell.focused {
    border-color: var(--accent);
    box-shadow: 0 0 0 1px var(--accent);
  }
  .toolbar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    flex-wrap: wrap;
    padding: 5px 7px;
    border-bottom: 1px solid var(--border);
    background: var(--surface);
  }
  .tools {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 2px;
  }
  .tool {
    display: inline-grid;
    place-items: center;
    min-width: 26px;
    height: 26px;
    padding: 0 5px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--muted);
    cursor: pointer;
    transition: background 0.1s, color 0.1s;
  }
  .tool.text {
    font-size: 11px;
    font-weight: 700;
    letter-spacing: -0.02em;
  }
  .tool:hover {
    background: var(--hover);
    color: var(--text);
  }
  .tool.on {
    background: var(--accent-soft);
    color: var(--accent);
  }
  .sep {
    width: 1px;
    height: 15px;
    margin: 0 3px;
    background: var(--border);
  }
  .mode-switch {
    display: inline-flex;
    padding: 2px;
    gap: 2px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--bg);
  }
  .mode-switch button {
    height: 22px;
    padding: 0 8px;
    border: 0;
    border-radius: var(--radius-sm);
    background: transparent;
    color: var(--muted);
    font-size: 11.5px;
    font-weight: 550;
    cursor: pointer;
  }
  .mode-switch button:hover {
    color: var(--text);
  }
  .mode-switch button.on {
    background: var(--raised);
    color: var(--bright);
  }
  .link-bar {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 6px 8px;
    border-bottom: 1px solid var(--border);
    background: var(--raised);
    color: var(--muted);
  }
  .link-input {
    flex: 1;
    min-width: 0;
    height: 26px;
    padding: 0 8px;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--bg);
    color: var(--text);
    font-size: 12.5px;
    outline: none;
  }
  .link-input:focus {
    border-color: var(--accent);
  }
  .body {
    min-height: 168px;
    max-height: 300px;
    overflow-y: auto;
  }
  .hidden {
    display: none;
  }
  .md-source {
    display: block;
    width: 100%;
    min-height: 168px;
    padding: 10px 12px;
    border: 0;
    background: transparent;
    color: var(--text);
    font-size: 12.5px;
    line-height: 1.55;
    resize: vertical;
    outline: none;
  }
  .md-source::placeholder {
    color: var(--faint);
  }

  /* Rich ProseMirror canvas typography */
  .rich-wrap :global(.md-prosemirror) {
    min-height: 168px;
    padding: 10px 12px;
    outline: none;
    font-size: 13.5px;
    line-height: 1.58;
    color: var(--text);
    word-break: break-word;
  }
  .rich-wrap :global(.md-prosemirror > :first-child) {
    margin-top: 0;
  }
  .rich-wrap :global(.md-prosemirror > :last-child) {
    margin-bottom: 0;
  }
  .rich-wrap :global(.md-prosemirror p) {
    margin: 0 0 7px;
  }
  .rich-wrap :global(.md-prosemirror p.is-editor-empty:first-child::before) {
    content: attr(data-placeholder);
    float: left;
    height: 0;
    color: var(--faint);
    pointer-events: none;
  }
  .rich-wrap :global(.md-prosemirror h1),
  .rich-wrap :global(.md-prosemirror h2),
  .rich-wrap :global(.md-prosemirror h3) {
    margin: 10px 0 5px;
    font-weight: 650;
    color: var(--bright);
    line-height: 1.3;
  }
  .rich-wrap :global(.md-prosemirror h1) {
    font-size: 1.3em;
  }
  .rich-wrap :global(.md-prosemirror h2) {
    font-size: 1.15em;
  }
  .rich-wrap :global(.md-prosemirror h3) {
    font-size: 1.04em;
  }
  .rich-wrap :global(.md-prosemirror strong) {
    color: var(--bright);
    font-weight: 650;
  }
  .rich-wrap :global(.md-prosemirror s) {
    color: var(--muted);
  }
  .rich-wrap :global(.md-prosemirror a) {
    color: var(--accent);
    text-decoration: underline;
    text-underline-offset: 2px;
  }
  .rich-wrap :global(.md-prosemirror code) {
    padding: 1px 5px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--raised);
    font-family: var(--mono);
    font-size: 0.88em;
    color: var(--bright);
  }
  .rich-wrap :global(.md-prosemirror pre) {
    margin: 8px 0;
    padding: 9px 11px;
    border-radius: var(--radius-sm);
    border: 1px solid var(--border);
    background: var(--surface);
    overflow-x: auto;
  }
  .rich-wrap :global(.md-prosemirror pre code) {
    padding: 0;
    border: 0;
    background: transparent;
    font-size: 12.5px;
    line-height: 1.5;
    color: var(--text);
  }
  .rich-wrap :global(.md-prosemirror blockquote) {
    margin: 8px 0;
    padding: 2px 0 2px 12px;
    border-left: 3px solid var(--accent);
    color: var(--muted);
  }
  .rich-wrap :global(.md-prosemirror ul),
  .rich-wrap :global(.md-prosemirror ol) {
    margin: 6px 0;
    padding-left: 20px;
  }
  .rich-wrap :global(.md-prosemirror li) {
    margin: 2px 0;
  }
  .rich-wrap :global(.md-prosemirror li > p) {
    margin: 0;
  }
  .rich-wrap :global(.md-prosemirror ul[data-type='taskList']) {
    list-style: none;
    padding-left: 2px;
  }
  .rich-wrap :global(.md-prosemirror li[data-type='taskItem']) {
    display: flex;
    align-items: flex-start;
    gap: 8px;
    margin: 3px 0;
  }
  .rich-wrap :global(.md-prosemirror li[data-type='taskItem'] > label) {
    flex: none;
    margin-top: 2px;
    display: inline-flex;
    align-items: center;
    cursor: pointer;
  }
  .rich-wrap :global(.md-prosemirror li[data-type='taskItem'] > label input[type='checkbox']) {
    width: 15px;
    height: 15px;
    accent-color: var(--accent);
    cursor: pointer;
  }
  .rich-wrap :global(.md-prosemirror li[data-type='taskItem'] > div) {
    flex: 1;
    min-width: 0;
  }
  .rich-wrap :global(.md-prosemirror li[data-type='taskItem'][data-checked='true'] > div) {
    color: var(--faint);
    text-decoration: line-through;
  }
  .rich-wrap :global(.md-prosemirror hr) {
    margin: 12px 0;
    border: 0;
    border-top: 1px solid var(--border);
  }
</style>
