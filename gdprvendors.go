// Package gdprvendors is the GDPR vendor register for Laravel for Go: the third parties you share
// personal data with, their processor contracts (Art. 28), transfers outside the EEA (Chapter V),
// periodic reviews and offboarding (Art. 28(3)(g)). Issues tells what each vendor still owes.
package gdprvendors

import (
	"context"
	"encoding/json"
	"flag"
	"slices"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
)

// Role is processor, independent controller, or joint controller.
type Role string

const (
	// Processor processes on your behalf (Art. 4(8)). Needs an Art. 28 contract.
	Processor Role = "processor"
	// Controller decides its own purposes and means (Art. 4(7)). No contract.
	Controller Role = "controller"
	// JointController decides purposes and means with you. Needs an Art. 26 arrangement.
	JointController Role = "joint_controller"
)

// NeedsAgreement reports whether the role needs a contract.
func (r Role) NeedsAgreement() bool { return r != Controller }

// Risk sets how often the vendor is reviewed.
type Risk string

const (
	Low    Risk = "low"
	Medium Risk = "medium"
	High   Risk = "high"
)

// TransferMechanism is the ground for a transfer outside the EEA (Chapter V).
type TransferMechanism string

const (
	// Adequacy is Art. 45, such as the EU-US Data Privacy Framework.
	Adequacy TransferMechanism = "adequacy"
	// StandardClauses is Art. 46(2)(c).
	StandardClauses TransferMechanism = "standard_clauses"
	// BindingCorporateRules is Art. 47.
	BindingCorporateRules TransferMechanism = "binding_corporate_rules"
	// CodesCertification is Art. 46(2)(e) and (f).
	CodesCertification TransferMechanism = "codes_certification"
	// AdHocClauses is Art. 46(3)(a), authorised by the supervisory authority.
	AdHocClauses TransferMechanism = "ad_hoc_clauses"
	// AdministrativeArrangements is Art. 46(3)(b), public authorities.
	AdministrativeArrangements TransferMechanism = "administrative_arrangements"
	// Derogation is Art. 49.
	Derogation TransferMechanism = "derogation"
)

// Issue is a gap to fix.
type Issue string

const (
	AgreementMissing         Issue = "agreement_missing"
	AgreementExpired         Issue = "agreement_expired"
	AgreementIncomplete      Issue = "agreement_incomplete"
	TransferMechanismMissing Issue = "transfer_mechanism_missing"
	ReviewDue                Issue = "review_due"
	DataReturnPending        Issue = "data_return_pending"
)

var descriptions = map[Issue]string{
	AgreementMissing:         "No signed data processing agreement",
	AgreementExpired:         "The data processing agreement has expired",
	AgreementIncomplete:      "The data processing agreement misses checklist items",
	TransferMechanismMissing: "Outside the EEA without a Chapter V transfer mechanism",
	ReviewDue:                "Periodic review is due",
	DataReturnPending:        "Relationship ended, data deletion or return not confirmed (Art. 28(3)(g))",
}

// Description is the issue in words.
func (i Issue) Description() string { return descriptions[i] }

// EEA is the European Economic Area: EU member states plus Iceland, Liechtenstein and Norway.
var EEA = []string{"AT", "BE", "BG", "HR", "CY", "CZ", "DK", "EE", "FI", "FR", "DE", "GR", "HU", "IE", "IT", "LV",
	"LT", "LU", "MT", "NL", "PL", "PT", "RO", "SK", "SI", "ES", "SE", "IS", "LI", "NO"}

