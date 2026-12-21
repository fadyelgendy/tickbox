package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// Conversation mode: the user talks with an agent about a task, to plan or
// discuss it, from the task details screen. Each message the user sends
// starts a detached `tickbox chat-run` that runs the agent read-only in the
// project's folder and stores its reply. Later messages continue the same
// agent session, so the agent remembers the conversation. When an agent is
// later assigned to the task, the conversation is part of its prompt.

func chatLogPath(dbPath string, id int64) string {
	return filepath.Join(LogDir(dbPath), fmt.Sprintf("chat-%d.log", id))
}

// ChatAgentFor picks the agent to talk with about task (the zero Task for
// the assistant): the one the
// conversation is already with, else the agent that worked on or is queued
// for the task, else the first enabled, installed agent.
func ChatAgentFor(ctx context.Context, db *store.Store, task model.Task) string {
	if id, err := db.ChatAgent(ctx, task.ID); err == nil && id != "" {
		return id
	}
	usable := func(id string) bool {
		kind, ok := Lookup(id)
		if !ok {
			return false
		}
		cfg, err := db.AgentSettings(ctx, id)
		if err != nil {
			cfg = model.DefaultAgentSettings(id)
		}
		return cfg.Enabled && kind.InstalledWith(cfg)
	}
	if task.AgentRun != nil && usable(task.AgentRun.Agent) {
		return task.AgentRun.Agent
	}
	if task.PendingAgent != "" && usable(task.PendingAgent) {
		return task.PendingAgent
	}
	for _, k := range Kinds {
		if usable(k.ID) {
			return k.ID
		}
	}
	return ""
}

// SendChat adds the user's message to the task's conversation with the
// agent kindID ("" picks one with ChatAgentFor) and starts the agent on its
// reply in the background. It returns the pending reply.
//
// taskID store.AssistantChat talks with the assistant, about no task.
func SendChat(ctx context.Context, db *store.Store, dbPath string, taskID int64, kindID, body string) (model.ChatMessage, error) {
	var task model.Task
	if taskID != store.AssistantChat {
		var err error
		if task, err = db.Task(ctx, taskID); err != nil {
			return model.ChatMessage{}, err
		}
	}
	if current, err := db.ChatAgent(ctx, taskID); err == nil && current != "" {
		kindID = current // one conversation, one agent session
	}
	if kindID == "" {
		kindID = ChatAgentFor(ctx, db, task)
	}
	if kindID == "" {
		return model.ChatMessage{}, errors.New("no AI agent is available: install Claude Code or Codex, or enable one in Agents settings")
	}
	kind, ok := Lookup(kindID)
	if !ok {
		return model.ChatMessage{}, fmt.Errorf("unknown agent %q", kindID)
	}
	cfg, err := db.AgentSettings(ctx, kind.ID)
	if err != nil {
		cfg = model.DefaultAgentSettings(kind.ID)
	}
	if !cfg.Enabled {
		return model.ChatMessage{}, fmt.Errorf("%s is disabled in Agents settings", kind.Name)
	}
	if !kind.InstalledWith(cfg) {
		return model.ChatMessage{}, fmt.Errorf("%s isn't installed: %q was not found", kind.Name, kind.Binary)
	}
	exe, err := executable()
	if err != nil {
		return model.ChatMessage{}, fmt.Errorf("find tickbox binary: %w", err)
	}
	absDB, err := filepath.Abs(dbPath)
	if err != nil {
		return model.ChatMessage{}, err
	}
	_, reply, err := db.SendChatMessage(ctx, taskID, kind.ID, body, func(id int64) string { return chatLogPath(absDB, id) })
	if err != nil {
		return model.ChatMessage{}, err
	}
	pid, err := launch(exe, "chat-run", absDB, reply.ID, reply.LogPath)
	if err != nil {
		_ = db.FinishChatReply(ctx, reply.ID, model.ChatFailed, "", "couldn't start the agent: "+err.Error())
		return model.ChatMessage{}, err
	}
	reply.PID = pid
	return reply, db.SetChatPID(ctx, reply.ID, pid)
}

// StopChat stops the agent writing a reply.
func StopChat(ctx context.Context, db *store.Store, reply model.ChatMessage) error {
	if !reply.Pending() {
		return store.ErrChatReplied
	}
	if reply.PID > 0 {
		if err := stopProcess(reply.PID); err != nil {
			return fmt.Errorf("stop agent: %w", err)
		}
	}
	err := db.FinishChatReply(ctx, reply.ID, model.ChatCancelled, "", "Stopped by you.")
	if errors.Is(err, store.ErrChatReplied) {
		return nil
	}
	return err
}

