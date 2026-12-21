package agent

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// Run supervises one agent run: it starts the agent in the project's
// source folder, writes a readable log, and records how the run ended.
// It is what `tickbox agent-run` executes, detached from the TUI.
func Run(ctx context.Context, db *store.Store, dbPath string, runID int64) error {
	run, err := db.AgentRun(ctx, runID)
	if err != nil {
		return err
	}
	if !run.Status.Active() {
		return nil // stopped before it got going
	}
	logFile, err := os.OpenFile(run.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		_ = db.FinishAgentRun(ctx, runID, model.AgentFailed, "", "couldn't open the log: "+err.Error(), nil)
		return err
	}
	defer func() { _ = logFile.Close() }()
	log := &syncWriter{w: logFile}
	fail := func(reason string, code *int) error {
		logf(log, "✗ %s", reason)
		_ = db.FinishAgentRun(ctx, runID, model.AgentFailed, "", reason, code)
		return errors.New(reason)
	}

	task, err := db.Task(ctx, run.TaskID)
	if err != nil {
		return fail("couldn't load the task: "+err.Error(), nil)
	}
	project, err := db.ProjectByID(ctx, task.ProjectID)
	if err != nil {
		return fail("couldn't load the project: "+err.Error(), nil)
	}
	kind, ok := Lookup(run.Agent)
	if !ok {
		return fail(fmt.Sprintf("unknown agent %q", run.Agent), nil)
	}
	cfg, err := db.AgentSettings(ctx, kind.ID)
	if err != nil {
		cfg = model.DefaultAgentSettings(kind.ID)
	}
	if !cfg.Enabled {
		return fail(fmt.Sprintf("%s is disabled in Agents settings", kind.Name), nil)
	}
	binary := kind.ResolvePath(cfg.BinaryPath)
	if binary == "" {
		if cfg.BinaryPath != "" {
			return fail(fmt.Sprintf("%s binary %q was not found", kind.Name, cfg.BinaryPath), nil)
		}
		return fail(fmt.Sprintf("%s isn't installed: %q was not found on PATH", kind.Name, kind.Binary), nil)
	}
	if info, err := os.Stat(run.Workdir); err != nil || !info.IsDir() {
		return fail("the source location "+run.Workdir+" is not a folder", nil)
	}
	exe, err := executable()
	if err != nil {
		return fail("couldn't find the tickbox binary: "+err.Error(), nil)
	}

	var extraDirs []string
	if len(task.Attachments) > 0 {
		extraDirs = append(extraDirs, filepath.Dir(task.Attachments[0].Path))
	}
	extraDirs = append(extraDirs, skillDirs(task.Skills, run.Workdir)...)
	// Resuming continues the agent's earlier session with a prompt that
	// tells it to pick up where it stopped. A fresh Claude run gets its
	// session ID up front, so even a run killed early can be resumed.
	// When a project uses separate sessions (the default), each task gets
	// its own session to avoid context poisoning. When configured to use
	// the same session, a fresh run continues the project's latest session
	// for this agent unless another run is already active on it.
	sessionMode := model.ParseAgentSession(string(project.AgentSession))
	resume := run.ResumedFrom > 0 && run.SessionID != ""
	sharedSession := false
	var activeConflictRunID int64
	prompt := PromptFor(task, project, cfg)
	switch {
	case resume:
		prev, err := db.AgentRun(ctx, run.ResumedFrom)
		if err != nil {
			return fail("couldn't load the run to resume: "+err.Error(), nil)
		}
		prompt = ResumePromptFor(task, project, prev, cfg)
	case sessionMode == model.SessionSame:
		prevSession, activeID, err := db.ProjectAgentSession(ctx, project.ID, kind.ID, run.Workdir, runID)
		if err != nil {
			return fail("couldn't look up project session: "+err.Error(), nil)
		}
		if activeID > 0 {
			activeConflictRunID = activeID
		} else if prevSession != "" {
			run.SessionID = prevSession
			sharedSession = true
			prompt = SharedSessionPromptFor(task, project, cfg)
			if err := db.SetAgentRunSession(ctx, runID, run.SessionID); err != nil {
				return fail("couldn't record the session: "+err.Error(), nil)
			}
		}
		if !sharedSession && kind.ID == "claude" {
			run.SessionID = newSessionID()
			if err := db.SetAgentRunSession(ctx, runID, run.SessionID); err != nil {
				return fail("couldn't record the session: "+err.Error(), nil)
			}
		}
	case kind.ID == "claude":
		run.SessionID = newSessionID()
		if err := db.SetAgentRunSession(ctx, runID, run.SessionID); err != nil {
			return fail("couldn't record the session: "+err.Error(), nil)
		}
	}
	session := &sessionRecorder{id: run.SessionID, save: func(id string) { _ = db.SetAgentRunSession(ctx, runID, id) }}
	// A conversation the user had about the task goes with it; a resumed
	// run already has it from its first prompt.
	if !resume {
		if messages, err := db.ChatMessages(ctx, task.ID); err == nil {
			prompt += ConversationForPrompt(messages)
		}
	}

	summaryPath := run.LogPath + ".summary"
	_ = os.Remove(summaryPath)
	defer func() { _ = os.Remove(summaryPath) }()
	cmd := exec.Command(binary, kind.args(invocation{
		prompt:      prompt,
		workdir:     run.Workdir,
		exe:         exe,
		dbPath:      dbPath,
		taskID:      task.ID,
		runID:       runID,
		summaryPath: summaryPath,
		access:      model.ParseAgentAccess(string(project.AgentAccess)),
		settings:    cfg,
		extraDirs:   extraDirs,
		sessionID:   run.SessionID,
		resume:      resume || sharedSession,
	})...)
	cmd.Dir = run.Workdir
	// Claude Code gives up on MCP calls after its tool timeout; ask_user
	// may wait hours for the user.
	cmd.Env = append(os.Environ(), fmt.Sprintf("MCP_TOOL_TIMEOUT=%d", QuestionTimeout.Milliseconds()))
	// Codex prints its session ID in the header it writes; watch for it.
	output := io.Writer(log)
	if kind.ID == "codex" {
		output = &codexSessionSniffer{w: log, found: session.set}
	}
	cmd.Stderr = output
	var stream io.ReadCloser
	if kind.ID == "claude" {
		if stream, err = cmd.StdoutPipe(); err != nil {
			return fail(err.Error(), nil)
		}
	} else {
		cmd.Stdout = output
	}

	if resume {
		logf(log, "tickbox: resuming %s on task #%d %q where run #%d left off", kind.Name, task.ID, task.Title, run.ResumedFrom)
	} else {
		logf(log, "tickbox: starting %s on task #%d %q", kind.Name, task.ID, task.Title)
	}
	logf(log, "tickbox: working in %s", run.Workdir)
	logf(log, "tickbox: permissions: %s", AccessDescription(model.ParseAgentAccess(string(project.AgentAccess))))
	switch {
	case resume:
		logf(log, "tickbox: session: %s (resuming this task's session %s)", SessionDescription(sessionMode), run.SessionID)
	case sharedSession:
		logf(log, "tickbox: session: same session (continuing project session %s)", run.SessionID)
	case sessionMode == model.SessionSame && activeConflictRunID > 0:
		logf(log, "tickbox: session: same session is set, but run #%d is currently active for %s in this project; starting a separate session to avoid conflict", activeConflictRunID, kind.Name)
	case sessionMode == model.SessionSame:
		logf(log, "tickbox: session: same session (starting a new shared project session)")
	default:
		logf(log, "tickbox: session: %s", SessionDescription(sessionMode))
	}
	if cfg.Model != "" {
		logf(log, "tickbox: configured model: %s", cfg.Model)
	}
	if cfg.Effort != "" {
		logf(log, "tickbox: reasoning effort: %s", cfg.Effort)
	}
	if cfg.ExtraArgs != "" {
		logf(log, "tickbox: extra flags: %s", cfg.ExtraArgs)
	}
	if len(task.Skills) > 0 {
		logf(log, "tickbox: skills: %s", strings.Join(task.Skills, ", "))
	}
	if err := cmd.Start(); err != nil {
		if !resume && !sharedSession && run.SessionID != "" {
			_ = db.SetAgentRunSession(ctx, runID, "")
		}
		return fail("couldn't start "+kind.Name+": "+err.Error(), nil)
	}
	if err := db.MarkAgentRunRunning(ctx, runID, os.Getpid()); err != nil {
		// Stopped while starting: don't leave the agent running.
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil
	}

	// A stop request signals this process (and, on Unix, the agent too).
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

	// The output must be read to the end before Wait.
	result := claudeResult{}
	if stream != nil {
		result = renderClaudeStream(stream, log, session.set)
	}
	waitErr := cmd.Wait()

	var code *int
	if cmd.ProcessState != nil {
		c := cmd.ProcessState.ExitCode()
		code = &c
	}
	if cancelled.Load() {
		logf(log, "tickbox: stopped")
		_ = db.FinishAgentRun(ctx, runID, model.AgentCancelled, "", "Stopped by you.", code)
		return nil
	}
	summary := result.text
	if kind.ID == "codex" {
		if data, err := os.ReadFile(summaryPath); err == nil {
			summary = string(data)
		}
	}
	switch {
	case waitErr != nil:
		reason := fmt.Sprintf("%s exited with an error (%v). See the log for details.", kind.Name, waitErr)
		logf(log, "✗ %s", reason)
		_ = db.FinishAgentRun(ctx, runID, model.AgentFailed, summary, reason, code)
	case result.isError:
		reason := kind.Name + " reported an error. See the log for details."
		logf(log, "✗ %s", reason)
		_ = db.FinishAgentRun(ctx, runID, model.AgentFailed, summary, reason, code)
	default:
		logf(log, "tickbox: finished; the task is ready for review")
		_ = db.FinishAgentRun(ctx, runID, model.AgentNeedsReview, summary, "", code)
	}
	return nil
}

