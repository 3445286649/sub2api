package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

const TeamKeyPrefix = "stk_"
const teamStoragePrefix = "team-key-sha256:00000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000:"

func teamStoredCredential(key string) string {
	sum := sha256.Sum256([]byte(key))
	return teamStoragePrefix + hex.EncodeToString(sum[:])
}

func (s *APIKeyService) CreateTeamAPIKey(ctx context.Context, teamID, userID int64, req CreateAPIKeyRequest) (*APIKey, error) {
	enabled, err := s.teamSettings.IsTeamsEnabled(ctx)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, ErrTeamsDisabled
	}
	if req.CustomKey != nil {
		return nil, ErrTeamInvalidInput
	}
	team, err := s.teamRepo.GetTeamByID(ctx, teamID)
	if err != nil {
		return nil, err
	}
	member, err := s.teamRepo.GetMember(ctx, teamID, userID)
	if err != nil {
		return nil, err
	}
	if team.Status != TeamStatusActive || member.Status != TeamMemberStatusActive {
		return nil, ErrTeamForbidden
	}
	if member.Role == TeamRoleMember && !team.AllowMemberKeyCreation {
		return nil, ErrTeamForbidden
	}
	if req.GroupID == nil || len(req.GroupIDs) > 1 || (len(req.GroupIDs) == 1 && req.GroupIDs[0] != *req.GroupID) {
		return nil, teamInvalidInput("team keys require one standard group")
	}
	group, err := s.groupRepo.GetByID(ctx, *req.GroupID)
	if err != nil {
		return nil, err
	}
	if group.IsSubscriptionType() {
		return nil, teamInvalidInput("team keys do not support subscription groups")
	}
	req.teamID = &teamID
	// Existing validation and creation limits remain in force.
	random, err := generateTeamRandomHex(32)
	if err != nil {
		return nil, err
	}
	credential := TeamKeyPrefix + random
	req.CustomKey = &credential
	return s.Create(ctx, userID, req)
}

// Team keys deliberately bypass personal L1/L2 snapshots. Membership, status and
// quotas come from PostgreSQL on every authentication, including Redis outages.
func (s *APIKeyService) getTeamKeyForAuth(ctx context.Context, key string) (*APIKey, error) {
	if len(key) != len(TeamKeyPrefix)+64 {
		return nil, ErrAPIKeyNotFound
	}
	if _, err := hex.DecodeString(strings.TrimPrefix(key, TeamKeyPrefix)); err != nil {
		return nil, ErrAPIKeyNotFound
	}
	apiKey, err := s.lookupAPIKeyForAuth(ctx, teamStoredCredential(key))
	if err != nil {
		return nil, err
	}
	if apiKey.TeamID == nil || s.teamRepo == nil {
		return nil, ErrAPIKeyNotFound
	}
	team, err := s.teamRepo.GetTeamByID(ctx, *apiKey.TeamID)
	if err != nil {
		if errors.Is(err, ErrTeamNotFound) {
			return nil, ErrAPIKeyNotFound
		}
		return nil, err
	}
	member, err := s.teamRepo.GetMember(ctx, team.ID, apiKey.UserID)
	if err != nil {
		if errors.Is(err, ErrTeamNotMember) {
			return nil, ErrAPIKeyNotFound
		}
		return nil, err
	}
	if team.Status != TeamStatusActive || member.Status != TeamMemberStatusActive {
		return nil, ErrAPIKeyNotFound
	}
	apiKey.Key = key
	s.compileAPIKeyIPRules(apiKey)
	return apiKey, nil
}

func (s *APIKeyService) SetTeamDependencies(repo TeamRepository, settings *SettingService) {
	s.teamRepo = repo
	s.teamSettings = settings
}

func (s *APIKeyService) GetTeamWalletForKey(ctx context.Context, key *APIKey) (*float64, error) {
	if key == nil || key.TeamID == nil || s.teamRepo == nil {
		return nil, ErrTeamNotFound
	}
	team, err := s.teamRepo.GetTeamByID(ctx, *key.TeamID)
	if err != nil {
		return nil, err
	}
	member, err := s.teamRepo.GetMember(ctx, team.ID, key.UserID)
	if err != nil {
		return nil, err
	}
	if member.Status != TeamMemberStatusActive {
		return nil, ErrTeamNotMember
	}
	if member.Role == TeamRoleMember {
		return nil, nil
	}
	return &team.Balance, nil
}
