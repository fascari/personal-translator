package desktop

type (
	WindowService struct {
		main *mainWindow
	}
)

func NewWindowService(main *mainWindow) *WindowService {
	return &WindowService{main: main}
}

func (s *WindowService) ResizeForSidebar(width int) {
	s.main.resizeForSidebar(width)
}
