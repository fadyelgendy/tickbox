// Package logsyntax splits an agent run's log into styled spans so the TUI
// and the desktop app can colour it the same way: tickbox's own notes,
// tool calls, commands, errors, diffs and code stand apart from the
// agent's prose and from bulky tool output.
//
// It understands the log tickbox writes for Claude Code (rendered from
// stream-json) and Codex's plain-text transcript, and falls back to plain
// text for anything else.
package logsyntax

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Kind is what a span of the log is.
type Kind string

const (
	Text    Kind = ""        // the agent's prose
	Meta    Kind = "meta"    // the "tickbox:" label
	Note    Kind = "note"    // the rest of a tickbox note
	OK      Kind = "ok"      // success: finished, succeeded
	Warn    Kind = "warn"    // stopped, warnings
	Error   Kind = "error"   // failures and tool errors
	Tool    Kind = "tool"    // a tool call's arrow and name
	Arg     Kind = "arg"     // a tool call's argument
	Section Kind = "section" // Codex transcript headers (exec, codex, …)
	Command Kind = "command" // a shell command the agent runs
	Output  Kind = "output"  // tool output and the prompt echo
	Code    Kind = "code"    // inline code and fenced code blocks
	Strong  Kind = "strong"  // **bold** prose and headings
	Added   Kind = "added"   // diff + lines
	Removed Kind = "removed" // diff - lines
	Hunk    Kind = "hunk"    // diff @@ lines and file headers
)

// Span is a run of text of one kind. Text never contains a newline.
type Span struct {
	Kind Kind   `json:"k"`
	Text string `json:"t"`
}

// Line is one line of the log.
type Line []Span

// codexSections are the headers Codex prints on a line of their own.
var codexSections = map[string]bool{
	"user": true, "codex": true, "exec": true, "thinking": true,
	"apply patch": true, "file update": true, "tokens used": true,
	"turn diff": true, "mcp": true,
}

type state int

const (
	stProse   state = iota
	stPrompt        // Codex echoing the prompt after "user"
	stThink         // Codex "thinking"
	stExec          // the line after "exec" is the command
	stOutput        // output of a command or patch
	stDiff          // inside a diff
	stTokens        // the count after "tokens used"
	stMCPCall       // the line after "mcp"
	stBanner        // Codex's startup banner (workdir, model, …)
)

var (
	execResult  = regexp.MustCompile(`^\s*(succeeded|exited \d+|failed)\b.* in \d+(\.\d+)?m?s:?\s*$`)
	errorWord   = regexp.MustCompile(`(?i)(^|[^a-z])(error|errors|failed|failure|panic|fatal|traceback|exception)([^a-z]|$)`)
	warnWord    = regexp.MustCompile(`(?i)(^|[^a-z])(warn|warning|deprecated)([^a-z]|$)`)
	inlineToken = regexp.MustCompile("`[^`\n]+`|\\*\\*[^*\n]+\\*\\*")
	heading     = regexp.MustCompile(`^#{1,6} `)
	// Codex's own diagnostics: "2026-12-12T23:33:02.080Z ERROR codex_core::…".
	stampedLevel = regexp.MustCompile(`^\d{4}-\d\d-\d\dT[\d:.]+Z?\s+(ERROR|WARN)\b`)
)

// Highlight splits content into lines of spans. Terminal escape codes in
// the log are dropped.
func Highlight(content string) []Line {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	raw := strings.Split(content, "\n")
	lines := make([]Line, 0, len(raw))
	st := stProse
	fence := false
	for _, s := range raw {
		if strings.Contains(s, "\x1b") {
			s = ansi.Strip(s)
		}
		s = strings.TrimRight(s, "\r")
		var line Line
		line, st, fence = highlightLine(s, st, fence)
		lines = append(lines, line)
	}
	return lines
}

func one(k Kind, s string) Line {
	if s == "" {
		return Line{}
	}
	return Line{{Kind: k, Text: s}}
}

