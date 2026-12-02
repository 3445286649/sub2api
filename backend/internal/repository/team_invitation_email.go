package repository

import (
	"context"
	"database/sql"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (r *teamRepository) SaveInvitationToken(ctx context.Context, teamID, id int64, encrypted string) error {
	_, err := r.db.ExecContext(ctx, `UPDATE team_invitations SET token_ciphertext=$3 WHERE id=$1 AND team_id=$2`, id, teamID, encrypted)
	return err
}
func (r *teamRepository) BeginInvitationEmail(ctx context.Context, teamID, actorID, id int64) (*service.TeamInvitationEmail, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var status, role string
	err = tx.QueryRowContext(ctx, `SELECT status FROM teams WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, teamID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrTeamNotFound
	}
	if err != nil {
		return nil, err
	}
	if status != "active" {
		return nil, service.ErrTeamDisabled
	}
	err = tx.QueryRowContext(ctx, `SELECT role FROM team_members WHERE team_id=$1 AND user_id=$2 AND status='active' AND deleted_at IS NULL`, teamID, actorID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrTeamForbidden
	}
	if err != nil {
		return nil, err
	}
	if role != "owner" && role != "admin" {
		return nil, service.ErrTeamForbidden
	}
	// Serialize delivery to the same mailbox across different teams as well.
	var recipient string
	err = tx.QueryRowContext(ctx, `SELECT LOWER(invitee_email) FROM team_invitations WHERE id=$1 AND team_id=$2`, id, teamID).Scan(&recipient)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrTeamInvitationNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "team-invitation-email:"+recipient); err != nil {
		return nil, err
	}
	// Serialize on the team row: the daily budget and cooldown cannot race.
	var attempts int
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(email_attempts),0) FROM team_invitations WHERE team_id=$1 AND email_last_attempt_at>NOW()-INTERVAL '24 hours'`, teamID).Scan(&attempts)
	if err != nil {
		return nil, err
	}
	if attempts >= 100 {
		return nil, service.ErrTeamInvitationEmailUnavailable
	}
	inv := &service.TeamInvitationEmail{}
	err = tx.QueryRowContext(ctx, `UPDATE team_invitations i SET email_status='sending',email_last_attempt_at=NOW(),email_attempts=email_attempts+1
 FROM teams t WHERE i.id=$1 AND i.team_id=$2 AND t.id=i.team_id AND i.invite_type='direct'
 AND i.status='pending' AND i.expires_at>NOW() AND i.used_count<i.max_uses AND i.token_ciphertext IS NOT NULL
 AND ($3='owner' OR i.role='member')
 AND (i.email_last_attempt_at IS NULL OR i.email_last_attempt_at<NOW()-INTERVAL '60 seconds')
 AND NOT EXISTS (SELECT 1 FROM team_invitations other WHERE other.id<>i.id AND LOWER(other.invitee_email)=LOWER(i.invitee_email) AND other.email_last_attempt_at>NOW()-INTERVAL '60 seconds')
 RETURNING i.id,i.invitee_email,i.role,i.expires_at,i.token_ciphertext,i.email_attempts,t.name,
 COALESCE((SELECT NULLIF(username,'') FROM users WHERE id=i.inviter_user_id),'Team administrator')`, id, teamID, role).Scan(&inv.ID, &inv.InviteeEmail, &inv.Role, &inv.ExpiresAt, &inv.Ciphertext, &inv.Attempt, &inv.TeamName, &inv.InviterName)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrTeamInvitationEmailUnavailable
	}
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return inv, nil
}
func (r *teamRepository) FinishInvitationEmail(ctx context.Context, id int64, attempt int, success bool) error {
	status := "failed"
	if success {
		status = "sent"
	}
	_, err := r.db.ExecContext(ctx, `UPDATE team_invitations SET email_status=$3,email_sent_at=CASE WHEN $4 THEN NOW() ELSE email_sent_at END WHERE id=$1 AND email_attempts=$2`, id, attempt, status, success)
	return err
}
