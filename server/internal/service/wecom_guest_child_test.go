package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/attribution"
	"github.com/multica-ai/multica/server/internal/channelaccess"
	"github.com/multica-ai/multica/server/internal/testutil"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func TestWecomGuestCannotStartDocOrWakeupChild(t *testing.T) {
	f := newChatWakeupFixture(t)
	ctx := context.Background()
	f.at(time.Now().Add(-time.Hour))
	pending := f.create(t, ChatWakeupInput{AfterSeconds: 600})
	f.fx.Exec(t, "UPDATE agent_task_queue SET originator_source=$2 WHERE id=$1", f.source.ID, channelaccess.WecomGuestSource)
	f.source.OriginatorSource = pgtype.Text{String: channelaccess.WecomGuestSource, Valid: true}
	agent, err := f.q.GetAgent(ctx, f.source.AgentID)
	if err != nil {
		t.Fatal(err)
	}
	doc := db.Doc{ID: util.MustParseUUID(f.fx.Insert(t, "doc", testutil.Cols{"workspace_id": f.fx.WorkspaceID, "created_by_type": "member", "created_by_id": f.fx.UserID, "updated_by_type": "member", "updated_by_id": f.fx.UserID})), WorkspaceID: util.MustParseUUID(f.fx.WorkspaceID)}
	member := util.MustParseUUID(f.fx.UserID)
	comment := db.DocComment{ID: util.MustParseUUID(f.fx.Insert(t, "doc_comment", testutil.Cols{"workspace_id": f.fx.WorkspaceID, "doc_id": doc.ID, "author_type": "member", "author_id": member, "content": "Review"})), AuthorType: "member", AuthorID: member}
	original, merged, err := f.svc.Tasks.EnqueueDocCommentTask(ctx, agent, doc, comment)
	if err != nil || merged || original.OriginatorUserID != member {
		t.Fatalf("ordinary member enqueue: task=%v merged=%v err=%v", original.ID, merged, err)
	}
	t.Cleanup(func() { f.fx.Exec(t, "DELETE FROM agent_task_queue WHERE doc_id=$1", doc.ID) })
	reply := db.DocComment{ID: util.MustParseUUID(f.fx.Insert(t, "doc_comment", testutil.Cols{"workspace_id": f.fx.WorkspaceID, "doc_id": doc.ID, "parent_id": comment.ID, "author_type": "agent", "author_id": agent.ID, "source_task_id": f.source.ID, "content": "Reply"})), ParentID: comment.ID, AuthorType: "agent", AuthorID: agent.ID, SourceTaskID: f.source.ID}
	if _, _, err := f.svc.Tasks.EnqueueDocCommentTask(ctx, agent, doc, reply); !errors.Is(err, ErrWecomGuestAccess) {
		t.Errorf("doc child error = %v, want guest denial", err)
	}
	if _, err := f.svc.Create(ctx, f.source, ChatWakeupInput{Title: "Later", Instruction: "Follow up", AfterSeconds: 600}); !errors.Is(err, ErrWecomGuestAccess) {
		t.Errorf("wakeup creation error = %v, want guest denial", err)
	}
	after, err := f.q.GetAgentTask(ctx, original.ID)
	if err != nil || after.DocCommentID != original.DocCommentID || string(after.RuntimeMcpOverlay) != string(original.RuntimeMcpOverlay) || string(after.RuntimeConnectedApps) != string(original.RuntimeConnectedApps) {
		t.Fatalf("blocked guest changed the member queue: err=%v", err)
	}
	var tasks, rules int
	if err := f.fx.Pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM agent_task_queue WHERE doc_id=$1),(SELECT count(*) FROM chat_wakeup WHERE chat_session_id=$2)", doc.ID, f.source.ChatSessionID).Scan(&tasks, &rules); err != nil || tasks != 1 || rules != 1 {
		t.Fatalf("task count=%d wakeup count=%d err=%v", tasks, rules, err)
	}
	f.at(time.Now())
	got := f.process(t, pending.ID)
	if got.LastTaskID.Valid || got.Status != "failed" {
		t.Errorf("scheduled guest source status=%s child=%v", got.Status, got.LastTaskID.Valid)
	}
}

func TestGuestTaskSourceCannotSaveIssueWakeupOrAuthorizeIssueDelegation(t *testing.T) {
	f, s, issue, agent := wakeFixture(t)
	ctx := context.Background()
	member := util.MustParseUUID(f.UserID)
	a, err := f.q.GetAgent(ctx, util.MustParseUUID(agent))
	if err != nil {
		t.Fatal(err)
	}
	source := util.MustParseUUID(f.Task(t, agent, testutil.Cols{"runtime_id": a.RuntimeID, "status": "completed", "originator_source": channelaccess.WecomGuestSource, "originator_user_id": member, "accountable_user_id": member}))
	child := util.MustParseUUID(f.Task(t, agent, testutil.Cols{"runtime_id": a.RuntimeID, "status": "completed", "delegated_from_task_id": source, "accountable_user_id": member, "originator_user_id": member}))
	input := WakeupInput{AgentID: agent, Kind: "event", EventTypes: []string{"comment.created"}, Instruction: "Review"}
	existing := wakeCreate(t, f, s, issue, input)
	for _, parent := range []pgtype.UUID{source, child} {
		if _, err := s.Save(ctx, issue, member, parent, pgtype.UUID{}, input); !errors.Is(err, ErrWakeupForbidden) {
			t.Fatalf("save: %v", err)
		}
		if _, err := s.Enable(ctx, issue, member, parent, existing.ID, WakeupEnableInput{Revision: existing.Revision}); !errors.Is(err, ErrWakeupForbidden) {
			t.Fatalf("enable: %v", err)
		}
		attr := s.Tasks.attributionFromComment(ctx, db.Comment{AuthorType: "agent", SourceTaskID: parent}, attribution.SourceDelegation)
		if _, err := s.Tasks.applyAttributionFallback(ctx, attr, db.Agent{}); !errors.Is(err, ErrWecomGuestAccess) {
			t.Fatalf("issue delegation: %v", err)
		}
	}
	var count int
	if err := f.Pool.QueryRow(ctx, "SELECT count(*) FROM issue_wakeup WHERE issue_id=$1", issue).Scan(&count); err != nil || count != 1 {
		t.Fatalf("rules after denied registration=%d, err=%v", count, err)
	}
	f.Exec(t, "UPDATE issue_wakeup SET source_task_id=$2 WHERE id=$1", existing.ID, source)
	existing.SourceTaskID = source
	wakeDispatch(t, s, existing)
	saved, err := f.q.LocklessWakeup(ctx, existing.ID)
	if err != nil || !saved.DisabledAt.Valid || saved.LastTaskID.Valid {
		t.Fatalf("persisted guest-sourced rule could dispatch: disabled=%v child=%v err=%v", saved.DisabledAt.Valid, saved.LastTaskID.Valid, err)
	}
}
