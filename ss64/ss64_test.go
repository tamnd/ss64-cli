package ss64_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tamnd/ss64-cli/ss64"
)

func testClient(ts *httptest.Server) *ss64.Client {
	cfg := ss64.DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return ss64.NewClient(cfg)
}

func TestGetSendsUserAgent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	cfg := ss64.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	c := ss64.NewClient(cfg)

	_, err := c.ListCommands(context.Background(), "bash")
	if err != nil {
		t.Fatal(err)
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	cfg := ss64.DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := ss64.NewClient(cfg)

	start := time.Now()
	_, err := c.ListCommands(context.Background(), "bash")
	if err != nil {
		t.Fatal(err)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestListCommandsParseIndex(t *testing.T) {
	indexHTML := `<!doctype html><html><body>
<table>
<tr>
<td><a href="grep.html">grep</a></td>
<td>Search files for text patterns</td>
</tr>
<tr>
<td><a href="awk.html">awk</a></td>
<td>Find and Replace text, database sort/validate/index</td>
</tr>
<tr>
<td>&nbsp;</td>
</tr>
<tr>
<td><a href="sed.html">sed</a></td>
<td>Stream Editor</td>
</tr>
</table>
</body></html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(indexHTML))
	}))
	defer srv.Close()

	c := testClient(srv)
	cmds, err := c.ListCommands(context.Background(), "bash")
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) < 3 {
		t.Fatalf("expected at least 3 commands, got %d: %v", len(cmds), cmds)
	}

	names := make(map[string]string)
	for _, cmd := range cmds {
		names[cmd.Name] = cmd.Description
	}

	if _, ok := names["grep"]; !ok {
		t.Error("expected grep in results")
	}
	if _, ok := names["awk"]; !ok {
		t.Error("expected awk in results")
	}
	if d := names["grep"]; !strings.Contains(d, "Search") {
		t.Errorf("grep description = %q, want to contain 'Search'", d)
	}
}

func TestGetCommandParsesPage(t *testing.T) {
	pageHTML := `<!doctype html><html><body>
<h1>grep</h1>
<p>Search file(s) for specific text.</p>
<pre>Syntax
      grep [options] PATTERN [FILE...]</pre>
</body></html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(pageHTML))
	}))
	defer srv.Close()

	c := testClient(srv)
	detail, err := c.GetCommand(context.Background(), "grep", "bash")
	if err != nil {
		t.Fatal(err)
	}
	if detail.Name != "grep" {
		t.Errorf("name = %q, want grep", detail.Name)
	}
	if !strings.Contains(detail.Description, "Search") {
		t.Errorf("description = %q, want to contain 'Search'", detail.Description)
	}
	if !strings.Contains(detail.Syntax, "grep") {
		t.Errorf("syntax = %q, want to contain 'grep'", detail.Syntax)
	}
}

func TestListCommandsURLField(t *testing.T) {
	indexHTML := `<!doctype html><html><body>
<table>
<tr>
<td><a href="ls.html">ls</a></td>
<td>List directory contents</td>
</tr>
</table>
</body></html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(indexHTML))
	}))
	defer srv.Close()

	c := testClient(srv)
	cmds, err := c.ListCommands(context.Background(), "bash")
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) == 0 {
		t.Fatal("expected at least one command")
	}
	cmd := cmds[0]
	if cmd.Name != "ls" {
		t.Errorf("name = %q, want ls", cmd.Name)
	}
	if !strings.Contains(cmd.URL, "ls.html") {
		t.Errorf("url = %q, want to contain ls.html", cmd.URL)
	}
	if cmd.Shell != "bash" {
		t.Errorf("shell = %q, want bash", cmd.Shell)
	}
}

func TestNoDuplicateCommands(t *testing.T) {
	indexHTML := `<!doctype html><html><body>
<table>
<tr>
<td><a href="bg.html">&amp;</a></td>
<td>Start a new process in the background</td>
</tr>
<tr>
<td><a href="bg.html">bg</a></td>
<td>Send to background</td>
</tr>
</table>
</body></html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(indexHTML))
	}))
	defer srv.Close()

	c := testClient(srv)
	cmds, err := c.ListCommands(context.Background(), "bash")
	if err != nil {
		t.Fatal(err)
	}
	// bg.html appears twice; only the first should be kept
	if len(cmds) != 1 {
		t.Errorf("got %d commands, want 1 (dedup bg.html)", len(cmds))
	}
}
