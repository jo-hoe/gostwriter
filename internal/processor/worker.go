// Package processor implements the transcription worker.
package processor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jo-hoe/gostwriter/internal/common"
	"github.com/jo-hoe/gostwriter/internal/config"
	"github.com/jo-hoe/gostwriter/internal/jobs"
	"github.com/jo-hoe/gostwriter/internal/llm"
	"github.com/jo-hoe/gostwriter/internal/naming"
	"github.com/jo-hoe/gostwriter/internal/targets"
)

// Worker implements jobs.Processor to handle transcription and posting.
type Worker struct {
	Log     *slog.Logger
	Cfg     *config.Config
	Store   jobs.Store
	LLM     llm.Client
	Targets *targets.Registry
}

// Ensure Worker implements jobs.Processor
var _ jobs.Processor = (*Worker)(nil)

// New creates a Worker with the given dependencies.
func New(log *slog.Logger, cfg *config.Config, store jobs.Store, c llm.Client, regs *targets.Registry) *Worker {
	return &Worker{
		Log:     log,
		Cfg:     cfg,
		Store:   store,
		LLM:     c,
		Targets: regs,
	}
}

// Process handles a single transcription job: open the image, transcribe it,
// post to the configured target, and fire the callback when done.
func (w *Worker) Process(ctx context.Context, item jobs.WorkItem) error {
	job := item.Job
	now := time.Now().UTC()
	if err := w.Store.UpdateStage(ctx, job.ID, jobs.StageTranscribing, &now); err != nil {
		return fmt.Errorf("update stage to transcribing: %w", err)
	}
	if w.Log != nil {
		w.Log.Info("job transcribing", "job_id", job.ID)
	}

	f, err := os.Open(job.ImagePath)
	if err != nil {
		openErr := fmt.Errorf("open image: %w", err)
		w.finishWithError(job.ID, openErr)
		return openErr
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(f)
	if err != nil {
		readErr := fmt.Errorf("read image: %w", err)
		w.finishWithError(job.ID, readErr)
		return readErr
	}

	md, conv, err := w.LLM.TranscribeImage(ctx, bytes.NewReader(data), job.MimeType)
	if err != nil {
		transcribeErr := fmt.Errorf("llm transcribe: %w", err)
		w.finishWithError(job.ID, transcribeErr)
		return transcribeErr
	}
	if w.Log != nil {
		w.Log.Info("transcription completed", "job_id", job.ID)
	}

	// Optionally prepend YAML frontmatter with provenance fields.
	if w.Cfg.Target.GitHub.Frontmatter.Enabled {
		md = prependFrontmatter(md, job, data)
	}

	// When any enabled target uses the AI naming strategy, ask the LLM for a
	// filename slug by continuing the transcription conversation (reusing cached
	// context). The same slug is shared across targets.
	var suggestedSlug *string
	if w.anyTargetUsesAINaming() {
		if slug := w.suggestFilenameSlug(ctx, job.ID, conv); slug != "" {
			suggestedSlug = &slug
		}
	}

	// Posting stage
	startPost := time.Now().UTC()
	if err := w.Store.UpdateStage(ctx, job.ID, jobs.StagePosting, &startPost); err != nil {
		stageErr := fmt.Errorf("update stage to posting: %w", err)
		w.finishWithError(job.ID, stageErr)
		return stageErr
	}

	// Build a request shared across all targets. Original is always supplied;
	// each target decides whether to archive based on its own configuration.
	req := targets.TargetRequest{
		JobID:         job.ID,
		Markdown:      md,
		SuggestedSlug: suggestedSlug,
		Metadata:      job.Metadata,
		Timestamp:     time.Now().UTC(),
		Original: &targets.OriginalDocument{
			Content:   data,
			Extension: filepath.Ext(job.ImagePath),
			MimeType:  job.MimeType,
		},
	}

	// Post to every target named on the job (the set of enabled targets).
	results, err := w.postToTargets(ctx, job, req)
	if err != nil {
		w.finishWithError(job.ID, err)
		return err
	}

	// Persist the combined result across all targets.
	location, commit := combineResults(results)
	done := time.Now().UTC()
	if err := w.Store.SaveResult(ctx, job.ID, location, commit, done); err != nil {
		return fmt.Errorf("save result: %w", err)
	}
	if w.Log != nil {
		w.Log.Info("job completed", "job_id", job.ID)
	}

	// Callback if provided. Report the first target's result for backward
	// compatibility; location/commit carry all targets' values.
	if job.CallbackURL != nil && *job.CallbackURL != "" {
		primary := results[0]
		cbErr := w.sendCallbackWithRetry(ctx, *job.CallbackURL, callbackPayload{
			JobID:  job.ID,
			Status: common.StatusCompleted,
			Stage:  string(jobs.StageCompleted),
			Error:  nil,
			Result: &callbackResult{
				Target:   primary.TargetName,
				Location: location,
				Commit:   commit,
			},
		})
		if cbErr != nil {
			w.Log.Warn("callback failed after retries", "job_id", job.ID, "err", cbErr)
		}
	}

	return nil
}

// targetNames returns the names of targets a job should be posted to, in a
// deterministic order. A job's TargetName is a comma-separated list built by
// the server from the set of enabled targets.
func targetNames(job jobs.Job) []string {
	var out []string
	for n := range strings.SplitSeq(job.TargetName, ",") {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// anyTargetUsesAINaming reports whether any enabled target uses the AI naming
// strategy, in which case a filename slug is worth requesting from the LLM.
func (w *Worker) anyTargetUsesAINaming() bool {
	if w.Cfg.Target.GitHub.Enabled && w.Cfg.Target.GitHub.NamingStrategy == "ai" {
		return true
	}
	if w.Cfg.Target.B2.Enabled && w.Cfg.Target.B2.NamingStrategy == "ai" {
		return true
	}
	return false
}

// postToTargets posts req to every target named on the job, in order. It fails
// on the first target error so a partial failure is surfaced rather than
// silently dropped.
func (w *Worker) postToTargets(ctx context.Context, job jobs.Job, req targets.TargetRequest) ([]targets.TargetResult, error) {
	names := targetNames(job)
	if len(names) == 0 {
		return nil, fmt.Errorf("job %q has no target", job.ID)
	}
	results := make([]targets.TargetResult, 0, len(names))
	for _, name := range names {
		t, ok := w.Targets.Get(name)
		if !ok {
			return nil, fmt.Errorf("target %q not registered", name)
		}
		if w.Log != nil {
			w.Log.Info("job posting", "job_id", job.ID, "target", name)
		}
		res, err := t.Post(ctx, req)
		if err != nil {
			return nil, fmt.Errorf("target %q post: %w", name, err)
		}
		if w.Log != nil {
			w.Log.Info("post completed", "job_id", job.ID, "target", res.TargetName, "location", res.Location, "commit", res.Commit)
		}
		results = append(results, res)
	}
	return results, nil
}

// combineResults joins locations and commits across targets into single
// strings for storage. A single target yields its bare values; multiple targets
// yield "name=value" pairs joined by "; " so each target's outcome is visible.
func combineResults(results []targets.TargetResult) (location, commit string) {
	if len(results) == 1 {
		return results[0].Location, results[0].Commit
	}
	locs := make([]string, 0, len(results))
	commits := make([]string, 0, len(results))
	for _, r := range results {
		locs = append(locs, fmt.Sprintf("%s=%s", r.TargetName, r.Location))
		commits = append(commits, fmt.Sprintf("%s=%s", r.TargetName, r.Commit))
	}
	return strings.Join(locs, "; "), strings.Join(commits, "; ")
}

func (w *Worker) finishWithError(jobID string, err error) {
	done := time.Now().UTC()
	_ = w.Store.SaveError(context.Background(), jobID, err.Error(), done)
	if w.Log != nil {
		w.Log.Error("job failed", "job_id", jobID, "error", err)
	}
}

// slugMaxLen caps the length of an AI-suggested filename slug.
const slugMaxLen = 60

// suggestFilenameSlug asks the LLM for a filename slug by continuing the
// transcription conversation, then sanitises it. It returns an empty string on
// any failure (unsupported client, LLM error, or empty slug) so the caller can
// fall back to the JobID-based name.
func (w *Worker) suggestFilenameSlug(ctx context.Context, jobID string, conv llm.Conversation) string {
	advisor, ok := w.LLM.(llm.FilenameAdvisor)
	if !ok || conv == nil {
		return ""
	}

	raw, err := advisor.SuggestFilename(ctx, conv)
	if err != nil {
		if w.Log != nil {
			w.Log.Warn("filename suggestion failed, falling back", "job_id", jobID, "err", err)
		}
		return ""
	}

	slug := naming.Slugify(raw)
	if slug == "untitled" {
		return ""
	}
	if len(slug) > slugMaxLen {
		slug = strings.TrimRight(slug[:slugMaxLen], "-")
	}
	return slug
}

type callbackPayload struct {
	JobID  string          `json:"job_id"`
	Status string          `json:"status"` // completed|failed
	Stage  string          `json:"stage"`
	Error  *string         `json:"error,omitempty"`
	Result *callbackResult `json:"result,omitempty"`
}

type callbackResult struct {
	Target   string `json:"target"`
	Location string `json:"location"`
	Commit   string `json:"commit"`
}

func (w *Worker) sendCallbackWithRetry(ctx context.Context, url string, payload callbackPayload) error {
	maxRetries := w.Cfg.Server.CallbackRetries
	if maxRetries <= 0 {
		maxRetries = 3
	}
	backoff := w.Cfg.Server.CallbackBackoff
	if backoff <= 0 {
		backoff = 2 * time.Second
	}

	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		if err := w.postJSON(ctx, url, payload); err != nil {
			lastErr = err
			// If context was cancelled, stop retries.
			if errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return err
			}
			// Sleep with simple backoff
			time.Sleep(time.Duration(attempt) * backoff)
			continue
		}
		return nil
	}
	return lastErr
}

func (w *Worker) postJSON(ctx context.Context, url string, payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal callback payload: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("build callback request: %w", err)
	}
	req.Header.Set("Content-Type", common.ContentTypeJSON)
	// Optional: include a simple signature or key if required in future

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("send callback: %w", err)
	}
	if resp.Body != nil {
		defer func() { _ = resp.Body.Close() }()
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("callback status %d", resp.StatusCode)
	}
	return nil
}

// prependFrontmatter prepends a YAML frontmatter block to the markdown.
// The source field comes from job.Metadata["source"], falling back to the
// image filename. source_hash is the hex-encoded SHA-256 of the raw image
// bytes. transcribed is the current UTC time in RFC 3339 format.
func prependFrontmatter(md string, job jobs.Job, imageData []byte) string {
	source := filepath.Base(job.ImagePath)
	if s, ok := job.Metadata["source"]; ok {
		if str, ok := s.(string); ok && str != "" {
			source = str
		}
	}

	sum := sha256.Sum256(imageData)
	hash := fmt.Sprintf("%x", sum)

	transcribed := time.Now().UTC().Format(time.RFC3339)

	fm := fmt.Sprintf("---\nsource: %s\nsource_hash: %s\ntranscriptionDate: %s\n---\n\n",
		source, hash, transcribed)
	return fm + md
}
