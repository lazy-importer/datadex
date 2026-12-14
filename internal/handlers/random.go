package handlers

import "math/rand/v2"

// randomInt returns a randomly-seeded index in [0,n) using math/rand/v2.
func randomInt(n int) int {
	if n <= 0 {
		return 0
	}
	return rand.IntN(n)
}
