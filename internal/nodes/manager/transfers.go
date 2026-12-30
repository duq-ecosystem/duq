package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/nodes"
	"github.com/duq-ecosystem/duq/internal/tools"
)

const (
	// TransferRunning reports a transfer currently executing in the background.
	TransferRunning = "running"
	// TransferWaiting reports a transfer paused while awaiting an offline or disconnected endpoint.
	TransferWaiting = "waiting"
	// TransferCompleted reports a transfer that finished with verified SHA-256.
	TransferCompleted = "completed"
	// TransferFailed reports a transfer that ended with an error.
	TransferFailed = "failed"
	// TransferCanceled reports a transfer stopped by node_transfer_cancel or core shutdown.
	TransferCanceled = "canceled"

	maxRecentTransfers = 50
	rateWindow         = 10 * time.Second
	maxRateSamples     = 64
)

var (
	// ErrTransferIDRequired indicates an empty transfer_id argument.
	ErrTransferIDRequired = errors.New("transfer_id is required")
	// ErrTransferNotFound indicates an unknown or pruned transfer_id.
	ErrTransferNotFound = errors.New("not found")
)

// TransferStateError indicates that a transfer is already in a terminal state and cannot be canceled.
type TransferStateError struct {
	ID    string
	State string
}

func (e *TransferStateError) Error() string {
	return fmt.Sprintf("transfer %s is already %s", e.ID, e.State)
}

func isActiveTransferState(state string) bool {
	return state == TransferRunning || state == TransferWaiting
}

// TransferJob is a read-only snapshot of an active or recent background file or directory transfer.
type TransferJob struct {
	ID               string
	SourceNode       string
	SourcePath       string
	DestNode         string
	DestPath         string
	Overwrite        bool
	IsDir            bool
	FilesDone        int
	FilesTotal       int
	CurrentFile      string
	State            string
	WaitingFor       string
	BytesTransferred int64
	TotalBytes       int64
	Via              string
	SHA256           string
	RateBytesPerSec  float64
	ETA              time.Duration
	Error            string
	StartedAt        time.Time
	FinishedAt       time.Time
}

type transferTracker struct {
	baseCtx   context.Context //nolint:containedctx // core run context outlives individual model tool steps.
	cancelAll context.CancelFunc
	wg        sync.WaitGroup
	mu        sync.Mutex
	jobs      map[string]*trackedTransfer
	order     []string
}

type trackedTransfer struct {
	id        string
	srcNode   string
	srcPath   string
	dstNode   string
	dstPath   string
	overwrite bool
	recursive bool
	cancel    context.CancelFunc

	mu               sync.Mutex
	isDir            bool
	filesDone        int
	filesTotal       int
	currentFile      string
	state            string
	waitingFor       string
	bytesTransferred int64
	totalBytes       int64
	via              string
	usedLAN          bool
	usedRelay        bool
	lastVia          string
	sha256           string
	errMsg           string
	rateBPS          float64
	eta              time.Duration
	cancelRequested  bool
	startedAt        time.Time
	finishedAt       time.Time
	estimator        rateEstimator
	completedRel     map[string]bool
}

type rateSample struct {
	at    time.Time
	bytes int64
}

type rateEstimator struct {
	started bool
	samples []rateSample
}

func (e *rateEstimator) record(now time.Time, bytes int64) float64 {
	if !e.started {
		e.started = true
		e.samples = append(e.samples, rateSample{at: now, bytes: bytes})
		return 0
	}
	e.samples = append(e.samples, rateSample{at: now, bytes: bytes})
	cutoff := now.Add(-rateWindow)
	drop := 0
	for drop < len(e.samples)-1 && e.samples[drop].at.Before(cutoff) {
		drop++
	}
	if drop > 0 {
		e.samples = e.samples[drop:]
	}
	if len(e.samples) > maxRateSamples {
		e.samples = e.samples[len(e.samples)-maxRateSamples:]
	}
	first := e.samples[0]
	elapsed := now.Sub(first.at).Seconds()
	delta := bytes - first.bytes
	if elapsed <= 0 || delta <= 0 {
		return 0
	}
	return float64(delta) / elapsed
}

func computeETA(current, total int64, rate float64) time.Duration {
	if total <= current || rate <= 0 {
		return 0
	}
	return time.Duration(float64(total-current) / rate * float64(time.Second))
}

func newTransferTracker(workCtx context.Context) *transferTracker {
	baseCtx, cancelAll := context.WithCancel(workCtx)
	return &transferTracker{
		baseCtx:   baseCtx,
		cancelAll: cancelAll,
		jobs:      make(map[string]*trackedTransfer),
	}
}

