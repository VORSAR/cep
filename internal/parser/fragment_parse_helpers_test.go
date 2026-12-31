package parser

// The rule-fragment check's kinds and entry points: each kind a marker names, the real grammar's production it
// parses at, and parseFragment, which parses a fragment there and lowers it, naming the stage a failure is at.

import (
	"errors"
	"fmt"
	"sync"

	"github.com/alecthomas/participle/v2"
	"github.com/alecthomas/participle/v2/lexer"
)

// fragmentKind names the production of the real grammar a quoted fragment parses at. A marker carries it:
// <!--cep:<kind>-->, <!--cep-meta:<kind>-->, <!--cep-invalid:<kind>-->, or a fence tag cep-<kind>.
type fragmentKind string

// The kinds: one per grammar production a quoted span can stand for, and one per clause with no production of its
// own.
const (
	kindProgram    fragmentKind = "program"
	kindTrivia     fragmentKind = "trivia"
	kindStatements fragmentKind = "statements"
	kindRule       fragmentKind = "rule"
	kindBody       fragmentKind = "body"
	kindPattern    fragmentKind = "patternbody"
	kindChain      fragmentKind = "chain"
	kindChainElem  fragmentKind = "chainelem"
	kindPosElem    fragmentKind = "poselem"
	kindStep       fragmentKind = "step"
	kindSource     fragmentKind = "source"
	kindWithin     fragmentKind = "within"
	kindAfterMatch fragmentKind = "aftermatch"
	kindLate       fragmentKind = "late"
	kindRate       fragmentKind = "rate"
	kindFor        fragmentKind = "for"
	kindPartition  fragmentKind = "partition"
	kindPartKeys   fragmentKind = "partkeys"
	kindPartKey    fragmentKind = "partkey"
	kindExpr       fragmentKind = "expr"
	kindDuration   fragmentKind = "duration"
	kindTimeClause fragmentKind = "timeclause"
	kindWindowKind fragmentKind = "windowkind"
	kindSelect     fragmentKind = "select"
	kindAnnotation fragmentKind = "annotation"
	kindExtra      fragmentKind = "extra"
	kindGivenSec   fragmentKind = "givensec"
	kindRecord     fragmentKind = "record"
	kindIdle       fragmentKind = "idle"
	kindTTL        fragmentKind = "ttl"
	kindRuleHead   fragmentKind = "rulehead"
	kindIntent     fragmentKind = "intent"
	kindFrom       fragmentKind = "from"
	kindWindow     fragmentKind = "window"
	kindPrimaryKey fragmentKind = "primarykey"
	kindKeyList    fragmentKind = "keylist"
)

// invalidExample is one entry of tools/allowlists/fragments.json as the fragment test reads it: a documented-invalid
// span, the document holding it, and the stage it must fail at ("grammar", "lowering" or "validator").
type invalidExample struct {
	File, Span, Stage string
}

var errFragmentNotBuilt = errors.New("not built yet")

// The stages a fragment fails at, and the stages the register may list.
const (
	stageGrammar   = "grammar"
	stageLowering  = "lowering"
	stageValidator = "validator"
)

// fragError is a fragment's failure: the kind it was parsed at, the stage, and the parser's or lowerer's own
// position and message (never parseError's catalogue rewording).
type fragError struct {
	kind  fragmentKind
	stage string
	pos   Position
	msg   string
}

func (e *fragError) Error() string {
	return fmt.Sprintf("%s %d:%d: %s", e.kind, e.pos.Line, e.pos.Column, e.msg)
}

// fragmentOptions are Parse's lexer and lookahead, so a fragment is read exactly as a whole file is.
func fragmentOptions() []participle.Option {
	return []participle.Option{participle.Lexer(definition{Definition: rules}), participle.UseLookahead(2)}
}

// fragRunner parses a fragment's code tokens at one production and lowers it where the lowerer takes that sub-tree.
type fragRunner func(code []Token) *fragError

// entryOf builds the production T's parser once; low, when not nil, lowers the tree.
func entryOf[T any](low func(*lowerer, *T)) func() fragRunner {
	return sync.OnceValue(func() fragRunner {
		g := participle.MustBuild[T](fragmentOptions()...)
		return func(code []Token) *fragError {
			peek, err := lexer.Upgrade(&sliceLexer{toks: code})
			if err != nil {
				return grammarFault(err)
			}
			tree, err := g.ParseFromLexer(peek)
			if err != nil {
				return grammarFault(err)
			}
			if low == nil {
				return nil
			}
			l := &lowerer{}
			low(l, tree)
			if l.err != nil {
				return &fragError{stage: stageLowering, pos: l.err.pos, msg: l.err.code + " " + l.err.msg}
			}
			return nil
		}
	})
}

