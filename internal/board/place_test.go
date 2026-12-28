package board

import "testing"

func TestWithin(t *testing.T) {
	for path, want := range map[string]bool{"/a/b": true, "/a/b/c": true, "/a/bc": false, "/a": false, "": false, "/a/b/../c": false} {
		if within("/a/b", path) != want {
			t.Errorf("%q in /a/b: want %v", path, want)
		}
	}
}
