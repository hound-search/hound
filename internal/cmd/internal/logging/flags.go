package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/kellegous/poop"
	"github.com/lmittmann/tint"
	"github.com/mattn/go-isatty"
	"github.com/spf13/pflag"
)

type Flags struct {
	Level  Level
	To     To
	Format Format
}

func (f Flags) WithLevel(level slog.Level) Flags {
	f.Level.Level = level
	return f
}

func (f Flags) WithDestination(to To) Flags {
	f.To = to
	return f
}

func (f Flags) WithFormat(format Format) Flags {
	f.Format = format
	return f
}

func DefaultFlags() Flags {
	return Flags{
		Level:  Level{Level: slog.LevelInfo},
		To:     DestStderr,
		Format: FormatText,
	}
}

func (f *Flags) Register(fs *pflag.FlagSet) {
	levels := []string{
		slog.LevelDebug.String(),
		slog.LevelInfo.String(),
		slog.LevelWarn.String(),
		slog.LevelError.String(),
	}

	fs.Var(
		&f.Level,
		"log.level",
		fmt.Sprintf("log level (%s)", strings.Join(levels, ", ")))
	fs.Var(
		&f.To,
		"log.to",
		fmt.Sprintf("log destination (%s, %s)", DestStdout, DestStderr))
	fs.Var(
		&f.Format,
		"log.format",
		fmt.Sprintf("log format (%s, %s)", FormatText, FormatJSON))
}

func (f *Flags) Logger() *slog.Logger {
	return slog.New(f.Format.handlerFor(f.To.writer(), f.Level.Level))
}

type To string

const (
	DestStdout To = "stdout"
	DestStderr To = "stderr"
)

func (t To) writer() io.Writer {
	switch t {
	case DestStdout:
		return os.Stdout
	case DestStderr:
		return os.Stderr
	default:
		panic("invalid destination")
	}
}

func (d To) String() string {
	return string(d)
}

func (d To) Valid() bool {
	return d == DestStdout || d == DestStderr
}

func (d *To) Set(v string) error {
	parsed, err := ParseTo(v)
	if err != nil {
		return poop.Chain(err)
	}
	*d = parsed
	return nil
}

func (d To) Type() string {
	return "string"
}

func ParseTo(v string) (To, error) {
	d := To(v)
	if !d.Valid() {
		return "", poop.Newf("invalid to: %s", v)
	}
	return d, nil
}

type Format string

const (
	FormatText Format = "text"
	FormatJSON Format = "json"
)

func (f Format) handlerFor(w io.Writer, level slog.Level) slog.Handler {
	switch f {
	case FormatText:
		// Tint enables color by default. Keep the existing text format when redirected.
		if file, ok := w.(*os.File); ok && isatty.IsTerminal(file.Fd()) {
			return tint.NewTextHandler(w, &tint.Options{Level: level})
		}
		return slog.NewTextHandler(w, &slog.HandlerOptions{Level: level})
	case FormatJSON:
		return slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	default:
		panic(fmt.Sprintf("invalid format: %s", f))
	}
}

func (f Format) String() string {
	return string(f)
}

func (f Format) Valid() bool {
	return f == FormatText || f == FormatJSON
}

func (f *Format) Set(v string) error {
	parsed, err := ParseFormat(v)
	if err != nil {
		return poop.Chain(err)
	}
	*f = parsed
	return nil
}

func (f Format) Type() string {
	return "string"
}

func ParseFormat(v string) (Format, error) {
	f := Format(v)
	if !f.Valid() {
		return "", poop.Newf("invalid format: %s", v)
	}
	return f, nil
}

type Level struct {
	slog.Level
}

func (l *Level) Set(v string) error {
	return poop.Chain(l.UnmarshalText([]byte(v)))
}

func (l Level) Type() string {
	return "string"
}