// ClearChat deletes the task's conversation and its logs, so the next
// message starts over in a new agent session.
func ClearChat(ctx context.Context, db *store.Store, taskID int64) error {
	logs, err := db.ClearChat(ctx, taskID)
	for _, p := range logs {
		_ = os.Remove(p)
	}
	return err
}

// reapStaleChats fails replies whose runner is gone.
func reapStaleChats(ctx context.Context, db *store.Store) int {
	replies, err := db.PendingChatReplies(ctx)
	if err != nil {
		return 0
	}
	reaped := 0
	for _, m := range replies {
		reason := ""
		switch {
		case m.PID > 0 && !alive(m.PID):
			reason = "The agent stopped before it replied."
		case m.PID == 0 && time.Since(m.CreatedAt) > startGrace:
			reason = "The agent never started."
		}
		if reason != "" && db.FinishChatReply(ctx, m.ID, model.ChatFailed, "", reason) == nil {
			reaped++
		}
	}
	return reaped
}

// ChatActivity is the latest thing a replying agent did, read from the end
// of its log, such as "Read internal/store/chat.go"; "" if nothing yet.
func ChatActivity(logPath string) string {
	tail, err := ReadLogTail(logPath, 8*1024)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimRight(tail, "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(lines[i]), "→ "); ok {
			return toolActivity(rest)
		}
	}
	return ""
}

// toolActivity turns a "Tool argument" log line into a short phrase.
func toolActivity(line string) string {
	name, arg, _ := strings.Cut(line, " ")
	arg = strings.TrimSpace(arg)
	if name == "Read" || name == "Glob" {
		arg = filepath.Base(arg)
	}
	verb := map[string]string{
		"Read": "Reading", "Grep": "Searching for", "Glob": "Looking for", "Bash": "Running",
		"WebFetch": "Fetching", "WebSearch": "Searching the web for", "Task": "Delegating", "Agent": "Delegating",
		"TodoWrite": "Planning", "Skill": "Loading skill",
	}[name]
	if strings.HasPrefix(name, "mcp__tickbox__") {
		return "Updating the task"
	}
	if verb == "" {
		verb = "Using " + name
	}
	if arg == "" {
		return verb + "…"
	}
	return verb + " " + firstLine(arg, 60)
}

