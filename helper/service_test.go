package main

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func timeForTest() time.Time {
	return time.Date(2025, 12, 23, 20, 0, 0, 0, time.UTC)
}

type testResponse struct {
	id            string
	contextInput  string
	queryInput    string
	revision      int
	sogouMS       int
	googleMS      int
	sogouStatus   string
	googleStatus  string
	sourcesByText map[string]string
	pinyinByText  map[string]string
}

func readTestResponse(path string) (*testResponse, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil, false
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	header := strings.Split(lines[0], "\t")
	if len(header) < 9 || header[0] != responseMagic {
		return nil, false
	}

	response := &testResponse{
		id:            header[1],
		contextInput:  header[2],
		queryInput:    header[3],
		sogouStatus:   header[7],
		googleStatus:  header[8],
		sourcesByText: make(map[string]string),
		pinyinByText:  make(map[string]string),
	}
	response.revision, _ = strconv.Atoi(header[4])
	response.sogouMS, _ = strconv.Atoi(header[5])
	response.googleMS, _ = strconv.Atoi(header[6])

	for _, line := range lines[1:] {
		fields := strings.Split(line, "\t")
		if len(fields) < 4 || fields[0] != "C" {
			continue
		}
		textBytes, err := base64.StdEncoding.DecodeString(fields[1])
		if err != nil {
			continue
		}
		pinyinBytes, _ := base64.StdEncoding.DecodeString(fields[2])
		text := string(textBytes)
		response.sourcesByText[text] = fields[3]
		response.pinyinByText[text] = string(pinyinBytes)
	}
	return response, true
}

func waitFor(t *testing.T, timeout time.Duration, condition func() bool, message string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(message)
}

func startTestService(t *testing.T, service *Service) {
	t.Helper()
	service.loopInterval = 5 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- service.run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("service.run: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Error("service did not stop")
		}
	})
}

