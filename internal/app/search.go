package app

import "strings"

type searchMatch struct {
    Line  int
    Start int
    End   int
}

func findSearchMatches(lines []string, query string) []searchMatch {
    query = strings.TrimSpace(query)
    if query == "" {
        return nil
    }

    lowerQuery := strings.ToLower(query)
    var matches []searchMatch
    for lineIndex, line := range lines {
        lowerLine := strings.ToLower(line)
        offset := 0
        for {
            idx := strings.Index(lowerLine[offset:], lowerQuery)
            if idx < 0 {
                break
            }
            start := offset + idx
            matches = append(matches, searchMatch{Line: lineIndex, Start: start, End: start + len(lowerQuery)})
            offset = start + len(lowerQuery)
            if offset >= len(lowerLine) {
                break
            }
        }
    }
    return matches
}
