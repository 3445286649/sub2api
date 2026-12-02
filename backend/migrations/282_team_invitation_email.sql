-- Existing invitations remain usable by link; only newly created invitations
-- have an encrypted token available for mail delivery.
ALTER TABLE team_invitations
 ADD COLUMN token_ciphertext TEXT,
 ADD COLUMN email_status VARCHAR(20) NOT NULL DEFAULT 'not_sent',
 ADD COLUMN email_last_attempt_at TIMESTAMPTZ,
 ADD COLUMN email_sent_at TIMESTAMPTZ,
 ADD COLUMN email_attempts INTEGER NOT NULL DEFAULT 0;
