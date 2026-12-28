// Command loadtest finds out how many users the API holds at the same time. It
// plays the users and the AI provider, and needs a database of its own, which
// it fills with made-up accounts (docs/09-testing.md). Never point it at
// production.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	mathrand "math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the driver
	"golang.org/x/crypto/argon2"
)

const (
	password = "kata sandi uji beban"
	question = "Berapa pengeluaran saya bulan ini?"
	// What a user can stand: beyond this a stage counts as stuck.
	maxP95    = time.Second
	maxErrors = 0.01
)

func main() {
	api := flag.String("api", "http://127.0.0.1:8090", "address of the API under test")
	database := flag.String("db", "", "its database, which must be named arta_load")
	provider := flag.String("provider", ":9098", "where to listen as the AI provider")
	stages := flag.String("stages", "100,200,400,800,800,1600,1600", "users per stage")
	length := flag.Duration("length", time.Minute, "how long a stage takes")
	flag.Parse()
	if !strings.Contains(*database, "/arta_load") {
		log.Fatal("-db must name the database arta_load")
	}
	go func() { log.Fatal(http.ListenAndServe(*provider, http.HandlerFunc(answer))) }() //nolint:gosec // only for a test

	var steps []int
	for _, s := range strings.Split(*stages, ",") {
		n, err := strconv.Atoi(s)
		if err != nil {
			log.Fatal(err)
		}
		steps = append(steps, n)
	}
	users, err := seed(*database, slices.Max(steps))
	if err != nil {
		log.Fatal(err)
	}
	transport := &http.Transport{MaxIdleConns: 0, MaxIdleConnsPerHost: 2000}
	for _, u := range users {
		u.api, u.http = *api+"/api/v1", &http.Client{Timeout: 60 * time.Second, Transport: transport}
	}
	for _, n := range steps {
		stage(users[:n], *length)
	}
}

// stage lets users work for a while, and prints how the API kept up. Whoever
// was there in an earlier stage is still logged in, so the same number twice
// shows the API without the rush of logins.
func stage(users []*user, length time.Duration) {
	seen := &results{times: map[string][]time.Duration{}, failed: map[string]int{}, why: map[string]int{}}
	ctx, cancel := context.WithTimeout(context.Background(), length)
	defer cancel()
	var wait sync.WaitGroup
	for _, u := range users {
		wait.Go(func() {
			// They come in over the first ten seconds.
			pause(ctx, time.Duration(mathrand.Int64N(int64(10*time.Second))))
			u.work(ctx, seen)
		})
	}
	wait.Wait()

	fmt.Printf("\n== %d pengguna\n%-12s %7s %6s %8s %8s %8s\n", len(users), "", "jumlah", "galat", "p50", "p95", "maks")
	for _, name := range []string{"masuk", "beranda", "catat", "sinkron", "tanya: awal", "tanya: habis"} {
		times := seen.times[name]
		slices.Sort(times)
		if len(times) == 0 {
			fmt.Printf("%-12s %7d %6d\n", name, 0, seen.failed[name])
			continue
		}
		at := func(p float64) time.Duration { return times[int(p*float64(len(times)-1))].Round(time.Millisecond) }
		total := len(times) + seen.failed[name]
		stuck := float64(seen.failed[name]) > maxErrors*float64(total)
		// The AI takes a while by itself (see answer).
		if limit := map[string]time.Duration{"tanya: awal": maxP95 + firstToken*2, "tanya: habis": maxP95 + firstToken*2 + tokens*perToken}[name]; limit > 0 {
			stuck = stuck || at(0.95) > limit
		} else {
			stuck = stuck || at(0.95) > maxP95
		}
		mark := ""
		if stuck {
			mark = "  << macet"
		}
		fmt.Printf("%-12s %7d %6d %8s %8s %8s%s\n", name, len(times), seen.failed[name], at(0.5), at(0.95), at(1), mark)
	}
	for why, n := range seen.why {
		fmt.Printf("  %dx %s\n", n, why)
	}
}

