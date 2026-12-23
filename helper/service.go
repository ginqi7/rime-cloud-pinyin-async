package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	requestFileName   = "cloud_pinyin_async.request"
	responseFileName  = "cloud_pinyin_async.response"
	heartbeatFileName = "cloud_pinyin_async.heartbeat"
	logFileName       = "cloud_pinyin_async.log"
	lockFileName      = "cloud_pinyin_async.lock"
	responseMagic     = "RIME_CLOUD_V1"

	defaultLoopInterval = 20 * time.Millisecond
	heartbeatInterval   = 2 * time.Second

	defaultSogouEndpoint  = "https://shouji.sogou.com/web_ime/mobile.php?durtot=0&h=000000000000000&r=store_mf_wandoujia&v=3.7"
	defaultGoogleEndpoint = "https://inputtools.google.com/request"
)

type activeRequest struct {
	request            Request
	merged             []Candidate
	indexByText        map[string]int
	sogouStatus        string
	googleStatus       string
	sogouMilliseconds  int64
	googleMilliseconds int64
	revision           int
	previousSignature  string
	closed             bool
}

type Service struct {
	requestPath   string
	responsePath  string
	heartbeatPath string
	logPath       string
	lockPath      string

	sogouEndpoint  string
	googleEndpoint string
	loopInterval   time.Duration
	httpClient     *http.Client
	completions    chan providerResult

	now func() time.Time
}

func newService(directory string) (*Service, error) {
	info, err := os.Stat(directory)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("not a directory: %s", directory)
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 4
	transport.IdleConnTimeout = 30 * time.Second

	return &Service{
		requestPath:    filepath.Join(directory, requestFileName),
		responsePath:   filepath.Join(directory, responseFileName),
		heartbeatPath:  filepath.Join(directory, heartbeatFileName),
		logPath:        filepath.Join(directory, logFileName),
		lockPath:       filepath.Join(directory, lockFileName),
		sogouEndpoint:  defaultSogouEndpoint,
		googleEndpoint: defaultGoogleEndpoint,
		loopInterval:   defaultLoopInterval,
		httpClient:     &http.Client{Transport: transport},
		completions:    make(chan providerResult, 8),
		now:            time.Now,
	}, nil
}

func (s *Service) run(ctx context.Context) error {
	lock, acquired, err := acquireInstanceLock(s.lockPath)
	if err != nil {
		return err
	}
	if !acquired {
		return nil
	}
	defer lock.release()

	s.logf("helper started pid=%d", os.Getpid())

	workerCtx, stopWorkers := context.WithCancel(ctx)
	defer stopWorkers()

	sogouWorker := newProviderWorker("sogou", s.completions, s.fetchSogou)
	googleWorker := newProviderWorker("google", s.completions, s.fetchGoogle)
	go sogouWorker.run(workerCtx)
	go googleWorker.run(workerCtx)

	var (
		observedID    string
		pending       *Request
		active        *activeRequest
		nextHeartbeat time.Time
	)

	for {
		now := s.now()
		if !now.Before(nextHeartbeat) {
			s.writeHeartbeat(now)
			nextHeartbeat = now.Add(heartbeatInterval)
		}

		if request, ok := s.readRequest(); ok && request.ID != observedID {
			observedID = request.ID
			pending = request
			active = nil
			if request.QueryInput == "" {
				s.truncateResponse()
				pending = nil
			}
		}

		if pending != nil {
			due := pending.ModifiedAt.Add(time.Duration(pending.DelayMS) * time.Millisecond)
			if !now.Before(due) {
				request := *pending
				pending = nil
				started := s.now()
				request.Deadline = started.Add(time.Duration(request.TimeoutMS) * time.Millisecond)
				active = &activeRequest{
					request:            request,
					indexByText:        make(map[string]int),
					sogouStatus:        "pending",
					googleStatus:       "pending",
					sogouMilliseconds:  -1,
					googleMilliseconds: -1,
				}
				s.logf("query begin id=%s length=%d", request.ID, len(request.QueryInput))
				sogouWorker.submit(&request)
				googleWorker.submit(&request)
			}
		}

		s.drainCompletions(active)

		if active != nil && !active.closed && !s.now().Before(active.request.Deadline) {
			s.expireActive(active)
		}

		select {
		case <-ctx.Done():
			return nil
		case <-time.After(s.loopInterval):
		}
	}
}

