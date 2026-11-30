package runtime

import (
	"encoding/json"

	"reply/internal/ai/workflow/dsl"
	"reply/internal/pkg/enums"
	"reply/internal/pkg/errorsx"
	svc "reply/internal/services"
)

type resolvedWorkflow struct {
	Definition dsl.Definition
	WorkflowID int64
	VersionID  int64
}

func resolveWorkflowVersion(organizationID, workflowVersionID int64) (resolvedWorkflow, error) {
	if workflowVersionID <= 0 {
		return resolvedWorkflow{}, errorsx.InvalidParam("workflow version is required")
	}
	version := svc.AIWorkflowService.ForOrganization(organizationID).GetVersion(workflowVersionID)
	if version == nil || version.Status != enums.StatusOk {
		return resolvedWorkflow{}, errorsx.InvalidParam("workflow version does not exist")
	}
	var def dsl.Definition
	if err := json.Unmarshal([]byte(version.Definition), &def); err != nil {
		return resolvedWorkflow{}, errorsx.InvalidParam("workflow definition is invalid")
	}
	return resolvedWorkflow{
		Definition: def,
		WorkflowID: version.WorkflowID,
		VersionID:  version.ID,
	}, nil
}
