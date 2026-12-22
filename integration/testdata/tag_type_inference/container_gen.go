package main

type Container struct{}

func NewContainer(_ any) *Container { return &Container{} }

func (c *Container) MustDescribeDefined() string { panic("stub") }

func (c *Container) MustDescribeUnnamed() string { panic("stub") }

func (c *Container) MustClosers() int { panic("stub") }

func (c *Container) MustCountWords() int { panic("stub") }

func (c *Container) MustCountCallbacks() int { panic("stub") }
func (c *Container) MustSumPoints() int      { panic("stub") }
