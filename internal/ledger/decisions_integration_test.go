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
	if out, raw := b.look("budi", "get_decision_plan", "{}"); len(out["plans"].([]any)) != 0 || len(out["wants"].([]any)) != 1 {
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

	steps := func(out object, plan int) (names []string, first object) {
		list := out["plans"].([]any)[plan].(object)["steps"].([]any)
		for _, s := range list {
			names = append(names, s.(object)["name"].(string))
		}
		return names, list[len(list)-1].(object)
	}
	// Without an amount there are two examples: 20% and 50% of the income.
	out, raw := b.look("budi", "get_decision_plan", "{}")
	names, alone := steps(out, 0)
	if got := strings.Join(names, ","); got != "Cadangan Rp10 juta,Mobil,Laptop kerja" ||
		out["plans"].([]any)[0].(object)["per_period"] != 1000000.0 || out["plans"].([]any)[1].(object)["per_period"] != 2500000.0 {
		t.Fatalf("%s: %s", got, raw)
	}
	if fmt.Sprint(out["target_unknown"]) != "[Dana darurat]" || !strings.Contains(raw, `"times_monthly_income":60,"priority":"penting","purpose":"Antar anak sekolah","has_now":"Motor 2017"`) ||
		!strings.Contains(raw, `"small_and_often":[{"name":"Kedai Kopi","count":3,"amount":60000}]`) || out["days_with_expenses_in_last_30"] != 1.0 {
		t.Errorf("out = %s", raw)
	}

	// Without an order each is on its own: the laptop does not wait for the car.
	if alone["reached_after"] != "3 bulan" || alone["order"] != nil {
		t.Errorf("alone = %v", alone)
	}

	// The order of the model, with the amount of the user.
	out, raw = b.look("budi", "get_decision_plan", `{"per_period": 1000000, "order": ["laptop", "Cadangan Rp10 juta"]}`)
	names, last := steps(out, 0)
	if got := strings.Join(names, ","); got != "Laptop kerja,Cadangan Rp10 juta,Mobil" || last["reached_after"] != "26 tahun 1 bulan" {
		t.Fatalf("%s: %s", got, raw)
	}
	for _, wrong := range []string{`{"order": ["Rumah"]}`, `{"order": ["Mobil", "Mobil"]}`, `{"per_period": -1}`} {
		if out, raw := b.look("budi", "get_decision_plan", wrong); out["error"] == nil {
			t.Errorf("%s = %s", wrong, raw)
		}
	}
}
