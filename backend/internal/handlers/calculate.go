package handlers

import (
	"encoding/json"
	"log"
	"net/http"

	"synvera/backend/internal/generated"
	"synvera/backend/internal/models"
	"synvera/backend/internal/repository"
	"synvera/backend/internal/service"
)

// makeCalculateHandler returns a POST /api/calculate handler that resolves the active
// CBHPM version from the repository before running the valuation engine. This ensures
// every calculation uses the porte table that was active at request time and records
// the version ID so historical snapshots can be replayed deterministically.
func makeCalculateHandler(repo repository.Repository) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var req generated.CalculateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json body", http.StatusBadRequest)
			return
		}

		if len(req.SelectedCodes) == 0 {
			http.Error(w, "selected_codes must not be empty", http.StatusBadRequest)
			return
		}
		if req.AccessRouteType != generated.Same && req.AccessRouteType != generated.Different {
			http.Error(w, "access_route_type must be 'same' or 'different'", http.StatusBadRequest)
			return
		}

		// Resolve active CBHPM version and its porte table from the repository.
		version, err := repo.GetActivePorteVersion()
		if err != nil {
			log.Printf("calculate: get active cbhpm version: %v", err)
			http.Error(w, "versão CBHPM ativa não encontrada", http.StatusInternalServerError)
			return
		}

		porteValues, err := repo.GetPorteValues(version.ID)
		if err != nil {
			log.Printf("calculate: get porte values for version %s: %v", version.ID, err)
			http.Error(w, "erro ao carregar tabela de portes", http.StatusInternalServerError)
			return
		}

		requestedCodes := make([]string, 0, len(req.SelectedCodes))
		for _, code := range req.SelectedCodes {
			requestedCodes = append(requestedCodes, code.CbhpmCode)
		}
		procedureIDs := []string{}
		if req.SelectedProcedureIds != nil {
			procedureIDs = *req.SelectedProcedureIds
		}
		definitions, err := repo.GetProcedureDefinitions(procedureIDs, requestedCodes)
		if err != nil {
			log.Printf("calculate: get normative procedure definitions: %v", err)
			http.Error(w, "erro ao carregar definição normativa do procedimento", http.StatusUnprocessableEntity)
			return
		}

		selected := make([]models.SelectedCode, 0, len(req.SelectedCodes))
		for _, c := range req.SelectedCodes {
			definition, ok := definitions[c.CbhpmCode]
			if !ok {
				http.Error(w, "Número de auxiliares não disponível para este procedimento. O cálculo não pode prosseguir sem dados normativos completos.", http.StatusUnprocessableEntity)
				return
			}
			if definition.NumAuxiliaries < 0 || definition.NumAuxiliaries > 4 {
				http.Error(w, "número normativo de auxiliares inválido para "+c.CbhpmCode, http.StatusUnprocessableEntity)
				return
			}
			if _, ok := porteValues[definition.Porte]; !ok {
				http.Error(w, "unknown normative porte: "+definition.Porte, http.StatusUnprocessableEntity)
				return
			}

			qty := 1
			if c.QuantitySelected != nil {
				qty = *c.QuantitySelected
			}

			lat := models.LateralityUnilateral
			if c.Laterality != nil {
				lat = models.Laterality(*c.Laterality)
			}

			selected = append(selected, models.SelectedCode{
				CBHPMCode:         c.CbhpmCode,
				Description:       definition.Description,
				Porte:             definition.Porte,
				NumAuxiliaries:    definition.NumAuxiliaries,
				BillingMode:       models.BillingMode(c.BillingMode),
				Specialty:         models.Specialty(c.Specialty),
				LateralitySupport: c.LateralitySupport,
				QuantitySelected:  qty,
				Laterality:        lat,
			})
		}

		accessRoute := models.AccessRouteType(req.AccessRouteType)
		adjustments := []string{}
		if req.Adjustments != nil {
			adjustments = *req.Adjustments
		}

		// Resolve normative per-code billing rules (ADR-005, roadmap N5). The engine is the
		// numerical authority: rules come from the database, not the client. A load failure
		// degrades to legacy behaviour (nil map) rather than breaking the calculation.
		modifiers, err := loadModifiers(repo, procedureIDs)
		if err != nil {
			log.Printf("calculate: get code modifiers: %v", err)
			modifiers = nil
		}

		// Anesthesiologist fee is derived from per-code anesthetic portes (CBHPM p.139–140);
		// a load failure degrades to the legacy flat fee rather than breaking the calculation.
		anestheticPortes, err := repo.GetAnestheticPortes()
		if err != nil {
			log.Printf("calculate: get anesthetic portes: %v", err)
			anestheticPortes = nil
		}
		anesthesiaAssistant := req.AnesthesiaAssistant != nil && *req.AnesthesiaAssistant

		// P1 (CBHPM p.140 item 8): USER_SELECTABLE, non-derivable anesthesia-assistant triggers.
		// The frontend only collects these booleans; the engine decides whether 60% applies.
		var justification models.AnesthesiaAssistantJustification
		if j := req.AnesthesiaAuxiliaryJustification; j != nil {
			justification = models.AnesthesiaAssistantJustification{
				CEC:                   j.Cec != nil && *j.Cec,
				DurationOver6h:        j.DurationOver6h != nil && *j.DurationOver6h,
				SurgicalNeonatology:   j.SurgicalNeonatology != nil && *j.SurgicalNeonatology,
				BariatricGastroplasty: j.BariatricGastroplasty != nil && *j.BariatricGastroplasty,
			}
		}

		// P2 (CBHPM p.140 item 7): USER_SELECTABLE bilateral anesthetic act (+70%).
		anesthesiaBilateral := req.AnesthesiaBilateral != nil && *req.AnesthesiaBilateral

		result := service.CalculateAutomaticAuxiliaries(
			selected,
			req.RequiresAnesthesia,
			accessRoute,
			adjustments,
			porteValues,
			modifiers,
			anestheticPortes,
			anesthesiaAssistant,
			justification,
			anesthesiaBilateral,
			models.AuxiliaryRuleSource{
				Document:      "CBHPM 2022",
				Version:       "2022",
				SelectionRule: "num_auxiliaries do primeiro procedimento de maior porte (empate estável pela ordem de seleção)",
			},
		)

		breakdown := make([]generated.CodeBreakdown, 0, len(result.CodeBreakdown))
		for _, b := range result.CodeBreakdown {
			breakdown = append(breakdown, generated.CodeBreakdown{
				CbhpmCode:            b.CBHPMCode,
				Description:          b.Description,
				Porte:                b.Porte,
				BaseValue:            float32(b.BaseValue),
				AdjustedValue:        float32(b.AdjustedValue),
				QuantitySelected:     b.QuantitySelected,
				QuantityMultiplier:   float32(b.QuantityMultiplier),
				Laterality:           generated.Laterality(b.Laterality),
				LateralityMultiplier: float32(b.LateralityMultiplier),
				BillingMode:          generated.BillingMode(b.BillingMode),
				IsPrincipal:          b.IsPrincipal,
			})
		}

		auxFees := make([]generated.AuxiliaryFee, 0, len(result.IndividualAuxFees))
		for _, a := range result.IndividualAuxFees {
			auxFees = append(auxFees, generated.AuxiliaryFee{
				Position:   a.Position,
				Percentage: float32(a.Percentage),
				Fee:        float32(a.Fee),
			})
		}

		appliedAdj := make([]generated.AppliedAdjustment, 0, len(result.SelectedAdjustments))
		for _, a := range result.SelectedAdjustments {
			appliedAdj = append(appliedAdj, generated.AppliedAdjustment{
				Code:       a.Code,
				Label:      a.Label,
				Percentage: float32(a.Percentage),
				Source:     a.Source,
			})
		}

		assistantFee := float32(result.AnesthesiaAssistantFee)
		anesthPorte := result.AnesthesiaPorte
		assistantApplied := result.AnesthesiaAssistantApplied
		assistantReasons := result.AnesthesiaAssistantReasons
		if assistantReasons == nil {
			assistantReasons = []string{}
		}
		bilateralApplied := result.AnesthesiaBilateralApplied
		respondJSON(w, http.StatusOK, generated.CalculateResponse{
			CodeBreakdown:   breakdown,
			AccessRouteType: generated.AccessRouteType(result.AccessRouteType),
			SurgeonBreakdown: generated.SurgeonBreakdown{
				PrincipalValue:       float32(result.SurgeonBreakdown.PrincipalValue),
				AdditionalGross:      float32(result.SurgeonBreakdown.AdditionalGross),
				DiscountRate:         float32(result.SurgeonBreakdown.DiscountRate),
				AdditionalDiscounted: float32(result.SurgeonBreakdown.AdditionalDiscounted),
				SurgeonTotal:         float32(result.SurgeonBreakdown.SurgeonTotal),
			},
			TotalBase:               float32(result.TotalBase),
			LeadSurgeonFee:          float32(result.LeadSurgeonFee),
			IndividualAuxiliaryFees: auxFees,
			AuxiliariesFee:          float32(result.AuxiliariesFee),
			PrincipalProcedure: generated.PrincipalProcedure{
				CbhpmCode:      result.PrincipalProcedure.CBHPMCode,
				Description:    result.PrincipalProcedure.Description,
				Porte:          result.PrincipalProcedure.Porte,
				NumAuxiliaries: result.PrincipalProcedure.NumAuxiliaries,
			},
			AuxiliaryRuleSource: generated.AuxiliaryRuleSource{
				Document:      result.AuxiliaryRuleSource.Document,
				Version:       result.AuxiliaryRuleSource.Version,
				SelectionRule: result.AuxiliaryRuleSource.SelectionRule,
			},
			AnesthesiologistFee:        float32(result.AnesthesiologistFee),
			AnesthesiaPorte:            &anesthPorte,
			AnesthesiaAssistantFee:     &assistantFee,
			AnesthesiaAssistantApplied: &assistantApplied,
			AnesthesiaAssistantReasons: &assistantReasons,
			AnesthesiaBilateralApplied: &bilateralApplied,
			FinalTotal:                 float32(result.FinalTotal),
			SelectedAdjustments:        appliedAdj,
			TotalAdjustmentPercentage:  float32(result.TotalAdjustmentPercentage),
			AdjustmentValue:            float32(result.AdjustmentValue),
		})
	}
}
