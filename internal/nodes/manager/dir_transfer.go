package manager

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

const (
	maxDirEntries          = 50000
	dirTransferConcurrency = 6
	dirListMaxRetries      = 15
	dirListRetryBase       = 500 * time.Millisecond
	dirListRetryCap        = 5 * time.Second
)

var (
	errDirTooLarge     = errors.New("directory exceeds maximum listable entries")
	errInvalidDirEntry = errors.New("invalid directory entry path")
)

type dirTransferFile struct {
	srcPath string
	rel     string
	size    int64
}

type indexedDirFile struct {
	index int
	file  dirTransferFile
}

type dirTransferState struct {
	mu             sync.Mutex
	completedBytes int64
	totalBytes     int64
	filesDone      int
	filesTotal     int
	inFlightBytes  map[int]int64
	firstErr       error
	firstErrFile   string
	firstErrDone   int
}

func (s *dirTransferState) aggBytesLocked() int64 {
	total := s.completedBytes
	for _, n := range s.inFlightBytes {
		total += n
	}
	return total
}

func (m *Manager) probeDirTransfer(ctx context.Context, job *trackedTransfer, src nodes.Name) ([]dirTransferFile, bool, error) {
	files, err := m.listDirTransferFiles(ctx, src, job.srcPath, "transfer:"+job.id)
	if err == nil {
		return files, true, nil
	}
	if ctx.Err() != nil {
		return nil, false, ctx.Err()
	}
	if isDisconnectErr(err) {
		return nil, false, err
	}
	if errors.Is(err, errDirTooLarge) || job.recursive || errors.Is(err, errInvalidDirEntry) {
		return nil, true, err
	}
	// When recursive was not requested, a failed ListDir (e.g. regular file or older node)
	// falls back transparently to single-file transfer.
	return nil, false, nil
}

func (m *Manager) listDirTransferFiles(ctx context.Context, src nodes.Name, srcPath, requestID string) ([]dirTransferFile, error) {
	root, entries, err := m.listDirEntries(ctx, src, srcPath, requestID)
	if err != nil {
		return nil, err
	}
	files := make([]dirTransferFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir {
			continue
		}
		rel, err := relativeEntryPath(root, entry.Path)
		if err != nil {
			return nil, err
		}
		files = append(files, dirTransferFile{
			srcPath: entry.Path,
			rel:     rel,
			size:    max(entry.Size, 0),
		})
	}
	slices.SortFunc(files, func(a, b dirTransferFile) int {
		return cmp.Compare(a.rel, b.rel)
	})
	return files, nil
}

func (m *Manager) listExistingSizes(ctx context.Context, dst nodes.Name, dstPath, requestID string) (map[string]int64, error) {
	if m.deps.Actions == nil {
		return map[string]int64{}, nil
	}
	root, entries, err := m.listDirEntries(ctx, dst, dstPath, requestID)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if isDisconnectErr(err) {
			return nil, err
		}
		return map[string]int64{}, nil
	}
	existing := make(map[string]int64, len(entries))
	for _, entry := range entries {
		if entry.IsDir {
			continue
		}
		rel, err := relativeEntryPath(root, entry.Path)
		if err != nil {
			continue
		}
		existing[rel] = max(entry.Size, 0)
	}
	return existing, nil
}

func (m *Manager) listDirEntries(ctx context.Context, node nodes.Name, path, requestID string) (string, []nodes.DirEntry, error) {
	res, err := m.listDirWithRetry(ctx, node, path, true, maxDirEntries, requestID)
	if err != nil {
		return "", nil, err
	}
	root := firstNonEmpty(res.RootPath, path)
	if !res.Truncated {
		return root, res.Entries, nil
	}
	entries, err := m.listDirBFS(ctx, node, root, requestID)
	if err != nil {
		return "", nil, err
	}
	return root, entries, nil
}

func (m *Manager) listDirWithRetry(ctx context.Context, node nodes.Name, path string, recursive bool, maxEntries int32, requestID string) (nodes.ListDirResult, error) {
	maxRetries := dirListMaxRetries
	if m.isKnownOffline(node) {
		maxRetries = 0
	}
	return retryDirList(ctx, func(callCtx context.Context) (nodes.ListDirResult, error) {
		res, err := m.deps.Actions.ListDir(callCtx, node, path, recursive, maxEntries, requestID)
		if err != nil && m.isKnownOffline(node) {
			return nodes.ListDirResult{}, err
		}
		return res, err
	}, dirListRetryBase, dirListRetryCap, maxRetries)
}

