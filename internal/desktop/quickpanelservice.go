package desktop

const (
	panelContentEvent = "panel:content"
)

type (
	PanelContentDTO struct {
		Operation      string `json:"operation"`
		Tone           string `json:"tone"`
		SourceLanguage string `json:"sourceLanguage"`
		TargetLanguage string `json:"targetLanguage"`
		Text           string `json:"text"`

		Result *PanelResultDTO `json:"result,omitempty"`
	}

	PanelResultDTO struct {
		Operation      string `json:"operation"`
		SourceLanguage string `json:"sourceLanguage"`
		TargetLanguage string `json:"targetLanguage"`
		SourceText     string `json:"sourceText"`

		Translation TranslationDTO `json:"translation"`
	}

	QuickPanelOptions struct {
		Panel    *quickPanel
		OpenMain func()
		Emit     func(PanelContentDTO)
	}

	QuickPanelService struct {
		panel    *quickPanel
		openMain func()
		emit     func(PanelContentDTO)
	}
)

func NewQuickPanelService(opts QuickPanelOptions) *QuickPanelService {
	return &QuickPanelService{
		panel:    opts.Panel,
		openMain: opts.OpenMain,
		emit:     opts.Emit,
	}
}

func (s *QuickPanelService) Resize(height int) {
	s.panel.resize(height)
}

func (s *QuickPanelService) Hide() {
	s.panel.hide()
}

// OpenInMain takes nil when the panel is empty, so the text of the main window stays.
func (s *QuickPanelService) OpenInMain(content *PanelContentDTO) {
	if content != nil {
		s.emit(*content)
	}
	s.panel.hide()
	s.openMain()
}
