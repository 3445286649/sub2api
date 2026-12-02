//go:build unit

package service

import (
	"context"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"strconv"
	"testing"
	"time"
)

type invitationMailSettings struct {
	SettingRepository
	values map[string]string
}

func (s invitationMailSettings) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	m := map[string]string{}
	for _, k := range keys {
		m[k] = s.values[k]
	}
	return m, nil
}
func (s invitationMailSettings) GetValue(_ context.Context, k string) (string, error) {
	v, ok := s.values[k]
	if !ok {
		return "", ErrSettingNotFound
	}
	return v, nil
}
func (s invitationMailSettings) Set(_ context.Context, k, v string) error {
	s.values[k] = v
	return nil
}

type invitationMailRepo struct {
	TeamRepository
	fail                         error
	attempted, finished, success bool
}

func (r *invitationMailRepo) SaveInvitationToken(context.Context, int64, int64, string) error {
	return nil
}
func (r *invitationMailRepo) BeginInvitationEmail(context.Context, int64, int64, int64) (*TeamInvitationEmail, error) {
	r.attempted = true
	if r.fail != nil {
		return nil, r.fail
	}
	return &TeamInvitationEmail{TeamInvitation: TeamInvitation{InviteeEmail: "recipient@example.invalid", TeamName: "Design <script>", InviterName: "Owner", Role: "member", ExpiresAt: time.Now().Add(time.Hour)}, Ciphertext: "sealed", Attempt: 1}, nil
}
func (r *invitationMailRepo) FinishInvitationEmail(_ context.Context, _ int64, _ int, success bool) error {
	r.finished = true
	r.success = success
	return nil
}

type invitationTestEncryptor struct{ broken bool }

func (invitationTestEncryptor) Encrypt(string) (string, error) { return "sealed", nil }
func (e invitationTestEncryptor) Decrypt(string) (string, error) {
	if e.broken {
		return "", errors.New("private crypto failure")
	}
	return "tinv_test_token", nil
}

func TestTeamInvitationEmailUsesSMTPAndPreservesFailure(t *testing.T) {
	srv, port := startFakeSMTPServer(t, false, false)
	for _, tc := range []struct {
		name           string
		broken, denied bool
	}{{"success", false, false}, {"broken encryption", true, false}, {"forbidden", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &invitationMailRepo{}
			if tc.denied {
				repo.fail = ErrTeamForbidden
			}
			settings := invitationMailSettings{values: map[string]string{SettingKeyTeamsEnabled: "true", SettingKeyFrontendURL: "https://test.example.invalid", SettingKeySMTPHost: "127.0.0.1", SettingKeySMTPPort: strconv.Itoa(port), SettingKeySMTPFrom: "sender@example.invalid"}}
			s := NewTeamService(repo, nil, nil, NewSettingService(settings, &config.Config{}))
			s.keyEncryptor = invitationTestEncryptor{tc.broken}
			s.invitationMailer = NewNotificationEmailService(settings, NewEmailService(settings, nil))
			err := s.SendInvitationEmail(context.Background(), 7, 42, 9)
			switch {
			case tc.denied:
				require.ErrorIs(t, err, ErrTeamForbidden)
				require.False(t, repo.finished)
			case tc.broken:
				require.ErrorIs(t, err, ErrTeamInvitationEmailFailed)
				require.NotContains(t, err.Error(), "private crypto")
				require.True(t, repo.finished)
				require.False(t, repo.success)
			default:
				require.NoError(t, err)
				require.True(t, repo.success)
				require.True(t, srv.sawCommand("DATA"))
			}
		})
	}
}
func TestTeamInvitationTemplateEscapesNamesAndUsesFrontendLink(t *testing.T) {
	s := NewNotificationEmailService(invitationMailSettings{values: map[string]string{}}, nil)
	tmpl, err := s.GetTemplate(context.Background(), NotificationEmailEventTeamInvitation, "zh")
	require.NoError(t, err)
	rendered, err := renderNotificationEmail(NotificationEmailEventTeamInvitation, tmpl.Subject, tmpl.HTML, map[string]string{"team_name": "<script>bad</script>", "inviter_name": "Owner", "recipient_email": "person@example.invalid", "role": "member", "expires_at": "tomorrow", "invitation_url": "https://test.example.invalid/teams/invite/tinv_test"}, nil)
	require.NoError(t, err)
	require.NotContains(t, rendered.HTML, "<script>")
	require.Contains(t, rendered.HTML, "https://test.example.invalid/teams/invite/tinv_test")
}
