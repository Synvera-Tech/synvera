package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"synvera/backend/internal/docsearch"
	"synvera/backend/internal/models"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresRepository is a ProcedureRepository backed by a Neon/PostgreSQL database.
// Activate it by setting the DATABASE_URL environment variable.
type PostgresRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresRepository opens a connection pool to the Neon database at dsn.
// Returns an error if the connection cannot be established.
func NewPostgresRepository(ctx context.Context, dsn string) (*PostgresRepository, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("postgres: open pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: ping: %w", err)
	}
	return &PostgresRepository{pool: pool}, nil
}

// Close releases all connections in the pool.
func (r *PostgresRepository) Close() {
	r.pool.Close()
}

// Search returns up to 20 SBN procedures matching the query (accent-insensitive).
// Results are ordered by relevance: name-starts-with > name-contains > code/description match.
// The trigram indexes created in migration 004 make the ILIKE patterns sub-millisecond.
func (r *PostgresRepository) Search(query string) ([]models.SBNProcedure, error) {
	ctx := context.Background()
	rows, err := r.pool.Query(ctx, `
		SELECT id, name FROM (
			SELECT DISTINCT ON (sp.id)
				sp.id::text AS id,
				sp.name,
				CASE
					WHEN f_unaccent(lower(sp.name)) ILIKE f_unaccent(lower($1)) || '%'        THEN 0
					WHEN f_unaccent(lower(sp.name)) ILIKE '%' || f_unaccent(lower($1)) || '%' THEN 1
					ELSE 2
				END AS relevance
			FROM sbn_procedures sp
			LEFT JOIN sbn_cbhpm_mappings m ON m.sbn_procedure_id = sp.id
			LEFT JOIN cbhpm_codes cc       ON cc.id = m.cbhpm_code_id
			WHERE
				f_unaccent(lower(sp.name))           ILIKE '%' || f_unaccent(lower($1)) || '%'
				OR f_unaccent(lower(cc.code))        ILIKE '%' || f_unaccent(lower($1)) || '%'
				OR f_unaccent(lower(cc.description)) ILIKE '%' || f_unaccent(lower($1)) || '%'
			ORDER BY sp.id
		) sub
		ORDER BY relevance, name
		LIMIT 20
	`, query)
	if err != nil {
		return nil, fmt.Errorf("postgres: search: %w", err)
	}
	defer rows.Close()

	var results []models.SBNProcedure
	for rows.Next() {
		var p models.SBNProcedure
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, fmt.Errorf("postgres: search scan: %w", err)
		}
		results = append(results, p)
	}
	return results, rows.Err()
}

// ── Physician accounts ─────────────────────────────────────────────────────────

// FindOrCreatePhysician upserts a physician_accounts row by clerk_user_id.
// On conflict (same clerk_user_id) it returns the existing record unchanged.
func (r *PostgresRepository) FindOrCreatePhysician(clerkUserID, email, name string) (*models.PhysicianAccount, error) {
	ctx := context.Background()
	var p models.PhysicianAccount
	err := r.pool.QueryRow(ctx, `
		INSERT INTO physician_accounts (clerk_user_id, email, name)
		VALUES ($1, $2, $3)
		ON CONFLICT (clerk_user_id) DO UPDATE
			SET updated_at = now()
		RETURNING id::text, clerk_user_id, COALESCE(email, ''), COALESCE(name, ''),
		          plan_type, subscription_status, created_at, updated_at
	`, clerkUserID, email, name).Scan(
		&p.ID, &p.ClerkUserID, &p.Email, &p.Name,
		&p.PlanType, &p.SubscriptionStatus, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("postgres: find or create physician: %w", err)
	}
	return &p, nil
}

// CountCompositionsByPhysician returns the total number of compositions owned by physicianID.
func (r *PostgresRepository) CountCompositionsByPhysician(physicianID string) (int, error) {
	ctx := context.Background()
	var count int
	err := r.pool.QueryRow(ctx,
		`SELECT COUNT(*)::int FROM compositions WHERE physician_id = $1::uuid`,
		physicianID,
	).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("postgres: count compositions: %w", err)
	}
	return count, nil
}

// ── Composition CRUD ──────────────────────────────────────────────────────────

