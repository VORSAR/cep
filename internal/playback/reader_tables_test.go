package playback_test

// A table's rows read back from a recording: the replay's tables and alerts are the live run's whatever a column is
// called, text_invisibles included. That name is the engine's only on an event, where a payload value under it is
// ignored; in a table it is a column like any other.

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/vorsar/cep/internal/event"
	"github.com/vorsar/cep/internal/plan"
	"github.com/vorsar/cep/internal/playback"
	"github.com/vorsar/cep/internal/runtime"
	"github.com/vorsar/cep/internal/table"
)

// tableWrite is one write of one row: a whole row for a put, the key's values in key order for a delete.
type tableWrite struct {
	op   runtime.TableOp
	row  []event.Value
	want string // every row the table holds after the write, in the order of the case's keys
}

// tableColumnCase is a table T, a rule that reads it, and writes to it.
type tableColumnCase struct {
	name   string
	table  string // T's declaration
	from   string // the rule's from clause
	keys   [][]event.Value
	writes []tableWrite
	alerts string // the events that alert: the number of the writes before each, and its letter
}

func boolValue(b bool) event.Value { return event.Value{Kind: event.TBool, B: b} }

func intValue(n int64) event.Value { return event.Value{Kind: event.TInt, I: n} }

func nullValue(ty event.Type) event.Value { return event.Value{Kind: ty, Null: true} }

// tableColumnCases are tables with a column named text_invisibles. After each write two events ask the rule about T:
// a, with the bool true and the string 'a', and b, with false and 'b'.
func tableColumnCases() []tableColumnCase {
	const put, del = runtime.TablePut, runtime.TableDelete
	a, b, yes, no := ldStr("a"), ldStr("b"), boolValue(true), boolValue(false)
	noFlag, noText := nullValue(event.TBool), nullValue(event.TString)
	type row = []event.Value
	return []tableColumnCase{
		{name: "a bool key", table: "(text_invisibles bool, n int) primary key (text_invisibles)", from: "S[flag in T]",
			keys: [][]event.Value{{yes}, {no}},
			writes: []tableWrite{{put, row{yes, intValue(1)}, "true,1"}, {put, row{no, intValue(2)}, "true,1 false,2"},
				{put, row{yes, intValue(3)}, "true,3 false,2"}, {del, row{yes}, "false,2"}, {del, row{no}, ""}},
			alerts: "1a 2a 2b 3a 3b 4b"},
		{name: "a string key", table: "(n int, text_invisibles string) primary key (text_invisibles)", from: "S[text in T]",
			keys: [][]event.Value{{a}, {b}},
			writes: []tableWrite{{put, row{intValue(1), a}, `1,"a"`}, {put, row{intValue(2), b}, `1,"a" 2,"b"`},
				{put, row{intValue(3), a}, `3,"a" 2,"b"`}, {del, row{a}, `2,"b"`}, {del, row{b}, ""}},
			alerts: "1a 2a 2b 3a 3b 4b"},
		{name: "a key of two columns in another order than they are declared",
			table: "(text_invisibles bool, n int, name string) primary key (name, text_invisibles)", from: "S",
			keys: [][]event.Value{{a, yes}, {a, no}, {b, yes}},
			writes: []tableWrite{{put, row{yes, intValue(1), a}, `true,1,"a"`},
				{put, row{no, intValue(2), a}, `true,1,"a" false,2,"a"`},
				{put, row{yes, intValue(3), b}, `true,1,"a" false,2,"a" true,3,"b"`},
				{del, row{a, yes}, `false,2,"a" true,3,"b"`}, {del, row{b, yes}, `false,2,"a"`}},
			alerts: "1a 1b 2a 2b 3a 3b 4a 4b 5a 5b"},
		{name: "an optional bool that is no key",
			table: "(name string, text_invisibles bool optional) primary key (name)", from: "S[text in T]", keys: [][]event.Value{{a}, {b}},
			writes: []tableWrite{{put, row{a, yes}, `"a",true`}, {put, row{b, noFlag}, `"a",true "b",null`},
				{put, row{a, no}, `"a",false "b",null`}, {del, row{b}, `"a",false`}},
			alerts: "1a 2a 2b 3a 3b 4a"},
		{name: "an optional string that is no key",
			table: "(name string, text_invisibles string optional) primary key (name)", from: "S[text in T]", keys: [][]event.Value{{a}, {b}},
			writes: []tableWrite{{put, row{a, noText}, `"a",null`}, {put, row{b, a}, `"a",null "b","a"`},
				{put, row{a, b}, `"a","b" "b","a"`}, {del, row{b}, `"a","b"`}},
			alerts: "1a 2a 2b 3a 3b 4a"},
	}
}

