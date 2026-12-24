package rag

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"arta-api/internal/ai"
	"arta-api/internal/httpx"
	"arta-api/knowledge"
)

const (
	batch     = 64
	maxPerRun = 512 // vectors
	maxUsers  = 20
	// After the shared material failed; users have their own waits.
	materialWait = 5 * time.Minute
)

// piece is a Source as it is stored.
type piece struct {
	Source
	meaning           string // what its vector is made from
	firstDay, lastDay any    // nil for the material
}

type embedder func(ctx context.Context, texts []string) ([][]float32, error)

// Work brings the index up to date and returns. Call it again and again: what
// cannot be done now is tried later.
func (s *Service) Work(ctx context.Context) {
	if !s.indexed && time.Now().After(s.retryAfter) {
		if err := s.indexMaterial(ctx); err != nil {
			s.retryAfter = time.Now().Add(materialWait)
			s.log.Warn("material not indexed", "error", reason(err))
		} else {
			s.indexed = true
		}
	}
	due, err := s.due(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Warn("index not checked", "error", reason(err))
		}
		return
	}
	for _, d := range due {
		if err := s.indexUser(ctx, d); err != nil && ctx.Err() == nil {
			s.failed(ctx, d.userID, err)
		}
	}
}

// job is a user whose records changed; seen tells what they were.
type job struct{ userID, seen string }

// due lists the users whose index is behind. A change of any record counts up
// change_seq; a new day can close a period.
func (s *Service) due(ctx context.Context) ([]job, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id::text, v.seen
		FROM users u
		CROSS JOIN LATERAL (SELECT concat_ws('|', u.change_seq, u.period_start_day, u.timezone,
			(now() AT TIME ZONE u.timezone)::date, $1::text) AS seen) v
		LEFT JOIN embedding_jobs j ON j.user_id = u.id
		WHERE u.status = 'active' AND u.ai_enabled AND (j.user_id IS NULL OR (j.run_after <= now() AND j.seen <> v.seen))
		ORDER BY j.run_after NULLS FIRST LIMIT $2`, ai.EmbeddingModel, maxUsers)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.userID, &j.seen); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Service) indexMaterial(ctx context.Context) error {
	pieces, err := material(knowledge.FS)
	if err != nil {
		return err
	}
	_, err = s.sync(ctx, "", pieces, s.ai.EmbedShared)
	if err != nil {
		return err
	}
	return s.finish(ctx, "", pieces, "")
}

func (s *Service) indexUser(ctx context.Context, j job) error {
	records, err := s.books.Records(ctx, j.userID)
	if err != nil {
		return err
	}
	pieces := make([]piece, len(records))
	for i, r := range records {
		pieces[i] = piece{Source{Kind: r.Kind, ID: r.ID, Title: r.Title, Text: r.Text}, r.Meaning,
			r.FirstDay.Format(time.DateOnly), r.LastDay.Format(time.DateOnly)}
	}
	more, err := s.sync(ctx, j.userID, pieces, func(ctx context.Context, texts []string) ([][]float32, error) {
		return s.ai.EmbedFor(ctx, j.userID, texts)
	})
	if err != nil {
		return err
	}
	if more {
		j.seen = "" // Still behind.
	}
	return s.finish(ctx, j.userID, pieces, j.seen)
}

// material cuts the files of package knowledge into one piece per "## " heading.
func material(files fs.FS) ([]piece, error) {
	names, err := fs.Glob(files, "*.md")
	if err != nil {
		return nil, err
	}
	var out []piece
	for _, name := range names {
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		sections := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n## ")
		title := strings.TrimSpace(strings.TrimPrefix(sections[0], "# "))
		for _, section := range sections[1:] {
			heading, body, _ := strings.Cut(section, "\n")
			v := Source{Kind: Knowledge, ID: strings.TrimSuffix(name, ".md") + "#" + heading,
				Title: "Materi: " + title + " › " + heading, Text: strings.TrimSpace(body)}
			out = append(out, piece{Source: v, meaning: v.Title + "\n" + v.Text})
		}
	}
	return out, nil
}

func hash(texts ...string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(texts, "\n"))))
}

func (p piece) hash() string { return hash(p.Title, p.Text, p.meaning) }

// sync stores the pieces of an owner ("" for the material) that are new or
// changed. more reports that some are left for the next run. Only a meaning
// that the owner has no vector of yet goes to the provider.
func (s *Service) sync(ctx context.Context, owner string, pieces []piece, embed embedder) (more bool, err error) {
	stored, err := s.pairs(ctx, `SELECT source_type || ':' || source_id, content_hash FROM rag_chunks
		WHERE user_id IS NOT DISTINCT FROM nullif($1, '')::uuid AND embedding_model = $2`, owner, ai.EmbeddingModel)
	if err != nil {
		return false, err
	}
	changed := map[string][]piece{} // by the hash of what they mean
	var meanings []string
	for _, p := range pieces {
		if stored[p.Kind+":"+p.ID] == p.hash() {
			continue
		}
		key := hash(p.meaning)
		if changed[key] == nil {
			meanings = append(meanings, key)
		}
		changed[key] = append(changed[key], p)
	}
	if len(meanings) == 0 {
		return false, nil
	}
	known, err := s.pairs(ctx, `SELECT DISTINCT ON (meaning_hash) meaning_hash, embedding::text FROM rag_chunks
		WHERE user_id IS NOT DISTINCT FROM nullif($1, '')::uuid AND embedding_model = $2 AND meaning_hash = ANY($3::text[])`,
		owner, ai.EmbeddingModel, meanings)
	if err != nil {
		return false, err
	}
	isNew := func(key string) bool { return known[key] == "" }
	fresh := slices.DeleteFunc(slices.Clone(meanings), func(key string) bool { return !isNew(key) })
	old := slices.DeleteFunc(meanings, isNew)
	if len(fresh) > maxPerRun {
		fresh, more = fresh[:maxPerRun], true
	}
	for part := range slices.Chunk(old, batch) {
		if err := s.store(ctx, owner, part, changed, known); err != nil {
			return false, err
		}
	}
	for part := range slices.Chunk(fresh, batch) {
		texts := make([]string, len(part))
		for i, key := range part {
			texts[i] = changed[key][0].meaning
		}
		// No transaction is open while the provider works.
		vectors, err := embed(ctx, texts)
		if err != nil {
			return false, err
		}
		for i, key := range part {
			known[key] = literal(vectors[i])
		}
		if err := s.store(ctx, owner, part, changed, known); err != nil {
			return false, err
		}
	}
	return more, nil
}

// pairs reads two columns of text into a map.
func (s *Service) pairs(ctx context.Context, query string, args ...any) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]string{}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		out[key] = value
	}
	return out, rows.Err()
}

// store writes the changed pieces of some meanings, with the vectors of those.
func (s *Service) store(ctx context.Context, owner string, meanings []string, changed map[string][]piece, vectors map[string]string) error {
	return s.write(ctx, owner, func(tx *sql.Tx) error {
		for _, key := range meanings {
			for _, p := range changed[key] {
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO rag_chunks (user_id, source_type, source_id, title, content, content_hash, embedding_model,
						embedding, meaning_hash, first_day, last_day)
					VALUES (nullif($1, '')::uuid, $2, $3, $4, $5, $6, $7, $8::vector, $9, $10::date, $11::date)
					ON CONFLICT (user_id, source_type, source_id, embedding_model) DO UPDATE SET
						title = excluded.title, content = excluded.content, content_hash = excluded.content_hash,
						embedding = excluded.embedding, meaning_hash = excluded.meaning_hash,
						first_day = excluded.first_day, last_day = excluded.last_day`,
					owner, p.Kind, p.ID, p.Title, p.Text, p.hash(), ai.EmbeddingModel, vectors[key], key, p.firstDay, p.lastDay); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// finish removes what is no longer there, and notes what a user's index was
