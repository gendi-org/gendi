package handlers

type Item struct{ name string }

func NewItem() *Item { return &Item{name: "item"} }

func (i *Item) Name() string { return i.name }

type hiddenItem = Item
type Ref[T any] = *T

func NewIndex(items []*Item, byKey map[string]*hiddenItem, refs []Ref[hiddenItem], first []hidden, second []Public) *Item {
	if items[0] != byKey["item"] || items[0] != refs[0] || items[0] != first[0] || items[0] != second[0] {
		panic("the collections must contain the same item")
	}
	return items[0]
}

type hidden interface {
	Name() string
}

type Public = hidden
