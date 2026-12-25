package ledger

import "testing"

func TestWalletMeant(t *testing.T) {
	names := []string{"BCA Gaji", "BCA Belanja", "GoPay", "Mandiri", "Mandiri Tabungan"}
	for _, tt := range []struct {
		account string
		said    []string
		want    int
	}{
		{"GoPay", []string{"kopi 18rb pakai gopay"}, 2},
		{"GoPay", []string{"kopi 18rb pakai go pay"}, 2},
		{"BCA Belanja", []string{"sabun 20rb dari BCA belanja"}, 1},
		{"BCA Belanja", []string{"gaji masuk ke bca belanja"}, 1},
		{"BCA Gaji", []string{"sabun 20rb pakai bca"}, -1},      // the model chose one of two
		{"BCA Belanja", []string{"belanja 20rb pakai bca"}, -1}, // a word that is about something else
		{"Mandiri", []string{"bensin 50rb mandiri"}, 3},         // the whole name goes first
		{"Mandiri", []string{"bensin 50rb"}, -1},                // never mentioned
		{"", []string{"bensin 50rb"}, -1},
		{"OVO", []string{"kopi pakai ovo"}, -1},
		{"GoPay", []string{"kopi pakai gopay", "eh 20rb"}, 2},
		{"Mandiri", []string{"kopi pakai gopay", "eh pakai mandiri"}, 3},
		{"GoPay", []string{"kopi pakai gopay", "eh pakai mandiri"}, -1},
	} {
		if got := walletMeant(names, tt.account, tt.said); got != tt.want {
			t.Errorf("%q in %q = %d, want %d", tt.account, tt.said, got, tt.want)
		}
	}
	if walletMeant([]string{"Tunai"}, "", []string{"kopi"}) != 0 || walletMeant([]string{"Tunai"}, "OVO", []string{"pakai ovo"}) != -1 {
		t.Error("the only wallet")
	}
}
