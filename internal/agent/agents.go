// Package agent starts AI coding agents (Claude Code, Codex) on tasks and
// supervises them until they finish.
package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
)

// Kind is an AI agent tickbox can run.
type Kind struct {
	ID          string // stored in agent_runs.agent
	Name        string // shown to the user
	Binary      string // command looked up on PATH
	Description string // short summary shown on the Agents screen
	InstallURL  string // webpage with installation instructions
}

// Kinds lists the supported agents in the order they are offered.
var Kinds = []Kind{
	{
		ID:          "claude",
		Name:        "Claude Code",
		Binary:      "claude",
		Description: "Anthropic's coding agent CLI for editing files, running commands and ticking subtasks.",
		InstallURL:  "https://code.claude.com/docs/en/setup",
	},
	{
		ID:          "codex",
		Name:        "Codex",
		Binary:      "codex",
		Description: "OpenAI's coding agent CLI for working on tasks in your project folder.",
		InstallURL:  "https://developers.openai.com/codex/cli",
	},
}

// Lookup returns the agent with the given ID.
func Lookup(id string) (Kind, bool) {
	for _, k := range Kinds {
		if k.ID == id {
			return k, true
		}
	}
	return Kind{}, false
}

// Name returns the display name for an agent ID, or the ID itself.
func Name(id string) string {
	if k, ok := Lookup(id); ok {
		return k.Name
	}
	return id
}

// lookPath is exec.LookPath, replaceable in tests.
var lookPath = exec.LookPath

// Path returns the resolved path to the agent's command on PATH, or "" if
// it isn't installed.
func (k Kind) Path() string {
	path, err := lookPath(k.Binary)
	if err != nil {
		return ""
	}
	return path
}

// Installed reports whether the agent's command is on PATH.
func (k Kind) Installed() bool {
	return k.Path() != ""
}

