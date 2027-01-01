package ledger

import "regexp"

type categoryInput struct {
	Name     *string `json:"name"`
	Type     *string `json:"type"`
	Bucket   *string `json:"bucket"`
	Archived *bool   `json:"archived"`
}

type category struct {
	Name, Type string
	Bucket     string // "" for income
	Archived   bool
}

// The categories every account starts with (docs/02-domain-rules.md).
var defaultCategories = func() []category {
	var out []category
	for _, group := range []struct {
		kind, bucket string
		names        []string
	}{
		{"expense", "needs", []string{"Makan dan Minum", "Transportasi", "Tempat Tinggal", "Tagihan dan Langganan",
			"Kesehatan", "Pendidikan", "Keluarga", "Sedekah dan Donasi"}},
		{"expense", "wants", []string{"Pakaian dan Aksesori", "Gadget dan Elektronik", "Perawatan Diri",
			"Rumah dan Perabot", "Belanja", "Hiburan", "Hobi", "Lainnya"}},
		{"income", "", []string{"Gaji", "Bonus dan THR", "Freelance", "Lainnya"}},
	} {
		for _, name := range group.names {
			out = append(out, category{Name: name, Type: group.kind, Bucket: group.bucket})
		}
	}
	return out
}()

// salaryName finds a salary by the name of its category.
// shortcut: one without any of these words is not recognised until the user can
// mark a category.
var salaryName = regexp.MustCompile(`(?i)\b(?:gaji|gajian|upah|salary|payroll|payday|honor|honorarium)\b`)

func (c category) isSalary() bool { return c.Type == "income" && salaryName.MatchString(c.Name) }

// dailyName finds what the living cost of the user is for, among the needs.
// shortcut: by the name of the category, like a salary.
var dailyName = regexp.MustCompile(`(?i)\b(?:makan|makanan|minum|minuman|jajan|transport|transportasi|bensin|bbm|ojek|parkir|belanja|dapur|sembako|pasar|food|groceries)\b`)

func (c category) isDaily() bool { return c.Type == "expense" && dailyName.MatchString(c.Name) }

var categories = table[categoryInput, category]{
	name:    "categories",
	columns: `name, type, coalesce(bucket, ''), archived_at IS NOT NULL`,
	scan:    func(c *category) []any { return []any{&c.Name, &c.Type, &c.Bucket, &c.Archived} },
	apply: func(in categoryInput, c *category, _ bool) {
		putTrimmed(&c.Name, in.Name)
		put(&c.Type, in.Type)
		put(&c.Bucket, in.Bucket)
		put(&c.Archived, in.Archived)
	},
	check: func(c category, before *category) map[string]string {
		fields := map[string]string{}
		if message := checkName(c.Name); message != "" {
			fields["name"] = message
		}
		switch {
		case before != nil && before.Type != c.Type:
			fields["type"] = "Kategori pemasukan dan pengeluaran tidak bisa saling diubah."
		case c.Type == "income" && c.Bucket != "":
			fields["bucket"] = "Kelompok hanya untuk pengeluaran."
		case c.Type == "expense" && c.Bucket != "needs" && c.Bucket != "wants":
			fields["bucket"] = "Pilih kebutuhan atau keinginan."
		case c.Type != "income" && c.Type != "expense":
			fields["type"] = "Pilih pemasukan atau pengeluaran."
		}
		return fields
	},
	values: func(c category) ([]string, []any) {
		return []string{"name", "type", "bucket", "archived_at"},
			[]any{c.Name, c.Type, orNull(c.Bucket), nowIf(c.Archived)}
	},
	render: func(r row[category]) any {
		c := r.Fields
		return map[string]any{
			"id": r.ID, "version": r.Version, "sort_order": r.SortOrder,
			"name": c.Name, "type": c.Type, "bucket": orNull(c.Bucket), "archived": c.Archived, "salary": c.isSalary(),
		}
	},
}
