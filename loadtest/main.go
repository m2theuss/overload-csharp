package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	mrand "math/rand"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	ansiRed   = "\033[31m"
	ansiGreen = "\033[32m"
	ansiReset = "\033[0m"

	warmupPoolSize     = 50
	warmupRatePerSec   = 10
	maxAuthPoolSize    = 500
	maxOnboardingRPS   = 30
	collapseWindowSecs = 3.0
	collapseTickCount  = 6 // 6 * 500ms = 3s sustained
)

type Config struct {
	BaseURL       string
	Port          int
	StartVUs      int
	StepVUs       int
	UPC           int
	StageDuration time.Duration
	Timeout       time.Duration
	Quiet         bool
	Verbose       bool
}

type StageMetrics struct {
	Stage         int
	VUs           int
	Duration      time.Duration
	TotalReqs     int64
	SuccessReqs   int64
	ClientErrReqs int64
	ServerErrReqs int64
	NetworkErrs   int64
	RPS           float64
	AvgMs         float64
	P50Ms         float64
	P95Ms         float64
	P99Ms         float64
	MaxMs         float64
	ServerErrPct  float64
	ClientErrPct  float64
	StatusCodes   map[int]int64
}

type EndpointStat struct {
	Count      int64
	ClientErrs int64
	ServerErrs int64
	TotalNs    int64
}

type CollapseMilestone struct {
	Recorded         bool
	TimeUntilFailure time.Duration
	VUsAtCollapse    int64
	RPSAtCollapse    float64
	Reason           string
}

type authSession struct {
	mu             sync.Mutex
	username       string
	email          string
	password       string
	token          string
	exercises      []int
	routines       []int
	pairedRoutines []int
	pairedSet      map[string]bool
	exSeq          int64
	rtSeq          int64
}

type authPool struct {
	mu       sync.RWMutex
	sessions []*authSession
	maxSize  int
}

func newAuthPool(maxSize int) *authPool {
	return &authPool{
		sessions: make([]*authSession, 0, maxSize),
		maxSize:  maxSize,
	}
}

func (p *authPool) add(s *authSession) {
	p.mu.Lock()
	if len(p.sessions) >= p.maxSize {
		// Evict oldest session to cap pool size
		copy(p.sessions, p.sessions[1:])
		p.sessions[len(p.sessions)-1] = s
	} else {
		p.sessions = append(p.sessions, s)
	}
	p.mu.Unlock()
}

func (p *authPool) random(rng *mrand.Rand) *authSession {
	p.mu.RLock()
	n := len(p.sessions)
	if n == 0 {
		p.mu.RUnlock()
		return nil
	}
	s := p.sessions[rng.Intn(n)]
	p.mu.RUnlock()
	return s
}

func (p *authPool) len() int {
	p.mu.RLock()
	n := len(p.sessions)
	p.mu.RUnlock()
	return n
}

var (
	targetMuscles = []string{
		"Chest", "Back", "Shoulders", "Biceps", "Triceps",
		"Forearms", "Abs", "Quads", "Hamstrings", "Glutes", "Calves",
	}
	exerciseTypes = []string{"Machine", "FreeWeight", "Bodyweight", "Cable"}
	globalSeq     atomic.Int64
)

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]),
		hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16]),
	)
}

type collector struct {
	mu          sync.Mutex
	latenciesNs []int64
	statusCodes map[int]int64
	endpoints   map[string]*EndpointStat
	totalReqs   atomic.Int64
	successReqs atomic.Int64
	clientErrs  atomic.Int64
	serverErrs  atomic.Int64
	networkErrs atomic.Int64
}

func newCollector() *collector {
	return &collector{
		latenciesNs: make([]int64, 0, 16384),
		statusCodes: make(map[int]int64),
		endpoints:   make(map[string]*EndpointStat),
	}
}

func (c *collector) record(endpoint string, status int, durNs int64, netErr bool) {
	c.totalReqs.Add(1)
	isClientErr := false
	isServerErr := false

	if netErr {
		c.networkErrs.Add(1)
		isServerErr = true
	} else if status >= 500 {
		c.serverErrs.Add(1)
		isServerErr = true
	} else if status >= 400 {
		c.clientErrs.Add(1)
		isClientErr = true
	} else {
		c.successReqs.Add(1)
	}

	c.mu.Lock()
	c.latenciesNs = append(c.latenciesNs, durNs)
	if !netErr {
		c.statusCodes[status]++
	} else {
		c.statusCodes[0]++
	}
	ep, ok := c.endpoints[endpoint]
	if !ok {
		ep = &EndpointStat{}
		c.endpoints[endpoint] = ep
	}
	ep.Count++
	ep.TotalNs += durNs
	if isClientErr {
		ep.ClientErrs++
	}
	if isServerErr {
		ep.ServerErrs++
	}
	c.mu.Unlock()
}

