package compactors

import "github.com/GunjanPatel359/ergon/ergon"

// splitRounds cuts a conversation into rounds. A round is one question and
// everything said until the next question.
func splitRounds(history []ergon.Message) [][]ergon.Message {
	var rounds [][]ergon.Message
	for _, m := range history {
		if m.Role == ergon.RoleUser || len(rounds) == 0 {
			rounds = append(rounds, nil)
		}
		last := len(rounds) - 1
		rounds[last] = append(rounds[last], m)
	}
	return rounds
}
