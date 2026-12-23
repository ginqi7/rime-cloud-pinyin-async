package main

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Request struct {
	ID                  string
	ContextInput        string
	QueryInput          string
	DelayMS             int
	TimeoutMS           int
	CandidatesPerSource int
	MaxCandidates       int
	ModifiedAt          time.Time
	Deadline            time.Time
}

func parseRequest(raw string, modifiedAt time.Time) *Request {
	line := strings.Trim(raw, "\r\n")
	fields := strings.Split(line, "\t")
	if len(fields) < 7 || fields[0] == "" {
		return nil
	}

	return &Request{
		ID:                  fields[0],
		ContextInput:        fields[1],
		QueryInput:          fields[2],
		DelayMS:             clamp(parseInt(fields[3], 500), 100, 3000),
		TimeoutMS:           clamp(parseInt(fields[4], 900), 200, 5000),
		CandidatesPerSource: clamp(parseInt(fields[5], 5), 1, 10),
		MaxCandidates:       clamp(parseInt(fields[6], 8), 1, 20),
		ModifiedAt:          modifiedAt,
	}
}

func (s *Service) readRequest() (*Request, bool) {
	data, err := os.ReadFile(s.requestPath)
	if err != nil {
		return nil, false
	}
	info, err := os.Stat(s.requestPath)
	if err != nil {
		return nil, false
	}
	request := parseRequest(string(data), info.ModTime())
	if request == nil {
		return nil, false
	}
	return request, true
}

func parseInt(value string, fallback int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return parsed
}

func clamp(value, minimum, maximum int) int {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}
