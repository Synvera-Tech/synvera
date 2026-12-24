"""
audit_catalog_coverage.py — Independent reconciliation of the coding manuals with the catalog.

Reads every procedure sheet of both manuals straight from `pdftotext -layout`, without using the
import parsers, and compares its codes and portes with procedures.json in both directions. A sheet
or code row it cannot read is an error, never a skip.

It also writes backend/internal/repository/testdata/manual_sheets.json, the inventory that
TestCatalogMatchesManualSheets checks on every CI run (CI needs neither the PDFs nor Python).

Usage:
    python3 data/audit_catalog_coverage.py          # audit and refresh the inventory
    python3 data/audit_catalog_coverage.py --check  # audit only; also fails on a stale inventory

Requires poppler-utils (pdftotext). Exit status 1 when any difference is found.
"""

import json
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
PDFS = ROOT / "data" / "raw_pdfs"
CATALOG = ROOT / "backend" / "internal" / "repository" / "procedures.json"
SPINE_NAMES = ROOT / "data" / "spine_procedures.json"
INVENTORY = ROOT / "backend" / "internal" / "repository" / "testdata" / "manual_sheets.json"

MANUALS = {
    "SBN": ("Manual_De_Diretrizes_De_Codificacao_Dos_Procedimentos_Em_Neurocirurgia-2018.pdf", 140),
    "SPINE": ("Manual_De_Diretrizes_De_Codificacao_Em_Cirurgia_De_Coluna_Vertebral-3ed-2025.pdf", 81),
}

# Portes the SBN manual prints incompletely: (page, code) → porte, with the evidence.
PORTE_CORRECTIONS = {
    (50, "3.14.01.23-6"): "10B",  # printed "10"; 10B on p.52 and in CBHPM 2022 p.134
    (114, "1.01.05.07-7"): "2B",  # printed blank; 2B on pp.113/115 and in CBHPM 2022 p.27
}

# SBN sheets whose catalog name differs from the printed one by more than punctuation.
SBN_CATALOG_NAMES = {
    40: "VISITA HOSPITALAR DIÁRIA - CRÂNIO I (Tratamento conservador de TCE, hipertensão intracraniana, hemorr)",
    124: "NEURALGIA DO TRIGÊMEO E DEMAIS NERVOS CRANIANOS I (Técnica percutânea de rizotomia)",
    128: "TRATAMENTO DE DOR CRÔNICA POR CORDOTOMIA III (Técnica percutânea assistida)",
    130: "ESTIMULAÇÃO ELÉTRICA MEDULAR E/OU DE NERVO PERIFÉRICO I (Técnica percutânea – Fase)",
    131: "ESTIMULAÇÃO ELÉTRICA MEDULAR E/OU NERVO PERIFÉRICO II (Técnica percutânea – Fase)",
    132: "ESTIMULAÇÃO ELÉTRICA MEDULAR – FASE TESTE (Técnica por Laminectomia)",
    133: "ESTIMULAÇÃO ELÉTRICA MEDULAR – FASE DO IMPLANTE (Técnica por Laminectomia)",
}

SPINE_SUFFIX = " (Cirurgia de Coluna)"
CODE_TOKEN = re.compile(r"(?<![\w.,-])\d[\d.\-]{6,16}\d(?![\w-])")
PORTE = re.compile(r"\s(\d{1,2}[ABC])\s*$")


def normalize(name: str) -> str:
    return re.sub(r"\W+", "", name).upper()


def read_sheets(manual: str) -> list[dict]:
    pdf, expected = MANUALS[manual]
    text = subprocess.run(
        ["pdftotext", "-layout", str(PDFS / pdf), "-"], check=True, capture_output=True, text=True
    ).stdout
    marked = "\n".join(f"\x01{n}\x02\n{page}" for n, page in enumerate(text.split("\f"), 1))
    sheets, page = [], 1
    for block in re.split(r"(?=Nome (?:do )?Procedimento)", marked):
        start = page
        marks = re.findall(r"\x01(\d+)\x02", block)
        page = int(marks[-1]) if marks else page
        if block.startswith("Nome"):
            sheets.append({"manual": manual, "page": start, "block": block})
    if len(sheets) != expected:
        sys.exit(f"{manual}: found {len(sheets)} sheets, expected {expected}")
    return sheets


