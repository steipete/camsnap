package cli

import (
	"io"
	"os"

	"github.com/mattn/go-isatty"
	"github.com/muesli/termenv"
)

type styler struct {
	OK, Warn, Err func(string) string
}

func newStyler(w io.Writer) styler {
	out, ok := w.(*os.File)
	if !ok || !isatty.IsTerminal(out.Fd()) {
		plain := func(s string) string { return s }
		return styler{OK: plain, Warn: plain, Err: plain}
	}
	p := termenv.ColorProfile()
	return styler{
		OK:   termenv.String().Foreground(p.Color("#4caf50")).Styled,
		Warn: termenv.String().Foreground(p.Color("#ff9800")).Styled,
		Err:  termenv.String().Foreground(p.Color("#e53935")).Styled,
	}
}