// Close cancels all active background transfers and waits for their goroutines to exit.
func (m *Manager) Close() {
	if m.unsubConnect != nil {
		m.unsubConnect()
	}
	m.transfers.cancelAll()
	m.transfers.wg.Wait()
}

func (t *transferTracker) register(job *trackedTransfer, skipIfActive bool) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if skipIfActive {
		if existing, ok := t.jobs[job.id]; ok && isActiveTransferState(existing.currentState()) {
			return false
		}
		if _, ok := t.jobs[job.id]; ok {
			t.jobs[job.id] = job
			t.pruneLocked()
			return true
		}
	}
	t.jobs[job.id] = job
	t.order = append(t.order, job.id)
	t.pruneLocked()
	return true
}

func (t *transferTracker) pruneLocked() {
	finished := 0
	for _, id := range t.order {
		if !isActiveTransferState(t.jobs[id].currentState()) {
			finished++
		}
	}
	if finished <= maxRecentTransfers {
		return
	}
	excess := finished - maxRecentTransfers
	kept := make([]string, 0, len(t.order)-excess)
	for _, id := range t.order {
		if excess > 0 && !isActiveTransferState(t.jobs[id].currentState()) {
			delete(t.jobs, id)
			excess--
			continue
		}
		kept = append(kept, id)
	}
	t.order = kept
}

func (j *trackedTransfer) currentState() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.state
}

func (j *trackedTransfer) snapshotLocked(state string) TransferJob {
	return TransferJob{
		ID:               j.id,
		SourceNode:       j.srcNode,
		SourcePath:       j.srcPath,
		DestNode:         j.dstNode,
		DestPath:         j.dstPath,
		Overwrite:        j.overwrite,
		IsDir:            j.isDir,
		FilesDone:        j.filesDone,
		FilesTotal:       j.filesTotal,
		CurrentFile:      j.currentFile,
		State:            state,
		WaitingFor:       waitingForOf(state, j.waitingFor),
		BytesTransferred: j.bytesTransferred,
		TotalBytes:       j.totalBytes,
		Via:              j.via,
		SHA256:           j.sha256,
		RateBytesPerSec:  j.rateBPS,
		ETA:              j.eta,
		Error:            j.errMsg,
		StartedAt:        j.startedAt,
		FinishedAt:       j.finishedAt,
	}
}

func (j *trackedTransfer) snapshot() TransferJob {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.snapshotLocked(j.state)
}

// StartTransfer validates arguments, registers a background transfer derived from WorkCtx, and returns its snapshot immediately.
// Directories are detected automatically when Dependencies.Actions is configured.
func (m *Manager) StartTransfer(ctx context.Context, srcRef, srcPath, dstRef, dstPath string, overwrite bool) (TransferJob, error) {
	return m.StartTransferWithOptions(ctx, srcRef, srcPath, dstRef, dstPath, overwrite, false)
}