type results struct {
	sync.Mutex
	times  map[string][]time.Duration
	failed map[string]int
	why    map[string]int
}

func (r *results) add(ctx context.Context, name string, since time.Time, err error) {
	if ctx.Err() != nil {
		return // cut off by the end of the stage
	}
	r.Lock()
	defer r.Unlock()
	if err != nil {
		r.failed[name]++
		r.why[name+": "+err.Error()]++
		return
	}
	r.times[name] = append(r.times[name], time.Since(since))
}

type user struct {
	api, email, ip, token string
	wallet, food          string
	cursor                string
	asked                 int
	http                  *http.Client
}

// work is what someone does who has the app open: look at Beranda, write
// something down, and now and then ask ARTA something.
func (u *user) work(ctx context.Context, seen *results) {
	do := func(name string, f func() error) bool {
		start := time.Now()
		err := f()
		seen.add(ctx, name, start, err)
		return err == nil
	}
	sync := func() error {
		var out struct{ Cursor string }
		err := u.call(ctx, "GET", "/sync?cursor="+u.cursor, nil, &out)
		if err == nil {
			u.cursor = out.Cursor
		}
		return err
	}
	for u.token == "" {
		if ctx.Err() != nil {
			return
		}
		if !do("masuk", func() error {
			var out struct {
				AccessToken string `json:"access_token"`
			}
			err := u.call(ctx, "POST", "/auth/login", map[string]string{"email": u.email, "password": password}, &out)
			u.token = out.AccessToken
			return err
		}) {
			pause(ctx, 5*time.Second)
		}
	}
	for ctx.Err() == nil {
		do("sinkron", sync)
		do("beranda", func() error { return u.call(ctx, "GET", "/overview", nil, nil) })
		pause(ctx, think())
		do("catat", func() error {
			return u.call(ctx, "POST", "/transactions", map[string]any{"id": uuid.NewString(), "type": "expense", "amount": 18000,
				"account_id": u.wallet, "category_id": u.food, "occurred_at": time.Now().Format(time.RFC3339), "note": "kopi"}, nil)
		})
		do("sinkron", sync)
		pause(ctx, think())
		// Everyone may ask thirty questions a day.
		if mathrand.IntN(3) == 0 && u.asked < 30 {
			u.asked++
			u.ask(ctx, seen)
			pause(ctx, think())
		}
	}
}

func think() time.Duration { return 2*time.Second + mathrand.N(4*time.Second) }

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

func (u *user) call(ctx context.Context, method, path string, in, out any) error {
	res, err := u.send(ctx, method, path, in)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if out == nil {
		_, err = io.Copy(io.Discard, res.Body)
		return err
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func (u *user) send(ctx context.Context, method, path string, in any) (*http.Response, error) {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.api+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", u.ip)
	if u.token != "" {
		req.Header.Set("Authorization", "Bearer "+u.token)
	}
	res, err := u.http.Do(req)
	if err != nil {
		return nil, errors.New("tidak ada jawaban")
	}
	if res.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 200))
		_ = res.Body.Close()
		return nil, fmt.Errorf("%d %s", res.StatusCode, raw)
	}
	return res, nil
}

// ask measures until the first word and until the end.
func (u *user) ask(ctx context.Context, seen *results) {
	start := time.Now()
	res, err := u.send(ctx, "POST", "/conversations/"+uuid.NewString()+"/messages",
		map[string]any{"id": uuid.NewString(), "content": question, "drafts": true})
	if err != nil {
		seen.add(ctx, "tanya: awal", start, err)
		return
	}
	defer func() { _ = res.Body.Close() }()
	first := false
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		switch event, _ := strings.CutPrefix(lines.Text(), "event: "); event {
		case "token":
			if !first {
				first = true
				seen.add(ctx, "tanya: awal", start, nil)
			}
		case "error":
			lines.Scan()
			seen.add(ctx, "tanya: habis", start, errors.New(lines.Text()))
			return
		case "done":
			seen.add(ctx, "tanya: habis", start, nil)
			return
		}
	}
	seen.add(ctx, "tanya: habis", start, errors.New("terputus"))
}