func TestServiceEndToEnd(t *testing.T) {
	directory := t.TempDir()

	expectedPayload, err := buildSogouPayload("xian")
	if err != nil {
		t.Fatal(err)
	}

	sogou := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("sogou method = %s, want POST", r.Method)
		}
		if contentType := r.Header.Get("Content-Type"); contentType != "application/x-www-form-urlencoded" {
			t.Errorf("sogou content type = %q", contentType)
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != string(expectedPayload) {
			t.Errorf("sogou payload = %v, want %v", body, expectedPayload)
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(buildSogouTestResponse([]string{"先", "仙"}))
	}))
	t.Cleanup(sogou.Close)

	google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("text") != "xian" || query.Get("itc") != "zh-t-i0-pinyin" ||
			query.Get("num") != "5" {
			t.Errorf("google query = %v", query)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `["SUCCESS",[["xian",["先","线"],{},`+
			`{"annotation":["xian","xian"],"matched_length":[4,4]}]]]`)
	}))
	t.Cleanup(google.Close)

	service, err := newService(directory)
	if err != nil {
		t.Fatal(err)
	}
	service.sogouEndpoint = sogou.URL
	service.googleEndpoint = google.URL + "/request"
	startTestService(t, service)

	if err := os.WriteFile(
		service.requestPath,
		[]byte("req-1\txian\txian\t100\t1200\t5\t5\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	var response *testResponse
	waitFor(t, 5*time.Second, func() bool {
		parsed, ok := readTestResponse(service.responsePath)
		if ok && parsed.id == "req-1" && parsed.revision >= 2 {
			response = parsed
			return true
		}
		return false
	}, "response did not reach revision 2")

	if response.contextInput != "xian" || response.queryInput != "xian" {
		t.Fatalf("response inputs = %+v", response)
	}
	if response.revision != 2 {
		t.Fatalf("revision = %d, want 2", response.revision)
	}
	if response.sogouStatus != "ok" || response.googleStatus != "ok" {
		t.Fatalf("statuses = sogou:%s google:%s", response.sogouStatus, response.googleStatus)
	}

	expectedSources := map[string]string{"先": "SG+GG", "仙": "SG", "线": "GG"}
	if len(response.sourcesByText) != len(expectedSources) {
		t.Fatalf("candidate sources = %v", response.sourcesByText)
	}
	for text, source := range expectedSources {
		if response.sourcesByText[text] != source {
			t.Fatalf("source for %q = %q, want %q", text, response.sourcesByText[text], source)
		}
		if response.pinyinByText[text] != "xian" {
			t.Fatalf("pinyin for %q = %q, want xian", text, response.pinyinByText[text])
		}
	}

	heartbeat, err := os.ReadFile(service.heartbeatPath)
	if err != nil {
		t.Fatalf("read heartbeat: %v", err)
	}
	seconds, err := strconv.ParseInt(string(heartbeat), 10, 64)
	if err != nil {
		t.Fatalf("heartbeat = %q: %v", heartbeat, err)
	}
	if difference := time.Now().Unix() - seconds; difference < -2 || difference > 6 {
		t.Fatalf("heartbeat timestamp is stale: %d", seconds)
	}

	logData, err := os.ReadFile(service.logPath)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	logText := string(logData)
	if !strings.Contains(logText, "helper started") {
		t.Fatalf("log missing start entry: %s", logText)
	}
	if !strings.Contains(logText, "query publish id=req-1 rev=2") {
		t.Fatalf("log missing publish entry: %s", logText)
	}
	if strings.Contains(logText, "xian") {
		t.Fatalf("log leaked the full query input: %s", logText)
	}

	if err := os.WriteFile(
		service.requestPath,
		[]byte("req-2\txian\t\t100\t1200\t5\t5\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, func() bool {
		data, err := os.ReadFile(service.responsePath)
		return err == nil && len(data) == 0
	}, "empty query did not truncate the response")
}

func TestServiceSingleInstance(t *testing.T) {
	directory := t.TempDir()
	primary, err := newService(directory)
	if err != nil {
		t.Fatal(err)
	}
	startTestService(t, primary)

	waitFor(t, 2*time.Second, func() bool {
		_, err := os.Stat(primary.heartbeatPath)
		return err == nil
	}, "primary helper did not start")

	duplicate, err := newService(directory)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	finished := make(chan error, 1)
	go func() { finished <- duplicate.run(ctx) }()

	select {
	case err := <-finished:
		if err != nil {
			t.Fatalf("duplicate helper returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("duplicate helper acquired the lock")
	}
}

func TestServiceRequestDeadline(t *testing.T) {
	directory := t.TempDir()
	release := make(chan struct{})
	blocking := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(func() {
		close(release)
		blocking.Close()
	})

	google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `["SUCCESS",[["xian",["线"],{},`+
			`{"annotation":["xian"],"matched_length":[4]}]]]`)
	}))
	t.Cleanup(google.Close)

	service, err := newService(directory)
	if err != nil {
		t.Fatal(err)
	}
	service.sogouEndpoint = blocking.URL
	service.googleEndpoint = google.URL
	startTestService(t, service)

	if err := os.WriteFile(
		service.requestPath,
		[]byte("req-d\txian\txian\t100\t200\t5\t5\n"),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	waitFor(t, 2*time.Second, func() bool {
		logData, err := os.ReadFile(service.logPath)
		return err == nil &&
			strings.Contains(string(logData), "query deadline id=req-d sogou=deadline")
	}, "deadline was not enforced")

	response, ok := readTestResponse(service.responsePath)
	if !ok || response.id != "req-d" || response.revision != 1 {
		t.Fatalf("response after deadline = %+v, ok=%v", response, ok)
	}
	if _, found := response.sourcesByText["线"]; !found || len(response.sourcesByText) != 1 {
		t.Fatalf("response candidates = %v, want only the google candidate", response.sourcesByText)
	}
}
