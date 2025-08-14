package fetch

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	UA         string
	Subreddits string
	Limit      int
	After      string
	HTTP       *http.Client
}

func NewClient(userAgent, subreddits string, limit int) *Client {
	return &Client{
		UA:         userAgent,
		Subreddits: subreddits,
		Limit:      limit,
		HTTP:       &http.Client{Timeout: 15 * time.Second},
	}
}

type PostData struct {
	Title string `json:"title"`
	Self  string `json:"selftext"`
	Sub   string `json:"subreddit"`
	ID    string `json:"id"`
	Name  string `json:"name"`
}

type redditListing struct {
	Data struct {
		Children []struct {
			Data struct {
				Title    string `json:"title"`
				Self     string `json:"selftext"`
				Sub      string `json:"subreddit"`
				ID       string `json:"id"`
				Name     string `json:"name"`
			} `json:"data"`
		} `json:"children"`
		After string `json:"after"`
	} `json:"data"`
}

func (c *Client) FetchNew() ([]PostData, error) {
	url := fmt.Sprintf("https://www.reddit.com/r/%s/new.json?limit=%d", c.Subreddits, c.Limit)
	if c.After != "" {
		url += "&after=" + c.After
	}
	
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.UA)
	
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		switch resp.StatusCode {
		case 429:
			return nil, fmt.Errorf("status 429 (rate limited): Reddit is throttling requests. Headers: %v", resp.Header)
		case 403:
			return nil, fmt.Errorf("status 403 (forbidden): Check user agent or subreddit access")
		case 500, 502, 503:
			return nil, fmt.Errorf("status %d (server error): Reddit may be down", resp.StatusCode)
		default:
			return nil, fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
		}
	}
	
	var listing redditListing
	if err := json.NewDecoder(resp.Body).Decode(&listing); err != nil {
		return nil, err
	}
	
	c.After = listing.Data.After
	posts := make([]PostData, 0, len(listing.Data.Children))
	
	for _, child := range listing.Data.Children {
		post := PostData{
			Title: strings.TrimSpace(child.Data.Title),
			Self:  strings.TrimSpace(child.Data.Self),
			Sub:   child.Data.Sub,
			ID:    child.Data.ID,
			Name:  child.Data.Name,
		}
		posts = append(posts, post)
	}
	
	return posts, nil
}
