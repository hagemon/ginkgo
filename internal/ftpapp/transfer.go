package ftpapp

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sync"
	"time"
)

type transferJob struct {
	task    TransferTask
	modTime int64
	ctx     context.Context
	cancel  context.CancelFunc
	client  RemoteClient
}

type transferManager struct {
	mu                 sync.Mutex
	cond               *sync.Cond
	order              []string
	jobs               map[string]*transferJob
	queue              []*transferJob
	closed             bool
	onEvent            func(TransferTask)
	lookupPreviewCache func(machineID, remotePath string, size, modTime int64) (string, bool)
}

func newTransferManager(
	concurrency int,
	onEvent func(TransferTask),
	lookupPreviewCache func(machineID, remotePath string, size, modTime int64) (string, bool),
) *transferManager {
	if concurrency <= 0 {
		concurrency = 3
	}
	tm := &transferManager{
		jobs:               make(map[string]*transferJob),
		onEvent:            onEvent,
		lookupPreviewCache: lookupPreviewCache,
	}
	tm.cond = sync.NewCond(&tm.mu)
	for i := 0; i < concurrency; i++ {
		go tm.worker()
	}
	return tm
}

func (tm *transferManager) worker() {
	for {
		tm.mu.Lock()
		for !tm.closed && len(tm.queue) == 0 {
			tm.cond.Wait()
		}
		if tm.closed {
			tm.mu.Unlock()
			return
		}
		job := tm.queue[0]
		tm.queue[0] = nil
		tm.queue = tm.queue[1:]
		if len(tm.queue) == 0 {
			tm.queue = nil
		}
		tm.mu.Unlock()

		tm.runJob(job)
	}
}

func (tm *transferManager) list() []TransferTask {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	out := make([]TransferTask, 0, len(tm.order))
	for _, id := range tm.order {
		if j, ok := tm.jobs[id]; ok {
			out = append(out, j.task)
		}
	}
	return out
}

func (tm *transferManager) enqueueUpload(sessionID string, m Machine, client RemoteClient, localPaths []string, remoteDir string) ([]TransferTask, error) {
	resolvedRemoteDir := client.ResolvePath(remoteDir)
	type fileSpec struct {
		displayName string
		localPath   string
		remotePath  string
		size        int64
	}
	var specs []fileSpec

	for _, raw := range localPaths {
		localPath, err := normalizeLocalPath(raw)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(localPath)
		if err != nil {
			return nil, err
		}
		base := filepath.Base(localPath)
		if !info.IsDir() {
			specs = append(specs, fileSpec{
				displayName: base,
				localPath:   localPath,
				remotePath:  path.Join(resolvedRemoteDir, base),
				size:        info.Size(),
			})
			continue
		}

		// Directory upload: create root dir and walk all files inside.
		remoteRoot := path.Join(resolvedRemoteDir, base)
		if err := client.MkdirAll(remoteRoot); err != nil {
			return nil, err
		}
		walkErr := filepath.WalkDir(localPath, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(localPath, p)
			if err != nil {
				return err
			}
			relSlash := filepath.ToSlash(rel)
			if d.IsDir() {
				if rel != "." {
					return client.MkdirAll(path.Join(remoteRoot, relSlash))
				}
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return err
			}
			specs = append(specs, fileSpec{
				displayName: path.Join(base, relSlash),
				localPath:   p,
				remotePath:  path.Join(remoteRoot, relSlash),
				size:        fi.Size(),
			})
			return nil
		})
		if walkErr != nil {
			return nil, walkErr
		}
	}

	if len(specs) == 0 {
		return nil, errors.New("没有可上传的文件（空目录已创建）")
	}

	tasks := make([]TransferTask, 0, len(specs))
	now := time.Now().UnixMilli()
	for _, sp := range specs {
		tasks = append(tasks, TransferTask{
			ID:           newID(),
			Direction:    TransferUpload,
			SessionID:    sessionID,
			MachineID:    m.ID,
			MachineAlias: m.Alias,
			FileName:     sp.displayName,
			SourcePath:   sp.localPath,
			TargetPath:   sp.remotePath,
			TotalBytes:   sp.size,
			Status:       TransferQueued,
			StartedAt:    now,
		})
	}
	return tm.enqueueBatch(tasks, nil, client), nil
}

