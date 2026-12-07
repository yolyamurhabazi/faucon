package professional

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
)

type credentialCanonical struct {
	ID         string `json:"id"`
	Holder     string `json:"holder"`
	Skill      string `json:"skill"`
	Type       string `json:"type"`
	Level      int    `json:"level"`
	Score      *int   `json:"score"`
	VerifiedAt string `json:"verified_at"`
}

func (repository *PostgresRepository) FindCredential(ctx context.Context, publicID, locale string) (Credential, error) {
	var credential Credential
	var holderSlug string
	var issuerName, issuerSlug *string
	var legacyID *int64
	var verifiedAt, issuedAt time.Time
	err := repository.pool.QueryRow(ctx, `
SELECT evidence.id::text, evidence.legacy_id, profile.id::text, profile.slug, holder.display_name,
       skill.id::text, evidence.evidence_type, evidence.level, evidence.score,
       evidence.verified_at, evidence.created_at,
       COALESCE(translation.title,skill.slug), issuer.display_name, issuer_profile.slug
FROM professional.skill_evidences evidence
JOIN identity.accounts holder ON holder.id=evidence.account_id
JOIN professional.profiles profile ON profile.account_id=holder.id
JOIN professional.user_skills user_skill ON user_skill.account_id=evidence.account_id
    AND user_skill.skill_id=evidence.skill_id AND user_skill.is_visible
JOIN professional.skills skill ON skill.id=evidence.skill_id AND skill.active
LEFT JOIN LATERAL (
    SELECT item.title FROM professional.skill_translations item WHERE item.skill_id=skill.id
    ORDER BY (item.locale=$2) DESC,(item.locale='en') DESC,item.locale,item.id LIMIT 1
) translation ON true
LEFT JOIN identity.accounts issuer ON issuer.id=evidence.issuer_account_id
LEFT JOIN professional.profiles issuer_profile ON issuer_profile.account_id=issuer.id
    AND issuer_profile.is_public AND issuer_profile.deleted_at IS NULL
WHERE evidence.id=$1::uuid AND evidence.verified_at IS NOT NULL
  AND profile.is_public AND profile.deleted_at IS NULL
  AND holder.status='active' AND holder.deleted_at IS NULL`, publicID, normalizeLocale(locale)).Scan(
		&credential.ID, &legacyID, &credential.Holder, &holderSlug, &credential.HolderName,
		&credential.Skill, &credential.Type, &credential.Level, &credential.Score,
		&verifiedAt, &issuedAt, &credential.SkillTitle, &issuerName, &issuerSlug,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Credential{}, ErrNotFound
	}
	if err != nil {
		return Credential{}, fmt.Errorf("query public credential: %w", err)
	}

	credential.VerifiedAt = iso8601(verifiedAt)
	credential.IssuedAt = iso8601(issuedAt)
	if legacyID != nil {
		// The Laravel source read MySQL TIMESTAMP values through the server's
		// Africa/Johannesburg session but interpreted the returned wall clock as
		// UTC. Preserve that already-published representation so its SHA-256
		// verification digest remains stable after the UTC-correct import.
		credential.VerifiedAt = legacyISO8601(verifiedAt)
		credential.IssuedAt = legacyISO8601(issuedAt)
	}
	credential.Verified = true
	credential.HolderPortfolio = repository.publicWebURL + "/portfolio/" + url.PathEscape(holderSlug)
	credential.VerificationURL = repository.publicWebURL + "/credentials/" + url.PathEscape(credential.ID)
	if issuerName != nil {
		credential.Issuer = &CredentialIssuer{Name: *issuerName}
		if issuerSlug != nil {
			credential.Issuer.Portfolio = repository.publicWebURL + "/portfolio/" + url.PathEscape(*issuerSlug)
		}
	}
	canonical := credentialCanonical{
		ID: credential.ID, Holder: credential.Holder, Skill: credential.Skill,
		Type: credential.Type, Level: credential.Level, Score: credential.Score,
		VerifiedAt: credential.VerifiedAt,
	}
	encoded, err := json.Marshal(canonical)
	if err != nil {
		return Credential{}, fmt.Errorf("encode credential integrity payload: %w", err)
	}
	digest := sha256.Sum256(encoded)
	credential.Integrity = CredentialIntegrity{Algorithm: "sha256", Digest: hex.EncodeToString(digest[:])}
	return credential, nil
}

func iso8601(value time.Time) string {
	return value.UTC().Format("2006-01-02T15:04:05-07:00")
}

var legacyTimestampLocation = time.FixedZone("Africa/Johannesburg", 2*60*60)

func legacyISO8601(value time.Time) string {
	return value.In(legacyTimestampLocation).Format("2006-01-02T15:04:05") + "+00:00"
}