// made from.
func (s *Service) finish(ctx context.Context, owner string, pieces []piece, seen string) error {
	keys := make([]string, len(pieces))
	for i, p := range pieces {
		keys[i] = p.Kind + ":" + p.ID
	}
	return s.write(ctx, owner, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM rag_chunks WHERE user_id IS NOT DISTINCT FROM nullif($1, '')::uuid
			AND (embedding_model <> $2 OR source_type || ':' || source_id <> ALL($3::text[]))`,
			owner, ai.EmbeddingModel, keys); err != nil || owner == "" {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO embedding_jobs (user_id, seen) VALUES ($1, $2)
			ON CONFLICT (user_id) DO UPDATE SET seen = excluded.seen, attempts = 0, run_after = now(), last_error = ''`,
			owner, seen)
		return err
	})
}

var errWithdrawn = errors.New("the user no longer agrees to AI")

// write runs change in a transaction. For a user it holds their row, so consent
// cannot be withdrawn between the check and the commit, and whoever withdraws
// it next deletes what was written.
func (s *Service) write(ctx context.Context, owner string, change func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if owner != "" {
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM users WHERE id = $1 AND status = 'active' AND ai_enabled FOR SHARE`,
			owner).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return errWithdrawn
		}
		if err != nil {
			return err
		}
	}
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// failed puts a user back for later. No key, no consent or no budget is not an
// attempt; anything else waits twice as long each time, up to about an hour.
func (s *Service) failed(ctx context.Context, userID string, failure error) {
	if errors.Is(failure, errWithdrawn) {
		return
	}
	later := ai.NotNow(failure)
	s.log.Warn("records not indexed", "error", reason(failure))
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO embedding_jobs (user_id, attempts, run_after, last_error)
		SELECT id, CASE WHEN $2 THEN 0 ELSE 1 END, now() + CASE WHEN $2 THEN interval '1 hour' ELSE interval '1 minute' END, $3
		FROM users WHERE id = $1 AND ai_enabled
		ON CONFLICT (user_id) DO UPDATE SET
			attempts = embedding_jobs.attempts + excluded.attempts,
			run_after = CASE WHEN $2 THEN excluded.run_after
				ELSE now() + power(2, least(embedding_jobs.attempts, 6)) * interval '1 minute' END,
			last_error = excluded.last_error`,
		userID, later, reason(failure)); err != nil && ctx.Err() == nil {
		s.log.Warn("indexing not put back", "error", reason(err))
	}
}

// reason names a failure without quoting what is in it.
func reason(err error) string {
	var known *httpx.Error
	if errors.As(err, &known) {
		return known.Code
	}
	return httpx.SafeError(err)
}
