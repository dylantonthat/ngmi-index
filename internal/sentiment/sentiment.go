package sentiment

import (
	"log"
	"strings"
)

type Scorer struct {
	pos map[string]struct{}
	neg map[string]struct{}
}

func New(positiveWords, negativeWords []string) *Scorer {
	log.Printf("Creating sentiment scorer with %d positive and %d negative words", 
		len(positiveWords), len(negativeWords))
	
	s := &Scorer{
		pos: make(map[string]struct{}),
		neg: make(map[string]struct{}),
	}
	
	for _, word := range positiveWords {
		s.pos[strings.ToLower(word)] = struct{}{}
	}
	for _, word := range negativeWords {
		s.neg[strings.ToLower(word)] = struct{}{}
	}
	
	return s
}

func (s *Scorer) Score(text string) float64 {
	lowerText := strings.ToLower(text)
	score := 0
	
	for word := range s.pos {
		if strings.Contains(lowerText, word) {
			score++
		}
	}
	for word := range s.neg {
		if strings.Contains(lowerText, word) {
			score--
		}
	}
	
	// Cap the score between -3 and 3, then normalize to -1.0 to 1.0 range
	if score > 3 {
		score = 3
	}
	if score < -3 {
		score = -3
	}
	
	return float64(score) / 3.0
}
