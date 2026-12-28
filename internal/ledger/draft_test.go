package ledger

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestWalletMeant(t *testing.T) {
	names := []string{"BCA Gaji", "BCA Belanja", "GoPay", "Mandiri", "Mandiri Tabungan"}
	for _, tt := range []struct {
		account string
		said    string
		want    int
	}{
		{"GoPay", "kopi 18rb pakai gopay", 2},
		{"GoPay", "kopi 18rb pakai go pay", 2},
		{"BCA Belanja", "sabun 20rb dari BCA belanja", 1},
		{"BCA Belanja", "gaji masuk ke bca belanja", 1},
		{"BCA Gaji", "sabun 20rb pakai bca", -1},      // the model chose one of two
		{"BCA Belanja", "belanja 20rb pakai bca", -1}, // a word that is about something else
		{"Mandiri", "bensin 50rb mandiri", 3},         // the whole name goes first
		{"Mandiri", "bensin 50rb", -1},                // never mentioned
		{"", "bensin 50rb", -1},
		{"OVO", "kopi pakai ovo", -1},
		{"GoPay", "eh pakai mandiri", -1},
		{"GoPay", "kopi 18rb gopay, bensin 50rb mandiri", 2}, // each its own name
		{"Mandiri", "kopi 18rb gopay, bensin 50rb mandiri", 3},
		{"BCA Gaji", "dari bca gaji ke bca belanja", 0},
		{"bca", "dari bca gaji ke bca belanja", -1},
		{"Mandiri Tabungan", "nabung ke mandiri tabungan", 4},
	} {
		if got, _ := walletMeant(names, tt.account, tt.said); got != tt.want {
			t.Errorf("%q in %q = %d, want %d", tt.account, tt.said, got, tt.want)
		}
	}
}

