package main

import "strings"

type Candidate struct {
	Text       string
	Pinyin     string
	FromSogou  bool
	FromGoogle bool
}

func (c Candidate) sourceCode() string {
	if c.FromSogou && c.FromGoogle {
		return "SG+GG"
	}
	if c.FromSogou {
		return "SG"
	}
	return "GG"
}

func mergeCandidates(
	merged *[]Candidate,
	indexByText map[string]int,
	incoming []Candidate,
	maximum int,
) {
	for _, candidate := range incoming {
		if index, ok := indexByText[candidate.Text]; ok {
			(*merged)[index].FromSogou = (*merged)[index].FromSogou || candidate.FromSogou
			(*merged)[index].FromGoogle = (*merged)[index].FromGoogle || candidate.FromGoogle
			if candidate.FromGoogle && candidate.Pinyin != "" {
				(*merged)[index].Pinyin = candidate.Pinyin
			}
			continue
		}
		if len(*merged) >= maximum {
			continue
		}
		indexByText[candidate.Text] = len(*merged)
		*merged = append(*merged, candidate)
	}
}

func candidateSignature(candidates []Candidate) string {
	parts := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		parts = append(parts, candidate.Text+"\x1f"+candidate.Pinyin+"\x1f"+candidate.sourceCode())
	}
	return strings.Join(parts, "\x1e")
}
