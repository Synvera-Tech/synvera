# Matriz de Multiplicadores — Manual SBN de Neurocirurgia 2018

**Data:** 2026-12-23
**Status:** grupos A e B implementados (migrações 031–033). Os conflitos do grupo C foram resolvidos por recomendação técnica, delegada pelo responsável do produto em 2026-12-23. **Falta a revisão clínica.** Em produção, só as 16 regras da migração 031 estão ligadas; ver [sbn-clinical-review.md](sbn-clinical-review.md).
**Fontes:** `data/raw_pdfs/` — Manual SBN 2018 (páginas "SBN"), CBHPM 2022 ("CBHPM") e Manual de Coluna 2025 ("Coluna").
**Corrige:** a afirmação de que o Manual SBN não tem modificadores por código (`cbhpm-code-modifiers-matrix.md` §7, `procedure-domain-modifiers.md` e `CLAUDE.md`).

## Como o motor tratava antes da migração 031

Em procedimentos SBN, só `3.14.03.33-6` e `4.08.13.36-3` multiplicam por quantidade, via `billing_mode` do catálogo. Todos os demais códigos abaixo eram calculados ×1. O catálogo também não repete linhas para representar os "valor x4" e "valor x6" do manual.

## A. Regra ligada ao código (20 códigos)

O texto do próprio código define a unidade, em qualquer ficha.

**Implementados:** 16 na migração 031; `4.08.13.54-1` (C2), `4.08.11.02-6` (C4), `3.14.01.14-7` (C5) e `1.01.04.01-1` (C8) na 033, conforme as decisões da seção C.

| Código | Procedimento | Unidade | SBN | Observação |
|---|---|---|---|---|
| 4.08.12.04-9 | Angiografia seletiva de ramo primário | vaso | 15, 99–107 | ×4 nas pp. 99 e 102–107; ×6 na p. 100 |
| 4.08.12.05-7 | Angiografia superseletiva de ramo secundário | vaso | 15, 99–107 | ×4 nas pp. 99 e 102–107; ×6 na p. 100 |
| 4.08.13.54-1 | Embolização de aneurisma | vaso | 16 | ver conflito C2 |
| 4.08.13.56-8 | Embolização de MAV | vaso embolizado | 16, 104 | |
| 4.08.13.57-6 | Embolização de FAV | vaso embolizado | 16, 105 | |
| 4.08.13.19-3 | Stent em ramo intracraniano | vaso | 16 | |
| 3.09.06.19-9 | Endarterectomia carotídea | segmento arterial | 93 | unidade só no nome do código |
| 4.08.11.02-6 | Radioscopia | hora ou fração | 9–10, 16, 20 | ver conflito C4 |
| 4.01.03.27-7 | Eletrocorticografia | hora | 117 | multiplica pelo tempo total da cirurgia |
| 2.02.02.06-7 | Monitorização da PIC | dia | 8, 67 | |
| 2.02.02.03-2 | Monitorização hemodinâmica invasiva | 12 horas | 8 | |
| 2.02.01.08-7 | Tratamento conservador de TCE/HIC | dia | 8 | |
| 3.07.15.34-2 | Tratamento conservador de TRM | dia | 8 | |
| 3.16.02.02-9 | Analgesia por cateter peridural | dia | 7 | |
| 1.01.04.01-1 | Intensivista diarista | dia | 7, 66 | ver conflito C8 |
| 2.01.03.30-1 | Ponto-gatilho ou agulhamento seco | músculo | 7–8 | já multiplica em Coluna; não multiplica em SBN |
| 3.14.03.16-6 | Lesão estereotáxica de estruturas profundas | alvo | 19, 121, 122 | |
| 3.14.01.14-7 | Localização estereotáxica | alvo | 19, 119 | ver conflito C5 |
| 3.14.02.02-0 | DREZ por radiofrequência | nível medular | 129 | |
| 3.01.01.23-9 | Curativo especial sob anestesia | unidade topográfica | 99–112 | unidade só no nome do código |

## B. Regra ligada à ficha (10 códigos)

O asterisco aparece em algumas fichas e não em outras. Aplicar por código cobraria a mais nas demais.

| Código | Procedimento | Unidade | Multiplica em (SBN) | Não marcado em |
|---|---|---|---|---|
| 3.14.01.13-9 | Localização estereotáxica | alvo | 120, 121, 122 | biópsia, tumor e drenagem por estereotaxia |
| 3.14.01.09-0 | Eletrodo cerebral profundo | alvo; na p. 119, ×2 adicional se bilateral | 119, 120, 121 | 122 |
| 3.14.01.10-4 | Eletrodos medular ou cerebral | alvo | 119, 120 | PIC, DVE, estimulação medular e outras |
| 4.01.03.43-9 | Impedanciometria | alvo | 119, 121, 122 | 120, 129 e outras |
| 3.14.03.12-3 | Neurólise externa | nervo | 136, 159 | biópsia, plexo braquial, tumor e outras |
| 3.14.03.20-4 | Microneurólise de um nervo | nervo reparado | 159 | biópsia e tumor de nervo |
| 3.14.03.31-0 | Ressecção de neuroma | nervo reparado | 159 | plexo braquial |
| 3.14.03.07-7 | Enxerto de nervo vascularizado | nervo reparado | 159 | nervo facial |
| 3.14.03.27-1 | Microneurorrafia única | nervo reparado | 159 | nervo facial |
| 3.14.03.26-3 | Microneurorrafia múltipla | ×2 fixo | 22 | — |

