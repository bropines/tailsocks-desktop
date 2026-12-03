package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/bropines/tailsocks-desktop/go/internal/agents"
	"github.com/bropines/tailsocks-desktop/go/internal/protocol"
	"github.com/bropines/tailsocks-desktop/go/internal/supervisor"
)

// AI agents, see the package agents and docs/MCP.md. Neither the parameters
// nor the answers of these calls are ever logged.
func init() {
	handle(protocol.MethodAgentsPage, func(s *Server, _ context.Context, _ empty) (any, error) {
		return s.agents.Page(), nil
	})
	handle(protocol.MethodAgentsCreate, func(s *Server, _ context.Context, p protocol.AgentCreateParams) (any, error) {
		return s.agents.Create(p, s.hasAccount)
	})
	handle(protocol.MethodAgentsChange, func(s *Server, _ context.Context, p protocol.AgentChangeParams) (any, error) {
		return empty{}, s.agents.Change(p, s.hasAccount)
	})
	handle(protocol.MethodAgentsRevoke, func(s *Server, _ context.Context, p protocol.AgentRevokeParams) (any, error) {
		return empty{}, s.agents.Revoke(p.ID)
	})
	handle(protocol.MethodAgentsEnd, func(s *Server, _ context.Context, _ empty) (any, error) {
		return empty{}, s.agents.End()
	})
	handle(protocol.MethodAgentTools, func(s *Server, _ context.Context, p protocol.AgentParams) (any, error) {
		return s.agents.List(p.Token)
	})
	handle(protocol.MethodAgentCall, func(s *Server, ctx context.Context, p protocol.AgentCallParams) (any, error) {
		return s.agents.Call(ctx, goneOf(ctx), agentHost{s}, p), nil
	})
	handle(protocol.MethodAgentsAnswer, func(s *Server, _ context.Context, p protocol.AgentAnswerParams) (any, error) {
		return empty{}, s.agents.Answer(p)
	})
}

func (s *Server) hasAccount(id string) bool {
	_, err := s.instance(id)
	return err == nil
}

// agentHost is what the tools of the agents use. The package agents decides
// which methods a tool may call.
type agentHost struct{ s *Server }

func (h agentHost) Accounts() []protocol.Account { return h.s.snapshot().Accounts }
func (h agentHost) Tailcat() *protocol.Tailcat   { return h.s.snapshot().Tailcat }

func (h agentHost) Call(ctx context.Context, method string, params any) (any, error) {
	out, err := h.call(ctx, method, params)
	if errors.Is(err, supervisor.ErrNotEverywhere) {
		err = fmt.Errorf("%w: %w", agents.ErrNotEverywhere, err)
	}
	return out, err
}

func (h agentHost) call(ctx context.Context, method string, params any) (any, error) {
	// Turning on the kill switch needs no yes at the level "normal", so there
	// it must do nothing that does.
	if p, ok := params.(protocol.OptionsParams); ok && p.KillSwitch != nil && *p.KillSwitch {
		return empty{}, h.s.setOptions(p, (*supervisor.Instance).MoreThanOptions)
	}
	b, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	f := handlers[method]
	if f == nil {
		return nil, bad("unknown method %.40q", method)
	}
	return f(h.s, ctx, protocol.Request{Method: method, Params: b})
}
