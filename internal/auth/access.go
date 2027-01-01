package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"

	"arta-api/internal/httpx"
	"arta-api/internal/period"
)

const (
	accountKey = "auth.account"
	sessionKey = "auth.session"
)

type account struct {
	user
	IsAdmin        bool `json:"is_admin"`
	PeriodStartDay int  `json:"period_start_day"`
	// Period is the one that today belongs to, where the user lives.
	Period period.Period `json:"period"`

	// Null until the user answered; the emergency fund depends on them.
	MaritalStatus       *string `json:"marital_status"`
	HasChildren         *bool   `json:"has_children"`
	PlansChildren       *bool   `json:"plans_children"`
	SupportsOthers      *bool   `json:"supports_others"` // parents, siblings and so on
	Employment          *string `json:"employment"`
	IncomeNote          string  `json:"income_note"` // how the income may change, in their words
	LivingCost          *int64  `json:"living_cost"` // of a period, without what comes back by itself
	EmergencyBasis      string  `json:"emergency_basis"`
	EmergencyMultiplier *int    `json:"emergency_multiplier"` // null: ARTA chooses

	// Null until the user fills them in; none of them is required.
	Gender     *string `json:"gender"`
	BirthPlace *string `json:"birth_place"`
	BirthDate  *string `json:"birth_date"`
	Age        *int    `json:"age"` // in whole years today, where the user lives

	// AIEnabled is false until the user agreed; then nothing goes to a model.
	AIEnabled bool `json:"ai_enabled"`
	// WebSearchEnabled is a choice of its own, and false without AI.
	WebSearchEnabled bool `json:"web_search_enabled"`
}

const accountColumns = `id, email, display_name, period_start_day, timezone,
	marital_status, has_children, plans_children, emergency_basis, emergency_multiplier,
	gender, birth_place, to_char(birth_date, 'YYYY-MM-DD'), ai_enabled, supports_others, employment,
	income_note, web_search_enabled, living_cost`

func (s *Service) scanAccount(row *sql.Row) (account, error) {
	var acc account
	var zone string
	if err := row.Scan(&acc.ID, &acc.Email, &acc.DisplayName, &acc.PeriodStartDay, &zone,
		&acc.MaritalStatus, &acc.HasChildren, &acc.PlansChildren, &acc.EmergencyBasis, &acc.EmergencyMultiplier,
		&acc.Gender, &acc.BirthPlace, &acc.BirthDate, &acc.AIEnabled,
		&acc.SupportsOthers, &acc.Employment, &acc.IncomeNote, &acc.WebSearchEnabled, &acc.LivingCost); err != nil {
		return account{}, err
	}
	today, err := period.DateIn(time.Now(), zone)
	if err != nil {
		return account{}, err
	}
	acc.IsAdmin = s.cfg.AdminEmail != "" && acc.Email == s.cfg.AdminEmail
	acc.Period = period.Containing(today, acc.PeriodStartDay)
	if acc.BirthDate != nil {
		born, err := time.Parse(time.DateOnly, *acc.BirthDate)
		if err != nil {
			return account{}, err
		}
		years := age(born, today)
		acc.Age = &years
	}
	return acc, nil
}

// age counts the birthdays up to and including today. Someone born on
// 29 February has theirs on 1 March in other years.
func age(born, today time.Time) int {
	years := today.Year() - born.Year()
	if today.Before(born.AddDate(years, 0, 0)) {
		years--
	}
	return years
}

