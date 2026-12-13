// Bidirectional Markdown <-> HTML / TipTap ProseMirror JSON helpers.
// All HTML output is escaped and link schemes are validated so untrusted
// notes cannot inject markup or scripts.
import type { JSONContent } from '@tiptap/core'

export function escapeHtml(s: string): string {
  return s
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
}

export function sanitizeHref(raw: string): string {
  const s = raw.trim()
  if (!s) return ''
  if (s.startsWith('#') || s.startsWith('/')) return s
  try {
    const u = new URL(s)
    if (u.protocol === 'http:' || u.protocol === 'https:' || u.protocol === 'mailto:') {
      return u.href
    }
  } catch {
    // Bare domain like "example.com" is rejected unless explicit scheme is given.
  }
  return ''
}

/** Renders inline Markdown (code, links, bold, italic, strike) to safe HTML. */
function renderInline(src: string): string {
  if (!src) return ''
  const tokens: string[] = []
  const hold = (html: string) => {
    const id = tokens.length
    tokens.push(html)
    return `\x00TK${id}\x00`
  }

  // 1. Extract inline code spans first so nothing inside gets interpreted.
  let out = src.replace(/(`+)([\s\S]*?)\1/g, (_m, _ticks: string, body: string) => {
    const trimmed = body.length >= 2 && body.startsWith(' ') && body.endsWith(' ') && body.trim().length > 0 ? body.slice(1, -1) : body
    return hold(`<code>${escapeHtml(trimmed)}</code>`)
  })

  // 2. Escape remaining raw HTML before generating any tags.
  out = escapeHtml(out)

  // 3. Markdown links: [label](url)
  out = out.replace(/\[([^\]\n]+)\]\(([^)\s]+(?:\([^)\s]*\)[^)\s]*)*)\)/g, (full, label: string, rawUrl: string) => {
    const safe = sanitizeHref(rawUrl.replace(/&amp;/g, '&'))
    if (!safe) return full
    const renderedLabel = formatInlineMarks(label)
    return hold(`<a href="${escapeHtml(safe)}" rel="noopener noreferrer">${renderedLabel}</a>`)
  })

  // 4. Bare http(s) auto-links.
  out = out.replace(/\bhttps?:\/\/[^\s<>()]+(?:\([^\s<>()]*\)[^\s<>()]*)*/g, (match) => {
    let url = match
    let trail = ''
    while (/[.,;:!?]$/.test(url)) {
      trail = url.slice(-1) + trail
      url = url.slice(0, -1)
    }
    const safe = sanitizeHref(url.replace(/&amp;/g, '&'))
    if (!safe) return match
    return hold(`<a href="${escapeHtml(safe)}" rel="noopener noreferrer">${url}</a>`) + trail
  })

  // 5. Emphasis & strikethrough.
  out = formatInlineMarks(out)

  // 6. Restore placeholders (run twice in case a link label contained a code token).
  for (let pass = 0; pass < 2; pass++) {
    out = out.replace(/\x00TK(\d+)\x00/g, (_m, i: string) => tokens[Number(i)] ?? '')
  }
  return out
}

function formatInlineMarks(s: string): string {
  let out = s
  // Bold + italic
  out = out.replace(/\*\*\*(.+?)\*\*\*/g, '<strong><em>$1</em></strong>')
  // Bold
  out = out.replace(/\*\*([^\s*](?:.*?[^\s*])?)\*\*/g, '<strong>$1</strong>')
  out = out.replace(/(^|[^\w])__([^\s_](?:.*?[^\s_])?)__(?=[^\w]|$)/g, '$1<strong>$2</strong>')
  // Strikethrough
  out = out.replace(/~~([^\s~](?:.*?[^\s~])?)~~/g, '<s>$1</s>')
  // Italic
  out = out.replace(/\*([^\s*](?:.*?[^\s*])?)\*/g, '<em>$1</em>')
  out = out.replace(/(^|[^\w])_([^\s_](?:.*?[^\s_])?)_(?=[^\w]|$)/g, '$1<em>$2</em>')
  return out
}

type ListKind = 'task' | 'bullet' | 'ordered'

interface ListMatch {
  indent: number
  kind: ListKind
  checked: boolean
  start: number
  text: string
}

function matchListLine(line: string): ListMatch | null {
  const task = line.match(/^(\s*)[-*+]\s+\[([ xX])\]\s+(.*)$/)
  if (task) {
    return {
      indent: task[1].replace(/\t/g, '  ').length,
      kind: 'task',
      checked: task[2].toLowerCase() === 'x',
      start: 1,
      text: task[3],
    }
  }
  const bullet = line.match(/^(\s*)[-*+]\s+(.*)$/)
  if (bullet) {
    return {
      indent: bullet[1].replace(/\t/g, '  ').length,
      kind: 'bullet',
      checked: false,
      start: 1,
      text: bullet[2],
    }
  }
  const ordered = line.match(/^(\s*)(\d+)[.)]\s+(.*)$/)
  if (ordered) {
    return {
      indent: ordered[1].replace(/\t/g, '  ').length,
      kind: 'ordered',
      checked: false,
      start: Number(ordered[2]) || 1,
      text: ordered[3],
    }
  }
  return null
}

function isFenceLine(line: string): { fence: string; lang: string } | null {
  const m = line.match(/^\s*(`{3,}|~{3,})(.*)$/)
  if (!m) return null
  return { fence: m[1], lang: m[2].trim() }
}

