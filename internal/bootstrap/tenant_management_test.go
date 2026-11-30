package bootstrap

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"reply/internal/models"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto/response"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"

	"golang.org/x/crypto/bcrypt"
)

func TestTenantLoginAndPlatformManagement(t *testing.T) {
	db, server := newTenantTestServer(t)
	create := func(value any) {
		t.Helper()
		if err := db.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	organizations := []models.Organization{
		{Code: constants.DefaultTenantCode, Name: "Default", ManagedTenant: true},
		{Code: "second-tenant", Name: "同名租户", ManagedTenant: true},
		{Code: "third-tenant", Name: "同名租户", ManagedTenant: true},
		{Code: "disabled-tenant", Name: "Disabled", ManagedTenant: true, Status: enums.StatusDisabled},
		{Code: "external-organization", Name: "External"},
	}
	create(&organizations)
	primary, target, other, disabled, external := organizations[0], organizations[1], organizations[2], organizations[3], organizations[4]
	password := "integration-test-password"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	staff := models.User{Username: "staff", Password: string(hash), UserType: enums.UserTypeEmployee}
	admin := models.User{Username: "platform", Password: string(hash), UserType: enums.UserTypeEmployee}
	create(&staff)
	create(&admin)
	platformRole := models.Role{Code: constants.RoleCodeSuperAdmin, IsSystem: true}
	create(&platformRole)
	create(&models.UserRole{UserID: admin.ID, RoleID: platformRole.ID})
	for _, id := range []int64{primary.ID, target.ID, disabled.ID} {
		create(&models.OrganizationMember{OrganizationID: id, UserID: staff.ID, Role: constants.RoleCodeAdmin})
	}

	type result struct {
		Success   bool            `json:"success"`
		ErrorCode int             `json:"errorCode"`
		Data      json.RawMessage `json:"data"`
	}
	call := func(method, path, token string, tenantID int64, payload string) result {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if tenantID > 0 {
			req.Header.Set(constants.TenantHeader, strconv.FormatInt(tenantID, 10))
		}
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		var got result
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("%s %s returned status %d: %v", method, path, rec.Code, err)
		}
		return got
	}
	login := func(username, secret, tenantName string) result {
		return call(http.MethodPost, "/api/auth/login", "", 0,
			fmt.Sprintf(`{"username":%q,"password":%q,"tenantName":%q}`, username, secret, tenantName))
	}
	decode := func(got result, dest any) {
		t.Helper()
		if err := json.Unmarshal(got.Data, dest); !got.Success || err != nil {
			t.Fatalf("unexpected API result code %d, parse error %v", got.ErrorCode, err)
		}
	}
	for _, selection := range []string{other.Code, disabled.Name, external.Name} {
		if got := login(staff.Username, password, selection); got.Success || got.ErrorCode != errorsx.CodeAuthForbidden {
			t.Fatalf("inaccessible tenant %q was accepted: code %d", selection, got.ErrorCode)
		}
	}
	if got := login(staff.Username, "wrong", target.Name); got.ErrorCode != errorsx.CodeAuthInvalidAccount {
		t.Fatalf("tenant selection was checked before credentials: code %d", got.ErrorCode)
	}
	if got := login(admin.Username, password, target.Name); got.ErrorCode != errorsx.CodeInvalidParam {
		t.Fatalf("duplicate accessible names should require a code: got %d", got.ErrorCode)
	}
	var sessions int64
	if err := db.Model(&models.LoginSession{}).Count(&sessions).Error; err != nil || sessions != 0 {
		t.Fatalf("failed login created a session: count=%d, err=%v", sessions, err)
	}

	var staffSession, platformSession response.LoginResponse
	decode(login(staff.Username, password, "  "+target.Name+"  "), &staffSession)
	decode(login(admin.Username, password, primary.Name), &platformSession)
	if staffSession.OrganizationID != target.ID || platformSession.OrganizationID != primary.ID {
		t.Fatal("password login did not return the requested tenant")
	}
	const orgPath = "/api/dashboard/organization"
	var list response.UserOrganizationListResponse
	decode(call(http.MethodGet, orgPath+"/my_list", staffSession.AccessToken, 0, ""), &list)
	if list.CurrentOrganizationID != target.ID || len(list.Organizations) != 2 || list.CanManageTenants {
		t.Fatalf("unexpected staff tenant list: %+v", list)
	}
	decode(call(http.MethodGet, orgPath+"/my_list", platformSession.AccessToken, 0, ""), &list)
	if list.CurrentOrganizationID != primary.ID || len(list.Organizations) != 3 || !list.CanManageTenants {
		t.Fatalf("unexpected platform tenant list: %+v", list)
	}
	edit := call(http.MethodPost, orgPath+"/member/save", platformSession.AccessToken, target.ID,
		`{"username":"staff","role":"cs_team_leader"}`)
	if !edit.Success {
		t.Fatalf("platform administrator could not edit another tenant's member: %d", edit.ErrorCode)
	}
	for _, tenant := range []models.Organization{target, primary} {
		var scope response.TenantContextResponse
		decode(call(http.MethodGet, orgPath+"/context", staffSession.AccessToken, tenant.ID, ""), &scope)
		want := constants.RoleCodeAdmin
		if tenant.ID == target.ID {
			want = constants.RoleCodeCsTeamLeader
		}
		if scope.Organization.Role != want {
			t.Fatalf("tenant %d role = %q, want %q", tenant.ID, scope.Organization.Role, want)
		}
	}
	var selected response.OrganizationResponse
	decode(call(http.MethodPost, orgPath+"/switch", platformSession.AccessToken, primary.ID,
		fmt.Sprintf(`{"organizationId":%d}`, target.ID)), &selected)
	if selected.Role != constants.RoleCodeSuperAdmin {
		t.Fatalf("switching changed platform administrator role to %q", selected.Role)
	}
	for _, path := range []string{"/role/list_all", "/user/list_all", "/permission/list", "/dashboard/overview"} {
		if got := call(http.MethodGet, "/api/dashboard"+path, platformSession.AccessToken, target.ID, ""); !got.Success {
			t.Fatalf("platform route %s returned %d in another tenant", path, got.ErrorCode)
		}
	}

	deleteTenant := func(token string, id int64) result {
		return call(http.MethodPost, orgPath+"/delete", token, target.ID, fmt.Sprintf(`{"id":%d}`, id))
	}
	if deleteTenant(staffSession.AccessToken, target.ID).ErrorCode != errorsx.CodeAuthForbidden ||
		deleteTenant(platformSession.AccessToken, primary.ID).Success ||
		deleteTenant(platformSession.AccessToken, external.ID).Success {
		t.Fatal("tenant deletion escaped its authorization or scope")
	}

	targetTeam := models.AgentTeam{OrganizationID: target.ID, Name: "Target team"}
	otherTeam := models.AgentTeam{OrganizationID: other.ID, Name: "Other team"}
	create(&targetTeam)
	create(&otherTeam)
	base := models.KnowledgeBase{OrganizationID: target.ID, Name: "Target knowledge"}
	create(&base)
	version := models.KnowledgeVersion{KnowledgeBaseID: base.ID, Version: 1}
	create(&version)
	legacyDoc := models.KnowledgeDocument{KnowledgeBaseID: base.ID, Title: "Target draft"}
	snapshotDoc := models.KnowledgeDocument{KnowledgeBaseID: -version.ID, Title: "Target snapshot"}
	create(&legacyDoc)
	create(&snapshotDoc)
	now := time.Now()
	conversation := models.Conversation{OrganizationID: target.ID, LastMessageAt: now, LastActiveAt: now}
	create(&conversation)
	message := models.Message{ConversationID: conversation.ID, Content: "Tenant message"}
	create(&message)

	// Fail late in the SQL cascade. The disabled catalog entry must support retry
	// while the earlier data deletions roll back.
	if err := db.Exec(`CREATE TRIGGER deny_tenant_delete BEFORE DELETE ON t_organization FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'test rollback'`).Error; err != nil {
		t.Fatal(err)
	}
	if got := deleteTenant(platformSession.AccessToken, target.ID); got.Success {
		t.Fatal("deletion should fail when the transaction cannot delete the tenant")
	}
	var pending models.Organization
	if err := db.First(&pending, target.ID).Error; err != nil || !pending.DeletionPending || pending.Status != enums.StatusDisabled {
		t.Fatalf("failed deletion did not leave a disabled, retryable entry: err=%v", err)
	}
	if err := db.First(&models.KnowledgeDocument{}, snapshotDoc.ID).Error; err != nil {
		t.Fatalf("SQL cascade was not rolled back: %v", err)
	}
	if got := call(http.MethodPost, orgPath+"/update", platformSession.AccessToken, 0,
		fmt.Sprintf(`{"id":%d,"name":%q,"status":0}`, target.ID, target.Name)); got.Success {
		t.Fatal("a tenant pending deletion could be re-enabled")
	}
	if err := db.Exec("DROP TRIGGER deny_tenant_delete").Error; err != nil {
		t.Fatal(err)
	}
	if got := deleteTenant(platformSession.AccessToken, target.ID); !got.Success {
		t.Fatalf("deletion failed with code %d", got.ErrorCode)
	}
	for _, row := range []struct {
		model any
		id    int64
	}{
		{&models.Organization{}, target.ID}, {&models.AgentTeam{}, targetTeam.ID},
		{&models.KnowledgeBase{}, base.ID}, {&models.KnowledgeVersion{}, version.ID},
		{&models.KnowledgeDocument{}, legacyDoc.ID}, {&models.KnowledgeDocument{}, snapshotDoc.ID},
		{&models.Conversation{}, conversation.ID}, {&models.Message{}, message.ID},
	} {
		var count int64
		if err := db.Unscoped().Model(row.model).Where("id = ?", row.id).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("tenant record %T retained: count=%d err=%v", row.model, count, err)
		}
	}
	if err := db.First(&models.AgentTeam{}, otherTeam.ID).Error; err != nil {
		t.Fatalf("unrelated tenant team was deleted: %v", err)
	}
	if err := db.First(&staff, staff.ID).Error; err != nil || staff.ActiveOrgID != 0 {
		t.Fatalf("shared user or preference cleanup is incorrect: activeOrgID=%d, err=%v", staff.ActiveOrgID, err)
	}
	if got := call(http.MethodGet, orgPath+"/context", platformSession.AccessToken, target.ID, ""); got.Success {
		t.Fatal("deleted tenant still grants access")
	}
}
