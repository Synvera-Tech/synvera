package handlers_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"synvera/backend/internal/generated"
	"synvera/backend/internal/repository"
)

// N5a (endpoint): POST /api/calculate must enrich each code with the normative rule from the
// database — the backend is the numerical authority. A spine PER_VERTEBRA code submitted with
// the catalog's PER_PROCEDURE billing mode and quantity 2 must be billed ×2, while the same
// code in a neurosurgery context (specialty NEUROSURGERY) is NOT enriched (×1).
func TestCalculateEndpoint_AppliesNormativeModifiers(t *testing.T) {
	repo := repository.NewFileRepository()
	mux := testMux(repo, "user-calc-modifiers")

	qty := 2
	calc := func(specialty generated.Specialty) generated.CodeBreakdown {
		req := generated.CalculateRequest{
			SelectedCodes: []generated.SelectedCode{{
				CbhpmCode:   "3.07.15.19-9", // Laminectomia — PER_VERTEBRA in the modifier table
				Description: "Laminectomia",
				Porte:       "9C",
				// Client sends the catalog default; the backend must override it for spine.
				BillingMode:       generated.BillingModePERPROCEDURE,
				Specialty:         specialty,
				LateralitySupport: false,
				QuantitySelected:  &qty,
			}},
			AccessRouteType:    generated.Same,
			RequiresAnesthesia: false,
		}
		w := postCalculateRequest(t, mux, req)
		if w.Code != http.StatusOK {
			t.Fatalf("calculate (%s): status %d, body %s", specialty, w.Code, w.Body.String())
		}
		var resp generated.CalculateResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if len(resp.CodeBreakdown) != 1 {
			t.Fatalf("expected 1 code breakdown, got %d", len(resp.CodeBreakdown))
		}
		return resp.CodeBreakdown[0]
	}

	// SPINE: enriched to PER_VERTEBRA → ×2.
	spine := calc(generated.SPINE)
	if spine.BillingMode != generated.BillingModePERVERTEBRA {
		t.Errorf("spine billing_mode = %q, want PER_VERTEBRA (backend override)", spine.BillingMode)
	}
	if spine.QuantityMultiplier != 2 {
		t.Errorf("spine quantity_multiplier = %v, want 2", spine.QuantityMultiplier)
	}
	if spine.AdjustedValue != spine.BaseValue*2 {
		t.Errorf("spine adjusted = %v, want base×2 = %v", spine.AdjustedValue, spine.BaseValue*2)
	}

	// NEUROSURGERY: not enriched → stays PER_PROCEDURE, ×1.
	neuro := calc(generated.NEUROSURGERY)
	if neuro.QuantityMultiplier != 1 {
		t.Errorf("neuro quantity_multiplier = %v, want 1 (no enrichment)", neuro.QuantityMultiplier)
	}
	if neuro.AdjustedValue != neuro.BaseValue {
		t.Errorf("neuro adjusted = %v, want base = %v", neuro.AdjustedValue, neuro.BaseValue)
	}
}

