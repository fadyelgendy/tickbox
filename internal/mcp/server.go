// Package mcp serves tickbox's tasks to AI agents over the Model Context
// Protocol: newline-delimited JSON-RPC 2.0 on stdin and stdout.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"

	"github.com/fadyelgendy/tickbox/internal/store"
)

// supportedVersions lists the MCP protocol versions this server speaks,
// newest first.
var supportedVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

const instructions = `tickbox is the user's task manager. Use it to find work and report progress.

When working on a task:
1. Call get_task. It returns the task with its project's source_path and agent_rules.
2. Work inside source_path. Follow every rule in agent_rules; they override your defaults.
3. Call set_task_status with "in_progress" when you start.
4. Tick subtasks with set_subtask_done as you finish them.
5. When finished, call append_task_note with a short summary of what you changed and anything the user must check.
Only set a task to "done" if agent_rules or the user allow it.`

// JSON-RPC error codes.
const (
	codeParseError     = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternalError  = -32603
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return e.Message }

// Server answers MCP requests using a tickbox store.
type Server struct {
	store   *store.Store
	version string
	tools   map[string]tool

	// taskID and runID are the task and agent run this server was started
	// for, when tickbox started it for an agent run; 0 otherwise.
	taskID, runID int64

	mu       sync.Mutex
	out      io.Writer
	inflight sync.WaitGroup
}

// ForRun ties the server to the agent run working on a task, so questions
// the agent asks go to that task by default.
func (s *Server) ForRun(taskID, runID int64) *Server {
	s.taskID, s.runID = taskID, runID
	return s
}

// NewServer returns a server for db. version is reported to clients.
func NewServer(db *store.Store, version string) *Server {
	s := &Server{store: db, version: version, tools: map[string]tool{}}
	for _, t := range s.toolList() {
		s.tools[t.Name] = t
	}
	return s
}

// Serve reads requests from in and writes responses to out until in ends
// or ctx is cancelled. Requests are handled one at a time, in order,
// except tools that wait for the user, which run alongside.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	s.out = out
	ctx, cancel := context.WithCancel(ctx)
	defer s.inflight.Wait()
	defer cancel()
	reader := bufio.NewReaderSize(in, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			s.handleLine(ctx, line)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (s *Server) handleLine(ctx context.Context, line []byte) {
	if len(bytes.TrimSpace(line)) == 0 {
		return
	}
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		s.write(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{codeParseError, "parse error: " + err.Error()}})
		return
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		if len(req.ID) > 0 {
			s.write(response{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{codeInvalidRequest, "invalid request"}})
		}
		return
	}
	if req.Method == "tools/call" && len(req.ID) > 0 {
		var params struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(req.Params, &params) == nil && blockingTools[params.Name] {
			s.inflight.Add(1)
			go func() {
				defer s.inflight.Done()
				s.respond(ctx, req)
			}()
			return
		}
	}
	s.respond(ctx, req)
}

func (s *Server) respond(ctx context.Context, req request) {
	result, err := s.dispatch(ctx, req)
	if len(req.ID) == 0 {
		return // a notification: never answered
	}
	resp := response{JSONRPC: "2.0", ID: req.ID, Result: result}
	if err != nil {
		var rerr *rpcError
		if !errors.As(err, &rerr) {
			rerr = &rpcError{codeInternalError, err.Error()}
		}
		resp.Result, resp.Error = nil, rerr
	}
	s.write(resp)
}

func (s *Server) dispatch(ctx context.Context, req request) (any, error) {
	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &params)
		version := supportedVersions[0]
		if slices.Contains(supportedVersions, params.ProtocolVersion) {
			version = params.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "tickbox", "version": s.version},
			"instructions":    instructions,
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		list := s.toolList()
		descriptors := make([]map[string]any, 0, len(list))
		for _, t := range list {
			descriptors = append(descriptors, map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"inputSchema": t.Schema,
			})
		}
		return map[string]any{"tools": descriptors}, nil
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return nil, &rpcError{codeInvalidParams, "invalid params: " + err.Error()}
		}
		t, ok := s.tools[params.Name]
		if !ok {
			return nil, &rpcError{codeInvalidParams, fmt.Sprintf("unknown tool %q", params.Name)}
		}
		args := params.Arguments
		if len(args) == 0 || string(args) == "null" {
			args = json.RawMessage("{}")
		}
		value, err := t.Run(ctx, args)
		if err != nil {
			// Tool failures are results the agent can read and act on, not
			// protocol errors.
			return toolResult(map[string]string{"error": err.Error()}, true), nil
		}
		return toolResult(value, false), nil
	}
	if strings.HasPrefix(req.Method, "notifications/") {
		return nil, nil
	}
	return nil, &rpcError{codeMethodNotFound, "method not found: " + req.Method}
}

// rawContent is a tool result given as MCP content blocks (text, image)
// rather than a value to encode as JSON.
type rawContent []map[string]any

func toolResult(value any, isError bool) map[string]any {
	if blocks, ok := value.(rawContent); ok {
		return map[string]any{"content": []map[string]any(blocks), "isError": isError}
	}
	text, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		text, isError = []byte(err.Error()), true
	}
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": string(text)}},
		"isError": isError,
	}
}

func (s *Server) write(resp response) {
	data, err := json.Marshal(resp)
	if err != nil {
		data, _ = json.Marshal(response{JSONRPC: "2.0", ID: resp.ID, Error: &rpcError{codeInternalError, err.Error()}})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, _ = s.out.Write(append(data, '\n'))
}
