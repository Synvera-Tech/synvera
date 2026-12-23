package repository

import (
	"testing"

	"synvera/backend/internal/models"
	"synvera/backend/internal/service"
)

// N3 read-path tests for the normative modifier layer (ADR-005).
//
// These prove the repository loads the seeded modifiers correctly and — critically —
// that the modifier table does NOT influence the valuation engine yet (stage N3).
// The engine consumes SelectedCode.BillingMode from the request, never the modifier
// table, so calculations remain identical to pre-N3 behaviour.

func TestFileRepository_GetCodeModifiers_Count(t *testing.T) {
	repo := NewFileRepository()
	mods, err := repo.GetCodeModifiers()
	if err != nil {
		t.Fatalf("GetCodeModifiers: %v", err)
	}
	count := map[models.Specialty]int{}
	for key := range mods {
		count[key.Specialty]++
	}
	if count[models.SpecialtySpine] != 24 || count[models.SpecialtyNeurosurgery] != 21 {
		t.Fatalf("seeded modifiers = %v, want 24 SPINE and 21 NEUROSURGERY", count)
	}
}

func TestFileRepository_GetCodeModifiers_Fields(t *testing.T) {
	repo := NewFileRepository()
	mods, _ := repo.GetCodeModifiers()

	cases := []struct {
		code        string
		billingMode models.BillingMode
		lateral     string
		via         string
		hasDecr     bool
	}{
		{"3.07.15.01-6", models.BillingModeSegment, "NO_DUPLICATE", "SPINE_50", false},
		{"3.07.15.19-9", models.BillingModeVertebra, "NO_DUPLICATE", "SPINE_50", false},
		{"4.08.13.36-3", models.BillingModeStructure, "NO_DUPLICATE", "SPINE_50", false},
		{"3.06.01.02-9", models.BillingModeStructureDecrement, "NO_DUPLICATE", "SPINE_50", true},
		{"3.07.15.05-9", models.BillingModeProcedure, "NONE", "SPINE_50", false},
	}
	for _, c := range cases {
		m, ok := mods.For(c.code, models.SpecialtySpine)
		if !ok {
			t.Errorf("%s: missing modifier", c.code)
			continue
		}
		if m.BillingMode != c.billingMode {
			t.Errorf("%s: billing_mode = %q, want %q", c.code, m.BillingMode, c.billingMode)
		}
		if m.LateralityRule != c.lateral {
			t.Errorf("%s: laterality_rule = %q, want %q", c.code, m.LateralityRule, c.lateral)
		}
		if m.ViaRule != c.via {
			t.Errorf("%s: via_rule = %q, want %q", c.code, m.ViaRule, c.via)
		}
		if (m.DecrementPct != nil) != c.hasDecr {
			t.Errorf("%s: decrement presence = %v, want %v", c.code, m.DecrementPct != nil, c.hasDecr)
		}
		if c.hasDecr && (m.DecrementPct == nil || *m.DecrementPct != 30.0) {
			t.Errorf("%s: expected decrement_pct=30.0", c.code)
		}
	}
}

// Every seeded row must carry full provenance and be clinically CONFIRMED,
// and must NOT be marked implemented/verified until stage N5.
func TestFileRepository_GetCodeModifiers_Provenance(t *testing.T) {
	repo := NewFileRepository()
	mods, _ := repo.GetCodeModifiers()
	for key, m := range mods {
		code := key.CBHPMCode
		if m.Confidence != "CONFIRMED" {
			t.Errorf("%s: confidence = %q, want CONFIRMED", code, m.Confidence)
		}
		if m.SourceDocument == "" || m.SourceVersion == "" || m.SourceExcerpt == "" || m.SourcePage == nil {
			t.Errorf("%s: incomplete provenance", code)
		}
		wantVersion := "3ª ed. 2025"
		if m.Specialty == models.SpecialtyNeurosurgery {
			wantVersion = "2018"
		}
		if m.LateralityRule == "CBHPM_4_3" {
			wantVersion = "2022"
		}
		if m.SourceVersion != wantVersion {
			t.Errorf("%s (%s): source_version = %q, want %q", code, m.Specialty, m.SourceVersion, wantVersion)
		}
	}
}

// The returned map must be a defensive copy: mutating it must not corrupt the repo.
func TestFileRepository_GetCodeModifiers_ReturnsCopy(t *testing.T) {
	repo := NewFileRepository()
	mods, _ := repo.GetCodeModifiers()
	key := models.CodeModifierKey{CBHPMCode: "3.07.15.01-6", Specialty: models.SpecialtySpine}
	delete(mods, key)
	again, _ := repo.GetCodeModifiers()
	if _, ok := again[key]; !ok {
		t.Fatal("mutating the returned map corrupted the repository")
	}
}

