package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// webClient only connects to public addresses, so a page the model fetches
// cannot be used to reach services on this machine or the local network.
// The check runs on every connection, including redirects.
func webClient() *http.Client {
	d := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || blockedIP(ip) {
				return fmt.Errorf("blocked non-public address %s", host)
			}
			return nil
		},
	}
	return &http.Client{
		Timeout:   25 * time.Second,
		Transport: &http.Transport{DialContext: d.DialContext, ForceAttemptHTTP2: true},
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

func blockedIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast()
}

var (
	reScript = regexp.MustCompile(`(?is)<(script|style|noscript|svg)[^>]*>.*?</(script|style|noscript|svg)>`)
	reTag    = regexp.MustCompile(`(?s)<[^>]*>`)
	reSpace  = regexp.MustCompile(`[ \t]+`)
	reBlank  = regexp.MustCompile(`\n{2,}`)
	reBlock  = regexp.MustCompile(`(?i)</?(p|div|br|li|tr|h[1-6]|section|article)[^>]*>`)
)

func htmlToText(s string) string {
	s = reScript.ReplaceAllString(s, " ")
	s = reBlock.ReplaceAllString(s, "\n")
	s = reTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	s = reSpace.ReplaceAllString(s, " ")
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.TrimSpace(reBlank.ReplaceAllString(strings.Join(lines, "\n"), "\n"))
}

func fetchURL(ctx context.Context, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("give a full http(s) URL")
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Phantom/1.0)")
	resp, err := webClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("server returned %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	text := string(b)
	if ct := resp.Header.Get("Content-Type"); strings.Contains(ct, "html") || strings.HasPrefix(strings.TrimSpace(text), "<") {
		text = htmlToText(text)
	}
	if len(text) > 24<<10 {
		text = text[:24<<10] + "\n... (page truncated)"
	}
	return text, nil
}

var reDDG = regexp.MustCompile(`(?s)<a[^>]+class="result__a"[^>]+href="([^"]+)"[^>]*>(.*?)</a>.*?(?:class="result__snippet"[^>]*>(.*?)</a>)?`)

// webSearch uses a SearXNG instance when PHANTOM_SEARXNG is set, otherwise
// DuckDuckGo's HTML endpoint.
func webSearch(ctx context.Context, q string) (string, error) {
	if q == "" {
		return "", errors.New("empty query")
	}
	if base := os.Getenv("PHANTOM_SEARXNG"); base != "" {
		return searxng(ctx, strings.TrimRight(base, "/"), q)
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://html.duckduckgo.com/html/?q="+url.QueryEscape(q), nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Phantom/1.0)")
	resp, err := webClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("search failed: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	var out []string
	for _, m := range reDDG.FindAllStringSubmatch(string(b), 8) {
		link := html.UnescapeString(m[1])
		if u, err := url.Parse(link); err == nil && u.Query().Get("uddg") != "" {
			link = u.Query().Get("uddg")
		}
		out = append(out, fmt.Sprintf("%d. %s\n   %s\n   %s", len(out)+1, htmlToText(m[2]), link, htmlToText(m[3])))
	}
	if len(out) == 0 {
		return "", errors.New("no results (the search page may have changed or blocked the request; set PHANTOM_SEARXNG to use your own SearXNG)")
	}
	return strings.Join(out, "\n"), nil
}

func searxng(ctx context.Context, base, q string) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/search?format=json&q="+url.QueryEscape(q), nil)
	resp, err := (&http.Client{Timeout: 25 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var r struct {
		Results []struct{ Title, URL, Content string } `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&r); err != nil {
		return "", err
	}
	var out []string
	for i, x := range r.Results {
		if i >= 8 {
			break
		}
		out = append(out, fmt.Sprintf("%d. %s\n   %s\n   %s", i+1, x.Title, x.URL, x.Content))
	}
	if len(out) == 0 {
		return "no results", nil
	}
	return strings.Join(out, "\n"), nil
}

func webTools() []Tool {
	return []Tool{
		{
			Name: "web_search", Description: "Search the web. Returns titles, links and snippets. Follow up with fetch_url to read a page.",
			Props: map[string]any{"query": prop("string", "Search query")}, Required: []string{"query"},
			Run: func(ctx context.Context, a map[string]any) (string, error) { return webSearch(ctx, strArg(a, "query")) },
		},
		{
			Name: "fetch_url", Description: "Download a web page and return its text.",
			Props: map[string]any{"url": prop("string", "Full http(s) URL")}, Required: []string{"url"},
			Run: func(ctx context.Context, a map[string]any) (string, error) { return fetchURL(ctx, strArg(a, "url")) },
		},
	}
}
