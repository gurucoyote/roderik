package intent

// Intent represents a semantic intent for element discovery.
type Intent string

const (
	IntentSubmitForm     Intent = "submit_form"
	IntentAcceptCookies  Intent = "accept_cookies"
	IntentAuthAction     Intent = "auth_action"
	IntentNextStep       Intent = "next_step"
	IntentPaginationNext Intent = "pagination_next"
	IntentDismiss        Intent = "dismiss"
	IntentSearchField    Intent = "search_field"
	IntentGeneric        Intent = "generic"
)

// ValidIntents is the closed set of intents accepted by find-best and act.
var ValidIntents = []Intent{
	IntentSubmitForm,
	IntentAcceptCookies,
	IntentAuthAction,
	IntentNextStep,
	IntentPaginationNext,
	IntentDismiss,
	IntentSearchField,
	IntentGeneric,
}

// IsValidIntent reports whether s is a recognized intent name.
func IsValidIntent(s string) bool {
	for _, v := range ValidIntents {
		if string(v) == s {
			return true
		}
	}
	return false
}

// Candidate represents a scored element matching an intent.
type Candidate struct {
	Score    float64 `json:"score"`
	Selector string  `json:"selector"`
	Tag      string  `json:"tag,omitempty"`
	Type     string  `json:"type,omitempty"`
	Role     string  `json:"role,omitempty"`
	Name     string  `json:"name,omitempty"`
	Text     string  `json:"text,omitempty"`
	Reason   string  `json:"reason,omitempty"`
	Bounds   *Bounds `json:"bounds,omitempty"`
}

// Bounds describes the element rectangle.
type Bounds struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// FindBestResult is the structured response from a find-best evaluation.
type FindBestResult struct {
	Intent         string      `json:"intent"`
	CandidateCount int         `json:"candidateCount"`
	Candidates     []Candidate `json:"candidates"`
	Scope          string      `json:"scope"`
}

// ActResult is the structured response from an act evaluation.
type ActResult struct {
	Intent    string     `json:"intent"`
	Action    string     `json:"action"`
	Candidate *Candidate `json:"candidate"`
	Score     float64    `json:"score"`
}

// FindBestMiss is returned when no candidates match the intent.
type FindBestMiss struct {
	Intent         string `json:"intent"`
	CandidateCount int    `json:"candidateCount"`
	Scope          string `json:"scope"`
	Message        string `json:"message"`
}
