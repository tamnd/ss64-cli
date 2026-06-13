// Package ss64 is the library behind the ss64 command: the HTTP client,
// request shaping, and the typed data models for the SS64 command reference.
//
// SS64.com is a reference site for command-line commands across multiple shells.
// The Client fetches index pages and individual command pages, parses their HTML
// using stdlib strings only (no golang.org/x/net/html), and returns typed records.
package ss64

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultBaseURL = "https://ss64.com"

// DefaultUserAgent identifies the client to SS64.
const DefaultUserAgent = "ss64/dev (+https://github.com/tamnd/ss64-cli)"

// Config holds constructor parameters for Client.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   defaultBaseURL,
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Retries:   5,
		Timeout:   30 * time.Second,
	}
}

// Client talks to SS64 over HTTP.
type Client struct {
	http      *http.Client
	userAgent string
	baseURL   string
	rate      time.Duration
	retries   int
	last      time.Time
}

// NewClient returns a Client configured with cfg.
func NewClient(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}
	return &Client{
		http:      &http.Client{Timeout: cfg.Timeout},
		userAgent: cfg.UserAgent,
		baseURL:   strings.TrimRight(cfg.BaseURL, "/"),
		rate:      cfg.Rate,
		retries:   cfg.Retries,
	}
}

// shellPath maps a shell name to its URL path segment.
func shellPath(shell string) string {
	switch strings.ToLower(shell) {
	case "ps", "powershell":
		return "ps"
	case "cmd", "windows":
		return "cmd"
	case "osx", "macos", "mac":
		return "osx"
	default:
		return "bash"
	}
}

// Command is the record emitted for a command listing entry.
type Command struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Shell       string `json:"shell"`
	URL         string `json:"url"`
}

// CommandDetail is the record emitted for a full command page.
type CommandDetail struct {
	Name        string `json:"name"`
	Shell       string `json:"shell"`
	Description string `json:"description"`
	Syntax      string `json:"syntax"`
	URL         string `json:"url"`
}

// ListCommands fetches the index page for the given shell and returns all commands.
func (c *Client) ListCommands(ctx context.Context, shell string) ([]Command, error) {
	path := shellPath(shell)
	url := c.baseURL + "/" + path + "/"
	body, err := c.get(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", shell, err)
	}
	return parseIndex(string(body), shell, c.baseURL+"/"+path+"/"), nil
}

// GetCommand fetches the individual page for a command in the given shell.
func (c *Client) GetCommand(ctx context.Context, name, shell string) (CommandDetail, error) {
	path := shellPath(shell)
	pageURL := c.baseURL + "/" + path + "/" + name + ".html"
	body, err := c.get(ctx, pageURL)
	if err != nil {
		return CommandDetail{}, fmt.Errorf("cmd %s/%s: %w", shell, name, err)
	}
	detail := parsePage(string(body), name, shell, pageURL)
	return detail, nil
}

// ─── HTML parsing ────────────────────────────────────────────────────────────

// parseIndex parses the shell index page HTML and returns Command records.
// The index has rows of <td><a href="cmd.html">cmd</a></td><td>description</td>
// We iterate through lines looking for anchor hrefs ending in .html followed
// by a description td.
func parseIndex(html, shell, baseURL string) []Command {
	var cmds []Command
	seen := map[string]bool{}

	lines := strings.Split(html, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		// Match lines like: <td><a href="grep.html">grep</a></td>
		if !strings.Contains(line, `href="`) || !strings.Contains(line, ".html") {
			continue
		}
		href := extractAttr(line, "href")
		if href == "" || !strings.HasSuffix(href, ".html") {
			continue
		}
		// Skip non-command pages (syntax.html, index pages, etc.)
		if strings.Contains(href, "/") || strings.HasPrefix(href, "#") {
			continue
		}

		name := strings.TrimSuffix(href, ".html")
		// Skip alphabetical anchors like syntax.html, etc.
		if name == "" || name == "syntax" || name == "index" {
			continue
		}
		if seen[name] {
			continue
		}

		// The link text is the display name (may differ, e.g. & → &amp;)
		linkText := extractTagContent(line, "a")
		linkText = decodeEntities(linkText)
		if linkText == "" {
			linkText = name
		}

		// Look at the next non-empty line for the description td
		desc := ""
		for j := i + 1; j < len(lines) && j <= i+3; j++ {
			next := strings.TrimSpace(lines[j])
			if next == "" || next == "<td>&nbsp;</td>" || next == "<td> </td>" {
				continue
			}
			if strings.HasPrefix(next, "<td>") && !strings.Contains(next, `href="`) {
				inner := extractTagContent(next, "td")
				inner = decodeEntities(stripTags(inner))
				inner = strings.TrimSpace(inner)
				if inner != "" && inner != " " {
					desc = inner
				}
			}
			break
		}

		seen[name] = true
		cmds = append(cmds, Command{
			Name:        linkText,
			Description: desc,
			Shell:       shell,
			URL:         baseURL + href,
		})
	}
	return cmds
}

