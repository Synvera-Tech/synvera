// Canonical payload construction for the calculate, save, and update flows.
//
// This is the SINGLE source of truth for selected_codes wire format.
// All three call sites (calculate, save composition, update composition) must use
// buildCodeEntry so that a schema change propagates automatically everywhere.
//
// share/page.tsx also uses buildCodeEntry for the static reconstruction from URL params.

import type {
  CBHPMCode,
  ProcedureDetail,
  SpineBillingModifiers,
  AccessRouteType,
  SelectedCodePayload,
} from "./types";

export type { SelectedCodePayload };

export type SBNProcedureRef = { id: string; name: string };

// Per-code quantity selections, keyed by CBHPM code. Codes absent from the map use 1.
// Quantity is per-code (a composition can mix a ×3 arthrodesis with a ×1 graft); laterality
// remains a single global selection.
export type CodeQuantities = Record<string, number>;

export function quantityFor(quantities: CodeQuantities, code: string): number {
  const q = quantities[code];
  return q && q > 0 ? q : 1;
}

// The quantity in effect while composing: the user's choice, else the one printed in the
// procedure sheet (SBN "valor x4"), else 1. Saved and shared data always carry this resolved value.
export function selectedQuantity(quantities: CodeQuantities, c: Pick<CBHPMCode, "code" | "modifier">): number {
  return quantities[c.code] ? quantityFor(quantities, c.code) : (c.modifier?.default_quantity ?? 1);
}

// CBHPM 4.3: the second side is billed at the access-route rate instead of doubling.
export function hasBilateralRule(c: Pick<CBHPMCode, "modifier">): boolean {
  return c.modifier?.supported_modifiers.includes("bilateral") ?? false;
}

// Billing modes the engine scales by quantity (per segment, vertebra or structure in the
// spine manual; per vessel, day, target, etc. in the SBN manual). Every other code is billed ×1 regardless of quantity.
const QUANTITY_BILLING_MODES = new Set([
  "PER_SEGMENT",
  "PER_VERTEBRA",
  "PER_STRUCTURE",
  "PER_STRUCTURE_DECREMENT",
]);

// PT-BR unit shown next to the quantity, keyed by the API's "*_count" hint. Codes without a
// specific unit fall back to "Qtd".
const QUANTITY_UNIT_LABELS: Record<string, string> = {
  vessel_count: "Vasos",
  arterial_segment_count: "Segmentos arteriais",
  target_count: "Alvos",
  nerve_count: "Nervos",
  medullary_level_count: "Níveis medulares",
  muscle_count: "Músculos",
  topographic_unit_count: "Unid. topográficas",
  hour_count: "Horas",
  period_12h_count: "Períodos de 12 h",
  day_count: "Dias",
};

export function quantityLabel(c: Pick<CBHPMCode, "modifier">): string {
  const hint = c.modifier?.supported_modifiers.find((s) => s in QUANTITY_UNIT_LABELS);
  return hint ? QUANTITY_UNIT_LABELS[hint] : "Qtd";
}

// A code's billing domain is a property of the PROCEDURE, not of the shared CBHPM code, whose
// catalog specialty is inconsistent. The engine resolves normative rules by this domain, so every
// calculation payload must be built from codes stamped here.
export function withProcedureDomain(c: CBHPMCode, domain: ProcedureDetail["domain"]): CBHPMCode {
  return domain ? { ...c, specialty: domain } : c;
}

// Mirrors the engine's rule resolution: the normative modifier wins over the catalog mode.
export function supportsQuantity(c: Pick<CBHPMCode, "billing_mode" | "modifier">): boolean {
  return QUANTITY_BILLING_MODES.has(c.modifier?.billing_mode ?? c.billing_mode ?? "PER_PROCEDURE");
}

// Selective catheter angiography. CBHPM 2022 p.215 (note 10) sets a maximum of 3 vessels, while the
// SBN manual bills x4 or x6 (pp.99-107). Unresolved, so the user is warned and never blocked.
const ANGIOGRAPHY_PER_VESSEL_CODES = new Set(["4.08.12.04-9", "4.08.12.05-7"]);
const CBHPM_MAX_ANGIOGRAPHY_VESSELS = 3;

// Product choices to catch typing mistakes (40 instead of 4); not limits from the manuals.
// Spine is higher because long deformity constructs are legitimate: T2-L5 has 16 vertebrae.
const HIGH_QUANTITY = 8;
const HIGH_QUANTITY_SPINE = 17;

