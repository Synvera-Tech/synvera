package repository

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// TestCatalogMatchesManualSheets compares every procedure with the inventory of manual sheets,
// in both directions. The inventory is read from the PDFs by data/audit_catalog_coverage.py,
// independently of the import parsers, so a code dropped by an importer fails here.
func TestCatalogMatchesManualSheets(t *testing.T) {
	raw, err := os.ReadFile("testdata/manual_sheets.json")
	if err != nil {
		t.Fatal(err)
	}
	var sheets []struct {
		Manual        string `json:"manual"`
		Page          int    `json:"page"`
		ProcedureName string `json:"procedure_name"`
		Codes         []struct {
			Code  string `json:"code"`
			Porte string `json:"porte"`
		} `json:"codes"`
		// Codes whose porte differs because the identical SBN sheet is the one in the catalog.
		SBNPorteUsedFor []string `json:"sbn_porte_used_for"`
	}
	if err := json.Unmarshal(raw, &sheets); err != nil {
		t.Fatal(err)
	}

	perManual := map[string]int{}
	inCatalog := map[string]map[string]string{}
	repo := NewFileRepository()
	for _, p := range repo.procedures {
		inCatalog[p.Name] = map[string]string{}
		for _, c := range p.Codes {
			inCatalog[p.Name][c.Code] = c.Porte
		}
	}

	covered := map[string]bool{}
	for _, s := range sheets {
		perManual[s.Manual]++
		covered[s.ProcedureName] = true
		got, ok := inCatalog[s.ProcedureName]
		if !ok {
			t.Errorf("%s p.%d: %q is not in the catalog", s.Manual, s.Page, s.ProcedureName)
			continue
		}
		printed := map[string]bool{}
		for _, c := range s.Codes {
			printed[c.Code] = true
			porte, ok := got[c.Code]
			switch {
			case !ok:
				t.Errorf("%s p.%d %s: missing code %s (%s)", s.Manual, s.Page, s.ProcedureName, c.Code, c.Porte)
			case porte != c.Porte && !slices.Contains(s.SBNPorteUsedFor, c.Code):
				t.Errorf("%s p.%d %s: %s has porte %s, manual prints %s", s.Manual, s.Page, s.ProcedureName, c.Code, porte, c.Porte)
			}
		}
		for code := range got {
			if !printed[code] {
				t.Errorf("%s p.%d %s: code %s is not in the sheet", s.Manual, s.Page, s.ProcedureName, code)
			}
		}
	}
	for name := range inCatalog {
		if !covered[name] {
			t.Errorf("%q has no manual sheet", name)
		}
	}
	if perManual["SBN"] != 140 || perManual["SPINE"] != 81 {
		t.Errorf("sheets = %v, want 140 SBN and 81 SPINE", perManual)
	}
}
