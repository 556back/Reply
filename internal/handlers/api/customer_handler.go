package api

import (
	"reply/internal/pkg/dto/response"
	"reply/internal/pkg/httpx"
	"reply/internal/services"

	"github.com/gin-gonic/gin"
)

func CustomerPostSession_exchange(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	channel := services.ChannelService.GetEnabledChannel(ctx)
	if channel == nil {
		httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "error.e0209"))
		return
	}
	if code := ctx.GetHeader("X-Reply-Entry-Code"); code != "" {
		result, err := services.CustomerSessionService.ExchangeChatEntry(channel, code)
		if err != nil {
			httpx.WriteJSON(ctx, err)
		} else {
			httpx.WriteJSON(ctx, result)
		}
		return
	}
	externalUser, err := services.ChannelService.ResolveCustomerIdentity(ctx, channel)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	resp, err := services.CustomerSessionService.Exchange(channel, *externalUser)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, resp)
}

func CustomerPostChat_entry(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	channel := services.ChannelService.GetEnabledChannel(ctx)
	if channel == nil {
		httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "error.e0209"))
		return
	}
	externalUser, err := services.ChannelService.ResolveCustomerIdentity(ctx, channel)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	code, err := services.CustomerSessionService.IssueChatEntry(channel, *externalUser)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, response.CustomerChatEntryResponse{EntryCode: code})
}
