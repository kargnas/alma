package nupdate

import "testing"

// kargnas/alma-releases numbers the fork's releases <upstream version>.<n>
// (its README). Each must compare above the build it replaces: the release
// before it, and a local build of the same upstream version.
func TestForkReleaseVersionsCompareUpward(t *testing.T) {
	for _, c := range []struct{ older, newer string }{
		{"0.4.3098", "0.4.3098.1"},
		{"0.4.3098.1", "0.4.3098.2"},
		{"0.4.3098.9", "0.4.3098.10"},
		{"0.4.3098.12", "0.4.3140.1"},
		{"0.4.3098.12", "0.4.3140"},
		{"0.4.3140", "0.4.3140.1"},
		{"0.4.9999.1", "0.5.0.1"},
	} {
		if Compare(c.newer, c.older) <= 0 || Compare(c.older, c.newer) >= 0 {
			t.Errorf("%s is not above %s", c.newer, c.older)
		}
	}
}
