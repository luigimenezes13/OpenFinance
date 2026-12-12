// Package worded lets a model write the text of what a rule decided. The rule
// still decides whether to suggest, which action and which points it checked;
// the wording only tells it again, and only for organization agents.
package worded

import (
	"context"
	"log/slog"

	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/agent"
	"github.com/luigimenezes13/OpenFinance/src/internal/agents/domain/suggestion"
)

// wordedNatures are the natures whose proposals are worded. Investment
// advice is not among them: it never reaches the model.
var wordedNatures = map[suggestion.Nature]bool{
	suggestion.Organization: true,
}

// Decorator words the proposals of the organization agents through wording
// and leaves every other reasoning as it is.
func Decorator(wording agent.Wording, log *slog.Logger) agent.Decorator {
	return func(key suggestion.AgentKey, nature suggestion.Nature, rule agent.Reasoning) agent.Reasoning {
		if !wordedNatures[nature] {
			return rule
		}
		return Reasoning{rule: rule, author: key, wording: wording, log: log}
	}
}

// Reasoning is a rule whose proposal is worded again.
type Reasoning struct {
	rule    agent.Reasoning
	author  suggestion.AgentKey
	wording agent.Wording
	log     *slog.Logger
}

// Consider returns what the rule proposes, with the text of the wording when
// it passes the guard. A wording that fails, runs out of time or budget, or
// is refused by the guard leaves the text of the rule and is no error: the
// suggestion is made all the same and the delivery is never tried again
// because of it.
func (r Reasoning) Consider(ctx context.Context, fact agent.Fact) (agent.Proposal, bool, error) {
	proposal, proposed, err := r.rule.Consider(ctx, fact)
	if err != nil || !proposed {
		return proposal, proposed, err
	}
	return r.reworded(ctx, proposal), true, nil
}

func (r Reasoning) reworded(ctx context.Context, proposal agent.Proposal) agent.Proposal {
	reworded, err := r.wordingOf(ctx, proposal)
	if err != nil {
		r.log.WarnContext(ctx, "agents: the suggestion keeps the text of the rule", "agent", r.author.String(), "reason", err.Error())
		return proposal
	}
	return reworded
}

func (r Reasoning) wordingOf(ctx context.Context, proposal agent.Proposal) (agent.Proposal, error) {
	text, err := r.wording.Word(ctx, r.author, proposal.Action(), proposal.CheckedPoints())
	if err != nil {
		return agent.Proposal{}, err
	}
	return proposal.Reworded(text)
}
