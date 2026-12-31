package charter

import (
	"errors"

	"github.com/diurnel/strictly/governance/axioms/calisthenics/collections"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/indentation"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/naming"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/size"
	"github.com/diurnel/strictly/governance/axioms/calisthenics/state"
	"github.com/diurnel/strictly/governance/axioms/demeter/trust"
	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// provisions keeps each axiom's own terms, as the project wrote them: the numbers, the vocabulary
// and the entrusted collections. It decides which terms an axiom receives and how a configured
// value is validated.
type provisions struct {
	numbers    limits
	vocabulary vocabulary
	entrusted  entrustment
}

func newProvisions() provisions {
	return provisions{numbers: limits{}}
}

func (p *provisions) boundary() trust.Boundary {
	return trust.Establish(p.numbers.of(trust.Axiom, maxDepth, defaultDepth), true)
}

func (p *provisions) ceiling() indentation.Ceiling {
	return indentation.Enforce(p.numbers.of(indentation.Axiom, maxDepth, defaultDepth))
}

func (p *provisions) fieldLimit() state.Limit {
	return state.Allow(p.numbers.of(state.Axiom, maxFields, state.DefaultFields))
}

func (p *provisions) sizeLimit() size.Limit {
	return size.Allow(size.Maximums{
		Lines: p.numbers.of(size.Axiom, maxLines, size.DefaultLines),
		Files: p.numbers.of(size.Axiom, maxFiles, size.DefaultFiles),
	})
}

func (p *provisions) glossary() naming.Glossary {
	return p.vocabulary.glossary(p.numbers.of(naming.Axiom, minLength, naming.DefaultLength))
}

func (p *provisions) dedicatedTypes() []artifact.Identity {
	return p.entrusted.dedicatedTypes()
}

func (p *provisions) custody() (collections.Custody, error) {
	return p.entrusted.custody()
}

// adopt reads an axiom's own terms and returns the terms every axiom accepts.
func (p *provisions) adopt(axiom string, raw []byte) (switches, error) {
	switch axiom {
	case collections.Axiom:
		return p.adoptCollectionTerms(raw)
	case trust.Axiom, indentation.Axiom:
		return p.adoptDepthTerms(axiom, raw)
	case state.Axiom:
		return p.adoptFieldTerms(raw)
	case size.Axiom:
		return p.adoptSizeTerms(raw)
	case naming.Axiom:
		return p.adoptNamingTerms(raw)
	}
	var terms switches
	err := decodeStrictly(raw, &terms)
	return terms, err
}

func (p *provisions) adoptDepthTerms(axiom string, raw []byte) (switches, error) {
	var terms depthTerms
	if err := decodeStrictly(raw, &terms); err != nil {
		return switches{}, err
	}
	return terms.switches, p.numbers.set(axiom, maxDepth, terms.MaxDepth)
}

func (p *provisions) adoptFieldTerms(raw []byte) (switches, error) {
	var terms fieldTerms
	if err := decodeStrictly(raw, &terms); err != nil {
		return switches{}, err
	}
	return terms.switches, p.numbers.set(state.Axiom, maxFields, terms.MaxFields)
}

func (p *provisions) adoptSizeTerms(raw []byte) (switches, error) {
	var terms sizeTerms
	if err := decodeStrictly(raw, &terms); err != nil {
		return switches{}, err
	}
	return terms.switches, errors.Join(
		p.numbers.set(size.Axiom, maxLines, terms.MaxLines),
		p.numbers.set(size.Axiom, maxFiles, terms.MaxFiles),
	)
}

func (p *provisions) adoptNamingTerms(raw []byte) (switches, error) {
	var terms namingTerms
	if err := decodeStrictly(raw, &terms); err != nil {
		return switches{}, err
	}
	p.vocabulary = vocabulary{allowed: terms.Allowed, forbidden: terms.Forbidden}
	return terms.switches, p.numbers.set(naming.Axiom, minLength, terms.MinLength)
}

func (p *provisions) adoptCollectionTerms(raw []byte) (switches, error) {
	var terms collectionTerms
	if err := decodeStrictly(raw, &terms); err != nil {
		return switches{}, err
	}
	if _, err := collections.Establish(terms.Level, nil); err != nil {
		return switches{}, err
	}
	dedicated, err := terms.dedicatedTypes()
	p.entrusted = entrustment{level: terms.Level, dedicated: dedicated}
	return terms.switches, err
}
