package repositories

import (
	"reply/internal/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (r *organizationRepository) LockManagedTenant(db *gorm.DB, id int64) (models.Organization, error) {
	var tenant models.Organization
	err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND managed_tenant = ?", id, true).Take(&tenant).Error
	return tenant, err
}

func (r *organizationRepository) LockTenantKnowledgeBases(db *gorm.DB, id int64) ([]models.KnowledgeBase, error) {
	var bases []models.KnowledgeBase
	err := ForOrganization(db, id).Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("id", "pending_version_id").Find(&bases).Error
	return bases, err
}

func (r *organizationRepository) DeleteTenantData(db *gorm.DB, id int64, bases []models.KnowledgeBase) ([]int64, error) {
	if id <= 0 {
		return nil, gorm.ErrMissingWhereClause
	}
	var versions []int64
	for _, base := range bases {
		ids, err := KnowledgeVersionRepository.DeleteHistory(db, base.ID)
		if err != nil {
			return nil, err
		}
		versions = append(versions, ids...)
	}

	children := []struct {
		parent     any
		foreignKey string
		records    []any
	}{
		{&models.AIWorkflowRun{}, "workflow_run_id", []any{&models.AIWorkflowNodeRun{}}},
		{&models.AgentRun{}, "agent_run_id", []any{&models.AgentRunQualityFeedback{}, &models.AgentToolCall{}, &models.AgentStep{}}},
		{&models.Conversation{}, "conversation_id", []any{
			&models.AgentToolInvocation{}, &models.ConversationInterrupt{}, &models.ChannelMessageOutbox{},
			&models.WxWorkKFMessageRef{}, &models.WxWorkKFConversation{}, &models.ConversationTag{},
			&models.ConversationEventLog{}, &models.ConversationAssignment{}, &models.ConversationParticipant{},
			&models.ConversationReadState{}, &models.Message{},
		}},
		{&models.Channel{}, "channel_id", []any{&models.CustomerChatEntry{}}},
		{&models.Customer{}, "customer_id", []any{&models.CustomerIdentity{}, &models.CustomerContact{}}},
		{&models.Ticket{}, "ticket_id", []any{&models.TicketTag{}, &models.TicketProgress{}}},
		{&models.AIAgent{}, "ai_agent_id", []any{&models.AIAgentWorkflowBinding{}}},
		{&models.AIAgent{}, "agent_id", []any{&models.AgentRevision{}}},
		{&models.AIWorkflow{}, "workflow_id", []any{&models.AIWorkflowVersion{}}},
		{&models.KnowledgeRetrieveLog{}, "retrieve_log_id", []any{&models.KnowledgeRetrieveHit{}, &models.KnowledgeFeedback{}}},
		{&models.KnowledgeBase{}, "knowledge_base_id", []any{
			&models.KnowledgeChunkTerm{}, &models.KnowledgeChunk{}, &models.KnowledgeDocument{},
			&models.KnowledgeFAQ{}, &models.KnowledgeDirectory{},
		}},
	}
	for _, group := range children {
		for _, record := range group.records {
			if err := ForOrganizationChild(db, id, group.parent, group.foreignKey).Unscoped().Delete(record).Error; err != nil {
				return nil, err
			}
		}
	}

	for _, record := range []any{
		&models.AgentTeamSchedule{}, &models.AgentProfile{}, &models.AgentTeam{},
		&models.Notification{}, &models.TicketView{}, &models.Ticket{}, &models.Tag{},
		&models.Conversation{}, &models.Customer{}, &models.Company{}, &models.Channel{},
		&models.AgentRun{}, &models.AIWorkflowRun{}, &models.AIWorkflow{}, &models.AIAgent{},
		&models.KnowledgeRetrieveLog{}, &models.KnowledgeBase{}, &models.AIConfig{}, &models.OrganizationMember{},
	} {
		if err := ForOrganization(db, id).Unscoped().Delete(record).Error; err != nil {
			return nil, err
		}
	}
	if err := db.Model(&models.User{}).Where("active_org_id = ?", id).UpdateColumn("active_org_id", 0).Error; err != nil {
		return nil, err
	}
	return versions, r.Delete(db, id)
}