func retryDirList(
	ctx context.Context,
	fn func(context.Context) (nodes.ListDirResult, error),
	baseDelay, capDelay time.Duration,
	maxRetries int,
) (nodes.ListDirResult, error) {
	for attempt := 0; ; attempt++ {
		res, err := fn(ctx)
		if err == nil {
			return res, nil
		}
		if ctx.Err() != nil {
			return nodes.ListDirResult{}, ctx.Err()
		}
		if !isRetriableDirErr(err) || attempt >= maxRetries {
			return nodes.ListDirResult{}, err
		}
		if waitErr := waitDirBackoff(ctx, dirRetryDelay(attempt+1, baseDelay, capDelay)); waitErr != nil {
			return nodes.ListDirResult{}, waitErr
		}
	}
}

func isRetriableDirErr(err error) bool {
	return errors.Is(err, nodes.ErrNotConnected) || errors.Is(err, nodes.ErrDisconnected)
}

func dirRetryDelay(attempt int, base, capDelay time.Duration) time.Duration {
	d := base
	for i := 1; i < attempt && d < capDelay; i++ {
		d *= 2
		if d > capDelay {
			return capDelay
		}
	}
	return d
}

func waitDirBackoff(ctx context.Context, d time.Duration) error {
	waitCtx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	<-waitCtx.Done()
	return ctx.Err()
}

func (m *Manager) listDirBFS(ctx context.Context, src nodes.Name, root, requestID string) ([]nodes.DirEntry, error) {
	queue := []string{root}
	visited := map[string]bool{root: true}
	var out []nodes.DirEntry
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		dir := queue[0]
		queue = queue[1:]
		page, err := m.listDirWithRetry(ctx, src, dir, false, maxDirEntries, requestID)
		if err != nil {
			return nil, err
		}
		if page.Truncated {
			return nil, fmt.Errorf("%w: %s has more than %d entries", errDirTooLarge, dir, maxDirEntries)
		}
		for _, e := range page.Entries {
			if e.IsDir {
				if !visited[e.Path] {
					visited[e.Path] = true
					queue = append(queue, e.Path)
				}
				continue
			}
			out = append(out, e)
		}
	}
	return out, nil
}

func partitionPendingFiles(files []dirTransferFile, existing map[string]int64, completedRel map[string]bool) (pending []indexedDirFile, skippedBytes int64, skippedFiles int) {
	pending = make([]indexedDirFile, 0, len(files))
	for i, f := range files {
		if completedRel[f.rel] {
			skippedBytes += f.size
			skippedFiles++
			continue
		}
		if existingSize, ok := existing[f.rel]; ok && existingSize == f.size && f.size > 0 {
			skippedBytes += f.size
			skippedFiles++
			continue
		}
		pending = append(pending, indexedDirFile{index: i, file: f})
	}
	return pending, skippedBytes, skippedFiles
}

func (m *Manager) runDirTransferAttempt(ctx context.Context, job *trackedTransfer, handle *channel.ProgressHandle, src, dst nodes.Name, files []dirTransferFile) error {
	var totalBytes int64
	for _, f := range files {
		totalBytes += f.size
	}
	job.mu.Lock()
	job.isDir = true
	job.filesTotal = len(files)
	job.totalBytes = totalBytes
	completedCopy := make(map[string]bool, len(job.completedRel))
	for k, v := range job.completedRel {
		completedCopy[k] = v
	}
	job.mu.Unlock()

	if *handle == nil {
		*handle = m.openDirProgress(ctx, src, dst, job.srcPath, len(files))
	}
	h := *handle
	if len(files) == 0 {
		m.finalizeDirSuccess(job, h, src, dst, 0, 0, "")
		return nil
	}
	existing, err := m.listExistingSizes(ctx, dst, job.dstPath, "transfer:"+job.id+":dst")
	if err != nil {
		return err
	}
	pending, skippedBytes, skippedFiles := partitionPendingFiles(files, existing, completedCopy)
	if skippedFiles > 0 {
		m.recordDirProgress(ctx, job, h, dirProgressUpdate{
			bytes:      skippedBytes,
			total:      totalBytes,
			filesDone:  skippedFiles,
			filesTotal: len(files),
			fileIdx:    max(skippedFiles-1, 0),
		})
	}
	if len(pending) == 0 {
		m.finalizeDirSuccess(job, h, src, dst, skippedFiles, skippedBytes, job.combinedVia())
		return nil
	}
	st := &dirTransferState{
		completedBytes: skippedBytes,
		totalBytes:     totalBytes,
		filesDone:      skippedFiles,
		filesTotal:     len(files),
		inFlightBytes:  make(map[int]int64, min(dirTransferConcurrency, len(pending))),
	}
	m.runDirWorkers(ctx, job, h, src, dst, pending, st)
	return m.finishDirTransferAttempt(ctx, job, h, src, dst, st)
}

