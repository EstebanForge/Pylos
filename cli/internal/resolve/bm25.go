// Copyright 2026 EstebanForge <esteban at attitude dot cl>
// SPDX-License-Identifier: Apache-2.0

package resolve

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	bm25K1 = 1.2
	bm25B  = 0.75
)

// BM25Doc is one document to index.
type BM25Doc struct {
	ID   string
	Text string
}

// BM25Result is one ranked hit.
type BM25Result struct {
	ID    string
	Score float64
}

type bm25Posting struct {
	docIdx int
	tf     int
}

// BM25Index is an in-memory Okapi BM25 inverted index.
type BM25Index struct {
	docIDs    []string
	docLen    []int
	postings  map[string][]bm25Posting
	n         int
	avgDocLen float64
}

// NewBM25Index builds a BM25 index over docs.
func NewBM25Index(docs []BM25Doc) *BM25Index {
	idx := &BM25Index{
		docIDs:   make([]string, len(docs)),
		docLen:   make([]int, len(docs)),
		postings: make(map[string][]bm25Posting),
		n:        len(docs),
	}
	totalLen := 0
	freq := make(map[string]int, 64)
	var tokBuf [128]byte
	for i, d := range docs {
		idx.docIDs[i] = d.ID
		clear(freq)
		dl := countTokens(d.Text, freq, tokBuf[:0])
		idx.docLen[i] = dl
		totalLen += dl
		for t, tf := range freq {
			idx.postings[t] = append(idx.postings[t], bm25Posting{docIdx: i, tf: tf})
		}
	}
	if idx.n > 0 {
		idx.avgDocLen = float64(totalLen) / float64(idx.n)
	}
	return idx
}

// Search scores docs against query and returns the top limit hits.
func (idx *BM25Index) Search(query string, limit int) []BM25Result {
	terms := tokenize(query)
	if len(terms) == 0 || idx.n == 0 || idx.avgDocLen == 0 {
		return nil
	}

	idf := make(map[string]float64, len(terms))
	unique := make([]string, 0, len(terms))
	for _, t := range terms {
		if _, ok := idf[t]; ok {
			continue
		}
		df := len(idx.postings[t])
		idf[t] = math.Log(1.0 + (float64(idx.n)-float64(df)+0.5)/(float64(df)+0.5))
		unique = append(unique, t)
	}

	scores := make([]float64, idx.n)
	for _, t := range unique {
		ps := idx.postings[t]
		if len(ps) == 0 {
			continue
		}
		termIDF := idf[t]
		for _, p := range ps {
			tf := float64(p.tf)
			dl := float64(idx.docLen[p.docIdx])
			num := tf * (bm25K1 + 1.0)
			den := tf + bm25K1*(1.0-bm25B+bm25B*(dl/idx.avgDocLen))
			scores[p.docIdx] += termIDF * (num / den)
		}
	}

	var results []BM25Result
	for i, score := range scores {
		if score > 0 {
			results = append(results, BM25Result{ID: idx.docIDs[i], Score: score})
		}
	}

	slices.SortFunc(results, func(a, b BM25Result) int {
		if a.Score != b.Score {
			return cmp.Compare(b.Score, a.Score)
		}
		return strings.Compare(a.ID, b.ID)
	})
	if limit > 0 && len(results) > limit {
		results = results[:limit]
	}
	return results
}

func countTokens(s string, freq map[string]int, buf []byte) int {
	total := 0
	buf = buf[:0]
	flush := func() {
		if len(buf) > 0 {
			freq[string(buf)]++
			total++
			buf = buf[:0]
		}
	}
	for i := 0; i < len(s); {
		b := s[i]
		if b < utf8.RuneSelf {
			if (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') {
				buf = append(buf, b)
			} else if b >= 'A' && b <= 'Z' {
				buf = append(buf, b+('a'-'A'))
			} else {
				flush()
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			buf = utf8.AppendRune(buf, unicode.ToLower(r))
		} else {
			flush()
		}
		i += size
	}
	flush()
	return total
}

func tokenize(s string) []string {
	var out []string
	var buf [64]byte
	tok := buf[:0]
	flush := func() {
		if len(tok) > 0 {
			out = append(out, string(tok))
			tok = tok[:0]
		}
	}
	for i := 0; i < len(s); {
		b := s[i]
		if b < utf8.RuneSelf {
			if (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') {
				tok = append(tok, b)
			} else if b >= 'A' && b <= 'Z' {
				tok = append(tok, b+('a'-'A'))
			} else {
				flush()
			}
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			tok = utf8.AppendRune(tok, unicode.ToLower(r))
		} else {
			flush()
		}
		i += size
	}
	flush()
	return out
}
