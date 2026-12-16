package rsmt2d

import (
	"crypto/sha256"
	"math/bits"
)

// TreeConstructorFn creates a fresh Tree instance to be used as the Merkle tree
// inside of rsmt2d.
type TreeConstructorFn = func(axis Axis, index uint) Tree

type BufferedTreeConstructor interface {
	NewConstructor(squareSize uint) TreeConstructorFn
	TreeCount() int
}

// SquareIndex contains all information needed to identify the cell that is being
// pushed
type SquareIndex struct {
	Axis, Cell uint
}

// Tree wraps Merkle tree implementations to work with rsmt2d.
//
// rsmt2d calls Root exactly once on every Tree returned by a TreeConstructorFn,
// including after a Push returns an error, in which case the result of Root is
// discarded. Implementations that hold pooled resources (e.g. a tree obtained
// from a BufferedTreeConstructor) should release them in Root and must not
// release them when Push fails.
type Tree interface {
	Push(data []byte) error
	Root() ([]byte, error)
}

// releaseTree must be called on a tree whose root will not be computed, e.g.
// because a Push failed, to uphold the Tree contract that Root is called once
// per tree. Without this call a pooled tree would be leaked and a bounded pool
// could eventually block forever.
func releaseTree(tree Tree) {
	_, _ = tree.Root()
}

var _ Tree = &DefaultTree{}

// DefaultTree is a binary Merkle tree that uses SHA-256. A leaf hash is
// sha256(0x00 || data) and an inner node hash is sha256(0x01 || left || right).
// When the number of leaves is not a power of two, the left subtree holds the
// largest power of two that is less than the number of leaves (RFC 6962). The
// root of an empty tree is nil.
type DefaultTree struct {
	leaves [][]byte
	root   []byte
}

func NewDefaultTree(_ Axis, _ uint) Tree {
	return &DefaultTree{
		leaves: make([][]byte, 0, 128),
	}
}

func (d *DefaultTree) Push(data []byte) error {
	// ignore the idx, as this implementation doesn't need that info
	d.leaves = append(d.leaves, data)
	return nil
}

func (d *DefaultTree) Root() ([]byte, error) {
	if d.root == nil && len(d.leaves) > 0 {
		d.root = merkleRoot(d.leaves)
	}
	return d.root, nil
}

var (
	leafHashPrefix = []byte{0x00}
	nodeHashPrefix = []byte{0x01}
)

// merkleRoot returns the root of the binary Merkle tree over leaves. leaves
// must not be empty.
func merkleRoot(leaves [][]byte) []byte {
	if len(leaves) == 1 {
		h := sha256.New()
		h.Write(leafHashPrefix)
		h.Write(leaves[0])
		return h.Sum(nil)
	}
	k := splitPoint(len(leaves))
	left := merkleRoot(leaves[:k])
	right := merkleRoot(leaves[k:])
	h := sha256.New()
	h.Write(nodeHashPrefix)
	h.Write(left)
	h.Write(right)
	return h.Sum(nil)
}

// splitPoint returns the largest power of two that is less than n. n must be
// greater than one.
func splitPoint(n int) int {
	return 1 << (bits.Len(uint(n-1)) - 1)
}