// PT-BR advisory for an editable quantity, or null. It never changes or blocks the calculation.
export function quantityWarning(c: Pick<CBHPMCode, "code" | "billing_mode" | "specialty" | "modifier">, quantity: number): string | null {
  if (!supportsQuantity(c)) return null;
  const warnings: string[] = [];
  if (ANGIOGRAPHY_PER_VESSEL_CODES.has(c.code) && quantity > CBHPM_MAX_ANGIOGRAPHY_VESSELS)
    warnings.push("A CBHPM 2022 (p. 215) cita no máximo 3 vasos; o Manual da SBN usa 4 ou 6. Confirme antes de cobrar.");
  if (quantity >= (c.specialty === "SPINE" ? HIGH_QUANTITY_SPINE : HIGH_QUANTITY)) warnings.push("Quantidade alta. Confira se o número está correto.");
  return warnings.length > 0 ? warnings.join(" ") : null;
}

// ── Code entry ───────────────────────────────────────────────────────────────

export function buildCodeEntry(
  c: CBHPMCode,
  spineModifiers: Pick<SpineBillingModifiers, "quantity_selected" | "laterality">,
): SelectedCodePayload {
  return {
    cbhpm_code: c.code,
    description: c.description,
    porte: c.porte,
    billing_mode: c.billing_mode ?? "PER_PROCEDURE",
    specialty: c.specialty ?? "NEUROSURGERY",
    laterality_support: c.laterality_support ?? false,
    quantity_selected: spineModifiers.quantity_selected,
    laterality: spineModifiers.laterality,
  };
}

// ── Calculate payload ────────────────────────────────────────────────────────

// P1 (CBHPM p.140 item 8): USER_SELECTABLE, non-derivable clinical facts that justify a second
// anesthesiologist (+60%) beyond the auto-detectable AN7/AN8. The frontend only collects these;
// the backend decides whether the fee applies.
export type AnesthesiaAuxiliaryJustification = {
  cec: boolean;
  duration_over_6h: boolean;
  surgical_neonatology: boolean;
  bariatric_gastroplasty: boolean;
};

export const EMPTY_ANESTHESIA_JUSTIFICATION: AnesthesiaAuxiliaryJustification = {
  cec: false,
  duration_over_6h: false,
  surgical_neonatology: false,
  bariatric_gastroplasty: false,
};

export type CalculatePayload = {
  selected_codes: SelectedCodePayload[];
  selected_procedure_ids: string[];
  requires_anesthesia: boolean;
  anesthesia_assistant: boolean;
  anesthesia_auxiliary_justification: AnesthesiaAuxiliaryJustification;
  // P2 (CBHPM p.140 item 7): bilateral anesthetic act with no specific code → +70%. USER_SELECTABLE.
  anesthesia_bilateral: boolean;
  access_route_type: AccessRouteType;
  adjustments: string[];
  modifiers: SpineBillingModifiers;
};

export function buildCalculatePayload(
  allCbhpmCodes: CBHPMCode[],
  selectedCodes: Set<string>,
  selectedProcedureIds: string[],
  spineModifiers: SpineBillingModifiers,
  codeQuantities: CodeQuantities,
  requiresAnesthesia: boolean,
  anesthesiaAssistant: boolean,
  accessRoute: AccessRouteType,
  adjustments: string[],
  assistantJustification: AnesthesiaAuxiliaryJustification = EMPTY_ANESTHESIA_JUSTIFICATION,
  anesthesiaBilateral = false,
): CalculatePayload | null {
  const checked = allCbhpmCodes.filter((c) => selectedCodes.has(c.code));
  if (checked.length === 0) return null;
  return {
    selected_codes: checked.map((c) =>
      buildCodeEntry(c, { quantity_selected: selectedQuantity(codeQuantities, c), laterality: spineModifiers.laterality }),
    ),
    selected_procedure_ids: selectedProcedureIds,
    requires_anesthesia: requiresAnesthesia,
    anesthesia_assistant: anesthesiaAssistant,
    anesthesia_auxiliary_justification: assistantJustification,
    anesthesia_bilateral: anesthesiaBilateral,
    access_route_type: accessRoute,
    adjustments,
    modifiers: spineModifiers,
  };
}

// ── Composition payload (save + update share the same shape) ─────────────────

export type CompositionPayload = {
  name: string;
  sbn_procedure_id: string;
  sbn_procedure_name: string;
  selected_codes: SelectedCodePayload[];
  access_route_type: AccessRouteType;
  auxiliaries_count: number;
  requires_anesthesia: boolean;
  adjustments: string[];
  modifiers: SpineBillingModifiers & {
    anesthesia_assistant?: boolean;
    anesthesia_auxiliary_justification?: AnesthesiaAuxiliaryJustification;
    anesthesia_bilateral?: boolean;
  };
};