// sessionRecorder saves the agent's session ID whenever it changes.
type sessionRecorder struct {
	mu   sync.Mutex
	id   string
	save func(string)
}

func (r *sessionRecorder) set(id string) {
	id = strings.TrimSpace(id)
	r.mu.Lock()
	defer r.mu.Unlock()
	if id == "" || id == r.id {
		return
	}
	r.id = id
	r.save(id)
}

// codexSessionSniffer passes Codex's output through to w and reports the
// "session id: …" line from the header Codex prints when it starts.
type codexSessionSniffer struct {
	mu    sync.Mutex
	w     io.Writer
	found func(string)
	buf   []byte
	done  bool
}

func (s *codexSessionSniffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	if !s.done {
		s.buf = append(s.buf, p...)
		for {
			i := bytes.IndexByte(s.buf, '\n')
			if i < 0 {
				break
			}
			line := strings.TrimSpace(string(s.buf[:i]))
			s.buf = s.buf[i+1:]
			if id, ok := strings.CutPrefix(line, "session id:"); ok {
				s.found(strings.TrimSpace(id))
				s.done = true
				break
			}
		}
		// The header is short; stop looking once well past it.
		if len(s.buf) > 64*1024 {
			s.buf = nil
		}
		if s.done {
			s.buf = nil
		}
	}
	s.mu.Unlock()
	return s.w.Write(p)
}

