SET LOCAL lock_timeout='5s';
CREATE OR REPLACE FUNCTION deactivate_member_team_keys() RETURNS TRIGGER AS $$
BEGIN
 IF NEW.status <> 'active' OR NEW.deleted_at IS NOT NULL THEN
  UPDATE api_keys SET status='disabled',updated_at=NOW() WHERE team_id=NEW.team_id AND user_id=NEW.user_id AND deleted_at IS NULL;
 END IF;
 RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER trg_member_team_keys AFTER UPDATE OF status,deleted_at ON team_members FOR EACH ROW EXECUTE FUNCTION deactivate_member_team_keys();
CREATE OR REPLACE FUNCTION deactivate_dissolved_team_keys() RETURNS TRIGGER AS $$
BEGIN
 IF NEW.deleted_at IS NOT NULL THEN
  UPDATE api_keys SET status='disabled',updated_at=NOW() WHERE team_id=NEW.id AND deleted_at IS NULL;
 END IF;
 RETURN NEW;
END;
$$ LANGUAGE plpgsql;
CREATE TRIGGER trg_dissolved_team_keys AFTER UPDATE OF deleted_at ON teams FOR EACH ROW EXECUTE FUNCTION deactivate_dissolved_team_keys();
