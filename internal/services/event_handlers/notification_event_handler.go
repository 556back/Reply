package event_handlers

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"reply/internal/events"
	"reply/internal/pkg/dto/request"
	"reply/internal/pkg/eventbus"
	"reply/internal/pkg/i18nx"
	"reply/internal/services"

	"github.com/mlogclub/simple/common/strs"
)

func init() {
	eventbus.
		Register[events.TicketAssignedEvent]().
		Subscribe(handleTicketAssignedInAppNotification)
	eventbus.
		Register[events.ConversationAssignedEvent]().
		Subscribe(handleConversationAssignedInAppNotification)
}

func handleTicketAssignedInAppNotification(ctx context.Context, event events.TicketAssignedEvent) error {
	if event.TicketID <= 0 || event.ToUserID <= 0 {
		return nil
	}
	ticket := services.TicketService.Get(event.TicketID)
	if ticket == nil {
		return nil
	}
	content := i18nx.Getf(i18nx.DefaultLocale, "notification.ticketAssigned.line", strs.DefaultIfBlank(ticket.TicketNo, fmt.Sprintf("#%d", ticket.ID)))
	if title := strings.TrimSpace(ticket.Title); title != "" {
		content = content + "\n" + title
	}
	if reason := strings.TrimSpace(event.Reason); reason != "" {
		content = content + "\n" + i18nx.Getf(i18nx.DefaultLocale, "notification.ticketAssigned.reason", reason)
	}
	actionURL := fmt.Sprintf("/dashboard/tickets?ticketId=%d", ticket.ID)
	if ticket.OrganizationID != 0 {
		actionURL = fmt.Sprintf("/workbench/tickets?ticketId=%d&tenant=%d", ticket.ID, ticket.OrganizationID)
	}
	_, err := services.NotificationService.ForOrganization(ticket.OrganizationID).CreateAndPush(request.CreateNotificationRequest{
		RecipientUserID:  event.ToUserID,
		Title:            i18nx.Get("notification.ticketAssigned.title"),
		Content:          content,
		NotificationType: "ticket_assigned",
		BizType:          "ticket",
		BizID:            ticket.ID,
		ActionURL:        actionURL,
	})
	if err != nil {
		slog.Error("create ticket assigned in-app notification failed", "error", err, "ticketId", event.TicketID, "toUserId", event.ToUserID)
	}
	return nil
}

func handleConversationAssignedInAppNotification(ctx context.Context, event events.ConversationAssignedEvent) error {
	if event.ConversationID <= 0 || event.ToUserID <= 0 {
		return nil
	}
	conversation := services.ConversationService.Get(event.ConversationID)
	if conversation == nil {
		return nil
	}
	content := i18nx.Getf(i18nx.DefaultLocale, "notification.conversationAssigned.line", conversation.ID)
	if summary := strings.TrimSpace(services.ConversationService.BuildConversationSummary(conversation)); summary != "" {
		content = content + "\n" + summary
	}
	if reason := strings.TrimSpace(event.Reason); reason != "" {
		reasonKey := "notification.conversationAssigned.reason"
		if strings.TrimSpace(event.AssignType) == events.ConversationAssignTypeTransfer {
			reasonKey = "notification.conversationTransferred.reason"
		}
		content = content + "\n" + i18nx.Getf(i18nx.DefaultLocale, reasonKey, reason)
	}
	actionURL := fmt.Sprintf("/dashboard/conversations?conversationId=%d", conversation.ID)
	if conversation.OrganizationID != 0 {
		actionURL = fmt.Sprintf("/workbench?conversationId=%d&tenant=%d", conversation.ID, conversation.OrganizationID)
	}
	_, err := services.NotificationService.ForOrganization(conversation.OrganizationID).CreateAndPush(request.CreateNotificationRequest{
		RecipientUserID:  event.ToUserID,
		Title:            conversationAssignedNotifyTitle(event.AssignType),
		Content:          content,
		NotificationType: "conversation_assigned",
		BizType:          "conversation",
		BizID:            conversation.ID,
		ActionURL:        actionURL,
	})
	if err != nil {
		slog.Error("create conversation assigned in-app notification failed", "error", err, "conversationId", event.ConversationID, "toUserId", event.ToUserID)
	}
	return nil
}
