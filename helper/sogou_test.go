package main

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func buildSogouTestResponse(words []string) []byte {
	data := make([]byte, 0x14)
	binary.LittleEndian.PutUint16(data[0x12:], uint16(len(words)))
	for _, word := range words {
		units := utf16.Encode([]rune(word))
		encoded := make([]byte, len(units)*2)
		for index, unit := range units {
			binary.LittleEndian.PutUint16(encoded[index*2:], unit)
		}
		data = append(data, byte(len(encoded)), byte(len(encoded)>>8))
		data = append(data, encoded...)
		data = append(data, 0, 0) // first unknown field: empty
		data = append(data, 0, 0) // second unknown field: empty
		data = append(data, 0)    // second unknown field carries one trailing byte
	}
	data[0] = byte(len(data) - 2)
	return data
}

func TestBuildSogouPayload(t *testing.T) {
	payload, err := buildSogouPayload("xian")
	if err != nil {
		t.Fatalf("buildSogouPayload: %v", err)
	}
	if len(payload) != 14 {
		t.Fatalf("payload length = %d, want 14", len(payload))
	}
	if payload[0] != 14 {
		t.Fatalf("payload length byte = %d, want 14", payload[0])
	}
	token := []byte{0, 5, 0, 0, 0, 0, 1}
	for index, value := range token {
		if payload[1+index] != value {
			t.Fatalf("payload token[%d] = %d, want %d", index, payload[1+index], value)
		}
	}
	if payload[8] != 4 {
		t.Fatalf("key length byte = %d, want 4", payload[8])
	}
	if string(payload[9:13]) != "xian" {
		t.Fatalf("key bytes = %q, want xian", payload[9:13])
	}
	var check byte
	for _, value := range payload[:13] {
		check ^= value
	}
	if payload[13] != check {
		t.Fatalf("checksum = %d, want %d", payload[13], check)
	}
}

func TestParseSogou(t *testing.T) {
	body := buildSogouTestResponse([]string{"先", "线", "仙"})
	candidates, err := parseSogou(body, "xian", 5)
	if err != nil {
		t.Fatalf("parseSogou: %v", err)
	}
	if len(candidates) != 3 {
		t.Fatalf("candidate count = %d, want 3", len(candidates))
	}
	for index, expected := range []string{"先", "线", "仙"} {
		candidate := candidates[index]
		if candidate.Text != expected {
			t.Fatalf("candidate[%d].Text = %q, want %q", index, candidate.Text, expected)
		}
		if candidate.Pinyin != "xian" {
			t.Fatalf("candidate[%d].Pinyin = %q, want xian", index, candidate.Pinyin)
		}
		if !candidate.FromSogou || candidate.FromGoogle {
			t.Fatalf("candidate[%d] source flags are wrong", index)
		}
	}

	limited, err := parseSogou(body, "xian", 2)
	if err != nil {
		t.Fatalf("parseSogou with limit: %v", err)
	}
	if len(limited) != 2 {
		t.Fatalf("limited candidate count = %d, want 2", len(limited))
	}
}

func TestParseSogouInvalidPackets(t *testing.T) {
	if _, err := parseSogou([]byte{1, 2, 3}, "xian", 5); err != errInvalidResponse {
		t.Fatalf("short packet error = %v, want invalid response", err)
	}

	body := buildSogouTestResponse([]string{"先"})
	body[0]++
	if _, err := parseSogou(body, "xian", 5); err != errInvalidResponse {
		t.Fatalf("length mismatch error = %v, want invalid response", err)
	}

	truncated := buildSogouTestResponse([]string{"先"})
	truncated = truncated[:len(truncated)-2]
	truncated[0] = byte(len(truncated) - 2)
	if _, err := parseSogou(truncated, "xian", 5); err != errInvalidResponse {
		t.Fatalf("truncated packet error = %v, want invalid response", err)
	}

	zeroWords := make([]byte, 0x16)
	zeroWords[0] = byte(len(zeroWords) - 2)
	candidates, err := parseSogou(zeroWords, "xian", 5)
	if err != nil {
		t.Fatalf("zero-word packet error = %v, want nil", err)
	}
	if len(candidates) != 0 {
		t.Fatalf("zero-word candidate count = %d, want 0", len(candidates))
	}
}