// RunChat writes the agent's reply to a message in a task's conversation.
// It is what `tickbox chat-run` executes, detached from the apps.
func RunChat(ctx context.Context, db *store.Store, dbPath string, replyID int64) error {
	reply, err := db.ChatMessage(ctx, replyID)
	if err != nil {
		return err
	}
	if !reply.Pending() {
		return nil // stopped before it got going
	}
	logFile, err := os.OpenFile(reply.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		_ = db.FinishChatReply(ctx, replyID, model.ChatFailed, "", "couldn't open the log: "+err.Error())
		return err
	}
	defer func() { _ = logFile.Close() }()
	log := &syncWriter{w: logFile}
	fail := func(reason string) error {
		logf(log, "✗ %s", reason)
		_ = db.FinishChatReply(ctx, replyID, model.ChatFailed, "", reason)
		return errors.New(reason)
	}

	assistant := reply.TaskID == store.AssistantChat
	var task model.Task
	var project model.Project
	workdir := ""
	if assistant {
		// The assistant is about no project; it reads from the home folder.
		if workdir, err = os.UserHomeDir(); err != nil {
			return fail("couldn't find your home folder: " + err.Error())
		}
	} else {
		if task, err = db.Task(ctx, reply.TaskID); err != nil {
			return fail("couldn't load the task: " + err.Error())
		}
		if project, err = db.ProjectByID(ctx, task.ProjectID); err != nil {
			return fail("couldn't load the project: " + err.Error())
		}
		workdir = project.SourcePath
	}
	kind, ok := Lookup(reply.Agent)
	if !ok {
		return fail(fmt.Sprintf("unknown agent %q", reply.Agent))
	}
	cfg, err := db.AgentSettings(ctx, kind.ID)
	if err != nil {
		cfg = model.DefaultAgentSettings(kind.ID)
	}
	binary := kind.ResolvePath(cfg.BinaryPath)
	if binary == "" {
		return fail(fmt.Sprintf("%s isn't installed: %q was not found", kind.Name, kind.Binary))
	}
	if info, err := os.Stat(workdir); err != nil || !info.IsDir() {
		return fail("the source location " + workdir + " is not a folder")
	}
	exe, err := executable()
	if err != nil {
		return fail("couldn't find the tickbox binary: " + err.Error())
	}
	messages, err := db.ChatMessages(ctx, reply.TaskID)
	if err != nil {
		return fail("couldn't load the conversation: " + err.Error())
	}
	message := ""
	for _, m := range messages {
		if m.ID < replyID && m.Role == model.ChatUser {
			message = m.Body
		}
	}
	if message == "" {
		return fail("there is no message to reply to")
	}

	sessionID, err := db.ChatSession(ctx, reply.TaskID, kind.ID, replyID)
	if err != nil {
		return fail("couldn't look up the conversation's session: " + err.Error())
	}
	resume := sessionID != ""
	prompt := ChatFollowUpPrompt(message)
	if !resume {
		prompt = ChatPromptFor(task, project, cfg, message)
		if assistant {
			prompt = AssistantPrompt(workdir, message)
		}
		if kind.ID == "claude" {
			sessionID = newSessionID()
		}
	}
	if sessionID != "" {
		_ = db.SetChatSession(ctx, replyID, sessionID)
	}
	session := &sessionRecorder{id: sessionID, save: func(id string) { _ = db.SetChatSession(ctx, replyID, id) }}

	var extraDirs []string
	if len(task.Attachments) > 0 {
		extraDirs = append(extraDirs, filepath.Dir(task.Attachments[0].Path))
	}
	extraDirs = append(extraDirs, skillDirs(task.Skills, workdir)...)
	summaryPath := reply.LogPath + ".summary"
	_ = os.Remove(summaryPath)
	defer func() { _ = os.Remove(summaryPath) }()
	cmd := exec.Command(binary, kind.args(invocation{
		prompt:      prompt,
		workdir:     workdir,
		exe:         exe,
		dbPath:      dbPath,
		taskID:      task.ID,
		summaryPath: summaryPath,
		access:      model.ParseAgentAccess(string(project.AgentAccess)),
		settings:    cfg,
		extraDirs:   extraDirs,
		sessionID:   sessionID,
		resume:      resume,
		readOnly:    true,
	})...)
	cmd.Dir = workdir
	output := io.Writer(log)
	if kind.ID == "codex" {
		output = &codexSessionSniffer{w: log, found: session.set}
	}
	cmd.Stderr = output
	var stream io.ReadCloser
	if kind.ID == "claude" {
		if stream, err = cmd.StdoutPipe(); err != nil {
			return fail(err.Error())
		}
	} else {
		cmd.Stdout = output
	}
	if assistant {
		logf(log, "tickbox: %s is replying as the assistant (read-only)", kind.Name)
	} else {
		logf(log, "tickbox: %s is replying in the conversation on task #%d %q (read-only)", kind.Name, task.ID, task.Title)
	}
	if err := cmd.Start(); err != nil {
		return fail("couldn't start " + kind.Name + ": " + err.Error())
	}
	_ = db.SetChatPID(ctx, replyID, os.Getpid())

	var cancelled atomic.Bool
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	go func() {
		if _, ok := <-signals; ok {
			cancelled.Store(true)
			_ = cmd.Process.Signal(os.Interrupt)
			time.AfterFunc(10*time.Second, func() { _ = cmd.Process.Kill() })
		}
	}()

	result := claudeResult{}
	if stream != nil {
		result = renderClaudeStream(stream, log, session.set)
	}
	waitErr := cmd.Wait()
	if cancelled.Load() {
		logf(log, "tickbox: stopped")
		_ = db.FinishChatReply(ctx, replyID, model.ChatCancelled, "", "Stopped by you.")
		return nil
	}
	text := result.text
	if kind.ID == "codex" {
		if data, err := os.ReadFile(summaryPath); err == nil {
			text = string(data)
		}
	}
	switch {
	case waitErr != nil:
		return fail(fmt.Sprintf("%s exited with an error (%v).", kind.Name, waitErr))
	case result.isError:
		reason := kind.Name + " reported an error."
		if t := strings.TrimSpace(text); t != "" {
			reason += " " + firstLine(t, 200)
		}
		return fail(reason)
	case strings.TrimSpace(text) == "":
		return fail(kind.Name + " finished without a reply.")
	}
	_ = db.FinishChatReply(ctx, replyID, model.ChatDone, text, "")
	return nil
}

