// Package assess asks an LLM what a Job offers: its work mode, its Red Flags and
// how it fits the Goals of the user. The Job text and the Goals are untrusted
// data, and so is the answer.
package assess

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TheJokersThief/rexxar-jobhunter/backend/internal/store"
)

const (
	// A longer posting is cut. Real ones are far shorter.
	maxJobBytes = 60 << 10
	maxFlags    = 10
	maxRunes    = 500
	// The call must end before the lease of its Work Item does.
	callTimeout = 4 * time.Minute
)

// Input is what a Provider reads. Nothing else is sent.
type Input struct {
	JobText string
	Goals   string
}

// Flag is a Red Flag as the model gave it.
type Flag struct {
	Reason   string `json:"reason"`
	Evidence string `json:"quoted_evidence"`
	Severity string `json:"severity"`
}

// Output is the answer of a Provider. The model, and the tokens that the call
// cost, are also set with an error, as far as they are known.
type Output struct {
	WorkMode   string  `json:"work_mode"`
	Confidence float64 `json:"work_mode_confidence"`
	RedFlags   []Flag  `json:"red_flags"`
	Fit        string  `json:"fit"`
	Rationale  string  `json:"fit_rationale"`

	Model        string `json:"-"`
	InputTokens  int64  `json:"-"`
	OutputTokens int64  `json:"-"`
}

// Provider is one LLM. An error must not hold the Job text, the Goals or a key,
// because the user and the database see it.
type Provider interface {
	Assess(ctx context.Context, in Input) (Output, error)
}

// Service queues, runs and reads Assessments.
type Service struct {
	Store    *store.Store
	Provider Provider
	// ModelKey names the configured provider and model.
	ModelKey string
	// RunCap is the largest number of Assessments that one run can have waiting.
	RunCap int
	Now    func() time.Time
}

// Result is the Assessment of a Job as it is now.
type Result struct {
	// Assessment is nil when no run ended.
	Assessment *store.Assessment
	// Stale says that the model, the prompt, the Goals or the Job changed.
	Stale  bool
	Queued bool
}

// Queue queues the Assessment of one Job. A second call while it waits does
// nothing.
func (s *Service) Queue(ctx context.Context, jobID int64) error {
	// One Job that the user asked for is not a run, so no cap applies.
	const noLimit = 1 << 30
	_, err := s.Store.EnqueueAssess(ctx, jobID, noLimit, s.Now())
	return err
}

// QueueMany queues the Jobs that have no current Assessment, in the order of
// ids, until RunCap of them wait. It returns the number that it queued.
func (s *Service) QueueMany(ctx context.Context, ids []int64) (int, error) {
	goals, err := s.Store.Goals(ctx)
	if err != nil {
		return 0, err
	}
	queued := 0
	for _, id := range ids {
		waiting, err := s.Store.AssessWaiting(ctx)
		if err != nil {
			return queued, err
		}
		if waiting >= s.RunCap {
			break
		}
		current, err := s.current(ctx, id, goals)
		if err != nil {
			return queued, err
		}
		if current {
			continue
		}
		added, err := s.Store.EnqueueAssess(ctx, id, s.RunCap, s.Now())
		if err != nil {
			return queued, err
		}
		if added {
			queued++
		}
	}
	return queued, nil
}

// current reports whether the Job has an Assessment that succeeded and is not
// stale.
func (s *Service) current(ctx context.Context, jobID int64, goals string) (bool, error) {
	a, err := s.Store.GetAssessment(ctx, jobID)
	if errors.Is(err, store.ErrNotFound) {
		return false, nil
	}
	if err != nil || a.Failed {
		return false, err
	}
	_, fingerprint, err := s.job(ctx, jobID, goals)
	return a.Fingerprint == fingerprint, err
}

// Get returns the Assessment of a Job.
func (s *Service) Get(ctx context.Context, jobID int64) (Result, error) {
	var out Result
	var err error
	if out.Queued, err = s.Store.AssessQueued(ctx, jobID); err != nil {
		return Result{}, err
	}
	a, err := s.Store.GetAssessment(ctx, jobID)
	if errors.Is(err, store.ErrNotFound) {
		return out, nil
	}
	if err != nil {
		return Result{}, err
	}
	out.Assessment = &a
	// A run that never succeeded has nothing that can be stale.
	if a.Fingerprint == "" {
		return out, nil
	}
	goals, err := s.Store.Goals(ctx)
	if err != nil {
		return Result{}, err
	}
	_, fingerprint, err := s.job(ctx, jobID, goals)
	out.Stale = a.Fingerprint != fingerprint
	return out, err
}

