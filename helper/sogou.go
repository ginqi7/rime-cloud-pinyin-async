package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/http"
	"time"
	"unicode/utf16"
)

func buildSogouPayload(input string) ([]byte, error) {
	key := []byte(input)
	token := []byte{0, 5, 0, 0, 0, 0, 1}
	totalLength := len(token) + len(key) + 3
	if len(key) > 255 || totalLength > 255 {
		return nil, errInvalidResponse
	}

	payload := make([]byte, 0, totalLength)
	payload = append(payload, byte(totalLength))
	payload = append(payload, token...)
	payload = append(payload, byte(len(key)))
	payload = append(payload, key...)

	var check byte
	for _, value := range payload {
		check ^= value
	}
	payload = append(payload, check)
	return payload, nil
}

func parseSogou(data []byte, input string, count int) ([]Candidate, error) {
	if len(data) < 0x16 || int(data[0])+2 != len(data) {
		return nil, errInvalidResponse
	}

	wordCount := int(binary.LittleEndian.Uint16(data[0x12:]))
	if wordCount <= 0 || wordCount > 32 {
		return nil, nil
	}

	position := 0x14
	candidates := make([]Candidate, 0, count)
	for index := 0; index < wordCount && len(candidates) < count; index++ {
		wordLength, next, err := readUInt16(data, position)
		if err != nil {
			return nil, err
		}
		position = next
		if err := ensureAvailable(data, position, wordLength); err != nil {
			return nil, err
		}
		wordData := data[position : position+wordLength]
		position += wordLength

		unknownLength, next, err := readUInt16(data, position)
		if err != nil {
			return nil, err
		}
		position = next
		if err := ensureAvailable(data, position, unknownLength); err != nil {
			return nil, err
		}
		position += unknownLength

		unknownLength, next, err = readUInt16(data, position)
		if err != nil {
			return nil, err
		}
		position = next
		if err := ensureAvailable(data, position, unknownLength+1); err != nil {
			return nil, err
		}
		position += unknownLength + 1

		if word, ok := decodeUTF16LE(wordData); ok && word != "" {
			candidates = append(candidates, Candidate{
				Text:      word,
				Pinyin:    input,
				FromSogou: true,
			})
		}
	}
	return candidates, nil
}

func readUInt16(data []byte, position int) (int, int, error) {
	if position < 0 || position+2 > len(data) {
		return 0, 0, errInvalidResponse
	}
	value := int(binary.LittleEndian.Uint16(data[position:]))
	return value, position + 2, nil
}

func ensureAvailable(data []byte, position, length int) error {
	if position < 0 || length < 0 || position+length > len(data) {
		return errInvalidResponse
	}
	return nil
}

func decodeUTF16LE(data []byte) (string, bool) {
	if len(data)%2 != 0 {
		return "", false
	}
	units := make([]uint16, len(data)/2)
	for index := range units {
		units[index] = binary.LittleEndian.Uint16(data[index*2:])
	}

	runes := make([]rune, 0, len(units))
	for index := 0; index < len(units); index++ {
		unit := units[index]
		switch {
		case unit >= 0xD800 && unit <= 0xDBFF:
			if index+1 >= len(units) {
				return "", false
			}
			low := units[index+1]
			if low < 0xDC00 || low > 0xDFFF {
				return "", false
			}
			runes = append(runes, utf16.DecodeRune(rune(unit), rune(low)))
			index++
		case unit >= 0xDC00 && unit <= 0xDFFF:
			return "", false
		default:
			runes = append(runes, rune(unit))
		}
	}
	return string(runes), true
}

func (s *Service) fetchSogou(ctx context.Context, request *Request) providerResult {
	started := time.Now()
	result := providerResult{status: "empty"}

	for attempt := 0; attempt < 2; attempt++ {
		remaining := int64(request.TimeoutMS) - time.Since(started).Milliseconds()
		if remaining < 200 {
			remaining = 200
		}

		candidates, err := s.requestSogou(ctx, request, time.Duration(remaining)*time.Millisecond)
		if err == nil {
			result.candidates = candidates
			if len(candidates) == 0 {
				result.status = "empty"
			} else {
				result.status = "ok"
			}
			break
		}

		result.status = statusForError(err)
		// The unofficial mobile endpoint intermittently answers 400 for an
		// otherwise valid packet. One bounded retry keeps the fast source
		// useful without ever delaying the input thread.
		if attempt == 0 && result.status == "http_400" &&
			time.Since(started).Milliseconds() < int64(request.TimeoutMS)-200 {
			timer := time.NewTimer(40 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
			case <-timer.C:
			}
			if ctx.Err() != nil {
				break
			}
			continue
		}
		break
	}

	result.elapsedMilliseconds = time.Since(started).Milliseconds()
	return result
}

func (s *Service) requestSogou(
	ctx context.Context,
	request *Request,
	timeout time.Duration,
) ([]Candidate, error) {
	payload, err := buildSogouPayload(request.QueryInput)
	if err != nil {
		return nil, err
	}

	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	httpRequest, err := http.NewRequestWithContext(
		callCtx,
		http.MethodPost,
		s.sogouEndpoint,
		bytes.NewReader(payload),
	)
	if err != nil {
		return nil, err
	}
	httpRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	configureHeaders(httpRequest)

	body, err := s.doRequest(httpRequest)
	if err != nil {
		return nil, err
	}
	return parseSogou(body, request.QueryInput, request.CandidatesPerSource)
}