func percentile(sorted []int64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Ceil((p/100.0)*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return float64(sorted[idx]) / 1e6
}

func (c *collector) summarize(stage, vus int, elapsed time.Duration) StageMetrics {
	c.mu.Lock()
	lats := make([]int64, len(c.latenciesNs))
	copy(lats, c.latenciesNs)
	codes := make(map[int]int64, len(c.statusCodes))
	for k, v := range c.statusCodes {
		codes[k] = v
	}
	c.mu.Unlock()

	sort.Slice(lats, func(i, j int) bool { return lats[i] < lats[j] })

	var sumNs int64
	var maxNs int64
	for _, l := range lats {
		sumNs += l
		if l > maxNs {
			maxNs = l
		}
	}

	total := c.totalReqs.Load()
	secs := elapsed.Seconds()
	if secs <= 0 {
		secs = 1
	}

	var avgMs float64
	if len(lats) > 0 {
		avgMs = (float64(sumNs) / float64(len(lats))) / 1e6
	}

	srvFailCount := c.serverErrs.Load() + c.networkErrs.Load()
	cliErrCount := c.clientErrs.Load()
	var srvErrPct, cliErrPct float64
	if total > 0 {
		srvErrPct = (float64(srvFailCount) / float64(total)) * 100.0
		cliErrPct = (float64(cliErrCount) / float64(total)) * 100.0
	}

	return StageMetrics{
		Stage:         stage,
		VUs:           vus,
		Duration:      elapsed,
		TotalReqs:     total,
		SuccessReqs:   c.successReqs.Load(),
		ClientErrReqs: cliErrCount,
		ServerErrReqs: c.serverErrs.Load(),
		NetworkErrs:   c.networkErrs.Load(),
		RPS:           float64(total) / secs,
		AvgMs:         avgMs,
		P50Ms:         percentile(lats, 50),
		P95Ms:         percentile(lats, 95),
		P99Ms:         percentile(lats, 99),
		MaxMs:         float64(maxNs) / 1e6,
		ServerErrPct:  srvErrPct,
		ClientErrPct:  cliErrPct,
		StatusCodes:   codes,
	}
}

func doRequest(ctx context.Context, client *http.Client, method, url, token string, payload any) (int, []byte, int64, bool) {
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, 0, true
		}
		body = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return 0, nil, 0, true
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	start := time.Now()
	resp, err := client.Do(req)
	dur := time.Since(start).Nanoseconds()
	if err != nil {
		return 0, nil, dur, true
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, respBody, dur, false
}

func registerAndLogin(ctx context.Context, client *http.Client, baseURL string, col *collector) *authSession {
	uid := newUUID()
	seq := globalSeq.Add(1)
	username := fmt.Sprintf("u_%d_%s", seq, uid[:8])
	email := fmt.Sprintf("%s_%d@overload.local", uid, seq)
	password := fmt.Sprintf("Pass#%s!", uid[:12])

	regPayload := map[string]any{
		"FirstName": "Load",
		"LastName":  fmt.Sprintf("User%d", seq),
		"Username":  username,
		"Email":     email,
		"Password":  password,
		"BirthDate": "1995-08-25",
	}
	code, _, dur, netErr := doRequest(ctx, client, http.MethodPost, baseURL+"/api/user", "", regPayload)
	if col != nil {
		col.record("POST /api/user", code, dur, netErr)
	}
	if netErr || code >= 400 {
		return nil
	}

	loginPayload := map[string]any{
		"Email":    email,
		"Username": "",
		"Password": password,
	}
	code, body, dur, netErr := doRequest(ctx, client, http.MethodPost, baseURL+"/api/auth/login", "", loginPayload)
	if col != nil {
		col.record("POST /api/auth/login", code, dur, netErr)
	}
	if netErr || code != http.StatusOK {
		return nil
	}

	var tokenResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &tokenResp); err != nil || tokenResp.Token == "" {
		return nil
	}

	return &authSession{
		username:  username,
		email:     email,
		password:  password,
		token:     tokenResp.Token,
		pairedSet: make(map[string]bool),
	}
}