func (tm *transferManager) enqueueDownload(sessionID string, m Machine, client RemoteClient, remotePaths []string, localDir string) ([]TransferTask, error) {
	resolvedLocalDir, err := normalizeLocalPath(localDir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(resolvedLocalDir, 0o755); err != nil {
		return nil, err
	}

	type fileSpec struct {
		displayName string
		remotePath  string
		localPath   string
		size        int64
		modTime     int64
	}
	var specs []fileSpec

	var walkRemote func(remoteItem, displayPrefix, dstDir string) error
	walkRemote = func(remoteItem, displayPrefix, dstDir string) error {
		st, err := client.Stat(remoteItem)
		if err != nil {
			return err
		}
		if !st.IsDir {
			display := st.Name
			if displayPrefix != "" {
				display = path.Join(displayPrefix, st.Name)
			}
			specs = append(specs, fileSpec{
				displayName: display,
				remotePath:  st.Path,
				localPath:   filepath.Join(dstDir, st.Name),
				size:        st.Size,
				modTime:     st.ModTime,
			})
			return nil
		}

		subLocal := filepath.Join(dstDir, st.Name)
		if err := os.MkdirAll(subLocal, 0o755); err != nil {
			return err
		}
		listing, err := client.List(st.Path)
		if err != nil {
			return err
		}
		nextPrefix := st.Name
		if displayPrefix != "" {
			nextPrefix = path.Join(displayPrefix, st.Name)
		}
		for _, child := range listing.Entries {
			if child.IsDir {
				if err := walkRemote(child.Path, nextPrefix, subLocal); err != nil {
					return err
				}
			} else {
				specs = append(specs, fileSpec{
					displayName: path.Join(nextPrefix, child.Name),
					remotePath:  child.Path,
					localPath:   filepath.Join(subLocal, child.Name),
					size:        child.Size,
					modTime:     child.ModTime,
				})
			}
		}
		return nil
	}

	for _, rp := range remotePaths {
		if err := walkRemote(rp, "", resolvedLocalDir); err != nil {
			return nil, err
		}
	}

	if len(specs) == 0 {
		return nil, errors.New("没有可下载的文件（空目录已创建）")
	}

	tasks := make([]TransferTask, 0, len(specs))
	modTimes := make([]int64, 0, len(specs))
	now := time.Now().UnixMilli()
	for _, sp := range specs {
		tasks = append(tasks, TransferTask{
			ID:           newID(),
			Direction:    TransferDownload,
			SessionID:    sessionID,
			MachineID:    m.ID,
			MachineAlias: m.Alias,
			FileName:     sp.displayName,
			SourcePath:   sp.remotePath,
			TargetPath:   sp.localPath,
			TotalBytes:   sp.size,
			Status:       TransferQueued,
			StartedAt:    now,
		})
		modTimes = append(modTimes, sp.modTime)
	}
	return tm.enqueueBatch(tasks, modTimes, client), nil
}

func (tm *transferManager) enqueueBatch(tasks []TransferTask, modTimes []int64, client RemoteClient) []TransferTask {
	if len(tasks) == 0 {
		return nil
	}
	tm.mu.Lock()
	// Prepend newest batch at top (matching previous single-prepend order: last task at index 0).
	nextOrder := make([]string, 0, len(tasks)+len(tm.order))
	for i := len(tasks) - 1; i >= 0; i-- {
		nextOrder = append(nextOrder, tasks[i].ID)
	}
	nextOrder = append(nextOrder, tm.order...)
	tm.order = nextOrder

	for i := range tasks {
		ctx, cancel := context.WithCancel(context.Background())
		var mt int64
		if i < len(modTimes) {
			mt = modTimes[i]
		}
		job := &transferJob{
			task:    tasks[i],
			modTime: mt,
			ctx:     ctx,
			cancel:  cancel,
			client:  client,
		}
		tm.jobs[tasks[i].ID] = job
		tm.queue = append(tm.queue, job)
	}
	tm.cond.Broadcast()
	tm.mu.Unlock()

	for _, t := range tasks {
		tm.emit(t)
	}
	return tasks
}

func (tm *transferManager) runJob(job *transferJob) {
	tm.mu.Lock()
	ctx := job.ctx
	if ctx == nil || ctx.Err() != nil || job.task.Status != TransferQueued {
		alreadyDone := job.task.Status != TransferQueued
		tm.mu.Unlock()
		if !alreadyDone {
			tm.finish(job, TransferCanceled, 0, nil)
		}
		return
	}
	job.task.Status = TransferRunning
	job.task.StartedAt = time.Now().UnixMilli()
	snap := job.task
	client := job.client
	tm.mu.Unlock()
	tm.emit(snap)

	if client == nil {
		tm.finish(job, TransferFailed, 0, errors.New("连接已关闭"))
		return
	}

	tracker := newSpeedTracker(snap.TotalBytes, func(transferred int64, speed float64, percent float64) {
		tm.mu.Lock()
		if job.task.Status != TransferRunning || tm.jobs[job.task.ID] != job {
			tm.mu.Unlock()
			return
		}
		job.task.Transferred = transferred
		job.task.SpeedBps = speed
		job.task.Percent = percent
		cur := job.task
		tm.mu.Unlock()
		tm.emit(cur)
	})

	var err error
	var finalBytes int64
	switch snap.Direction {
	case TransferUpload:
		finalBytes, err = tm.execUpload(ctx, snap, client, tracker)
	case TransferDownload:
		finalBytes, err = tm.execDownload(ctx, snap, job.modTime, client, tracker)
	}

	if errors.Is(err, context.Canceled) || ctx.Err() != nil {
		tm.finish(job, TransferCanceled, finalBytes, nil)
		return
	}
	if err != nil {
		tm.finish(job, TransferFailed, finalBytes, err)
		return
	}
	tm.finish(job, TransferCompleted, finalBytes, nil)
}

func (tm *transferManager) execUpload(ctx context.Context, task TransferTask, client RemoteClient, tracker *speedTracker) (int64, error) {
	f, err := os.Open(task.SourcePath)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	pr := &countingReader{
		ctx:     ctx,
		r:       f,
		tracker: tracker,
	}
	if err := client.Upload(ctx, task.TargetPath, pr); err != nil {
		return pr.total, err
	}
	return pr.total, nil
}

func (tm *transferManager) execDownload(ctx context.Context, task TransferTask, modTime int64, client RemoteClient, tracker *speedTracker) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(task.TargetPath), 0o755); err != nil {
		return 0, err
	}
	tmpPath := task.TargetPath + ".ginkgo.part"
	f, err := os.Create(tmpPath)
	if err != nil {
		return 0, err
	}

	var written int64
	copiedFromCache := false
	if tm.lookupPreviewCache != nil {
		if cachedPath, ok := tm.lookupPreviewCache(task.MachineID, task.SourcePath, task.TotalBytes, modTime); ok {
			if src, openErr := os.Open(cachedPath); openErr == nil {
				cr := &countingReader{ctx: ctx, r: src, tracker: tracker}
				written, err = io.Copy(f, cr)
				_ = src.Close()
				copiedFromCache = true
			}
		}
	}
	if !copiedFromCache {
		written, err = client.Download(ctx, task.SourcePath, f, func(n int64) {
			tracker.Update(n)
		})
	}
	closeErr := f.Close()
	if err != nil {
		_ = os.Remove(tmpPath)
		return written, err
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return written, closeErr
	}
	if err := os.Rename(tmpPath, task.TargetPath); err != nil {
		_ = os.Remove(tmpPath)
		return written, err
	}
	return written, nil
}