func (m *Manager) runDirWorkers(
	ctx context.Context,
	job *trackedTransfer,
	handle channel.ProgressHandle,
	src, dst nodes.Name,
	pending []indexedDirFile,
	st *dirTransferState,
) {
	workCtx, cancelWorkers := context.WithCancel(ctx)
	defer cancelWorkers()

	workerCount := min(dirTransferConcurrency, len(pending))
	jobs := make(chan indexedDirFile)
	var wg sync.WaitGroup
	for range workerCount {
		wg.Go(func() {
			for item := range jobs {
				if workCtx.Err() != nil {
					return
				}
				if !m.transferDirItem(workCtx, job, handle, src, dst, item, st) {
					cancelWorkers()
					return
				}
			}
		})
	}
	for _, item := range pending {
		select {
		case <-workCtx.Done():
		case jobs <- item:
			continue
		}
		break
	}
	close(jobs)
	wg.Wait()
}

func (m *Manager) finishDirTransferAttempt(
	ctx context.Context,
	job *trackedTransfer,
	handle channel.ProgressHandle,
	src, dst nodes.Name,
	st *dirTransferState,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if st.firstErr != nil {
		if isDisconnectErr(st.firstErr) {
			return st.firstErr
		}
		return fmt.Errorf("%s (%d/%d): %w", st.firstErrFile, st.firstErrDone, st.filesTotal, st.firstErr)
	}
	m.finalizeDirSuccess(job, handle, src, dst, st.filesDone, st.completedBytes, job.combinedVia())
	return nil
}

func (m *Manager) transferDirItem(
	ctx context.Context,
	job *trackedTransfer,
	handle channel.ProgressHandle,
	src, dst nodes.Name,
	item indexedDirFile,
	st *dirTransferState,
) bool {
	res, err := m.transferOneDirFile(ctx, job, handle, src, dst, item, st)
	if err != nil {
		st.mu.Lock()
		delete(st.inFlightBytes, item.index)
		if st.firstErr == nil {
			st.firstErr = err
			st.firstErrFile = item.file.rel
			st.firstErrDone = st.filesDone
		}
		st.mu.Unlock()
		return false
	}
	st.mu.Lock()
	delete(st.inFlightBytes, item.index)
	st.completedBytes += res.BytesWritten
	agg := st.aggBytesLocked()
	st.totalBytes = max(st.totalBytes, agg)
	st.filesDone++
	total := st.totalBytes
	done := st.filesDone
	filesTotal := st.filesTotal
	st.mu.Unlock()
	job.mu.Lock()
	if job.completedRel != nil {
		job.completedRel[item.file.rel] = true
	}
	job.mu.Unlock()
	m.recordDirProgress(ctx, job, handle, dirProgressUpdate{
		bytes:      agg,
		total:      total,
		filesDone:  done,
		filesTotal: filesTotal,
		fileIdx:    max(done-1, 0),
		rel:        item.file.rel,
		via:        res.Via,
	})
	return true
}

func (m *Manager) transferOneDirFile(
	ctx context.Context,
	job *trackedTransfer,
	handle channel.ProgressHandle,
	src, dst nodes.Name,
	item indexedDirFile,
	st *dirTransferState,
) (nodes.TransferResult, error) {
	dstFile := joinDestPath(job.dstPath, item.file.rel)
	pctx := nodes.WithTransferProgress(ctx, func(p nodes.TransferProgress) {
		st.mu.Lock()
		st.inFlightBytes[item.index] = p.BytesTransferred
		agg := st.aggBytesLocked()
		st.totalBytes = max(st.totalBytes, agg)
		total := st.totalBytes
		done := st.filesDone
		filesTotal := st.filesTotal
		st.mu.Unlock()
		m.recordDirProgress(ctx, job, handle, dirProgressUpdate{
			bytes:      agg,
			total:      total,
			filesDone:  done,
			filesTotal: filesTotal,
			fileIdx:    min(done, filesTotal-1),
			rel:        item.file.rel,
			via:        p.Via,
		})
	})
	reqID := "transfer:" + job.id + ":" + strconv.Itoa(item.index+1)
	return m.deps.Files.Transfer(pctx, src, item.file.srcPath, dst, dstFile, job.overwrite, reqID)
}