// StartTransferWithOptions behaves like StartTransfer, requiring directory mode when recursive is true.
func (m *Manager) StartTransferWithOptions(ctx context.Context, srcRef, srcPath, dstRef, dstPath string, overwrite, recursive bool) (TransferJob, error) {
	srcName, dstName, err := m.validateTransfer(ctx, srcRef, srcPath, dstRef, dstPath)
	if err != nil {
		return TransferJob{}, err
	}
	if recursive && m.deps.Actions == nil {
		return TransferJob{}, errors.New("directory transfer requires node device actions")
	}
	suffix, err := randomHex(4)
	if err != nil {
		return TransferJob{}, err
	}
	now := m.deps.Now().UTC()
	initialState, _ := m.initialTransferState(nodes.TransferRecord{SourceNode: srcName, DestNode: dstName})
	rec := nodes.TransferRecord{
		ID:         "tr-" + suffix,
		SourceNode: srcName,
		SourcePath: srcPath,
		DestNode:   dstName,
		DestPath:   dstPath,
		Overwrite:  overwrite,
		Recursive:  recursive,
		State:      initialState,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if m.deps.Transfers != nil {
		if err := m.deps.Transfers.SaveTransfer(ctx, rec); err != nil {
			return TransferJob{}, fmt.Errorf("persist transfer: %w", err)
		}
	}
	return m.launchTransfer(rec, false), nil //nolint:contextcheck // background transfer intentionally outlives the single model step.
}

// ResumePending reloads persisted running transfers and restarts them in the background under their original IDs.
func (m *Manager) ResumePending(ctx context.Context) error {
	if m.deps.Transfers == nil {
		return nil
	}
	select {
	case <-m.transfers.baseCtx.Done():
		return nil
	default:
	}
	if m.deps.Files == nil {
		return errors.New("node file transfer is not configured")
	}
	records, err := m.deps.Transfers.ListRunningTransfers(ctx)
	if err != nil {
		return err
	}
	for _, rec := range records {
		if rec.Recursive && m.deps.Actions == nil {
			m.persistTransferState(ctx, rec.ID, TransferFailed, m.deps.Now().UTC())
			continue
		}
		m.launchTransfer(rec, true) //nolint:contextcheck // resumed transfer runs on the core lifecycle context.
	}
	return nil
}

func (m *Manager) launchTransfer(rec nodes.TransferRecord, isResume bool) TransferJob {
	startedAt := rec.CreatedAt.UTC()
	if rec.CreatedAt.IsZero() {
		startedAt = m.deps.Now().UTC()
	}
	initialState, waitingFor := m.initialTransferState(rec)
	tctx, cancel := context.WithCancel(m.transfers.baseCtx)
	job := &trackedTransfer{
		id:           rec.ID,
		srcNode:      rec.SourceNode.String(),
		srcPath:      rec.SourcePath,
		dstNode:      rec.DestNode.String(),
		dstPath:      rec.DestPath,
		overwrite:    rec.Overwrite,
		recursive:    rec.Recursive,
		cancel:       cancel,
		isDir:        rec.Recursive,
		state:        initialState,
		waitingFor:   waitingFor,
		startedAt:    startedAt,
		completedRel: make(map[string]bool),
	}
	if !m.transfers.register(job, isResume) {
		cancel()
		return TransferJob{}
	}
	m.transfers.wg.Go(func() {
		m.runTransfer(tctx, job, rec.SourceNode, rec.DestNode, rec.State)
	})
	return job.snapshot()
}

func (m *Manager) persistTransferState(ctx context.Context, id, state string, at time.Time) {
	if m.deps.Transfers == nil {
		return
	}
	_ = m.deps.Transfers.UpdateTransferState(ctx, id, state, at) //nolint:errcheck // best-effort transfer state persistence.
}

// TransferStatus returns the matching transfer snapshot when id is non-empty, or all active and recent transfers otherwise.
func (m *Manager) TransferStatus(id string) ([]TransferJob, error) {
	id = strings.TrimSpace(id)
	m.transfers.mu.Lock()
	if id != "" {
		job, ok := m.transfers.jobs[id]
		m.transfers.mu.Unlock()
		if !ok {
			return nil, fmt.Errorf("transfer %s %w", id, ErrTransferNotFound)
		}
		return []TransferJob{job.snapshot()}, nil
	}
	active := make([]*trackedTransfer, 0)
	finished := make([]*trackedTransfer, 0)
	for i := len(m.transfers.order) - 1; i >= 0; i-- {
		job := m.transfers.jobs[m.transfers.order[i]]
		if isActiveTransferState(job.currentState()) {
			active = append(active, job)
		} else {
			finished = append(finished, job)
		}
	}
	m.transfers.mu.Unlock()
	out := make([]TransferJob, 0, len(active)+len(finished))
	for _, job := range active {
		out = append(out, job.snapshot())
	}
	for _, job := range finished {
		out = append(out, job.snapshot())
	}
	return out, nil
}

// CancelTransfer cancels an active (running or waiting) background transfer by ID.
func (m *Manager) CancelTransfer(id string) (TransferJob, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return TransferJob{}, ErrTransferIDRequired
	}
	m.transfers.mu.Lock()
	job, ok := m.transfers.jobs[id]
	m.transfers.mu.Unlock()
	if !ok {
		return TransferJob{}, fmt.Errorf("transfer %s %w", id, ErrTransferNotFound)
	}
	job.mu.Lock()
	if !isActiveTransferState(job.state) {
		state := job.state
		job.mu.Unlock()
		return TransferJob{}, &TransferStateError{ID: id, State: state}
	}
	now := m.deps.Now().UTC()
	job.cancelRequested = true
	job.state = TransferCanceled
	job.waitingFor = ""
	job.errMsg = "canceled"
	job.finishedAt = now
	cancel := job.cancel
	snap := job.snapshotLocked(TransferCanceled)
	job.mu.Unlock()
	m.persistTransferState(context.WithoutCancel(m.transfers.baseCtx), id, TransferCanceled, now)
	cancel()
	return snap, nil
}