// program is the case's table and rule: each event the from clause keeps alerts with its id.
func (c tableColumnCase) program() string {
	return "language cep/0.1;\n\nstream S (id string, flag bool, text string)\n  time arrival;\n\ntable T " + c.table +
		";\n\nstream O (id string, ts timestamp);\n\nrule Asks\n  intent 'The events the table lets through.'\n  from " +
		c.from + "\n  select id\n  insert into O;\n"
}

// rowsByKey is every row of v as JSON values in declaration order, the rows in the order of keys. A row under none of
// the keys is named by its count.
func rowsByKey(t testing.TB, v *table.Version, keys [][]event.Value) string {
	t.Helper()
	var rows []string
	for _, k := range keys {
		row, ok := v.Get(k)
		if !ok {
			continue
		}
		cols := make([]string, len(row))
		for i, x := range row {
			text, err := playback.AppendValue(nil, x)
			if err != nil {
				t.Fatalf("AppendValue(%+v): %v", x, err)
			}
			cols[i] = string(text)
		}
		rows = append(rows, strings.Join(cols, ","))
	}
	if other := v.Len() - len(rows); other != 0 {
		rows = append(rows, fmt.Sprintf("and %d rows under other keys", other))
	}
	return strings.Join(rows, " ")
}

// tableRun is one run of a case: T's rows after each write, and the alerts in their AppendEvent form.
type tableRun struct {
	rows   []string
	alerts []string
}

// writeLive runs c live on one shard, with the two events after each write, and returns the run and its recording.
func (c tableColumnCase) writeLive(t *testing.T, p *plan.App) (run tableRun, recording string) {
	t.Helper()
	w := &memoryRecording{}
	live := startLive(t, p, 1, newSteppingClock(ldT0, ldSec).now, playback.NewRecorder(w, p))
	for i, tw := range c.writes {
		if err := live.r.TableWrite(live.ctx, 0, 0, tw.op, [][]event.Value{tw.row}); err != nil {
			t.Fatalf("write %d: %v", i+1, err)
		}
		run.rows = append(run.rows, rowsByKey(t, live.tables.Table(0).CurrentVersion(), c.keys))
		live.payload(0, fmt.Sprintf(`{"id":"%da","flag":true,"text":"a"}`, i+1))
		live.payload(0, fmt.Sprintf(`{"id":"%db","flag":false,"text":"b"}`, i+1))
	}
	run.alerts = live.finish().outs[streamIndex(t, p, "O")]
	return run, w.text()
}

// replay runs a recording of c.
func (c tableColumnCase) replay(t *testing.T, p *plan.App, recording string) (run tableRun) {
	t.Helper()
	outs, steps := replayWithLines(t, p, recording)
	for _, o := range outs {
		run.alerts = append(run.alerts, renderOutput(t, p, o.Ev))
	}
	for _, s := range steps {
		if s.Kind == playback.StepTable {
			run.rows = append(run.rows, rowsByKey(t, s.Tables.Table(0), c.keys))
		}
	}
	return run
}