func grammarFault(err error) *fragError {
	if pe, ok := errors.AsType[participle.Error](err); ok {
		return &fragError{stage: stageGrammar, pos: pe.Position(), msg: pe.Message()}
	}
	return &fragError{stage: stageGrammar, pos: Position{Line: 1, Column: 1}, msg: err.Error()}
}

// fragStatements is one or more statements without the pragma: the statements kind.
type fragStatements struct {
	Statements []*Statement `parser:"@@+"`
}

// fragEntries maps every kind but trivia to its production; trivia is read by the lexer alone.
var fragEntries = map[fragmentKind]func() fragRunner{
	kindProgram: entryOf(func(l *lowerer, p *Program) {
		if _, err := lower(p); err != nil {
			l.err = err
		}
	}),
	kindStatements: entryOf[fragStatements](nil),
	kindRule:       entryOf(func(l *lowerer, r *RuleDecl) { l.rule(r) }),
	kindBody:       entryOf(func(l *lowerer, b *Body) { l.body(b) }),
	kindPattern:    entryOf[PatternBody](nil),
	kindChain:      entryOf[PatternChain](nil),
	kindChainElem:  entryOf[ChainElem](nil),
	kindPosElem:    entryOf[PosElem](nil),
	kindStep:       entryOf[Step](nil),
	kindSource:     entryOf[Source](nil),
	kindWithin:     entryOf[WithinClause](nil),
	kindAfterMatch: entryOf[AfterMatchClause](nil),
	kindLate:       entryOf[LateEventsClause](nil),
	kindRate:       entryOf[RateClause](nil),
	kindFor:        entryOf[ForBound](nil),
	kindPartition:  entryOf[Partition](nil),
	kindPartKeys:   entryOf[PartitionKeys](nil),
	kindPartKey:    entryOf[PartKey](nil),
	kindExpr:       entryOf(func(l *lowerer, e *Expr) { l.wholeExpr(e) }),
	kindDuration:   entryOf(func(l *lowerer, d *Duration) { l.duration(d) }),
	kindTimeClause: entryOf[TimeClause](nil),
	kindWindowKind: entryOf[WindowKind](nil),
	kindSelect:     entryOf[SelectClause](nil),
	kindAnnotation: entryOf[Annotation](nil),
	kindExtra:      entryOf[Extra](nil),
	kindGivenSec:   entryOf[GivenSec](nil),
	kindRecord:     entryOf[Record](nil),
	kindIdle:       entryOf[IdleClause](nil),
	kindTTL:        entryOf[TTLClause](nil),
	kindRuleHead:   entryOf[RuleHead](nil),
	kindIntent:     entryOf[IntentClause](nil),
	kindFrom:       entryOf[PatternHead](nil),
	kindWindow:     entryOf[WindowClause](nil),
	kindPrimaryKey: entryOf[PrimaryKeyClause](nil),
	kindKeyList:    entryOf[KeyList](nil),
}

func knownKind(k fragmentKind) bool {
	_, ok := fragEntries[k]
	return ok || k == kindTrivia
}

// parseFragment parses src at kind through the real grammar's production for it — trailing tokens refused, then
// lowered where the lowerer takes that sub-tree — and gives participle's own message and position; nil when it parses.
func parseFragment(kind fragmentKind, src string) error {
	if !knownKind(kind) {
		return fmt.Errorf("unknown kind %s", kind)
	}
	code, trivia, err := lexAll("", src)
	if err != nil {
		e := grammarFault(err)
		e.kind = kind
		return e
	}
	if kind == kindTrivia {
		if len(code) != 0 {
			return &fragError{kind: kind, stage: stageGrammar, pos: code[0].Pos,
				msg: fmt.Sprintf("unexpected token %q (expected a comment)", code[0].Value)}
		}
		if len(trivia) == 0 {
			return &fragError{kind: kind, stage: stageGrammar, pos: Position{Line: 1, Column: 1}, msg: "no comment"}
		}
		return nil
	}
	if e := fragEntries[kind]()(code); e != nil {
		e.kind = kind
		return e
	}
	return nil
}

func stageOf(err error) string {
	if e, ok := errors.AsType[*fragError](err); ok {
		return e.stage
	}
	return stageGrammar
}