func (m *Manager) runFileTransferAttempt(ctx context.Context, job *trackedTransfer, handle *channel.ProgressHandle, srcName, dstName nodes.Name) (nodes.TransferResult, error) {
	if *handle == nil {
		*handle = m.openProgress(ctx, srcName, dstName, job.srcPath)
	}
	h := *handle
	pctx := nodes.WithTransferProgress(ctx, func(p nodes.TransferProgress) {
		m.onTransferProgress(ctx, job, h, p)
	})
	return m.deps.Files.Transfer(pctx, srcName, job.srcPath, dstName, job.dstPath, job.overwrite, "transfer:"+job.id)
}

func (m *Manager) openProgress(ctx context.Context, src, dst nodes.Name, srcPath string) channel.ProgressHandle {
	if m.deps.StartProgress == nil {
		return nil
	}
	title := fmt.Sprintf("📦 %s → %s: %s", src.String(), dst.String(), pathBase(srcPath))
	handle, err := m.deps.StartProgress(ctx, title)
	if err != nil {
		return nil
	}
	return handle
}

func (m *Manager) onTransferProgress(ctx context.Context, job *trackedTransfer, handle channel.ProgressHandle, p nodes.TransferProgress) {
	now := m.deps.Now().UTC()
	job.mu.Lock()
	job.bytesTransferred = p.BytesTransferred
	if p.TotalBytes > 0 {
		job.totalBytes = p.TotalBytes
	}
	if p.Via != "" {
		job.via = p.Via
	}
	rate := job.estimator.record(now, p.BytesTransferred)
	eta := computeETA(p.BytesTransferred, job.totalBytes, rate)
	job.rateBPS = rate
	job.eta = eta
	prog := channel.Progress{
		Current:         job.bytesTransferred,
		Total:           job.totalBytes,
		Detail:          viaDetail(job.via),
		RateBytesPerSec: rate,
		ETA:             eta,
	}
	job.mu.Unlock()
	if handle != nil {
		_ = handle.Update(ctx, prog) //nolint:errcheck // best-effort live progress update.
	}
}

func (m *Manager) finalizeTransfer(job *trackedTransfer, handle channel.ProgressHandle, src, dst nodes.Name, res nodes.TransferResult, err error) {
	now := m.deps.Now().UTC()
	shuttingDown := m.transfers.baseCtx.Err() != nil
	job.mu.Lock()
	job.finishedAt = now
	if job.via == "" {
		job.via = "relay"
	}
	if err == nil {
		if res.Via != "" {
			job.via = res.Via
		}
		job.bytesTransferred = res.BytesWritten
		if job.totalBytes < res.BytesWritten {
			job.totalBytes = res.BytesWritten
		}
		job.sha256 = res.SHA256
	}
	via := job.via
	state, errText := classifyOutcome(job.cancelRequested, shuttingDown, err)
	job.state = state
	job.waitingFor = ""
	job.errMsg = errText
	job.mu.Unlock()
	if shuttingDown {
		return
	}
	m.persistTransferState(m.transfers.baseCtx, job.id, state, now)
	m.emitOutcome(handle, job, src, dst, via, state, res, errText)
}

func classifyOutcome(cancelRequested, shuttingDown bool, err error) (state, errText string) {
	switch {
	case err == nil:
		return TransferCompleted, ""
	case cancelRequested || shuttingDown:
		return TransferCanceled, "canceled"
	default:
		return TransferFailed, err.Error()
	}
}

func (m *Manager) emitOutcome(handle channel.ProgressHandle, job *trackedTransfer, src, dst nodes.Name, via, state string, res nodes.TransferResult, errText string) {
	notifyCtx := m.transfers.baseCtx
	switch state {
	case TransferCompleted:
		if handle != nil {
			_ = handle.Done(notifyCtx, fmt.Sprintf("%d bytes (via=%s, sha256=%s)", res.BytesWritten, via, shortSHA(res.SHA256))) //nolint:errcheck // best-effort final progress edit.
		}
		m.notify(notifyCtx, fmt.Sprintf("Transfer %s completed: %d bytes %s:%s -> %s:%s (sha256=%s, via=%s)",
			job.id, res.BytesWritten, src, job.srcPath, dst, job.dstPath, res.SHA256, via))
	case TransferCanceled:
		if handle != nil {
			_ = handle.Fail(notifyCtx, "canceled") //nolint:errcheck // best-effort final progress edit.
		}
		m.notify(notifyCtx, fmt.Sprintf("Transfer %s canceled: %s:%s -> %s:%s", job.id, src, job.srcPath, dst, job.dstPath))
	default:
		if handle != nil {
			_ = handle.Fail(notifyCtx, errText) //nolint:errcheck // best-effort final progress edit.
		}
		m.notify(notifyCtx, fmt.Sprintf("Transfer %s failed: %s:%s -> %s:%s: %s", job.id, src, job.srcPath, dst, job.dstPath, errText))
	}
}

