-- Migration 034: Restore CBHPM codes dropped by the catalog importers.
--
-- Found by data/audit_catalog_coverage.py, which reconciles all 221 manual sheets with the catalog:
--   * SBN p.50   DVP: 3.14.01.23-6 (printed porte "10"; 10B on p.52 and in CBHPM 2022 p.134).
--   * SBN p.114  Stereotactic tumours: 1.01.05.07-7 (porte not printed; 2B in CBHPM 2022 p.27).
--   * SBN p.132/133  The trial and implant phases of spinal cord stimulation had been merged.
--   * Spine sheets 2.13, 8.3 and 8.11: 4.08.11.02-6 (radioscopy).
--
-- CHANGES CALCULATIONS for new uses of these procedures. Saved calculations are not modified.
-- No code or porte value is altered. Idempotent.

UPDATE sbn_procedures
SET name = 'ESTIMULAÇÃO ELÉTRICA MEDULAR – FASE DO IMPLANTE (Técnica por Laminectomia)'
WHERE name = 'ESTIMULAÇÃO ELÉTRICA MEDULAR (Técnica por Laminectomia)' AND specialty = 'NEUROSURGERY';

INSERT INTO sbn_procedures (code, name, specialty, source_document, source_version)
VALUES ('213', 'ESTIMULAÇÃO ELÉTRICA MEDULAR – FASE TESTE (Técnica por Laminectomia)', 'NEUROSURGERY',
        'Manual de Diretrizes de Codificação dos Procedimentos em Neurocirurgia', '2018')
ON CONFLICT (code) DO NOTHING;

INSERT INTO sbn_cbhpm_mappings (sbn_procedure_id, cbhpm_code_id, porte_code, sort_order)
SELECT sp.id, cc.id, v.porte, v.sort_order
FROM (VALUES
    ('DERIVAÇÃO VENTRÍCULO-PERITONEAL (DVP)', 'NEUROSURGERY', '3.14.01.23-6', '10B', 1),
    ('DERIVAÇÃO VENTRÍCULO-PERITONEAL (DVP)', 'NEUROSURGERY', '3.14.01.08-2', '8A', 2),
    ('DERIVAÇÃO VENTRÍCULO-PERITONEAL (DVP)', 'NEUROSURGERY', '3.10.09.17-4', '7A', 3),
    ('DERIVAÇÃO VENTRÍCULO-PERITONEAL (DVP)', 'NEUROSURGERY', '3.10.08.06-2', '3C', 4),
    ('TUMORES COM LOCALIZAÇÃO POR ESTEREOTAXIA', 'NEUROSURGERY', '3.14.01.35-0', '10A', 1),
    ('TUMORES COM LOCALIZAÇÃO POR ESTEREOTAXIA', 'NEUROSURGERY', '3.14.01.13-9', '10A', 2),
    ('TUMORES COM LOCALIZAÇÃO POR ESTEREOTAXIA', 'NEUROSURGERY', '3.14.01.15-5', '14A', 3),
    ('TUMORES COM LOCALIZAÇÃO POR ESTEREOTAXIA', 'NEUROSURGERY', '3.14.01.26-0', '10C', 4),
    ('TUMORES COM LOCALIZAÇÃO POR ESTEREOTAXIA', 'NEUROSURGERY', '3.01.01.68-9', '8C', 5),
    ('TUMORES COM LOCALIZAÇÃO POR ESTEREOTAXIA', 'NEUROSURGERY', '3.02.15.04-8', '11A', 6),
    ('TUMORES COM LOCALIZAÇÃO POR ESTEREOTAXIA', 'NEUROSURGERY', '3.04.04.12-6', '11B', 7),
    ('TUMORES COM LOCALIZAÇÃO POR ESTEREOTAXIA', 'NEUROSURGERY', '3.02.10.10-0', '9C', 8),
    ('TUMORES COM LOCALIZAÇÃO POR ESTEREOTAXIA', 'NEUROSURGERY', '1.01.05.07-7', '2B', 9),
    ('ESTIMULAÇÃO ELÉTRICA MEDULAR – FASE TESTE (Técnica por Laminectomia)', 'NEUROSURGERY', '3.14.01.10-4', '10A', 1),
    ('ESTIMULAÇÃO ELÉTRICA MEDULAR – FASE TESTE (Técnica por Laminectomia)', 'NEUROSURGERY', '3.07.15.19-9', '9C', 2),
    ('ESTIMULAÇÃO ELÉTRICA MEDULAR – FASE TESTE (Técnica por Laminectomia)', 'NEUROSURGERY', '4.08.11.02-6', '2B', 3),
    ('ARTRODESE CERVICAL ANTERIOR COM CORPECTOMIA', 'SPINE', '3.07.15.02-4', '12C', 1),
    ('ARTRODESE CERVICAL ANTERIOR COM CORPECTOMIA', 'SPINE', '3.07.15.39-3', '12C', 2),
    ('ARTRODESE CERVICAL ANTERIOR COM CORPECTOMIA', 'SPINE', '3.07.15.28-8', '10B', 3),
    ('ARTRODESE CERVICAL ANTERIOR COM CORPECTOMIA', 'SPINE', '3.07.15.36-9', '10B', 4),
    ('ARTRODESE CERVICAL ANTERIOR COM CORPECTOMIA', 'SPINE', '3.07.15.09-1', '9C', 5),
    ('ARTRODESE CERVICAL ANTERIOR COM CORPECTOMIA', 'SPINE', '3.07.32.02-6', '9B', 6),
    ('ARTRODESE CERVICAL ANTERIOR COM CORPECTOMIA', 'SPINE', '3.14.01.26-0', '10C', 7),
    ('ARTRODESE CERVICAL ANTERIOR COM CORPECTOMIA', 'SPINE', '2.02.02.09-1', '11B', 8),
    ('ARTRODESE CERVICAL ANTERIOR COM CORPECTOMIA', 'SPINE', '4.08.11.02-6', '2B', 9),
    ('DENERVAÇÃO DE FACETAS POR MÉTODO QUÍMICO', 'SPINE', '3.14.03.03-4', '9C', 1),
    ('DENERVAÇÃO DE FACETAS POR MÉTODO QUÍMICO', 'SPINE', '4.08.11.02-6', '2B', 2),
    ('DISCECTOMIA PERCUTÂNEA', 'SPINE', '4.08.14.09-2', '9A', 1),
    ('DISCECTOMIA PERCUTÂNEA', 'SPINE', '3.16.02.16-9', '3C', 2),
    ('DISCECTOMIA PERCUTÂNEA', 'SPINE', '3.16.02.12-6', '4C', 3),
    ('DISCECTOMIA PERCUTÂNEA', 'SPINE', '2.01.03.30-1', '3A', 4),
    ('DISCECTOMIA PERCUTÂNEA', 'SPINE', '4.08.11.02-6', '2B', 5)
) AS v (procedure_name, specialty, cbhpm_code, porte, sort_order)
JOIN sbn_procedures sp ON sp.name = v.procedure_name AND sp.specialty = v.specialty
JOIN cbhpm_codes cc ON cc.code = v.cbhpm_code
ON CONFLICT (sbn_procedure_id, cbhpm_code_id) DO UPDATE SET sort_order = EXCLUDED.sort_order;
