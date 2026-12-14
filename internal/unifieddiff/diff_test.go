package unifieddiff

import (
	"strings"
	"testing"
)

func TestDiff_Write(t *testing.T) {
	tests := []struct {
		name string
		a, b string
		want string
	}{
		{
			name: "equal texts give no diff",
			a:    "x\ny\n",
			b:    "x\ny\n",
			want: "",
		},
		{
			name: "one changed line with context",
			a:    "1\n2\n3\n4\n5\n",
			b:    "1\n2\nthree\n4\n5\n",
			want: "--- f.orig\n+++ f\n@@ -2,3 +2,3 @@\n 2\n-3\n+three\n 4\n",
		},
		{
			name: "changes far apart make two hunks",
			a:    "1\n2\n3\n4\n5\n6\n7\n",
			b:    "one\n2\n3\n4\n5\n6\nseven\n",
			want: "--- f.orig\n+++ f\n@@ -1,2 +1,2 @@\n-1\n+one\n 2\n@@ -6,2 +6,2 @@\n 6\n-7\n+seven\n",
		},
		{
			name: "changes near each other make one hunk",
			a:    "1\n2\n3\n4\n",
			b:    "one\n2\n3\nfour\n",
			want: "--- f.orig\n+++ f\n@@ -1,4 +1,4 @@\n-1\n+one\n 2\n 3\n-4\n+four\n",
		},
		{
			name: "added lines into an empty text",
			a:    "",
			b:    "x\n",
			want: "--- f.orig\n+++ f\n@@ -0,0 +1,1 @@\n+x\n",
		},
		{
			name: "removed lines",
			a:    "x\ny\n",
			b:    "x\n",
			want: "--- f.orig\n+++ f\n@@ -1,2 +1,1 @@\n x\n-y\n",
		},
		{
			name: "a missing line feed at the end",
			a:    "x\ny",
			b:    "x\ny\n",
			want: "--- f.orig\n+++ f\n@@ -1,2 +1,2 @@\n x\n-y\n\\ No newline at end of file\n+y\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out strings.Builder
			d := Diff{Context: 1}
			if err := d.Write(&out, "f", []byte(tt.a), []byte(tt.b)); err != nil {
				t.Fatalf("Write() error = %v", err)
			}
			if out.String() != tt.want {
				t.Errorf("Write() =\n%s\nwant:\n%s", out.String(), tt.want)
			}
		})
	}
}
