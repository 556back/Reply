package services

import (
	"context"

	"reply/internal/models"
)

var RunAIReplyJob func(context.Context, models.Conversation, models.Message) error
