package manager

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

const maxDirEntries = 5000

var errDirTooLarge = errors.New("directory exceeds maximum listable entries")

type dirTransferFile struct {
	srcPath string
	rel     string
	size    int64
}

func (m *Manager) probeDirTransfer(ctx context.Context, job *trackedTransfer, src nodes.Name) ([]dirTransferFile, bool, error) {
	files, err := m.listDirTransferFiles(ctx, src, job.srcPath, "transfer:"+job.id)
	if err == nil {
		return files, true, nil
	}
	if ctx.Err() != nil {
		return nil, false, ctx.Err()
	}
	if errors.Is(err, errDirTooLarge) || job.recursive {
		return nil, true, err
	}
	// When recursive was not requested, a failed ListDir (e.g. regular file or older node)
	// falls back transparently to single-file transfer; invalid relative paths fail explicitly.
	if errors.Is(err, errInvalidDirEntry) {
		return nil, true, err
	}
	return nil, false, nil
}

var errInvalidDirEntry = errors.New("invalid directory entry path")

func (m *Manager) listDirTransferFiles(ctx context.Context, src nodes.Name, srcPath, requestID string) ([]dirTransferFile, error) {
	res, err := m.deps.Actions.ListDir(ctx, src, srcPath, true, maxDirEntries, requestID)
	if err != nil {
		return nil, err
	}
	root := firstNonEmpty(res.RootPath, srcPath)
	entries := res.Entries
	if res.Truncated {
		entries, err = m.listDirBFS(ctx, src, root, requestID)
		if err != nil {
			return nil, err
		}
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
		page, err := m.deps.Actions.ListDir(ctx, src, dir, false, maxDirEntries, requestID)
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

func (m *Manager) runDirTransfer(ctx context.Context, job *trackedTransfer, src, dst nodes.Name, files []dirTransferFile) {
	var totalBytes int64
	for _, f := range files {
		totalBytes += f.size
	}
	job.mu.Lock()
	job.isDir = true
	job.filesTotal = len(files)
	job.totalBytes = totalBytes
	job.mu.Unlock()

	handle := m.openDirProgress(ctx, src, dst, job.srcPath, len(files))
	if len(files) == 0 {
		m.finalizeDirSuccess(job, handle, src, dst, 0, 0, "")
		return
	}

	var completedBytes int64
	filesDone := 0
	for i, f := range files {
		if err := ctx.Err(); err != nil {
			m.finalizeDirFailure(job, handle, src, dst, filesDone, len(files), err)
			return
		}
		m.recordDirProgress(ctx, job, handle, dirProgressUpdate{
			bytes:      completedBytes,
			total:      totalBytes,
			filesDone:  filesDone,
			filesTotal: len(files),
			fileIdx:    i,
			rel:        f.rel,
		})
		res, err := m.transferOneDirFile(ctx, job, handle, src, dst, f, completedBytes, totalBytes, i, len(files))
		if err != nil {
			m.finalizeDirFailure(job, handle, src, dst, filesDone, len(files), fmt.Errorf("%s (%d/%d): %w", f.rel, filesDone, len(files), err))
			return
		}
		completedBytes += res.BytesWritten
		totalBytes = max(totalBytes, completedBytes)
		filesDone++
		m.recordDirProgress(ctx, job, handle, dirProgressUpdate{
			bytes:      completedBytes,
			total:      totalBytes,
			filesDone:  filesDone,
			filesTotal: len(files),
			fileIdx:    i,
			rel:        f.rel,
			via:        res.Via,
		})
	}
	m.finalizeDirSuccess(job, handle, src, dst, filesDone, completedBytes, job.combinedVia())
}

func (m *Manager) transferOneDirFile(
	ctx context.Context,
	job *trackedTransfer,
	handle channel.ProgressHandle,
	src, dst nodes.Name,
	f dirTransferFile,
	completedBytes, totalBytes int64,
	fileIdx, filesTotal int,
) (nodes.TransferResult, error) {
	dstFile := joinDestPath(job.dstPath, f.rel)
	pctx := nodes.WithTransferProgress(ctx, func(p nodes.TransferProgress) {
		agg := completedBytes + p.BytesTransferred
		m.recordDirProgress(ctx, job, handle, dirProgressUpdate{
			bytes:      agg,
			total:      max(totalBytes, agg),
			filesDone:  fileIdx,
			filesTotal: filesTotal,
			fileIdx:    fileIdx,
			rel:        f.rel,
			via:        p.Via,
		})
	})
	reqID := "transfer:" + job.id + ":" + strconv.Itoa(fileIdx+1)
	return m.deps.Files.Transfer(pctx, src, f.srcPath, dst, dstFile, job.overwrite, reqID)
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
	job.bytesTransferred = u.bytes
	job.totalBytes = max(job.totalBytes, u.total)
	job.filesDone = u.filesDone
	job.filesTotal = u.filesTotal
	job.currentFile = u.rel
	rate := job.estimator.record(now, u.bytes)
	eta := computeETA(u.bytes, job.totalBytes, rate)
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
	job.errMsg = ""
	job.mu.Unlock()
	if shuttingDown {
		return
	}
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
	job.errMsg = errText
	job.mu.Unlock()
	if shuttingDown {
		return
	}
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
	detail := fmt.Sprintf("file %d/%d · %s", idx, total, rel)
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
