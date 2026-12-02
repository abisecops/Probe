package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed web/index.html
var assets embed.FS

type Result struct {
	URL        string `json:"url"`
	Host       string `json:"host"`
	Status     int    `json:"status"`
	StatusText string `json:"status_text"`
	LatencyMS  int64  `json:"latency_ms"`
	Title      string `json:"title,omitempty"`
	Error      string `json:"error,omitempty"`
}

type Scan struct {
	ID        string   `json:"id"`
	Status    string   `json:"status"`
	Total     int      `json:"total"`
	Completed int      `json:"completed"`
	Results   []Result `json:"results"`
}

type Server struct {
	mu     sync.RWMutex
	scans  map[string]*Scan
	client *http.Client
}

type scanRequest struct {
	Targets []string `json:"targets"`
}

func newServer() *Server {
	return &Server{
		scans: map[string]*Scan{},
		client: &http.Client{
			Timeout: 8 * time.Second,
			CheckRedirect: func(r *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return errors.New("too many redirects")
				}
				return nil
			},
		},
	}
}

func normalize(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("empty target")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return "", errors.New("use a valid HTTP(S) URL without credentials")
	}
	u.Fragment = ""
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), nil
}

func normalizeAll(items []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, item := range items {
		if strings.TrimSpace(item) == "" {
			continue
		}
		v, err := normalize(item)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", item, err)
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("add at least one valid target")
	}
	if len(out) > 100 {
		return nil, errors.New("maximum 100 targets per assessment")
	}
	return out, nil
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, assets, "web/index.html")
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/scans", s.create)
	mux.HandleFunc("GET /api/scans/{id}", s.get)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req scanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	targets, err := normalizeAll(req.Targets)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	id := fmt.Sprintf("%d", time.Now().UnixNano())
	scan := &Scan{ID: id, Status: "running", Total: len(targets), Results: []Result{}}
	s.mu.Lock()
	s.scans[id] = scan
	s.mu.Unlock()
	go s.run(id, targets)
	writeJSON(w, http.StatusAccepted, scan)
}

func (s *Server) get(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	scan, ok := s.scans[r.PathValue("id")]
	if !ok {
		s.mu.RUnlock()
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "scan not found"})
		return
	}
	copy := *scan
	copy.Results = append([]Result(nil), scan.Results...)
	s.mu.RUnlock()
	sort.Slice(copy.Results, func(i, j int) bool {
		return copy.Results[i].URL < copy.Results[j].URL
	})
	writeJSON(w, http.StatusOK, copy)
}

func (s *Server) run(id string, targets []string) {
	jobs := make(chan string)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for target := range jobs {
				result := s.probe(target)
				s.mu.Lock()
				scan := s.scans[id]
				scan.Results = append(scan.Results, result)
				scan.Completed++
				s.mu.Unlock()
			}
		}()
	}
	for _, target := range targets {
		jobs <- target
	}
	close(jobs)
	wg.Wait()
	s.mu.Lock()
	s.scans[id].Status = "completed"
	s.mu.Unlock()
}

func (s *Server) probe(target string) Result {
	start := time.Now()
	u, _ := url.Parse(target)
	result := Result{URL: target, Host: u.Host}
	req, _ := http.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("User-Agent", "Probe/2.0 authorized-asset-check")
	resp, err := s.client.Do(req)
	result.LatencyMS = time.Since(start).Milliseconds()
	if err != nil {
		result.Error = err.Error()
		return result
	}
	defer resp.Body.Close()
	result.Status = resp.StatusCode
	result.StatusText = resp.Status
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 65536))
	bodyText := string(body)
	lower := strings.ToLower(bodyText)
	startTitle := strings.Index(lower, "<title>")
	if startTitle >= 0 {
		startTitle += len("<title>")
		endTitle := strings.Index(lower[startTitle:], "</title>")
		if endTitle >= 0 {
			result.Title = strings.Join(strings.Fields(bodyText[startTitle:startTitle+endTitle]), " ")
			if len(result.Title) > 120 {
				result.Title = result.Title[:117] + "..."
			}
		}
	}
	return result
}

func main() {
	addr := os.Getenv("PROBE_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	log.Printf("Probe dashboard: http://%s", addr)
	log.Fatal(http.ListenAndServe(addr, newServer().handler()))
}
