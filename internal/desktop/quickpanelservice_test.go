package desktop

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/fascari/personal-translator/internal/settings"
)

func TestQuickPanelService_OpenInMain_ShouldTradeThePanelForTheMainWindow(t *testing.T) {
	content := PanelContentDTO{
		Operation:      "translate",
		Tone:           "casual",
		SourceLanguage: "pt-BR",
		TargetLanguage: "en-US",
		Text:           "oi",
		Result: &PanelResultDTO{
			Operation:      "translate",
			SourceLanguage: "pt-BR",
			TargetLanguage: "en-US",
			SourceText:     "oi",
			Translation: TranslationDTO{
				Text:     "Hi",
				Provider: "Ollama",
				Model:    "Model B",
			},
		},
	}

	tests := []struct {
		name    string
		content *PanelContentDTO
		want    []PanelContentDTO
	}{
		{
			name:    "should send what the panel shows",
			content: &content,
			want:    []PanelContentDTO{content},
		},
		{
			name: "should send nothing from an empty panel",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			native := hiddenPanel()
			panel := quickPanelIn(laptopScreen(), native)
			panel.toggle()
			window := &fakeWindow{bounds: windowedFrame()}
			main := mainWindowIn(settings.New(openDatabase(t)), window)
			main.close(t.Context())
			var got []PanelContentDTO

			NewQuickPanelService(QuickPanelOptions{
				Panel:    panel,
				OpenMain: main.show,
				Emit: func(sent PanelContentDTO) {
					got = append(got, sent)
				},
			}).OpenInMain(tt.content)

			require.Equal(t, tt.want, got)
			wantPanel := openPanelAt(centeredPanel())
			wantPanel.isHidden = true
			wantPanel.hasFocus = false
			require.Equal(t, wantPanel, *native)
			require.Equal(t, fakeWindow{
				bounds:  windowedFrame(),
				shown:   1,
				focused: 1,
			}, *window)
		})
	}
}

func TestQuickPanelService_ShouldPassThePageRequestsToTheWindow(t *testing.T) {
	native := hiddenPanel()
	panel := quickPanelIn(laptopScreen(), native)
	panel.toggle()
	svc := NewQuickPanelService(QuickPanelOptions{Panel: panel})
	grown := centeredPanel()
	grown.Height = 420

	svc.Resize(420)
	resized := *native
	svc.Hide()

	want := openPanelAt(grown)
	require.Equal(t, want, resized)
	want.isHidden = true
	want.hasFocus = false
	require.Equal(t, want, *native)
}
