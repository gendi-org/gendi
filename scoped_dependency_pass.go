package di

import (
	"errors"
	"slices"

	"github.com/gendi-org/gendi/srcloc"
	"github.com/gendi-org/gendi/xmaps"
)

// ScopedDependencyPass gives each service with a tag its own variant of a
// dependency. A pass for one logging library, for example, gives each tagged
// service a logger with the channel from the tag.
//
// For each service that has the tag Tag with a value in the attribute
// Attribute, the pass:
//  1. adds a non-shared service "<service ID><Suffix>", made by Build;
//  2. replaces each reference to Dependency in the constructor arguments of
//     the tagged service with a reference to the new service.
//
// A service with the tag, but without the attribute, does not change. The
// pass stops with an error when the value of the attribute is not a string,
// or when the config already has a service with the new ID.
//
// Tag, Attribute, Dependency and Build are mandatory. Without one of them the
// pass stops with an error, so a pass that selects no service is not silent.
type ScopedDependencyPass struct {
	// PassName is the name of the pass, for --enable-pass and for errors.
	PassName string
	// Tag is the name of the tag that selects the services.
	Tag string
	// Attribute is the attribute of the tag that holds the value for Build.
	Attribute string
	// Dependency is the ID of the service that the pass replaces.
	Dependency string
	// Suffix makes the ID of the new service from the ID of the tagged service.
	Suffix string
	// Build returns the constructor of the new service from the ID of the
	// dependency and the value of the attribute.
	Build func(dependency, value string) Constructor
}

func (p *ScopedDependencyPass) Name() string {
	return p.PassName
}

func (p *ScopedDependencyPass) findTag(svc *Service) (ServiceTag, bool) {
	for _, tag := range svc.Tags {
		if tag.Name == p.Tag {
			return tag, true
		}
	}

	return ServiceTag{}, false
}

// validate rejects a pass that cannot select or replace a service.
func (p *ScopedDependencyPass) validate() error {
	switch {
	case p.Tag == "":
		return errors.New("the pass has no Tag")
	case p.Attribute == "":
		return errors.New("the pass has no Attribute")
	case p.Dependency == "":
		return errors.New("the pass has no Dependency")
	case p.Build == nil:
		return errors.New("the pass has no Build")
	}

	return nil
}

func (p *ScopedDependencyPass) Process(cfg *Config) (*Config, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}

	// The loop adds services to the map that it walks. A snapshot of the
	// sorted keys makes the result independent of the iteration order.
	for _, id := range xmaps.OrderedKeys(cfg.Services) {
		svc := cfg.Services[id]
		tag, ok := p.findTag(&svc)
		if !ok {
			continue
		}

		loc := tag.SourceLoc
		if loc == nil {
			loc = svc.SourceLoc
		}

		raw, ok := tag.Attributes[p.Attribute]
		if !ok {
			continue
		}
		value, ok := raw.(string)
		if !ok {
			return nil, srcloc.Errorf(loc, "service %q: the attribute %q of the %s tag must be a string, got %T", id, p.Attribute, p.Tag, raw)
		}

		scopedID := id + p.Suffix
		if _, exists := cfg.Services[scopedID]; exists {
			return nil, srcloc.Errorf(loc, "service %q: the %s tag adds the service %q, but the config already has a service with this ID", id, p.Tag, scopedID)
		}

		// Another service can share the backing array of the arguments.
		args := slices.Clone(svc.Constructor.Args)
		for i, arg := range args {
			if arg.Kind == ArgServiceRef && arg.Value == p.Dependency {
				args[i].Value = scopedID
			}
		}
		svc.Constructor.Args = args

		cfg.Services[id] = svc
		cfg.Services[scopedID] = Service{
			Constructor: p.Build(p.Dependency, value),
			SourceLoc:   loc,
		}
	}

	return cfg, nil
}
