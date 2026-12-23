package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const browserUserAgent = "Mozilla/5.0 (Macintosh; Apple Silicon Mac OS X) AppleWebKit/537.36"

var errInvalidResponse = errors.New("invalid response")

type httpStatusError struct {
	code int
}

func (e httpStatusError) Error() string {
	return "http status " + strconv.Itoa(e.code)
}

type providerResult struct {
	provider            string
	requestID           string
	status              string
	elapsedMilliseconds int64
	candidates          []Candidate
}

// providerWorker owns exactly one goroutine and one replaceable pending slot.
// A blocking DNS or connect call may run past the request deadline, but it can
// only occupy this worker; it never blocks the helper loop, heartbeats, or the
// other provider, and it cannot build an unbounded backlog.
type providerWorker struct {
	name    string
	done    chan<- providerResult
	fetch   func(context.Context, *Request) providerResult
	mu      sync.Mutex
	pending *Request
	wake    chan struct{}
}

func newProviderWorker(
	name string,
	done chan<- providerResult,
	fetch func(context.Context, *Request) providerResult,
) *providerWorker {
	return &providerWorker{
		name:  name,
		done:  done,
		fetch: fetch,
		wake:  make(chan struct{}, 1),
	}
}

func (w *providerWorker) submit(request *Request) {
	w.mu.Lock()
	w.pending = request
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *providerWorker) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.wake:
		}

		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			w.mu.Lock()
			request := w.pending
			w.pending = nil
			w.mu.Unlock()
			if request == nil {
				break
			}
			if !time.Now().Before(request.Deadline) {
				continue
			}

			callCtx, cancel := context.WithTimeout(ctx, time.Until(request.Deadline))
			result := w.fetch(callCtx, request)
			cancel()
			result.provider = w.name
			result.requestID = request.ID

			select {
			case w.done <- result:
			case <-ctx.Done():
				return
			}
		}
	}
}

func (s *Service) doRequest(request *http.Request) ([]byte, error) {
	response, err := s.httpClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
		return nil, httpStatusError{code: response.StatusCode}
	}
	return io.ReadAll(io.LimitReader(response.Body, 4<<20))
}

func configureHeaders(request *http.Request) {
	request.Header.Set("User-Agent", browserUserAgent)
	request.Header.Set("Accept", "*/*")
}

func statusForError(err error) string {
	if err == nil {
		return "ok"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var networkError interface{ Timeout() bool }
	if errors.As(err, &networkError) && networkError.Timeout() {
		return "timeout"
	}
	var statusError httpStatusError
	if errors.As(err, &statusError) {
		return "http_" + strconv.Itoa(statusError.code)
	}
	if errors.Is(err, errInvalidResponse) {
		return "invalid_response"
	}
	return "error"
}
