package main

import "testing"

func TestParseGoogle(t *testing.T) {
	body := []byte(`["SUCCESS",[["xian",["先","线","西安"],{},` +
		`{"annotation":["xian","xian","xi'an"],"matched_length":[4,4,3]}]]]`)
	candidates, err := parseGoogle(body, "xian", 5)
	if err != nil {
		t.Fatalf("parseGoogle: %v", err)
	}
	if len(candidates) != 2 {
		t.Fatalf("candidate count = %d, want 2", len(candidates))
	}
	if candidates[0].Text != "先" || candidates[0].Pinyin != "xian" || !candidates[0].FromGoogle {
		t.Fatalf("candidate[0] = %+v", candidates[0])
	}
	if candidates[1].Text != "线" || candidates[1].Pinyin != "xian" || !candidates[1].FromGoogle {
		t.Fatalf("candidate[1] = %+v", candidates[1])
	}

	limited, err := parseGoogle(body, "xian", 1)
	if err != nil {
		t.Fatalf("parseGoogle with limit: %v", err)
	}
	if len(limited) != 1 || limited[0].Text != "先" {
		t.Fatalf("limited candidates = %+v", limited)
	}
}

func TestParseGoogleDefaultsPinyinToInput(t *testing.T) {
	body := []byte(`["SUCCESS",[["xian",["先"],{},{"matched_length":[4]}]]]`)
	candidates, err := parseGoogle(body, "xian", 5)
	if err != nil {
		t.Fatalf("parseGoogle: %v", err)
	}
	if len(candidates) != 1 {
		t.Fatalf("candidate count = %d, want 1", len(candidates))
	}
	if candidates[0].Pinyin != "xian" {
		t.Fatalf("pinyin = %q, want xian", candidates[0].Pinyin)
	}
}

func TestParseGoogleInvalidPayload(t *testing.T) {
	cases := [][]byte{
		[]byte(`not json`),
		[]byte(`["FAIL",[]]`),
		[]byte(`["SUCCESS",[]]`),
		[]byte(`["SUCCESS",[[ "xian" ]]]`),
		[]byte(`["SUCCESS",[["xian","not-an-array"]]]`),
	}
	for _, body := range cases {
		if _, err := parseGoogle(body, "xian", 5); err != errInvalidResponse {
			t.Fatalf("parseGoogle(%s) error = %v, want invalid response", body, err)
		}
	}
}