// Golden parity: a PER_SEGMENT code (3.07.15.01-6) has a modifier in the table, but
// the engine still applies ×1 because it reads BillingMode from the SelectedCode
// (request/catalog = PER_PROCEDURE), NOT the modifier table. This proves N3 changes
// no calculation. The value must equal the same code billed as a plain procedure.
func TestEngineIgnoresModifierTable_N3(t *testing.T) {
	repo := NewFileRepository()
	portes, _ := repo.GetPorteValues("")

	// A code that HAS a PER_SEGMENT modifier in the table, submitted with the current
	// default catalog billing mode (PER_PROCEDURE) and a quantity of 3.
	withQty := []models.SelectedCode{{
		CBHPMCode:        "3.07.15.01-6",
		Porte:            "12C",
		BillingMode:      models.BillingModeProcedure, // what the catalog/request sends today
		QuantitySelected: 3,
	}}
	got := service.CalculateWithPortes(withQty, 0, false, models.AccessRouteSame, nil, portes)

	// Baseline: identical input billed plainly.
	plain := []models.SelectedCode{{
		CBHPMCode:        "3.07.15.01-6",
		Porte:            "12C",
		BillingMode:      models.BillingModeProcedure,
		QuantitySelected: 1,
	}}
	want := service.CalculateWithPortes(plain, 0, false, models.AccessRouteSame, nil, portes)

	if got.FinalTotal != want.FinalTotal {
		t.Fatalf("engine consumed the modifier table (N3 must not change calc): got %.2f, want %.2f",
			got.FinalTotal, want.FinalTotal)
	}
}

// Every SBN rule is linear, keeps CBHPM access-route/laterality rules, names its unit, and
// targets a code that exists in an SBN procedure. Codes whose rule depends on the procedure sheet
// must not have a code-level rule, or they would be multiplied in every procedure.
func TestSBNModifiers_ShapeAndExclusions(t *testing.T) {
	repo := NewFileRepository()
	mods, _ := repo.GetCodeModifiers()

	inSBN := map[string]bool{}
	for _, p := range repo.procedures {
		if p.SourceVersion == "2018" {
			for _, c := range p.Codes {
				inSBN[c.Code] = true
			}
		}
	}
	for key, m := range mods {
		if key.Specialty != models.SpecialtyNeurosurgery || m.LateralityRule == "CBHPM_4_3" {
			continue
		}
		if m.BillingMode != models.BillingModeStructure || m.ViaRule != "CBHPM_DEFAULT" || m.LateralityRule != "NONE" {
			t.Errorf("%s: unexpected rule %q/%q/%q", key.CBHPMCode, m.BillingMode, m.ViaRule, m.LateralityRule)
		}
		if len(m.SupportedModifiers) != 1 {
			t.Errorf("%s: want exactly one unit hint, got %v", key.CBHPMCode, m.SupportedModifiers)
		}
		if !inSBN[key.CBHPMCode] {
			t.Errorf("%s: not present in any SBN procedure", key.CBHPMCode)
		}
	}

	for _, code := range []string{
		"3.14.01.13-9", "3.14.01.09-0", "3.14.01.10-4", "3.14.03.14-0", "4.01.03.43-9",
		"3.14.03.12-3", "3.14.03.20-4", "3.14.03.31-0", "3.14.03.07-7", "3.14.03.27-1",
		"3.14.03.26-3", "4.08.13.06-1",
	} {
		if _, ok := mods.For(code, models.SpecialtyNeurosurgery); ok {
			t.Errorf("%s: must not have a code-level rule", code)
		}
	}
}

// Sheet rules must point at a (procedure, code) pair that exists, and must not leak elsewhere.
func TestProcedureModifiers_ScopedToTheirSheet(t *testing.T) {
	repo := NewFileRepository()
	total := 0
	for _, p := range repo.procedures {
		mods, err := repo.GetProcedureModifiers([]string{p.ID})
		if err != nil {
			t.Fatal(err)
		}
		inProcedure := map[string]bool{}
		for _, c := range p.Codes {
			inProcedure[c.Code] = true
		}
		for key, m := range mods {
			total++
			if !inProcedure[key.CBHPMCode] {
				t.Errorf("%s: rule for %s, which is not in the procedure", p.Name, key.CBHPMCode)
			}
			if m.SourcePage == nil || m.SourceExcerpt == "" {
				t.Errorf("%s/%s: missing provenance", p.Name, key.CBHPMCode)
			}
		}
	}
	if total != 37 {
		t.Errorf("sheet rules resolved = %d, want 37", total)
	}
}
