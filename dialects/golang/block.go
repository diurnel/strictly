// Package golang is the Dialect that translates Go source into Artifacts, using go/ast alone.
package golang

import (
	"go/ast"
	"go/token"

	"github.com/diurnel/strictly/governance/inspection/anatomy/artifact"
)

// outline collects the control blocks of one nesting level, in source order.
//
// Only control statements open a level. A bare block, a labeled statement and the body of a
// function literal are transparent: the control blocks written inside them belong to the level
// where they appear, so nesting cannot hide behind a closure.
type outline struct {
	locator locator
	blocks  level
}

// level holds the control blocks of one nesting level.
type level []artifact.Block

func (l *level) add(block artifact.Block) {
	*l = append(*l, block)
}

// blocksIn returns the control blocks found directly under the given nodes.
func blocksIn(at locator, nodes ...ast.Node) []artifact.Block {
	drawn := &outline{locator: at}
	drawn.walk(nodes...)
	return drawn.blocks
}

func (o *outline) walk(nodes ...ast.Node) {
	for _, node := range nodes {
		o.walkOne(node)
	}
}

// walkOne skips the optional parts of a statement that were not written (no init, no condition).
func (o *outline) walkOne(node ast.Node) {
	if node == nil {
		return
	}
	ast.Inspect(node, o.visit)
}

// visit records a control statement as a block of this level and leaves its body to the block;
// what is written in the header of the statement still belongs to this level.
func (o *outline) visit(node ast.Node) bool {
	switch s := node.(type) {
	case *ast.IfStmt:
		o.walk(s.Init, s.Cond)
		o.add(o.conditional(s))
		return false
	case *ast.ForStmt:
		o.walk(s.Init, s.Cond, s.Post)
		o.add(o.block(artifact.BlockLoop, s.For, s.Body))
		return false
	case *ast.RangeStmt:
		o.walk(s.X)
		o.add(o.block(artifact.BlockLoop, s.For, s.Body))
		return false
	case *ast.SwitchStmt:
		o.walk(s.Init, s.Tag)
		o.add(o.block(artifact.BlockSwitch, s.Switch, s.Body))
		return false
	case *ast.TypeSwitchStmt:
		o.walk(s.Init, s.Assign)
		o.add(o.block(artifact.BlockSwitch, s.Switch, s.Body))
		return false
	case *ast.SelectStmt:
		o.add(o.block(artifact.BlockSelect, s.Select, s.Body))
		return false
	}
	return true
}

func (o *outline) add(block artifact.Block) {
	o.blocks.add(block)
}

// block builds a control block whose children are everything nested in its body. The clauses of
// a switch or select are not levels of their own: their statements are children of the block.
func (o *outline) block(kind artifact.BlockKind, pos token.Pos, body *ast.BlockStmt) artifact.Block {
	return artifact.Block{
		Kind:     kind,
		At:       o.locator.at(pos),
		Children: blocksIn(o.locator, body),
	}
}

func (o *outline) conditional(stmt *ast.IfStmt) artifact.Block {
	block := o.block(artifact.BlockIf, stmt.If, stmt.Body)
	if stmt.Else == nil {
		return block
	}
	block.ElseBranch = o.elseBranch(stmt.Else)
	return block
}

// elseBranch models `else { ... }` as a block of its own and `else if` as the chained conditional.
// Either way the branch is located where the statement after the else keyword starts.
func (o *outline) elseBranch(stmt ast.Stmt) *artifact.Block {
	chained, isChained := stmt.(*ast.IfStmt)
	if !isChained {
		return &artifact.Block{Kind: artifact.BlockIf, At: o.locator.at(stmt.Pos()), Children: blocksIn(o.locator, stmt)}
	}
	o.walk(chained.Init, chained.Cond)
	branch := o.conditional(chained)
	return &branch
}
