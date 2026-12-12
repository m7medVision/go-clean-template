package antdb

// Retryable reports whether Open tries again after err.
func Retryable(err error) bool {
	return retryable(err)
}