func (tm *transferManager) finish(job *transferJob, status TransferStatus, bytes int64, err error) {
	tm.mu.Lock()
	alreadyCanceled := job.task.Status == TransferCanceled
	if alreadyCanceled {
		status = TransferCanceled
		err = nil
	}
	job.task.Status = status
	job.task.SpeedBps = 0
	if job.task.FinishedAt == 0 {
		job.task.FinishedAt = time.Now().UnixMilli()
	}
	if bytes > job.task.Transferred {
		job.task.Transferred = bytes
	}
	if status == TransferCompleted {
		if job.task.TotalBytes == 0 && job.task.Transferred > 0 {
			job.task.TotalBytes = job.task.Transferred
		}
		if job.task.TotalBytes > 0 {
			job.task.Transferred = job.task.TotalBytes
		}
		job.task.Percent = 100
		job.task.Error = ""
	} else if err != nil {
		job.task.Error = err.Error()
	}
	// Release network client & context references immediately once done.
	job.client = nil
	job.ctx = nil
	stillTracked := tm.jobs[job.task.ID] == job
	snap := job.task
	tm.mu.Unlock()

	if stillTracked {
		tm.emit(snap)
	}
}

func (tm *transferManager) cancel(taskID string) error {
	tm.mu.Lock()
	job, ok := tm.jobs[taskID]
	if !ok {
		tm.mu.Unlock()
		return errors.New("未找到传输任务")
	}
	wasActive := job.task.Status == TransferQueued || job.task.Status == TransferRunning
	cancelFn := job.cancel
	var snap TransferTask
	if wasActive {
		job.task.Status = TransferCanceled
		job.task.SpeedBps = 0
		job.task.FinishedAt = time.Now().UnixMilli()
		job.task.Error = ""
		snap = job.task
	}
	tm.mu.Unlock()

	if cancelFn != nil {
		cancelFn()
	}
	if wasActive {
		tm.emit(snap)
	}
	return nil
}