// A9 (endpoint): a second anesthesiologist (60%) is added for an AN8 procedure when requested.
func TestCalculateEndpoint_AnesthesiaAssistantForAN8(t *testing.T) {
	repo := repository.NewFileRepository()
	mux := testMux(repo, "user-anesthesia-assistant")

	assistant := true
	req := generated.CalculateRequest{
		SelectedCodes: []generated.SelectedCode{{
			CbhpmCode:   "3.07.15.01-6", // anesthetic porte AN8
			Description: "Artrodese", Porte: "12C",
			BillingMode: generated.BillingModePERPROCEDURE, Specialty: generated.SPINE,
			LateralitySupport: false,
		}},
		AccessRouteType:     generated.Same,
		RequiresAnesthesia:  true,
		AnesthesiaAssistant: &assistant,
	}
	w := postCalculateRequest(t, mux, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var resp generated.CalculateResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.AnesthesiaPorte == nil || *resp.AnesthesiaPorte != 8 {
		t.Fatalf("anesthesia_porte = %v, want 8", resp.AnesthesiaPorte)
	}
	if resp.AnesthesiaAssistantFee == nil {
		t.Fatal("anesthesia_assistant_fee missing")
	}
	want := resp.AnesthesiologistFee * 0.60
	if diff := *resp.AnesthesiaAssistantFee - want; diff > 0.01 || diff < -0.01 {
		t.Errorf("assistant fee = %v, want %v (60%% of anesthesiologist)", *resp.AnesthesiaAssistantFee, want)
	}

	// The prospective valuation toggle excludes both the base anesthesiologist fee and its
	// anesthesia-specific additions, while the porte remains available as calculation context.
	req.RequiresAnesthesia = false
	w = postCalculateRequest(t, mux, req)
	if w.Code != http.StatusOK {
		t.Fatalf("excluded anesthesia status %d: %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode excluded anesthesia: %v", err)
	}
	if resp.AnesthesiologistFee != 0 {
		t.Errorf("excluded anesthesiologist fee = %v, want 0", resp.AnesthesiologistFee)
	}
	if resp.AnesthesiaAssistantFee == nil || *resp.AnesthesiaAssistantFee != 0 {
		t.Errorf("excluded assistant fee = %v, want 0", resp.AnesthesiaAssistantFee)
	}
}

// SBN per-vessel angiography (Manual SBN 2018 p.99, "valor x4") is multiplied by the backend even
// though the client sends PER_PROCEDURE.
func TestCalculateEndpoint_AppliesSBNPerVesselRule(t *testing.T) {
	mux := testMux(repository.NewFileRepository(), "user-calc-sbn")
	qty := 4
	w := postCalculateRequest(t, mux, generated.CalculateRequest{
		SelectedCodes: []generated.SelectedCode{{
			CbhpmCode: "4.08.12.04-9", Description: "Angiografia seletiva", Porte: "4C",
			BillingMode: generated.BillingModePERPROCEDURE, Specialty: generated.NEUROSURGERY,
			QuantitySelected: &qty,
		}},
		AccessRouteType: generated.Same,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var resp generated.CalculateResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got := resp.CodeBreakdown[0]; got.QuantityMultiplier != 4 || got.AdjustedValue != got.BaseValue*4 {
		t.Errorf("multiplier = %v, adjusted = %v (base %v), want ×4", got.QuantityMultiplier, got.AdjustedValue, got.BaseValue)
	}
}

// The electrode code is billed per target only in the sheets that say so (Manual SBN p.119-120).
func TestCalculateEndpoint_SheetRuleOnlyInItsProcedure(t *testing.T) {
	repo := repository.NewFileRepository()
	mux := testMux(repo, "user-calc-sheet")
	qty := 2
	for query, want := range map[string]float32{
		"TRANSTORNOS DE MOVIMENTO (Estimulação": 2,
		"CATETER DE PIC": 1,
	} {
		found, err := repo.Search(query)
		if err != nil || len(found) == 0 {
			t.Fatalf("search %q: %v (%d results)", query, err, len(found))
		}
		ids := []string{found[0].ID}
		w := postCalculateRequest(t, mux, generated.CalculateRequest{
			SelectedProcedureIds: &ids,
			SelectedCodes: []generated.SelectedCode{{
				CbhpmCode: "3.14.01.10-4", Description: "Eletrodos", Porte: "10A",
				BillingMode: generated.BillingModePERPROCEDURE, Specialty: generated.NEUROSURGERY,
				QuantitySelected: &qty,
			}},
			AccessRouteType: generated.Same,
		})
		if w.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", query, w.Code, w.Body.String())
		}
		var resp generated.CalculateResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if got := resp.CodeBreakdown[0].QuantityMultiplier; got != want {
			t.Errorf("%s: multiplier = %v, want %v", query, got, want)
		}
	}
}