// newSessionID returns a random UUID (version 4) for a new agent session.
func newSessionID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

func logf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format+"\n", args...)
}

type claudeResult struct {
	text    string
	isError bool
}

// renderClaudeStream turns Claude Code's stream-json output into readable
// log lines and returns the final result.
// onSession, if set, gets the session ID Claude reports.
func renderClaudeStream(r io.Reader, log io.Writer, onSession func(string)) claudeResult {
	var result claudeResult
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		var event struct {
			Type    string `json:"type"`
			Subtype string `json:"subtype"`
			Model   string `json:"model"`
			Session string `json:"session_id"`
			Message struct {
				Content []struct {
					Type    string          `json:"type"`
					Text    string          `json:"text"`
					Name    string          `json:"name"`
					Input   json.RawMessage `json:"input"`
					IsError bool            `json:"is_error"`
					Content json.RawMessage `json:"content"`
				} `json:"content"`
			} `json:"message"`
			Result     string  `json:"result"`
			IsError    bool    `json:"is_error"`
			NumTurns   int     `json:"num_turns"`
			CostUSD    float64 `json:"total_cost_usd"`
			DurationMS int64   `json:"duration_ms"`
		}
		if err := json.Unmarshal(line, &event); err != nil || event.Type == "" {
			logf(log, "%s", line)
			continue
		}
		if event.Session != "" && onSession != nil {
			onSession(event.Session)
		}
		switch event.Type {
		case "system":
			if event.Subtype == "init" && event.Model != "" {
				logf(log, "tickbox: model %s", event.Model)
			}
		case "assistant":
			for _, block := range event.Message.Content {
				switch block.Type {
				case "text":
					if text := strings.TrimSpace(block.Text); text != "" {
						logf(log, "\n%s\n", text)
					}
				case "tool_use":
					logf(log, "→ %s %s", block.Name, toolBrief(block.Input))
				}
			}
		case "user":
			for _, block := range event.Message.Content {
				if block.Type == "tool_result" && block.IsError {
					logf(log, "  ✗ %s", firstLine(toolResultText(block.Content), 160))
				}
			}
		case "result":
			result = claudeResult{text: event.Result, isError: event.IsError || (event.Subtype != "" && event.Subtype != "success")}
			duration := (time.Duration(event.DurationMS) * time.Millisecond).Round(time.Second)
			logf(log, "\ntickbox: Claude finished in %s, %d turns, $%.2f", duration, event.NumTurns, event.CostUSD)
		}
	}
	if err := scanner.Err(); err != nil {
		logf(log, "tickbox: reading agent output: %v", err)
	}
	return result
}

// toolBrief picks the most telling argument of a tool call for the log.
func toolBrief(input json.RawMessage) string {
	var args map[string]any
	if json.Unmarshal(input, &args) != nil {
		return ""
	}
	for _, key := range []string{"command", "file_path", "path", "pattern", "url", "query", "description", "title", "text"} {
		if value, ok := args[key].(string); ok && value != "" {
			return firstLine(value, 120)
		}
	}
	return ""
}

func toolResultText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var blocks []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) == nil && len(blocks) > 0 {
		return blocks[0].Text
	}
	return string(raw)
}

func firstLine(s string, limit int) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i] + " …"
	}
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit-1]) + "…"
	}
	return s
}
