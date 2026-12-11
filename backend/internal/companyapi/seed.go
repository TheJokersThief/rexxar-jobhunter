package companyapi

import (
	"context"
	_ "embed" // Embeds the starting list.
	"fmt"
	"log/slog"
	"strings"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

//go:embed seed.txt
var seedList string

// Seed gives a server that has no Companies the starting list, so that it has
// Jobs to show. It reads no board and queues no Poll: the scheduler does that,
// and spreads the Polls over time.
func Seed(ctx context.Context, db *store.Store) error {
	companies, err := parseSeed(seedList)
	if err != nil {
		return err
	}
	added, err := db.SeedCompanies(ctx, companies)
	if err != nil || added == 0 {
		return err
	}
	slog.InfoContext(ctx, "added the starting list of Companies; "+
		"to turn this off, use -seed-companies=false or REXXAR_SEED_COMPANIES=false", "count", added)
	return nil
}

// parseSeed reads one Company from each line, with the checks that a board from
// a user gets.
func parseSeed(list string) ([]store.NewCompany, error) {
	var out []store.NewCompany
	for line := range strings.Lines(list) {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		if len(fields) < 3 {
			return nil, fmt.Errorf("starting list: incomplete line %q", line)
		}
		board, err := parseBoardSlug(store.ATSKind(fields[0]), fields[1])
		if err != nil {
			return nil, fmt.Errorf("starting list: line %q: %w", line, err)
		}
		out = append(out, store.NewCompany{Name: strings.Join(fields[2:], " "), ATSKind: board.kind, Slug: board.slug})
	}
	return out, nil
}
