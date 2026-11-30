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
	"reply/internal/pkg/config"
	"reply/internal/pkg/constants"
	"reply/internal/pkg/dto/response"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	"reply/internal/pkg/openidentity"
	"reply/internal/repositories"
	"reply/internal/services"

	"reply/internal/testdb"

	"github.com/mlogclub/simple/sqls"
	"gorm.io/gorm"
)

func newTenantTestServer(t *testing.T) (*gorm.DB, http.Handler) {
	t.Helper()
	previousDB, previousConfig := sqls.DB(), config.GetCurrent()
	db, err := InitDB(config.DBConfig{Type: "mysql", DSN: testdb.DSN(t)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if connection, err := db.DB(); err == nil {
			_ = connection.Close()
		}
		sqls.SetDB(previousDB)
		config.SetCurrent(previousConfig)
	})
	if err := db.AutoMigrate(models.Models...); err != nil {
		t.Fatal(err)
	}
	setTestServerConfig(config.ServerConfig{})
	server, err := NewServer()
	if err != nil {
		t.Fatal(err)
	}
	return db, server
}

func TestTenantRoutesUseMembershipFromEachRequest(t *testing.T) {
	db, server := newTenantTestServer(t)
	user := models.User{Username: "multi-tenant-staff", UserType: enums.UserTypeEmployee}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	orgs := []models.Organization{
		{Code: constants.DefaultTenantCode, Name: "Default tenant", ManagedTenant: true},
		{Code: "second-tenant", Name: "Second tenant", ManagedTenant: true},
		{Code: "external-tenant", Name: "External organization"},
	}
	if err := db.Create(&orgs).Error; err != nil {
		t.Fatal(err)
	}
	members := []models.OrganizationMember{
		{OrganizationID: orgs[0].ID, UserID: user.ID, Role: constants.RoleCodeAdmin},
		{OrganizationID: orgs[1].ID, UserID: user.ID, Role: constants.RoleCodeCsUser},
		{OrganizationID: orgs[2].ID, UserID: user.ID, Role: constants.RoleCodeAdmin},
	}
	if err := db.Create(&members).Error; err != nil {
		t.Fatal(err)
	}
	session := models.LoginSession{UserID: user.ID, Token: "tenant-test-session", ExpiredAt: time.Now().Add(time.Hour)}
	if err := db.Create(&session).Error; err != nil {
		t.Fatal(err)
	}

	type result struct {
		Success   bool            `json:"success"`
		ErrorCode int             `json:"errorCode"`
		Data      json.RawMessage `json:"data"`
	}
	call := func(method, path string, orgID int64, body string) result {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+session.Token)
		request.Header.Set("Content-Type", "application/json")
		if orgID > 0 {
			request.Header.Set(constants.TenantHeader, strconv.FormatInt(orgID, 10))
		}
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, request)
		var response result
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("%s %s: %v (status %d)", method, path, err, recorder.Code)
		}
		return response
	}

	get := func(path string, tenantID int64) result { return call(http.MethodGet, path, tenantID, "") }
	const organizationPath = "/api/dashboard/organization"
	for _, index := range []int{0, 1, 0} {
		context := get(organizationPath+"/context", orgs[index].ID)
		var data response.TenantContextResponse
		if err := json.Unmarshal(context.Data, &data); !context.Success || err != nil || data.Organization.Role != members[index].Role {
			t.Fatalf("tenant %d: got %+v, err=%v", index, data, err)
		}
	}
	if catalog := get(organizationPath+"/my_list", 0); !catalog.Success {
		t.Fatal("active memberships were not returned")
	} else {
		var list response.UserOrganizationListResponse
		if err := json.Unmarshal(catalog.Data, &list); err != nil || len(list.Organizations) != 2 || list.CanManageTenants {
			t.Fatalf("unexpected tenant list: %+v, err=%v", list, err)
		}
	}
	for _, route := range []struct {
		path string
		id   int64
	}{
		{organizationPath + "/context", orgs[2].ID},
		{organizationPath + "/list", orgs[0].ID},
		{organizationPath + "/member/list", orgs[1].ID},
		{"/api/dashboard/knowledge-base/list_all", orgs[1].ID},
		{"/api/dashboard/user/list_all", orgs[0].ID},
	} {
		if got := get(route.path, route.id); got.Success || got.ErrorCode != errorsx.CodeAuthForbidden {
			t.Fatalf("%s must reject tenant %d, got code %d", route.path, route.id, got.ErrorCode)
		}
	}
	if got := get("/api/dashboard/knowledge-base/list_all", orgs[0].ID); !got.Success {
		t.Fatalf("default-tenant administrator got error %d", got.ErrorCode)
	}
	if switched := call(http.MethodPost, organizationPath+"/switch", orgs[0].ID, `{"organizationId":`+strconv.FormatInt(orgs[1].ID, 10)+`}`); !switched.Success {
		t.Fatalf("remember second tenant failed with code %d", switched.ErrorCode)
	}
	if kept := get(organizationPath+"/member/list", orgs[0].ID); !kept.Success {
		t.Fatal("remembering the second tenant changed access in the first tab")
	}
	if invalidRole := call(http.MethodPost, organizationPath+"/member/save", orgs[0].ID, `{"username":"multi-tenant-staff","role":"super_admin"}`); invalidRole.Success {
		t.Fatal("tenant administrator granted platform privileges")
	}
	if err := db.Model(&members[1]).Update("role", constants.RoleCodeAdmin).Error; err != nil {
		t.Fatal(err)
	}
	const teamPath = "/api/dashboard/agent-team"
	const profilePath = "/api/dashboard/agent"
	const schedulePath = "/api/dashboard/agent-team-schedule"
	post := func(path string, tenantID int64, body string) result {
		return call(http.MethodPost, path, tenantID, body)
	}
	t.Run("knowledge stays in the selected tenant", func(t *testing.T) {
		const basePath = "/api/dashboard/knowledge-base"
		const docsPath = "/api/dashboard/knowledge-document"
		const faqPath = "/api/dashboard/knowledge-faq"
		const directoryPath = "/api/dashboard/knowledge-directory"
		const retrievePath = "/api/dashboard/knowledge-retrieve"
		const logsPath = "/api/dashboard/knowledge-retrieve-log"
		bases := make([]response.KnowledgeBaseResponse, 2)
		docs := make([]models.KnowledgeDocument, 2)
		faqs := make([]models.KnowledgeFAQ, 2)
		logs := make([]models.KnowledgeRetrieveLog, 2)
		for i := range bases {
			created := post(basePath+"/create", orgs[i].ID, `{"name":"Shared title","knowledgeType":"faq","answerMode":1}`)
			if err := json.Unmarshal(created.Data, &bases[i]); !created.Success || err != nil {
				t.Fatalf("tenant %d could not create a knowledge base: code %d, %v", i, created.ErrorCode, err)
			}
			docs[i] = models.KnowledgeDocument{KnowledgeBaseID: bases[i].ID, Title: "Tenant document", Content: "Private document"}
			faqs[i] = models.KnowledgeFAQ{KnowledgeBaseID: bases[i].ID, Question: "Tenant question", Answer: "Private answer"}
			orgID := orgs[i].ID
			if i == 0 {
				orgID = 0
			}
			logs[i] = models.KnowledgeRetrieveLog{OrganizationID: orgID, KnowledgeBaseID: bases[i].ID, Question: "Private retrieval"}
			for _, item := range []any{&docs[i], &faqs[i], &logs[i]} {
				if err := db.Create(item).Error; err != nil {
					t.Fatal(err)
				}
			}
		}
		for i, base := range bases {
			ownID, otherID := orgs[i].ID, orgs[1-i].ID
			listed := get(basePath+"/list_all", ownID)
			var list []response.KnowledgeBaseResponse
			if err := json.Unmarshal(listed.Data, &list); !listed.Success || err != nil || len(list) != 1 || list[0].ID != base.ID {
				t.Fatalf("tenant %d knowledge list: %+v, %v", i, list, err)
			}
			listed = get(docsPath+"/list", ownID)
			var documents struct {
				Results []response.KnowledgeDocumentListResponse
			}
			if err := json.Unmarshal(listed.Data, &documents); !listed.Success || err != nil || len(documents.Results) != 1 || documents.Results[0].ID != docs[i].ID {
				t.Fatalf("tenant %d document list: %+v, %v", i, documents, err)
			}
			for _, path := range []string{
				fmt.Sprintf("%s/%d", basePath, base.ID),
				fmt.Sprintf("%s/versions?id=%d", basePath, base.ID),
				fmt.Sprintf("%s/%d", docsPath, docs[i].ID),
				fmt.Sprintf("%s/%d", faqPath, faqs[i].ID),
				fmt.Sprintf("%s/export?knowledgeBaseId=%d", faqPath, base.ID),
				fmt.Sprintf("%s/list_all?knowledgeBaseId=%d", directoryPath, base.ID),
				fmt.Sprintf("%s/%d", logsPath, logs[i].ID),
			} {
				if got := get(path, otherID); got.Success {
					t.Fatalf("another tenant can access %s", path)
				}
			}
			for _, action := range []struct{ path, body string }{
				{basePath + "/update_sort", fmt.Sprintf("[%d,%d]", bases[1-i].ID, base.ID)},
				{basePath + "/publish", fmt.Sprintf(`{"id":%d}`, base.ID)},
				{docsPath + "/batch_delete", fmt.Sprintf(`{"ids":[%d,%d]}`, docs[1-i].ID, docs[i].ID)},
				{faqPath + "/create", fmt.Sprintf(`{"knowledgeBaseId":%d,"question":"Foreign question","answer":"Foreign answer"}`, base.ID)},
				{retrievePath + "/debug/search", fmt.Sprintf(`{"knowledgeBaseIds":[%d,%d],"question":"Tenant question"}`, bases[1-i].ID, base.ID)},
			} {
				if got := post(action.path, otherID, action.body); got.Success {
					t.Fatalf("another tenant can perform %s", action.path)
				}
			}
		}
		if got := post(basePath+"/publish", orgs[1].ID, fmt.Sprintf(`{"id":%d}`, bases[1].ID)); !got.Success {
			t.Fatalf("tenant administrator cannot publish its own knowledge base: code %d", got.ErrorCode)
		}
		if err := db.Model(&members[1]).Update("role", constants.RoleCodeCsTeamLeader).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := db.Model(&members[1]).Update("role", constants.RoleCodeAdmin).Error; err != nil {
				t.Error(err)
			}
		})
		if got := post(basePath+"/update_sort", orgs[1].ID, fmt.Sprintf("[%d]", bases[1].ID)); got.Success || got.ErrorCode != errorsx.CodeAuthForbidden {
			t.Fatalf("team leader changed the knowledge base sort order: code %d", got.ErrorCode)
		}
	})
	t.Run("AI resources and Web channels follow the selected tenant", func(t *testing.T) {
		const agentPath = "/api/dashboard/ai-agent"
		const configPath = "/api/dashboard/ai-config"
		const workflowPath = "/api/dashboard/ai-workflow"
		const runPath = "/api/dashboard/agent-run"
		const channelPath = "/api/dashboard/channel"
		organizationIDs := []int64{0, orgs[1].ID}
		configs := make([]models.AIConfig, 2)
		workflows := make([]response.AIWorkflowResponse, 2)
		versions := make([]response.AIWorkflowVersionResponse, 2)
		agents := make([]response.AIAgentResponse, 2)
		channels := make([]response.ChannelResponse, 2)
		runs := make([]models.AgentRun, 2)
		agentBody := func(name string, configID, versionID int64) string {
			return fmt.Sprintf(`{"name":%q,"aiConfigId":%d,"serviceMode":1,"handoffMode":1,"workflowBindings":[{"workflowVersionId":%d,"enabled":true}]}`,
				name, configID, versionID)
		}
		channelBody := func(agentID int64) string {
			return fmt.Sprintf(`{"name":"Tenant channel","channelType":"web","aiAgentId":%d,"configJson":"{}","status":0}`, agentID)
		}
		for i, organizationID := range organizationIDs {
			selected := orgs[i].ID
			configs[i] = models.AIConfig{OrganizationID: organizationID, Name: "Tenant model", ModelType: enums.AIModelTypeLLM, BaseURL: "https://model.invalid/v1"}
			if err := db.Create(&configs[i]).Error; err != nil {
				t.Fatal(err)
			}
			definition := get(workflowPath+"/default-definition", selected)
			workflow := post(workflowPath+"/create", selected, fmt.Sprintf(`{"name":"Tenant workflow","definition":%s}`, definition.Data))
			if err := json.Unmarshal(workflow.Data, &workflows[i]); !workflow.Success || err != nil {
				t.Fatalf("tenant %d create workflow: code %d, %v", i, workflow.ErrorCode, err)
			}
			version := post(workflowPath+"/publish", selected, fmt.Sprintf(`{"workflowId":%d,"definition":%s}`, workflows[i].ID, definition.Data))
			if err := json.Unmarshal(version.Data, &versions[i]); !version.Success || err != nil {
				t.Fatalf("tenant %d publish workflow: code %d, %v", i, version.ErrorCode, err)
			}
			agent := post(agentPath+"/create", selected, agentBody("Tenant agent", configs[i].ID, versions[i].ID))
			if err := json.Unmarshal(agent.Data, &agents[i]); !agent.Success || err != nil || agents[i].AIConfigName != configs[i].Name {
				t.Fatalf("tenant %d create agent: code %d, %v", i, agent.ErrorCode, err)
			}
			if got := post(agentPath+"/publish", selected, fmt.Sprintf(`{"id":%d}`, agents[i].ID)); !got.Success {
				t.Fatalf("tenant %d publish agent: code %d", i, got.ErrorCode)
			}
			channel := post(channelPath+"/create", selected, channelBody(agents[i].ID))
			if err := json.Unmarshal(channel.Data, &channels[i]); !channel.Success || err != nil || channels[i].AIAgentName != agents[i].Name {
				t.Fatalf("tenant %d create channel: code %d, %v", i, channel.ErrorCode, err)
			}
			runs[i] = models.AgentRun{OrganizationID: organizationID, AIAgentID: agents[i].ID, Status: "completed", StartedAt: time.Now()}
			if err := db.Create(&runs[i]).Error; err != nil {
				t.Fatal(err)
			}
		}
		for i := range agents {
			other := orgs[1-i].ID
			for _, url := range []string{
				fmt.Sprintf("%s/%d", configPath, configs[i].ID),
				fmt.Sprintf("%s/%d", agentPath, agents[i].ID),
				fmt.Sprintf("%s/%d/revision/list", agentPath, agents[i].ID),
				fmt.Sprintf("%s/version/%d", workflowPath, versions[i].ID),
				fmt.Sprintf("%s/%d", channelPath, channels[i].ID),
				fmt.Sprintf("%s/%d", runPath, runs[i].ID),
			} {
				if got := get(url, other); got.Success {
					t.Fatalf("foreign tenant can read %s", url)
				}
			}
			if got := post(agentPath+"/create", other, agentBody("Foreign config", configs[i].ID, versions[1-i].ID)); got.Success {
				t.Fatal("agent accepted a model owned by another tenant")
			}
			if got := post(agentPath+"/create", other, agentBody("Foreign workflow", configs[1-i].ID, versions[i].ID)); got.Success {
				t.Fatal("agent accepted a workflow owned by another tenant")
			}
			if got := post(channelPath+"/create", other, channelBody(agents[i].ID)); got.Success {
				t.Fatal("channel accepted an agent owned by another tenant")
			}
		}
		selected := orgs[1].ID
		platformNode := fmt.Sprintf(`{"workflowId":%d,"definition":{"nodes":[{"id":"loop","type":"loop","blocks":[{"id":"request","type":"http"}]}]}}`, workflows[1].ID)
		if got := post(workflowPath+"/publish", selected, platformNode); got.ErrorCode != errorsx.CodeAuthForbidden {
			t.Fatal("tenant could publish an integration node inside a workflow block")
		}
		if got := post(configPath+"/update_status", selected, fmt.Sprintf(`{"id":%d,"status":1}`, configs[1].ID)); got.ErrorCode != errorsx.CodeAuthForbidden {
			t.Fatal("tenant administrator can change platform-managed model endpoints")
		}
		if got := get(fmt.Sprintf("%s/%d", configPath, configs[1].ID), selected); !got.Success || strings.Contains(string(got.Data), "model.invalid") {
			t.Fatal("tenant model endpoint was exposed to a tenant administrator")
		}
		if channels[1].Status != enums.StatusOk || !get("/api/channel/config?channelId="+channels[1].ChannelID, 0).Success {
			t.Fatal("the enabled tenant Web entry point is unavailable")
		}
		if got := post(channelPath+"/update_status", selected, fmt.Sprintf(`{"id":%d,"status":1}`, channels[1].ID)); !got.Success {
			t.Fatal("tenant administrator could not disable its channel")
		}
		if got := get("/api/channel/config?channelId="+channels[1].ChannelID, 0); got.Success {
			t.Fatal("a disabled tenant Web channel remained public")
		}
	})
	t.Run("default workspace excludes another tenant's records", func(t *testing.T) {
		now := time.Now()
		conversation := models.Conversation{OrganizationID: orgs[1].ID, Status: enums.IMConversationStatusPending, LastMessageAt: now, LastActiveAt: now}
		ticket := models.Ticket{OrganizationID: orgs[1].ID, TicketNo: "SCOPE-FIXTURE", Title: "Foreign ticket"}
		for _, item := range []any{&conversation, &ticket} {
			if err := db.Create(item).Error; err != nil {
				t.Fatal(err)
			}
		}
		for _, path := range []string{
			fmt.Sprintf("/api/dashboard/conversation/%d", conversation.ID),
			fmt.Sprintf("/api/dashboard/ticket/%d", ticket.ID),
		} {
			if got := get(path, orgs[0].ID); got.Success {
				t.Fatalf("default tenant can read %s", path)
			}
		}
		for _, path := range []string{"/api/dashboard/conversation/list", "/api/dashboard/ticket/list"} {
			got := get(path, orgs[0].ID)
			var page struct{ Results []json.RawMessage }
			if err := json.Unmarshal(got.Data, &page); !got.Success || err != nil || len(page.Results) != 0 {
				t.Fatalf("default tenant list %s returned foreign records: code %d, %v", path, got.ErrorCode, err)
			}
		}
	})
	teams := make([]response.AgentTeamResponse, 2)
	profiles := make([]response.AgentProfileResponse, 2)
	schedules := make([]response.AgentTeamScheduleResponse, 2)
	day := time.Now().AddDate(0, 0, 1).Format(time.DateOnly)
	profileData := func(teamID int64, avatar string) string {
		return fmt.Sprintf(`"teamId":%d,"userId":%d,"agentCode":"001","displayName":"Support agent","avatar":%q,"autoAssignEnabled":true`, teamID, user.ID, avatar)
	}
	scheduleData := func(teamID int64) string {
		return fmt.Sprintf(`"teamId":%d,"startAt":"%s 09:00:00","endAt":"%s 11:00:00"`, teamID, day, day)
	}
	for i := range teams {
		orgID := orgs[i].ID
		created := post(teamPath+"/create", orgID, fmt.Sprintf(`{"name":"Support team","leaderUserId":%d}`, user.ID))
		if err := json.Unmarshal(created.Data, &teams[i]); !created.Success || err != nil || !teams[i].CanManage {
			t.Fatalf("tenant %d could not create its support team: code %d, %v", i, created.ErrorCode, err)
		}
		created = post(profilePath+"/create", orgID, "{"+profileData(teams[i].ID, "")+"}")
		if err := json.Unmarshal(created.Data, &profiles[i]); !created.Success || err != nil || profiles[i].TeamName != teams[i].Name {
			t.Fatalf("tenant %d could not create a scoped support profile: code %d, %v", i, created.ErrorCode, err)
		}
		created = post(schedulePath+"/create", orgID, "{"+scheduleData(teams[i].ID)+"}")
		if err := json.Unmarshal(created.Data, &schedules[i]); !created.Success || err != nil || schedules[i].TeamName != teams[i].Name {
			t.Fatalf("tenant %d could not schedule its team: code %d, %v", i, created.ErrorCode, err)
		}
	}
	for i, team := range teams {
		ownID, otherID := orgs[i].ID, orgs[1-i].ID
		listed := get(teamPath+"/list", ownID)
		var scope []response.AgentTeamResponse
		if err := json.Unmarshal(listed.Data, &scope); !listed.Success || err != nil || len(scope) != 1 || scope[0].ID != team.ID {
			t.Fatalf("tenant %d team list is unscoped: %+v, %v", i, scope, err)
		}
		for _, asset := range []struct {
			path string
			id   int64
		}{
			{teamPath, team.ID}, {profilePath, profiles[i].ID}, {schedulePath, schedules[i].ID},
		} {
			if got := get(asset.path+"/"+strconv.FormatInt(asset.id, 10), otherID); got.Success {
				t.Fatalf("another tenant can read %s %d", asset.path, asset.id)
			}
			if removed := post(asset.path+"/delete", otherID, fmt.Sprintf(`{"id":%d}`, asset.id)); removed.Success {
				t.Fatalf("another tenant can delete %s %d", asset.path, asset.id)
			}
		}
		if changed := post(profilePath+"/update", ownID, fmt.Sprintf(`{"id":%d,%s}`, profiles[i].ID, profileData(teams[1-i].ID, ""))); changed.Success {
			t.Fatal("profile moved to another tenant's team")
		}
		if changed := post(schedulePath+"/update", ownID, fmt.Sprintf(`{"id":%d,%s}`, schedules[i].ID, scheduleData(teams[1-i].ID))); changed.Success {
			t.Fatal("schedule moved to another tenant's team")
		}
	}
	if candidates := services.AgentProfileService.GetDispatchAgents([]int64{teams[0].ID, teams[1].ID}); len(candidates) != 1 || candidates[0].ID != profiles[0].ID {
		t.Fatalf("default dispatch matched profiles outside the default tenant: %d results", len(candidates))
	}
	if got := post(schedulePath+"/batch_preview", orgs[1].ID, fmt.Sprintf(`{"teamIds":[%d,%d],"startDate":"%s","endDate":"%s","weekdays":[1,2,3,4,5,6,7],"startTime":"12:00","endTime":"13:00"}`, teams[0].ID, teams[1].ID, day, day)); got.Success {
		t.Fatal("batch preview accepted teams from another tenant")
	}
	shiftData := func(index int, allowOverlap bool) string {
		return fmt.Sprintf(`{%s,"agentProfileId":%d,"allowCrossTenantOverlap":%t}`, scheduleData(teams[index].ID), profiles[index].ID, allowOverlap)
	}
	firstShift := post(schedulePath+"/create", orgs[0].ID, shiftData(0, false))
	var personal response.AgentTeamScheduleResponse
	if err := json.Unmarshal(firstShift.Data, &personal); !firstShift.Success || err != nil || personal.AgentProfileID != profiles[0].ID || personal.AgentName == "" {
		t.Fatalf("expected a personal shift during team hours: code %d, %v", firstShift.ErrorCode, err)
	}
	if duplicate := post(schedulePath+"/create", orgs[0].ID, shiftData(0, true)); duplicate.Success || duplicate.ErrorCode != errorsx.CodeInvalidParam {
		t.Fatalf("same-tenant overlap was accepted or treated as external: code %d", duplicate.ErrorCode)
	}
	if overlap := post(schedulePath+"/create", orgs[1].ID, shiftData(1, false)); overlap.Success || overlap.ErrorCode != 2315 {
		t.Fatalf("cross-tenant overlap should require confirmation: code %d", overlap.ErrorCode)
	}
	if override := post(schedulePath+"/create", orgs[1].ID, shiftData(1, true)); !override.Success {
		t.Fatalf("explicitly confirmed overlap failed: code %d", override.ErrorCode)
	}
	start, err := time.ParseInLocation(time.DateTime, day+" 09:00:00", time.Local)
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range []struct {
		now  time.Time
		want bool
	}{
		{start.Add(-time.Minute), false}, {start, true}, {start.Add(2 * time.Hour), false},
	} {
		ids := []int64{profiles[0].ID, profiles[1].ID}
		availability, err := repositories.PersonalScheduleAvailability(db, 0, ids, time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.Local), slot.now)
		if active, found := availability[profiles[0].ID]; err != nil || !found || active != slot.want || len(availability) != 1 {
			t.Fatalf("default dispatch sees the wrong schedule at %v: %+v, %v", slot.now, availability, err)
		}
	}
	if err := db.Model(&members[1]).Update("role", constants.RoleCodeCsTeamLeader).Error; err != nil {
		t.Fatal(err)
	}
	if saved := post(profilePath+"/update", orgs[1].ID, fmt.Sprintf(`{"id":%d,%s}`, profiles[1].ID, profileData(teams[1].ID, ""))); !saved.Success {
		t.Fatalf("team leader could not update an employee in their assigned team: %d", saved.ErrorCode)
	}
	if err := db.Model(&models.AgentTeam{}).Where("id = ?", teams[1].ID).Update("leader_user_id", 0).Error; err != nil {
		t.Fatal(err)
	}
	if saved := post(profilePath+"/update", orgs[1].ID, fmt.Sprintf(`{"id":%d,%s}`, profiles[1].ID, profileData(teams[1].ID, ""))); saved.Success {
		t.Fatal("team leader updated an employee outside the teams they lead")
	}
	if err := db.Model(&members[1]).Update("role", constants.RoleCodeAdmin).Error; err != nil {
		t.Fatal(err)
	}
	t.Run("shared staff can receive in both tenants without sharing conversation data", func(t *testing.T) {
		now := time.Now()
		dataScopes := []int64{0, orgs[1].ID}
		conversations := make([]*models.Conversation, 2)
		channels := make([]models.Channel, 2)
		visitors := make([]openidentity.ExternalUser, 2)
		for i, scope := range dataScopes {
			if err := db.Model(&models.AgentProfile{}).Where("id = ?", profiles[i].ID).Updates(map[string]any{
				"max_concurrent_count": 1, "receive_offline_message": true,
			}).Error; err != nil {
				t.Fatal(err)
			}
			shift := models.AgentTeamSchedule{OrganizationID: scope, TeamID: teams[i].ID, StartAt: now.Add(-time.Minute), EndAt: now.Add(time.Hour)}
			agent := models.AIAgent{OrganizationID: scope, Name: "Reception agent", ServiceMode: enums.IMConversationServiceModeAIFirst, TeamIDs: strconv.FormatInt(teams[i].ID, 10)}
			for _, item := range []any{&shift, &agent} {
				if err := db.Create(item).Error; err != nil {
					t.Fatal(err)
				}
			}
			channels[i] = models.Channel{OrganizationID: scope, ChannelType: enums.ChannelTypeWeb, ChannelID: fmt.Sprintf("reception-fixture-%d", i), AIAgentID: agent.ID}
			if err := db.Create(&channels[i]).Error; err != nil {
				t.Fatal(err)
			}
			visitors[i] = openidentity.ExternalUser{ChannelID: channels[i].ID, ExternalID: "same-external-id", ExternalSource: enums.ExternalSourceGuest}
			conversation, err := services.ConversationService.CreateForChannel(visitors[i], &channels[i])
			if err != nil || conversation.OrganizationID != scope {
				t.Fatalf("tenant %d created the wrong conversation: %+v, %v", i, conversation, err)
			}
			conversations[i] = conversation
		}
		if conversations[0].CustomerID == conversations[1].CustomerID {
			t.Fatal("tenants shared a customer identity with the same external ID")
		}
		type handoffResult struct {
			index  int
			status enums.IMConversationStatus
			err    error
		}
		results := make(chan handoffResult, len(conversations))
		start := make(chan struct{})
		for i, conversation := range conversations {
			go func() {
				<-start
				status, err := services.ConversationHumanDispatchService.HandoffByCustomer(conversation.ID, channels[i].ID, visitors[i])
				results <- handoffResult{i, status, err}
			}()
		}
		close(start)
		pending, active := -1, 0
		for range conversations {
			result := <-results
			if result.err != nil {
				t.Fatal(result.err)
			}
			switch result.status {
			case enums.IMConversationStatusPending:
				pending = result.index
			case enums.IMConversationStatusActive:
				active++
			}
		}
		if active != 1 || pending < 0 {
			t.Fatalf("shared automatic capacity assigned %d conversations", active)
		}
		body := fmt.Sprintf(`{"conversationId":%d}`, conversations[pending].ID)
		if post("/api/dashboard/conversation/claim", orgs[1-pending].ID, body).Success ||
			!post("/api/dashboard/conversation/claim", orgs[pending].ID, body).Success {
			t.Fatal("the pending conversation could not be claimed within its own tenant")
		}
		for i, conversation := range conversations {
			body := fmt.Sprintf(`{"conversationId":%d,"clientMsgId":"reception-test","messageType":"html","content":"<p>Reply</p>"}`, conversation.ID)
			if post("/api/dashboard/conversation/send_message", orgs[1-i].ID, body).Success {
				t.Fatal("the same login could reply from the wrong tenant")
			}
			got := post("/api/dashboard/conversation/send_message", orgs[i].ID, body)
			var message response.MessageResponse
			if err := json.Unmarshal(got.Data, &message); !got.Success || err != nil || (i == 1 && message.MessageType != enums.IMMessageTypeText) {
				t.Fatalf("tenant %d could not reply: code %d, %v", i, got.ErrorCode, err)
			}
			if services.ConversationService.IsCustomerConversationOwner(conversation, visitors[1-i]) {
				t.Fatal("a visitor could access a conversation in the other tenant")
			}
		}
		t.Run("tickets and customer records stay in the selected tenant", func(t *testing.T) {
			const customerPath = "/api/dashboard/customer"
			const contactPath = "/api/dashboard/customer-contact"
			const companyPath = "/api/dashboard/company"
			const tagPath = "/api/dashboard/tag"
			const ticketPath = "/api/dashboard/ticket"
			orgID, otherOrg := orgs[1].ID, orgs[0].ID
			decode := func(got result, target any) {
				t.Helper()
				if err := json.Unmarshal(got.Data, target); !got.Success || err != nil {
					t.Fatalf("unexpected response: code %d data %s error %v", got.ErrorCode, got.Data, err)
				}
			}
			var company, otherCompany response.CompanyResponse
			decode(post(companyPath+"/create", orgID, `{"name":"Same company"}`), &company)
			decode(post(companyPath+"/create", otherOrg, `{"name":"Same company"}`), &otherCompany)
			if got := post(customerPath+"/create", orgID, fmt.Sprintf(`{"name":"Foreign company","companyId":%d}`, otherCompany.ID)); got.Success {
				t.Fatal("customer was linked to a foreign company")
			}
			customerID := conversations[1].CustomerID
			var customer response.CustomerResponse
			decode(post(customerPath+"/save_profile", orgID, fmt.Sprintf(`{"id":%d,"name":"Tenant visitor","companyId":%d,"contacts":[{"contactType":"email","contactValue":"tenant-record@example.test","isPrimary":true}]}`, customerID, company.ID)), &customer)
			if customer.ID != customerID || customer.Company == nil || customer.Company.ID != company.ID {
				t.Fatalf("customer profile was not saved: %+v", customer)
			}
			for _, path := range []string{fmt.Sprintf("%s/%d", customerPath, customerID), fmt.Sprintf("%s/%d", companyPath, company.ID)} {
				if got := get(path, otherOrg); len(got.Data) != 0 && string(got.Data) != "null" {
					t.Fatalf("foreign record returned by %s: %s", path, got.Data)
				}
			}
			var contacts []response.CustomerContactResponse
			contactListPath := fmt.Sprintf("%s/list?customerId=%d", contactPath, customerID)
			decode(get(contactListPath, orgID), &contacts)
			if len(contacts) != 1 || contacts[0].ContactValue != "tenant-record@example.test" {
				t.Fatalf("unexpected customer contacts: %+v", contacts)
			}
			if post(contactPath+"/delete", otherOrg, fmt.Sprintf(`{"id":%d}`, contacts[0].ID)).Success {
				t.Fatal("contact was deleted from the wrong tenant")
			}
			decode(get(contactListPath, otherOrg), &contacts)
			if len(contacts) != 0 {
				t.Fatal("another tenant could view contact details")
			}
			for _, id := range []int64{orgID, otherOrg} {
				var page struct{ Results []response.CustomerResponse }
				decode(post(customerPath+"/list", id, `{"keyword":"tenant-record@example.test"}`), &page)
				if (len(page.Results) == 1) != (id == orgID) {
					t.Fatalf("unexpected customer search results in tenant %d: %+v", id, page.Results)
				}
			}
			var ticketTag, otherTag response.TagResponse
			decode(post(tagPath+"/create", orgID, `{"name":"Support follow-up"}`), &ticketTag)
			decode(post(tagPath+"/create", otherOrg, `{"name":"Support follow-up"}`), &otherTag)
			if post(tagPath+"/update_sort", otherOrg, fmt.Sprintf(`[%d]`, ticketTag.ID)).Success {
				t.Fatal("another tenant reordered the tag")
			}
			conversationID := conversations[1].ID
			addTag := "/api/dashboard/conversation/add_tag"
			if post(addTag, orgID, fmt.Sprintf(`{"conversationId":%d,"tagId":%d}`, conversationID, otherTag.ID)).Success ||
				!post(addTag, orgID, fmt.Sprintf(`{"conversationId":%d,"tagId":%d}`, conversationID, ticketTag.ID)).Success {
				t.Fatal("conversation tag assignment did not respect tenant scope")
			}
			var tagged struct {
				Results []response.ConversationResponse
			}
			decode(get(fmt.Sprintf("/api/dashboard/conversation/list?tagId=%d", ticketTag.ID), orgID), &tagged)
			if len(tagged.Results) != 1 || len(tagged.Results[0].Tags) != 1 || tagged.Results[0].Tags[0].ID != ticketTag.ID {
				t.Fatalf("saved conversation tag missing from results: %+v", tagged.Results)
			}
			body := func(tagID int64) string {
				return fmt.Sprintf(`{"conversationId":%d,"title":"Tenant case","description":"Follow up","tagIds":[%d],"currentAssigneeId":%d}`, conversationID, tagID, user.ID)
			}
			if post(ticketPath+"/create_from_conversation", otherOrg, body(ticketTag.ID)).Success ||
				post(ticketPath+"/create_from_conversation", orgID, body(otherTag.ID)).Success ||
				post(ticketPath+"/create", otherOrg, fmt.Sprintf(`{"title":"Wrong customer","description":"Check scope","customerId":%d}`, customerID)).Success {
				t.Fatal("ticket accepted a foreign conversation, tag or customer")
			}
			if err := db.Model(&members[1]).Update("role", constants.RoleCodeCsUser).Error; err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := db.Model(&members[1]).Update("role", constants.RoleCodeAdmin).Error; err != nil {
					t.Error(err)
				}
			})
			if post(tagPath+"/update_sort", orgID, fmt.Sprintf(`[%d]`, ticketTag.ID)).Success || post(companyPath+"/create", orgID, `{"name":"Forbidden company"}`).Success {
				t.Fatal("a support agent changed administrative data")
			}
			var ticket response.TicketResponse
			decode(post(ticketPath+"/create_from_conversation", orgID, body(ticketTag.ID)), &ticket)
			var detail response.TicketDetailResponse
			decode(get(fmt.Sprintf("%s/%d", ticketPath, ticket.ID), orgID), &detail)
			if detail.Ticket.Customer == nil || detail.Ticket.Customer.ID != customerID || len(detail.Ticket.Tags) != 1 || detail.Ticket.Tags[0].ID != ticketTag.ID {
				t.Fatalf("unexpected ticket relationships: %+v", detail.Ticket)
			}
			for _, id := range []int64{orgID, otherOrg} {
				var page struct{ Results []response.TicketResponse }
				decode(get(ticketPath+"/list?keyword=Follow+up", id), &page)
				if (len(page.Results) == 1) != (id == orgID) {
					t.Fatalf("unexpected ticket search results in tenant %d: %+v", id, page.Results)
				}
			}
			var progresses []response.TicketProgressResponse
			progressPath := fmt.Sprintf("%s/progress/list?ticketId=%d", ticketPath, ticket.ID)
			decode(get(progressPath, orgID), &progresses)
			if len(progresses) != 1 || get(progressPath, otherOrg).Success {
				t.Fatal("ticket progress did not follow ticket scope")
			}
			var summary response.TicketSummaryResponse
			decode(get(ticketPath+"/summary", orgID), &summary)
			if summary.Mine != 1 {
				t.Fatalf("tenant personal ticket count = %d", summary.Mine)
			}
			decode(get(ticketPath+"/summary", otherOrg), &summary)
			if summary.Mine != 0 {
				t.Fatal("another tenant's ticket was counted as mine")
			}
			var view response.TicketViewResponse
			decode(post(ticketPath+"/save_view", orgID, `{"name":"My follow-ups","filters":{"mine":true}}`), &view)
			if post(ticketPath+"/delete_view", otherOrg, fmt.Sprintf(`{"id":%d}`, view.ID)).Success {
				t.Fatal("the same user deleted their saved view from a different tenant")
			}
			var views []response.TicketViewResponse
			decode(get(ticketPath+"/view_list", otherOrg), &views)
			if len(views) != 0 {
				t.Fatal("the same user saw their saved view in a different tenant")
			}
		})
	})
	if removed := post(organizationPath+"/member/remove", orgs[1].ID, fmt.Sprintf(`{"userId":%d}`, user.ID)); !removed.Success {
		t.Fatalf("could not revoke the second tenant membership: code %d", removed.ErrorCode)
	}
	if primary := services.AgentProfileService.Get(profiles[0].ID); primary == nil || primary.Status != enums.StatusOk || !primary.AutoAssignEnabled {
		t.Fatal("removing a tenant membership disabled the user's other profile")
	}
	if revoked := services.AgentProfileService.ForOrganization(orgs[1].ID).Get(profiles[1].ID); revoked == nil || revoked.Status != enums.StatusDisabled {
		t.Fatal("removing a tenant membership did not disable that tenant's profile")
	}
	if revoked := get(organizationPath+"/context", orgs[1].ID); revoked.Success || revoked.ErrorCode != errorsx.CodeAuthForbidden {
		t.Fatal("disabled membership still grants access")
	}
}
