package util

import (
	"sync"
	"time"
)

type TokenBucket struct {
	cap int
	rate int
	mu sync.Mutex
	tokens int
	ticker *time.Ticker
	stop chan struct{}
}

func NewTokenBucket(capacity, rate int) *TokenBucket {
	if capacity <= 0 {
		capacity = rate
	}
	
	bucket := &TokenBucket{
		cap:    capacity,
		rate:   rate,
		tokens: capacity,
		stop:   make(chan struct{}),
	}
	
	interval := time.Duration(60_000/rate) * time.Millisecond
	if interval <= 0 {
		interval = time.Second
	}
	bucket.ticker = time.NewTicker(interval)
	
	go func() {
		for {
			select {
			case <-bucket.ticker.C:
				bucket.mu.Lock()
				if bucket.tokens < bucket.cap {
					bucket.tokens++
				}
				bucket.mu.Unlock()
			case <-bucket.stop:
				return
			}
		}
	}()
	
	return bucket
}

func (b *TokenBucket) Stop() {
	close(b.stop)
	b.ticker.Stop()
}

func (b *TokenBucket) Take() {
	for {
		b.mu.Lock()
		if b.tokens > 0 {
			b.tokens--
			b.mu.Unlock()
			return
		}
		b.mu.Unlock()
		time.Sleep(100 * time.Millisecond)
	}
}
