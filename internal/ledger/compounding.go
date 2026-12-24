package ledger

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"arta-api/internal/analysis"
	"arta-api/internal/auth"
	"arta-api/internal/httpx"
)

// compoundingInput may leave out anything: that takes the default.
type compoundingInput struct {
	Initial          *int64   `json:"initial"`
	Monthly          *int64   `json:"monthly"`
	ReturnPercent    *float64 `json:"return_percent"`
	Years            *int     `json:"years"`
	InflationPercent *float64 `json:"inflation_percent"`
}

type simulation struct {
	Scenario analysis.Scenario `json:"scenario"`
	Rows     []analysis.Growth `json:"rows"` // one for every year
}

// compounding simulates and stores nothing.
func (s *Service) compounding(c *gin.Context, in compoundingInput) (int, any, error) {
	out, err := s.simulate(c.Request.Context(), auth.UserID(c), in)
	return http.StatusOK, out, err
}

func (s *Service) simulate(ctx context.Context, userID string, in compoundingInput) (*simulation, error) {
	scenario := analysis.Scenario{ReturnPercent: 5, Years: 10}
	fields := map[string]string{}
	amount := func(field string, to *int64, from *int64) {
		if from == nil {
			return
		}
		if *to = *from; *from < 0 || *from >= maxAmount {
			fields[field] = "Isi dengan nominal yang wajar."
		}
	}
	percent := func(field string, to *float64, from *float64, most float64, message string) {
		if from == nil {
			return
		}
		if *to = *from; *from < 0 || *from > most {
			fields[field] = message
		}
	}
	amount("initial", &scenario.Initial, in.Initial)
	amount("monthly", &scenario.Monthly, in.Monthly)
	percent("return_percent", &scenario.ReturnPercent, in.ReturnPercent, 30, "Imbal hasil 0 sampai 30% per tahun.")
	percent("inflation_percent", &scenario.InflationPercent, in.InflationPercent, 20, "Inflasi 0 sampai 20% per tahun.")
	if in.Years != nil {
		if scenario.Years = *in.Years; scenario.Years < 1 || scenario.Years > 40 {
			fields["years"] = "Durasi 1 sampai 40 tahun."
		}
	}
	if len(fields) > 0 {
		return nil, httpx.Invalid(fields)
	}

	if in.Initial == nil {
		wallets, err := accounts.query(ctx, s.db, "AND archived_at IS NULL", userID)
		if err != nil {
			return nil, err
		}
		for _, w := range wallets {
			if w.Fields.Role == analysis.RoleInvestment {
				scenario.Initial += w.Fields.balance()
			}
		}
		scenario.Initial = max(0, scenario.Initial)
	}
	if in.Monthly == nil {
		suggested, err := s.allocationAt(ctx, userID, time.Now())
		if err != nil {
			return nil, err
		}
		if suggested.Plan != nil {
			scenario.Monthly = suggested.Plan.Invested()
		}
	}
	rows := analysis.Compound(scenario, maxAmount)
	if rows == nil {
		return nil, httpx.Invalid(map[string]string{
			"years": "Hasilnya terlalu besar untuk dihitung. Kecilkan setoran, imbal hasil, atau durasinya."})
	}
	return &simulation{scenario, rows}, nil
}
