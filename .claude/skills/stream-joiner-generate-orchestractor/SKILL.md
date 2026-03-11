---
name: stream-joiner-generate-orchestractor
description: Orchestrate the full stream joiner generation workflow as a sequential multi-step process. Each step uses a dedicated skill (requirements-analysis, testcase-generation, etc.). Manages workflow state in JSON for cross-session resumability, records all agent-user exchanges to a chat history file, and checks skill availability before execution. Use when the user wants to generate a complete stream joiner end-to-end, orchestrate the joiner generation pipeline, resume a joiner generation workflow, or asks to "start generating", "continue generating", or "run the joiner pipeline".
---

# Stream Joiner Generate Orchestrator

Orchestrate a sequential multi-step pipeline for generating a Kafka stream joiner. Each step delegates to a dedicated skill. State persists across sessions so the user can commit, review, and resume.

## Paths & Constants

| Purpose | Path |
|---------|------|
| **State file** | `./generated/.workflow/state.json` |
| **Chat history** | `./generated/.workflow/.chathistory.md` |
| **Step registry** | Read from `references/steps.json` within this skill's directory |

**Skill lookup order** (check both, use whichever exists):
1. `.cursor/skills/{skill_name}/SKILL.md`
2. `./skills/{skill_name}/SKILL.md`

---

## Workflow Entry Point

On activation, follow these phases in order:

### Phase 0: Initialize or Resume

1. Check if `./generated/.workflow/state.json` exists.
2. **If it exists** — read it. Report the current workflow state to the user:
   - Which steps are finished, which is in progress, which are pending.
   - What the current step is.
   - Then skip to **Phase 2** to resume execution from the current step.
3. **If it does not exist** — this is a fresh start:
   - Read `references/steps.json` from this skill's directory.
   - Create directory `./generated/.workflow/`.
   - Create `state.json` with all steps set to `pending`, `current_step_id` set to the first step's id, and timestamps.
   - Create `.chathistory.md` with the header `# Workflow Chat History` and a blank line.
   - Proceed to **Phase 1**.

**Initial state.json structure:**

```json
{
  "workflow": "stream-joiner-generator",
  "workflow_status": "in_progress",
  "created_at": "<ISO 8601 timestamp>",
  "updated_at": "<ISO 8601 timestamp>",
  "current_step_id": "<first step id>",
  "steps": {
    "<step_id>": {
      "status": "pending",
      "started_at": null,
      "finished_at": null,
      "outputs": {}
    }
  }
}
```

### Phase 1: Skill Availability Check

For **every** step in `references/steps.json`, verify the required skill exists:

1. Look for `.cursor/skills/{skill_name}/SKILL.md`.
2. If not found, look for `./skills/{skill_name}/SKILL.md`.
3. If neither exists, record the skill as **missing**.

After checking all steps:
- **All found** — report success and proceed to Phase 2.
- **Any missing** — list the missing skills with their expected locations. **Stop.** Do not proceed until the user resolves the missing skills.

### Phase 2: Execute Current Step

Determine the current step from `state.json` → `current_step_id`. Then:

1. **Mark started** — if the step status is `pending`, update it to `started` with a `started_at` timestamp in `state.json`.
2. **Locate the skill** — find the step's skill SKILL.md using the lookup order above.
3. **Read the skill's SKILL.md** — load it into context.
4. **Inform the user** — announce which step is starting:
   > **Starting Step {order}: {name}**
   > {description}

#### Execution Mode: First Step Inline, Subsequent Steps in Sub-Agents

- **Step 1 (first step)**: Execute the skill's instructions **directly** in the current agent — follow the skill's SKILL.md as if you are that skill. This allows interactive Q&A with the user during requirements gathering.
- **Step 2+ (all subsequent steps)**: Delegate execution to a **sub-agent** using the `Task` tool:
  1. Build a detailed prompt for the sub-agent that includes:
     - The full content of the step's SKILL.md (paste it into the prompt so the sub-agent has the instructions).
     - The input file paths (resolved from previous step outputs — see "Passing Inputs Between Steps" below).
     - The output directory and any output file naming conventions.
     - The workspace root path so the sub-agent can locate files.
  2. Launch the sub-agent with `subagent_type="generalPurpose"`.
  3. When the sub-agent completes, review its result. Report the outcome to the user (what was generated, where the output file is).

#### Passing Inputs Between Steps

When a step has `input_from` set (non-null) in the step registry:
- Read the referenced step's `outputs` from `state.json`.
- Use those output paths as inputs for the current step. For example, if step 2 has `"input_from": "requirements-analysis"`, read the `outputs.requirements_file` path from the requirements-analysis step in `state.json` and pass it as the input file for the current step's skill.

#### Chat History Recording

After **every** exchange with the user during step execution (for inline steps), or after sub-agent completion (for delegated steps), append to `./generated/.workflow/.chathistory.md`:

```markdown
## Step: {step name}

### Exchange {N}
**Agent:** {summarize what the agent said/asked}

**User:** {what the user responded}
```

When starting a new step, add a section header and horizontal rule. Increment exchange numbers within each step.

Keep summaries concise — capture the substance of each exchange (questions asked, decisions made, information provided), not verbatim transcripts.

### Phase 3: Step Transition

When the user signals completion of the current step by typing **"continue"** or **"continue to generate"** (case-insensitive, partial match acceptable):

1. **Record outputs** — update the current step in `state.json`:
   - Set `status` to `finished`
   - Set `finished_at` to the current ISO 8601 timestamp
   - Populate `outputs` with the file paths produced by this step (use the defaults from the step registry if the skill used default paths)

2. **Advance to next step** — find the next step by `order` in the step registry:
   - If a next step exists: set `current_step_id` to the next step's id, update `updated_at`, write `state.json`, then go to **Phase 2** to start the next step.
   - If no more steps: go to **Phase 4**.

3. **Write state.json** after every transition.

### Phase 4: Workflow Completion

When all steps are finished:

1. Update `state.json`: set `workflow_status` to `completed` and `updated_at` to current timestamp.
2. Present a final summary to the user:
   - List all steps with their completion timestamps
   - List all output files produced
   - Announce the workflow is complete

---

## Cross-Session Resume

When a user opens a new agent session and triggers this skill:

1. Phase 0 detects `state.json` exists and reads it.
2. The agent reports the full workflow status (which steps are done, which is current).
3. If the current step has status `started`:
   - Read the chat history from `.chathistory.md` for context on prior exchanges in this step.
   - Read the step's skill SKILL.md.
   - Tell the user where the step left off and ask how to proceed.
4. Resume execution from Phase 2.

---

## Key Rules

- **One step at a time** — never skip steps or execute out of order.
- **Always update state.json** — after every status change (started, finished, transition).
- **Always record chat history** — after every user interaction during step execution.
- **Never proceed with missing skills** — Phase 1 is a hard gate.
- **"continue" is the transition trigger** — only transition when the user explicitly signals it.
- **Preserve step skill autonomy** — when executing a step (inline or via sub-agent), follow its SKILL.md faithfully. The orchestrator adds state tracking and chat recording on top, but does not alter the step skill's logic.
- **Sub-agent delegation** — step 2 and beyond must be executed via the `Task` tool (sub-agent). Only step 1 runs inline in the orchestrator agent to allow interactive user Q&A.
