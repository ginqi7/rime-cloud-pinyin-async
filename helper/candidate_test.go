package main

import "testing"

func TestMergeCandidates(t *testing.T) {
	var merged []Candidate
	index := map[string]int{}
	sogou := []Candidate{
		{Text: "先", Pinyin: "xian-sogou", FromSogou: true},
		{Text: "仙", Pinyin: "xian", FromSogou: true},
	}
	google := []Candidate{
		{Text: "先", Pinyin: "xian", FromGoogle: true},
		{Text: "线", Pinyin: "xian", FromGoogle: true},
	}

	mergeCandidates(&merged, index, sogou, 5)
	mergeCandidates(&merged, index, google, 5)

	if len(merged) != 3 {
		t.Fatalf("merged count = %d, want 3", len(merged))
	}
	if merged[0].Text != "先" || merged[0].sourceCode() != "SG+GG" {
		t.Fatalf("merged[0] = %+v", merged[0])
	}
	if merged[0].Pinyin != "xian" {
		t.Fatalf("google pinyin should override sogou pinyin, got %q", merged[0].Pinyin)
	}
	if merged[1].Text != "仙" || merged[1].sourceCode() != "SG" {
		t.Fatalf("merged[1] = %+v", merged[1])
	}
	if merged[2].Text != "线" || merged[2].sourceCode() != "GG" {
		t.Fatalf("merged[2] = %+v", merged[2])
	}
}

func TestMergeCandidatesRespectsMaximumButStillUpdatesSources(t *testing.T) {
	var merged []Candidate
	index := map[string]int{}
	mergeCandidates(&merged, index, []Candidate{
		{Text: "先", Pinyin: "xian", FromSogou: true},
	}, 1)
	mergeCandidates(&merged, index, []Candidate{
		{Text: "线", Pinyin: "xian", FromGoogle: true},
		{Text: "先", Pinyin: "xian", FromGoogle: true},
	}, 1)

	if len(merged) != 1 {
		t.Fatalf("merged count = %d, want 1", len(merged))
	}
	if merged[0].sourceCode() != "SG+GG" {
		t.Fatalf("duplicate should still merge sources, got %s", merged[0].sourceCode())
	}
}

func TestCandidateSignatureChangesWithSource(t *testing.T) {
	first := candidateSignature([]Candidate{{Text: "先", Pinyin: "xian", FromGoogle: true}})
	second := candidateSignature([]Candidate{{Text: "先", Pinyin: "xian", FromGoogle: true, FromSogou: true}})
	if first == second {
		t.Fatal("source change must change the signature")
	}
	if candidateSignature([]Candidate{{Text: "先", Pinyin: "xian", FromGoogle: true}}) != first {
		t.Fatal("same candidates must produce the same signature")
	}
}