def read_codes(sheet: dict, errors: list[str]) -> dict[str, str]:
    where = f"{sheet['manual']} p.{sheet['page']}"
    _, found, table = sheet["block"].partition("Códigos CBHPM")
    if not found:
        errors.append(f"{where}: no code table")
    table = re.split(r"\n\s*(?:OPMEs?|Interna[çc][ãa]o|Coment[áa]rios)\b", table)[0]
    codes: dict[str, str] = {}
    for line in table.splitlines():
        token = CODE_TOKEN.search(line)
        if not token:
            continue
        d = re.sub(r"\D", "", token.group(0))
        if len(d) != 8:
            errors.append(f"{where}: unreadable code row: {line.strip()!r}")
            continue
        code = f"{d[0]}.{d[1:3]}.{d[3:5]}.{d[5:7]}-{d[7]}"
        printed = PORTE.search(line)
        porte = printed.group(1) if printed else PORTE_CORRECTIONS.get((sheet["page"], code))
        if porte is None:
            errors.append(f"{where}: no porte: {line.strip()!r}")
        elif codes.setdefault(code, porte) != porte:
            errors.append(f"{where}: {code} printed with two portes")
    if not codes:
        errors.append(f"{where}: sheet without codes")
    return codes


def sbn_name(sheet: dict, by_key: dict[str, str]) -> str | None:
    if sheet["page"] in SBN_CATALOG_NAMES:
        return SBN_CATALOG_NAMES[sheet["page"]]
    match = re.match(r"Nome Procedimento\s+(.*?)\n\s*Descri[çc][ãa]o do", sheet["block"], re.S)
    printed = re.sub(r"^\d+\.\d+\s*[–-]?\s*", "", " ".join(match.group(1).split())) if match else ""
    return by_key.get(normalize(printed))


def main() -> None:
    catalog: dict[str, dict[str, str]] = {}
    is_spine: dict[str, bool] = {}
    for row in json.loads(CATALOG.read_text(encoding="utf-8")):
        name = row["procedure_name"]
        is_spine.setdefault(name, row.get("specialty") == "SPINE")
        catalog.setdefault(name, {}).setdefault(row["cbhpm_code"], row["porte"])
    by_key = {normalize(n): n for n in catalog if not is_spine[n]}
    spine_names = [p["name"].strip() for p in json.loads(SPINE_NAMES.read_text(encoding="utf-8"))]

    errors: list[str] = []
    shared: list[str] = []
    inventory: list[dict] = []
    covered: set[str] = set()

    for manual in MANUALS:
        for index, sheet in enumerate(read_sheets(manual)):
            where = f"{manual} p.{sheet['page']}"
            codes = read_codes(sheet, errors)
            portes_differ: list[str] = []
            if manual == "SBN":
                name = sbn_name(sheet, by_key)
            else:
                name = spine_names[index]
                if name + SPINE_SUFFIX in catalog:
                    name += SPINE_SUFFIX
                elif not is_spine.get(name, False):
                    # Same name and codes as an SBN sheet: the import keeps only the SBN one.
                    name = by_key.get(normalize(name))
            if name is None or name not in catalog:
                errors.append(f"{where}: sheet not found in the catalog")
                continue
            got = catalog[name]
            errors += [f"{where} {name}: missing {c} ({p})" for c, p in codes.items() if c not in got]
            errors += [f"{where} {name}: extra {c} ({p})" for c, p in got.items() if c not in codes]
            different = [c for c in codes if c in got and got[c] != codes[c]]
            if manual == "SPINE" and not is_spine[name]:
                portes_differ = different
                shared += [f"{where} {name}: {c} {codes[c]} here, {got[c]} in the SBN sheet used" for c in different]
            else:
                errors += [f"{where} {name}: {c} porte {got[c]}, manual {codes[c]}" for c in different]
            covered.add(name)
            entry = {
                "manual": manual,
                "page": sheet["page"],
                "procedure_name": name,
                "codes": [{"code": c, "porte": p} for c, p in codes.items()],
            }
            if portes_differ:
                entry["sbn_porte_used_for"] = portes_differ
            inventory.append(entry)

    errors += [f"catalog procedure without a sheet: {n}" for n in catalog if n not in covered]

    content = "[\n" + ",\n".join("  " + json.dumps(e, ensure_ascii=False) for e in inventory) + "\n]\n"
    if "--check" in sys.argv:
        if not INVENTORY.exists() or INVENTORY.read_text(encoding="utf-8") != content:
            errors.append("manual_sheets.json is stale: run this script without --check")
    else:
        INVENTORY.parent.mkdir(exist_ok=True)
        INVENTORY.write_text(content, encoding="utf-8")

    print(f"{len(inventory)} sheets, {sum(len(e['codes']) for e in inventory)} codes, {len(catalog)} catalog procedures")
    for line in shared:
        print(f"note: {line}")
    for line in errors:
        print(f"ERROR: {line}")
    sys.exit(1 if errors else 0)


if __name__ == "__main__":
    main()
