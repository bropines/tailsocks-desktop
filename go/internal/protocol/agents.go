package protocol

import "encoding/json"

// AI agents, see docs/MCP.md. An agent only has AgentTools and AgentCall, and
// both need a token. The layer checks the token, its level and its accounts
// for each call. This is no sandbox against other programs of the user: they
// can use the rest of this protocol.

// CapabilityAgents is in HelloResult if the layer knows tokens. "tailsocks
// mcp" does nothing with a layer that does not.
const CapabilityAgents = "agents"

// HelloParams.Client of "tailsocks mcp". The old one knew no tokens and read
// without one. It can still run after an update, so the layer refuses its
// name. This keeps out that program, and nobody who wants to get in.
const (
	ClientMCP    = "mcp-token"
	ClientOldMCP = "mcp"
)

const (
	// {} -> AgentsPage.
	MethodAgentsPage = "agents.page"
	// AgentCreateParams -> AgentCreated. Only this answer has the token.
	MethodAgentsCreate = "agents.create"
	// AgentChangeParams -> {}.
	MethodAgentsChange = "agents.change"
	// AgentRevokeParams -> {}. The token ends at once, also with an error,
	// which says what may come back after a restart.
	MethodAgentsRevoke = "agents.revoke"
	// {} -> {}. The same for all tokens. It also works, and is the only way
	// on, if the file with the tokens cannot be read.
	MethodAgentsEnd = "agents.end"
	// AgentAnswerParams -> {}. Only after the user has seen the question. If
	// it has ended, that is CodeNotFound, and nothing is done because of it.
	MethodAgentsAnswer = "agents.answer"

	// AgentParams -> AgentTools.
	MethodAgentTools = "agent.tools"
	// AgentCallParams -> AgentResult.
	MethodAgentCall = "agent.call"
)

// Error codes of agent.tools. In an AgentResult they are in its text.
const (
	CodeAgentToken   = "token_refused"     // wrong, revoked or expired
	CodeAgentStorage = "tokens_unreadable" // so every agent is refused
)

// AgentTokenPrefix begins every token. Package redact hides what follows it.
const AgentTokenPrefix = "tsmcp-"

// Levels of a token. A client shows another one as unknown, and the layer
// refuses a token that has one.
const (
	AgentRead   = "read"   // the tools that only read
	AgentAsk    = "ask"    // all tools, and each change needs a yes
	AgentNormal = "normal" // only risky ones need a yes
	AgentFull   = "full"   // nothing needs a yes
)

// AgentQuestion.Class. The package agents says what each one means.
const (
	AgentClassRead   = "read"
	AgentClassNormal = "normal"
	AgentClassRisky  = "risky"
)

type AgentCreateParams struct {
	Name  string `json:"name"`
	Level string `json:"level"`
	// Accounts are IDs. Without any, it is for all accounts, also new ones.
	Accounts []string `json:"accounts,omitempty"`
	// Lifetime is in seconds from now, or 0 for no end.
	Lifetime int64 `json:"lifetime,omitempty"`
	// Allow must be true for a level above AgentRead. The user has then agreed
	// to exactly that level.
	Allow bool `json:"allow,omitempty"`
}

type AgentCreated struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

// AgentChangeParams changes only the fields that are present.
type AgentChangeParams struct {
	ID string `json:"id"`
	// Rev is AgentToken.Rev as the user has seen it. If it is another one now,
	// nothing changes.
	Rev   int64   `json:"rev"`
	Name  *string `json:"name,omitempty"`
	Level *string `json:"level,omitempty"`
	// An empty list is for all accounts.
	Accounts *[]string `json:"accounts,omitempty"`
	Lifetime *int64    `json:"lifetime,omitempty"` // from now
	// Allow must be true if the token can do more afterwards, or for longer.
	// The user has then agreed to exactly that.
	Allow bool `json:"allow,omitempty"`
}

type AgentRevokeParams struct {
	ID string `json:"id"`
}

