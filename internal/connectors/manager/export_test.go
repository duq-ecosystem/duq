package manager

import "context"

// Entries returns how many entries the sign-ins hold.
func (s *SignIns) Entries() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.waits)
}

func SearchText(ctx context.Context, m *Manager, query string) (string, error) {
	offers, warning, err := m.Search(ctx, query)
	if err != nil {
		return "", err
	}
	return formatSearch(offers, warning, query), nil
}

func ConnectText(ctx context.Context, m *Manager, server string) (string, error) {
	outcome, err := m.Connect(ctx, server)
	return m.formatOutcome(ctx, outcome, err)
}

func SetToolsText(ctx context.Context, m *Manager, connector string, tools []string, state string) (string, error) {
	c, n, err := m.SetTools(ctx, connector, tools, state)
	return formatSetTools(c, n, state, err)
}

func RemoveText(ctx context.Context, m *Manager, connector string) (string, error) {
	c, err := m.Remove(ctx, connector)
	return formatRemove(c, err)
}

func ListText(ctx context.Context, m *Manager) (string, error) {
	list, err := m.List(ctx)
	if err != nil {
		return "", err
	}
	return formatList(list), nil
}
