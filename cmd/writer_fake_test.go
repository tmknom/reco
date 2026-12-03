package cmd

// failingWriter は、どの書き込みにも err で失敗する。
type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) {
	return 0, w.err
}