// Vendor is a third party you share personal data with.
type Vendor struct {
	ID   int64
	Name string
	// Document is the company registration number.
	Document       *string
	Role           Role
	Services       *string
	DataCategories *db.JSON[[]string]
	// Country is ISO 3166-1 alpha-2; IE when empty.
	Country           string
	TransferMechanism *TransferMechanism
	// Risk is medium when empty.
	Risk         Risk
	DpaSignedAt  *date.Date
	DpaExpiresAt *date.Date
	// DpaChecklist is checklist key => ticked.
	DpaChecklist   *db.JSON[map[string]bool]
	Contact        *string
	ReviewedAt     *time.Time
	TerminatedAt   *time.Time
	DataReturnedAt *time.Time
	Notes          *string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (Vendor) TableName() string { return "gdpr_vendors" }

// Creating fills the defaults of the table.
func (v *Vendor) Creating(context.Context) error {
	if v.Country == "" {
		v.Country = "IE"
	}
	if v.Risk == "" {
		v.Risk = Medium
	}
	return nil
}

// ChecklistItem is what a DPA must cover.
type ChecklistItem struct{ Key, Text string }

// Config is the DPA checklist, the review intervals and the countries needing no transfer
// mechanism.
type Config struct {
	Checklist []ChecklistItem
	// ReviewMonths between reviews, per risk tier (12 when missing).
	ReviewMonths map[Risk]int
	// EEA countries (ISO 3166-1 alpha-2) need no transfer mechanism; default EEA.
	EEA []string
}

// DefaultConfig is the Art. 28 checklist, reviews every 36/24/12 months and the EEA.
func DefaultConfig() Config {
	return Config{
		Checklist: []ChecklistItem{
			{"instructions", "Processes personal data only on documented instructions from the controller (Art. 28(3)(a))"},
			{"confidentiality", "People authorised to process the data are bound to confidentiality (Art. 28(3)(b))"},
			{"security_measures", "Takes the security measures required by Art. 32 (Art. 28(3)(c))"},
			{"sub_processors", "Engages sub-processors only with authorisation and the same obligations (Art. 28(2) and (4))"},
			{"data_subject_rights", "Assists the controller in answering data subject requests (Art. 28(3)(e))"},
			{"compliance_assistance", "Assists with security, breach notification, DPIAs and prior consultation (Art. 28(3)(f))"},
			{"international_transfers", "Transfers outside the EEA only under a Chapter V mechanism"},
			{"deletion_on_termination", "Deletes or returns all personal data at the end of the services (Art. 28(3)(g))"},
			{"audits", "Makes information available and allows audits and inspections (Art. 28(3)(h))"},
		},
		ReviewMonths: map[Risk]int{Low: 36, Medium: 24, High: 12},
		EEA:          slices.Clone(EEA),
	}
}

// Package registers the gdpr_vendors migration and gdpr:vendors.
type Package struct {
	configure []func(cfg *Config)
	config    Config
}

// New returns the package.
func New(configure ...func(cfg *Config)) *Package {
	p := &Package{configure: configure, config: DefaultConfig()}
	for _, c := range configure {
		c(&p.config)
	}
	return p
}

// Register adds the migration, the command and the service.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := DefaultConfig()
	for _, c := range p.configure {
		c(&cfg)
	}
	p.config = cfg
	app.Services(p)
	app.Migrations(Migrations...)
	app.Commands(&VendorsCommand{})
	return nil
}

// From resolves the registered service.
func From(ctx context.Context) *Package { return laravel.ServicesOf[*Package](ctx) }

// MissingChecklistItems lists the checklist keys not ticked yet.
func (p *Package) MissingChecklistItems(v Vendor) []string {
	missing := []string{}
	for _, item := range p.config.Checklist {
		if v.DpaChecklist == nil || !v.DpaChecklist.V[item.Key] {
			missing = append(missing, item.Key)
		}
	}
	return missing
}

// IsAbroad reports a vendor outside the EEA.
func (p *Package) IsAbroad(v Vendor) bool {
	return !slices.ContainsFunc(p.config.EEA, func(c string) bool { return strings.EqualFold(c, v.Country) })
}

// NextReviewAt is the last review (or the creation) plus the risk tier's interval.
func (p *Package) NextReviewAt(v Vendor) time.Time {
	months, ok := p.config.ReviewMonths[v.Risk]
	if !ok {
		months = 12
	}
	from := v.CreatedAt
	if v.ReviewedAt != nil {
		from = *v.ReviewedAt
	}
	return from.AddDate(0, months, 0)
}

// Issues lists the gaps to fix. An ended relationship only owes the confirmation that the data
// was deleted or returned.
func (p *Package) Issues(ctx context.Context, v Vendor) []Issue {
	issues := []Issue{}
	if v.TerminatedAt != nil {
		if v.DataReturnedAt == nil {
			issues = append(issues, DataReturnPending)
		}
		return issues
	}
	if v.Role.NeedsAgreement() {
		switch {
		case v.DpaSignedAt == nil:
			issues = append(issues, AgreementMissing)
		case v.DpaExpiresAt != nil && v.DpaExpiresAt.Before(date.Today(ctx)):
			issues = append(issues, AgreementExpired)
		}
		if v.DpaSignedAt != nil && len(p.MissingChecklistItems(v)) > 0 {
			issues = append(issues, AgreementIncomplete)
		}
	}
	if p.IsAbroad(v) && v.TransferMechanism == nil {
		issues = append(issues, TransferMechanismMissing)
	}
	if p.NextReviewAt(v).Before(date.Now(ctx)) {
		issues = append(issues, ReviewDue)
	}
	return issues
}

