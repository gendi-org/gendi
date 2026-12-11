package unifieddiff

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// Diff writes the difference between two texts in unified format.
type Diff struct {
	// Context is the number of unchanged lines before and after each change.
	Context int
}

// script returns a shortest edit script that turns a into b. It uses the
// greedy algorithm from "An O(ND) Difference Algorithm and Its Variations" by
// Myers. It keeps a copy of the frontier for each D to walk back.
func (Diff) script(a, b []string) []diffOp {
	n, m := len(a), len(b)
	off := n + m + 1
	v := make([]int, 2*off+1)
	var trace [][]int
search:
	for d := range n + m + 1 {
		trace = append(trace, slices.Clone(v))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				break search
			}
		}
	}

	var ops []diffOp
	x, y := n, m
	for d, v := range slices.Backward(trace) {
		k := x - y
		prevK := k - 1
		if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
			prevK = k + 1
		}
		prevX := v[off+prevK]
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			ops = append(ops, diffOp{kind: diffKeep, text: a[x-1]})
			x--
			y--
		}
		if d == 0 {
			break
		}
		if x == prevX {
			ops = append(ops, diffOp{kind: diffAdd, text: b[y-1]})
			y--
		} else {
			ops = append(ops, diffOp{kind: diffRemove, text: a[x-1]})
			x--
		}
	}
	slices.Reverse(ops)
	return ops
}

// Write writes the diff of a and b under the name of the file. The headers
// name the old text name.orig, as gofmt does. It writes nothing when the
// texts are equal.
func (d Diff) Write(w io.Writer, name string, a, b []byte) error {
	oldLines := slices.Collect(strings.Lines(string(a)))
	newLines := slices.Collect(strings.Lines(string(b)))
	ops := d.script(oldLines, newLines)

	// A hunk is a range of ops: the changes and the context around them.
	// Ranges that touch or overlap make one hunk.
	var hunks [][2]int
	for i, op := range ops {
		if op.kind == diffKeep {
			continue
		}
		lo, hi := max(0, i-d.Context), min(len(ops), i+d.Context+1)
		if n := len(hunks); n > 0 && lo <= hunks[n-1][1] {
			hunks[n-1][1] = hi
			continue
		}
		hunks = append(hunks, [2]int{lo, hi})
	}
	if len(hunks) == 0 {
		return nil
	}

	var out strings.Builder
	fmt.Fprintf(&out, "--- %s.orig\n+++ %s\n", name, name)
	oldLine, newLine, next := 0, 0, 0
	for _, h := range hunks {
		for ; next < h[0]; next++ {
			oldLine++
			newLine++
		}
		oldLen, newLen := 0, 0
		for _, op := range ops[h[0]:h[1]] {
			if op.kind != diffAdd {
				oldLen++
			}
			if op.kind != diffRemove {
				newLen++
			}
		}
		// A range with no lines names the line before it.
		oldStart, newStart := oldLine+1, newLine+1
		if oldLen == 0 {
			oldStart--
		}
		if newLen == 0 {
			newStart--
		}
		fmt.Fprintf(&out, "@@ -%d,%d +%d,%d @@\n", oldStart, oldLen, newStart, newLen)
		for _, op := range ops[h[0]:h[1]] {
			out.WriteByte(byte(op.kind))
			out.WriteString(op.text)
			if !strings.HasSuffix(op.text, "\n") {
				out.WriteString("\n\\ No newline at end of file\n")
			}
		}
		oldLine += oldLen
		newLine += newLen
		next = h[1]
	}
	_, err := io.WriteString(w, out.String())
	return err
}
