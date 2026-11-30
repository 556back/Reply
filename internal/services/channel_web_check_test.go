package services

import (
	"errors"
	"testing"
	"time"

	"reply/internal/models"
	"reply/internal/pkg/config"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"

	"github.com/golang-jwt/jwt/v5"
)

func TestWebChannelCheckUsesSavedConfigWithoutCreatingCustomers(t *testing.T) {
	db := setupMessageWelcomeTestDB(t)
	originalConfig := config.GetCurrent()
	config.SetCurrent(&config.Config{CustomerSession: config.CustomerSessionConfig{Secret: "test-customer-session"}})
	t.Cleanup(func() { config.SetCurrent(originalConfig) })

	agent := createWelcomeTestAIAgent(t, db, "")
	channel := models.Channel{
		ChannelID:   "business-a",
		ChannelType: enums.ChannelTypeWeb,
		AIAgentID:   agent.ID,
		Status:      enums.StatusOk,
	}
	if err := db.Create(&channel).Error; err != nil {
		t.Fatal(err)
	}
	if err := ChannelService.TestWebChannel(channel.ID, ""); err != nil {
		t.Fatalf("anonymous check: %v", err)
	}
	if err := db.Model(&channel).Update("config_json", `{"requireUserToken":true,"userTokenSecret":"test-web-channel"}`).Error; err != nil {
		t.Fatal(err)
	}

	sign := func(audience string) string {
		t.Helper()
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"userId": "test-user",
			"name":   "Test user",
			"aud":    audience,
			"exp":    time.Now().Add(time.Minute).Unix(),
		}).SignedString([]byte("test-web-channel"))
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	if err := ChannelService.TestWebChannel(channel.ID, sign(channel.ChannelID)); err != nil {
		t.Fatalf("signed check: %v", err)
	}
	for _, tc := range []struct {
		token string
		key   string
	}{
		{token: "", key: "error.e0263"},
		{token: sign("business-b"), key: "error.e0265"},
	} {
		err := ChannelService.TestWebChannel(channel.ID, tc.token)
		var localized *errorsx.I18nError
		if !errors.As(err, &localized) || localized.Code != errorsx.CodeInvalidParam || localized.Key != tc.key {
			t.Fatalf("expected localized parameter error %s, got %v", tc.key, err)
		}
	}

	if err := db.Model(&channel).Update("status", enums.StatusDisabled).Error; err != nil {
		t.Fatal(err)
	}
	if err := ChannelService.TestWebChannel(channel.ID, sign(channel.ChannelID)); err == nil {
		t.Fatal("disabled channel passed the check")
	}
	var customerCount int64
	if err := db.Model(&models.Customer{}).Count(&customerCount).Error; err != nil || customerCount != 0 {
		t.Fatalf("expected no customer records, count=%d err=%v", customerCount, err)
	}
}
