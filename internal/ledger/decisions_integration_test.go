//go:build integration

package ledger

import (
	"fmt"
	"strings"
	"testing"
)

func TestToolDecisions(t *testing.T) {
	b := open(setup(t), "budi")
	today := b.day(0) + "T12:00:00+07:00"
	if out, raw := b.look("budi", "get_decision_plan", "{}"); out["plan"] != nil || len(out["wants"].([]any)) != 1 {
		t.Fatalf("without income = %s", raw)
	}
	b.post(with(b.expense(5000000), object{"type": "income", "category_id": b.salary, "occurred_at": today}))
	for range 3 {
		b.post(with(b.expense(20000), object{"occurred_at": today, "merchant": "Kedai Kopi"}))
	}
	b.do(201, "POST", "/goals", b.token, b.goal(object{"name": "Mobil", "target_amount": 300000000,
		"purpose": " Antar anak sekolah ", "current": "Motor 2017"}))
	b.do(201, "POST", "/goals", b.token, b.goal(nil))
	b.do(201, "POST", "/goals", b.token, b.goal(object{"name": "Dana darurat", "kind": "emergency", "target_amount": nil}))

	steps := func(out object) (names []string, last object) {
		list := out["plan"].(object)["steps"].([]any)
		for _, s := range list {
			names = append(names, s.(object)["name"].(string))
		}
		return names, list[len(list)-1].(object)
	}
	// Without an amount the example is 20% of the income.
	out, raw := b.look("budi", "get_decision_plan", "{}")
	names, alone := steps(out)
	if got := strings.Join(names, ","); got != "Cadangan Rp10 juta,Mobil,Laptop kerja" ||
		out["plan"].(object)["if_as_now"].(object)["per_period"] != 1000000.0 {
		t.Fatalf("%s: %s", got, raw)
	}
	if fmt.Sprint(out["target_unknown"]) != "[Dana darurat]" || !strings.Contains(raw, `"times_monthly_income":60,"priority":"penting","purpose":"Antar anak sekolah","has_now":"Motor 2017"`) ||
		!strings.Contains(raw, `"small_and_often":[{"name":"Kedai Kopi","count":3,"amount":60000}]`) || out["days_with_expenses_in_last_30"] != 1.0 {
		t.Errorf("out = %s", raw)
	}

	// Without an order each is on its own: the laptop does not wait for the car.
	// It costs Rp3.000.000 now, and a little more by the third month.
	only := alone["when_saving_only_for_this"].(object)
	if as := only["if_as_now"].(string); !strings.HasPrefix(as, "4 bulan, sekitar ") || !strings.HasPrefix(only["if_harder"].(string), "11 bulan, ") ||
		!strings.HasPrefix(only["if_better"].(string), "3 bulan, ") || alone["when_after_all_above_it"] != nil || alone["order"] != nil {
		t.Errorf("alone = %v", alone)
	}

	// The order of the model, with the amount of the user.
	out, raw = b.look("budi", "get_decision_plan", `{"per_period": 1000000, "order": ["laptop", "Cadangan Rp10 juta"]}`)
	names, last := steps(out)
	if got := strings.Join(names, ","); got != "Laptop kerja,Cadangan Rp10 juta,Mobil" || last["when_after_all_above_it"].(object)["if_as_now"] != "lebih dari 10 tahun, atau tidak terkejar" {
		t.Fatalf("%s: %s", got, raw)
	}
	// Both times of the reserve: on its own, and behind the laptop.
	second := out["plan"].(object)["steps"].([]any)[1].(object)
	if a, b := second["when_saving_only_for_this"].(object)["if_as_now"].(string), second["when_after_all_above_it"].(object)["if_as_now"].(string); !strings.HasPrefix(a, "10 bulan") || !strings.HasPrefix(b, "1 tahun 2 bulan") {
		t.Errorf("reserve = %s, %s", a, b)
	}

	// Another job, a contract that ends, and what the user wrote about it.
	b.do(200, "PATCH", "/me", b.token, object{"income_note": " Kontrak  sampai Juni "})
	out, raw = b.look("budi", "get_decision_plan", `{"new_income": 9000000, "months_without_income": 4, "price_growth_percent": 12}`)
	if course := out["plan"].(object)["if_as_now"].(object); out["income"] != 9000000.0 || course["per_period"] != 1800000.0 ||
		course["months_without_saving_first"] != 4.0 || course["price_growth_percent_per_year"] != 12.0 || out["income_note"] != "Kontrak sampai Juni" {
		t.Errorf("what if = %s", raw)
	}
	for _, wrong := range []string{`{"order": ["Rumah"]}`, `{"order": ["Mobil", "Mobil"]}`, `{"per_period": -1}`,
		`{"new_income": -1}`, `{"months_without_income": 37}`, `{"price_growth_percent": 51}`} {
		if out, raw := b.look("budi", "get_decision_plan", wrong); out["error"] == nil {
			t.Errorf("%s = %s", wrong, raw)
		}
	}
}
