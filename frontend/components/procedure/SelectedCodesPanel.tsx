"use client";

import { useEffect, useState } from "react";
import { AlertTriangle, Calculator, Check, Route, X } from "lucide-react";
import type { CBHPMCode, AccessRouteType } from "@/lib/procedure/types";
import { selectedQuantity, quantityLabel, quantityWarning, supportsQuantity } from "@/lib/procedure/payload-builders";
import { cn } from "@/components/ui/utils";

interface SelectedCodesPanelProps {
  allCbhpmCodes: CBHPMCode[];
  selectedCodes: Set<string>;
  onToggleCode: (code: string) => void;
  codeQuantities: Record<string, number>;
  onCodeQuantityChange: (code: string, quantity: number) => void;
  accessRoute: AccessRouteType;
  onAccessRouteChange: (route: AccessRouteType) => void;
}

function QuantityInput({
  id,
  code,
  value,
  describedBy,
  onChange,
}: {
  id: string;
  code: string;
  value: number;
  describedBy?: string;
  onChange: (quantity: number) => void;
}) {
  const [draft, setDraft] = useState(String(value));

  useEffect(() => {
    setDraft(String(value));
  }, [value]);

  const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const raw = e.target.value;
    setDraft(raw);
    const parsed = Number.parseInt(raw, 10);
    if (!Number.isNaN(parsed) && parsed >= 1) {
      onChange(parsed);
    }
  };

  const handleBlur = () => {
    const parsed = Number.parseInt(draft, 10);
    const clamped = Number.isNaN(parsed) || parsed < 1 ? 1 : parsed;
    setDraft(String(clamped));
    if (clamped !== value) {
      onChange(clamped);
    }
  };

  return (
    <input
      id={id}
      type="number"
      min={1}
      step={1}
      inputMode="numeric"
      aria-label={`Quantidade de ${code}`}
      aria-describedby={describedBy}
      value={draft}
      onChange={handleChange}
      onBlur={handleBlur}
      className="h-8 w-16 rounded-lg border border-stone-200 bg-white px-2 text-center font-grotesk text-xs font-semibold tabular-nums text-stone-900 outline-none transition-colors focus:border-primary dark:border-stone-700 dark:bg-[#11100F] dark:text-stone-100 dark:focus:border-[#A18C63]"
    />
  );
}

