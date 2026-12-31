package manager

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/nodes"
)

type connectBroadcaster struct {
	mu sync.Mutex
	ch chan struct{}
}

func newConnectBroadcaster() *connectBroadcaster {
	return &connectBroadcaster{ch: make(chan struct{})}
}

func (b *connectBroadcaster) current() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ch
}

func (b *connectBroadcaster) notify() {
	b.mu.Lock()
	close(b.ch)
	b.ch = make(chan struct{})
	b.mu.Unlock()
}

func waitingForOf(state, waitingFor string) string {
	if state == TransferWaiting {
		return waitingFor
	}
	return ""
}

func isDisconnectErr(err error) bool {
	return errors.Is(err, nodes.ErrNotConnected) ||
		errors.Is(err, nodes.ErrDisconnected) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF)
}

func (m *Manager) isKnownOffline(name nodes.Name) bool {
	if name.String() == "nest" {
		return m.deps.NestConnected != nil && !m.deps.NestConnected()
	}
	return m.deps.Connected != nil && !m.deps.Connected()[name.String()]
}

func (m *Manager) offlineEndpoints(src, dst nodes.Name) []string {
	var missing []string
	if m.isKnownOffline(src) {
		missing = append(missing, src.String())
	}
	if dst.String() != src.String() && m.isKnownOffline(dst) {
		missing = append(missing, dst.String())
	}
	return missing
}

func (m *Manager) initialTransferState(rec nodes.TransferRecord) (string, string) {
	if offline := m.offlineEndpoints(rec.SourceNode, rec.DestNode); len(offline) > 0 {
		return TransferWaiting, strings.Join(offline, ", ")
	}
	return TransferRunning, ""
}

func inferDisconnectedEndpoints(src, dst nodes.Name, offline []string, err error) string {
	if len(offline) > 0 {
		return strings.Join(offline, ", ")
	}
	if err != nil {
		msg := err.Error()
		srcTag := src.String()
		dstTag := dst.String()
		switch {
		case strings.Contains(msg, "source node "+srcTag), strings.Contains(msg, "read from "+srcTag):
			return srcTag
		case strings.Contains(msg, "destination node "+dstTag),
			strings.Contains(msg, "stat partial on "+dstTag),
			strings.Contains(msg, "write to "+dstTag),
			strings.Contains(msg, "commit on "+dstTag),
			strings.Contains(msg, "direct pull on "+dstTag):
			return dstTag
		}
	}
	if src.String() == dst.String() {
		return src.String()
	}
	return src.String() + ", " + dst.String()
}

func (m *Manager) runTransfer(ctx context.Context, job *trackedTransfer, srcName, dstName nodes.Name, persistedState string) {
	defer job.cancel()
	var (
		handle     channel.ProgressHandle
		dirProbed  bool
		isDir      bool
		dirEntries []dirTransferFile
	)
	for {
		waitCh := m.connectWatch.current()
		if offline := m.offlineEndpoints(srcName, dstName); len(offline) > 0 {
			persistedState = m.enterWaiting(ctx, job, &handle, srcName, dstName, strings.Join(offline, ", "), persistedState)
			if !waitConnectEvent(ctx, waitCh) {
				m.finalizeInterrupted(job, handle, srcName, dstName, ctx.Err())
				return
			}
			continue
		}
		persistedState = m.enterRunning(job, persistedState)
		done, err := m.runTransferOnce(ctx, job, &handle, srcName, dstName, &dirProbed, &isDir, &dirEntries)
		if done {
			return
		}
		if ctx.Err() != nil || !isDisconnectErr(err) {
			m.finalizeAttemptError(job, handle, srcName, dstName, isDir, err)
			return
		}
		waitingFor := inferDisconnectedEndpoints(srcName, dstName, m.offlineEndpoints(srcName, dstName), err)
		persistedState = m.enterWaiting(ctx, job, &handle, srcName, dstName, waitingFor, persistedState)
		if !waitConnectEvent(ctx, waitCh) {
			m.finalizeInterrupted(job, handle, srcName, dstName, ctx.Err())
			return
		}
	}
}

func waitConnectEvent(ctx context.Context, waitCh <-chan struct{}) bool {
	select {
	case <-ctx.Done():
		return false
	case <-waitCh:
		return true
	}
}

