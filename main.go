package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"

	"ngmindex/internal/fetch"
	"ngmindex/internal/sentiment"
	"ngmindex/internal/store"
	"ngmindex/internal/util"
)

type Config struct {
	TrackedTerms    []string `yaml:"tracked_terms"`
	PositiveLexicon []string `yaml:"positive_lexicon"`
	NegativeLexicon []string `yaml:"negative_lexicon"`
}

func loadYAML(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return yaml.Unmarshal(data, v)
}

func main() {
	// Get current working directory for config and static file paths
	base, _ := os.Getwd()
	termsPath := filepath.Join(base, "configs", "terms.yaml")
	log.Printf("Loading config from: %s", termsPath)

	var cfg Config
	if err := loadYAML(termsPath, &cfg); err != nil {
		log.Fatalf("load terms: %v", err)
	}
	log.Printf("Loaded %d tracked terms, %d positive words, %d negative words",
		len(cfg.TrackedTerms), len(cfg.PositiveLexicon), len(cfg.NegativeLexicon))

	// Create lookup map for tracked terms (case-insensitive)
	tracked := map[string]struct{}{}
	for _, t := range cfg.TrackedTerms { tracked[strings.ToLower(t)] = struct{}{} }
	
	// Initialize sentiment scorer and in-memory storage
	scorer := sentiment.New(cfg.PositiveLexicon, cfg.NegativeLexicon)
	statePath := filepath.Join(base, "state", "state.json")
	log.Printf("Initializing storage with state file: %s", statePath)
	mem := store.New(statePath)

	// Set up graceful shutdown to save data on exit
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-c
		log.Printf("Received shutdown signal, saving data...")
		mem.Save()
		os.Exit(0)
	}()

	// Configure Reddit API client with rate limiting
	userAgent := fmt.Sprintf("cs-slang-sentiment/0.1 by %s", os.Getenv("REDDIT_USERNAME"))
	if userAgent == "cs-slang-sentiment/0.1 by " { userAgent = "cs-slang-sentiment/0.1 by platinumgriffin107v2" }
	subs := os.Getenv("SUBREDDITS")
	if subs == "" { subs = "cscareerquestions+csMajors+programmingmemes" }
	limit := 100
	log.Printf("Reddit client config - User: %s, Subreddits: %s, Limit: %d", userAgent, subs, limit)
	
	cli := fetch.NewClient(userAgent, subs, limit)

	// Reddit's free tier limit: 10 requests per minute
	bucket := util.NewTokenBucket(10, 10)
	defer bucket.Stop()

	// Start background Reddit fetching goroutine
	go func() {
		log.Printf("Starting Reddit fetch loop with 10 req/min rate limit...")
		fetchCount := 0
		for {
			// Rate limit API calls
			bucket.Take()
			fetchCount++
			log.Printf("Fetch #%d: Requesting new posts from Reddit...", fetchCount)
			
			posts, err := cli.FetchNew()
			if err != nil {
				log.Printf("Reddit fetch error (#%d): %v", fetchCount, err)
				if strings.Contains(err.Error(), "429") {
					log.Printf("Rate limited! Backing off for 2 minutes...")
					time.Sleep(2 * time.Minute)
				} else {
					time.Sleep(20 * time.Second)
				}
				continue
			}
			
			log.Printf("Fetch #%d: Retrieved %d posts, processing for tracked terms...", fetchCount, len(posts))
			processPosts(mem, posts, tracked, scorer)

			// 6 seconds = 10 req/min
			time.Sleep(6 * time.Second)
		}
	}()

	// API endpoint: GET /api/top-terms?window=hour
	http.HandleFunc("/api/top-terms", func(w http.ResponseWriter, r *http.Request) {
		window := 60 * time.Minute // Default 1 hour
		windowParam := r.URL.Query().Get("window")
		
		// Predefined time windows
		predefinedWindows := map[string]time.Duration{
			"30m": 30 * time.Minute,
			"1h":  1 * time.Hour,
			"6h":  6 * time.Hour,
			"12h": 12 * time.Hour,
			"1d":  24 * time.Hour,
			"1w":  7 * 24 * time.Hour,
			"1m":  30 * 24 * time.Hour,
			"all": 100 * 365 * 24 * time.Hour, // 100 years
		}
		
		if duration, exists := predefinedWindows[windowParam]; exists {
			window = duration
		}
		
		log.Printf("API request: %s %s - window=%s (%v)", r.Method, r.URL.Path, windowParam, window)
		res := mem.TopTerms(window)
		log.Printf("Raw top terms from memory: %+v", res)
		
		for i, term := range res {
			log.Printf("Term %d: %s, Count: %d, AvgSentiment: %.3f",
				i, term.Term, term.Count, term.AvgSentiment)
		}
		
		log.Printf("API response: returning %d top terms", len(res))
		writeJSON(w, res)
	})

	// Serve static files (index.html, etc.)
	staticDir := filepath.Join(base, "static")
	log.Printf("Serving static files from: %s", staticDir)
	http.Handle("/", http.FileServer(http.Dir(staticDir)))

	addr := ":8080"
	log.Printf("ngmindex up on %s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func processPosts(mem *store.Memory, posts []fetch.PostData, tracked map[string]struct{}, scorer *sentiment.Scorer) {
	log.Printf("Processing %d posts for tracked terms...", len(posts))
	
	termsFound := 0
	postsProcessed := 0
	
	for _, p := range posts {
		text := strings.ToLower(strings.TrimSpace(p.Title + " " + p.Self))
		if text == "" { continue }
		
		postsProcessed++
		hits := map[string]float64{}
		
		// Check for tracked terms in post text
		for t := range tracked {
			if matchesWholeWord(text, t) {
				// Calculate sentiment for the full original text (not lowercase)
				originalText := strings.TrimSpace(p.Title + " " + p.Self)
				sentiment := scorer.Score(originalText)
				hits[t] = sentiment
				
				log.Printf("Found term '%s' in r/%s post (sentiment: %.2f): %.60s...", 
					t, p.Sub, sentiment, p.Title)
			}
		}
		
		// Store post results if any tracked terms found
		if len(hits) > 0 {
			termsFound += len(hits)
			log.Printf("Adding post hits to memory: %+v", hits)
			mem.Add(hits, 1, time.Now())
		}
	}
	
	log.Printf("Processed %d posts, found %d term instances", postsProcessed, termsFound)
}

// matchesWholeWord checks if a term appears as a whole word in the text
func matchesWholeWord(text, term string) bool {
	// Create regex pattern for whole word matching
	// \b matches word boundaries (beginning/end of words)
	pattern := `\b` + regexp.QuoteMeta(term) + `\b`
	matched, _ := regexp.MatchString(pattern, text)
	return matched
}

// Helper function to truncate strings for logging
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