// Authenticate lets a request pass only with a valid access token of an
// account that is active right now, so revoked access ends immediately and not
// when the token expires.
func (s *Service) Authenticate(c *gin.Context) {
	acc, sessionID, err := s.authenticate(c.Request.Context(), c.GetHeader("Authorization"))
	if err != nil {
		httpx.Answer(c, s.log, 0, nil, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Set(accountKey, acc)
	c.Set(sessionKey, sessionID)
}

func (s *Service) authenticate(ctx context.Context, header string) (acc account, sessionID string, err error) {
	scheme, token, _ := strings.Cut(header, " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return account{}, "", errSession
	}
	claims, err := parseAccessToken(s.cfg.AccessSecret, token)
	if err != nil {
		return account{}, "", errSession
	}
	acc, err = s.scanAccount(s.db.QueryRowContext(ctx,
		`SELECT `+accountColumns+` FROM users WHERE id = $1 AND status = 'active'`, claims.Subject))
	if errors.Is(err, sql.ErrNoRows) {
		return account{}, "", errSession
	}
	return acc, claims.SessionID, err
}

// requireAdmin answers everyone else as if the path did not exist.
func (s *Service) requireAdmin(c *gin.Context) {
	if !current(c).IsAdmin {
		httpx.Answer(c, s.log, 0, nil, httpx.ErrNotFound)
	}
}

// current is the account of a request that passed Authenticate.
func current(c *gin.Context) account { return c.MustGet(accountKey).(account) }

// UserID is the owner of a request that passed Authenticate. Every query for
// user data takes its user_id from here.
func UserID(c *gin.Context) string { return current(c).ID }

// Me is what GET /me answers, for other endpoints that include it.
func Me(c *gin.Context) any { return current(c) }

func me(c *gin.Context) { c.JSON(http.StatusOK, current(c)) }

// maxAmount is the same as in package ledger.
const maxAmount = 1_000_000_000_000_000

// maxNote is how long the note about the income may be.
const maxNote = 300

var employments = []string{"employee", "contract", "freelance", "business", "student", "none"}

// profile holds the fields to change; the others stay as they are.
type profile struct {
	DisplayName         *string `json:"display_name"`
	PeriodStartDay      *int    `json:"period_start_day"`
	MaritalStatus       *string `json:"marital_status"`
	HasChildren         *bool   `json:"has_children"`
	PlansChildren       *bool   `json:"plans_children"`
	SupportsOthers      *bool   `json:"supports_others"`
	Employment          *string `json:"employment"` // an empty text clears it
	IncomeNote          *string `json:"income_note"`
	LivingCost          *int64  `json:"living_cost"` // 0 clears it
	EmergencyBasis      *string `json:"emergency_basis"`
	EmergencyMultiplier *int    `json:"emergency_multiplier"` // 0: let ARTA choose
	// An empty text clears these three.
	Gender     *string `json:"gender"`
	BirthPlace *string `json:"birth_place"`
	BirthDate  *string `json:"birth_date"`
}

func (s *Service) updateProfile(ctx context.Context, userID string, in profile) (account, error) {
	fields := map[string]string{}
	if in.DisplayName != nil {
		*in.DisplayName = checkName(*in.DisplayName, fields)
	}
	if day := in.PeriodStartDay; day != nil && (*day < 1 || *day > period.MaxStartDay) {
		fields["period_start_day"] = "Pilih tanggal 1 sampai 28."
	}
	if m := in.MaritalStatus; m != nil && *m != "single" && *m != "married" {
		fields["marital_status"] = "Pilih lajang atau menikah."
	}
	if e := in.Employment; e != nil && *e != "" && !slices.Contains(employments, *e) {
		fields["employment"] = "Pilih salah satu pekerjaan."
	}
	if b := in.EmergencyBasis; b != nil && *b != "expense" && *b != "income" {
		fields["emergency_basis"] = "Pilih kebutuhan atau pendapatan."
	}
	if n := in.EmergencyMultiplier; n != nil && *n != 0 && (*n < 3 || *n > 6) {
		fields["emergency_multiplier"] = "Pilih 3 sampai 6."
	}
	if g := in.Gender; g != nil && *g != "" && *g != "male" && *g != "female" {
		fields["gender"] = "Pilih pria atau wanita."
	}
	if in.BirthPlace != nil {
		*in.BirthPlace = strings.TrimSpace(*in.BirthPlace)
		if utf8.RuneCountInString(*in.BirthPlace) > maxName || strings.ContainsFunc(*in.BirthPlace, unicode.IsControl) {
			fields["birth_place"] = "Tulis nama kota atau kabupaten, maksimal 60 karakter."
		}
	}
	if in.IncomeNote != nil {
		*in.IncomeNote = strings.Join(strings.Fields(*in.IncomeNote), " ")
		if utf8.RuneCountInString(*in.IncomeNote) > maxNote || strings.ContainsFunc(*in.IncomeNote, unicode.IsControl) {
			fields["income_note"] = "Tulis paling banyak 300 karakter."
		}
	}
	if n := in.LivingCost; n != nil && (*n < 0 || *n >= maxAmount) {
		fields["living_cost"] = "Isi rupiah di atas nol, atau kosongkan."
	}
	if d := in.BirthDate; d != nil && *d != "" {
		if born, err := time.Parse(time.DateOnly, *d); err != nil || born.Year() < 1900 || born.After(time.Now()) {
			fields["birth_date"] = "Pilih tanggal lahir yang benar."
		}
	}
	if len(fields) > 0 {
		return account{}, httpx.Invalid(fields)
	}
	return s.scanAccount(s.db.QueryRowContext(ctx, `
		UPDATE users SET display_name = coalesce($2, display_name),
			period_start_day = coalesce($3, period_start_day),
			marital_status = coalesce($4, marital_status), has_children = coalesce($5, has_children),
			plans_children = coalesce($6, plans_children), emergency_basis = coalesce($7, emergency_basis),
			emergency_multiplier = nullif(coalesce($8, emergency_multiplier), 0),
			gender = nullif(coalesce($9, gender), ''), birth_place = nullif(coalesce($10, birth_place), ''),
			birth_date = nullif(coalesce($11, birth_date::text), '')::date,
			supports_others = coalesce($12, supports_others),
			employment = nullif(coalesce($13, employment), ''), income_note = coalesce($14, income_note),
			living_cost = nullif(coalesce($15, living_cost), 0), updated_at = now()
		WHERE id = $1 RETURNING `+accountColumns, userID, in.DisplayName, in.PeriodStartDay,
		in.MaritalStatus, in.HasChildren, in.PlansChildren, in.EmergencyBasis, in.EmergencyMultiplier,
		in.Gender, in.BirthPlace, in.BirthDate, in.SupportsOthers, in.Employment, in.IncomeNote, in.LivingCost))
}

// setAIConsent keeps the moment of the last agreement, also after it is
// withdrawn. Package ai reads ai_enabled again before everything it sends.
// Withdrawing also throws away the search index of the user (package rag) and
// ends web searches, which web allows apart from the rest.
func (s *Service) setAIConsent(ctx context.Context, userID string, enabled, web *bool) (account, error) {
	if enabled == nil {
		return account{}, httpx.Invalid(map[string]string{"enabled": "Pilih setuju atau tidak."})
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return account{}, err
	}
	defer func() { _ = tx.Rollback() }()
	// The row of the user first: it waits for an index that is being written.
	out, err := s.scanAccount(tx.QueryRowContext(ctx, `
		UPDATE users SET ai_enabled = $2, web_search_enabled = $2 AND coalesce($3, web_search_enabled),
			ai_consent_at = CASE WHEN $2 AND NOT ai_enabled THEN now() ELSE ai_consent_at END,
			updated_at = now()
		WHERE id = $1 RETURNING `+accountColumns, userID, *enabled, web))
	if err != nil {
		return account{}, err
	}
	if !*enabled {
		for _, query := range []string{`DELETE FROM rag_chunks WHERE user_id = $1`, `DELETE FROM embedding_jobs WHERE user_id = $1`} {
			if _, err := tx.ExecContext(ctx, query, userID); err != nil {
				return account{}, err
			}
		}
	}
	return out, tx.Commit()
}

func parseAccessToken(secret []byte, token string) (claims accessClaims, err error) {
	_, err = jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired())
	return claims, err
}
