![Laravel Go GDPR Vendors](banners/laravel-go-gdpr-vendors.png)

# Laravel Go GDPR Vendors

[![Release](https://img.shields.io/github/v/release/jeffersongoncalves/laravel-go-gdpr-vendors?style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-gdpr-vendors/releases)
[![Tests](https://img.shields.io/github/actions/workflow/status/jeffersongoncalves/laravel-go-gdpr-vendors/tests.yml?branch=main&label=tests&style=flat-square)](https://github.com/jeffersongoncalves/laravel-go-gdpr-vendors/actions/workflows/tests.yml)
[![License](https://img.shields.io/github/license/jeffersongoncalves/laravel-go-gdpr-vendors?style=flat-square)](LICENSE.md)

GDPR vendor register for [Laravel for Go](https://go.laravel.com): the third parties you share personal data with, their processor contracts (Art. 28), transfers outside the EEA (Chapter V), periodic reviews and offboarding (Art. 28(3)(g)). `Issues` tells what each vendor still owes.

Go port of [jeffersongoncalves/laravel-gdpr-vendors](https://github.com/jeffersongoncalves/laravel-gdpr-vendors).

> Laravel for Go is in beta (0.x). This module follows it and may break with it until 1.0.

## Installation

```bash
go get github.com/jeffersongoncalves/laravel-go-gdpr-vendors
```

```go
import "github.com/jeffersongoncalves/laravel-go-gdpr-vendors"

laravel.Options{
	Packages: []laravel.Package{gdprvendors.New()}, // gdpr_vendors migration + gdpr:vendors
}
```

`gdprvendors.New(func(cfg *gdprvendors.Config){ ... })` changes the DPA checklist (9 Art. 28 items: instructions, confidentiality, security measures, sub-processors, data subject rights, compliance assistance, international transfers, deletion on termination, audits), the review intervals (`ReviewMonths`: low 36, medium 24, high 12) or the countries needing no transfer mechanism (`EEA`, the 30 EEA states).

## Usage

```go
signed := must(date.Parse("2026-01-10"))
checklist := db.NewJSON(map[string]bool{"instructions": true, "audits": true})
stripe := gdprvendors.Vendor{Name: "Stripe", Role: gdprvendors.Processor, Country: "US",
	Risk: gdprvendors.High, DpaSignedAt: &signed, DpaChecklist: &checklist}
model.Create(ctx, &stripe)

vendors := gdprvendors.From(ctx)
vendors.Issues(ctx, stripe)                // [agreement_incomplete transfer_mechanism_missing]
vendors.MissingChecklistItems(stripe)      // keys not ticked
vendors.NextReviewAt(stripe)

gdprvendors.MarkReviewed(ctx, &stripe)
gdprvendors.Terminate(ctx, &stripe)        // then it only owes the data return
gdprvendors.ConfirmDataReturned(ctx, &stripe)
gdprvendors.Active(ctx)
vendors.Report(ctx, true)                  // only vendors with issues
```

Roles: `Processor`, `Controller` (no contract), `JointController`. Transfer mechanisms: `Adequacy`, `StandardClauses`, `BindingCorporateRules`, `CodesCertification`, `AdHocClauses`, `AdministrativeArrangements`, `Derogation`.

```bash
your-app gdpr:vendors [--issues] [--json]
```

Errors come back as `error` (query errors). Differences from the PHP package: no notifications; the checks are methods of the registered package (they need its config).

## Testing

```bash
go test ./...
```

## License

The MIT License (MIT). See [LICENSE](LICENSE.md).
