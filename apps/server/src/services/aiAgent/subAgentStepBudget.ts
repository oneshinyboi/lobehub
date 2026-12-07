/**
 * Step budget for every sub-agent and group member run when the caller supplies
 * none. An unbounded child once ran thousands of steps while its parent waited
 * (lobehub#17284). Reaching the cap does not abort the
 * run: the runtime sets `forceFinish`, strips tools and asks the model for a
 * final answer, so the parent still receives the child's partial result.
 *
 * Upstream ships 100 steps — about 50 model calls, since a tool round costs a
 * second step (threaded child runs had p90 ≈ 70 and p99 ≈ 250 observed). This
 * self-hosted instance instead wants the step budget to never be the reason a
 * sub-agent stops, so the cap is the largest value `agent_operations.max_steps`
 * (Postgres `integer`) can hold. `Number.MAX_SAFE_INTEGER` is not usable here:
 * it overflows that column.
 */
export const DEFAULT_SUB_AGENT_MAX_STEPS = 2_147_483_647;