// ChatPromptFor opens a conversation with an agent about a task: the task,
// how to behave in the conversation, and the user's first message.
func ChatPromptFor(task model.Task, project model.Project, settings model.AgentSettings, message string) string {
	var b strings.Builder
	b.WriteString("The user wants to talk with you about a task from their tickbox task list: to plan it, discuss approaches, or ask questions before (or while) it is worked on. This is a conversation, not the work itself.\n\n")
	b.WriteString(taskBrief(task, project, settings))
	fmt.Fprintf(&b, `
How to converse:
- Your working folder is %[1]s. Read code and docs there and research as much as helps you answer well, but don't change any files and don't run commands that change anything: you are in read-only mode.
- Reply like a thoughtful colleague: direct, concrete and concise. Use Markdown when it helps (lists, short code blocks).
- If something is unclear, ask the user in your reply; they answer in the conversation. Don't use the ask_user tool.
- When the user agrees on a plan, you may update the task with the tickbox MCP tools (task_id %[2]d), for example add_subtask for the steps you agreed on, but only when they ask for it or clearly agree.
- When the user wants the work done, tell them to assign an agent to the task: the agent they assign gets this conversation with the task.

The user's message:

%[3]s
`, project.SourcePath, task.ID, strings.TrimSpace(message))
	return b.String()
}

// AssistantPrompt opens a conversation with the assistant: a general chat
// with an AI agent outside of any task.
func AssistantPrompt(workdir, message string) string {
	return fmt.Sprintf(`The user is chatting with you from tickbox, their task manager (a terminal and desktop app), outside of any one task. Help with whatever they ask: questions, ideas, writing, code, or their tasks and projects.

How to converse:
- You start in their home folder, %[1]s. Read files and research as much as helps you answer well, but don't change any files and don't run commands that change anything: you are in read-only mode.
- The tickbox MCP tools show their projects and tasks (list_projects, list_tasks, get_task). Use them when the user asks about their work. Create or change tasks only when the user asks you to.
- Reply like a thoughtful colleague: direct, concrete and concise. Use Markdown when it helps (lists, short code blocks).
- If something is unclear, ask the user in your reply; they answer in the conversation. Don't use the ask_user tool.
- When the user wants work done in a project, suggest they make it a task and assign an agent to it, or offer to create the task for them.

The user's message:

%[2]s
`, workdir, strings.TrimSpace(message))
}

// ChatFollowUpPrompt carries the user's next message in a conversation.
func ChatFollowUpPrompt(message string) string {
	return strings.TrimSpace(message)
}

// taskBrief describes the task for an agent, without the instructions for
// working on it.
func taskBrief(task model.Task, project model.Project, settings model.AgentSettings) string {
	full := PromptFor(task, project, settings)
	// PromptFor ends with how to work on the task; keep everything before.
	if i := strings.Index(full, "\nHow to work:\n"); i >= 0 {
		full = full[:i+1]
	}
	return strings.TrimPrefix(full, "You are working on a task from the user's tickbox task list.\n\n")
}

// maxConversationInPrompt caps how much of a conversation goes into an
// agent's prompt; older messages are dropped first.
const maxConversationInPrompt = 24 * 1024

// ConversationForPrompt renders a task's conversation for the prompt of an
// agent assigned to the task, or "" if there is none.
func ConversationForPrompt(messages []model.ChatMessage) string {
	var parts []string
	for _, m := range messages {
		body := strings.TrimSpace(m.Body)
		if body == "" || m.Status != model.ChatDone {
			continue
		}
		who := "User"
		if m.Role == model.ChatAgent {
			who = Name(m.Agent)
		}
		parts = append(parts, fmt.Sprintf("[%s]\n%s", who, body))
	}
	if len(parts) == 0 {
		return ""
	}
	dropped := false
	for len(parts) > 1 && len(strings.Join(parts, "\n\n")) > maxConversationInPrompt {
		parts = parts[1:]
		dropped = true
	}
	text := strings.Join(parts, "\n\n")
	if r := []rune(text); len(r) > maxConversationInPrompt {
		text = "…" + string(r[len(r)-maxConversationInPrompt:])
		dropped = true
	}
	var b strings.Builder
	b.WriteString("\nConversation. Before assigning you, the user discussed this task with an AI agent. Follow the plan and decisions agreed there; if the task above has changed since, the task wins:\n")
	if dropped {
		b.WriteString("(earlier messages left out)\n")
	}
	b.WriteString("<conversation>\n")
	b.WriteString(text)
	b.WriteString("\n</conversation>\n")
	return b.String()
}
