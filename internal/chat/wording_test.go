package chat

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestPutRight(t *testing.T) {
	today := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	for said, want := range map[string]string{
		"Jatuh tempo Senin, 4 Jan 2027.":           "Jatuh tempo Senin, 4 Jan 2027.",
		"Jatuh tempo Selasa, 4 Jan 2027.":          "Jatuh tempo Senin, 4 Jan 2027.",
		"Belanja Jumat 26 Des dan Minggu 27 Des.":  "Belanja Sabtu 26 Des dan Minggu 27 Des.",
		"Kamis tanggal 2 Januari":                  "Sabtu tanggal 2 Januari",
		"Minggu 28 Des sampai 3 Jan belanja naik.": "Minggu 28 Des sampai 3 Jan belanja naik.",
		"## Sisa\n**Rp1.000** #1":                  "Sisa\nRp1.000 #1",
		"minggu 2 Jan":                             "minggu 2 Jan",
		"Senin 31 Feb 2027":                        "Senin 31 Feb 2027",
		"Tanggal 2027-01-04 dan kode 2027-13-45.":  "Tanggal 4 Jan 2027 dan kode 2027-13-45.",
		"Sisa Rp1.000.000 sampai 31 Jan, 31 hari.": "Sisa Rp1.000.000 sampai 31 Jan, 31 hari.",
	} {
		if got := putRight(said, today); got != want {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
}

func TestLeaked(t *testing.T) {
	got := leaked("Menurut if_as_now dari get_goals, warung_bu_sri pas.", []string{"get_goals"}, []string{`{"if_as_now":"Jan","merchant":"warung_bu_sri"}`})
	if fmt.Sprint(got) != "[if_as_now get_goals]" {
		t.Errorf("leaked = %v", got)
	}
}

func TestPromises(t *testing.T) {
	for text, want := range map[string]int{
		"Sisa Anda Rp1.250.000. Hal itu saya usulkan agar disimpan, silakan periksa di bawah jawaban. Tunda dulu.": 1,
		"Usulannya ada di bawah.":                                  1,
		"Kebiasaan itu bisa disimpan di bawah jawaban ini.":        1,
		"Supaya saya ingat, ketuk Simpan di bawah jawaban.":        1,
		"Usulannya bisa Anda simpan, lalu dipakai lain kali.":      0,
		"Usulannya bisa disimpan, lalu dipakai lain kali.":         1,
		"Usulan saya, simpan Rp500.000 ke dana darurat.":           0,
		"Saya usulkan jajan di bawah Rp40.000 per hari.":           0,
		"Dana darurat Anda di bawah target, jadi simpan sebagian.": 0,
		"Ingat, Paylater jatuh tempo Senin.":                       0,
	} {
		if got := promises(text, false); len(got) != want {
			t.Errorf("%q: %q", text, got)
		}
	}
	const draft = "Periksa kopi Rp18.000, lalu simpan di bawah jawaban."
	if len(promises(draft, true)) != 0 || len(promises(draft, false)) != 1 {
		t.Error("a draft is something to save, and only when it is there")
	}
	got := withoutPromise("Sisa Anda Rp1.250.000.\n\nHal itu saya usulkan agar disimpan, periksa di bawah jawaban. Tunda servisnya.", false)
	if !strings.HasPrefix(got, "Sisa Anda Rp1.250.000.\n\nTunda servisnya.\n\nHal yang perlu diingat belum tersimpan.") {
		t.Errorf("%q", got)
	}
}

func TestPropose(t *testing.T) {
	asked := []string{"Makan 750rb, bensin 150rb sebulan. Gaji akhir bulan saya pakai untuk bulan depan."}
	kept := []memory{{Content: "Anda ngekos."}}
	wrote := func(amount int64) bool { return wrote(amount, asked[0]) }
	for _, tt := range []struct {
		name, arguments string
		made            string
		result          string // part of it
	}{
		{"a fact", `{"facts":["Gaji akhir bulan dipakai untuk bulan berikutnya."]}`, "fact Gaji akhir bulan dipakai untuk bulan berikutnya.", `"saved":false`},
		{"the living cost, added up here", `{"living_costs":[750000,150000]}`, "living_cost Biaya hidup sebulan 900000", ""},
		{"already added up", `{"living_costs":[900000]}`, "", "persis"},
		{"known already", `{"facts":["anda ngekos."]}`, "", ""},
		{"an amount from nowhere", `{"facts":["Anda menabung Rp500.000 sebulan."]}`, "", "tidak ditulis"},
		{"a card", `{"facts":["Kartu Anda 4111 1111 1111 1111."]}`, "", "nomor pribadi"},
		{"nonsense", `[]`, "", "tidak bisa dibaca"},
	} {
		made, result, err := propose(tt.arguments, asked, kept, wrote)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range made {
			line := p.Kind + " " + p.Content
			if p.Amount != nil {
				line += fmt.Sprint(" ", *p.Amount)
			}
			got = append(got, line)
		}
		if strings.Join(got, "; ") != tt.made || !strings.Contains(result, tt.result) {
			t.Errorf("%s: %q, %s", tt.name, got, result)
		}
	}
}