func runActiveJourney(ctx context.Context, client *http.Client, baseURL string, col *collector, session *authSession, rng *mrand.Rand) {
	if session == nil {
		return
	}

	session.mu.Lock()
	token := session.token
	var exCopy []int
	if len(session.exercises) > 0 {
		exCopy = make([]int, len(session.exercises))
		copy(exCopy, session.exercises)
	}
	var rtCopy []int
	if len(session.routines) > 0 {
		rtCopy = make([]int, len(session.routines))
		copy(rtCopy, session.routines)
	}
	var pairedCopy []int
	if len(session.pairedRoutines) > 0 {
		pairedCopy = make([]int, len(session.pairedRoutines))
		copy(pairedCopy, session.pairedRoutines)
	}
	session.mu.Unlock()

	bucket := rng.Intn(100)
	switch {
	case bucket < 70:
		// 70% Reads
		readRoll := rng.Intn(100)
		switch {
		case readRoll < 35:
			code, body, dur, netErr := doRequest(ctx, client, http.MethodGet, baseURL+"/api/exercises", token, nil)
			col.record("GET /api/exercises", code, dur, netErr)
			if !netErr && code == http.StatusOK {
				var list []struct {
					ID int `json:"id"`
				}
				if json.Unmarshal(body, &list) == nil {
					ids := make([]int, 0, len(list))
					for _, item := range list {
						ids = append(ids, item.ID)
					}
					session.mu.Lock()
					session.exercises = ids
					session.mu.Unlock()
				}
			}
		case readRoll < 70:
			code, body, dur, netErr := doRequest(ctx, client, http.MethodGet, baseURL+"/api/routines", token, nil)
			col.record("GET /api/routines", code, dur, netErr)
			if !netErr && code == http.StatusOK {
				var list []struct {
					ID int `json:"id"`
				}
				if json.Unmarshal(body, &list) == nil {
					ids := make([]int, 0, len(list))
					for _, item := range list {
						ids = append(ids, item.ID)
					}
					session.mu.Lock()
					session.routines = ids
					session.mu.Unlock()
				}
			}
		case readRoll < 85 || len(pairedCopy) == 0:
			code, _, dur, netErr := doRequest(ctx, client, http.MethodGet, baseURL+"/api/user/info", token, nil)
			col.record("GET /api/user/info", code, dur, netErr)
		default:
			rtID := pairedCopy[rng.Intn(len(pairedCopy))]
			url := fmt.Sprintf("%s/api/routines/%d/exercises", baseURL, rtID)
			code, _, dur, netErr := doRequest(ctx, client, http.MethodGet, url, token, nil)
			col.record("GET /api/routines/{id}/exercises", code, dur, netErr)
		}

	case bucket < 90:
		// 20% Writes
		writeRoll := rng.Intn(100)
		switch {
		case writeRoll < 35:
			seq := atomic.AddInt64(&session.exSeq, 1)
			payload := map[string]any{
				"name":     fmt.Sprintf("ex_%s_%d", newUUID()[:8], seq),
				"muscle":   targetMuscles[rng.Intn(len(targetMuscles))],
				"type":     exerciseTypes[rng.Intn(len(exerciseTypes))],
				"isPublic": rng.Intn(2) == 0,
			}
			code, _, dur, netErr := doRequest(ctx, client, http.MethodPost, baseURL+"/api/exercises", token, payload)
			col.record("POST /api/exercises", code, dur, netErr)

		case writeRoll < 65:
			seq := atomic.AddInt64(&session.rtSeq, 1)
			payload := map[string]any{
				"name":     fmt.Sprintf("rt_%s_%d", newUUID()[:8], seq),
				"day":      1 + rng.Intn(6),
				"isPublic": rng.Intn(2) == 0,
			}
			code, _, dur, netErr := doRequest(ctx, client, http.MethodPost, baseURL+"/api/routines", token, payload)
			col.record("POST /api/routines", code, dur, netErr)

		case writeRoll < 85 && len(exCopy) > 0:
			exID := exCopy[rng.Intn(len(exCopy))]
			payload := map[string]any{
				"muscle":   targetMuscles[rng.Intn(len(targetMuscles))],
				"isPublic": rng.Intn(2) == 0,
			}
			url := fmt.Sprintf("%s/api/exercises/%d", baseURL, exID)
			code, _, dur, netErr := doRequest(ctx, client, http.MethodPatch, url, token, payload)
			col.record("PATCH /api/exercises/{id}", code, dur, netErr)

		case len(rtCopy) > 0 && len(exCopy) > 0:
			rtID := rtCopy[rng.Intn(len(rtCopy))]
			exID := exCopy[rng.Intn(len(exCopy))]
			pairKey := fmt.Sprintf("%d:%d", rtID, exID)

			session.mu.Lock()
			alreadyPaired := session.pairedSet[pairKey]
			if !alreadyPaired {
				session.pairedSet[pairKey] = true
			}
			session.mu.Unlock()

			if !alreadyPaired {
				payload := map[string]any{
					"id":         0,
					"exerciseId": exID,
					"order":      1 + rng.Intn(3),
					"sets":       1 + rng.Intn(5),
					"reps":       6 + rng.Intn(15),
				}
				url := fmt.Sprintf("%s/api/routines/%d/exercises", baseURL, rtID)
				code, _, dur, netErr := doRequest(ctx, client, http.MethodPost, url, token, payload)
				col.record("POST /api/routines/{id}/exercises", code, dur, netErr)
				if !netErr && code < 400 {
					session.mu.Lock()
					session.pairedRoutines = append(session.pairedRoutines, rtID)
					session.mu.Unlock()
				}
			} else {
				seq := atomic.AddInt64(&session.exSeq, 1)
				payload := map[string]any{
					"name":     fmt.Sprintf("ex_%s_%d", newUUID()[:8], seq),
					"muscle":   targetMuscles[rng.Intn(len(targetMuscles))],
					"type":     exerciseTypes[rng.Intn(len(exerciseTypes))],
					"isPublic": rng.Intn(2) == 0,
				}
				code, _, dur, netErr := doRequest(ctx, client, http.MethodPost, baseURL+"/api/exercises", token, payload)
				col.record("POST /api/exercises", code, dur, netErr)
			}

		default:
			seq := atomic.AddInt64(&session.exSeq, 1)
			payload := map[string]any{
				"name":     fmt.Sprintf("ex_%s_%d", newUUID()[:8], seq),
				"muscle":   targetMuscles[rng.Intn(len(targetMuscles))],
				"type":     exerciseTypes[rng.Intn(len(exerciseTypes))],
				"isPublic": rng.Intn(2) == 0,
			}
			code, _, dur, netErr := doRequest(ctx, client, http.MethodPost, baseURL+"/api/exercises", token, payload)
			col.record("POST /api/exercises", code, dur, netErr)
		}

	default:
		// 10% Self-Cleanup (DELETE spare exercises created during the test)
		var delID int
		session.mu.Lock()
		if len(session.exercises) > 1 {
			delID = session.exercises[0]
			session.exercises = session.exercises[1:]
		}
		session.mu.Unlock()

		if delID > 0 {
			url := fmt.Sprintf("%s/api/exercises/%d", baseURL, delID)
			code, _, dur, netErr := doRequest(ctx, client, http.MethodDelete, url, token, nil)
			col.record("DELETE /api/exercises/{id}", code, dur, netErr)
		} else {
			code, body, dur, netErr := doRequest(ctx, client, http.MethodGet, baseURL+"/api/exercises", token, nil)
			col.record("GET /api/exercises", code, dur, netErr)
			if !netErr && code == http.StatusOK {
				var list []struct {
					ID int `json:"id"`
				}
				if json.Unmarshal(body, &list) == nil {
					ids := make([]int, 0, len(list))
					for _, item := range list {
						ids = append(ids, item.ID)
					}
					session.mu.Lock()
					session.exercises = ids
					session.mu.Unlock()
				}
			}
		}
	}
}

