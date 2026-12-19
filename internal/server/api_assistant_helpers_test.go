package server

import "github.com/versatile-sh/mitoshi/internal/ai/agent"

func agentEvent(tool, output string) agent.Event {
	return agent.Event{Kind: agent.KindToolResult, CallID: "c", Tool: tool, Output: output}
}

func agentUsage() agent.TurnUsage {
	return agent.TurnUsage{Input: 1, Output: 2, CacheRead: 3, CostMicroUSD: 4}
}