func highlightLine(s string, st state, fence bool) (Line, state, bool) {
	trimmed := strings.TrimSpace(s)

	// Lines tickbox itself writes win over any state.
	if strings.HasPrefix(s, "tickbox: ") {
		return metaLine(s), stProse, false
	}
	if strings.HasPrefix(trimmed, "✗ ") {
		return one(Error, s), st, fence
	}
	if strings.HasPrefix(s, "→ ") {
		return toolLine(s), stProse, false
	}
	if codexSections[s] {
		next := map[string]state{
			"user": stPrompt, "thinking": stThink, "exec": stExec,
			"apply patch": stOutput, "file update": stOutput, "turn diff": stDiff,
			"tokens used": stTokens, "mcp": stMCPCall,
		}[s]
		return one(Section, s), next, false
	}

	if strings.HasPrefix(s, "OpenAI Codex v") {
		return one(Section, s), stBanner, false
	}
	if m := stampedLevel.FindStringSubmatch(s); m != nil {
		if m[1] == "ERROR" {
			return one(Error, s), st, fence
		}
		return one(Warn, s), st, fence
	}
	if s == "Reading additional input from stdin..." {
		return one(Output, s), st, fence
	}

	switch st {
	case stBanner:
		if k, v, ok := strings.Cut(s, ": "); ok && len(k) < 24 {
			return Line{{Kind: Note, Text: k + ": "}, {Kind: Text, Text: v}}, stBanner, false
		}
		return one(Output, s), stBanner, false
	case stPrompt, stThink:
		return one(Output, s), st, false
	case stTokens:
		return one(Output, s), stProse, false
	case stExec:
		if trimmed == "" {
			return Line{}, stExec, false
		}
		return commandLine(s), stOutput, false
	case stMCPCall:
		return one(Command, s), stOutput, false
	case stOutput, stDiff:
		if execResult.MatchString(s) {
			if strings.HasPrefix(trimmed, "succeeded") {
				return one(OK, s), stOutput, false
			}
			return one(Error, s), stOutput, false
		}
		if strings.HasPrefix(s, "diff --git ") {
			return one(Hunk, s), stDiff, false
		}
		if st == stDiff {
			return diffLine(s), stDiff, false
		}
		if strings.HasPrefix(s, "patch: ") {
			if strings.Contains(s, "completed") {
				return one(OK, s), stOutput, false
			}
			return one(Error, s), stOutput, false
		}
		return outputLine(s), stOutput, false
	}

	// Prose: the agent talking, possibly in Markdown.
	if strings.HasPrefix(trimmed, "```") {
		return one(Code, s), stProse, !fence
	}
	if fence {
		return one(Code, s), stProse, true
	}
	if strings.HasPrefix(s, "diff --git ") {
		return one(Hunk, s), stDiff, false
	}
	if heading.MatchString(trimmed) {
		return one(Strong, s), stProse, false
	}
	return proseLine(s), stProse, false
}

// metaLine colours a "tickbox: …" note by what it reports.
func metaLine(s string) Line {
	rest := strings.TrimPrefix(s, "tickbox: ")
	kind := Note
	switch {
	case strings.HasPrefix(rest, "finished"), strings.Contains(rest, " finished in "):
		kind = OK
	case rest == "stopped":
		kind = Warn
	case strings.HasPrefix(rest, "reading agent output"):
		kind = Error
	}
	line := Line{{Kind: Meta, Text: "tickbox:"}, {Kind: Note, Text: " "}}
	// "key: value" notes show the key dimmer than the value.
	if kind == Note {
		if i := strings.Index(rest, ": "); i > 0 && i < 24 && !strings.ContainsAny(rest[:i], "\"/") {
			return append(line, Span{Kind: Note, Text: rest[:i+2]}, Span{Kind: Text, Text: rest[i+2:]})
		}
		for _, prefix := range []string{"model ", "working in "} {
			if strings.HasPrefix(rest, prefix) {
				return append(line, Span{Kind: Note, Text: prefix}, Span{Kind: Text, Text: rest[len(prefix):]})
			}
		}
	}
	return append(line, Span{Kind: kind, Text: rest})
}

