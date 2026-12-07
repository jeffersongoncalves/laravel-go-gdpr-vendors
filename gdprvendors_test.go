package gdprvendors_test

import (
	"slices"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/jeffersongoncalves/laravel-go-gdpr-vendors"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestIssuesFollowTheVendorLifecycle(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{
		Drivers: []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{gdprvendors.New(func(cfg *gdprvendors.Config) {
			cfg.Checklist = []gdprvendors.ChecklistItem{{"instructions", "Instructions"}, {"audits", "Audits"}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}), laraveltest.RefreshDatabase)
	ctx := client.Context()
	vendors := gdprvendors.From(ctx)
	issues := func(v gdprvendors.Vendor, want ...gdprvendors.Issue) {
		t.Helper()
		if got := vendors.Issues(ctx, v); !slices.Equal(got, want) {
			t.Errorf("%s issues = %v, want %v", v.Name, got, want)
		}
	}

	signed := must(date.Parse("2026-01-10"))
	checklist := db.NewJSON(map[string]bool{"instructions": true})
	stripe := gdprvendors.Vendor{Name: "Stripe", Role: gdprvendors.Processor, Country: "US", Risk: gdprvendors.High,
		DpaSignedAt: &signed, DpaChecklist: &checklist}
	ok(t, model.Create(ctx, &stripe))
	if got := vendors.MissingChecklistItems(stripe); !slices.Equal(got, []string{"audits"}) {
		t.Errorf("missing = %v", got)
	}
	issues(stripe, gdprvendors.AgreementIncomplete, gdprvendors.TransferMechanismMissing)

	bank := gdprvendors.Vendor{Name: "Bank", Role: gdprvendors.Controller, CreatedAt: time.Now().AddDate(-4, 0, 0)}
	ok(t, model.Create(ctx, &bank))
	if bank.Risk != gdprvendors.Medium || bank.Country != "IE" {
		t.Errorf("defaults = %s %s", bank.Risk, bank.Country)
	}
	issues(bank, gdprvendors.ReviewDue) // controllers need no DPA

	clauses := gdprvendors.StandardClauses
	acme := gdprvendors.Vendor{Name: "Acme", Role: gdprvendors.JointController, Country: "PT", TransferMechanism: &clauses}
	ok(t, model.Create(ctx, &acme))
	issues(acme, gdprvendors.AgreementMissing)
	if n := len(must(vendors.Report(ctx, true))); n != 3 {
		t.Errorf("report with issues = %d", n)
	}
	client.Command("gdpr:vendors --issues").AssertSuccessful().
		AssertOutputContains("Outside the EEA without a Chapter V transfer mechanism").AssertOutputContains("3 vendor(s) with issues.")

	ok(t, gdprvendors.Terminate(ctx, &stripe))
	issues(stripe, gdprvendors.DataReturnPending)
	ok(t, gdprvendors.ConfirmDataReturned(ctx, &stripe))
	issues(stripe)
	var names []string
	for _, v := range must(gdprvendors.Active(ctx)) {
		names = append(names, v.Name)
	}
	if !slices.Equal(names, []string{"Acme", "Bank"}) {
		t.Errorf("active = %v", names)
	}

	ok(t, gdprvendors.MarkReviewed(ctx, &acme))
	if !vendors.NextReviewAt(acme).After(time.Now().AddDate(0, 23, 0)) {
		t.Errorf("next review = %v", vendors.NextReviewAt(acme))
	}
	rows := must(vendors.Report(ctx, false))
	if len(rows) != 3 || rows[2].NextReview != "" {
		t.Errorf("rows = %+v: terminated vendors are not reviewed", rows)
	}
}
