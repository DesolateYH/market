package application

// AssistantServiceArgs wires the assistant. Every port is optional: a service
// missing one degrades that capability rather than refusing to start.
type AssistantServiceArgs struct {
	Portfolios AssistantPortfolios
	Watchlists AssistantWatchlists
	Alerts     AssistantAlerts
}

// AssistantService turns a message into proposals, and applies the ones the user
// confirms. It owns no write path of its own — see assistant_apply.go.
type AssistantService struct {
	portfolios AssistantPortfolios
	watchlists AssistantWatchlists
	alerts     AssistantAlerts
}

func NewAssistantService(args AssistantServiceArgs) *AssistantService {
	return &AssistantService{
		portfolios: args.Portfolios,
		watchlists: args.Watchlists,
		alerts:     args.Alerts,
	}
}
