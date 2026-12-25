// Package rag finds text for Tanya ARTA: the material that ships with ARTA, and
// the notes and periods of a user. It also keeps that index up to date
// (docs/06-ai-rag.md). Amounts to add up come from package ledger, never from
// here.
package rag

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"arta-api/internal/ai"
	"arta-api/internal/ledger"
)

// What a source is.
const (
	Knowledge     = "knowledge"
	Note          = "note"
	PeriodSummary = "period_summary"
)

const maxQuery = 500

// Service searches and indexes on db.
type Service struct {
	db    *sql.DB
	log   *slog.Logger
	ai    *ai.Service
	books *ledger.Service

	// Of the shared material; only Work touches them.
	indexed    bool
	retryAfter time.Time
}

// NewService builds a Service.
func NewService(db *sql.DB, log *slog.Logger, model *ai.Service, books *ledger.Service) *Service {
	return &Service{db: db, log: log, ai: model, books: books}
}

// Source is one piece that a search found.
type Source struct {
	Kind  string `json:"kind"`
	ID    string `json:"source_id"` // a transaction, the first day of a period, or "file#heading"
	Title string `json:"title"`
	Text  string `json:"text"`
	// How many records of the days asked about say the same; this is the best
	// match, or else the newest.
	Times int `json:"-"`
}

const queryArgument = `"query":{"type":"string","description":"Yang dicari, dalam bahasa Indonesia, tanpa kata tanggal"}`

var searches = []struct {
	tool  ai.Tool
	kinds []string
}{
	{ai.Tool{Name: "search_knowledge", Description: "Cari materi ARTA: 7 Tangga, 50/30/20, dana darurat, compounding, " +
		"biaya admin, cara ARTA menghitung, cara memakai aplikasi, arti pesannya, dan tentang ARTA. Pakai untuk pertanyaan tentang konsep dan aplikasi.",
		Parameters: json.RawMessage(`{"type":"object","required":["query"],"properties":{` + queryArgument + `}}`)}, []string{Knowledge}},
	{ai.Tool{Name: "search_my_notes", Description: "Cari merchant dan catatan transaksi pengguna, serta ringkasan " +
		"periode yang sudah berakhir. Pakai untuk isi catatan atau cerita periode lalu. Untuk menjumlahkan, pakai tool hitungan. " +
		"Catatan yang sama digabung: times adalah berapa kali dicatat, dan yang ditampilkan yang terbaru.",
		Parameters: json.RawMessage(`{"type":"object","required":["query"],"properties":{` + queryArgument + `,
			"from":{"type":"string","description":"Tanggal awal, YYYY-MM-DD. Isi bila pertanyaannya menyebut waktu"},
			"to":{"type":"string","description":"Tanggal akhir, YYYY-MM-DD"}}}`)}, []string{Note, PeriodSummary}},
}

// Tools describes what Find can search.
func Tools() []ai.Tool {
	out := make([]ai.Tool, len(searches))
	for i, search := range searches {
		out[i] = search.tool
	}
	return out
}

// Has reports whether name is one of the Tools.
func Has(name string) bool {
	return slices.ContainsFunc(Tools(), func(t ai.Tool) bool { return t.Name == name })
}

// Query is what to search for.
type Query struct {
	Text string
	// Vector is what Text means. Without one, only its words count.
	Vector   []float32
	Kinds    []string
	From, To string // YYYY-MM-DD, or empty
}

// Find runs a search that the model asked for, for the user of the session.
// problem says what went wrong in words the model can act on; an error ends the
// answer.
func (s *Service) Find(ctx context.Context, q *ai.Question, userID, name, arguments string) (found []Source, problem string, err error) {
	var in struct{ Query, From, To string }
	i := slices.IndexFunc(Tools(), func(t ai.Tool) bool { return t.Name == name })
	if i < 0 || json.Unmarshal([]byte(arguments), &in) != nil {
		return nil, "Argumennya tidak bisa dibaca.", nil
	}
	in.Query = strings.TrimSpace(strings.ReplaceAll(in.Query, "\x00", ""))
	if in.Query == "" || utf8.RuneCountInString(in.Query) > maxQuery {
		return nil, "query harus berisi 1 sampai " + strconv.Itoa(maxQuery) + " karakter.", nil
	}
	for _, date := range []string{in.From, in.To} {
		if _, err := time.Parse(time.DateOnly, date); date != "" && err != nil {
			return nil, "from dan to harus tanggal seperti 2026-12-24.", nil
		}
	}
	vector, err := q.Embed(ctx, in.Query)
	// Without the provider the words still find most of it.
	if err != nil && !ai.Failed(err) {
		return nil, "", err
	}
	found, err = s.Search(ctx, userID, Query{in.Query, vector, searches[i].kinds, in.From, in.To})
	return found, "", err
}

