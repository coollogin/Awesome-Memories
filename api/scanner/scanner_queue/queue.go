package scanner_queue

import (
	"context"
	stderrors "errors"
	"log"
	"sync"

	"github.com/photoview/photoview/api/graphql/models"
	"github.com/photoview/photoview/api/scanner"
	"github.com/photoview/photoview/api/scanner/face_detection"
	"github.com/photoview/photoview/api/scanner/scanner_cache"
	"github.com/photoview/photoview/api/scanner/scanner_task"
	"github.com/photoview/photoview/api/scanner/scanner_utils"
	"github.com/pkg/errors"
	"gorm.io/gorm"
)

// ScannerJob describes a job on the queue to be run by the scanner over a single album
type ScannerJob struct {
	ctx scanner_task.TaskContext
	// album *models.Album
	// cache *scanner_cache.AlbumScannerCache
	faceRecognitionAlbumID int
	progress               *scanner_task.ScanProgress
}

func NewScannerJob(ctx scanner_task.TaskContext) ScannerJob {
	progress := scanner_task.NewScanProgress()
	ctx = scanner_task.WithScanProgress(ctx, progress)
	return ScannerJob{
		ctx:      ctx,
		progress: progress,
	}
}

func newFaceRecognitionJob(albumID int) ScannerJob {
	return ScannerJob{faceRecognitionAlbumID: albumID}
}

func (job *ScannerJob) isFaceRecognitionJob() bool {
	return job.faceRecognitionAlbumID > 0
}

func (job *ScannerJob) albumID() int {
	if job.isFaceRecognitionJob() {
		return job.faceRecognitionAlbumID
	}
	if job.ctx.Context == nil {
		return 0
	}
	return job.ctx.GetAlbum().ID
}

func (job *ScannerJob) Run(db *gorm.DB) {
	if job.isFaceRecognitionJob() {
		if err := face_detection.ReconcileAlbumFaceRecognition(db, job.faceRecognitionAlbumID); err != nil {
			scanner_utils.ScannerError(nil, "Failed to reconcile face recognition for album (%d): %v", job.faceRecognitionAlbumID, err)
		}
		return
	}

	err := scanner.ScanAlbum(job.ctx)
	if err != nil {
		scanner_utils.ScannerError(nil, "Failed to scan album: %v", err)
	}
}

type ScannerQueueSettings struct {
	max_concurrent_tasks int
}

type ScannerQueue struct {
	mutex       sync.Mutex
	idle_chan   chan bool
	in_progress []ScannerJob
	up_next     []ScannerJob
	db          *gorm.DB
	settings    ScannerQueueSettings
	close_chan  *chan bool
	running     bool
	paused      bool
	completed   int
}

type ScannerQueueStatus struct {
	Active         bool
	InProgress     int
	Waiting        int
	Completed      int
	Total          int
	FilePhase      string
	FilesCompleted int
	FilesTotal     int
}

var ErrScannerPaused = stderrors.New("scanner queue is paused for database restore")

var global_scanner_queue ScannerQueue

func InitializeScannerQueue(db *gorm.DB) error {

	var concurrentWorkers int
	{
		site_info, err := models.GetSiteInfo(db)
		if err != nil {
			return errors.Wrap(err, "get current workers from database")
		}
		concurrentWorkers = site_info.ConcurrentWorkers
	}

	log.Printf("Initializing scanner queue with %d workers", concurrentWorkers)

	global_scanner_queue = ScannerQueue{
		idle_chan:   make(chan bool, 1),
		in_progress: make([]ScannerJob, 0),
		up_next:     make([]ScannerJob, 0),
		db:          db,
		settings:    ScannerQueueSettings{max_concurrent_tasks: concurrentWorkers},
		close_chan:  nil,
		running:     true,
	}

	go global_scanner_queue.startBackgroundWorker()

	return nil
}

func CloseScannerQueue() {
	global_scanner_queue.CloseBackgroundWorker()
}

