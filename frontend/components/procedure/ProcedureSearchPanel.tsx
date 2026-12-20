"use client";

import { useEffect, useState } from "react";
import { Hash, Stethoscope } from "lucide-react";
import { Autocomplete, type SBNProcedureOption } from "@/components/ui/autocomplete";

interface ProcedureSearchPanelProps {
  searchOptions: SBNProcedureOption[];
  selectedProcedures: SBNProcedureOption[];
  onProceduresChange: (procedures: SBNProcedureOption[]) => void;
  onSearch: (query: string) => void;
  initialQuery: string;
  principalCode: string | null;
  codeQuantities: Record<string, number>;
  onCodeQuantityChange: (code: string, qty: number) => void;
}

function ProcedureQuantityInput({
  value,
  onChange,
}: {
  value: number;
  onChange: (qty: number) => void;
}) {
  const [draft, setDraft] = useState(String(value));

  useEffect(() => {
    setDraft(String(value));
  }, [value]);

  const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const raw = e.target.value;
    setDraft(raw);
    const parsed = Number.parseInt(raw, 10);
    if (!Number.isNaN(parsed) && parsed >= 1) onChange(parsed);
  };

  const handleBlur = () => {
    const parsed = Number.parseInt(draft, 10);
    const clamped = Number.isNaN(parsed) || parsed < 1 ? 1 : parsed;
    setDraft(String(clamped));
    if (clamped !== value) onChange(clamped);
  };

  return (
    <input
      type="number"
      min={1}
      step={1}
      inputMode="numeric"
      aria-label="Quantidade do procedimento principal"
      value={draft}
      onChange={handleChange}
      onBlur={handleBlur}
      className="h-8 w-16 rounded-lg border border-stone-200 bg-white px-2 text-center font-grotesk text-xs font-semibold tabular-nums text-stone-900 outline-none transition-colors focus:border-primary dark:border-stone-700 dark:bg-[#11100F] dark:text-stone-100 dark:focus:border-[#A18C63]"
    />
  );
}

export function ProcedureSearchPanel({
  searchOptions,
  selectedProcedures,
  onProceduresChange,
  onSearch,
  initialQuery,
  principalCode,
  codeQuantities,
  onCodeQuantityChange,
}: ProcedureSearchPanelProps) {
  const showQuantity = selectedProcedures.length > 0 && principalCode !== null;
  const quantity = principalCode ? (codeQuantities[principalCode] ?? 1) : 1;

  return (
    <>
      <div className="mb-6 flex items-center gap-2">
        <Stethoscope aria-hidden="true" className="text-primary" size={18} />
        <h2 className="m-0 text-[15px] font-bold text-stone-950 dark:text-stone-50">
          Buscar Procedimento SBN
        </h2>
      </div>
      <div className="mb-6">
        <Autocomplete
          label="Procedimento"
          options={searchOptions}
          value={selectedProcedures}
          onChange={onProceduresChange}
          onSearch={onSearch}
          initialQuery={initialQuery}
        />
      </div>

      {showQuantity && (
        <div className="mb-6 flex items-center gap-3 rounded-2xl border border-stone-100 dark:border-stone-800 px-4 py-3">
          <Hash aria-hidden="true" className="text-primary shrink-0" size={14} />
          <span className="flex-1 text-[12px] font-semibold text-stone-600 dark:text-stone-300">
            Quantidade do procedimento principal
          </span>
          <ProcedureQuantityInput
            value={quantity}
            onChange={(qty) => onCodeQuantityChange(principalCode!, qty)}
          />
        </div>
      )}
    </>
  );
}
