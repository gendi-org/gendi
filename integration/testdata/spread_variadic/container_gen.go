package main

type Container struct{}

func NewContainer(_ any) *Container { return &Container{} }

func (c *Container) MustApp() *App           { panic("stub") }
func (c *Container) MustResult() []string    { panic("stub") }
func (c *Container) MustEmpty() []string     { panic("stub") }
func (c *Container) MustGreeters() []Greeter { panic("stub") }