func executeStep(ctx context.Context, client *http.Client, baseURL string, col *collector, pool *authPool, onboardTokens <-chan struct{}, rng *mrand.Rand) {
	// 5% Continuous Onboarding (capped at max 30 req/s) vs 95% Active App Usage
	if rng.Intn(100) < 5 {
		select {
		case <-onboardTokens:
			if s := registerAndLogin(ctx, client, baseURL, col); s != nil {
				pool.add(s)
			}
			return
		default:
			// Onboarding rate cap reached; execute active usage instead
		}
	}

	session := pool.random(rng)
	if session == nil {
		if s := registerAndLogin(ctx, client, baseURL, col); s != nil {
			pool.add(s)
		}
		return
	}
	runActiveJourney(ctx, client, baseURL, col, session, rng)
}

func printUsage() {
	fmt.Println("Overload-CSharp Load Generator")
	fmt.Println()
	fmt.Println("Usage:")
	fmt.Println("  loadtest.exe (-url <base-url> | -p <port>) (-q | -v) [options]")
	fmt.Println()
	fmt.Println("Required Target (choose one):")
	fmt.Println("  -url string          Target base URL (e.g., http://localhost:5071)")
	fmt.Println("  -p int               Target localhost port shortcut (e.g., -p 5071 -> http://localhost:5071)")
	fmt.Println()
	fmt.Println("Required Output Mode (choose one):")
	fmt.Println("  -q                   Quiet mode: single dynamic status line updated every 500ms")
	fmt.Println("  -v                   Verbose mode: detailed stage transitions and live status lines")
	fmt.Println()
	fmt.Println("Optional Tuning Flags:")
	fmt.Println("  --upc int            Fixed target requests/users per second until Ctrl+C (0 = step-scaling, default 0)")
	fmt.Println("  -start-vus int       Initial concurrent virtual users (default 10)")
	fmt.Println("  -step-vus int        Virtual users added per stage (default 25)")
	fmt.Println("  -stage-duration dur  Duration of each concurrency stage (default 15s)")
	fmt.Println("  -timeout dur         HTTP request timeout (default 10s)")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  ./loadtest.exe -p 5071 -q")
	fmt.Println("  ./loadtest.exe -p 5071 -q --upc 1000")
	fmt.Println("  ./loadtest.exe -url http://localhost:5071 -v")
	fmt.Println("  ./loadtest.exe -p 5000 -q -start-vus 20 -step-vus 50 -stage-duration 10s")
}

func checkConnection(client *http.Client, baseURL string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/health", nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return true
}