// job returns the text of a Job and the fingerprint of an Assessment of it.
func (s *Service) job(ctx context.Context, jobID int64, goals string) (string, string, error) {
	n, err := s.Store.GetNormalized(ctx, jobID)
	if err != nil {
		return "", "", err
	}
	snapshot, err := s.Store.LatestSnapshot(ctx, jobID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return "", "", err
	}
	locations := make([]string, len(n.Locations))
	for i, l := range n.Locations {
		locations[i] = l.Raw
	}
	text := cut(fmt.Sprintf("Title: %s\nLocations: %s\n\n%s", n.Title, strings.Join(locations, "; "), n.Description))
	// The text is part of it, because it can follow its Snapshot some time later.
	parts, err := json.Marshal([]any{s.ModelKey, promptVersion, goals, snapshot.ID, text})
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256(parts)
	return text, hex.EncodeToString(sum[:]), nil
}

// cut shortens a text to maxJobBytes, at the end of a character.
func cut(text string) string {
	if len(text) <= maxJobBytes {
		return text
	}
	end := maxJobBytes
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end]
}

// Handle runs one assess Work Item. An error makes the queue try again, and the
// last attempt records a failed Assessment.
func (s *Service) Handle(ctx context.Context, item store.WorkItem) error {
	var payload struct {
		JobID int64 `json:"job_id"`
	}
	if err := json.Unmarshal([]byte(item.Payload), &payload); err != nil {
		return fmt.Errorf("assess payload: %w", err)
	}
	err := s.assess(ctx, payload.JobID)
	// A Job that is gone leaves nothing to retry.
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	// A shutdown is not the failure of the Assessment.
	if err == nil || ctx.Err() != nil || item.Attempts < item.MaxAttempts {
		return err
	}
	return errors.Join(err, s.Store.SaveFailedAssessment(ctx, payload.JobID, err.Error(), s.Now()))
}

func (s *Service) assess(ctx context.Context, jobID int64) error {
	goals, err := s.Store.Goals(ctx)
	if err != nil {
		return err
	}
	text, fingerprint, err := s.job(ctx, jobID, goals)
	if err != nil {
		return err
	}
	if strings.TrimSpace(goals) == "" {
		return errors.New("there are no Goals to compare the Job with")
	}

	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	out, err := s.Provider.Assess(callCtx, Input{JobText: text, Goals: goals})
	// The tokens are spent, whatever became of the answer.
	usage := store.Usage{InputTokens: out.InputTokens, OutputTokens: out.OutputTokens}
	if uerr := s.Store.AddAssessmentUsage(context.WithoutCancel(ctx), usage); uerr != nil {
		return errors.Join(err, uerr)
	}
	if err != nil {
		return err
	}
	flags, err := check(out, text)
	if err != nil {
		return err
	}
	// The answer is paid for, so a shutdown must not lose it.
	return s.Store.SaveAssessment(context.WithoutCancel(ctx), store.Assessment{
		JobID: jobID, Fit: out.Fit, Rationale: shorten(out.Rationale),
		WorkMode: out.WorkMode, Confidence: out.Confidence, Model: out.Model,
		Fingerprint: fingerprint, InputTokens: out.InputTokens, OutputTokens: out.OutputTokens,
		AssessedAt: s.Now(),
	}, flags)
}

// check rejects an answer with a value outside its set, and drops each Red Flag
// whose evidence is not in the Job text. A hostile posting can still mislead the
// model, but it cannot make it quote what the posting does not say.
func check(out Output, jobText string) ([]store.RedFlag, error) {
	invalid := func(what string) error { return fmt.Errorf("the answer is not valid: %s", what) }
	if !slices.Contains(workModes, out.WorkMode) {
		return nil, invalid("work_mode")
	}
	if !(out.Confidence >= 0 && out.Confidence <= 1) {
		return nil, invalid("work_mode_confidence")
	}
	if !slices.Contains(fits, out.Fit) {
		return nil, invalid("fit")
	}
	var flags []store.RedFlag
	for _, f := range out.RedFlags {
		if !slices.Contains(severities, f.Severity) {
			return nil, invalid("severity")
		}
		reason := shorten(f.Reason)
		if reason == "" || strings.TrimSpace(f.Evidence) == "" ||
			utf8.RuneCountInString(f.Evidence) > maxRunes || !quoted(jobText, f.Evidence) {
			continue
		}
		// The same quote keeps its id in a later run, so a dismissal holds.
		sum := sha256.Sum256([]byte(f.Evidence))
		flags = append(flags, store.RedFlag{
			ID: "llm-" + hex.EncodeToString(sum[:8]), Severity: f.Severity, Reason: reason, Evidence: f.Evidence,
		})
		if len(flags) == maxFlags {
			break
		}
	}
	return flags, nil
}

// quoted reports whether the posting says the evidence. The labels that job puts
// before the title and the locations are not part of the posting.
func quoted(jobText, evidence string) bool {
	labels := []string{"Title: ", "Locations: ", ""}
	for i, part := range strings.SplitN(jobText, "\n", len(labels)) {
		if strings.Contains(strings.TrimPrefix(part, labels[i]), evidence) {
			return true
		}
	}
	return false
}

func shorten(text string) string {
	runes := []rune(strings.TrimSpace(text))
	return string(runes[:min(len(runes), maxRunes)])
}