export function buildCompositionPayload(
  name: string,
  selectedProcedures: SBNProcedureRef[],
  allCbhpmCodes: CBHPMCode[],
  selectedCodes: Set<string>,
  spineModifiers: SpineBillingModifiers,
  codeQuantities: CodeQuantities,
  auxiliariesCount: number,
  requiresAnesthesia: boolean,
  anesthesiaAssistant: boolean,
  accessRoute: AccessRouteType,
  adjustments: string[],
  assistantJustification: AnesthesiaAuxiliaryJustification = EMPTY_ANESTHESIA_JUSTIFICATION,
  anesthesiaBilateral = false,
): CompositionPayload {
  const checkedCodes = allCbhpmCodes.filter((c) => selectedCodes.has(c.code));
  return {
    name,
    sbn_procedure_id: selectedProcedures[0].id,
    sbn_procedure_name: selectedProcedures.map((p) => p.name).join(" + "),
    selected_codes: checkedCodes.map((c) =>
      buildCodeEntry(c, { quantity_selected: selectedQuantity(codeQuantities, c), laterality: spineModifiers.laterality }),
    ),
    access_route_type: accessRoute,
    auxiliaries_count: auxiliariesCount,
    requires_anesthesia: requiresAnesthesia,
    adjustments,
    modifiers: {
      ...spineModifiers,
      anesthesia_assistant: anesthesiaAssistant,
      anesthesia_auxiliary_justification: assistantJustification,
      anesthesia_bilateral: anesthesiaBilateral,
    },
  };
}

// ── Share URL ────────────────────────────────────────────────────────────────

// Per-code quantities are encoded in the share URL as "code:qty;code:qty", listing only
// codes whose quantity differs from 1. parseShareQuantities reverses it on the share page.
export function encodeShareQuantities(
  checkedCodes: CBHPMCode[],
  codeQuantities: CodeQuantities,
): string {
  return checkedCodes
    .map((c) => [c.code, selectedQuantity(codeQuantities, c)] as const)
    .filter(([, qty]) => qty !== 1)
    .map(([code, qty]) => `${code}:${qty}`)
    .join(";");
}

export function parseShareQuantities(param: string | null): CodeQuantities {
  const out: CodeQuantities = {};
  if (!param) return out;
  for (const pair of param.split(";")) {
    const idx = pair.lastIndexOf(":");
    if (idx <= 0) continue;
    const code = pair.slice(0, idx);
    const qty = Number(pair.slice(idx + 1));
    if (code && qty > 0) out[code] = qty;
  }
  return out;
}

export function buildShareUrl(
  selectedProcedures: SBNProcedureRef[],
  allCbhpmCodes: CBHPMCode[],
  selectedCodes: Set<string>,
  requiresAnesthesia: boolean,
  accessRoute: AccessRouteType,
  adjustments: string[],
  spineModifiers: SpineBillingModifiers,
  codeQuantities: CodeQuantities,
  anesthesiaAssistant: boolean,
  assistantJustification: AnesthesiaAuxiliaryJustification = EMPTY_ANESTHESIA_JUSTIFICATION,
  anesthesiaBilateral = false,
): string {
  const url = new URL("/share", window.location.origin);
  url.searchParams.set("sbn", selectedProcedures.map((p) => p.id).join(","));
  const checked = allCbhpmCodes.filter((c) => selectedCodes.has(c.code));
  url.searchParams.set("codes", checked.map((c) => c.code).join(","));
  url.searchParams.set("an", requiresAnesthesia ? "1" : "0");
  url.searchParams.set("route", accessRoute);
  if (adjustments.length > 0) url.searchParams.set("adj", adjustments.join(","));
  const qtyParam = encodeShareQuantities(checked, codeQuantities);
  if (qtyParam) url.searchParams.set("qty", qtyParam);
  if (spineModifiers.laterality !== "UNILATERAL")
    url.searchParams.set("lat", spineModifiers.laterality);
  if (anesthesiaAssistant) url.searchParams.set("aa", "1");
  // P1/P2 triggers: compact encoding — active justification keys as a comma list, bilateral as a flag.
  const activeJust = (Object.keys(assistantJustification) as (keyof AnesthesiaAuxiliaryJustification)[])
    .filter((k) => assistantJustification[k]);
  if (activeJust.length > 0) url.searchParams.set("aj", activeJust.join(","));
  if (anesthesiaBilateral) url.searchParams.set("bl", "1");
  return url.toString();
}

// parseShareJustification reconstructs the P1 justification object from the "aj" share param.
export function parseShareJustification(param: string | null): AnesthesiaAuxiliaryJustification {
  const keys = new Set((param ?? "").split(",").filter(Boolean));
  return {
    cec: keys.has("cec"),
    duration_over_6h: keys.has("duration_over_6h"),
    surgical_neonatology: keys.has("surgical_neonatology"),
    bariatric_gastroplasty: keys.has("bariatric_gastroplasty"),
  };
}
