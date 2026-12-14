package rsmt2d

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// defaultTreeGoldenRoots holds DefaultTree roots for leaves "leaf-0" ...
// "leaf-(n-1)". The values were generated with the
// github.com/celestiaorg/merkletree implementation that DefaultTree used
// before. They make sure that the root computation does not change.
var defaultTreeGoldenRoots = []struct {
	numLeaves int
	root      string
}{
	{0, ""},
	{1, "305df59f9590c3c9ac63d2b2743c388e3792449078cebf7fb3dbe6471643b2b7"},
	{2, "60a53eed0de87a90c8e59427c59c46253c33a76a09502a51801300927b7e6bdc"},
	{3, "cf763a041c81ceef1578a6083f75c61bef2e0014f2a3e683a97fcfca5be7f19a"},
	{4, "bdd1c5ff55b19cb6b0e7c761bf9a6ccaa27fbbfc07b74f1fabb6e911a0bd2ab3"},
	{5, "00d21829a5503145348abcf712513eacf2a274211ad83e970202bb5b6d80b286"},
	{6, "160cf1a616e8792f9078a9665cb06520d95a33f467d0826f2310219d31383d73"},
	{7, "0b007fb915eb9b2a146f54b1c86ec53b664f8e455b7660b0b6ee13edc0d921c0"},
	{8, "ca6b7b3e674ac86c1027b59c87c064fc3bc27b313294c75f83bd05fdd13f0dcf"},
	{9, "1374d3a5ecbef4cd7c109e5d0127955f4ef014756496d70a0f99f65aa0ac8a30"},
	{15, "49d802595ac25179ef8603eecd16943d36ae28a344f4bde5ae7d2a6206a96118"},
	{16, "cba3a9fefaccc7480d94577a738a22b99d3b7ded3a218a5628b4c5c8f77b87a7"},
	{17, "9bff4478570b1fa635917302d4a4a88d610ab38bf01e9ce302f991554beaa848"},
	{31, "aab4ae4540feef0c96657b2b25243c835f384b2fd2a9ae5086bda4be167c7582"},
	{32, "5910ab4a28c8754ba5cd1b098f74ffb05926d7a91bd40ab0904ef8779465347b"},
	{33, "22924fa0fcb8ac3b8675a9719a021285fc622b3cedddd4eb5709ea9e8f2563e9"},
	{100, "951b744704efaf33c0d9b4db1d656e9a9798959de4823f96396bd28baf5979ef"},
	{128, "6a4b36c499813a2583d6e6d3e76d355cffbe164813403eaa496e6c8fd9a49c4f"},
	{255, "3de22a1a5c13f8ad7c6fdf034305190d870b7a72b99cf69e9cdd6f7e5430c136"},
	{256, "f7ed5eb44be61908cdf66bb316813dc75442aa2a5b307177c06c728271356c91"},
}

func goldenLeaves(n int) [][]byte {
	leaves := make([][]byte, n)
	for i := range leaves {
		leaves[i] = []byte(fmt.Sprintf("leaf-%d", i))
	}
	return leaves
}

func TestDefaultTreeGoldenRoots(t *testing.T) {
	for _, tc := range defaultTreeGoldenRoots {
		t.Run(fmt.Sprintf("%d leaves", tc.numLeaves), func(t *testing.T) {
			tree := NewDefaultTree(Row, 0)
			for _, leaf := range goldenLeaves(tc.numLeaves) {
				require.NoError(t, tree.Push(leaf))
			}
			root, err := tree.Root()
			require.NoError(t, err)
			assert.Equal(t, tc.root, hex.EncodeToString(root))
		})
	}
}

func TestDefaultTreeEmptyRootIsNil(t *testing.T) {
	root, err := NewDefaultTree(Row, 0).Root()
	require.NoError(t, err)
	assert.Nil(t, root)
}

// TestDefaultTreeHashing checks the leaf and node hash rules by hand:
// leaf = sha256(0x00 || data), node = sha256(0x01 || left || right).
// An odd leaf count joins the largest perfect subtree on the left with the
// remaining leaves on the right.
func TestDefaultTreeHashing(t *testing.T) {
	leaf := func(d []byte) []byte {
		h := sha256.Sum256(append([]byte{0x00}, d...))
		return h[:]
	}
	node := func(l, r []byte) []byte {
		h := sha256.Sum256(append(append([]byte{0x01}, l...), r...))
		return h[:]
	}
	a, b, c := []byte("a"), []byte("b"), []byte("c")

	testCases := []struct {
		name   string
		leaves [][]byte
		want   []byte
	}{
		{"one leaf", [][]byte{a}, leaf(a)},
		{"two leaves", [][]byte{a, b}, node(leaf(a), leaf(b))},
		{"three leaves", [][]byte{a, b, c}, node(node(leaf(a), leaf(b)), leaf(c))},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			tree := NewDefaultTree(Row, 0)
			for _, l := range tc.leaves {
				require.NoError(t, tree.Push(l))
			}
			root, err := tree.Root()
			require.NoError(t, err)
			assert.Equal(t, tc.want, root)
		})
	}
}

// TestDefaultTreeRootIsStable checks that Root returns the same value when it
// is called more than once.
func TestDefaultTreeRootIsStable(t *testing.T) {
	tree := NewDefaultTree(Row, 0)
	for _, leaf := range goldenLeaves(5) {
		require.NoError(t, tree.Push(leaf))
	}
	first, err := tree.Root()
	require.NoError(t, err)
	second, err := tree.Root()
	require.NoError(t, err)
	assert.Equal(t, first, second)
}
