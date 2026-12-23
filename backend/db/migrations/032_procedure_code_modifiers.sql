-- Migration 032: Procedure-scoped billing rules (ADR-005 addendum 2).
--
-- Some SBN multipliers are stated by one procedure sheet, not by the code: the same electrode
-- code is billed per target in deep brain stimulation but once in ICP monitoring. These rules
-- cannot live in cbhpm_code_modifiers, keyed by (cbhpm_code, specialty).
--
-- A separate table keeps older builds safe: they ignore it instead of applying a sheet rule to
-- every procedure. All rows are linear (PER_STRUCTURE) and override the code-level rule.
-- Idempotent. Seeded by migration 033.

CREATE TABLE IF NOT EXISTS procedure_code_modifiers (
    sbn_procedure_id UUID         NOT NULL REFERENCES sbn_procedures(id) ON DELETE CASCADE,
    cbhpm_code       VARCHAR(20)  NOT NULL,
    quantity_unit    VARCHAR(40)  NOT NULL,          -- e.g. target_count, nerve_count, vessel_count
    default_quantity INT          CHECK (default_quantity >= 1), -- quantity printed in the manual ("valor x4")

    source_document  TEXT         NOT NULL,
    source_version   VARCHAR(40)  NOT NULL,
    source_page      INT          NOT NULL,
    source_excerpt   TEXT         NOT NULL,

    PRIMARY KEY (sbn_procedure_id, cbhpm_code)
);
