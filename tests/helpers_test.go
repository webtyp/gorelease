package gorelease_test

// MockGitClient for testing
type MockGitClient struct {
	latestTag string
}

func (m *MockGitClient) GetLatestTag() (string, error) {
	return m.latestTag, nil
}