// Active returns the vendors not terminated, by name.
func Active(ctx context.Context) ([]Vendor, error) {
	return model.Query[Vendor]().WhereNull("terminated_at").OrderBy("name").Get(ctx)
}

// MarkReviewed records a review now.
func MarkReviewed(ctx context.Context, v *Vendor) error {
	return model.Update(ctx, v, db.Values{"reviewed_at": date.Now(ctx)})
}

// Terminate records that the contract ended.
func Terminate(ctx context.Context, v *Vendor) error {
	return model.Update(ctx, v, db.Values{"terminated_at": date.Now(ctx)})
}

// ConfirmDataReturned records that the vendor deleted or returned the data.
func ConfirmDataReturned(ctx context.Context, v *Vendor) error {
	return model.Update(ctx, v, db.Values{"data_returned_at": date.Now(ctx)})
}

// Row is one row of the gdpr:vendors report.
type Row struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Role       Role    `json:"role"`
	Country    string  `json:"country"`
	Risk       Risk    `json:"risk"`
	NextReview string  `json:"next_review,omitempty"`
	Issues     []Issue `json:"issues"`
}

// Report lists every vendor (or only those with issues), by name.
func (p *Package) Report(ctx context.Context, onlyIssues bool) ([]Row, error) {
	vendors, err := model.Query[Vendor]().OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	rows := []Row{}
	for _, v := range vendors {
		row := Row{ID: v.ID, Name: v.Name, Role: v.Role, Country: v.Country, Risk: v.Risk, Issues: p.Issues(ctx, v)}
		if v.TerminatedAt == nil {
			row.NextReview = p.NextReviewAt(v).Format(time.DateOnly)
		}
		if !onlyIssues || len(row.Issues) > 0 {
			rows = append(rows, row)
		}
	}
	return rows, nil
}

// VendorsCommand is gdpr:vendors [--json] [--issues].
type VendorsCommand struct{ json, issues bool }

func (*VendorsCommand) Name() string { return "gdpr:vendors" }
func (*VendorsCommand) Description() string {
	return "List the vendors you share personal data with and what each one still owes"
}
func (c *VendorsCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&c.json, "json", false, "Output as JSON")
	flags.BoolVar(&c.issues, "issues", false, "Only vendors with issues")
}
func (c *VendorsCommand) Run(ctx context.Context, out *console.Console) error {
	rows, err := From(ctx).Report(ctx, c.issues)
	if err != nil {
		return err
	}
	if c.json {
		b, err := json.MarshalIndent(rows, "", "  ")
		if err != nil {
			return err
		}
		out.Line(string(b))
		return nil
	}
	if len(rows) == 0 {
		out.Info("No vendors to show.")
		return nil
	}
	withIssues := 0
	for _, row := range rows {
		next := row.NextReview
		if next == "" {
			next = "-"
		}
		out.Linef("#%d %s (%s, %s, %s risk) next review: %s", row.ID, row.Name, row.Role, row.Country, row.Risk, next)
		for _, issue := range row.Issues {
			out.Linef("    - %s", issue.Description())
		}
		if len(row.Issues) > 0 {
			withIssues++
		}
	}
	if withIssues > 0 {
		out.Linef("%d vendor(s) with issues.", withIssues)
	}
	return nil
}

// Migrations creates gdpr_vendors; Register adds it.
var Migrations = []db.Migration{{Name: "2026_12_07_000000_create_gdpr_vendors_table", Run: func(ctx context.Context) error {
	return schema.Create(ctx, "gdpr_vendors", func(t *schema.Blueprint) {
		t.ID()
		t.String("name")
		t.String("document").Nullable()
		t.String("role")
		t.Text("services").Nullable()
		t.JSON("data_categories").Nullable()
		t.String("country").Default("IE")
		t.String("transfer_mechanism").Nullable()
		t.String("risk").Default("medium")
		t.Date("dpa_signed_at").Nullable()
		t.Date("dpa_expires_at").Nullable()
		t.JSON("dpa_checklist").Nullable()
		t.String("contact").Nullable()
		t.Timestamp("reviewed_at").Nullable()
		t.Timestamp("terminated_at").Nullable()
		t.Timestamp("data_returned_at").Nullable()
		t.Text("notes").Nullable()
		t.Timestamps()
	})
}}}
