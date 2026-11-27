package handler

import (
	"github.com/multica-ai/multica/server/internal/testutil"
	"net/http"
	"strings"
	"testing"
)

func TestGoalPrivateProjectMembership(t *testing.T) {
	f := newPrivateProjectFixture(t)
	root := directionGoal(t, f.marker+" direction")
	product := newGoal(t, map[string]any{"level": 2, "title": f.marker + " product", "project_id": f.projectID, "kind": "base", "parent_goal_id": root.ID, "cycle": f.marker})
	child := newGoal(t, map[string]any{"level": 3, "title": f.marker + " cycle", "parent_goal_id": product.ID, "cycle": f.marker})
	link := func(goal, issue string) {
		t.Helper()
		testutil.Call(t, testHandler.LinkGoalIssue, withURLParam(newRequest("POST", "/api/goals/"+goal+"/issues", map[string]any{"issue_id": issue}), "id", goal)).Want(200)
		t.Cleanup(func() { dbfx.Exec(t, "DELETE FROM goal_issue WHERE goal_id=$1 AND issue_id=$2", goal, issue) })
	}
	link(root.ID, f.secretIssue)
	link(child.ID, f.publicIssue)
	var milestone MilestoneResponse
	testutil.Call(t, testHandler.CreateMilestone, withURLParam(newRequest("POST", "/api/goals/"+child.ID+"/milestones", map[string]any{"type": "launch", "title": f.marker + " release", "value_statement": "available", "planned_date": "2026-11-22"}), "id", child.ID)).Want(201).JSON(&milestone)
	t.Cleanup(func() { dbfx.Exec(t, "DELETE FROM milestone WHERE id=$1", milestone.ID) })
	for _, actor := range []struct {
		user    string
		allowed bool
	}{{f.insider, true}, {f.outsider, false}, {f.outsideAdmin, false}} {
		get := func(handler http.HandlerFunc, path, param, id string) *testutil.Response {
			t.Helper()
			r := asUser(newRequest("GET", path, nil), actor.user)
			if param != "" {
				r = withURLParam(r, param, id)
			}
			return testutil.Call(t, handler, r)
		}
		status := 404
		if actor.allowed {
			status = 200
		}
		get(testHandler.GetGoal, "/api/goals/"+child.ID, "id", child.ID).Want(status)
		get(testHandler.GetMilestone, "/api/milestones/"+milestone.ID, "milestoneId", milestone.ID).Want(status)
		for _, q := range []struct {
			h                         http.HandlerFunc
			path, param, id, expected string
		}{
			{testHandler.ListGoals, "/api/goals", "", "", child.ID},
			{testHandler.ListMilestonesTimeline, "/api/milestones/timeline?from=2026-11-01&to=2026-11-30", "", "", milestone.ID},
			{testHandler.ListGoalsForIssue, "/api/issues/" + f.publicIssue + "/goals", "id", f.publicIssue, child.ID},
			{testHandler.ListGoalIssues, "/api/goals/" + root.ID + "/issues", "id", root.ID, f.secretIssue},
		} {
			body := get(q.h, q.path, q.param, q.id).Want(200).Body.String()
			if strings.Contains(body, q.expected) != actor.allowed {
				t.Fatalf("membership filter for %s and %s: %s", actor.user, q.path, body)
			}
		}
		var usage GoalUsageResponse
		get(testHandler.GetGoalUsage, "/api/goals/"+root.ID+"/usage", "id", root.ID).Want(200).JSON(&usage)
		var metrics GoalMetricsResponse
		get(testHandler.GetGoalMetrics, "/api/goals/metrics?cycle="+f.marker, "", "").Want(200).JSON(&metrics)
		var rootDetails GoalResponse
		get(testHandler.GetGoal, "/api/goals/"+root.ID, "id", root.ID).Want(200).JSON(&rootDetails)
		if actor.allowed {
			if usage.Goals != 3 || usage.Issues != 2 || metrics.Goals != 2 || rootDetails.ChildCount != 1 {
				t.Fatalf("member totals %+v %+v %+v", usage, metrics, rootDetails)
			}
		} else if usage.Goals != 1 || usage.Issues != 0 || metrics.Goals != 0 || rootDetails.ChildCount != 0 {
			t.Fatalf("outside totals %+v %+v %+v", usage, metrics, rootDetails)
		}
	}
}
