package artifact

import (
	"iter"
	"slices"
)

// BlockKind classifies the nature of a control flow Block.
type BlockKind string

// The kinds of control flow Block recognized in any language.
const (
	BlockIf     BlockKind = "IF"
	BlockLoop   BlockKind = "LOOP"
	BlockSwitch BlockKind = "SWITCH"
	BlockSelect BlockKind = "SELECT"
)

// Block represents a control flow structure nested inside a Behavior.
type Block struct {
	Kind       BlockKind
	At         Location
	Children   Blocks
	ElseBranch *Block // The else branch, located where what follows the word else begins; nil when there is none
}

// Else returns the else branch of the Block, when it has one.
func (b Block) Else() (Block, bool) {
	if b.ElseBranch == nil {
		return Block{}, false
	}
	return *b.ElseBranch, true
}

// AllChildren walks the Blocks nested directly in this one.
func (b Block) AllChildren() iter.Seq[Block] {
	return b.Children.All()
}

// Blocks are the control Blocks of one nesting level.
type Blocks []Block

// All walks the Blocks in the order they appear in the code.
func (b Blocks) All() iter.Seq[Block] {
	return slices.Values(b)
}
