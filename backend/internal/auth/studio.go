package auth

import (
	"errors"

	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
)

// StudioSession is only used by the private single-user launcher. Never promote
// an existing account or attach the studio to a multi-user installation.
func (s *Service) StudioSession(owner string) (*AuthSessionResult, error) {
	if err := ValidateUsername(owner); err != nil {
		return nil, err
	}
	s.registrationMu.Lock()
	defer s.registrationMu.Unlock()
	n, err := s.repo.UserCount()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		user := &model.User{ID: kernel.NewID(), Username: owner, DisplayName: "Ahab", Role: model.UserRoleAdmin, Status: model.UserStatusActive}
		if err := s.repo.CreateRegisteredUser(user); err != nil {
			return nil, err
		}
	} else if n != 1 {
		return nil, errors.New("single-user studio requires a dedicated database")
	}
	user, err := s.repo.UserByUsername(owner)
	if err != nil {
		return nil, err
	}
	if user.Role != model.UserRoleAdmin || user.Status != model.UserStatusActive {
		return nil, errors.New("studio owner is not an active administrator")
	}
	return s.createAuthSession(user, NewLoginLog("studio", "instance", LoginContext{}))
}
