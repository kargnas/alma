package autopilot

// Panes is the chats of every run's tracks, stopped and finished runs too:
// only the first track's chat is on the run's card.
func (m *Manager) Panes() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for _, r := range m.runs {
		for _, tr := range r.Tracks {
			if tr.PaneID != "" {
				out = append(out, tr.PaneID)
			}
		}
	}
	return out
}
