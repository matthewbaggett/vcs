package cli

import "testing"

// Each signal of an agent tool makes the session that of an agent, also at a terminal.
func TestAgentSignals(t *testing.T) {
	for signal, want := range map[string]bool{
		"CLAUDECODE=1": true, "CLAUDE_CODE_ENTRYPOINT=cli": true, "OPENCODE=1": true, "AGENT=1": true,
		"AI_AGENT=opencode": true, "AGENT=0": false, "OPENCODE=": false, "TERM=xterm": false,
	} {
		env := Env{IsTerminal: true, Getenv: func(k string) string {
			if len(signal) > len(k) && signal[:len(k)+1] == k+"=" {
				return signal[len(k)+1:]
			}
			return ""
		}}
		if got := env.AgentSession(); got != want {
			t.Errorf("%s: agent %v, want %v", signal, got, want)
		}
	}
}
