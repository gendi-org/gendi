package ir

import (
	"go/types"
	"testing"
)

func TestAutoTagPhaseAddsTags(t *testing.T) {
	iface := types.NewInterfaceType(nil, nil)
	iface.Complete()

	container := NewContainer()
	builder := container.tagBuilderFor("auto.tag")
	tag := builder.tag
	tag.ElementType = iface
	tag.Autoconfigure = true

	aliasTarget := &Service{ID: "svc.target", Type: types.Typ[types.Int], Autoconfigure: true}

	svcOne := &Service{ID: "svc.one", Type: types.Typ[types.String], Autoconfigure: true}
	svcTwo := &Service{ID: "svc.two", Type: types.Typ[types.Int], Autoconfigure: true}
	builder.addEntry(&ServiceTag{Service: svcTwo, Key: "two"})
	svcInner := &Service{ID: "svc.inner", Type: types.Typ[types.Int], Autoconfigure: false}
	svcAlias := &Service{ID: "svc.alias", Type: types.Typ[types.Int], Alias: aliasTarget, Autoconfigure: true}
	svcOptOut := &Service{ID: "svc.optout", Type: types.Typ[types.String], Autoconfigure: false}

	container.Services = map[string]*Service{
		svcOne.ID:    svcOne,
		svcTwo.ID:    svcTwo,
		svcInner.ID:  svcInner,
		svcAlias.ID:  svcAlias,
		svcOptOut.ID: svcOptOut,
	}

	if err := (&autoTagPhase{}).Apply(nil, container); err != nil {
		t.Fatalf("autoTagPhase failed: %v", err)
	}

	if len(tag.Entries) != 2 || tag.Entries[0].Service != svcOne || tag.Entries[1].Service != svcTwo {
		t.Fatal("expected one automatic and one explicit entry in service ID order")
	}
	if !serviceHasTag(svcOne, tag) {
		t.Fatalf("expected service %q to be auto-tagged", svcOne.ID)
	}

	if countServiceTags(svcTwo, tag) != 1 {
		t.Fatalf("expected service %q to keep a single tag", svcTwo.ID)
	}

	if serviceHasTag(svcInner, tag) {
		t.Fatalf("did not expect inner service %q to be auto-tagged", svcInner.ID)
	}

	if serviceHasTag(svcAlias, tag) {
		t.Fatalf("did not expect alias service %q to be auto-tagged", svcAlias.ID)
	}

	if serviceHasTag(svcOptOut, tag) {
		t.Fatalf("did not expect opt-out service %q to be auto-tagged", svcOptOut.ID)
	}
}

func serviceHasTag(svc *Service, tag *Tag) bool {
	for _, st := range svc.Tags {
		if st.Tag == tag {
			return true
		}
	}
	return false
}

func countServiceTags(svc *Service, tag *Tag) int {
	count := 0
	for _, st := range svc.Tags {
		if st.Tag == tag {
			count++
		}
	}
	return count
}