func (m *Manager) notify(ctx context.Context, text string) {
	if m.deps.Notify != nil {
		m.deps.Notify(ctx, text)
	}
}

func (m *Manager) transferStatusTool(schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "node_transfer_status",
		Description: "Check status and progress of an active or recent background file transfer, or list all active and recent transfers when transfer_id is omitted.",
		InputSchema: schema,
		Call: func(_ context.Context, raw json.RawMessage) (tools.Result, error) {
			args, wrong, err := decodeArgs[transferStatusArgs](schema, raw)
			if err != nil || wrong != "" {
				return failResult(wrong), err
			}
			jobs, err := m.TransferStatus(args.TransferID)
			if err != nil {
				return failResult(err.Error()), nil
			}
			return tools.Result{Content: formatTransferList(jobs)}, nil
		},
	}
}

func (m *Manager) transferCancelTool(schema json.RawMessage) tools.Tool {
	return tools.Tool{
		Name:        "node_transfer_cancel",
		Description: "Cancel an active background file transfer by transfer_id.",
		InputSchema: schema,
		Call: func(_ context.Context, raw json.RawMessage) (tools.Result, error) {
			args, wrong, err := decodeArgs[transferCancelArgs](schema, raw)
			if err != nil || wrong != "" {
				return failResult(wrong), err
			}
			job, err := m.CancelTransfer(args.TransferID) //nolint:contextcheck // explicit cancel persists against the core context so shutdown cannot drop it.
			if err != nil {
				return failResult(err.Error()), nil
			}
			return tools.Result{Content: fmt.Sprintf("canceled transfer %s: %s:%s -> %s:%s",
				job.ID, job.SourceNode, job.SourcePath, job.DestNode, job.DestPath)}, nil
		},
	}
}

func formatTransferList(jobs []TransferJob) string {
	if len(jobs) == 0 {
		return "no transfers"
	}
	var b strings.Builder
	for i, job := range jobs {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(formatTransferJob(job))
	}
	return b.String()
}

func formatTransferJob(job TransferJob) string {
	var b strings.Builder
	fmt.Fprintf(&b, "- %s [%s] %s:%s -> %s:%s", job.ID, job.State, job.SourceNode, job.SourcePath, job.DestNode, job.DestPath)
	if job.TotalBytes > 0 {
		pct := int(math.Round(float64(max(int64(0), min(job.BytesTransferred, job.TotalBytes))) / float64(job.TotalBytes) * 100))
		fmt.Fprintf(&b, ": %d%% (%d/%d bytes", pct, job.BytesTransferred, job.TotalBytes)
	} else {
		fmt.Fprintf(&b, ": %d bytes", job.BytesTransferred)
	}
	if job.IsDir {
		fmt.Fprintf(&b, ", %d/%d files", job.FilesDone, job.FilesTotal)
		if job.CurrentFile != "" && job.State == TransferRunning {
			fmt.Fprintf(&b, ", file=%s", job.CurrentFile)
		}
	}
	if job.Via != "" {
		fmt.Fprintf(&b, ", via=%s", job.Via)
	}
	if job.WaitingFor != "" && job.State == TransferWaiting {
		fmt.Fprintf(&b, ", waiting for %s", job.WaitingFor)
	}
	if job.SHA256 != "" {
		fmt.Fprintf(&b, ", sha256=%s", job.SHA256)
	}
	if job.Error != "" && job.State == TransferFailed {
		fmt.Fprintf(&b, ", error=%s", job.Error)
	}
	if job.TotalBytes > 0 {
		b.WriteByte(')')
	}
	return b.String()
}

func viaDetail(via string) string {
	if via == "" {
		return ""
	}
	return "via " + via
}

func shortSHA(sum string) string {
	if len(sum) > 12 {
		return sum[:12]
	}
	return sum
}

func pathBase(p string) string {
	idx := max(strings.LastIndex(p, "/"), strings.LastIndex(p, "\\"))
	if idx >= 0 && idx < len(p)-1 {
		return p[idx+1:]
	}
	return p
}