function isRuleLine(line: string): boolean {
  return /^\s*([-*_])(?:\s*\1){2,}\s*$/.test(line)
}

function isHeadingLine(line: string): { level: number; text: string } | null {
  const m = line.match(/^\s*(#{1,6})\s+(.+?)\s*#*\s*$/)
  if (!m) return null
  return { level: m[1].length, text: m[2] }
}

function isBlockStart(line: string): boolean {
  return (
    isFenceLine(line) !== null ||
    isHeadingLine(line) !== null ||
    isRuleLine(line) ||
    /^\s*>/.test(line) ||
    matchListLine(line) !== null
  )
}

/** Converts Markdown notes to sanitized HTML compatible with TipTap and MarkdownView. */
export function markdownToHtml(src: string): string {
  if (!src || !src.trim()) return ''
  const lines = src.replace(/\r\n?/g, '\n').split('\n')
  return parseBlocks(lines, 0, lines.length).join('')
}

function parseBlocks(lines: string[], from: number, to: number): string[] {
  const html: string[] = []
  let i = from

  while (i < to) {
    const line = lines[i]

    // Skip blank lines
    if (!line.trim()) {
      i++
      continue
    }

    // Fenced code block
    const fence = isFenceLine(line)
    if (fence) {
      const marker = fence.fence[0]
      const minLen = fence.fence.length
      const body: string[] = []
      i++
      while (i < to) {
        const close = lines[i].match(/^\s*(`{3,}|~{3,})\s*$/)
        if (close && close[1][0] === marker && close[1].length >= minLen) {
          i++
          break
        }
        body.push(lines[i])
        i++
      }
      const cls = fence.lang ? ` class="language-${escapeHtml(fence.lang)}"` : ''
      html.push(`<pre><code${cls}>${escapeHtml(body.join('\n'))}</code></pre>`)
      continue
    }

    // Heading
    const heading = isHeadingLine(line)
    if (heading) {
      html.push(`<h${heading.level}>${renderInline(heading.text)}</h${heading.level}>`)
      i++
      continue
    }

    // Horizontal rule
    if (isRuleLine(line)) {
      html.push('<hr>')
      i++
      continue
    }

    // Blockquote
    if (/^\s*>/.test(line)) {
      const quoteLines: string[] = []
      while (i < to && /^\s*>/.test(lines[i])) {
        quoteLines.push(lines[i].replace(/^\s*>\s?/, ''))
        i++
      }
      const inner = parseBlocks(quoteLines, 0, quoteLines.length).join('')
      html.push(`<blockquote>${inner || '<p></p>'}</blockquote>`)
      continue
    }

    // List (task, bullet, ordered) with indentation nesting
    const firstItem = matchListLine(line)
    if (firstItem) {
      const res = parseList(lines, i, to, firstItem.indent, firstItem.kind)
      html.push(res.html)
      i = res.next
      continue
    }

    // Paragraph: consecutive non-blank plain lines joined by <br> so single
    // newlines in notes stay visible.
    const para: string[] = []
    while (i < to && lines[i].trim() && !isBlockStart(lines[i])) {
      para.push(renderInline(lines[i]))
      i++
    }
    if (para.length) {
      html.push(`<p>${para.join('<br>')}</p>`)
    }
  }
  return html
}

function parseList(
  lines: string[],
  from: number,
  to: number,
  baseIndent: number,
  kind: ListKind,
): { html: string; next: number } {
  const items: string[] = []
  let i = from
  let start = 1
  let first = true

  while (i < to) {
    // Allow one blank line inside a list if the next line continues the same list.
    if (!lines[i].trim()) {
      let peek = i + 1
      while (peek < to && !lines[peek].trim()) peek++
      if (peek < to) {
        const nextMatch = matchListLine(lines[peek])
        if (nextMatch && nextMatch.indent === baseIndent && nextMatch.kind === kind) {
          i = peek
          continue
        }
      }
      break
    }

    const m = matchListLine(lines[i])
    if (!m || m.indent < baseIndent || (m.indent === baseIndent && m.kind !== kind)) {
      break
    }
    if (m.indent > baseIndent) {
      // Nested list attached to previous item
      const nested = parseList(lines, i, to, m.indent, m.kind)
      if (items.length > 0) {
        items[items.length - 1] = items[items.length - 1].replace(/<\/li>$/, `${nested.html}</li>`)
      }
      i = nested.next
      continue
    }
    if (first) {
      start = m.start
      first = false
    }
    i++

    // Collect nested list items directly beneath this item
    let childHtml = ''
    while (i < to) {
      const sub = matchListLine(lines[i])
      if (sub && sub.indent > baseIndent) {
        const nested = parseList(lines, i, to, sub.indent, sub.kind)
        childHtml += nested.html
        i = nested.next
      } else {
        break
      }
    }

    if (kind === 'task') {
      items.push(`<li data-type="taskItem" data-checked="${m.checked ? 'true' : 'false'}"><p>${renderInline(m.text)}</p>${childHtml}</li>`)
    } else {
      items.push(`<li><p>${renderInline(m.text)}</p>${childHtml}</li>`)
    }
  }

  if (kind === 'task') {
    return { html: `<ul data-type="taskList">${items.join('')}</ul>`, next: i }
  }
  if (kind === 'ordered') {
    const attr = start !== 1 ? ` start="${start}"` : ''
    return { html: `<ol${attr}>${items.join('')}</ol>`, next: i }
  }
  return { html: `<ul>${items.join('')}</ul>`, next: i }
}

/** Serializes a TipTap / ProseMirror JSON document back into clean Markdown. */
export function docToMarkdown(doc: JSONContent | null | undefined): string {
  if (!doc || !doc.content?.length) return ''
  const blocks = serializeBlocks(doc.content, 0)
  return blocks.join('\n\n').replace(/\n+$/, '')
}

function serializeBlocks(nodes: JSONContent[], depth: number): string[] {
  const out: string[] = []
  for (const node of nodes) {
    const text = serializeBlock(node, depth)
    if (text !== null) out.push(text)
  }
  return out
}

function serializeBlock(node: JSONContent, depth: number): string | null {
  switch (node.type) {
    case 'paragraph': {
      const inline = serializeInline(node.content)
      return inline
    }
    case 'heading': {
      const level = Math.min(6, Math.max(1, Number(node.attrs?.level ?? 1)))
      const inline = serializeInline(node.content)
      return `${'#'.repeat(level)} ${inline}`.trimEnd()
    }
    case 'codeBlock': {
      const lang = String(node.attrs?.language ?? '').trim()
      const body = (node.content ?? []).map((c) => c.text ?? '').join('')
      const maxRun = Math.max(2, ...[...body.matchAll(/`+/g)].map((m) => m[0].length))
      const fence = '`'.repeat(maxRun + 1)
      return `${fence}${lang}\n${body}\n${fence}`
    }
    case 'blockquote': {
      const inner = serializeBlocks(node.content ?? [], depth).join('\n\n')
      if (!inner) return '>'
      return inner
        .split('\n')
        .map((line) => (line ? `> ${line}` : '>'))
        .join('\n')
    }
    case 'horizontalRule':
      return '---'
    case 'bulletList':
      return serializeList(node.content ?? [], 'bullet', 1, depth)
    case 'orderedList':
      return serializeList(node.content ?? [], 'ordered', Number(node.attrs?.start ?? 1) || 1, depth)
    case 'taskList':
      return serializeList(node.content ?? [], 'task', 1, depth)
    default:
      return node.content ? serializeBlocks(node.content, depth).join('\n\n') : null
  }
}

function serializeList(items: JSONContent[], kind: ListKind, start: number, depth: number): string {
  const indent = '  '.repeat(depth)
  const lines: string[] = []
  items.forEach((item, idx) => {
    const marker =
      kind === 'task'
        ? item.attrs?.checked
          ? '- [x] '
          : '- [ ] '
        : kind === 'ordered'
          ? `${start + idx}. `
          : '- '
    const children = item.content ?? []
    if (!children.length) {
      lines.push(indent + marker.trimEnd())
      return
    }
    const first = children[0]
    const firstText = first.type === 'paragraph' ? serializeInline(first.content) : (serializeBlock(first, depth + 1) ?? '')
    const firstLines = firstText.split('\n')
    lines.push(indent + marker + firstLines[0])
    const contIndent = indent + ' '.repeat(marker.length)
    for (let k = 1; k < firstLines.length; k++) {
      lines.push(contIndent + firstLines[k])
    }
    for (let c = 1; c < children.length; c++) {
      const child = children[c]
      if (child.type === 'bulletList' || child.type === 'orderedList' || child.type === 'taskList') {
        const nested = serializeBlock(child, depth + 1)
        if (nested) lines.push(nested)
      } else {
        const sub = serializeBlock(child, depth + 1)
        if (sub) {
          for (const subLine of sub.split('\n')) {
            lines.push(contIndent + subLine)
          }
        }
      }
    }
  })
  return lines.join('\n')
}

function serializeInline(nodes: JSONContent[] | undefined): string {
  if (!nodes?.length) return ''
  return nodes
    .map((node) => {
      if (node.type === 'hardBreak') return '\n'
      if (node.type !== 'text') return serializeInline(node.content)
      const text = node.text ?? ''
      if (!text) return ''
      const marks = node.marks ?? []
      if (!marks.length) return text

      const hasCode = marks.some((m) => m.type === 'code')
      const link = marks.find((m) => m.type === 'link')
      const hasBold = marks.some((m) => m.type === 'bold')
      const hasItalic = marks.some((m) => m.type === 'italic')
      const hasStrike = marks.some((m) => m.type === 'strike')

      let out = text
      if (hasCode) {
        const maxRun = Math.max(0, ...[...out.matchAll(/`+/g)].map((m) => m[0].length))
        const ticks = '`'.repeat(maxRun + 1)
        const pad = out.startsWith('`') || out.endsWith('`') ? ' ' : ''
        out = `${ticks}${pad}${out}${pad}${ticks}`
      } else {
        // Keep leading/trailing whitespace outside emphasis markers so Markdown stays valid.
        const lead = out.match(/^\s*/)?.[0] ?? ''
        const trail = out.match(/\s*$/)?.[0] ?? ''
        const core = out.slice(lead.length, out.length - trail.length)
        if (core) {
          let wrapped = core
          if (hasStrike) wrapped = `~~${wrapped}~~`
          if (hasItalic) wrapped = `*${wrapped}*`
          if (hasBold) wrapped = `**${wrapped}**`
          out = lead + wrapped + trail
        }
      }
      if (link?.attrs?.href) {
        const href = String(link.attrs.href)
        // Don't wrap bare autolink when label equals href and no other marks
        if (out === href && !hasCode && !hasBold && !hasItalic && !hasStrike) {
          return href
        }
        out = `[${out}](${href})`
      }
      return out
    })
    .join('')
}