// SaveComposition inserts a new composition row owned by physicianID.
func (r *PostgresRepository) SaveComposition(comp models.Composition, physicianID string) (*models.Composition, error) {
	publicID, err := models.GeneratePublicID()
	if err != nil {
		return nil, fmt.Errorf("postgres: generate public id: %w", err)
	}

	codesJSON, err := json.Marshal(comp.SelectedCodes)
	if err != nil {
		return nil, fmt.Errorf("postgres: marshal selected codes: %w", err)
	}

	adjJSON, err := json.Marshal(comp.Adjustments)
	if err != nil {
		return nil, fmt.Errorf("postgres: marshal adjustments: %w", err)
	}

	modifiersJSON, err := json.Marshal(comp.Modifiers)
	if err != nil {
		return nil, fmt.Errorf("postgres: marshal modifiers: %w", err)
	}
	if comp.Modifiers == nil {
		modifiersJSON = []byte("{}")
	}

	ctx := context.Background()
	err = r.pool.QueryRow(ctx, `
		INSERT INTO compositions (
			public_id, physician_id, name, sbn_procedure_id, sbn_procedure_name,
			selected_codes, access_route_type, auxiliaries_count, requires_anesthesia,
			adjustments, modifiers
		) VALUES (
			$1::uuid, $2::uuid, $3, $4, $5, $6::jsonb, $7, $8, $9, $10::jsonb, $11::jsonb
		)
		RETURNING id::text, created_at, updated_at
	`,
		publicID,
		physicianID,
		comp.Name,
		comp.SBNProcedureID,
		comp.SBNProcedureName,
		string(codesJSON),
		string(comp.AccessRouteType),
		comp.AuxiliariesCount,
		comp.RequiresAnesthesia,
		string(adjJSON),
		string(modifiersJSON),
	).Scan(&comp.ID, &comp.CreatedAt, &comp.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("postgres: save composition: %w", err)
	}

	comp.PublicID = publicID
	comp.PhysicianID = physicianID
	return &comp, nil
}

