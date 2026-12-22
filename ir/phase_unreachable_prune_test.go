package ir

import "testing"

func TestPruneUnreachableRemovesServices(t *testing.T) {
	publicSvc := &Service{ID: "public", Public: true}
	privateSvc := &Service{ID: "private"}
	sharedDep := &Service{ID: "dep"}

	publicSvc.Dependencies = []*Service{sharedDep}

	container := &Container{
		Services: map[string]*Service{
			publicSvc.ID:  publicSvc,
			privateSvc.ID: privateSvc,
			sharedDep.ID:  sharedDep,
		},
	}

	_ = (&unreachablePrunePhase{}).Apply(nil, container)

	if _, ok := container.Services[publicSvc.ID]; !ok {
		t.Fatalf("expected public service to remain")
	}
	if _, ok := container.Services[sharedDep.ID]; !ok {
		t.Fatalf("expected dependency to remain")
	}
	if _, ok := container.Services[privateSvc.ID]; ok {
		t.Fatalf("expected private service to be removed")
	}
	if len(container.Services) != 2 {
		t.Fatalf("expected 2 services after prune, got %d", len(container.Services))
	}
}

func TestPruneUnreachableKeepsPublicTagDependencies(t *testing.T) {
	item := &Service{ID: "item"}
	collection := &Service{
		ID:           tagServicePrefix + "t",
		Public:       true,
		Dependencies: []*Service{item},
	}
	container := NewContainer()
	container.Services[item.ID] = item
	container.Services[collection.ID] = collection

	if err := (&unreachablePrunePhase{}).Apply(nil, container); err != nil {
		t.Fatal(err)
	}
	if container.Services[item.ID] != item || container.Services[collection.ID] != collection {
		t.Fatal("expected the public tag and its service to remain reachable")
	}
}