type dirProgressUpdate struct {
	bytes      int64
	total      int64
	filesDone  int
	filesTotal int
	fileIdx    int
	rel        string
	via        string
}

func (m *Manager) recordDirProgress(ctx context.Context, job *trackedTransfer, handle channel.ProgressHandle, u dirProgressUpdate) {
	now := m.deps.Now().UTC()
	job.mu.Lock()
	job.recordRouteLocked(u.via)
	job.bytesTransferred = max(job.bytesTransferred, u.bytes)
	job.totalBytes = max(job.totalBytes, u.total)
	job.filesDone = max(job.filesDone, u.filesDone)
	job.filesTotal = u.filesTotal
	if u.rel != "" {
		job.currentFile = u.rel
	}
	rate := job.estimator.record(now, job.bytesTransferred)
	eta := computeETA(job.bytesTransferred, job.totalBytes, rate)
	job.rateBPS = rate
	job.eta = eta
	detail := dirDetail(u.fileIdx+1, u.filesTotal, u.rel, job.via)
	prog := channel.Progress{
		Current:         job.bytesTransferred,
		Total:           job.totalBytes,
		Detail:          detail,
		RateBytesPerSec: rate,
		ETA:             eta,
	}
	job.mu.Unlock()
	if handle != nil {
		_ = handle.Update(ctx, prog) //nolint:errcheck // best-effort live progress update.
	}
}

func (j *trackedTransfer) recordRouteLocked(via string) {
	switch via {
	case "lan":
		j.usedLAN = true
	case "relay":
		j.usedRelay = true
	case "":
		return
	default:
		j.lastVia = via
	}
	switch {
	case j.usedLAN && j.usedRelay:
		j.via = "lan+relay"
	case j.usedLAN:
		j.via = "lan"
	case j.usedRelay:
		j.via = "relay"
	default:
		j.via = j.lastVia
	}
}

func (j *trackedTransfer) combinedVia() string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.via
}

func (m *Manager) openDirProgress(ctx context.Context, src, dst nodes.Name, srcPath string, filesTotal int) channel.ProgressHandle {
	if m.deps.StartProgress == nil {
		return nil
	}
	title := fmt.Sprintf("📁 %s → %s: %s (%d files)", src.String(), dst.String(), dirBase(srcPath), filesTotal)
	handle, err := m.deps.StartProgress(ctx, title)
	if err != nil {
		return nil
	}
	return handle
}

func (m *Manager) finalizeDirSuccess(job *trackedTransfer, handle channel.ProgressHandle, src, dst nodes.Name, filesDone int, bytesWritten int64, via string) {
	now := m.deps.Now().UTC()
	shuttingDown := m.transfers.baseCtx.Err() != nil
	if filesDone > 0 && via == "" {
		via = "relay"
	}
	job.mu.Lock()
	job.finishedAt = now
	job.isDir = true
	job.filesDone = filesDone
	job.filesTotal = filesDone
	job.currentFile = ""
	job.bytesTransferred = bytesWritten
	job.totalBytes = max(job.totalBytes, bytesWritten)
	job.via = via
	job.state = TransferCompleted
	job.waitingFor = ""
	job.errMsg = ""
	job.mu.Unlock()
	if shuttingDown {
		return
	}
	m.persistTransferState(m.transfers.baseCtx, job.id, TransferCompleted, now)
	notifyCtx := m.transfers.baseCtx
	if filesDone == 0 {
		if handle != nil {
			_ = handle.Done(notifyCtx, "0 files (0 bytes)") //nolint:errcheck // best-effort final progress edit.
		}
		m.notify(notifyCtx, fmt.Sprintf("Transfer %s completed: 0 files (0 bytes) %s:%s -> %s:%s", job.id, src, job.srcPath, dst, job.dstPath))
		return
	}
	if handle != nil {
		_ = handle.Done(notifyCtx, fmt.Sprintf("%d files, %d bytes (via=%s)", filesDone, bytesWritten, via)) //nolint:errcheck // best-effort final progress edit.
	}
	m.notify(notifyCtx, fmt.Sprintf("Transfer %s completed: %d files (%d bytes) %s:%s -> %s:%s (via=%s)",
		job.id, filesDone, bytesWritten, src, job.srcPath, dst, job.dstPath, via))
}