// The provider takes about as long as the real one.
const (
	firstToken = 700 * time.Millisecond
	perToken   = 30 * time.Millisecond
	tokens     = 60
)

// answer is the AI provider: it looks at the figures once, and then writes.
func answer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Input    []string
		Tools    []any
		Messages []struct{ Role string }
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	usage := map[string]any{"prompt_tokens": 10, "completion_tokens": 10, "cost": 0}
	if strings.HasSuffix(r.URL.Path, "/embeddings") {
		pause(r.Context(), 200*time.Millisecond)
		data := []map[string]any{}
		for i := range in.Input {
			vector := make([]float32, 1024)
			for j := range vector {
				vector[j] = mathrand.Float32()
			}
			data = append(data, map[string]any{"index": i, "embedding": vector})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "usage": usage})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(delta map[string]any, finish string) {
		raw, _ := json.Marshal(map[string]any{"model": "uji", "provider": "Cohere", "usage": usage,
			"choices": []any{map[string]any{"delta": delta, "finish_reason": finish}}})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", raw)
		_ = http.NewResponseController(w).Flush()
	}
	pause(r.Context(), firstToken)
	if len(in.Tools) > 0 && in.Messages[len(in.Messages)-1].Role == "user" {
		send(map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "c1", "type": "function",
			"function": map[string]string{"name": "get_overview", "arguments": "{}"}}}}, "tool_calls")
	} else {
		for range tokens {
			send(map[string]any{"content": "kata "}, "")
			pause(r.Context(), perToken)
		}
		send(map[string]any{}, "stop")
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
}

// seed makes accounts with half a year of transactions, like someone who has
// used ARTA for a while.
func seed(url string, count int) ([]*user, error) {
	db, err := sql.Open("pgx", url)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	b64 := base64.RawStdEncoding.EncodeToString
	hash := fmt.Sprintf("$argon2id$v=19$m=19456,t=2,p=1$%s$%s", b64(salt), b64(argon2.IDKey([]byte(password), salt, 2, 19456, 1, 32)))
	var users []*user
	for i := range count {
		u := &user{cursor: "0", email: fmt.Sprintf("beban-%s@example.com", strings.ToLower(rand.Text()[:12])),
			ip: fmt.Sprintf("10.%d.%d.1", i/250, i%250), wallet: uuid.NewString(), food: uuid.NewString()}
		_, err := db.Exec(`
			WITH u AS (
				INSERT INTO users (email, password_hash, display_name, status, email_verified_at, ai_enabled, change_seq)
				VALUES ($1, $2, 'Uji', 'active', now(), true, 1000) RETURNING id
			), a AS (
				INSERT INTO accounts (user_id, id, name, kind, role, opening_balance, opening_date, sort_order, change_seq)
				SELECT id, $3::uuid, 'Dompet uji', 'bank', 'daily', 10000000, current_date - 200, 1, 1 FROM u
			), c AS (
				INSERT INTO categories (user_id, id, name, type, bucket, sort_order, change_seq)
				SELECT id, $4::uuid, 'Makan dan Minum', 'expense', 'needs', 1, 2 FROM u
			)
			INSERT INTO transactions (user_id, id, type, account_id, category_id, amount, occurred_at, note, change_seq)
			SELECT u.id, gen_random_uuid(), 'expense', $3::uuid, $4::uuid, 10000 + n * 100, now() - n * interval '8 hours', '', 2 + n
			FROM u, generate_series(1, 540) n`, u.email, hash, u.wallet, u.food)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	_, err = db.Exec(`ANALYZE`)
	return users, err
}
