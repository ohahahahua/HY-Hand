package user

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hy-hand/backend/internal/database/models"
)

const SkillTokenPrefix = "hy_skill_"

func skillDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (s *Service) CreateSkillToken(ctx context.Context, userID, name string, days int) (models.SkillToken, string, error) {
	if _, err := s.activeSkillOwner(ctx, userID); err != nil {
		return models.SkillToken{}, "", err
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return models.SkillToken{}, "", err
	}
	value := SkillTokenPrefix + base64.RawURLEncoding.EncodeToString(random)
	now := time.Now().UTC()
	record := models.SkillToken{ID: uuid.NewString(), UserID: userID, Name: name,
		Digest: skillDigest(value), CreatedAt: now, ExpiresAt: now.AddDate(0, 0, days)}
	if err := s.db.WithContext(ctx).Create(&record).Error; err != nil {
		return models.SkillToken{}, "", err
	}
	return record, value, nil
}

func (s *Service) ListSkillTokens(ctx context.Context, userID string) ([]models.SkillToken, error) {
	records := make([]models.SkillToken, 0)
	err := s.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at DESC").Find(&records).Error
	return records, err
}

func (s *Service) RevokeSkillToken(ctx context.Context, userID, id string) (bool, error) {
	result := s.db.WithContext(ctx).Model(&models.SkillToken{}).
		Where("user_id = ? AND id = ? AND revoked_at IS NULL", userID, id).
		Update("revoked_at", time.Now().UTC())
	return result.RowsAffected == 1, result.Error
}

func (s *Service) AuthenticateSkillToken(ctx context.Context, value string) (*models.User, error) {
	if !strings.HasPrefix(value, SkillTokenPrefix) || len(value) != len(SkillTokenPrefix)+43 {
		return nil, errors.New("invalid skill token")
	}
	var record models.SkillToken
	err := s.db.WithContext(ctx).
		Where("digest = ? AND revoked_at IS NULL AND expires_at > ?", skillDigest(value), time.Now().UTC()).
		First(&record).Error
	if err != nil {
		return nil, err
	}
	return s.activeSkillOwner(ctx, record.UserID)
}

func (s *Service) activeSkillOwner(ctx context.Context, userID string) (*models.User, error) {
	var owner models.User
	err := s.db.WithContext(ctx).Where("id = ? AND status = ? AND role = ?", userID, models.UserStatusActive, models.RoleAdmin).
		First(&owner).Error
	return &owner, err
}