func warmupUsers(ctx context.Context, client *http.Client, baseURL string, pool *authPool, quiet bool) bool {
	ticker := time.NewTicker(time.Second / warmupRatePerSec)
	defer ticker.Stop()

	for i := 1; i <= warmupPoolSize; i++ {
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
		if s := registerAndLogin(ctx, client, baseURL, nil); s != nil {
			pool.add(s)
		}
		if quiet {
			fmt.Printf("\r[WARM-UP] Registering base user pool: %d/%d (Pool ready: %d)   ", i, warmupPoolSize, pool.len())
		} else {
			fmt.Printf("\r[Warm-up] Progress: %d/%d users authenticated   ", i, warmupPoolSize)
		}
	}
	fmt.Printf("\r%-80s\r", "")
	fmt.Printf("[Warm-up] Complete: %d authenticated users in pool\n", pool.len())
	return pool.len() > 0
}

func main() {
	cfg := Config{}
	flag.StringVar(&cfg.BaseURL, "url", "", "Target base URL")
	flag.IntVar(&cfg.Port, "p", 0, "Target localhost port")
	flag.BoolVar(&cfg.Quiet, "q", false, "Quiet single-line live mode")
	flag.BoolVar(&cfg.Verbose, "v", false, "Verbose stage-by-stage live mode")
	flag.IntVar(&cfg.UPC, "upc", 0, "Fixed target requests/users per second until Ctrl+C (0 = step-scaling)")
	flag.IntVar(&cfg.StartVUs, "start-vus", 10, "Initial concurrent virtual users")
	flag.IntVar(&cfg.StepVUs, "step-vus", 25, "Virtual users added per stage")
	flag.DurationVar(&cfg.StageDuration, "stage-duration", 15*time.Second, "Duration of each concurrency stage")
	flag.DurationVar(&cfg.Timeout, "timeout", 10*time.Second, "HTTP request timeout")
	flag.Usage = printUsage
	flag.Parse()

	hasTarget := (cfg.BaseURL != "") != (cfg.Port > 0)
	hasMode := cfg.Quiet != cfg.Verbose
	if len(os.Args) <= 1 || !hasTarget || !hasMode {
		printUsage()
		os.Exit(1)
	}

	if cfg.Port > 0 {
		cfg.BaseURL = fmt.Sprintf("http://localhost:%d", cfg.Port)
	} else {
		cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	}

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:        2000,
		MaxIdleConnsPerHost: 2000,
		MaxConnsPerHost:     0,
		IdleConnTimeout:     90 * time.Second,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   cfg.Timeout,
	}

	if !checkConnection(client, cfg.BaseURL) {
		fmt.Printf("%sThere is no connection%s\n", ansiRed, ansiReset)
		os.Exit(1)
	}
	fmt.Printf("%sConnection established%s\n", ansiGreen, ansiReset)

	rootCtx, cancelRoot := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancelRoot()

	pool := newAuthPool(maxAuthPoolSize)
	if !warmupUsers(rootCtx, client, cfg.BaseURL, pool, cfg.Quiet) {
		if rootCtx.Err() == nil {
			fmt.Printf("%sWarm-up failed: unable to authenticate base users%s\n", ansiRed, ansiReset)
			os.Exit(1)
		}
		return
	}

	// Global onboarding rate limiter (max 30 req/s)
	onboardTokens := make(chan struct{}, maxOnboardingRPS)
	go func() {
		ticker := time.NewTicker(time.Second / maxOnboardingRPS)
		defer ticker.Stop()
		for {
			select {
			case <-rootCtx.Done():
				return
			case <-ticker.C:
				select {
				case onboardTokens <- struct{}{}:
				default:
				}
			}
		}
	}()

	testStart := time.Now()
	var stages []StageMetrics
	globalEndpoints := make(map[string]*EndpointStat)
	globalStatusCodes := make(map[int]int64)
	var totalTestReqs int64
	var totalSuccessReqs int64
	var totalClientErrs int64
	var totalServerFails int64
	var totalTestDuration time.Duration
	var vuWeightedSum float64
	var collapse CollapseMilestone
	var sustainedFailTicks int

	evaluateTick := func(col *collector, curVUs int64, prevReqs, prevSrvFails *int64, elapsedStage float64) (int64, int64, int64, float64, float64, float64) {
		reqs := col.totalReqs.Load()
		cliErrs := col.clientErrs.Load()
		srvFails := col.serverErrs.Load() + col.networkErrs.Load()

		deltaReqs := reqs - *prevReqs
		deltaSrvFails := srvFails - *prevSrvFails
		*prevReqs = reqs
		*prevSrvFails = srvFails

		stageRPS := float64(reqs) / elapsedStage
		windowRPS := float64(deltaReqs) / 0.5
		srvErrPct := 0.0
		if reqs > 0 {
			srvErrPct = (float64(srvFails) / float64(reqs)) * 100.0
		}

		// Trigger Time Until Failure ONLY on sustained 5xx/Network failures (>50% over 3s)
		if !collapse.Recorded && deltaReqs >= 5 {
			windowSrvPct := (float64(deltaSrvFails) / float64(deltaReqs)) * 100.0
			if windowSrvPct > 50.0 {
				sustainedFailTicks++
				if sustainedFailTicks >= collapseTickCount {
					collapse.Recorded = true
					collapse.TimeUntilFailure = time.Since(testStart)
					collapse.VUsAtCollapse = curVUs
					collapse.RPSAtCollapse = windowRPS
					collapse.Reason = fmt.Sprintf("Sustained 5xx/Network failure rate > 50%% for %.0fs (%.1f%%)", collapseWindowSecs, windowSrvPct)
				}
			} else {
				sustainedFailTicks = 0
			}
		}

		return reqs, cliErrs, srvFails, stageRPS, srvErrPct, windowRPS
	}

	recordStage := func(stageNum, vus int, col *collector, stageElapsed time.Duration) StageMetrics {
		summary := col.summarize(stageNum, vus, stageElapsed)
		stages = append(stages, summary)

		totalTestReqs += summary.TotalReqs
		totalSuccessReqs += summary.SuccessReqs
		totalClientErrs += summary.ClientErrReqs
		totalServerFails += summary.ServerErrReqs + summary.NetworkErrs
		totalTestDuration += stageElapsed
		vuWeightedSum += float64(vus) * stageElapsed.Seconds()

		for code, cnt := range summary.StatusCodes {
			globalStatusCodes[code] += cnt
		}
		for ep, st := range col.endpoints {
			g, ok := globalEndpoints[ep]
			if !ok {
				g = &EndpointStat{}
				globalEndpoints[ep] = g
			}
			g.Count += st.Count
			g.ClientErrs += st.ClientErrs
			g.ServerErrs += st.ServerErrs
			g.TotalNs += st.TotalNs
		}
		return summary
	}

	stageNum := 0
	if cfg.UPC > 0 {
		workerCount := cfg.UPC
		if workerCount < 64 {
			workerCount = 64
		}
		if workerCount > 2500 {
			workerCount = 2500
		}

		var activeCol atomic.Pointer[collector]
		activeCol.Store(newCollector())

		tokens := make(chan struct{}, cfg.UPC)
		var inFlight atomic.Int64
		var poolWG sync.WaitGroup

		poolWG.Add(1)
		go func() {
			defer poolWG.Done()
			const ticksPerSec = 100
			basePerTick := cfg.UPC / ticksPerSec
			rem := cfg.UPC % ticksPerSec
			tickIdx := 0
			rateTicker := time.NewTicker(time.Second / ticksPerSec)
			defer rateTicker.Stop()

			for {
				select {
				case <-rootCtx.Done():
					return
				case <-rateTicker.C:
					n := basePerTick
					if tickIdx < rem {
						n++
					}
					tickIdx = (tickIdx + 1) % ticksPerSec
					for i := 0; i < n; i++ {
						select {
						case tokens <- struct{}{}:
						default:
						}
					}
				}
			}
		}()

		for i := 1; i <= workerCount; i++ {
			poolWG.Add(1)
			rng := mrand.New(mrand.NewSource(testStart.UnixNano() + int64(i)*7919))
			go func(workerRng *mrand.Rand) {
				defer poolWG.Done()
				for {
					select {
					case <-rootCtx.Done():
						return
					case <-tokens:
						col := activeCol.Load()
						inFlight.Add(1)
						executeStep(rootCtx, client, cfg.BaseURL, col, pool, onboardTokens, workerRng)
						inFlight.Add(-1)
					}
				}
			}(rng)
		}

		for rootCtx.Err() == nil {
			stageNum++
			col := activeCol.Load()
			if cfg.Verbose {
				fmt.Printf("[Stage %d] Target %d req/s | Worker Pool: %d | Auth Pool: %d (Elapsed: %s)\n",
					stageNum, cfg.UPC, workerCount, pool.len(), time.Since(testStart).Round(time.Second))
			}

			stageCtx, cancelStage := context.WithTimeout(rootCtx, cfg.StageDuration)
			stageStart := time.Now()
			ticker := time.NewTicker(500 * time.Millisecond)
			var prevReqs, prevSrvFails int64

		stageLoopUPC:
			for {
				select {
				case <-stageCtx.Done():
					break stageLoopUPC
				case <-ticker.C:
					elapsedStage := time.Since(stageStart).Seconds()
					if elapsedStage <= 0 {
						elapsedStage = 0.5
					}
					totalElapsed := time.Since(testStart).Round(time.Second)
					curInFlight := inFlight.Load()
					reqs, cliErrs, srvFails, stageRPS, srvErrPct, _ := evaluateTick(col, curInFlight, &prevReqs, &prevSrvFails, elapsedStage)

					if cfg.Quiet {
						fmt.Printf("\r[RUNNING] Target: %d req/s | Active VUs: %d | RPS: %.1f | 5xx/Net: %.1f%% (%d) | 4xx: %d | Elapsed: %s (Ctrl+C to stop)   ",
							cfg.UPC, curInFlight, stageRPS, srvErrPct, srvFails, cliErrs, totalElapsed)
					} else {
						pct := (elapsedStage / cfg.StageDuration.Seconds()) * 100.0
						if pct > 100 {
							pct = 100
						}
						fmt.Printf("\r[Stage %d] %5.1f%% | Active VUs: %4d | Reqs: %7d | RPS: %7.1f | 5xx/Net: %5d (%.1f%%) | 4xx: %4d | Elapsed: %s   ",
							stageNum, pct, curInFlight, reqs, stageRPS, srvFails, srvErrPct, cliErrs, totalElapsed)
					}
				}
			}
			ticker.Stop()
			cancelStage()

			if rootCtx.Err() == nil {
				activeCol.Store(newCollector())
			}

			summary := recordStage(stageNum, workerCount, col, time.Since(stageStart))
			if cfg.Verbose {
				fmt.Printf("\r%-140s\r", "")
				fmt.Printf("[Stage %d] Done | Target: %d req/s | Reqs: %7d | RPS: %7.1f | Avg: %6.1fms | P95: %6.1fms | 5xx/Net: %5.2f%% | 4xx: %d\n",
					summary.Stage, cfg.UPC, summary.TotalReqs, summary.RPS, summary.AvgMs, summary.P95Ms, summary.ServerErrPct, summary.ClientErrReqs)
			}
		}

		poolWG.Wait()
	} else {
		for vus := cfg.StartVUs; rootCtx.Err() == nil; vus += cfg.StepVUs {
			stageNum++
			if cfg.Verbose {
				fmt.Printf("[Stage %d] Starting with %d concurrent VUs | Auth Pool: %d (Elapsed: %s)\n",
					stageNum, vus, pool.len(), time.Since(testStart).Round(time.Second))
			}

			col := newCollector()
			stageCtx, cancelStage := context.WithTimeout(rootCtx, cfg.StageDuration)

			var wg sync.WaitGroup
			var activeVUs atomic.Int64
			stageStart := time.Now()

			for i := 1; i <= vus; i++ {
				wg.Add(1)
				rng := mrand.New(mrand.NewSource(testStart.UnixNano() + int64(stageNum*10000+i)*7919))
				go func(workerRng *mrand.Rand) {
					defer wg.Done()
					activeVUs.Add(1)
					defer activeVUs.Add(-1)
					for stageCtx.Err() == nil {
						executeStep(stageCtx, client, cfg.BaseURL, col, pool, onboardTokens, workerRng)
					}
				}(rng)
			}

			ticker := time.NewTicker(500 * time.Millisecond)
			doneStage := make(chan struct{})
			go func() {
				defer close(doneStage)
				var prevReqs, prevSrvFails int64

				for {
					select {
					case <-stageCtx.Done():
						return
					case <-ticker.C:
						elapsedStage := time.Since(stageStart).Seconds()
						if elapsedStage <= 0 {
							elapsedStage = 0.5
						}
						totalElapsed := time.Since(testStart).Round(time.Second)
						curVUs := activeVUs.Load()
						reqs, cliErrs, srvFails, stageRPS, srvErrPct, _ := evaluateTick(col, curVUs, &prevReqs, &prevSrvFails, elapsedStage)

						if cfg.Quiet {
							fmt.Printf("\r[RUNNING] Active VUs: %d | RPS: %.1f | 5xx/Net: %.1f%% (%d) | 4xx: %d | Elapsed: %s (Ctrl+C to stop)   ",
								curVUs, stageRPS, srvErrPct, srvFails, cliErrs, totalElapsed)
						} else {
							pct := (elapsedStage / cfg.StageDuration.Seconds()) * 100.0
							if pct > 100 {
								pct = 100
							}
							fmt.Printf("\r[Stage %d] %5.1f%% | Active VUs: %4d | Reqs: %7d | RPS: %7.1f | 5xx/Net: %5d (%.1f%%) | 4xx: %4d | Elapsed: %s   ",
								stageNum, pct, curVUs, reqs, stageRPS, srvFails, srvErrPct, cliErrs, totalElapsed)
						}
					}
				}
			}()

			wg.Wait()
			cancelStage()
			ticker.Stop()
			<-doneStage

			summary := recordStage(stageNum, vus, col, time.Since(stageStart))
			if cfg.Verbose {
				fmt.Printf("\r%-140s\r", "")
				fmt.Printf("[Stage %d] Done | VUs: %4d | Reqs: %7d | RPS: %7.1f | Avg: %6.1fms | P95: %6.1fms | 5xx/Net: %5.2f%% | 4xx: %d\n",
					summary.Stage, summary.VUs, summary.TotalReqs, summary.RPS, summary.AvgMs, summary.P95Ms, summary.ServerErrPct, summary.ClientErrReqs)
			}
		}
	}

	avgVUs := 0.0
	if totalTestDuration.Seconds() > 0 {
		avgVUs = vuWeightedSum / totalTestDuration.Seconds()
	}
	overallRPS := 0.0
	if totalTestDuration.Seconds() > 0 {
		overallRPS = float64(totalTestReqs) / totalTestDuration.Seconds()
	}
	overallSrvErrPct := 0.0
	overallCliErrPct := 0.0
	if totalTestReqs > 0 {
		overallSrvErrPct = (float64(totalServerFails) / float64(totalTestReqs)) * 100.0
		overallCliErrPct = (float64(totalClientErrs) / float64(totalTestReqs)) * 100.0
	}

	if cfg.Quiet {
		fmt.Println()
	} else {
		fmt.Printf("\r%-140s\r", "")
	}

	fmt.Println("==========================================================================================")
	fmt.Println("FINAL LOAD TEST SUMMARY (OVERLOAD-CSHARP)")
	fmt.Println("==========================================================================================")
	fmt.Printf("Target URL             : %s\n", cfg.BaseURL)
	fmt.Printf("Total Duration         : %s\n", totalTestDuration.Round(time.Millisecond))
	fmt.Printf("Average Concurrent VUs : %.1f VUs\n", avgVUs)
	if len(stages) > 0 {
		fmt.Printf("Peak Concurrent VUs    : %d VUs\n", stages[len(stages)-1].VUs)
	}
	fmt.Printf("Final Auth Pool Size   : %d users\n", pool.len())
	fmt.Printf("Total Requests         : %d\n", totalTestReqs)
	fmt.Printf("2xx Success            : %d\n", totalSuccessReqs)
	fmt.Printf("4xx Client/Validation  : %d (%.2f%%)\n", totalClientErrs, overallCliErrPct)
	fmt.Printf("5xx/Network Failures   : %d (%.2f%%)\n", totalServerFails, overallSrvErrPct)
	fmt.Printf("Overall Throughput     : %.2f req/s\n", overallRPS)
	fmt.Println("------------------------------------------------------------------------------------------")
	if collapse.Recorded {
		fmt.Printf("Time Until Failure     : %s\n", collapse.TimeUntilFailure.Round(time.Millisecond))
		fmt.Printf("VUs at Collapse        : %d VUs\n", collapse.VUsAtCollapse)
		fmt.Printf("RPS at Collapse        : %.2f req/s\n", collapse.RPSAtCollapse)
		fmt.Printf("Collapse Trigger       : %s\n", collapse.Reason)
	} else {
		fmt.Println("Time Until Failure     : Not reached (server survived without >50% sustained 5xx/Network failure for 3s)")
		fmt.Println("VUs at Collapse        : N/A")
		fmt.Println("RPS at Collapse        : N/A")
	}

	fmt.Println("\n--- STAGE BREAKDOWN ---")
	fmt.Printf("%-6s %-5s %-8s %-8s %-7s %-7s %-7s %-7s %-8s %-8s %-8s\n",
		"Stage", "VUs", "Reqs", "RPS", "Avg(ms)", "P95(ms)", "P99(ms)", "Max(ms)", "2xx", "4xx", "5xx/Net(%)")
	for _, s := range stages {
		fmt.Printf("%-6d %-5d %-8d %-8.1f %-7.1f %-7.1f %-7.1f %-7.1f %-8d %-8d %5d (%.1f%%)\n",
			s.Stage, s.VUs, s.TotalReqs, s.RPS, s.AvgMs, s.P95Ms, s.P99Ms, s.MaxMs,
			s.SuccessReqs, s.ClientErrReqs, s.ServerErrReqs+s.NetworkErrs, s.ServerErrPct)
	}

	fmt.Println("\n--- ENDPOINT METRICS ---")
	epNames := make([]string, 0, len(globalEndpoints))
	for k := range globalEndpoints {
		epNames = append(epNames, k)
	}
	sort.Strings(epNames)
	fmt.Printf("%-36s %-9s %-8s %-10s %-10s\n", "Endpoint", "Reqs", "4xx", "5xx/Net", "Avg(ms)")
	for _, name := range epNames {
		st := globalEndpoints[name]
		avg := 0.0
		if st.Count > 0 {
			avg = (float64(st.TotalNs) / float64(st.Count)) / 1e6
		}
		fmt.Printf("%-36s %-9d %-8d %-10d %-10.1f\n", name, st.Count, st.ClientErrs, st.ServerErrs, avg)
	}

	fmt.Println("\n--- HTTP STATUS DISTRIBUTION ---")
	codes := make([]int, 0, len(globalStatusCodes))
	for c := range globalStatusCodes {
		codes = append(codes, c)
	}
	sort.Ints(codes)
	for _, c := range codes {
		label := fmt.Sprintf("HTTP %d", c)
		if c == 0 {
			label = "Network/Timeout"
		}
		fmt.Printf("%-18s : %d\n", label, globalStatusCodes[c])
	}
	fmt.Println("==========================================================================================")
}
