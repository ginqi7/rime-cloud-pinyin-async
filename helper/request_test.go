package main

import "testing"

func TestParseRequestDefaultsAndClamps(t *testing.T) {
	request := parseRequest("id-1\txian\txian\t1\t99999\t99\t99\r\n", timeForTest())
	if request == nil {
		t.Fatal("parseRequest returned nil")
	}
	if request.ID != "id-1" || request.ContextInput != "xian" || request.QueryInput != "xian" {
		t.Fatalf("request fields = %+v", request)
	}
	if request.DelayMS != 100 {
		t.Fatalf("DelayMS = %d, want 100", request.DelayMS)
	}
	if request.TimeoutMS != 5000 {
		t.Fatalf("TimeoutMS = %d, want 5000", request.TimeoutMS)
	}
	if request.CandidatesPerSource != 10 {
		t.Fatalf("CandidatesPerSource = %d, want 10", request.CandidatesPerSource)
	}
	if request.MaxCandidates != 20 {
		t.Fatalf("MaxCandidates = %d, want 20", request.MaxCandidates)
	}

	defaulted := parseRequest("id-2\txian\txian\tbad\tbad\tbad\tbad\n", timeForTest())
	if defaulted == nil {
		t.Fatal("defaulted parseRequest returned nil")
	}
	if defaulted.DelayMS != 500 || defaulted.TimeoutMS != 900 ||
		defaulted.CandidatesPerSource != 5 || defaulted.MaxCandidates != 8 {
		t.Fatalf("fallback values = %+v", defaulted)
	}

	small := parseRequest("id-3\txian\txian\t0\t0\t0\t0\n", timeForTest())
	if small.DelayMS != 100 || small.TimeoutMS != 200 ||
		small.CandidatesPerSource != 1 || small.MaxCandidates != 1 {
		t.Fatalf("lower clamps = %+v", small)
	}
}

func TestParseRequestRejectsIncompleteLines(t *testing.T) {
	if parseRequest("", timeForTest()) != nil {
		t.Fatal("empty request must be rejected")
	}
	if parseRequest("\txian\txian\t500\t900\t5\t8\n", timeForTest()) != nil {
		t.Fatal("request without id must be rejected")
	}
	if parseRequest("id\txian\txian\t500\t900\t5\n", timeForTest()) != nil {
		t.Fatal("request with fewer than seven fields must be rejected")
	}
}

func TestParseRequestKeepsEmptyQueryInput(t *testing.T) {
	request := parseRequest("id-4\txian\t\t500\t900\t5\t8\n", timeForTest())
	if request == nil {
		t.Fatal("parseRequest returned nil")
	}
	if request.QueryInput != "" {
		t.Fatalf("QueryInput = %q, want empty", request.QueryInput)
	}
}