// toolLine colours "→ Name argument".
func toolLine(s string) Line {
	rest := strings.TrimPrefix(s, "→ ")
	name, arg, _ := strings.Cut(rest, " ")
	line := Line{{Kind: Tool, Text: "→ " + name}}
	if arg != "" {
		kind := Arg
		if name == "Bash" {
			kind = Command
		}
		line = append(line, Span{Kind: Text, Text: " "}, Span{Kind: kind, Text: arg})
	}
	return line
}

// commandLine colours Codex's "/bin/bash -lc '…' in /dir" line, dimming
// the shell wrapper and the folder so the command itself stands out.
func commandLine(s string) Line {
	body, dir := s, ""
	if i := strings.LastIndex(s, " in /"); i > 0 {
		body, dir = s[:i], s[i:]
	}
	var line Line
	for _, shell := range []string{"/usr/bin/bash -lc ", "/bin/bash -lc ", "bash -lc ", "/bin/zsh -lc ", "/usr/bin/zsh -lc ", "/bin/sh -c "} {
		if strings.HasPrefix(body, shell) {
			line = append(line, Span{Kind: Output, Text: shell})
			body = body[len(shell):]
			break
		}
	}
	line = append(line, Span{Kind: Command, Text: body})
	if dir != "" {
		line = append(line, Span{Kind: Output, Text: dir})
	}
	return line
}

func diffLine(s string) Line {
	switch {
	case strings.HasPrefix(s, "+++ "), strings.HasPrefix(s, "--- "),
		strings.HasPrefix(s, "@@"), strings.HasPrefix(s, "index "),
		strings.HasPrefix(s, "new file mode"), strings.HasPrefix(s, "deleted file mode"):
		return one(Hunk, s)
	case strings.HasPrefix(s, "+"):
		return one(Added, s)
	case strings.HasPrefix(s, "-"):
		return one(Removed, s)
	}
	return one(Output, s)
}

// outputLine is tool output: dimmed, but errors and warnings show.
func outputLine(s string) Line {
	switch {
	case errorWord.MatchString(s):
		return one(Error, s)
	case warnWord.MatchString(s):
		return one(Warn, s)
	}
	return one(Output, s)
}

// proseLine picks out `code` and **bold** in the agent's prose.
func proseLine(s string) Line {
	if s == "" {
		return Line{}
	}
	var line Line
	last := 0
	for _, m := range inlineToken.FindAllStringIndex(s, -1) {
		if m[0] > last {
			line = append(line, Span{Kind: Text, Text: s[last:m[0]]})
		}
		tok := s[m[0]:m[1]]
		if strings.HasPrefix(tok, "`") {
			line = append(line, Span{Kind: Code, Text: tok})
		} else {
			line = append(line, Span{Kind: Strong, Text: tok[2 : len(tok)-2]})
		}
		last = m[1]
	}
	if last < len(s) {
		line = append(line, Span{Kind: Text, Text: s[last:]})
	}
	return line
}

// Flatten joins lines into one list of spans with "\n" spans between
// them, the shape the desktop app renders.
func Flatten(lines []Line) []Span {
	n := len(lines)
	for _, l := range lines {
		n += len(l)
	}
	out := make([]Span, 0, n)
	for i, l := range lines {
		if i > 0 {
			l = append(Line{{Kind: Text, Text: "\n"}}, l...)
		}
		// Merge neighbours of the same kind to keep the list short.
		for _, sp := range l {
			if k := len(out) - 1; k >= 0 && out[k].Kind == sp.Kind {
				out[k].Text += sp.Text
				continue
			}
			out = append(out, sp)
		}
	}
	return out
}
