package main

import (
	"encoding/base64"
	"fmt"
	"strings"
)

func (s *Service) writeResponse(active *activeRequest) error {
	var builder strings.Builder
	fmt.Fprintf(
		&builder,
		"%s\t%s\t%s\t%s\t%d\t%d\t%d\t%s\t%s\n",
		responseMagic,
		active.request.ID,
		active.request.ContextInput,
		active.request.QueryInput,
		active.revision,
		active.sogouMilliseconds,
		active.googleMilliseconds,
		sanitizeStatus(active.sogouStatus),
		sanitizeStatus(active.googleStatus),
	)

	for _, candidate := range active.merged {
		builder.WriteString("C\t")
		builder.WriteString(base64.StdEncoding.EncodeToString([]byte(candidate.Text)))
		builder.WriteByte('\t')
		builder.WriteString(base64.StdEncoding.EncodeToString([]byte(candidate.Pinyin)))
		builder.WriteByte('\t')
		builder.WriteString(candidate.sourceCode())
		builder.WriteByte('\n')
	}

	return writeFileAtomic(s.responsePath, []byte(builder.String()), 0o644)
}
