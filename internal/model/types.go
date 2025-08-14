package model

import "time"

type MinuteBin struct {
	TermCounts       map[string]int
	TermSentimentSum map[string]float64
	TotalMessages    int
}

type TopTerm struct {
	Term         string  `json:"term"`
	Count        int     `json:"count"`
	AvgSentiment float64 `json:"avg_sentiment"`
}

type SentPoint struct {
	T     time.Time `json:"t"`
	Score float64   `json:"score"`
}

type Summary struct {
	Crisis       float64 `json:"crisis"`
	Total        int     `json:"total"`
	UniqueTerms  int     `json:"unique_terms"`
}
