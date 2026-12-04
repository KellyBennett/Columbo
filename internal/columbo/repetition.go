package columbo

import (
	"go/token"
	"slices"
	"strings"
)

const (
	repetitionCheck      = "EC-2"
	repetitionAsk        = "Is the code free of repetition?"
	extractFunction      = "Extract Function."
	parameterizeFunction = "Parameterize Function."
)

type spelledToken struct {
	tok  token.Token
	text string
}

func (a *engine) repetitionFailure(s Source, cure string) Failure {
	s = a.fromOwner(s)
	return Failure{Check: repetitionCheck, Ask: repetitionAsk, Source: s, Quote: a.fileAt(s.File).quote(s), Cure: cure}
}

func (a *engine) fromOwner(s Source) Source {
	if s.Declaration == nil {
		return s
	}
	f := a.fileAt(s.File)
	for _, d := range a.declarations {
		if d.ref() == *s.Declaration {
			if start := f.tf.Offset(d.syntax.span.Pos()); start > s.StartOffset {
				clamped := f.receipt(s.Kind, d.syntax.span.Pos(), f.tf.Pos(s.EndOffset), s.Detail)
				clamped.Declaration = s.Declaration
				return clamped
			}
		}
	}
	return s
}

func (a *engine) fileAt(rel string) *file {
	for _, f := range a.files {
		if f.rel == rel {
			return f
		}
	}
	return nil
}

func (f *file) quote(s Source) string {
	for line := range strings.SplitSeq(string(f.data[s.StartOffset:s.EndOffset]), "\n") {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func (a *engine) repetitionCure(sources []Source) string {
	first := a.spelledTokens(sources[0])
	literalsDiffer := false
	for _, s := range sources[1:] {
		differ, ok := onlyLiteralsDiffer(first, a.spelledTokens(s))
		if !ok {
			return extractFunction
		}
		literalsDiffer = literalsDiffer || differ
	}
	if literalsDiffer {
		return parameterizeFunction
	}
	return extractFunction
}

func onlyLiteralsDiffer(first, other []spelledToken) (differ, ok bool) {
	if len(first) != len(other) {
		return false, false
	}
	for i := range first {
		switch {
		case first[i] == other[i]:
		case first[i].tok == other[i].tok && first[i].tok.IsLiteral() && first[i].tok != token.IDENT:
			differ = true
		default:
			return false, false
		}
	}
	return differ, true
}

func (a *engine) spelledTokens(s Source) []spelledToken {
	f := a.fileAt(s.File)
	names := a.declarationNames(f)
	start, end := f.tf.Pos(s.StartOffset), f.tf.Pos(s.EndOffset)
	out := []spelledToken{}
	for _, t := range f.tokens {
		if t.pos < start || t.pos >= end || t.tok == token.COMMENT || t.tok == token.SEMICOLON || slices.Contains(names, t.pos) {
			continue
		}
		out = append(out, spelledToken{t.tok, string(f.data[f.tf.Offset(t.pos):f.tf.Offset(t.end)])})
	}
	return out
}

func (a *engine) declarationNames(f *file) []token.Pos {
	names := []token.Pos{}
	for _, d := range a.declarations {
		if d.file == f && d.syntax.name != nil {
			names = append(names, d.syntax.name.Pos())
		}
	}
	return names
}
