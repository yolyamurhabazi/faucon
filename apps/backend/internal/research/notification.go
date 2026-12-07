package research

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// notifyResearchComment creates only safe metadata snapshots: comment bodies,
// contact details and private report data never enter a notification payload.
func notifyResearchComment(ctx context.Context, tx pgx.Tx, recordID, commentID, actorID, parentID string) error {
	_, err := tx.Exec(ctx, `WITH recipients AS (
  SELECT record.owner_id AS account_id
  FROM research.records record WHERE record.id=$1::uuid
  UNION
  SELECT parent.author_id
  FROM research.comments parent WHERE parent.id=NULLIF($4,'')::uuid
), context AS (
  SELECT record.id,record.slug FROM research.records record WHERE record.id=$1::uuid
)
INSERT INTO platform.notifications(
  recipient_id,sender_id,sender_type,category,template_code,title_i18n,body_i18n,
  action_url,resource_type,resource_public_id,data
)
SELECT recipient.account_id,$3::uuid,'account','research',
       CASE WHEN NULLIF($4,'') IS NULL THEN 'research.comment.created' ELSE 'research.comment.replied' END,
       CASE WHEN NULLIF($4,'') IS NULL
         THEN jsonb_build_object('fr','Nouveau commentaire','en','New comment')
         ELSE jsonb_build_object('fr','Nouvelle réponse','en','New reply') END,
       CASE WHEN NULLIF($4,'') IS NULL
         THEN jsonb_build_object('fr','Une nouvelle discussion concerne votre publication.','en','A new discussion concerns your publication.')
         ELSE jsonb_build_object('fr','Une personne a répondu à votre commentaire.','en','Someone replied to your comment.') END,
       '/research/'||context.id::text||'/'||context.slug,
       'research_record',context.id::text,
       jsonb_build_object('comment_public_id',$2::text,'reply',NULLIF($4,'') IS NOT NULL)
FROM recipients recipient CROSS JOIN context
JOIN identity.accounts account ON account.id=recipient.account_id
WHERE recipient.account_id<>$3::uuid AND account.status='active' AND account.deleted_at IS NULL`, recordID, commentID, actorID, parentID)
	if err != nil {
		return fmt.Errorf("create Research comment notifications: %w", err)
	}
	return nil
}

func notifyResearchModerators(ctx context.Context, tx pgx.Tx, recordID, reportID, actorID string) error {
	_, err := tx.Exec(ctx, `WITH moderators AS (
  SELECT DISTINCT account.id AS account_id
  FROM identity.accounts account
  JOIN identity.account_roles assignment ON assignment.account_id=account.id
  JOIN identity.roles role ON role.id=assignment.role_id
  LEFT JOIN identity.role_permissions grant_row ON grant_row.role_id=role.id AND grant_row.allowed
  LEFT JOIN identity.permissions permission ON permission.id=grant_row.permission_id
  WHERE account.status='active' AND account.deleted_at IS NULL
    AND (role.is_administrator OR permission.code='admin_research_moderation')
)
INSERT INTO platform.notifications(
  recipient_id,sender_id,sender_type,category,template_code,title_i18n,body_i18n,
  action_url,resource_type,resource_public_id,data
)
SELECT moderator.account_id,$3::uuid,'account','research','research.report.created',
       jsonb_build_object('fr','Nouveau signalement Recherche','en','New Research report'),
       jsonb_build_object('fr','Un contenu scientifique nécessite un contrôle de modération.','en','Scientific content requires moderation review.'),
       '/panel/admin/research/reports','research_report',$2::text,
       jsonb_build_object('record_public_id',$1::text)
FROM moderators moderator WHERE moderator.account_id<>$3::uuid`, recordID, reportID, actorID)
	if err != nil {
		return fmt.Errorf("create Research moderation notifications: %w", err)
	}
	return nil
}

func notifyResearchReportDecision(ctx context.Context, tx pgx.Tx, reportID, moderatorID, action string) error {
	_, err := tx.Exec(ctx, `INSERT INTO platform.notifications(
  recipient_id,sender_id,sender_type,category,template_code,title_i18n,body_i18n,
  action_url,resource_type,resource_public_id,data
)
SELECT report.reporter_id,$2::uuid,'administrator','research','research.report.decided',
       jsonb_build_object('fr','Signalement traité','en','Report reviewed'),
       jsonb_build_object('fr','Une décision de modération a été enregistrée pour votre signalement.','en','A moderation decision was recorded for your report.'),
       '/research/'||record.id::text||'/'||record.slug,
       'research_report',report.id::text,
       jsonb_build_object('record_public_id',record.id::text,'action',$3::text)
FROM research.reports report
LEFT JOIN research.comments comment ON comment.id=report.comment_id
JOIN research.records record ON record.id=COALESCE(report.record_id,comment.record_id)
JOIN identity.accounts reporter ON reporter.id=report.reporter_id AND reporter.status='active' AND reporter.deleted_at IS NULL
WHERE report.id=$1::uuid AND report.reporter_id<>$2::uuid`, reportID, moderatorID, action)
	if err != nil {
		return fmt.Errorf("create Research report decision notification: %w", err)
	}
	return nil
}
