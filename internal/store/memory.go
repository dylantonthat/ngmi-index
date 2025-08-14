package store

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ngmindex/internal/model"
)

type Memory struct {
	mu sync.RWMutex
	bins map[string]*model.MinuteBin
	statePath string
}

func New(statePath string) *Memory {
	m := &Memory{bins: make(map[string]*model.MinuteBin), statePath: statePath}
	loadedBins := m.load()
	log.Printf("Storage initialized: loaded %d existing time bins from %s", loadedBins, statePath)
	go m.autosave()
	return m
}

func keyFor(t time.Time) string { return t.UTC().Format("200601021504") }

func (m *Memory) Add(termHits map[string]float64, totalMsgs int, at time.Time) {
	key := keyFor(at)
	m.mu.Lock()
	defer m.mu.Unlock()
	
	bin, exists := m.bins[key]
	if !exists {
		bin = &model.MinuteBin{
			TermCounts:       make(map[string]int),
			TermSentimentSum: make(map[string]float64),
		}
		m.bins[key] = bin
	}
	
	for term, sentimentScore := range termHits {
		bin.TermCounts[term]++
		bin.TermSentimentSum[term] += sentimentScore
	}
	bin.TotalMessages += totalMsgs
}

func (m *Memory) TopTerms(window time.Duration) []model.TopTerm {
	cutoff := time.Now().Add(-window)
	m.mu.RLock()
	defer m.mu.RUnlock()
	
	// Aggregate counts and sentiment sums across time bins
	aggCounts := make(map[string]int)
	aggSentiments := make(map[string]float64)
	
	for key, bin := range m.bins {
		t, err := time.Parse("200601021504", key)
		if err != nil || t.Before(cutoff) {
			continue
		}
		
		for term, count := range bin.TermCounts {
			aggCounts[term] += count
		}
		for term, sentimentSum := range bin.TermSentimentSum {
			aggSentiments[term] += sentimentSum
		}
	}
	
	result := make([]model.TopTerm, 0, len(aggCounts))
	for term, count := range aggCounts {
		avgSentiment := 0.0
		if count > 0 && aggSentiments[term] != 0 {
			avgSentiment = aggSentiments[term] / float64(count)
		}
		
		result = append(result, model.TopTerm{
			Term:         term,
			Count:        count,
			AvgSentiment: avgSentiment,
		})
	}
	
	return result
}

func (m *Memory) autosave() {
	for {
		time.Sleep(60 * time.Second)
		m.save()
	}
}

// Public Save method for graceful shutdown
func (m *Memory) Save() {
	m.save()
}

func (m *Memory) save() {
	m.mu.RLock()
	defer m.mu.RUnlock()
	
	// Create directory if it doesn't exist
	if err := os.MkdirAll(filepath.Dir(m.statePath), 0o755); err != nil {
		log.Printf("Error creating state directory: %v", err)
		return
	}
	
	// Serialize data
	b, err := json.MarshalIndent(m.bins, "", "  ")
	if err != nil {
		log.Printf("Error marshaling state data: %v", err)
		return
	}
	
	// Write to file
	if err := os.WriteFile(m.statePath, b, 0o644); err != nil {
		log.Printf("Error writing state file: %v", err)
		return
	}
	
	log.Printf("State saved: %d time bins persisted to %s", len(m.bins), m.statePath)
}

func (m *Memory) load() int {
	b, err := os.ReadFile(m.statePath)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("Error reading state file %s: %v", m.statePath, err)
		}
		return 0
	}
	
	var data map[string]*model.MinuteBin
	if err := json.Unmarshal(b, &data); err != nil {
		log.Printf("Error unmarshaling state data: %v", err)
		return 0
	}
	
	m.bins = data
	return len(data)
}
