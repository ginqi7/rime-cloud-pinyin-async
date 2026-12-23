package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

func parseGoogle(data []byte, input string, count int) ([]Candidate, error) {
	var root any
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, errInvalidResponse
	}

	rootArray, ok := root.([]any)
	if !ok || len(rootArray) < 2 || rootArray[0] != "SUCCESS" {
		return nil, errInvalidResponse
	}
	blocks, ok := rootArray[1].([]any)
	if !ok || len(blocks) == 0 {
		return nil, errInvalidResponse
	}
	first, ok := blocks[0].([]any)
	if !ok || len(first) < 2 {
		return nil, errInvalidResponse
	}
	words, ok := first[1].([]any)
	if !ok {
		return nil, errInvalidResponse
	}

	var metadata map[string]any
	if len(first) > 3 {
		metadata, _ = first[3].(map[string]any)
	}
	var annotations, matchedLengths []any
	if metadata != nil {
		annotations, _ = metadata["annotation"].([]any)
		matchedLengths, _ = metadata["matched_length"].([]any)
	}

	inputLength := len([]rune(input))
	candidates := make([]Candidate, 0, count)
	for index := 0; index < len(words) && len(candidates) < count; index++ {
		word, ok := words[index].(string)
		if !ok || word == "" {
			continue
		}

		matchedLength := inputLength
		if matchedLengths != nil && index < len(matchedLengths) {
			if number, ok := matchedLengths[index].(float64); ok {
				matchedLength = int(number)
			}
		}
		if matchedLength != inputLength {
			continue
		}

		pinyin := input
		if annotations != nil && index < len(annotations) {
			if value, ok := annotations[index].(string); ok {
				pinyin = value
			}
		}
		candidates = append(candidates, Candidate{
			Text:       word,
			Pinyin:     pinyin,
			FromGoogle: true,
		})
	}
	return candidates, nil
}

func (s *Service) fetchGoogle(ctx context.Context, request *Request) providerResult {
	started := time.Now()
	result := providerResult{status: "empty"}

	candidates, err := s.requestGoogle(ctx, request)
	if err == nil {
		result.candidates = candidates
		if len(candidates) == 0 {
			result.status = "empty"
		} else {
			result.status = "ok"
		}
	} else {
		result.status = statusForError(err)
	}

	result.elapsedMilliseconds = time.Since(started).Milliseconds()
	return result
}

func (s *Service) requestGoogle(ctx context.Context, request *Request) ([]Candidate, error) {
	endpoint, err := url.Parse(s.googleEndpoint)
	if err != nil {
		return nil, errInvalidResponse
	}
	query := endpoint.Query()
	query.Set("text", request.QueryInput)
	query.Set("itc", "zh-t-i0-pinyin")
	query.Set("num", strconv.Itoa(request.CandidatesPerSource))
	query.Set("cp", "0")
	query.Set("cs", "1")
	query.Set("ie", "utf-8")
	query.Set("oe", "utf-8")
	endpoint.RawQuery = query.Encode()

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	configureHeaders(httpRequest)

	body, err := s.doRequest(httpRequest)
	if err != nil {
		return nil, err
	}
	return parseGoogle(body, request.QueryInput, request.CandidatesPerSource)
}