export function SelectedCodesPanel({
  allCbhpmCodes,
  selectedCodes,
  onToggleCode,
  codeQuantities,
  onCodeQuantityChange,
  accessRoute,
  onAccessRouteChange,
}: SelectedCodesPanelProps) {
  const showAccessRoute = !allCbhpmCodes.every((c) => c.specialty === "SPINE");

  return (
    <>
      <div className="mb-4 flex items-center gap-2 border-t border-stone-100 dark:border-stone-800 pt-5">
        <Calculator aria-hidden="true" className="text-primary" size={15} />
        <span className="text-[13px] font-bold uppercase tracking-wider text-stone-500 dark:text-stone-400">
          Composição CBHPM
        </span>
      </div>

      <div className="mb-5 space-y-2">
        {allCbhpmCodes.map((c) => {
          const checked = selectedCodes.has(c.code);
          const warning = checked ? quantityWarning(c, selectedQuantity(codeQuantities, c)) : null;
          return (
            <div
              key={c.code}
              className={cn(
                "flex flex-wrap items-start gap-3 rounded-2xl border p-3 transition-colors",
                checked
                  ? "selected-cbhpm-card"
                  : "border-stone-100 dark:border-stone-800 opacity-60",
              )}
            >
              <button
                type="button"
                onClick={() => onToggleCode(c.code)}
                aria-pressed={checked}
                className={cn(
                  "mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded border-2 transition-all duration-200",
                  checked
                    ? "border-primary bg-primary text-white dark:border-[#CCBEA1] dark:bg-[#B39E74] checkbox-glow"
                    : "border-stone-300 dark:border-stone-600",
                )}
              >
                {checked && <Check size={12} strokeWidth={3} />}
              </button>

              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="font-mono text-[11px] font-semibold text-stone-400 dark:text-stone-500">
                    {c.code}
                  </span>
                  <span className={cn(
                    "rounded-lg border px-2 py-0.5 text-[11px] font-semibold",
                    checked
                      ? "border-primary/30 text-primary dark:border-[#A18C63]/30 dark:text-[#A99876]"
                      : "border-stone-200 dark:border-stone-700 text-stone-400",
                  )}>
                    {c.porte}
                  </span>
                </div>
                <p className="mt-0.5 text-[12px] leading-snug text-stone-600 dark:text-stone-300">
                  {c.description}
                </p>
              </div>

              {checked && (
                <div className="flex shrink-0 items-center gap-2">
                  {supportsQuantity(c) ? (
                    <div className="flex items-center gap-1.5">
                      <label
                        htmlFor={`code-qty-${c.code}`}
                        className="max-w-20 text-right text-[10.5px] font-semibold uppercase leading-tight tracking-[0.4px] text-stone-500 dark:text-stone-400"
                      >
                        {quantityLabel(c)}
                      </label>
                      <QuantityInput
                        id={`code-qty-${c.code}`}
                        code={c.code}
                        describedBy={warning ? `code-qty-warning-${c.code}` : undefined}
                        value={selectedQuantity(codeQuantities, c)}
                        onChange={(qty) => onCodeQuantityChange(c.code, qty)}
                      />
                    </div>
                  ) : (
                    <div
                      data-testid={`fixed-qty-${c.code}`}
                      title="A quantidade deste código não pode ser alterada."
                      className="flex items-center gap-1.5 text-stone-500 dark:text-stone-400"
                    >
                      <span className="text-[10.5px] font-semibold uppercase tracking-[0.4px]">Qtd</span>
                      <span className="w-16 text-center font-grotesk text-xs font-semibold tabular-nums">
                        {selectedQuantity(codeQuantities, c)}
                      </span>
                      <span className="sr-only">(fixa)</span>
                    </div>
                  )}
                  <button
                    type="button"
                    onClick={() => onToggleCode(c.code)}
                    aria-label={`Remover ${c.code}`}
                    className="mt-0.5 shrink-0 cursor-pointer text-stone-300 transition-colors hover:text-red-400 dark:text-stone-600"
                  >
                    <X size={14} />
                  </button>
                </div>
              )}

              {warning && (
                <p
                  id={`code-qty-warning-${c.code}`}
                  role="status"
                  className="flex basis-full items-start gap-1.5 text-[12px] leading-snug text-amber-800 dark:text-amber-300"
                >
                  <AlertTriangle aria-hidden="true" size={14} className="mt-px shrink-0" />
                  {warning}
                </p>
              )}
            </div>
          );
        })}
      </div>

      {showAccessRoute && (
        <div className="mb-5 rounded-2xl border border-stone-100 dark:border-stone-800 p-4">
          <div className="mb-3 flex items-center gap-2">
            <Route aria-hidden="true" className="text-primary" size={15} />
            <span className="text-[13px] font-bold uppercase tracking-wider text-stone-500 dark:text-stone-400">
              Via de Acesso
            </span>
          </div>
          <div className="space-y-2">
            {(["same", "different"] as const).map((route) => {
              const isSelected = accessRoute === route;
              return (
                <button
                  key={route}
                  type="button"
                  onClick={() => onAccessRouteChange(route)}
                  className={cn(
                    "flex w-full items-start gap-3 rounded-xl border p-3 text-left transition-colors",
                    isSelected
                      ? "border-primary/30 bg-[#F5F2EB] dark:border-[#A18C63]/20 dark:bg-[#332D21]/50"
                      : "border-stone-100 dark:border-stone-800 hover:border-stone-200 dark:hover:border-stone-700",
                  )}
                >
                  <span className={cn(
                    "mt-px flex h-4 w-4 shrink-0 items-center justify-center rounded-full border-2 transition-colors",
                    isSelected
                      ? "border-primary bg-primary dark:border-[#A18C63] dark:bg-[#A18C63]"
                      : "border-stone-300 dark:border-stone-600",
                  )}>
                    {isSelected && <span className="h-1.5 w-1.5 rounded-full bg-white" />}
                  </span>
                  <div>
                    <div className={cn(
                      "text-[13px] font-semibold",
                      isSelected ? "text-primary dark:text-[#A99876]" : "text-stone-700 dark:text-stone-300",
                    )}>
                      {route === "same" ? "Mesma via de acesso" : "Vias de acesso diferentes"}
                    </div>
                    <div className="text-[11px] text-stone-400 dark:text-stone-500">
                      {route === "same"
                        ? "CBHPM 4.1 — procedimento adicional valorado a 50%"
                        : "CBHPM 4.2 — procedimento adicional valorado a 70%"}
                    </div>
                  </div>
                </button>
              );
            })}
          </div>
        </div>
      )}
    </>
  );
}
