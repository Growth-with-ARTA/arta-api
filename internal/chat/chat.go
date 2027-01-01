// Package chat answers questions about the user's own records. The numbers come
// from package ledger; the language model only explains them (docs/06-ai-rag.md).
package chat

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"arta-api/internal/ai"
	"arta-api/internal/auth"
	"arta-api/internal/httpx"
	"arta-api/internal/ledger"
	"arta-api/internal/rag"
)

const (
	maxQuestion = 1000
	maxTitle    = 60
)

// Service implements /conversations and /memories.
type Service struct {
	db     *sql.DB
	log    *slog.Logger
	ai     *ai.Service
	books  *ledger.Service
	search *rag.Service
}

// NewService builds a Service on db.
func NewService(db *sql.DB, log *slog.Logger, model *ai.Service, books *ledger.Service, search *rag.Service) *Service {
	return &Service{db: db, log: log, ai: model, books: books, search: search}
}

// Register adds the endpoints; authenticate runs before each of them. Reading,
// renaming and deleting works without consent too.
func (s *Service) Register(api *gin.RouterGroup, authenticate gin.HandlerFunc) {
	g := api.Group("/conversations", authenticate)
	g.GET("", s.list)
	g.PATCH("/:id", httpx.Handle(s.log, s.rename))
	g.DELETE("/:id", s.remove)
	g.GET("/:id/messages", s.read)
	g.POST("/:id/messages", httpx.Handle(s.log, s.ask))
	m := api.Group("/memories", authenticate)
	m.GET("", s.listMemories)
	m.POST("", httpx.Handle(s.log, s.remember))
	m.PATCH("/:id", httpx.Handle(s.log, s.changeMemory))
	m.DELETE("/:id", s.forget)
}

type conversation struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
}

type message struct {
	ID        string          `json:"id"`
	Role      string          `json:"role"`
	Content   string          `json:"content"`
	Tools     []string        `json:"tools"`     // what the answer looked up
	Citations []citation      `json:"citations"` // the sources that [n] in content points to
	Drafts    json.RawMessage `json:"drafts"`    // each a ledger.Draft for the user to save
	Memories  json.RawMessage `json:"memories"`  // each a proposal for the user to save
	Cut       bool            `json:"cut"`
	CreatedAt time.Time       `json:"created_at"`
}

// used is one tool call, kept to see where an answer came from.
type used struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func (s *Service) list(c *gin.Context) {
	// shortcut: all at once; add a cursor when someone has thousands.
	items, err := collect(c.Request.Context(), s.db, func(rows *sql.Rows, v *conversation) error {
		return rows.Scan(&v.ID, &v.Title, &v.UpdatedAt)
	}, `SELECT id, title, updated_at FROM conversations WHERE user_id = $1 ORDER BY updated_at DESC, id`, auth.UserID(c))
	httpx.Answer(c, s.log, http.StatusOK, gin.H{"items": items}, err)
}

// rename leaves the time alone, or the list would be sorted anew.
func (s *Service) rename(c *gin.Context, in struct {
	Title string `json:"title"`
}) (int, any, error) {
	id, err := conversationID(c)
	if err != nil {
		return 0, nil, err
	}
	name := strings.Join(strings.Fields(in.Title), " ")
	if n := utf8.RuneCountInString(name); n == 0 || n > maxTitle || strings.ContainsFunc(name, unicode.IsControl) {
		return 0, nil, httpx.Invalid(map[string]string{"title": fmt.Sprintf("Isi 1 sampai %d karakter.", maxTitle)})
	}
	var out conversation
	err = s.db.QueryRowContext(c.Request.Context(), `UPDATE conversations SET title = $3 WHERE user_id = $1 AND id = $2
		RETURNING id, title, updated_at`, auth.UserID(c), id, name).Scan(&out.ID, &out.Title, &out.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = httpx.ErrNotFound
	}
	return http.StatusOK, out, err
}

func (s *Service) remove(c *gin.Context) {
	s.delete(c, `DELETE FROM conversations WHERE user_id = $1 AND id = $2`)
}

// delete runs query with the user and the id in the address.
func (s *Service) delete(c *gin.Context, query string) {
	id, err := conversationID(c)
	if err == nil {
		var result sql.Result
		result, err = s.db.ExecContext(c.Request.Context(), query, auth.UserID(c), id)
		if err == nil {
			if n, _ := result.RowsAffected(); n == 0 {
				err = httpx.ErrNotFound
			}
		}
	}
	httpx.Answer(c, s.log, http.StatusNoContent, nil, err)
}

func (s *Service) read(c *gin.Context) {
	ctx, userID := c.Request.Context(), auth.UserID(c)
	var items []message
	id, err := conversationID(c)
	if err == nil {
		items, err = collect(ctx, s.db, scanMessage, selectMessage+` AND conversation_id = $2 ORDER BY position`, userID, id)
	}
	// There is no conversation without a message.
	if err == nil && len(items) == 0 {
		err = httpx.ErrNotFound
	}
	httpx.Answer(c, s.log, http.StatusOK, gin.H{"items": items}, err)
}

const selectMessage = `SELECT id, role, content, jsonb_path_query_array(tool_calls, '$[*].name'), citations, coalesce(drafts, '[]'), coalesce(memories, '[]'), cut, created_at
	FROM messages WHERE user_id = $1`

