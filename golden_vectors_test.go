package rsmt2d

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"sort"
	"testing"

	"github.com/celestiaorg/nmt"
	"github.com/klauspost/reedsolomon"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The tests in this file pin the exact output of the libraries that rsmt2d
// depends on for consensus-critical results:
//
//   - github.com/klauspost/reedsolomon produces the Leopard parity shares.
//   - github.com/celestiaorg/nmt produces the row and column roots.
//
// If a dependency update changes any of these outputs, the extended data
// square and the data root change, which breaks consensus. Do not update the
// expected values to make a dependency bump pass.

// deterministicShares returns count shares of size shareSize. The content
// depends only on the arguments.
func deterministicShares(count, size int) [][]byte {
	shares := make([][]byte, count)
	for i := range shares {
		share := make([]byte, size)
		for j := range share {
			share[j] = byte(i*31 + j*7 + count)
		}
		shares[i] = share
	}
	return shares
}

func hashShares(shares [][]byte) string {
	h := sha256.New()
	for _, s := range shares {
		h.Write(s)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func TestLeoRSCodecGoldenParity(t *testing.T) {
	testCases := []struct {
		numShares int
		shareSize int
		want      string
	}{
		{1, 64, "66bd4633ed6f71c4ecfa4763bf7ba1c8ec7612de9aa6c0578a7b675207c71e0b"},
		{2, 64, "ccc72f26f1123eb7b27034c305852524b27fc9085ef5d6ff0237c7124899557b"},
		{4, 64, "4e3c331923807deafbdf720491a59094740d381f18a38fa62d1a7a1835b4c81d"},
		{8, 512, "b10db91f9e314785ef69313dcc193927d1214a0ac4fbaefe43ba58a578a9310e"},
		{16, 512, "25aea7878a22158f5378ad9ff39436cd3504a2ae1eb843c16a1f11e6a05e3387"},
		{32, 512, "aa4ad5d8b761e951ef2c130e88ac9d01adfd00b814d110c0d1ed569a6e7ce74c"},
		{64, 512, "9f3cef88c609d0ceeaeaab5a317dd678176c169a6494f1c6f3daf84f19e2084e"},
		{128, 512, "dcfec504f3b92a7edd0a3bcb73a9b6c7c95fae484706f6bd3c2a0de1c54ca9a6"},
		// Leopard uses GF(2^16) for more than 256 total shares.
		{256, 512, "eafd50a36e58452a6a4835e29ff8298439e89327adc285670243b15af829c9b1"},
	}
	codec := NewLeoRSCodec()
	for _, tc := range testCases {
		t.Run(fmt.Sprintf("%d shares of %d bytes", tc.numShares, tc.shareSize), func(t *testing.T) {
			data := deterministicShares(tc.numShares, tc.shareSize)
			parity, err := codec.Encode(data)
			require.NoError(t, err)
			require.Len(t, parity, tc.numShares)
			assert.Equal(t, tc.want, hashShares(parity))
		})
	}
}

// TestLeoRSCodecGoldenParityShares pins every byte of a small parity output so
// that a failure shows which share changed.
func TestLeoRSCodecGoldenParityShares(t *testing.T) {
	data := deterministicShares(4, 64)
	parity, err := NewLeoRSCodec().Encode(data)
	require.NoError(t, err)

	want := []string{
		"1c1d910888fefbe6eb8485bb9e9808051819f498438184767b6a6b5b0e081d108889059c7e11140904fafbc5e0e68d809d9c1e0cd71510999485845c7076636e",
		"313c9f298e4e435657a5a19ab6b930352429ceb951a0adc6c7dade0326293431b4b91aacd0303d28294a4e755956a4a1b0bd9d3cd42528b8b9a4a095c9c6dbde",
		"525fae4631d6dbcacf4649655e5aa8a9bcb171d660c3ce5a5f424d83cecad7d62c21d0380b535e4f4ad2ddf1cace4746535efda81ebdb0dfdac7c8ae5a5e4342",
		"7b7ebc670be6e7faf76761447a7b1419040177f76ee2e36a6772741beaebfaf794915388d972736e63e2e4c1fffe6a677a7f8218810d0cfef3e6e0276f6e7f72",
	}
	got := make([]string, len(parity))
	for i, p := range parity {
		got[i] = hex.EncodeToString(p)
	}
	assert.Equal(t, want, got)
}

func TestLeoRSCodecDecodeRestoresGoldenData(t *testing.T) {
	codec := NewLeoRSCodec()
	data := deterministicShares(8, 512)
	parity, err := codec.Encode(data)
	require.NoError(t, err)

	// Keep exactly half of the shares: the minimum that Decode needs.
	all := append(append([][]byte{}, data...), parity...)
	partial := make([][]byte, len(all))
	for i := 1; i < len(all); i += 2 {
		partial[i] = all[i]
	}
	decoded, err := codec.Decode(partial)
	require.NoError(t, err)
	assert.Equal(t, all, decoded)
}

// goldenEDSShares returns width*width shares whose first namespaceSize bytes
// are sorted, as a valid original data square needs.
func goldenEDSShares(width, size, namespaceSize int) [][]byte {
	shares := deterministicShares(width*width, size)
	sort.SliceStable(shares, func(i, j int) bool {
		return bytes.Compare(shares[i][:namespaceSize], shares[j][:namespaceSize]) < 0
	})
	return shares
}

func hashRoots(rowRoots, colRoots [][]byte) string {
	return hashShares(append(append([][]byte{}, rowRoots...), colRoots...))
}

func TestExtendedDataSquareGoldenRoots(t *testing.T) {
	const namespaceSize = 29
	testCases := []struct {
		odsWidth int
		tree     string
		want     string
	}{
		{1, "default", "b8f8c61ee61014280f1e9fac161f26937ed3b0f38976a13147428cc26fbcfaf3"},
		{2, "default", "c2275b99ad5740edc9e84fd7ce4f92ebf81d5a7a82517bd72a25eb470208edc1"},
		{4, "default", "38432839f9fad709cc2c52d9c29eaf33202820d490e28cccefc53686bcc690e0"},
		{8, "default", "de9154cbc0c7d5b94ef6ce5fdcf073c4487a6079eb9735c154ecb8e2a1845614"},
		{1, "nmt", "a3f63f94e350a46464c29534b3fbf044aa0c0e01007c0a02e14852c7105ef4ff"},
		{2, "nmt", "c8da9f4cf8b193734cf6b23da5b0a78d90134eba9b39ffe4980f35320dfc011b"},
		{4, "nmt", "4fda785707c298182a5a9ff14a9399f0799aad65073702d3bfdcbd44df6b23af"},
		{8, "nmt", "c4c57f9d0298e5787e62fee80019fc1af4d6dda21f3f3e600722ebe8e357ef60"},
		{16, "nmt", "403c766fff60eed43d3cbd6037cd1c0d48ffbae88a55449d65bbcdf7307bec70"},
	}
	for _, tc := range testCases {
		t.Run(fmt.Sprintf("%s tree, ODS width %d", tc.tree, tc.odsWidth), func(t *testing.T) {
			treeFn := NewDefaultTree
			if tc.tree == "nmt" {
				treeFn = newErasuredNamespacedMerkleTreeConstructor(uint64(tc.odsWidth), nmt.NamespaceIDSize(namespaceSize), nmt.IgnoreMaxNamespace(true))
			}
			ods := goldenEDSShares(tc.odsWidth, 512, namespaceSize)
			eds, err := ComputeExtendedDataSquare(ods, NewLeoRSCodec(), treeFn)
			require.NoError(t, err)

			rowRoots, err := eds.RowRoots()
			require.NoError(t, err)
			colRoots, err := eds.ColRoots()
			require.NoError(t, err)
			assert.Equal(t, tc.want, hashRoots(rowRoots, colRoots))
		})
	}
}

// leopardCPUOptions lists encoder options that select each code path of
// klauspost/reedsolomon. Options for SIMD features that the CPU does not have
// change nothing, so all cases pass on every machine.
var leopardCPUOptions = []struct {
	name string
	opts []reedsolomon.Option
}{
	{"no GFNI", []reedsolomon.Option{reedsolomon.WithGFNI(false), reedsolomon.WithAVXGFNI(false)}},
	{"no AVX512", []reedsolomon.Option{reedsolomon.WithAVX512(false), reedsolomon.WithGFNI(false), reedsolomon.WithAVXGFNI(false)}},
	{"SSSE3 only", []reedsolomon.Option{reedsolomon.WithAVX512(false), reedsolomon.WithGFNI(false), reedsolomon.WithAVXGFNI(false), reedsolomon.WithAVX2(false)}},
	{"generic", []reedsolomon.Option{
		reedsolomon.WithAVX512(false), reedsolomon.WithGFNI(false), reedsolomon.WithAVXGFNI(false),
		reedsolomon.WithAVX2(false), reedsolomon.WithSSSE3(false), reedsolomon.WithSSE2(false),
		reedsolomon.WithNEON(false), reedsolomon.WithSVE(false),
	}},
}

// nonRepeatingShares returns count shares of size bytes. Each 32-byte block
// is SHA-256(count, size, share, block), so no block or Leopard chunk repeats.
// deterministicShares repeats every 256 bytes, which could hide a code path
// that reads the wrong chunk.
func nonRepeatingShares(count, size int) [][]byte {
	shares := make([][]byte, count)
	var counter [32]byte
	for i := range shares {
		shares[i] = make([]byte, size)
		for block := 0; block*sha256.Size < size; block++ {
			binary.BigEndian.PutUint64(counter[0:], uint64(count))
			binary.BigEndian.PutUint64(counter[8:], uint64(size))
			binary.BigEndian.PutUint64(counter[16:], uint64(i))
			binary.BigEndian.PutUint64(counter[24:], uint64(block))
			sum := sha256.Sum256(counter[:])
			copy(shares[i][block*sha256.Size:], sum[:])
		}
	}
	return shares
}

// TestLeoRSCodecGoldenParityAllCPUPaths checks that every SIMD code path of
// klauspost/reedsolomon gives the parity that LeoRSCodec gives. If two code
// paths differ, nodes on different CPUs compute different data roots. The
// sizes cover the Leopard GF(2^8) and GF(2^16) fields and the largest original
// data square width that celestia-app uses (512).
func TestLeoRSCodecGoldenParityAllCPUPaths(t *testing.T) {
	testCases := []struct {
		numShares int
		shareSize int
		want      string
	}{
		{4, 64, "801397c16f93c938b055db875757b6df5002caa2cd45cd9c3314184d12818d39"},
		{128, 512, "1d79a13979c7fd6a135f930b3ee0683cca1645fcb85e00bd76d791d52f52cf8b"},
		{256, 512, "5dba5235b6ada9a32b365c680b60c4bc3ed66e64bd97caaf6c046f5d082aa12b"},
		{512, 512, "706260fc2428e95fcdea9a145c34c88bc64a226029bcb890af9f5a03c92d032b"},
	}
	codec := NewLeoRSCodec()
	for _, tc := range testCases {
		data := nonRepeatingShares(tc.numShares, tc.shareSize)
		parity, err := codec.Encode(data)
		require.NoError(t, err)
		require.Equal(t, tc.want, hashShares(parity), "LeoRSCodec, %d shares", tc.numShares)

		for _, cpu := range leopardCPUOptions {
			t.Run(fmt.Sprintf("%d shares/%s", tc.numShares, cpu.name), func(t *testing.T) {
				opts := append([]reedsolomon.Option{reedsolomon.WithLeopardGF(true)}, cpu.opts...)
				enc, err := reedsolomon.New(tc.numShares, tc.numShares, opts...)
				require.NoError(t, err)
				shards := make([][]byte, 2*tc.numShares)
				copy(shards, nonRepeatingShares(tc.numShares, tc.shareSize))
				for i := tc.numShares; i < len(shards); i++ {
					shards[i] = make([]byte, tc.shareSize)
				}
				require.NoError(t, enc.Encode(shards))
				assert.Equal(t, tc.want, hashShares(shards[tc.numShares:]))
			})
		}
	}
}