// Agents is in the snapshot of a layer with CapabilityAgents. It has no part
// of a token.
type Agents struct {
	Tokens int `json:"tokens"` // also those that have expired
	// Problem says why every agent is refused. Then Tokens is not known.
	Problem string `json:"problem,omitempty"`
	// Unsaved says what may come back after a restart.
	Unsaved string `json:"unsaved,omitempty"`
	// Questions wait for the user. There are never more than a few.
	Questions []AgentQuestion `json:"questions,omitempty"`
}

// AgentQuestion is about one call with exactly these parameters. Nothing in it
// changes, and a yes counts once. What it says comes from the checked
// parameters and the layer's data, and never from the agent's words. Names of
// devices come from the tailnet and the agent's name from the user.
type AgentQuestion struct {
	ID    string `json:"id"`
	Agent string `json:"agent"` // the name of the token
	Tool  string `json:"tool"`  // a client that does not know it must not say yes
	Class string `json:"class"`
	// Account is an ID, and AccountName its name when the question began.
	Account     string        `json:"account,omitempty"`
	AccountName string        `json:"account_name,omitempty"`
	Details     []AgentDetail `json:"details,omitempty"`
	Until       int64         `json:"until"` // Unix time; then it is a no
}

// AgentDetail is one thing that the call would do. A client must show the key
// and the value of one that it does not know, and must not say yes then.
type AgentDetail struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type AgentAnswerParams struct {
	ID  string `json:"id"`
	Yes bool   `json:"yes"`
}

type AgentsPage struct {
	Agents Agents       `json:"agents"`
	Tokens []AgentToken `json:"tokens"`
	// Events are the last calls, the newest first. They only have what is
	// here, and none of the arguments or answers.
	Events []AgentEvent `json:"events"`
	// EventsProblem says why older ones cannot be read, or why they will be
	// missing after a restart.
	EventsProblem string `json:"events_problem,omitempty"`
}

type AgentToken struct {
	ID       string   `json:"id"`
	Rev      int64    `json:"rev"`
	Name     string   `json:"name"`
	Level    string   `json:"level"`
	Accounts []string `json:"accounts,omitempty"` // empty is all
	Created  int64    `json:"created"`            // Unix time
	Expires  int64    `json:"expires,omitempty"`  // the same, or 0 for never
	Expired  bool     `json:"expired,omitempty"`
	// LastCall is missing if none is known.
	LastCall *AgentEvent `json:"last_call,omitempty"`
}

// AgentEvent.Result. Others may come.
const (
	AgentDone    = "done"
	AgentFailed  = "failed"  // nothing was changed
	AgentRefused = "refused" // the token may not do this, nothing was done
	AgentNo      = "no"      // the user said no
	AgentExpired = "expired" // the question has ended without an answer
	AgentUnknown = "unknown" // a change has begun, but not how it ended
)

type AgentEvent struct {
	At    int64  `json:"at"`    // Unix time, of the last one
	Token string `json:"token"` // its ID, "" if it is not known
	Name  string `json:"name,omitempty"`
	Tool  string `json:"tool"`
	// Account is an ID, or "" if the call was about none or several.
	Account string `json:"account,omitempty"`
	Result  string `json:"result"`
	// Count says how many calls in a row this is.
	Count int `json:"count"`
}

type AgentParams struct {
	Token string `json:"token"`
}

type AgentTools struct {
	Name     string   `json:"name"` // of the token
	Level    string   `json:"level"`
	Accounts []string `json:"accounts,omitempty"`
	Expires  int64    `json:"expires,omitempty"`
	// Tools are those that the token may use now, as MCP lists them.
	Tools json.RawMessage `json:"tools"`
}

type AgentCallParams struct {
	Token     string          `json:"token"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	Version   string          `json:"version,omitempty"` // of the client
}

type AgentResult struct {
	Text  string `json:"text"` // JSON, for the agent
	Error bool   `json:"error,omitempty"`
	// Level is what the token's level is now. If it is another one than that
	// of the last AgentTools, the tools have changed.
	Level string `json:"level,omitempty"`
}
