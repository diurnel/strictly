package trust

import "github.com/diurnel/strictly/governance/inspection/anatomy/artifact"

// Detect runs the Law of Demeter audit over an Artifact.
// The Project resolves whom each Hop of a Chain is made to, and the owner type of each method,
// which may be declared in another file of the package. Without a Project, only the Artifact
// itself is consulted.
func Detect(boundary Boundary, project *artifact.Project, target *artifact.Artifact) []Exposure {
	if target == nil {
		return nil
	}
	if project == nil {
		project = artifact.Assemble([]*artifact.Artifact{target})
	}

	fluentMethods := project.FluentMethods(target)
	var exposures []Exposure

	for behavior := range target.AllBehaviors() {
		ownedFields := project.FieldsOwnedBy(target, behavior.OwnerType())
		behavior.EachChain(func(chain artifact.Chain) {
			met := encounter{
				chain:         chain,
				hops:          project.Hops(target, chain),
				behavior:      behavior,
				ownedFields:   ownedFields,
				fluentMethods: fluentMethods,
			}
			exposures = append(exposures, boundary.exposedBy(met)...)
		})
	}

	return exposures
}

// exposedBy returns the Exposure of a Chain that crosses the Boundary, or nothing when it keeps within it.
func (b Boundary) exposedBy(met encounter) []Exposure {
	depth := b.depth(met)
	if depth <= b.maxDepth {
		return nil
	}
	return []Exposure{newExposure(met.chain, depth, b.maxDepth)}
}