func TestDraft(t *testing.T) {
	wallet := func(id, name string) row[account] { return row[account]{ID: id, Fields: account{Name: name}} }
	n := names{
		kinds: []row[category]{{ID: "makan", Fields: category{Name: "Makan dan Minum", Type: "expense"}},
			{ID: "hibur", Fields: category{Name: "Hiburan", Type: "expense"}}},
		wallets: []row[account]{wallet("m", "Mandiri"), wallet("g", "GoPay"), wallet("o", "OVO")},
	}
	today := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	var past []habit
	for range 3 {
		past = append(past, habit{"expense", "g", "hibur", "", "kopi susu"}, habit{"expense", "o", "makan", "warung bu ani", "makan siang"},
			habit{"expense", "g", "makan", "", "beli sabun"}, habit{"expense", "o", "makan", "", "beli sabun"})
	}
	written := func(amount int64, text string) bool { return strings.Contains(text, fmt.Sprint(amount)) }
	eighteen := int64(18)
	coffee := Draft{ID: "old", Type: "expense", Amount: &eighteen, AccountID: &n.wallets[1].ID, CategoryID: &n.kinds[0].ID,
		OccurredOn: "2026-12-24", Note: "kopi", Suggested: []string{"account"}}
	move := Draft{ID: "old", Type: "transfer", Amount: &eighteen, AccountID: &n.wallets[0].ID, ToAccountID: &n.wallets[1].ID, OccurredOn: "2026-12-24"}

	for _, tt := range []struct {
		name, said string
		in         understood
		old        *Draft
		alone      bool
		want       string // amount fee account to category day suggested
	}{
		{"its own part", "roti 12 gopay, bensin 50 ovo", understood{Text: "bensin 50 ovo", Type: "expense", Amount: 50, Account: "ovo"}, nil, false, "50 0 o - - 25 []"},
		{"the amount of another part", "roti 12 gopay, bensin 50 ovo", understood{Text: "bensin 50 ovo", Type: "expense", Amount: 12, Account: "gopay"}, nil, false, "- 0 - - - 25 []"},
		{"a part that nobody wrote", "roti 12 gopay", understood{Text: "bensin 50 ovo", Type: "expense", Amount: 50, Account: "ovo"}, nil, false, "- 0 - - - 25 []"},
		{"one wallet for all", "roti 12 dan teh 5 pakai gopay", understood{Text: "roti 12", Type: "expense", Amount: 12, Account: "gopay"}, nil, false, "12 0 g - - 25 []"},
		{"no wallet for this one", "roti 12 gopay, teh 5, parkir 2 ovo", understood{Text: "teh 5", Type: "expense", Amount: 5, Account: "gopay"}, nil, false, "5 0 - - - 25 []"},
		{"a transfer", "dari mandiri ke gopay 100 admin 2", understood{Type: "transfer", Amount: 100, Fee: 2, Account: "mandiri", ToAccount: "gopay", Category: "Hiburan"}, nil, true, "100 2 m g - 25 []"},
		{"the wrong way round", "dari mandiri ke gopay 100", understood{Type: "transfer", Amount: 100, Account: "gopay", ToAccount: "mandiri"}, nil, true, "100 0 - - - 25 []"},
		{"what it pays for", "bayar gopay 100 dari mandiri", understood{Type: "transfer", Amount: 100, Account: "mandiri"}, nil, true, "100 0 m g - 25 []"},
		{"nothing it pays for", "bayar kartu 100 dari mandiri", understood{Type: "transfer", Amount: 100, Account: "mandiri"}, nil, true, "100 0 m - - 25 []"},
		{"two it could pay for", "bayar gopay atau ovo 100 dari mandiri", understood{Type: "transfer", Amount: 100, Account: "mandiri"}, nil, true, "100 0 m - - 25 []"},
		{"to itself", "gopay 100", understood{Type: "transfer", Amount: 100, Account: "gopay", ToAccount: "gopay"}, nil, true, "100 0 g - - 25 []"},
		{"another end", "eh dari ovo", understood{Type: "transfer", Amount: 18, Account: "ovo", ToAccount: "gopay"}, &move, true, "18 0 o g - 24 []"},
		{"habits", "kopi 18", understood{Type: "expense", Amount: 18, Category: "Makan dan Minum", Note: "kopi"}, nil, true, "18 0 g - hibur 25 [category account]"},
		{"a wallet that is not there", "kopi 18 pakai dana", understood{Type: "expense", Amount: 18, Account: "dana", Category: "Makan dan Minum", Note: "kopi"}, nil, true, "18 0 - - hibur 25 [category]"},
		{"a place", "di warung bu ani 20", understood{Type: "expense", Amount: 20, Merchant: "Warung Bu Ani"}, nil, true, "20 0 o - makan 25 [category account]"},
		{"no habit", "beli sabun 20", understood{Type: "expense", Amount: 20, Category: "Makan dan Minum", Note: "beli sabun"}, nil, true, "20 0 - - makan 25 []"},
		{"another amount", "eh 21", understood{Type: "expense", Amount: 21}, &coffee, true, "21 0 g - makan 24 [account]"},
		{"an amount from nowhere", "eh itu kemarin", understood{Type: "expense", Amount: 99}, &coffee, true, "18 0 g - makan 24 [account]"},
		{"another wallet", "pakai ovo", understood{Type: "expense", Account: "ovo"}, &coffee, true, "18 0 o - makan 24 []"},
		{"not what the model says", "pakai ovo", understood{Type: "expense", Account: "gopay"}, &coffee, true, "18 0 - - makan 24 []"},
	} {
		d, wrong := n.draft(tt.in, tt.old, tt.said, tt.alone, today, past, written)
		or := func(id *string) string {
			if id == nil {
				return "-"
			}
			return *id
		}
		amount := "-"
		if d.Amount != nil {
			amount = fmt.Sprint(*d.Amount)
		}
		got := fmt.Sprintf("%s %d %s %s %s %s %v", amount, d.Fee, or(d.AccountID), or(d.ToAccountID), or(d.CategoryID), d.OccurredOn[8:], d.Suggested)
		if wrong != "" || got != tt.want || (d.ID == "old") != (tt.old != nil) {
			t.Errorf("%s: %q %s, want %s", tt.name, wrong, got, tt.want)
		}
	}
	if len(coffee.Suggested) != 1 {
		t.Error("the older draft changed")
	}
}

func TestLately(t *testing.T) {
	for _, c := range []struct{ today, day, said, want string }{
		{"2026-12-26", "2025-12-25", "gaji 8 juta tanggal kemarin", "2026-12-25"},
		{"2026-12-26", "2026-12-25", "kopi 18rb kemarin", "2026-12-25"},
		{"2027-01-02", "2026-12-31", "kopi 18rb tanggal 31 Desember", "2026-12-31"},
		{"2027-01-02", "2025-12-31", "kopi 18rb tanggal 31 Desember", "2026-12-31"},
		{"2026-12-26", "2024-02-29", "kopi 18rb 29 Februari", "2024-02-29"},
		{"2026-12-26", "2025-12-25", "gaji 8 juta 25 Desember 2025", "2025-12-25"},
		{"2026-12-26", "2025-12-25", "gaji 8 juta 25/12/25", "2025-12-25"},
		{"2026-12-26", "2025-12-26", "beli laptop setahun lalu", "2025-12-26"},
		{"2026-12-26", "2025-10-26", "beli laptop 14 bulan lalu", "2025-10-26"},
	} {
		day, _ := time.Parse(time.DateOnly, c.day)
		today, _ := time.Parse(time.DateOnly, c.today)
		if got := lately(day, today, c.said).Format(time.DateOnly); got != c.want {
			t.Errorf("%s, %q on %s: %s, want %s", c.day, c.said, c.today, got, c.want)
		}
	}
}