// parsePage extracts description, syntax, and examples from a command page.
func parsePage(html, name, shell, pageURL string) CommandDetail {
	// Description: first <p> after the <h1>
	desc := extractFirstParagraph(html)
	desc = decodeEntities(stripTags(desc))
	desc = strings.TrimSpace(desc)

	// Syntax: content of first <pre> block
	syntax := extractFirstPre(html)
	syntax = decodeEntities(stripTags(syntax))
	syntax = strings.TrimSpace(syntax)

	return CommandDetail{
		Name:        name,
		Shell:       shell,
		Description: desc,
		Syntax:      syntax,
		URL:         pageURL,
	}
}

// extractAttr extracts the value of an HTML attribute from a tag string.
// e.g. extractAttr(`<a href="foo.html">`, "href") → "foo.html"
func extractAttr(s, attr string) string {
	needle := attr + `="`
	idx := strings.Index(s, needle)
	if idx < 0 {
		return ""
	}
	rest := s[idx+len(needle):]
	end := strings.Index(rest, `"`)
	if end < 0 {
		return ""
	}
	return rest[:end]
}

// extractTagContent returns the inner content of the first occurrence of tag.
// e.g. extractTagContent("<td>hello</td>", "td") → "hello"
func extractTagContent(s, tag string) string {
	open := "<" + tag
	close := "</" + tag + ">"
	start := strings.Index(s, open)
	if start < 0 {
		return ""
	}
	// skip to end of opening tag
	gt := strings.Index(s[start:], ">")
	if gt < 0 {
		return ""
	}
	inner := s[start+gt+1:]
	end := strings.Index(inner, close)
	if end < 0 {
		return inner
	}
	return inner[:end]
}

// extractFirstParagraph returns the inner HTML of the first <p> tag.
func extractFirstParagraph(html string) string {
	idx := strings.Index(html, "<p>")
	if idx < 0 {
		idx = strings.Index(html, "<p ")
		if idx < 0 {
			return ""
		}
	}
	rest := html[idx:]
	gt := strings.Index(rest, ">")
	if gt < 0 {
		return ""
	}
	inner := rest[gt+1:]
	end := strings.Index(inner, "</p>")
	if end < 0 {
		return inner
	}
	return inner[:end]
}

// extractFirstPre returns the inner content of the first <pre> block.
func extractFirstPre(html string) string {
	idx := strings.Index(html, "<pre>")
	if idx < 0 {
		idx = strings.Index(html, "<pre ")
		if idx < 0 {
			return ""
		}
	}
	rest := html[idx:]
	gt := strings.Index(rest, ">")
	if gt < 0 {
		return ""
	}
	inner := rest[gt+1:]
	end := strings.Index(inner, "</pre>")
	if end < 0 {
		return inner
	}
	return inner[:end]
}

// stripTags removes HTML tags from s.
func stripTags(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// decodeEntities decodes common HTML entities.
func decodeEntities(s string) string {
	s = strings.ReplaceAll(s, "&amp;", "&")
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = strings.ReplaceAll(s, "&quot;", `"`)
	s = strings.ReplaceAll(s, "&#39;", "'")
	s = strings.ReplaceAll(s, "&apos;", "'")
	s = strings.ReplaceAll(s, "&bull;", "•")
	s = strings.ReplaceAll(s, "&middot;", "·")
	s = strings.ReplaceAll(s, "&nbsp;", " ")
	s = strings.ReplaceAll(s, " ", " ")
	// bullet character in descriptions
	s = strings.ReplaceAll(s, "•", "")
	s = strings.TrimRight(s, " •·")
	return s
}

// ─── HTTP ─────────────────────────────────────────────────────────────────────

func (c *Client) get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "text/html,*/*")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	if c.rate <= 0 {
		return
	}
	if wait := c.rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
