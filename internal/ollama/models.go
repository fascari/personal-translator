package ollama

import "slices"

const (
	writesText = "completion"
)

type (
	Model struct {
		Name      string
		IsDefault bool
	}

	listedModel struct {
		Name         string   `json:"name"`
		RemoteModel  string   `json:"remote_model"`
		RemoteHost   string   `json:"remote_host"`
		Capabilities []string `json:"capabilities"`
	}
)

func (m listedModel) isRemote() bool {
	return m.RemoteHost != "" || m.RemoteModel != ""
}

// canWrite accepts a model with no capabilities, because older servers do not send them.
func (m listedModel) canWrite() bool {
	return len(m.Capabilities) == 0 || slices.Contains(m.Capabilities, writesText)
}
