// Package semver compares versions of Node
package semver

import (
	"regexp"
	"strconv"
)

var numbers = regexp.MustCompile(`\d+`)

// Older compares versions such as v22.1.0 and 20.9
func Older(have, want string) bool {
	a, b := numbers.FindAllString(have, 3), numbers.FindAllString(want, 3)
	for i := range b {
		x := 0
		if i < len(a) {
			x, _ = strconv.Atoi(a[i])
		}
		if y, _ := strconv.Atoi(b[i]); x != y {
			return x < y
		}
	}
	return false
}
