package suggestion

import (
	"regexp"

	"github.com/google/uuid"
)

type ID struct {
	value uuid.UUID
}

func NewID(value uuid.UUID) (ID, error) {
	if value == uuid.Nil {
		return ID{}, ErrIdentity
	}
	return ID{value: value}, nil
}

func (id ID) UUID() uuid.UUID { return id.value }

func (id ID) String() string { return id.value.String() }

var agentKeyText = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// AgentKey names the agent that suggested, as its registration names it.
type AgentKey struct {
	value string
}

func NewAgentKey(value string) (AgentKey, error) {
	if !agentKeyText.MatchString(value) {
		return AgentKey{}, ErrAgentKey
	}
	return AgentKey{value: value}, nil
}

func (k AgentKey) String() string { return k.value }
