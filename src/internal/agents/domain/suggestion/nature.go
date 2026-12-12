package suggestion

import "fmt"

// Nature is which side of the regulatory line a suggestion is on. Telling
// what happened and inviting to look is organization. Suggesting what to
// buy, sell or how to allocate is investment advice, which is consulting
// under Res. CVM 19.
type Nature struct {
	code   string
	advice bool
}

var (
	Organization     = Nature{code: "organization"}
	InvestmentAdvice = Nature{code: "investment_advice", advice: true}
)

var natures = map[string]Nature{
	Organization.code:     Organization,
	InvestmentAdvice.code: InvestmentAdvice,
}

func NatureOf(code string) (Nature, error) {
	nature, known := natures[code]
	if !known {
		return Nature{}, fmt.Errorf("%w: %q", ErrNature, code)
	}
	return nature, nil
}

func (n Nature) Code() string { return n.code }

func (n Nature) IsAdvice() bool { return n.advice }

func (n Nature) String() string { return n.code }

// PermittedBy tells whether a suggestion of this nature may be created:
// organization always, investment advice only when the policy allows it.
func (n Nature) PermittedBy(policy AdvicePolicy) bool {
	return !n.advice || policy.AllowsAdvice()
}

func (n Nature) isKnown() bool { return n.code != "" }

// AdvicePolicy decides whether a suggestion of investment advice may exist.
type AdvicePolicy interface {
	AllowsAdvice() bool
}

// AdviceDisabled refuses every suggestion of investment advice. It is the
// default: suggesting what to buy, sell or how to allocate to a retail
// investor is consulting, which depends on a legal opinion and a product
// decision.
type AdviceDisabled struct{}

func (AdviceDisabled) AllowsAdvice() bool { return false }

// AdviceToOperator allows suggestions of investment advice. It exists for the
// operator's own use, who reads the suggestions about their own portfolio.
// Opening it to anyone else is investment consulting (Res. CVM 19) and depends
// on a legal opinion.
type AdviceToOperator struct{}

func (AdviceToOperator) AllowsAdvice() bool { return true }