// ResolvePath returns the executable path to run for k, preferring
// binaryOverride when configured and falling back to PATH lookup for k.Binary.
// Returns "" if the executable cannot be found.
func (k Kind) ResolvePath(binaryOverride string) string {
	raw := strings.TrimSpace(binaryOverride)
	if raw == "" {
		return k.Path()
	}
	if strings.ContainsAny(raw, `/\`) || raw == "~" {
		p := raw
		if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
			home, err := os.UserHomeDir()
			if err != nil {
				return ""
			}
			p = filepath.Join(home, p[1:])
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			return ""
		}
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			return ""
		}
		return abs
	}
	path, err := lookPath(raw)
	if err != nil {
		return ""
	}
	return path
}

// InstalledWith reports whether the agent executable can be found using cfg.
func (k Kind) InstalledWith(cfg model.AgentSettings) bool {
	return k.ResolvePath(cfg.BinaryPath) != ""
}

// invocation is everything needed to build an agent's command line.
type invocation struct {
	prompt      string
	workdir     string
	exe         string // the tickbox binary, for the MCP server
	dbPath      string
	taskID      int64 // the task and run, so the agent's questions reach them
	runID       int64
	summaryPath string // where Codex writes its final message
	access      model.AgentAccess
	settings    model.AgentSettings
	// extraDirs are folders outside workdir the agent may read, such as
	// the task's attachments.
	extraDirs []string
	// sessionID is the agent session to use. With resume set it is an
	// earlier session to continue; otherwise, for Claude, the ID the new
	// session gets.
	sessionID string
	resume    bool
	// readOnly runs the agent for a conversation: it may read and research
	// but not change files (Claude without edit tools or write approval,
	// Codex's read-only sandbox),
	// and it doesn't ask the user questions through tickbox.
	readOnly bool
}

// args returns the command-line arguments for the agent. Both run without
// a person watching. With full access (the default) they skip permission
// prompts and sandboxing: Claude's bypassPermissions mode, Codex's
// --dangerously-bypass-approvals-and-sandbox. Guarded, Claude's auto
// permission mode approves routine edits and commands and blocks risky
// ones, and Codex runs commands in its workspace-write sandbox, limited to
// the folder, reviewing approval requests itself.
// Each gets tickbox's MCP server so it can tick subtasks and ask the user
// questions (ask_user). Guarded Claude runs also send the permission
// prompts its auto mode would raise to the user, through approve_action.
func (k Kind) args(inv invocation) []string {
	mcpArgs := []string{"mcp", "--db", inv.dbPath}
	if inv.taskID > 0 {
		mcpArgs = append(mcpArgs, "--task", fmt.Sprint(inv.taskID))
	}
	if inv.runID > 0 {
		mcpArgs = append(mcpArgs, "--run", fmt.Sprint(inv.runID))
	}
	switch k.ID {
	case "claude":
		mcpConfig, _ := json.Marshal(map[string]any{
			"mcpServers": map[string]any{
				"tickbox": map[string]any{"type": "stdio", "command": inv.exe, "args": mcpArgs},
			},
		})
		mode := "bypassPermissions"
		switch {
		case inv.readOnly:
			// Headless, the default mode runs read-only tools and commands
			// and denies anything that would change files. (Plan mode
			// would also block tickbox's own tools.)
			mode = "default"
		case inv.access == model.AccessGuarded:
			mode = "auto"
		}
		args := []string{
			"-p", inv.prompt,
			"--output-format", "stream-json", "--verbose",
			"--permission-mode", mode,
			"--mcp-config", string(mcpConfig),
			"--allowedTools", "mcp__tickbox",
		}
		switch {
		case inv.readOnly:
			// No edits; and the user is right there in the conversation.
			args = append(args, "--disallowedTools", "Edit,Write,NotebookEdit,mcp__tickbox__ask_user")
		case inv.access == model.AccessGuarded:
			args = append(args, "--permission-prompt-tool", "mcp__tickbox__approve_action")
		}
		if m := strings.TrimSpace(inv.settings.Model); m != "" {
			args = append(args, "--model", m)
		}
		if effort, ok := model.NormalizeAgentEffort(inv.settings.Effort); ok && effort != "" {
			args = append(args, "--effort", effort)
		}
		if extra, err := model.SplitCLIArgs(inv.settings.ExtraArgs); err == nil && len(extra) > 0 {
			args = append(args, extra...)
		}
		for _, dir := range inv.extraDirs {
			args = append(args, "--add-dir", dir)
		}
		switch {
		case inv.sessionID != "" && inv.resume:
			args = append(args, "--resume", inv.sessionID)
		case inv.sessionID != "":
			args = append(args, "--session-id", inv.sessionID)
		}
		return args
	case "codex":
		command, _ := json.Marshal(inv.exe)
		mcpArgsJSON, _ := json.Marshal(mcpArgs)
		permissions := "--dangerously-bypass-approvals-and-sandbox"
		if inv.access == model.AccessGuarded {
			// Implies the workspace-write sandbox; Codex rejects it
			// together with a --sandbox flag.
			permissions = "--approve-for-me"
		}
		if inv.readOnly {
			// A config value, unlike --sandbox, also applies on resume.
			permissions = `--config=sandbox_mode="read-only"`
		}
		args := []string{
			"exec",
			permissions,
			"--skip-git-repo-check",
			"--color", "never",
			"-C", inv.workdir,
			"-o", inv.summaryPath,
			// JSON strings and arrays are valid TOML values.
			"-c", "mcp_servers.tickbox.command=" + string(command),
			"-c", "mcp_servers.tickbox.args=" + string(mcpArgsJSON),
			// ask_user waits for the user, who may take hours.
			"-c", "mcp_servers.tickbox.tool_timeout_sec=" + fmt.Sprint(int(QuestionTimeout.Seconds())),
		}
		if m := strings.TrimSpace(inv.settings.Model); m != "" {
			args = append(args, "-m", m)
		}
		if effort, ok := model.NormalizeAgentEffort(inv.settings.Effort); ok && effort != "" {
			if effort == "max" {
				effort = "xhigh"
			}
			val, _ := json.Marshal(effort)
			args = append(args, "-c", "model_reasoning_effort="+string(val))
		}
		if extra, err := model.SplitCLIArgs(inv.settings.ExtraArgs); err == nil && len(extra) > 0 {
			args = append(args, extra...)
		}
		if inv.resume && inv.sessionID != "" {
			// exec's options carry over to its resume subcommand.
			args = append(args, "resume", inv.sessionID)
		}
		return append(args, inv.prompt)
	}
	return nil
}

// QuestionTimeout is how long an agent's MCP calls may wait for the user to
// answer a question, a little longer than the server itself waits.
const QuestionTimeout = 24 * time.Hour

// AccessDescription explains an access level in a few words, for logs and
// settings.
func AccessDescription(access model.AgentAccess) string {
	if access == model.AccessGuarded {
		return "guarded: works on its own; risky actions need your approval"
	}
	return "full access: no permission prompts or sandbox; it can run any command and change any file you can"
}

// SessionDescription explains a session mode in a few words, for logs and
// settings.
func SessionDescription(session model.AgentSession) string {
	if session == model.SessionSame {
		return "same session: tasks in this project share one agent session to keep prior context"
	}
	return "separate session (default): each task runs in a new agent session to avoid context poisoning"
}

// Prompt is the instruction given to an agent working on task.
func Prompt(task model.Task, project model.Project) string {
	return PromptFor(task, project, model.AgentSettings{})
}

// PromptFor is the instruction given to an agent working on task, including
// any global instructions configured for that agent on the Agents screen.
func PromptFor(task model.Task, project model.Project, settings model.AgentSettings) string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are working on a task from the user's tickbox task list.\n\n")
	fmt.Fprintf(&b, "Task #%d: %s\n", task.ID, task.Title)
	fmt.Fprintf(&b, "Project: %s\n", project.Name)
	priorities := []string{"none", "low", "medium", "high"}
	if p := int(task.Priority); p > 0 && p < len(priorities) {
		fmt.Fprintf(&b, "Priority: %s\n", priorities[p])
	}
	if task.DueAt != nil {
		fmt.Fprintf(&b, "Due: %s\n", task.DueAt.Local().Format(time.RFC1123))
	}
	if len(task.Tags) > 0 {
		names := make([]string, len(task.Tags))
		for i, tag := range task.Tags {
			names[i] = "#" + tag.Name
		}
		fmt.Fprintf(&b, "Tags: %s\n", strings.Join(names, " "))
	}
	if notes := strings.TrimSpace(task.Notes); notes != "" {
		fmt.Fprintf(&b, "\nNotes:\n%s\n", notes)
	}
	if len(task.Subtasks) > 0 {
		fmt.Fprintf(&b, "\nChecklist (subtask id: title):\n")
		for _, sub := range task.Subtasks {
			mark := " "
			if sub.Done {
				mark = "x"
			}
			fmt.Fprintf(&b, "- [%s] %d: %s\n", mark, sub.ID, sub.Title)
		}
	}
	if len(task.Attachments) > 0 {
		fmt.Fprintf(&b, "\nAttached files (attachment id: name, path). Read them; they are part of the task:\n")
		for _, a := range task.Attachments {
			fmt.Fprintf(&b, "- %d: %s (%s, %s) at %s\n", a.ID, a.Name, a.Mime, humanSize(a.Size), a.Path)
		}
		fmt.Fprintf(&b, "You can also read them with the tickbox read_attachment tool. Don't edit or move them.\n")
	}
	if len(task.Skills) > 0 {
		writeSkills(&b, task.Skills, Skills(project.SourcePath))
	}
	if instructions := strings.TrimSpace(settings.Instructions); instructions != "" {
		fmt.Fprintf(&b, "\nAgent instructions:\n%s\n", instructions)
	}
	if rules := strings.TrimSpace(project.AgentRules); rules != "" {
		fmt.Fprintf(&b, "\nProject rules. Follow them strictly; they override your defaults:\n%s\n", rules)
	}
	fmt.Fprintf(&b, `
How to work:
- Your working folder is %[1]s. Work only inside it.
- Other agents may be working in the same folder on other tasks at the same time. Leave changes you didn't make alone: don't revert, reformat or stash them, and stage only your own files when committing (no "git add -A" or "git commit -a").
- Work on your own and make reasonable choices, noting them in your summary. When you truly need the user (a decision only they can make, a choice between options, or approval before something risky or irreversible), call the tickbox ask_user tool (task_id %[2]d): it notifies the user and returns their answer. Ask one clear question at a time, give options when it is a choice, and don't ask about things you can decide yourself.
- The tickbox MCP server is connected. As you finish checklist items, tick them with set_subtask_done (task_id %[2]d). Use add_subtask for extra steps you discover.
- Don't change the task's status or append notes yourself; tickbox marks the task for review when you finish.
- End with a short summary of what you changed and anything the user should check. tickbox saves your final message as the run summary.
`, project.SourcePath, task.ID)
	return b.String()
}

// ResumePrompt is the instruction given to an agent continuing a session
// that was stopped or interrupted. The session already holds the original
// task; this restates it as it stands now, since it may have changed.
func ResumePrompt(task model.Task, project model.Project, prev model.AgentRun) string {
	return ResumePromptFor(task, project, prev, model.AgentSettings{})
}

// ResumePromptFor is ResumePrompt with per-agent settings applied.
func ResumePromptFor(task model.Task, project model.Project, prev model.AgentRun, settings model.AgentSettings) string {
	why := "was interrupted before it finished (the agent process ended unexpectedly)"
	if prev.Status == model.AgentCancelled {
		why = "was stopped by the user before it finished"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Your previous run on this task %s. Resume it: continue from where you left off, NOT from the beginning.\n\n", why)
	fmt.Fprintf(&b, `Before going on:
- Look at what you already did: your earlier messages in this conversation, the current state of the files (for example git status and git diff), and which checklist items are ticked.
- Don't redo work that is already done, and don't undo it. If a step was cut off half way, check it and finish it.
- An action you were running when you were stopped may not have completed; check before assuming it did.

The task as it stands now (the user may have edited it since):

`)
	b.WriteString(PromptFor(task, project, settings))
	return b.String()
}

// SharedSessionPrompt is the instruction given to an agent continuing a
// project's shared session on a new task.
func SharedSessionPrompt(task model.Task, project model.Project) string {
	return SharedSessionPromptFor(task, project, model.AgentSettings{})
}

// SharedSessionPromptFor is SharedSessionPrompt with per-agent settings applied.
func SharedSessionPromptFor(task model.Task, project model.Project, settings model.AgentSettings) string {
	var b strings.Builder
	fmt.Fprintf(&b, "You are continuing in this project's shared agent session on a new task. Earlier messages in this session are from previous tasks in the same project and provide context; focus on the new task below.\n\n")
	b.WriteString(PromptFor(task, project, settings))
	return b.String()
}

// writeSkills tells the agent which skills the user picked for the task and
// where to find them.
func writeSkills(b *strings.Builder, names []string, available []Skill) {
	if len(names) == 0 {
		return
	}
	fmt.Fprintf(b, "\nSkills. The user picked these agent skills for this task. Load and follow each one before you start and while you work (with the Skill tool if you have it, otherwise by reading its SKILL.md):\n")
	for _, name := range names {
		skill, ok := FindSkill(available, name)
		if !ok {
			fmt.Fprintf(b, "- %s (tickbox couldn't find it installed; use it if you have it)\n", name)
			continue
		}
		line := "- " + skill.Name
		if d := oneLine(skill.Description, 240); d != "" {
			line += ": " + d
		}
		fmt.Fprintf(b, "%s (%s)\n", line, skill.Path)
	}
}

// skillDirs are the folders of the task's picked skills, so an agent may
// read them even when they live outside its working folder.
func skillDirs(names []string, workdir string) []string {
	var dirs []string
	if len(names) == 0 {
		return nil
	}
	available := Skills(workdir)
	for _, name := range names {
		if skill, ok := FindSkill(available, name); ok && skill.Scope != "project" {
			dirs = append(dirs, filepath.Dir(skill.Path))
		}
	}
	return dirs
}

func oneLine(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > limit {
		s = strings.TrimSpace(string(r[:limit-1])) + "…"
	}
	return s
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}
