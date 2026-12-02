package service

import (
	"context"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var ErrTeamInvitationEmailUnavailable = infraerrors.Conflict("TEAM_INVITATION_EMAIL_UNAVAILABLE", "Invitation cannot be emailed; it may be expired, already used, cooling down, or created before email delivery was available")
var ErrTeamInvitationEmailFailed = infraerrors.ServiceUnavailable("TEAM_INVITATION_EMAIL_FAILED", "Could not confirm email delivery. The invitation link remains valid; retry later or copy the link")

type TeamInvitationEmail struct {
	TeamInvitation
	Ciphertext string
	Attempt    int
}
type TeamInvitationEmailRepository interface {
	SaveInvitationToken(context.Context, int64, int64, string) error
	BeginInvitationEmail(context.Context, int64, int64, int64) (*TeamInvitationEmail, error)
	FinishInvitationEmail(context.Context, int64, int, bool) error
}

func (s *TeamService) SendInvitationEmail(ctx context.Context, teamID, actorID, invitationID int64) (result error) {
	if err := s.ensureEnabled(ctx); err != nil {
		return err
	}
	if s.keyEncryptor == nil || s.invitationMailer == nil {
		return ErrServiceUnavailable
	}
	repo, ok := s.teamRepo.(TeamInvitationEmailRepository)
	if !ok {
		return ErrServiceUnavailable
	}
	// Use the configured web frontend, never caller-controlled Host or API URL.
	base := strings.TrimRight(s.settingService.GetFrontendURL(ctx), "/")
	parsed, err := url.Parse(base)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return teamInvalidInput("Configure a valid HTTPS frontend URL before sending invitations")
	}
	inv, err := repo.BeginInvitationEmail(ctx, teamID, actorID, invitationID)
	if err != nil {
		return err
	}
	success := false
	defer func() {
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := repo.FinishInvitationEmail(finishCtx, invitationID, inv.Attempt, success); err != nil {
			result = ErrTeamInvitationEmailFailed
		}
	}()
	address, err := mail.ParseAddress(inv.InviteeEmail)
	if err != nil || address.Address != inv.InviteeEmail {
		return ErrTeamInvitationEmailFailed
	}
	token, err := s.keyEncryptor.Decrypt(inv.Ciphertext)
	if err != nil {
		return ErrTeamInvitationEmailFailed
	}
	err = s.invitationMailer.Send(ctx, NotificationEmailSendInput{
		Event: NotificationEmailEventTeamInvitation, RecipientEmail: inv.InviteeEmail,
		SourceType: "team_invitation", SourceID: strconv.FormatInt(invitationID, 10), ReminderKey: strconv.Itoa(inv.Attempt),
		Variables: map[string]string{"team_name": inv.TeamName, "inviter_name": inv.InviterName, "role": inv.Role, "expires_at": inv.ExpiresAt.UTC().Format(time.RFC3339), "invitation_url": base + "/teams/invite/" + url.PathEscape(token)},
	})
	if err != nil {
		return ErrTeamInvitationEmailFailed
	}
	success = true
	return nil
}
