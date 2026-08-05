package application

import (
	"context"

	"market-backend/internal/domain"
)

const (
	// Two sectors is the whole exploration budget: each one costs a theme search
	// plus a batch of quote fetches, and both shortlists have to fit next to the
	// full portfolio in a single prompt.
	sectorExploreMaxSectors = 2
	// Smaller than the 基金发现 page's 15/12 on purpose — this shortlist rides
	// along with a rebalance, it is not the main event.
	sectorExploreEnrichLimit = 8
	sectorExploreKeepLimit   = 5
)

type SectorPickAI interface {
	PickSectors(ctx context.Context, in domain.SectorPickInput, config domain.AIConfig) (domain.SectorPickDraft, error)
}

type SectorExplorerArgs struct {
	AI        SectorPickAI
	Shortlist IndustryShortlistBuilder
}

// SectorExplorer finds real, scored fund candidates in sectors a portfolio has
// no exposure to. Every step degrades to "no candidates plus a warning" rather
// than failing: a rebalance that could not explore is still a rebalance, and
// the alternative — letting the AI name codes from memory — is how you end up
// recommending a fund that was liquidated two years ago.
type SectorExplorer struct {
	ai        SectorPickAI
	shortlist IndustryShortlistBuilder
}

func NewSectorExplorer(args SectorExplorerArgs) *SectorExplorer {
	return &SectorExplorer{ai: args.AI, shortlist: args.Shortlist}
}

// Explore returns one candidate group per sector worth exploring, plus any
// warnings the run should carry. A nil receiver means exploration is not
// configured and is not an error.
func (e *SectorExplorer) Explore(ctx context.Context, positions []domain.CurrentPosition,
	marketContext *domain.MarketContext, config domain.AIConfig) ([]domain.SectorCandidateGroup, []string) {
	if e == nil || e.ai == nil {
		return nil, nil
	}
	uncovered := domain.UncoveredIndustries(positions)
	if len(uncovered) == 0 {
		return nil, nil
	}
	draft, err := e.ai.PickSectors(ctx, domain.SectorPickInput{
		CoveredLabels: coveredIndustryLabels(positions),
		Uncovered:     uncovered,
		MarketContext: marketContext,
	}, config)
	if err != nil {
		return nil, []string{"本次未做新领域探索：" + err.Error()}
	}
	warnings := append([]string{}, draft.Warnings...)
	allowed := make(map[string]domain.Industry, len(uncovered))
	for _, ind := range uncovered {
		allowed[ind.Key] = ind
	}
	groups := []domain.SectorCandidateGroup{}
	for _, pick := range draft.Picks {
		if len(groups) >= sectorExploreMaxSectors {
			break
		}
		industry, ok := allowed[pick.Key]
		if !ok {
			warnings = append(warnings, "AI 选择的行业 "+pick.Key+" 不在未覆盖列表中，已忽略")
			continue
		}
		// Same sector twice would double its shortlist in the prompt and spend the
		// budget on one direction.
		delete(allowed, pick.Key)
		cands := e.shortlist.Shortlist(ctx, industry, config.TushareToken, sectorExploreEnrichLimit, sectorExploreKeepLimit)
		if len(cands) == 0 {
			warnings = append(warnings, "未能为「"+industry.Label+"」找到可用候选基金，本次跳过该方向")
			continue
		}
		groups = append(groups, domain.SectorCandidateGroup{
			IndustryKey:   industry.Key,
			IndustryLabel: industry.Label,
			PickReason:    pick.Reason,
			Candidates:    cands,
		})
	}
	return groups, warnings
}

func coveredIndustryLabels(positions []domain.CurrentPosition) []string {
	covered := domain.CoveredIndustries(positions)
	labels := []string{}
	for _, ind := range domain.Industries() {
		if covered[ind.Key] {
			labels = append(labels, ind.Label)
		}
	}
	return labels
}