func (m *Manager) finalizeDirFailure(job *trackedTransfer, handle channel.ProgressHandle, src, dst nodes.Name, filesDone, filesTotal int, err error) {
	now := m.deps.Now().UTC()
	shuttingDown := m.transfers.baseCtx.Err() != nil
	job.mu.Lock()
	job.finishedAt = now
	job.isDir = true
	if filesTotal > 0 {
		job.filesDone = filesDone
		job.filesTotal = filesTotal
	}
	job.currentFile = ""
	state, errText := classifyOutcome(job.cancelRequested, shuttingDown, err)
	job.state = state
	job.waitingFor = ""
	job.errMsg = errText
	job.mu.Unlock()
	if shuttingDown {
		return
	}
	m.persistTransferState(m.transfers.baseCtx, job.id, state, now)
	notifyCtx := m.transfers.baseCtx
	if state == TransferCanceled {
		if handle != nil {
			_ = handle.Fail(notifyCtx, "canceled") //nolint:errcheck // best-effort final progress edit.
		}
		m.notify(notifyCtx, fmt.Sprintf("Transfer %s canceled: %s:%s -> %s:%s (%d/%d files)", job.id, src, job.srcPath, dst, job.dstPath, filesDone, filesTotal))
		return
	}
	if handle != nil {
		_ = handle.Fail(notifyCtx, errText) //nolint:errcheck // best-effort final progress edit.
	}
	m.notify(notifyCtx, fmt.Sprintf("Transfer %s failed: %s:%s -> %s:%s: %s", job.id, src, job.srcPath, dst, job.dstPath, errText))
}

func relativeEntryPath(root, entry string) (string, error) {
	rootNorm := strings.TrimRight(strings.ReplaceAll(root, "\\", "/"), "/")
	entryNorm := strings.ReplaceAll(entry, "\\", "/")
	var rel string
	if rootNorm == "" {
		rel = strings.TrimLeft(entryNorm, "/")
	} else {
		prefix := rootNorm + "/"
		matched := strings.HasPrefix(entryNorm, prefix)
		if !matched && isWindowsDrivePath(rootNorm) {
			matched = strings.HasPrefix(strings.ToLower(entryNorm), strings.ToLower(prefix))
		}
		if !matched {
			return "", fmt.Errorf("%w: %q is outside root %q", errInvalidDirEntry, entry, root)
		}
		rel = entryNorm[len(prefix):]
	}
	if err := validateRelSegments(rel, entry); err != nil {
		return "", err
	}
	return rel, nil
}

func validateRelSegments(rel, orig string) error {
	if rel == "" {
		return fmt.Errorf("%w: empty relative path for %q", errInvalidDirEntry, orig)
	}
	for seg := range strings.SplitSeq(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%w: unsafe segment %q in %q", errInvalidDirEntry, seg, orig)
		}
	}
	return nil
}

func joinDestPath(dstRoot, rel string) string {
	if strings.Contains(dstRoot, `\`) || isWindowsDrivePath(dstRoot) {
		base := strings.TrimRight(strings.ReplaceAll(dstRoot, "/", `\`), `\`)
		return base + `\` + strings.ReplaceAll(rel, "/", `\`)
	}
	return strings.TrimRight(dstRoot, "/") + "/" + rel
}

func isWindowsDrivePath(p string) bool {
	return len(p) >= 2 &&
		((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) &&
		p[1] == ':' &&
		(len(p) == 2 || p[2] == '\\' || p[2] == '/')
}

func dirBase(p string) string {
	trimmed := strings.TrimRight(p, `/\`)
	if trimmed == "" || (len(trimmed) == 2 && isWindowsDrivePath(trimmed)) {
		return p
	}
	return pathBase(trimmed)
}

func dirDetail(idx, total int, rel, via string) string {
	detail := fmt.Sprintf("file %d/%d", idx, total)
	if rel != "" {
		detail += " · " + rel
	}
	if via != "" {
		detail += " · via=" + via
	}
	return detail
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
