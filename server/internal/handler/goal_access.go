package handler

import (
	"errors"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/projectaccess"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// A goal inherits the restrictions of every ancestor. Cycle goals commonly
// have no project of their own and live beneath a project-bound product goal.
type goalAccess struct {
	projects projectaccess.Hidden
	goals    []pgtype.UUID
}

func (h *Handler) goalAccess(w http.ResponseWriter, r *http.Request, ws pgtype.UUID) (goalAccess, bool) {
	hidden, ok := h.requestHiddenProjects(w, r, uuidToString(ws))
	if !ok {
		return goalAccess{}, false
	}
	access := goalAccess{projects: hidden, goals: []pgtype.UUID{}}
	rows, err := h.DB.Query(r.Context(), `WITH RECURSIVE hidden_goal(id) AS (
 SELECT g.id FROM goal g LEFT JOIN project p ON p.id=g.project_id AND p.workspace_id=g.workspace_id
 WHERE g.workspace_id=$1 AND g.project_id IS NOT NULL
 AND (p.id IS NULL OR g.project_id=ANY($2::uuid[]))
 UNION
 SELECT g.id FROM goal g JOIN hidden_goal parent ON parent.id=g.parent_goal_id WHERE g.workspace_id=$1
 ) SELECT id FROM hidden_goal`, ws, hidden.IDs())
	if err == nil {
		access.goals, err = pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID])
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to resolve goal access")
		return goalAccess{}, false
	}
	return access, true
}
func (a goalAccess) visible(id pgtype.UUID) bool { return !slices.Contains(a.goals, id) }
func (a goalAccess) response(g db.Goal) GoalResponse {
	resp := goalToResponse(g)
	if !a.visible(g.PrevGoalID) {
		resp.PrevGoalID = nil
	}
	return resp
}
func (h *Handler) proposalVisible(r *http.Request, ws pgtype.UUID, p db.MilestoneProposal) (bool, error) {
	if p.SourceIssueID.Valid {
		hidden, err := h.issueInHiddenProject(r, uuidToString(ws), p.SourceIssueID)
		if err != nil || hidden {
			return false, err
		}
	}
	if p.SourceTaskID.Valid {
		hidden, err := h.taskInHiddenProject(r, ws, p.SourceTaskID)
		if err != nil || hidden {
			return false, err
		}
	}
	return true, nil
}
func (h *Handler) writeVisibleProposals(w http.ResponseWriter, r *http.Request, ws pgtype.UUID, proposals []db.MilestoneProposal) {
	out := make([]map[string]any, 0, len(proposals))
	for _, p := range proposals {
		visible, err := h.proposalVisible(r, ws, p)
		if err != nil {
			writeError(w, 500, "failed to resolve proposal access")
			return
		}
		if visible {
			out = append(out, proposalToResponse(p))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"proposals": out, "total": len(out)})
}
func (h *Handler) requireProposalSourceTask(w http.ResponseWriter, r *http.Request, ws, id pgtype.UUID) bool {
	task, err := h.Queries.GetAgentTaskInWorkspace(r.Context(), db.GetAgentTaskInWorkspaceParams{ID: id, WorkspaceID: ws})
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "task not found")
		return false
	}
	if err != nil {
		writeError(w, 500, "failed to resolve task")
		return false
	}
	return h.requireTaskVisible(w, r, uuidToString(ws), task, 404, "task not found")
}

// A release can carry a private issue's mirrored PR into a shared milestone.
// The release's notes and repository metadata follow that PR's visibility.
func (h *Handler) releaseVisible(r *http.Request, ws pgtype.UUID, id pgtype.UUID, source string) (bool, error) {
	if !id.Valid {
		return true, nil
	}
	var lookup string
	switch source {
	case "github":
		lookup = `SELECT EXISTS(SELECT 1 FROM github_pull_request WHERE id=$1 AND workspace_id=$2)
 AND NOT EXISTS (SELECT 1 FROM issue_pull_request l JOIN issue i ON i.id=l.issue_id
 WHERE l.pull_request_id=$1 AND i.workspace_id=$2 AND i.project_id=ANY($3::uuid[]))`
	case "vcs":
		lookup = `SELECT EXISTS(SELECT 1 FROM vcs_pull_request WHERE id=$1 AND workspace_id=$2)
 AND NOT EXISTS (SELECT 1 FROM issue_vcs_pull_request l JOIN issue i ON i.id=l.issue_id
 WHERE l.pull_request_id=$1 AND i.workspace_id=$2 AND i.project_id=ANY($3::uuid[]))`
	default:
		return false, nil
	}
	hidden, err := h.hiddenProjects(r, uuidToString(ws))
	if err != nil {
		return false, err
	}
	var visible bool
	err = h.DB.QueryRow(r.Context(), lookup, id, ws, hidden.IDs()).Scan(&visible)
	return visible, err
}

func preserveChildGoalAccess(w http.ResponseWriter, r *http.Request, tx pgx.Tx, ws, goal pgtype.UUID) bool {
	var scopes []pgtype.UUID
	err := tx.QueryRow(r.Context(), `WITH RECURSIVE ancestry(id,parent_goal_id,project_id) AS (
 SELECT id,parent_goal_id,project_id FROM goal WHERE workspace_id=$1 AND id=$2
 UNION SELECT p.id,p.parent_goal_id,p.project_id FROM goal p JOIN ancestry a ON a.parent_goal_id=p.id WHERE p.workspace_id=$1
 ) SELECT ARRAY(SELECT DISTINCT p.id FROM ancestry a JOIN project p ON p.id=a.project_id WHERE p.visibility='private')`, ws, goal).Scan(&scopes)
	if err != nil {
		writeError(w, 500, "failed to check child goal access")
		return false
	}
	if len(scopes) == 0 {
		return true
	}
	var incompatible bool
	err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM goal WHERE workspace_id=$1 AND parent_goal_id=$2 AND deleted_at IS NULL
 AND (cardinality($3::uuid[])>1 OR project_id<>($3::uuid[])[1]))`, ws, goal, scopes).Scan(&incompatible)
	if err != nil {
		writeError(w, 500, "failed to check child goal access")
		return false
	}
	if incompatible {
		writeError(w, 409, "reassign child goals before deleting this goal")
		return false
	}
	_, err = tx.Exec(r.Context(), `UPDATE goal SET project_id=$3
 WHERE workspace_id=$1 AND parent_goal_id=$2 AND deleted_at IS NULL AND project_id IS NULL`, ws, goal, scopes[0])
	if err != nil {
		writeError(w, 500, "failed to preserve child goal access")
		return false
	}
	return true
}
