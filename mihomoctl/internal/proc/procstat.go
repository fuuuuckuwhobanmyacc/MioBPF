package proc

// statIsZombie reports whether the state field of a /proc/<pid>/stat line is
// Z (zombie) or X (dead). The comm field may contain spaces and parentheses,
// so everything before the last ')' must be ignored.
func statIsZombie(stat []byte) bool {
	i := -1
	for j := len(stat) - 1; j >= 0; j-- {
		if stat[j] == ')' {
			i = j
			break
		}
	}
	if i < 0 {
		return false
	}
	j := i + 1
	for j < len(stat) && (stat[j] == ' ' || stat[j] == '\t') {
		j++
	}
	if j >= len(stat) {
		return false
	}
	return stat[j] == 'Z' || stat[j] == 'X'
}