func (s *Service) drainCompletions(active *activeRequest) {
	for {
		select {
		case result := <-s.completions:
			s.handleCompletion(active, result)
		default:
			return
		}
	}
}

func (s *Service) handleCompletion(active *activeRequest, result providerResult) {
	if active == nil || active.closed || result.requestID != active.request.ID {
		s.logf("provider stale id=%s provider=%s", result.requestID, result.provider)
		return
	}
	// The deadline is a hard cutoff: a result that lands at or after it never
	// participates, even if the worker could only return after its context
	// expired.
	if !s.now().Before(active.request.Deadline) {
		s.expireActive(active)
		s.logf("provider stale id=%s provider=%s", result.requestID, result.provider)
		return
	}

	switch result.provider {
	case "sogou":
		active.sogouStatus = result.status
		active.sogouMilliseconds = result.elapsedMilliseconds
	case "google":
		active.googleStatus = result.status
		active.googleMilliseconds = result.elapsedMilliseconds
	}

	mergeCandidates(&active.merged, active.indexByText, result.candidates, active.request.MaxCandidates)

	if len(active.merged) > 0 && !s.publishActive(active) {
		active.closed = true
		return
	}

	if active.sogouStatus != "pending" && active.googleStatus != "pending" {
		if len(active.merged) == 0 {
			s.logf(
				"query empty id=%s sogou=%s google=%s",
				active.request.ID, active.sogouStatus, active.googleStatus,
			)
		}
		active.closed = true
	}
}

func (s *Service) publishActive(active *activeRequest) bool {
	latest, ok := s.readRequest()
	if !ok || latest.ID != active.request.ID {
		s.logf("query stale id=%s, result discarded", active.request.ID)
		return false
	}

	signature := candidateSignature(active.merged)
	if signature == active.previousSignature {
		return true
	}
	active.previousSignature = signature
	active.revision++

	if err := s.writeResponse(active); err != nil {
		s.logf("write response failed: %v", err)
	}
	s.logf(
		"query publish id=%s rev=%d count=%d sogou=%s/%dms google=%s/%dms",
		active.request.ID, active.revision, len(active.merged),
		active.sogouStatus, active.sogouMilliseconds,
		active.googleStatus, active.googleMilliseconds,
	)
	return true
}

func (s *Service) expireActive(active *activeRequest) {
	if active.sogouStatus == "pending" {
		active.sogouStatus = "deadline"
		active.sogouMilliseconds = int64(active.request.TimeoutMS)
	}
	if active.googleStatus == "pending" {
		active.googleStatus = "deadline"
		active.googleMilliseconds = int64(active.request.TimeoutMS)
	}
	s.logf(
		"query deadline id=%s sogou=%s google=%s count=%d",
		active.request.ID, active.sogouStatus, active.googleStatus, len(active.merged),
	)
	active.closed = true
}

func (s *Service) truncateResponse() {
	if err := writeFileAtomic(s.responsePath, []byte{}, 0o644); err != nil {
		s.logf("truncate response failed: %v", err)
	}
}

func (s *Service) writeHeartbeat(now time.Time) {
	value := strconv.FormatInt(now.Unix(), 10)
	_ = writeFileAtomic(s.heartbeatPath, []byte(value), 0o644)
}

func (s *Service) logf(format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	line := s.now().UTC().Format(time.RFC3339) + " " + message + "\n"
	file, err := os.OpenFile(s.logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = file.WriteString(line)
	file.Close()
}

func writeFileAtomic(target string, data []byte, perm os.FileMode) error {
	directory := filepath.Dir(target)
	temporary, err := os.CreateTemp(directory, ".cloud_pinyin_async_tmp_")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	cleanup := true
	defer func() {
		if cleanup {
			os.Remove(temporaryPath)
		}
	}()

	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Chmod(perm); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, target); err != nil {
		return err
	}
	cleanup = false
	return nil
}

var statusSanitizer = strings.NewReplacer("\t", "_", "\r", "_", "\n", "_")

func sanitizeStatus(value string) string {
	return statusSanitizer.Replace(value)
}