func (m *Manager) runTransferOnce(
	ctx context.Context,
	job *trackedTransfer,
	handle *channel.ProgressHandle,
	srcName, dstName nodes.Name,
	dirProbed, isDir *bool,
	dirEntries *[]dirTransferFile,
) (bool, error) {
	if m.deps.Actions != nil && !*dirProbed {
		files, detectedDir, err := m.probeDirTransfer(ctx, job, srcName)
		if err != nil {
			return false, err
		}
		*dirProbed = true
		*isDir = detectedDir
		*dirEntries = files
	}
	if *isDir {
		if err := m.runDirTransferAttempt(ctx, job, handle, srcName, dstName, *dirEntries); err != nil {
			return false, err
		}
		return true, nil
	}
	res, err := m.runFileTransferAttempt(ctx, job, handle, srcName, dstName)
	if err != nil {
		return false, err
	}
	m.finalizeTransfer(job, *handle, srcName, dstName, res, nil)
	return true, nil
}

func (m *Manager) enterWaiting(
	ctx context.Context,
	job *trackedTransfer,
	handle *channel.ProgressHandle,
	src, dst nodes.Name,
	waitingFor, persistedState string,
) string {
	if *handle == nil {
		if job.currentIsDir() {
			*handle = m.openWaitingDirProgress(ctx, src, dst, job.srcPath)
		} else {
			*handle = m.openProgress(ctx, src, dst, job.srcPath)
		}
	}
	job.mu.Lock()
	if job.cancelRequested {
		job.mu.Unlock()
		return persistedState
	}
	detail := "waiting for " + waitingFor
	if job.isDir && job.filesTotal > 0 {
		detail = fmt.Sprintf("file %d/%d · waiting for %s", job.filesDone, job.filesTotal, waitingFor)
	}
	prog := channel.Progress{
		Current: job.bytesTransferred,
		Total:   job.totalBytes,
		Detail:  detail,
	}
	job.mu.Unlock()
	if persistedState != TransferWaiting && m.transfers.baseCtx.Err() == nil {
		m.persistTransferState(context.WithoutCancel(ctx), job.id, TransferWaiting, m.deps.Now().UTC())
		persistedState = TransferWaiting
	}
	if *handle != nil {
		_ = (*handle).Update(ctx, prog) //nolint:errcheck // best-effort waiting status update.
	}
	job.mu.Lock()
	if !job.cancelRequested {
		job.state = TransferWaiting
		job.waitingFor = waitingFor
		job.rateBPS = 0
		job.eta = 0
		job.estimator = rateEstimator{}
	}
	job.mu.Unlock()
	return persistedState
}

func (m *Manager) enterRunning(job *trackedTransfer, persistedState string) string {
	job.mu.Lock()
	if job.cancelRequested {
		job.mu.Unlock()
		return persistedState
	}
	job.state = TransferRunning
	job.waitingFor = ""
	job.estimator = rateEstimator{}
	job.mu.Unlock()
	if persistedState != TransferRunning && m.transfers.baseCtx.Err() == nil {
		m.persistTransferState(m.transfers.baseCtx, job.id, TransferRunning, m.deps.Now().UTC())
		persistedState = TransferRunning
	}
	return persistedState
}

func (m *Manager) openWaitingDirProgress(ctx context.Context, src, dst nodes.Name, srcPath string) channel.ProgressHandle {
	if m.deps.StartProgress == nil {
		return nil
	}
	title := fmt.Sprintf("📁 %s → %s: %s", src.String(), dst.String(), dirBase(srcPath))
	handle, err := m.deps.StartProgress(ctx, title)
	if err != nil {
		return nil
	}
	return handle
}

func (m *Manager) finalizeInterrupted(job *trackedTransfer, handle channel.ProgressHandle, src, dst nodes.Name, err error) {
	m.finalizeAttemptError(job, handle, src, dst, job.currentIsDir(), err)
}

func (m *Manager) finalizeAttemptError(job *trackedTransfer, handle channel.ProgressHandle, src, dst nodes.Name, isDir bool, err error) {
	if isDir || job.currentIsDir() {
		done, total := job.fileCounts()
		m.finalizeDirFailure(job, handle, src, dst, done, total, err)
		return
	}
	m.finalizeTransfer(job, handle, src, dst, nodes.TransferResult{}, err)
}

func (j *trackedTransfer) currentIsDir() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.isDir || j.recursive
}

func (j *trackedTransfer) fileCounts() (int, int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.filesDone, j.filesTotal
}