// TestReplayKeepsATableColumnNamedTextInvisibles: a table with a column named text_invisibles holds the same rows after
// each write in the live run and in the replay of its recording, and the rule that reads it alerts for the same events,
// byte for byte. The recording is replayed as it was written and with the column's name spelt with an escape.
func TestReplayKeepsATableColumnNamedTextInvisibles(t *testing.T) {
	t.Parallel()
	for _, c := range tableColumnCases() {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := buildProgram(t, "columns.cep", c.program())
			live, recording := c.writeLive(t, p)
			for i, tw := range c.writes {
				if live.rows[i] != tw.want {
					t.Errorf("live, after write %d the table holds %q; want %q", i+1, live.rows[i], tw.want)
				}
			}
			ids := make([]string, len(live.alerts))
			for i, line := range live.alerts {
				ids[i] = attrOf(line, "id")
			}
			if got := strings.Join(ids, " "); got != c.alerts {
				t.Errorf("live, the events %q alert; want %q", got, c.alerts)
			}
			escaped := strings.ReplaceAll(recording, `"text_invisibles"`, `"text\u005finvisibles"`)
			if escaped == recording {
				t.Fatalf("the recording names no column text_invisibles:\n%s", recording)
			}
			for _, log := range []string{recording, escaped} {
				replayed := c.replay(t, p, log)
				if !slices.Equal(replayed.rows, live.rows) {
					t.Errorf("replayed, the table holds %q after each write; live %q\nrecording:\n%s", replayed.rows, live.rows, log)
				}
				if !slices.Equal(replayed.alerts, live.alerts) {
					t.Errorf("replayed, the alerts are %q; live %q\nrecording:\n%s", replayed.alerts, live.alerts, log)
				}
			}
		})
	}
}

// tableHistories are all the sequences of one to three writes drawn from four: a put and a delete of each bool key.
// A write is its number: 0 and 1 put false and true, 2 and 3 delete them.
func tableHistories() [][]int {
	var all [][]int
	last := [][]int{nil}
	for range 3 {
		var longer [][]int
		for _, h := range last {
			for w := range 4 {
				longer = append(longer, append(slices.Clone(h), w))
			}
		}
		all, last = append(all, longer...), longer
	}
	return all
}

// historyLog is a log that makes h's writes to the table T, whose bool key is column, and the rows T holds at its end,
// worked out from h alone. A put's n is its place in the history.
func historyLog(column string, h []int) (log, rows string) {
	last := map[bool]string{} // each key's row, from its last put that no later delete took away
	var b strings.Builder
	for i, w := range h {
		key := w%2 == 1
		if w < 2 {
			last[key] = fmt.Sprintf("%t,%d", key, i+1)
			fmt.Fprintf(&b, `{"op":"put","row":{%q:%t,"n":%d},"table":"T"}`+"\n", column, key, i+1)
			continue
		}
		delete(last, key)
		fmt.Fprintf(&b, `{"op":"delete","row":{%q:%t},"table":"T"}`+"\n", column, key)
	}
	return b.String(), strings.TrimSpace(last[false] + " " + last[true])
}

// TestReaderTableHistoriesEndAsWritten: after every history of one to three puts and deletes on a bool key, the
// replay's table holds, for each key, the row of its last put unless a later delete took it away. A key column named
// text_invisibles gives the same tables as one with a plain name.
func TestReaderTableHistoriesEndAsWritten(t *testing.T) {
	t.Parallel()
	histories := tableHistories()
	if len(histories) != 84 {
		t.Fatalf("%d histories; want 4 + 16 + 64", len(histories))
	}
	for _, column := range []string{event.InvisiblesAttr, "hidden"} {
		t.Run(column, func(t *testing.T) {
			t.Parallel()
			app := &playback.App{Tables: []playback.Table{{Name: "T", Key: []string{column},
				Attrs: []event.Attr{ldAttr(column, event.TBool), ldAttr("n", event.TInt)}}}}
			for _, h := range histories {
				log, want := historyLog(column, h)
				d, err := playback.NewDriver(app)
				if err != nil {
					t.Fatalf("NewDriver: %v", err)
				}
				if err := playback.Replay(ldReader(t, app, log), d, func(*playback.Step) error { return nil }); err != nil {
					t.Fatalf("replaying\n%s: %v", log, err)
				}
				got := rowsByKey(t, d.Tables().Table(0).CurrentVersion(), [][]event.Value{{boolValue(false)}, {boolValue(true)}})
				if got != want {
					t.Errorf("the table ends as %q; want %q after\n%s", got, want, log)
				}
			}
		})
	}
}