func ChangeScannerConcurrentWorkers(newMaxWorkers int) {
	global_scanner_queue.mutex.Lock()
	defer global_scanner_queue.mutex.Unlock()

	log.Printf("Scanner max concurrent workers changed to: %d", newMaxWorkers)
	global_scanner_queue.settings.max_concurrent_tasks = newMaxWorkers
}

func PauseScannerQueue() bool {
	global_scanner_queue.mutex.Lock()
	defer global_scanner_queue.mutex.Unlock()

	if len(global_scanner_queue.in_progress) > 0 {
		return false
	}
	global_scanner_queue.paused = true
	return true
}

func ResumeScannerQueue() {
	global_scanner_queue.mutex.Lock()
	global_scanner_queue.paused = false
	global_scanner_queue.mutex.Unlock()
	global_scanner_queue.notify()
}

func ClearScannerQueueUpNext() {
	global_scanner_queue.mutex.Lock()
	global_scanner_queue.up_next = nil
	if len(global_scanner_queue.in_progress) == 0 {
		global_scanner_queue.completed = 0
	}
	global_scanner_queue.mutex.Unlock()
}

func (queue *ScannerQueue) activeFileProgressLocked() (string, int, int) {
	for _, job := range queue.in_progress {
		if job.isFaceRecognitionJob() || job.progress == nil {
			continue
		}

		snapshot := job.progress.Snapshot()
		if snapshot.Total > 0 {
			return snapshot.Phase, snapshot.Completed, snapshot.Total
		}
	}

	return "", 0, 0
}

func (queue *ScannerQueue) statusLocked() ScannerQueueStatus {
	inProgress := len(queue.in_progress)
	waiting := len(queue.up_next)
	completed := queue.completed
	filePhase, filesCompleted, filesTotal := queue.activeFileProgressLocked()
	return ScannerQueueStatus{
		Active:         inProgress+waiting > 0,
		InProgress:     inProgress,
		Waiting:        waiting,
		Completed:      completed,
		Total:          completed + inProgress + waiting,
		FilePhase:      filePhase,
		FilesCompleted: filesCompleted,
		FilesTotal:     filesTotal,
	}
}

func (queue *ScannerQueue) status() ScannerQueueStatus {
	queue.mutex.Lock()
	defer queue.mutex.Unlock()
	return queue.statusLocked()
}

func GetScannerQueueStatus() ScannerQueueStatus {
	return global_scanner_queue.status()
}

func (queue *ScannerQueue) completeJob(job ScannerJob) {
	for i, x := range queue.in_progress {
		if x == job {
			queue.in_progress[i] = queue.in_progress[len(queue.in_progress)-1]
			queue.in_progress = queue.in_progress[0 : len(queue.in_progress)-1]
			queue.completed++
			return
		}
	}
}

func (queue *ScannerQueue) startBackgroundWorker() {

	for {
		log.Println("Queue waiting")
		<-queue.idle_chan

		queue.mutex.Lock()
		shouldStop := queue.close_chan != nil && len(queue.in_progress) == 0 && (queue.paused || len(queue.up_next) == 0)
		queue.running = false
		queue.mutex.Unlock()

		if shouldStop {
			*queue.close_chan <- true
			break
		}

		queue.processQueue()
	}

	log.Println("Scanner background worker stopped")
}

func (queue *ScannerQueue) CloseBackgroundWorker() {
	queue.mutex.Lock()
	closeChan := make(chan bool)
	queue.close_chan = &closeChan
	queue.mutex.Unlock()

	queue.notify()

	log.Println("Waiting for scanner background worker to finish all jobs...")
	<-closeChan
}

