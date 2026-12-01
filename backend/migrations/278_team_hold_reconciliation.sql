SET LOCAL lock_timeout='5s';
ALTER TABLE team_wallet_ledger DROP CONSTRAINT team_wallet_ledger_action_check;
ALTER TABLE team_wallet_ledger ADD CONSTRAINT team_wallet_ledger_action_check CHECK(action IN ('deposit','withdraw','admin_adjust','hold_release'));
