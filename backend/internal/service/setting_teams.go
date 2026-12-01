package service

import "context"

const SettingKeyTeamsEnabled = "teams_enabled"

func (s *SettingService) IsTeamsEnabled(ctx context.Context) (bool, error) {
	if s == nil || s.settingRepo == nil {
		return false, nil
	}
	values, err := s.settingRepo.GetMultiple(ctx, []string{SettingKeyTeamsEnabled})
	if err != nil {
		return false, err
	}
	return values[SettingKeyTeamsEnabled] == "true", nil
}

func (s *SettingService) SetTeamsEnabled(ctx context.Context, enabled bool) error {
	value := "false"
	if enabled {
		value = "true"
	}
	return s.settingRepo.Set(ctx, SettingKeyTeamsEnabled, value)
}

// Read the security setting without converting database failures to false.
func (s *SettingService) TeamStepUpEnabled(ctx context.Context) (bool, error) {
	if s == nil || s.settingRepo == nil {
		return false, ErrServiceUnavailable
	}
	values, err := s.settingRepo.GetMultiple(ctx, []string{SettingKeyStepUpEnabled})
	if err != nil {
		return false, err
	}
	return values[SettingKeyStepUpEnabled] == "true", nil
}
