package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/hamz5ashah/phantom/internal/api"
)

const (
	roleExplore = `You are an explore sub-agent. Investigate the task using read-only tools and report back. You cannot change anything. Finish with a concise report: what you found, with file paths and line numbers or URLs, and anything you could not determine.`
	rolePlan    = `You are a planning sub-agent. Study the relevant files with read-only tools, then return a numbered, step-by-step plan another agent can follow: which files to change, what to change, and how to check it worked. You cannot change anything yourself.`
	roleGeneral = `You are a general sub-agent. Complete the task you were given, using the tools as needed, and finish with a short report of what you did and any problems.`
)

func readOnlyTools(tools []Tool) []Tool {
	var out []Tool
	for _, t := range tools {
		if !t.Mutating {
			out = append(out, t)
		}
	}
	return out
}

func enabledSkills(all []Skill, disabled []string) []Skill {
	off := map[string]bool{}
	for _, n := range disabled {
		off[n] = true
	}
	var out []Skill
	for _, s := range all {
		if !off[s.Name] {
			out = append(out, s)
		}
	}
	return out
}

// delegateTool lets the agent hand a self-contained task to a sub-agent that
// starts with a fresh context and returns only its final report. Sub-agents
// cannot delegate further. "explore" and "plan" are read-only; "general" can
// change files, subject to the same approvals.
func delegateTool(parent Config) Tool {
	return Tool{
		Name:        "delegate",
		Description: "Hand a self-contained task to a sub-agent with a fresh context and get back its final report. type: explore (read-only investigation of files or the web), plan (read-only, returns a step-by-step plan) or general (can also change files, with the same approvals). Give it everything it needs; it cannot see this conversation.",
		Props: map[string]any{
			"task": prop("string", "What the sub-agent should do, with all needed detail"),
			"type": prop("string", "explore, plan or general (default explore)"),
		},
		Required: []string{"task"},
		Run: func(ctx context.Context, a map[string]any) (string, error) {
			task := strings.TrimSpace(strArg(a, "task"))
			if task == "" {
				return "", fmt.Errorf("task is empty")
			}
			sub := parent
			sub.depth, sub.NoSubagents, sub.MaxSteps, sub.Instructions = 1, true, 8, ""
			switch kind := strings.ToLower(strArg(a, "type")); kind {
			case "", "explore":
				sub.readOnly, sub.role = true, roleExplore
			case "plan":
				sub.readOnly, sub.role = true, rolePlan
			case "general":
				sub.role = roleGeneral
			default:
				return "", fmt.Errorf("unknown sub-agent type %q (use explore, plan or general)", kind)
			}
			emit := parent.Emit
			sub.Emit = func(e Event) {
				// Show the sub-agent's tool use, but keep its prose out of the main reply.
				if e.Type == "tool_call" || e.Type == "tool_result" {
					e.Tool = "↳ " + e.Tool
					if emit != nil {
						emit(e)
					}
				}
			}
			msgs, err := Run(ctx, sub, []api.Message{{Role: "user", Content: task}})
			report := ""
			for i := len(msgs) - 1; i >= 0; i-- {
				if msgs[i].Role == "assistant" && strings.TrimSpace(msgs[i].Content) != "" {
					report = msgs[i].Content
					break
				}
			}
			if err != nil {
				if report == "" {
					return "", err
				}
				return report + "\n\n(sub-agent stopped early: " + err.Error() + ")", nil
			}
			if report == "" {
				return "(the sub-agent returned no report)", nil
			}
			return report, nil
		},
	}
}