`3.14.03.33-6` já multiplica por segmento, mas a p. 135 manda multiplicar por **nervo** na rizotomia para espasticidade. A conta é a mesma; o rótulo muda.

## C. Conflitos e decisões

Critério: CBHPM como base quando os manuais se contradizem e, na dúvida, não cobrar em dobro.

| # | Tema | O que os documentos dizem | Decisão implementada |
|---|---|---|---|
| C1 | Craniotomia descompressiva bilateral | SBN p. 58: valor final ×2. CBHPM 4.3 (p. 23): 70% ou 50% para o segundo lado. Coluna p. 9: uma vez por cirurgia | CBHPM 4.3: segundo lado a 50% (mesma via) ou 70% (vias diferentes), só no código `3.02.15.02-1` |
| C2 | Aneurismas | SBN p. 16: por vaso. SBN pp. 102–103: "valor deste procedimento" × nº de aneurismas | Por vaso, só no código da embolização |
| C3 | MAV, FAV, estenose e vasoespasmo | SBN pp. 104–107: "valor final" × vasos. A leitura literal multiplicaria também a angiografia, que já é ×4 | Multiplica só o código terapêutico |
| C4 | Radioscopia | CBHPM: "por hora ou fração". SBN p. 20: tempo total do procedimento. SBN pp. 9–10: horas estimadas já somadas na tabela do manual | Quantidade em horas inteiras, fração conta como 1 |
| C5 | 3.14.01.13-9 e 3.14.01.14-7 | Na CBHPM 2022, 13-9 é "corpo estranho" e 14-7 é "lesões". O SBN inverte o sentido | Não unificar; manter os códigos de cada ficha |
| C6 | Gerador de neuroestimulação (3.14.03.14-0) | SBN p. 19: "pode ser multiplicado". Coluna p. 9: uma vez por cirurgia | Mantido ×1 |
| C7 | Eletrodo profundo bilateral | SBN p. 119: alvos e ainda ×2. Contar cada lado como alvo dobraria a cobrança | Cada lado conta como um alvo; sem ×2 adicional |
| C8 | Intensivista diarista (1.01.04.01-1) | SBN pp. 7 e 66: por dia. CBHPM 2022: "por turno e por paciente" | Por dia, como no SBN |
| C9 | Angiografia por vaso (4.08.12.04-9 e 4.08.12.05-7) | SBN pp. 99–107: ×4 ou ×6. CBHPM p. 215, nota 10: "no máximo de 3 vasos" | Sem limite; aviso na tela a partir de 4 vasos. Pendente de decisão |

## D. Proposta para o backend

1. **Reusar a conta existente.** Todas as regras A e B são lineares (×N), como `PER_STRUCTURE`. Não é preciso um cálculo novo.
2. **Guardar a unidade.** Feito com o campo existente `supported_modifiers` (`vessel_count`, `day_count`...), sem coluna nova.
3. **Permitir regra por ficha.** Feito na tabela `procedure_code_modifiers` (migração 032). A regra da ficha prevalece sobre a do código.
4. **Sugerir a quantidade do manual.** Feito. Um `default_quantity` por ficha cobre ×4, ×6 e o ×2 da microneurorrafia. O cirurgião pode ajustar quando o manual permitir.
5. **Resolver o domínio no servidor.** Pendente. O motor compara a especialidade enviada em cada código com a da regra. Hoje a tela principal e o link compartilhado enviam o domínio do procedimento.

### Relação com os ADRs

- **ADR-005:** estende. Mantém regra em dado, com página e trecho, mas muda a cardinalidade 1:1 por especialidade e a premissa de que neurocirurgia não precisa de linhas. Requer adendo.
- **ADR-001 e ADR-002:** reforça. A quantidade por código já é salva.
- **ADR-003:** respeita, desde que colunas novas nasçam com leitura, escrita e testes.
- **ADR-004:** sem impacto; os portes não mudam.

### Riscos

- Muda valores de cálculos novos em neurocirurgia. Os já salvos ficam preservados no `calculation_breakdown`.
- Composições antigas, ao serem reabertas, podem resultar em outro valor.
- Em composições salvas com vários procedimentos, só o primeiro é gravado. Ao reabrir, as regras por ficha dos demais não se aplicam.
- A anestesia não acompanha a quantidade. A CBHPM (p. 211) prevê, em angiografia, 100% do porte anestésico no primeiro vaso e 50% em cada um dos demais. Não implementado.
- O ×4 e o ×6 vêm preenchidos: sem ajuste, o total desses procedimentos sobe assim que as migrações 032 e 033 forem aplicadas.

### Ordem sugerida

1. Grupo A sem conflitos (feito).
2. Grupo B, com a regra por ficha (feito).
3. Grupo C (feito; aguarda revisão clínica).

## E. Achado paralelo

Na ficha "Cirurgia endoscópica para hérnia discal" (Coluna p. 148), o manual imprime trocados os códigos da radioscopia e da monitorização neurofisiológica, e o catálogo copiou a troca. Pela CBHPM, radioscopia é `4.08.11.02-6` (2B) e a monitorização em cirurgia espinhal é `2.02.02.09-1` (11B). Os portes acompanham as descrições, então o honorário não muda, mas o código informado sai errado.
