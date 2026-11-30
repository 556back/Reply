package openidentity

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"reply/internal/pkg/config"
	"reply/internal/pkg/enums"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestBusinessUserTokenRequiresMatchingAudience(t *testing.T) {
	current := config.GetCurrent()
	next := config.Config{CustomerSession: config.CustomerSessionConfig{Secret: "test-only-support-key"}}
	config.SetCurrent(&next)
	t.Cleanup(func() { config.SetCurrent(current) })
	const channelSecret = "test-only-business-key"

	for _, tc := range []struct {
		name     string
		key      string
		audience string
		typ      string
		required bool
		source   enums.ExternalSource
	}{
		{name: "business user", key: channelSecret, audience: "business-a", required: true, source: enums.ExternalSourceExternal},
		{name: "wrong audience", key: channelSecret, audience: "business-b", required: true},
		{name: "missing audience", key: channelSecret, required: true},
		{name: "incorrect signature", key: "other-test-key", audience: "business-a", required: true},
		{name: "guest rejected", required: true},
		{name: "support login rejected", key: next.CustomerSession.Secret, typ: SupportUserTokenType, required: true},
		{name: "legacy token", key: channelSecret, source: enums.ExternalSourceExternal},
		{name: "legacy guest", source: enums.ExternalSourceGuest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			ctx.Request = httptest.NewRequest(http.MethodPost, "/", nil)
			ctx.Request.Header.Set("X-External-Id", "browser-visitor")
			if tc.key != "" {
				claims := jwt.MapClaims{"userId": "42", "name": "Test User", "exp": time.Now().Add(time.Minute).Unix()}
				if tc.audience != "" {
					claims["aud"] = tc.audience
				}
				if tc.typ != "" {
					claims["typ"] = tc.typ
				}
				token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(tc.key))
				if err != nil {
					t.Fatal(err)
				}
				ctx.Request.Header.Set("Authorization", "Bearer "+token)
			}
			user, err := GetExternalUser(ctx, channelSecret, "business-a", tc.required)
			if tc.source == "" {
				if err == nil {
					t.Fatal("expected authentication to be rejected")
				}
			} else if err != nil || user.ExternalSource != tc.source {
				t.Fatalf("unexpected result: source should be %q (err=%v)", tc.source, err)
			}
		})
	}
}

func TestChannelSigningKeyRotation(t *testing.T) {
	activeUntil := time.Now().Add(time.Minute)
	expired := time.Now().Add(-time.Second)
	keys := ChannelTokenKeys{Secret: "active-fixture", KeyID: "new", PreviousSecret: "previous-fixture", PreviousKeyID: "old", PreviousExpiresAt: &activeUntil}
	for _, test := range []struct {
		kid, secret     string
		previousExpires *time.Time
		want            bool
	}{
		{"new", keys.Secret, &expired, true},
		{"old", keys.PreviousSecret, &activeUntil, true},
		{"", keys.PreviousSecret, &activeUntil, true},
		{"old", keys.PreviousSecret, &expired, false},
		{"new", keys.PreviousSecret, &activeUntil, false},
		{"unknown", keys.Secret, &activeUntil, false},
	} {
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"userId": "fixture-customer", "name": "Fixture", "aud": "fixture-web", "exp": activeUntil.Unix(),
		})
		if test.kid != "" {
			token.Header["kid"] = test.kid
		}
		signed, err := token.SignedString([]byte(test.secret))
		if err != nil {
			t.Fatal(err)
		}
		keys.PreviousExpiresAt = test.previousExpires
		_, err = VerifyChannelUserTokenWithKeys(signed, keys, "fixture-web", true)
		if (err == nil) != test.want {
			t.Fatalf("kid %q passed=%t, want %t", test.kid, err == nil, test.want)
		}
	}
}
