package gui

import (
	"errors"

	"github.com/fadyelgendy/tickbox/internal/agent"
	"github.com/fadyelgendy/tickbox/internal/model"
	"github.com/fadyelgendy/tickbox/internal/store"
)

// Hooks into the agent package's conversation mode, replaced in tests.
var (
	sendChat = agent.SendChat
	stopChat = agent.StopChat
)

// ChatAgentOption is an agent the user can talk with.
type ChatAgentOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Conversation is a task's conversation with an AI agent.
type Conversation struct {
	TaskID   int64               `json:"task_id"`
	Messages []model.ChatMessage `json:"messages"`
	// Agent is who the conversation is with, or who it would be with.
	Agent     string `json:"agent"`
	AgentName string `json:"agent_name"`
	// Locked is set once the conversation started: its agent is fixed
	// until it is cleared.
	Locked bool `json:"locked"`
	// Pending is set while the agent writes a reply.
	Pending bool `json:"pending"`
	// Agents are the agents a new conversation can be with.
	Agents []ChatAgentOption `json:"agents"`
}

// Conversation returns a task's conversation with an AI agent; taskID 0 is
// the assistant's, about no task.
func (s *Service) Conversation(taskID int64) (Conversation, error) {
	c, cancel := ctx()
	defer cancel()
	var task model.Task
	if taskID != store.AssistantChat {
		var err error
		if task, err = s.db.Task(c, taskID); err != nil {
			return Conversation{}, err
		}
	}
	messages, err := s.db.ChatMessages(c, taskID)
	if err != nil {
		return Conversation{}, err
	}
	out := Conversation{TaskID: taskID, Messages: messages, Agents: []ChatAgentOption{}}
	if out.Messages == nil {
		out.Messages = []model.ChatMessage{}
	}
	for i := range out.Messages {
		m := &out.Messages[i]
		if m.Pending() {
			out.Pending = true
			m.Activity = agent.ChatActivity(m.LogPath)
		}
		m.LogPath, m.SessionID = "", ""
	}
	out.Agent = agent.ChatAgentFor(c, s.db, task)
	out.Locked = len(messages) > 0
	out.AgentName = agent.Name(out.Agent)
	for _, k := range agent.Kinds {
		cfg, err := s.db.AgentSettings(c, k.ID)
		if err != nil {
			cfg = model.DefaultAgentSettings(k.ID)
		}
		if cfg.Enabled && k.InstalledWith(cfg) {
			out.Agents = append(out.Agents, ChatAgentOption{ID: k.ID, Name: k.Name})
		}
	}
	return out, nil
}

// SendChat sends the user's message in a task's conversation; the agent
// replies in the background. kindID picks the agent of a new conversation.
func (s *Service) SendChat(taskID int64, kindID, body string) (model.ChatMessage, error) {
	c, cancel := ctx()
	defer cancel()
	return sendChat(c, s.db, s.dbPath, taskID, kindID, body)
}

// StopChat stops the agent replying in a task's conversation.
func (s *Service) StopChat(taskID int64) (string, error) {
	c, cancel := ctx()
	defer cancel()
	messages, err := s.db.ChatMessages(c, taskID)
	if err != nil {
		return "", err
	}
	for _, m := range messages {
		if m.Pending() {
			if err := stopChat(c, s.db, m); err != nil {
				return "", err
			}
			return "■ Stopped " + agent.Name(m.Agent), nil
		}
	}
	return "", errors.New("The agent isn't replying")
}

// ClearChat deletes a task's conversation so the next message starts over.
func (s *Service) ClearChat(taskID int64) (string, error) {
	c, cancel := ctx()
	defer cancel()
	if err := agent.ClearChat(c, s.db, taskID); err != nil {
		return "", err
	}
	return "✓ Cleared the conversation", nil
}
