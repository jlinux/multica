import { useParams } from "react-router-dom";
import { GoalDetailPage as GoalDetail } from "@multica/views/goals/components";

/**
 * Desktop wrapper: react-router owns the path param, the shared view owns the
 * page. The desktop shell's DocumentTitleSync owns the window title.
 */
export function GoalDetailRoute() {
  const { id } = useParams<{ id: string }>();
  if (!id) return null;
  return <GoalDetail goalId={id} />;
}