func (tm *transferManager) remove(taskID string) []TransferTask {
	tm.mu.Lock()
	if j, ok := tm.jobs[taskID]; ok {
		if j.task.Status != TransferRunning && j.task.Status != TransferQueued {
			delete(tm.jobs, taskID)
			nextOrder := make([]string, 0, len(tm.order))
			for _, id := range tm.order {
				if id != taskID {
					nextOrder = append(nextOrder, id)
				}
			}
			tm.order = nextOrder
		}
	}
	out := make([]TransferTask, 0, len(tm.order))
	for _, id := range tm.order {
		if j, ok := tm.jobs[id]; ok {
			out = append(out, j.task)
		}
	}
	tm.mu.Unlock()
	return out
}

func (tm *transferManager) clearFinished() []TransferTask {
	tm.mu.Lock()
	nextOrder := make([]string, 0, len(tm.order))
	for _, id := range tm.order {
		j, ok := tm.jobs[id]
		if !ok {
			continue
		}
		if j.task.Status == TransferQueued || j.task.Status == TransferRunning {
			nextOrder = append(nextOrder, id)
		} else {
			delete(tm.jobs, id)
		}
	}
	tm.order = nextOrder
	out := make([]TransferTask, 0, len(tm.order))
	for _, id := range tm.order {
		out = append(out, tm.jobs[id].task)
	}
	tm.mu.Unlock()
	return out
}

func (tm *transferManager) cancelAll() {
	tm.mu.Lock()
	tm.closed = true
	tm.queue = nil
	cancels := make([]context.CancelFunc, 0, len(tm.jobs))
	for _, j := range tm.jobs {
		if j.cancel != nil {
			cancels = append(cancels, j.cancel)
		}
		j.client = nil
		j.ctx = nil
	}
	tm.cond.Broadcast()
	tm.mu.Unlock()
	for _, c := range cancels {
		c()
	}
}

func (tm *transferManager) emit(t TransferTask) {
	if tm.onEvent != nil {
		tm.onEvent(t)
	}
}

type speedTracker struct {
	totalBytes int64
	startedAt  time.Time
	lastEmit   time.Time
	lastSample time.Time
	lastBytes  int64
	emaSpeed   float64
	onUpdate   func(transferred int64, speedBps float64, percent float64)
}

func newSpeedTracker(totalBytes int64, onUpdate func(int64, float64, float64)) *speedTracker {
	now := time.Now()
	return &speedTracker{
		totalBytes: totalBytes,
		startedAt:  now,
		lastSample: now,
		onUpdate:   onUpdate,
	}
}

func (st *speedTracker) Update(transferred int64) {
	now := time.Now()
	dt := now.Sub(st.lastEmit)
	if !st.lastEmit.IsZero() && dt < 90*time.Millisecond && transferred < st.totalBytes {
		return
	}

	sampleDt := now.Sub(st.lastSample).Seconds()
	if sampleDt >= 0.08 {
		inst := float64(transferred-st.lastBytes) / sampleDt
		if st.emaSpeed == 0 {
			st.emaSpeed = inst
		} else {
			st.emaSpeed = 0.45*inst + 0.55*st.emaSpeed
		}
		st.lastSample = now
		st.lastBytes = transferred
	} else if st.emaSpeed == 0 {
		elapsed := now.Sub(st.startedAt).Seconds()
		if elapsed > 0.01 {
			st.emaSpeed = float64(transferred) / elapsed
		}
	}

	percent := 0.0
	if st.totalBytes > 0 {
		percent = float64(transferred) * 100 / float64(st.totalBytes)
		if percent > 100 {
			percent = 100
		}
	}

	st.lastEmit = now
	if st.onUpdate != nil {
		st.onUpdate(transferred, st.emaSpeed, percent)
	}
}

type countingReader struct {
	ctx     context.Context
	r       io.Reader
	total   int64
	tracker *speedTracker
}

func (cr *countingReader) Read(p []byte) (int, error) {
	if err := cr.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := cr.r.Read(p)
	if n > 0 {
		cr.total += int64(n)
		cr.tracker.Update(cr.total)
	}
	return n, err
}