func (queue *ScannerQueue) processQueue() {
	log.Println("Queue waiting for lock")
	queue.mutex.Lock()
	if queue.paused {
		queue.mutex.Unlock()
		return
	}
	maxJobs := queue.settings.max_concurrent_tasks
	log.Printf("Queue running: in_progress: %d, max_tasks: %d, queue_len: %d\n", len(queue.in_progress), maxJobs, len(queue.up_next))

	for len(queue.in_progress) < maxJobs && len(queue.up_next) > 0 {
		log.Println("Queue starting job")
		nextJob := queue.up_next[0]
		queue.up_next = queue.up_next[1:]
		queue.in_progress = append(queue.in_progress, nextJob)
		jobNum := len(queue.in_progress)

		go func() {
			log.Printf("Starting job %d/%d\n", jobNum, maxJobs)
			nextJob.Run(queue.db)
			log.Printf("Finished job %d/%d\n", jobNum, maxJobs)

			// Delete finished job from queue
			queue.mutex.Lock()
			queue.completeJob(nextJob)
			queue.mutex.Unlock()

			queue.notify()
		}()
	}

	queue.mutex.Unlock()
}

// Notifies the queue that the jobs has changed
func (queue *ScannerQueue) notify() bool {
	select {
	case queue.idle_chan <- true:
		return true
	default:
		return false
	}
}

func AddAllToQueue() error {

	var users []*models.User
	result := global_scanner_queue.db.Find(&users)
	if result.Error != nil {
		return errors.Wrap(result.Error, "get all users from database")
	}

	for _, user := range users {
		if err := AddUserToQueue(user); err != nil {
			return errors.Wrapf(err, "failed to add user for scanning (%d)", user.ID)
		}
	}

	return nil
}

// AddUserToQueue finds all root albums owned by the given user and adds them to the scanner queue.
// Function does not block.
func AddUserToQueue(user *models.User) error {
	albumCache := scanner_cache.MakeAlbumCache()
	albums, album_errors := scanner.FindAlbumsForUser(global_scanner_queue.db, user, albumCache)

	global_scanner_queue.mutex.Lock()
	for _, album := range albums {
		job := NewScannerJob(scanner_task.NewTaskContext(context.Background(), global_scanner_queue.db, album, albumCache))
		err := global_scanner_queue.addJob(&job)
		if err != nil {
			log.Printf("Failed to queue album (%d) for scanning: %v", album.ID, err)
		}
	}
	global_scanner_queue.mutex.Unlock()

	wrappedErrors := make([]error, len(album_errors))
	for i, err := range album_errors {
		wrappedErrors[i] = errors.Wrapf(err, "find albums for user (user_id: %d)", user.ID)
	}

	return stderrors.Join(wrappedErrors...)
}

// Queue should be locked prior to calling this function
func (queue *ScannerQueue) addJob(job *ScannerJob) error {
	if queue.paused {
		return ErrScannerPaused
	}
	if exists, err := queue.jobOnQueue(job); exists || err != nil {
		return err
	}
	if len(queue.in_progress) == 0 && len(queue.up_next) == 0 {
		queue.completed = 0
	}
	queue.up_next = append(queue.up_next, *job)
	queue.notify()

	return nil
}

// AddFaceRecognitionJob schedules background reconciliation of faces with the
// effective face recognition settings of an album subtree.
func AddFaceRecognitionJob(albumID int) error {
	if albumID <= 0 {
		return errors.New("invalid album id")
	}

	global_scanner_queue.mutex.Lock()
	defer global_scanner_queue.mutex.Unlock()

	if global_scanner_queue.db == nil {
		return nil
	}

	return global_scanner_queue.addJob(&ScannerJob{faceRecognitionAlbumID: albumID})
}

// Queue should be locked prior to calling this function
func (queue *ScannerQueue) jobOnQueue(job *ScannerJob) (bool, error) {

	scannerJobs := append(queue.in_progress, queue.up_next...)

	for _, scannerJob := range scannerJobs {
		if scannerJob.isFaceRecognitionJob() == job.isFaceRecognitionJob() && scannerJob.albumID() == job.albumID() {
			return true, nil
		}
	}

	return false, nil
}