// ListCompositions returns up to 100 compositions owned by physicianID, newest-first.
func (r *PostgresRepository) ListCompositions(physicianID string) ([]models.CompositionSummary, error) {
	ctx := context.Background()
	rows, err := r.pool.Query(ctx, `
		SELECT
			public_id::text, name,
			COALESCE(sbn_procedure_id, ''), sbn_procedure_name,
			access_route_type, auxiliaries_count, requires_anesthesia, created_at
		FROM compositions
		WHERE physician_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT 100
	`, physicianID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list compositions: %w", err)
	}
	defer rows.Close()

	var results []models.CompositionSummary
	for rows.Next() {
		var s models.CompositionSummary
		var accessRoute string
		if err := rows.Scan(
			&s.PublicID, &s.Name,
			&s.SBNProcedureID, &s.SBNProcedureName,
			&accessRoute, &s.AuxiliariesCount, &s.RequiresAnesthesia, &s.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("postgres: list compositions scan: %w", err)
		}
		s.AccessRouteType = models.AccessRouteType(accessRoute)
		results = append(results, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if results == nil {
		results = []models.CompositionSummary{}
	}
	return results, nil
}

// GetCompositionByPublicID retrieves a composition by public UUID only when it belongs to physicianID.
// Returns nil, nil when not found or when physician does not match.
func (r *PostgresRepository) GetCompositionByPublicID(publicID, physicianID string) (*models.Composition, error) {
	ctx := context.Background()

	var comp models.Composition
	var codesJSON, adjJSON, modifiersJSON []byte
	var accessRoute string

	err := r.pool.QueryRow(ctx, `
		SELECT
			id::text, public_id::text, name,
			COALESCE(sbn_procedure_id, ''), sbn_procedure_name,
			selected_codes, access_route_type,
			auxiliaries_count, requires_anesthesia,
			adjustments, modifiers, created_at, updated_at
		FROM compositions
		WHERE public_id = $1 AND physician_id = $2::uuid
	`, publicID, physicianID).Scan(
		&comp.ID, &comp.PublicID, &comp.Name,
		&comp.SBNProcedureID, &comp.SBNProcedureName,
		&codesJSON, &accessRoute,
		&comp.AuxiliariesCount, &comp.RequiresAnesthesia,
		&adjJSON, &modifiersJSON, &comp.CreatedAt, &comp.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: get composition: %w", err)
	}

	if err := json.Unmarshal(codesJSON, &comp.SelectedCodes); err != nil {
		return nil, fmt.Errorf("postgres: unmarshal selected codes: %w", err)
	}
	comp.Adjustments = []string{}
	if len(adjJSON) > 0 {
		if err := json.Unmarshal(adjJSON, &comp.Adjustments); err != nil {
			return nil, fmt.Errorf("postgres: unmarshal adjustments: %w", err)
		}
	}
	// Unmarshal global modifiers; fall back to nil for pre-018 rows (stored as '{}').
	if len(modifiersJSON) > 0 && string(modifiersJSON) != "{}" {
		var m models.CompositionModifiers
		if err := json.Unmarshal(modifiersJSON, &m); err != nil {
			return nil, fmt.Errorf("postgres: unmarshal modifiers: %w", err)
		}
		comp.Modifiers = &m
	}
	comp.AccessRouteType = models.AccessRouteType(accessRoute)
	comp.PhysicianID = physicianID
	return &comp, nil
}

// UpdateComposition replaces a composition's editable fields only when it belongs to physicianID.
// Returns nil, nil when not found or physician does not match.
func (r *PostgresRepository) UpdateComposition(publicID string, comp models.Composition, physicianID string) (*models.Composition, error) {
	codesJSON, err := json.Marshal(comp.SelectedCodes)
	if err != nil {
		return nil, fmt.Errorf("postgres: marshal selected codes: %w", err)
	}

	ctx := context.Background()
	adjJSON, err := json.Marshal(comp.Adjustments)
	if err != nil {
		return nil, fmt.Errorf("postgres: marshal adjustments: %w", err)
	}

	modifiersJSON, err := json.Marshal(comp.Modifiers)
	if err != nil {
		return nil, fmt.Errorf("postgres: marshal modifiers: %w", err)
	}
	if comp.Modifiers == nil {
		modifiersJSON = []byte("{}")
	}

	err = r.pool.QueryRow(ctx, `
		UPDATE compositions SET
			name                = $3,
			sbn_procedure_id    = $4,
			sbn_procedure_name  = $5,
			selected_codes      = $6::jsonb,
			access_route_type   = $7,
			auxiliaries_count   = $8,
			requires_anesthesia = $9,
			adjustments         = $10::jsonb,
			modifiers           = $11::jsonb,
			updated_at          = now()
		WHERE public_id = $1 AND physician_id = $2::uuid
		RETURNING id::text, public_id::text, created_at, updated_at
	`,
		publicID,
		physicianID,
		comp.Name,
		comp.SBNProcedureID,
		comp.SBNProcedureName,
		string(codesJSON),
		string(comp.AccessRouteType),
		comp.AuxiliariesCount,
		comp.RequiresAnesthesia,
		string(adjJSON),
		string(modifiersJSON),
	).Scan(&comp.ID, &comp.PublicID, &comp.CreatedAt, &comp.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: update composition: %w", err)
	}

	comp.PhysicianID = physicianID
	comp.AccessRouteType = models.AccessRouteType(comp.AccessRouteType)
	return &comp, nil
}

// DeleteCompositionByPublicID removes a composition only when it belongs to physicianID.
// Returns (true, nil) when deleted, (false, nil) when not found or physician mismatch.
func (r *PostgresRepository) DeleteCompositionByPublicID(publicID, physicianID string) (bool, error) {
	ctx := context.Background()
	tag, err := r.pool.Exec(ctx,
		`DELETE FROM compositions WHERE public_id = $1 AND physician_id = $2::uuid`,
		publicID, physicianID,
	)
	if err != nil {
		return false, fmt.Errorf("postgres: delete composition: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// ── CBHPM versioning ──────────────────────────────────────────────────────────

// GetActivePorteVersion returns the currently-active CBHPM version record.
// Returns ErrNoActiveVersion when no active version exists.
func (r *PostgresRepository) GetActivePorteVersion() (*models.CBHPMVersion, error) {
	ctx := context.Background()
	var v models.CBHPMVersion
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, code, label, is_active, created_at
		FROM cbhpm_versions
		WHERE is_active = TRUE
		LIMIT 1
	`).Scan(&v.ID, &v.Code, &v.Label, &v.IsActive, &v.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoActiveVersion
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: get active porte version: %w", err)
	}
	return &v, nil
}

// GetPorteValues returns a porte→value_brl map for the given CBHPM version ID.
func (r *PostgresRepository) GetPorteValues(cbhpmVersionID string) (map[string]float64, error) {
	ctx := context.Background()
	rows, err := r.pool.Query(ctx, `
		SELECT porte, value_brl
		FROM porte_values
		WHERE cbhpm_version_id = $1::uuid
		ORDER BY porte
	`, cbhpmVersionID)
	if err != nil {
		return nil, fmt.Errorf("postgres: get porte values: %w", err)
	}
	defer rows.Close()

	result := make(map[string]float64)
	for rows.Next() {
		var porte string
		var valueBRL float64
		if err := rows.Scan(&porte, &valueBRL); err != nil {
			return nil, fmt.Errorf("postgres: scan porte value: %w", err)
		}
		result[porte] = valueBRL
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

// ── Calculation snapshot persistence (legacy) ─────────────────────────────────

// SaveCalculation inserts a new calculation row and returns the record with its
// generated UUID, public_id, and created_at populated from the database.
func (r *PostgresRepository) SaveCalculation(calc models.Calculation) (*models.Calculation, error) {
	publicID, err := models.GeneratePublicID()
	if err != nil {
		return nil, fmt.Errorf("postgres: generate public id: %w", err)
	}

	codesJSON, err := json.Marshal(calc.SelectedCBHPMCodes)
	if err != nil {
		return nil, fmt.Errorf("postgres: marshal selected codes: %w", err)
	}

	if calc.Adjustments == nil {
		calc.Adjustments = []string{}
	}
	adjJSON, err := json.Marshal(calc.Adjustments)
	if err != nil {
		return nil, fmt.Errorf("postgres: marshal adjustments: %w", err)
	}

	// physician_id and cbhpm_version_id are nullable.
	var physicianID *string
	if calc.PhysicianID != "" {
		physicianID = &calc.PhysicianID
	}
	var cbhpmVersionID *string
	if calc.CBHPMVersionID != "" {
		cbhpmVersionID = &calc.CBHPMVersionID
	}

	ctx := context.Background()
	err = r.pool.QueryRow(ctx, `
		INSERT INTO calculations (
			public_id, procedure_name, procedure_sbn_code, selected_cbhpm_codes,
			access_route, auxiliaries_count, requires_anesthesia,
			surgeon_value, auxiliaries_total_value, anesthesiologist_value, team_total_value,
			calculation_breakdown, adjustments, physician_id, cbhpm_version_id
		) VALUES (
			$1::uuid, $2, $3, $4::jsonb, $5, $6, $7, $8, $9, $10, $11, $12::jsonb, $13::jsonb, $14, $15
		)
		RETURNING id::text, created_at, updated_at
	`,
		publicID,
		calc.ProcedureName,
		calc.ProcedureSBNCode,
		string(codesJSON),
		string(calc.AccessRoute),
		calc.AuxiliariesCount,
		calc.RequiresAnesthesia,
		calc.SurgeonValue,
		calc.AuxiliariesTotalValue,
		calc.AnesthesiologistValue,
		calc.TeamTotalValue,
		string(calc.BreakdownJSON),
		string(adjJSON),
		physicianID,
		cbhpmVersionID,
	).Scan(&calc.ID, &calc.CreatedAt, &calc.UpdatedAt)
	if err != nil {
		return nil, fmt.Errorf("postgres: save calculation: %w", err)
	}

	calc.PublicID = publicID
	return &calc, nil
}

// ListCalculations returns up to 100 saved calculations ordered newest-first.
func (r *PostgresRepository) ListCalculations() ([]models.CalculationSummary, error) {
	ctx := context.Background()
	rows, err := r.pool.Query(ctx, `
		SELECT
			public_id::text, procedure_name, COALESCE(procedure_sbn_code, ''),
			surgeon_value, auxiliaries_total_value, anesthesiologist_value, team_total_value,
			auxiliaries_count, requires_anesthesia, access_route, created_at
		FROM calculations
		ORDER BY created_at DESC
		LIMIT 100
	`)
	if err != nil {
		return nil, fmt.Errorf("postgres: list calculations: %w", err)
	}
	defer rows.Close()

	var results []models.CalculationSummary
	for rows.Next() {
		var s models.CalculationSummary
		var accessRoute string
		if err := rows.Scan(
			&s.PublicID, &s.ProcedureName, &s.ProcedureSBNCode,
			&s.SurgeonValue, &s.AuxiliariesTotalValue, &s.AnesthesiologistValue, &s.TeamTotalValue,
			&s.AuxiliariesCount, &s.RequiresAnesthesia,
			&accessRoute, &s.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("postgres: list calculations scan: %w", err)
		}
		s.AccessRoute = models.AccessRouteType(accessRoute)
		results = append(results, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if results == nil {
		results = []models.CalculationSummary{}
	}
	return results, nil
}

// GetCalculationByPublicID retrieves a saved calculation by its public URL identifier.
// Returns nil, nil when no record matches.
func (r *PostgresRepository) GetCalculationByPublicID(publicID string) (*models.Calculation, error) {
	ctx := context.Background()

	var calc models.Calculation
	var codesJSON, breakdownJSON, adjJSON []byte
	var accessRoute string
	var cbhpmVersionID, cbhpmVersionCode *string

	err := r.pool.QueryRow(ctx, `
		SELECT
			c.id::text, c.public_id,
			c.procedure_name, COALESCE(c.procedure_sbn_code, ''),
			c.selected_cbhpm_codes, c.access_route,
			c.auxiliaries_count, c.requires_anesthesia,
			c.surgeon_value, c.auxiliaries_total_value, c.anesthesiologist_value, c.team_total_value,
			c.calculation_breakdown, c.adjustments, c.created_at, c.updated_at,
			c.cbhpm_version_id::text, v.code
		FROM calculations c
		LEFT JOIN cbhpm_versions v ON v.id = c.cbhpm_version_id
		WHERE c.public_id = $1
	`, publicID).Scan(
		&calc.ID, &calc.PublicID,
		&calc.ProcedureName, &calc.ProcedureSBNCode,
		&codesJSON, &accessRoute,
		&calc.AuxiliariesCount, &calc.RequiresAnesthesia,
		&calc.SurgeonValue, &calc.AuxiliariesTotalValue, &calc.AnesthesiologistValue, &calc.TeamTotalValue,
		&breakdownJSON, &adjJSON, &calc.CreatedAt, &calc.UpdatedAt,
		&cbhpmVersionID, &cbhpmVersionCode,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: get calculation: %w", err)
	}

	if err := json.Unmarshal(codesJSON, &calc.SelectedCBHPMCodes); err != nil {
		return nil, fmt.Errorf("postgres: unmarshal selected codes: %w", err)
	}
	calc.Adjustments = []string{}
	if len(adjJSON) > 0 {
		if err := json.Unmarshal(adjJSON, &calc.Adjustments); err != nil {
			return nil, fmt.Errorf("postgres: unmarshal adjustments: %w", err)
		}
	}
	calc.AccessRoute = models.AccessRouteType(accessRoute)
	calc.BreakdownJSON = json.RawMessage(breakdownJSON)
	if cbhpmVersionID != nil {
		calc.CBHPMVersionID = *cbhpmVersionID
	}
	if cbhpmVersionCode != nil {
		calc.CBHPMVersionCode = *cbhpmVersionCode
	}
	return &calc, nil
}

// DeleteCalculationByPublicID deletes the calculation row identified by public_id.
// Returns (true, nil) when a row was deleted, (false, nil) when no row matched.
func (r *PostgresRepository) DeleteCalculationByPublicID(publicID string) (bool, error) {
	ctx := context.Background()
	tag, err := r.pool.Exec(ctx, `DELETE FROM calculations WHERE public_id = $1`, publicID)
	if err != nil {
		return false, fmt.Errorf("postgres: delete calculation: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// GetByID returns the full procedure package or nil if the ID does not exist.
func (r *PostgresRepository) GetByID(id string) (*models.ProcedureWithCodes, error) {
	ctx := context.Background()

	var p models.ProcedureWithCodes
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, name,
		       COALESCE(source_document, ''), COALESCE(source_version, '')
		FROM sbn_procedures WHERE id = $1
	`, id).Scan(&p.ID, &p.Name, &p.SourceDocument, &p.SourceVersion)
	if err != nil {
		// pgx returns pgx.ErrNoRows; treat as not-found (nil, nil).
		return nil, nil //nolint:nilerr
	}

	rows, err := r.pool.Query(ctx, `
		SELECT cc.code, cc.description, m.porte_code,
		       COALESCE(cc.num_auxiliaries, 0),
		       COALESCE(cc.billing_mode, 'PER_PROCEDURE'),
		       COALESCE(cc.specialty, 'NEUROSURGERY'),
		       COALESCE(cc.laterality_support, false)
		FROM sbn_cbhpm_mappings m
		JOIN cbhpm_codes cc ON cc.id = m.cbhpm_code_id
		WHERE m.sbn_procedure_id = $1
		ORDER BY m.sort_order, cc.code
	`, id)
	if err != nil {
		return nil, fmt.Errorf("postgres: get codes: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var c models.CBHPMCode
		var billingMode, specialty string
		if err := rows.Scan(&c.Code, &c.Description, &c.Porte, &c.NumAuxiliaries, &billingMode, &specialty, &c.LateralitySupport); err != nil {
			return nil, fmt.Errorf("postgres: codes scan: %w", err)
		}
		c.BillingMode = models.BillingMode(billingMode)
		c.Specialty = models.Specialty(specialty)
		p.Codes = append(p.Codes, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &p, nil
}

// GetProcedureDefinitions resolves immutable attributes directly from the
// CBHPM catalog, preferring the selected procedure order when supplied.
func (r *PostgresRepository) GetProcedureDefinitions(procedureIDs, codes []string) (map[string]models.CBHPMCode, error) {
	ctx := context.Background()
	var rows pgx.Rows
	var err error
	if len(procedureIDs) > 0 {
		rows, err = r.pool.Query(ctx, `
			SELECT DISTINCT ON (cc.code)
			       cc.code, cc.description, m.porte_code, cc.num_auxiliaries,
			       COALESCE(cc.billing_mode, 'PER_PROCEDURE'),
			       COALESCE(cc.specialty, 'NEUROSURGERY'),
			       COALESCE(cc.laterality_support, false)
			FROM unnest($1::text[]) WITH ORDINALITY selected(id, ord)
			JOIN sbn_cbhpm_mappings m ON m.sbn_procedure_id = selected.id::uuid
			JOIN cbhpm_codes cc ON cc.id = m.cbhpm_code_id
			WHERE cc.code = ANY($2)
			ORDER BY cc.code, selected.ord, m.sort_order
		`, procedureIDs, codes)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT cc.code, cc.description, m.porte_code, cc.num_auxiliaries,
			       COALESCE(cc.billing_mode, 'PER_PROCEDURE'),
			       COALESCE(cc.specialty, 'NEUROSURGERY'),
			       COALESCE(cc.laterality_support, false)
			FROM sbn_cbhpm_mappings m
			JOIN cbhpm_codes cc ON cc.id = m.cbhpm_code_id
			WHERE cc.code = ANY($1)
			ORDER BY cc.code, m.sort_order
		`, codes)
	}
	if err != nil {
		return nil, fmt.Errorf("postgres: get procedure definitions: %w", err)
	}
	defer rows.Close()

	out := make(map[string]models.CBHPMCode, len(codes))
	for rows.Next() {
		var definition models.CBHPMCode
		var billingMode, specialty string
		if err := rows.Scan(
			&definition.Code,
			&definition.Description,
			&definition.Porte,
			&definition.NumAuxiliaries,
			&billingMode,
			&specialty,
			&definition.LateralitySupport,
		); err != nil {
			return nil, fmt.Errorf("postgres: procedure definition scan: %w", err)
		}
		definition.BillingMode = models.BillingMode(billingMode)
		definition.Specialty = models.Specialty(specialty)
		if existing, seen := out[definition.Code]; seen {
			if len(procedureIDs) == 0 && (existing.Porte != definition.Porte || existing.NumAuxiliaries != definition.NumAuxiliaries) {
				return nil, fmt.Errorf("postgres: ambiguous definition for %s; procedure context required", definition.Code)
			}
			continue
		}
		out[definition.Code] = definition
	}
	return out, rows.Err()
}

// SearchDocuments runs a Portuguese FTS query over document_chunks using a
// three-stage cascade:
//
//  1. AND search: plainto_tsquery over all stopword-normalized terms.
//  2. Per-term fallback: if AND returns nothing, try each meaningful term
//     individually from last to first (the last term in a PT question is
//     usually the main subject, e.g. "auxiliares" in "Qual é a regra para auxiliares?").
//  3. ILIKE: last resort substring match on the most specific term.
//
// Returns an empty slice (never nil) when no chunks match.
func (r *PostgresRepository) SearchDocuments(query string, limit, offset int, docType string) ([]docsearch.SearchResult, error) {
	normalized, terms := docsearch.NormalizeQuery(query)

	// Stage 1: AND search with all normalized terms.
	// Offset is applied here to support "load more" pagination on the primary query.
	results, err := r.searchDocumentsFTS(normalized, limit, offset, docType)
	if err != nil {
		return nil, err
	}
	if len(results) > 0 {
		return results, nil
	}

	// Stage 2: per-term FTS, last-to-first (fallback — offset always 0).
	// In Portuguese questions the main subject is usually the last word,
	// e.g. "auxiliares" in "Qual é a regra para auxiliares?".
	for i := len(terms) - 1; i >= 0; i-- {
		termResults, err := r.searchDocumentsFTS(terms[i], limit, 0, docType)
		if err != nil {
			continue
		}
		if len(termResults) > 0 {
			return termResults, nil
		}
	}

	// Stage 3: ILIKE on the last (most specific) term — last resort.
	if len(terms) > 0 {
		results, err = r.searchDocumentsILIKE(terms[len(terms)-1], limit, docType)
		if err != nil {
			return nil, err
		}
	}
	return results, nil
}

// searchDocumentsFTS executes a plainto_tsquery AND search.
// docType filters by document_type column; pass "" for all documents.
// offset supports "load more" pagination.
func (r *PostgresRepository) searchDocumentsFTS(query string, limit, offset int, docType string) ([]docsearch.SearchResult, error) {
	ctx := context.Background()

	rows, err := r.pool.Query(ctx, `
		SELECT
			d.name,
			d.version_label,
			dc.page_number,
			COALESCE(dc.section_title, ''),
			ts_headline(
				'portuguese',
				dc.chunk_text,
				plainto_tsquery('portuguese', $1),
				'MaxWords=55, MinWords=25, StartSel=«, StopSel=»'
			) AS excerpt,
			ts_rank(dc.search_vector, plainto_tsquery('portuguese', $1)) AS score
		FROM document_chunks dc
		JOIN documents d ON d.id = dc.document_id
		WHERE dc.search_vector @@ plainto_tsquery('portuguese', $1)
		  AND ($3::text = '' OR d.document_type = $3)
		ORDER BY score DESC
		LIMIT $2
		OFFSET $4
	`, query, limit, docType, offset)
	if err != nil {
		return nil, fmt.Errorf("postgres: document search FTS: %w", err)
	}
	defer rows.Close()

	return scanDocumentRows(rows)
}

// searchDocumentsILIKE is a last-resort substring search used when FTS
// returns nothing. It does not highlight matches.
// docType filters by document_type column; pass "" for all documents.
func (r *PostgresRepository) searchDocumentsILIKE(term string, limit int, docType string) ([]docsearch.SearchResult, error) {
	ctx := context.Background()

	// Sanitise: strip SQL wildcard metacharacters from the user term.
	safe := strings.ReplaceAll(strings.ReplaceAll(term, "%", ""), "_", "")
	if safe == "" {
		return []docsearch.SearchResult{}, nil
	}
	pattern := "%" + safe + "%"

	rows, err := r.pool.Query(ctx, `
		SELECT
			d.name,
			d.version_label,
			dc.page_number,
			COALESCE(dc.section_title, ''),
			dc.chunk_text AS excerpt,
			0.0::float8 AS score
		FROM document_chunks dc
		JOIN documents d ON d.id = dc.document_id
		WHERE (dc.chunk_text    ILIKE $1
		    OR dc.section_title ILIKE $1)
		  AND ($2::text = '' OR d.document_type = $2)
		LIMIT $3
	`, pattern, docType, limit)
	if err != nil {
		return nil, fmt.Errorf("postgres: document search ILIKE: %w", err)
	}
	defer rows.Close()

	return scanDocumentRows(rows)
}

func scanDocumentRows(rows pgx.Rows) ([]docsearch.SearchResult, error) {
	results := make([]docsearch.SearchResult, 0)
	for rows.Next() {
		var r docsearch.SearchResult
		if err := rows.Scan(&r.Document, &r.Version, &r.Page, &r.Section, &r.Excerpt, &r.Score); err != nil {
			return nil, fmt.Errorf("postgres: document search scan: %w", err)
		}
		results = append(results, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: document search rows: %w", err)
	}
	return results, nil
}

// GetCodeModifiers returns the normative per-code billing modifiers (ADR-005),
// indexed by CBHPM code and specialty.
func (r *PostgresRepository) GetCodeModifiers() (models.CodeModifiers, error) {
	ctx := context.Background()
	rows, err := r.pool.Query(ctx, `
		SELECT cbhpm_code, specialty, billing_mode, laterality_rule, via_rule,
		       decrement_pct::float8, max_quantity, supported_modifiers,
		       source_document, source_version, source_page, source_excerpt, confidence
		FROM cbhpm_code_modifiers
		ORDER BY cbhpm_code
	`)
	if err != nil {
		return nil, fmt.Errorf("postgres: get code modifiers: %w", err)
	}
	defer rows.Close()

	var mods []models.CodeModifier
	for rows.Next() {
		var (
			code, specialty, billingMode, latRule, viaRule string
			sourceDoc, sourceVer, excerpt, confidence      string
			decrement                                      pgtype.Float8
			maxQty, page                                   pgtype.Int4
			supportedRaw                                   []byte
		)
		if err := rows.Scan(
			&code, &specialty, &billingMode, &latRule, &viaRule,
			&decrement, &maxQty, &supportedRaw,
			&sourceDoc, &sourceVer, &page, &excerpt, &confidence,
		); err != nil {
			return nil, fmt.Errorf("postgres: scan code modifier: %w", err)
		}

		m := models.CodeModifier{
			CBHPMCode:      code,
			Specialty:      models.Specialty(specialty),
			BillingMode:    models.BillingMode(billingMode),
			LateralityRule: latRule,
			ViaRule:        viaRule,
			SourceDocument: sourceDoc,
			SourceVersion:  sourceVer,
			SourceExcerpt:  excerpt,
			Confidence:     confidence,
		}
		if decrement.Valid {
			v := decrement.Float64
			m.DecrementPct = &v
		}
		if maxQty.Valid {
			v := int(maxQty.Int32)
			m.MaxQuantity = &v
		}
		if page.Valid {
			v := int(page.Int32)
			m.SourcePage = &v
		}
		if len(supportedRaw) > 0 {
			if err := json.Unmarshal(supportedRaw, &m.SupportedModifiers); err != nil {
				return nil, fmt.Errorf("postgres: decode supported_modifiers for %s: %w", code, err)
			}
		}
		mods = append(mods, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: code modifier rows: %w", err)
	}
	return models.NewCodeModifiers(mods...), nil
}

// GetProcedureModifiers returns the sheet-scoped rules of the given procedures.
func (r *PostgresRepository) GetProcedureModifiers(procedureIDs []string) (models.CodeModifiers, error) {
	if len(procedureIDs) == 0 {
		return nil, nil
	}
	rows, err := r.pool.Query(context.Background(), `
		SELECT cbhpm_code, quantity_unit, default_quantity,
		       source_document, source_version, source_page, source_excerpt
		FROM procedure_code_modifiers
		WHERE sbn_procedure_id::text = ANY($1)
		ORDER BY array_position($1, sbn_procedure_id::text)
	`, procedureIDs)
	if err != nil {
		return nil, fmt.Errorf("postgres: get procedure modifiers: %w", err)
	}
	defer rows.Close()

	var mods []models.CodeModifier
	for rows.Next() {
		var code, unit, doc, version, excerpt string
		var defaultQuantity *int
		var page int
		if err := rows.Scan(&code, &unit, &defaultQuantity, &doc, &version, &page, &excerpt); err != nil {
			return nil, fmt.Errorf("postgres: scan procedure modifier: %w", err)
		}
		mods = append(mods, sheetModifier(code, unit, defaultQuantity, doc, version, page, excerpt))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: procedure modifier rows: %w", err)
	}
	return models.NewCodeModifiers(mods...), nil
}

// GetAnestheticPortes returns the per-code anesthetic porte (AN0–AN8), keyed by CBHPM code.
// Codes with a NULL anesthetic_porte are omitted.
func (r *PostgresRepository) GetAnestheticPortes() (map[string]int, error) {
	ctx := context.Background()
	rows, err := r.pool.Query(ctx, `
		SELECT code, anesthetic_porte
		FROM cbhpm_codes
		WHERE anesthetic_porte IS NOT NULL
	`)
	if err != nil {
		return nil, fmt.Errorf("postgres: get anesthetic portes: %w", err)
	}
	defer rows.Close()

	out := make(map[string]int)
	for rows.Next() {
		var code string
		var porte int
		if err := rows.Scan(&code, &porte); err != nil {
			return nil, fmt.Errorf("postgres: scan anesthetic porte: %w", err)
		}
		out[code] = porte
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: anesthetic porte rows: %w", err)
	}
	return out, nil
}
