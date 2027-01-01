package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"arta-api/internal/auth"
	"arta-api/internal/httpx"
)

func (s *Service) export(c *gin.Context) {
	out, err := s.everything(c.Request.Context(), auth.UserID(c))
	httpx.Answer(c, s.log, http.StatusOK, out, err)
}

// everything is all that ARTA keeps about a user, also what they archived or
// deleted. Only the password, sessions and email links stay out: those are keys
// to the account. A new table with user data belongs here too; a test checks.
func (s *Service) everything(ctx context.Context, userID string) (gin.H, error) {
	// One snapshot, so the parts agree with each other.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	out := gin.H{"exported_at": time.Now().UTC().Truncate(time.Second)}
	for name, query := range map[string]string{
		"profile": `SELECT json_build_object(
				'email', email, 'display_name', display_name, 'registered_at', created_at,
				'email_verified_at', email_verified_at, 'timezone', timezone, 'period_start_day', period_start_day,
				'marital_status', marital_status, 'has_children', has_children, 'plans_children', plans_children,
				'supports_others', supports_others, 'employment', employment, 'income_note', income_note,
				'living_cost', living_cost,
				'emergency_basis', emergency_basis, 'emergency_multiplier', emergency_multiplier,
				'gender', gender, 'birth_place', birth_place, 'birth_date', birth_date,
				'ai_enabled', ai_enabled, 'ai_consent_at', ai_consent_at,
				'web_search_enabled', web_search_enabled)
			FROM users WHERE id = $1`,
		"reconciliations": `SELECT coalesce(json_agg(json_build_object(
				'id', id, 'account_id', account_id, 'reconciled_at', reconciled_at,
				'recorded_balance', recorded_balance, 'actual_balance', actual_balance,
				'adjustment_id', adjustment_id) ORDER BY reconciled_at, id), '[]')
			FROM reconciliations WHERE user_id = $1`,
		"ai_usage": `SELECT coalesce(json_agg(json_build_object(
				'day', day, 'requests', requests, 'insights', insights, 'web_searches', web_searches, 'tokens_in', tokens_in,
				'tokens_out', tokens_out, 'cost_usd', cost_usd) ORDER BY day), '[]')
			FROM ai_usage WHERE user_id = $1`,
		"insights": `SELECT coalesce(json_agg(json_build_object(
				'id', id, 'kind', kind, 'period_start', period_start, 'period_end', period_end, 'data', data, 'content', content,
				'model', model, 'provider', provider, 'tokens_in', tokens_in, 'tokens_out', tokens_out,
				'cost_usd', cost_usd, 'created_at', created_at) ORDER BY period_start, kind, id), '[]')
			FROM insights WHERE user_id = $1`,
		"conversations": `SELECT coalesce(json_agg(json_build_object(
				'id', id, 'title', title, 'summary', summary, 'created_at', created_at,
				'updated_at', updated_at) ORDER BY created_at, id), '[]')
			FROM conversations WHERE user_id = $1`,
		"messages": `SELECT coalesce(json_agg(json_build_object(
				'id', id, 'conversation_id', conversation_id, 'role', role, 'content', content,
				'created_at', created_at, 'tool_calls', tool_calls, 'cut', cut, 'model', model, 'provider', provider,
				'tokens_in', tokens_in, 'tokens_out', tokens_out, 'cost_usd', cost_usd,
				'citations', citations, 'drafts', coalesce(drafts, '[]'), 'memories', coalesce(memories, '[]')) ORDER BY position), '[]')
			FROM messages WHERE user_id = $1`,
		"memories": `SELECT coalesce(json_agg(json_build_object(
				'id', id, 'content', content, 'created_at', created_at, 'updated_at', updated_at) ORDER BY created_at, id), '[]')
			FROM memories WHERE user_id = $1`,
		// The search index, without the vectors.
		"rag_chunks": `SELECT coalesce(json_agg(json_build_object(
				'source_type', source_type, 'source_id', source_id, 'title', title, 'content', content,
				'embedding_model', embedding_model) ORDER BY source_type, source_id), '[]')
			FROM rag_chunks WHERE user_id = $1`,
	} {
		var data []byte
		if err := tx.QueryRowContext(ctx, query, userID).Scan(&data); err != nil {
			return nil, err
		}
		out[name] = json.RawMessage(data)
	}
	if out[accounts.name], err = all(ctx, tx, accounts, userID, "sort_order, id"); err != nil {
		return nil, err
	}
	if out[categories.name], err = all(ctx, tx, categories, userID, "sort_order, id"); err != nil {
		return nil, err
	}
	if out[recurrings.name], err = all(ctx, tx, recurrings, userID, "created_at, id"); err != nil {
		return nil, err
	}
	if out[budgets.name], err = all(ctx, tx, budgets, userID, "created_at, id"); err != nil {
		return nil, err
	}
	if out[wishes.name], err = all(ctx, tx, wishes, userID, "created_at, id"); err != nil {
		return nil, err
	}
	if out[goals.name], err = all(ctx, tx, goals, userID, "created_at, id"); err != nil {
		return nil, err
	}
	if out[goalEntries.name], err = all(ctx, tx, goalEntries, userID, "occurred_on, created_at, id"); err != nil {
		return nil, err
	}
	out[transactions.name], err = all(ctx, tx, transactions, userID, "occurred_at, id")
	return out, err
}

// all returns every row of a user, archived and deleted ones included.
func all[In any, F comparable](ctx context.Context, q querier, t table[In, F], userID, order string) ([]any, error) {
	rows, err := t.query(ctx, q, "ORDER BY "+order, userID)
	items := make([]any, len(rows))
	for i, r := range rows {
		items[i] = t.render(r)
	}
	return items, err
}
