package request

type CreateChannelRequest struct {
	ChannelType           string `json:"channelType"`
	AIAgentID             int64  `json:"aiAgentId"`
	AIAgentRolloutPercent int    `json:"aiAgentRolloutPercent"`
	Name                  string `json:"name"`
	ConfigJSON            string `json:"configJson"`
	Status                int    `json:"status"`
	Remark                string `json:"remark"`
}

type UpdateChannelRequest struct {
	ID int64 `json:"id"`
	CreateChannelRequest
}

type UpdateChannelStatusRequest struct {
	ID     int64 `json:"id"`
	Status int   `json:"status"`
}

type RollbackChannelAIAgentRolloutRequest struct {
	ID int64 `json:"id"`
}

type DeleteChannelRequest struct {
	ID int64 `json:"id"`
}

type TestWebChannelRequest struct {
	ID             int64  `json:"id"`
	UserToken      string `json:"userToken"`
	AgentProfileID int64  `json:"agentProfileId,omitempty"`
}

type ResetChannelUserTokenSecretRequest struct {
	ID             int64 `json:"id"`
	RevokePrevious bool  `json:"revokePrevious,omitempty"`
}

type ChannelMessageOutboxActionRequest struct {
	ID     int64  `json:"id"`
	Action string `json:"action,omitempty"`
}