// Search returns the best pieces, those of the user and the shared ones: five
// of a kind, and then two periods. A summary is a little about everything, so
// next to notes it would take their places.
// It ranks by meaning, by words and by spelling, and combines the three by rank
// (reciprocal rank fusion).
func (s *Service) Search(ctx context.Context, userID string, q Query) ([]Source, error) {
	list := words(q.Text)
	var vector any
	if q.Vector != nil {
		vector = literal(q.Vector)
	}
	// The owner is part of the query, so that nobody else's text is ever ranked.
	// A note of a deleted transaction is out before the index catches up.
	// Records that mean the same take one place, or a habit would take all five.
	rows, err := s.db.QueryContext(ctx, `
		WITH mine AS (
			SELECT id, source_type, meaning_hash, last_day, ts_rank_cd(tsv, to_tsquery('simple', $5)) AS by_words
			FROM rag_chunks c
			WHERE (user_id = $1 OR user_id IS NULL) AND embedding_model = $2 AND source_type = ANY($3::text[])
				AND ($7 = '' OR last_day >= nullif($7, '')::date) AND ($8 = '' OR first_day <= nullif($8, '')::date)
				AND (source_type <> 'note' OR EXISTS (SELECT 1 FROM transactions t
					WHERE t.user_id = $1 AND t.id::text = c.source_id AND t.deleted_at IS NULL))
		), distinct_ones AS (
			SELECT id, by_words, count(*) OVER same AS times,
				row_number() OVER (same ORDER BY by_words DESC, last_day DESC, id) AS place
			FROM mine WINDOW same AS (PARTITION BY source_type, meaning_hash)
		), scored AS MATERIALIZED (
			SELECT d.id, c.source_type, d.times, d.by_words, c.embedding <=> $4::vector AS distance,
				(SELECT max(strict_word_similarity(w, c.title || ' ' || c.content)) FROM unnest($6::text[]) w) AS spelling
			FROM distinct_ones d JOIN rag_chunks c USING (id) WHERE d.place = 1
		), ranked AS (
			SELECT id, sum(1.0 / (60 + place)) AS score FROM (
				(SELECT id, row_number() OVER (PARTITION BY source_type ORDER BY distance, id) AS place FROM scored
					WHERE distance < 0.7 ORDER BY place LIMIT 30)
				UNION ALL
				(SELECT id, row_number() OVER (PARTITION BY source_type ORDER BY by_words DESC, id) FROM scored WHERE by_words > 0 ORDER BY 2 LIMIT 30)
				UNION ALL
				(SELECT id, row_number() OVER (PARTITION BY source_type ORDER BY spelling DESC, id) FROM scored
					WHERE spelling >= 0.4 AND by_words = 0 ORDER BY 2 LIMIT 30)
			) lanes GROUP BY id
		), best AS (
			SELECT id, times, row_number() OVER (PARTITION BY source_type ORDER BY score DESC, id) AS place
			FROM ranked JOIN scored USING (id)
		)
		SELECT source_type, source_id, title, content, times FROM best JOIN rag_chunks USING (id)
		WHERE place <= CASE source_type WHEN 'period_summary' THEN 2 ELSE 5 END
		ORDER BY source_type = 'period_summary', place`,
		userID, ai.EmbeddingModel, q.Kinds, vector, strings.Join(list, " | "), long(list), q.From, q.To)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []Source{}
	for rows.Next() {
		var v Source
		if err := rows.Scan(&v.Kind, &v.ID, &v.Title, &v.Text, &v.Times); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Words that are in most questions and say nothing about what is asked.
var common = map[string]bool{
	"ada": true, "adalah": true, "anda": true, "apa": true, "apakah": true, "atau": true, "bagaimana": true,
	"berapa": true, "bisa": true, "dan": true, "dari": true, "dengan": true, "di": true, "ini": true, "itu": true,
	"kapan": true, "ke": true, "kenapa": true, "mana": true, "mengapa": true, "pada": true, "saja": true,
	"saya": true, "untuk": true, "ya": true, "yang": true,
}

// words returns the words of a question that say what is asked. They have only
// letters and digits, so they are safe in a full-text query.
func words(query string) []string {
	list := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return slices.DeleteFunc(list, func(w string) bool { return len(w) < 2 || common[w] })
}

// long keeps the words that are long enough to compare by spelling.
func long(list []string) []string {
	out := []string{}
	for _, w := range list {
		if utf8.RuneCountInString(w) >= 5 {
			out = append(out, w)
		}
	}
	return out
}

// literal writes a vector the way pgvector reads it.
func literal(vector []float32) string {
	out := make([]byte, 0, 12*len(vector)+2)
	out = append(out, '[')
	for i, v := range vector {
		if i > 0 {
			out = append(out, ',')
		}
		out = strconv.AppendFloat(out, float64(v), 'g', -1, 32)
	}
	return string(append(out, ']'))
}