func scanMessage(rows *sql.Rows, m *message) error {
	var names, citations, drafts, memories []byte
	if err := rows.Scan(&m.ID, &m.Role, &m.Content, &names, &citations, &drafts, &memories, &m.Cut, &m.CreatedAt); err != nil {
		return err
	}
	if err := json.Unmarshal(citations, &m.Citations); err != nil {
		return err
	}
	m.Drafts, m.Memories = drafts, memories
	return json.Unmarshal(names, &m.Tools)
}

// collect returns every row of a query, and an empty list when there is none.
func collect[T any](ctx context.Context, db *sql.DB, scan func(*sql.Rows, *T) error, query string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []T{}
	for rows.Next() {
		var v T
		if err := scan(rows, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func conversationID(c *gin.Context) (string, error) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return "", httpx.ErrNotFound
	}
	return id.String(), nil
}

// question is a message of the user. The client chooses the id, so that sending
// it again after a lost answer asks nothing twice.
type question struct {
	ID      string `json:"id"`
	Content string `json:"content"`
	// Drafts is true when the app can show drafts. An older one would leave the
	// user looking for them.
	Drafts bool `json:"drafts"`
	// Memories is true when the app can show what ARTA proposes to remember.
	Memories bool `json:"memories"`
}

func (q *question) check() error {
	fields := map[string]string{}
	if id, err := uuid.Parse(q.ID); err != nil {
		fields["id"] = "Isi dengan UUID."
	} else {
		q.ID = id.String()
	}
	q.Content = strings.TrimSpace(q.Content)
	switch {
	case q.Content == "":
		fields["content"] = "Tulis pertanyaannya."
	case utf8.RuneCountInString(q.Content) > maxQuestion:
		fields["content"] = fmt.Sprintf("Maksimal %d karakter.", maxQuestion)
	case strings.ContainsFunc(q.Content, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }):
		fields["content"] = "Berisi karakter yang tidak didukung."
	}
	if len(fields) > 0 {
		return httpx.Invalid(fields)
	}
	return nil
}

// ask stores a question and streams the answer. Until the question is stored a
// failure is an ordinary response; after that it is an event.
func (s *Service) ask(c *gin.Context, in question) (int, any, error) {
	ctx, userID := c.Request.Context(), auth.UserID(c)
	conversation, err := conversationID(c)
	if err != nil {
		return 0, nil, err
	}
	if err := in.check(); err != nil {
		return 0, nil, err
	}
	answer, err := s.answered(ctx, userID, conversation, in)
	if err != nil {
		return 0, nil, err
	}
	if answer != nil {
		send := stream(c)
		send("done", gin.H{"message": answer})
		return http.StatusOK, nil, nil
	}
	allowed, err := s.ai.Begin(ctx, userID)
	if err != nil {
		return 0, nil, err
	}
	if err := s.store(ctx, userID, conversation, in); err != nil {
		return 0, nil, err
	}

	send := stream(c)
	answer, err = s.answer(ctx, allowed, userID, conversation, in, send)
	if err != nil {
		if ctx.Err() == nil {
			send("error", s.explain(err))
		}
		return http.StatusOK, nil, nil
	}
	send("done", gin.H{"message": answer})
	// The user has the answer and may be gone by now.
	if err := s.summarize(context.WithoutCancel(ctx), allowed, userID, conversation); err != nil {
		s.log.Warn("conversation not summarized", "error", httpx.SafeError(err))
	}
	return http.StatusOK, nil, nil
}

func (s *Service) explain(err error) gin.H {
	var failure *httpx.Error
	if !errors.As(err, &failure) {
		s.log.Error("answer failed", "error", httpx.SafeError(err))
		failure = &httpx.Error{Code: "internal_error", Message: "Terjadi kesalahan di server."}
	}
	return gin.H{"code": failure.Code, "message": failure.Message}
}

// stream begins a response of server-sent events.
func stream(c *gin.Context) func(event string, data any) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)
	c.Writer.Flush()
	return func(event string, data any) {
		raw, _ := json.Marshal(data)
		// Writing fails when the user left; the context says so too.
		_, _ = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, raw)
		c.Writer.Flush()
	}
}

// answered returns the answer to a question that was asked before, or null.
func (s *Service) answered(ctx context.Context, userID, conversation string, q question) (*message, error) {
	var in, content string
	err := s.db.QueryRowContext(ctx, `SELECT conversation_id, content FROM messages WHERE user_id = $1 AND id = $2 AND role = 'user'`,
		userID, q.ID).Scan(&in, &content)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if in != conversation || content != q.Content {
		return nil, &httpx.Error{Status: http.StatusConflict, Code: "conflict", Message: "Pertanyaan ini sudah pernah dikirim dengan isi lain."}
	}
	found, err := collect(ctx, s.db, scanMessage, selectMessage+` AND reply_to = $2`, userID, q.ID)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// store keeps the question. The first one opens the conversation.
func (s *Service) store(ctx context.Context, userID, conversation string, q question) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO conversations (user_id, id, title) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, id) DO UPDATE SET updated_at = now()`, userID, conversation, title(q.Content)); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO messages (user_id, id, conversation_id, role, content)
		VALUES ($1, $2, $3, 'user', $4) ON CONFLICT (user_id, id) DO NOTHING`, userID, q.ID, conversation, q.Content); err != nil {
		return err
	}
	return tx.Commit()
}

// title is the start of a question, on one line.
func title(content string) string {
	runes := []rune(strings.Join(strings.Fields(content), " "))
	if len(runes) <= maxTitle {
		return string(runes)
	}
	return strings.TrimSpace(string(runes[:maxTitle-1])) + "…"
}
