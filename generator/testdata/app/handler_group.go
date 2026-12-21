package app

type HandlerGroup struct{}

func NewHandlerMap(map[string]*HandlerA) *HandlerGroup {
	return &HandlerGroup{}
}
