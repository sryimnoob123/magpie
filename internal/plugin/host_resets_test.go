package plugin

import (
	"bytes"
	"context"
	"os/exec"
	"testing"
	"time"
)

// A plugin's usage card may name the resets it holds, the invite rewards the
// vendor still owes, and the kind of each button. host.js is the boundary
// that reads them, so these run that part of the embedded host.js in node,
// as TestHostJSCancellation does for the fetch flow (host_flow_test.go):
// what a plugin didn't say, said twice, or said in words magpie doesn't
// know is dropped there, never passed on.
func TestHostJSCardResetsAndActionKind(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node on PATH")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "-e", hostJSCardResetsTest)
	cmd.Stdin = bytes.NewReader(hostJS)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("host.js card resets: %v\n%s", err, out)
	}
}

const hostJSCardResetsTest = `
const assert = require('node:assert') // deepEqual: what a vm context made has its own prototypes
const fs = require('node:fs')
const vm = require('node:vm')
const source = fs.readFileSync(0, 'utf8')
const section = (from, to) => {
  const start = source.indexOf(from)
  const end = to ? source.indexOf(to, start) : source.length
  assert.ok(start >= 0 && end > start, 'production section exists: ' + from)
  return source.slice(start, end)
}
const context = vm.createContext({ Buffer })
const run = (code) => vm.runInContext(code, context)

// usageOf's own helpers, and the resets it reads a plugin's card with
run(section('  const when = (v) => {', '  return {\n    plan:') + '\nglobalThis.cardResets = resetsOf')
// the words helpers actionsOf uses for a plugin's localised labels
run(section('const shown =', 'function optionsOf'))
// the card's buttons, and the kinds magpie reads
run(section('const ACTION_ID =', 'async function action(') + '\nglobalThis.cardActions = actionsOf')

const resets = context.cardResets({
  count: 2,
  until: '2027-01-03T08:02:00Z',
  byWindow: true,
  fiveHour: '1', // not a number: no count
  weekly: 1,
  team: 'yes', // any truth is the team plan's
  each: [
    { id: 'card-1', label: '  expires Jan 3  ', until: '2027-01-03T08:02:00Z', window: 'weekly', extra: 'dropped' },
    { id: 'card-2', label: 'x'.repeat(200), until: 1924992000 },
    { until: 'not a date', window: 'monthly' },
    { id: 7, until: null },
    null,
    'nope',
  ],
  rewards: [
    { status: 'pending', dueAt: '2026-12-08T10:44:44Z', label: '  qian_jia  ', reasonCode: 'dropped' },
    { status: 'review', dueAt: 1924992000, label: 42 },
    { status: 'paid', dueAt: '2026-12-09T00:00:00Z' }, // not a state magpie shows
    { status: 'Review' },
    null,
  ],
  unknownField: 'dropped',
})

assert.strictEqual(resets.count, 2)
assert.strictEqual(resets.until, '2027-01-03T08:02:00.000Z')
assert.strictEqual(resets.byWindow, true)
assert.strictEqual(resets.fiveHour, 0)
assert.strictEqual(resets.weekly, 1)
assert.strictEqual(resets.team, true)
assert.strictEqual(resets.unknownField, undefined)

// every reset still to be used, each with its own id and label: the
// vendor's fields alone, one that doesn't read dropped
assert.strictEqual(resets.each.length, 4)
assert.deepEqual(resets.each[0], { id: 'card-1', label: 'expires Jan 3', until: '2027-01-03T08:02:00.000Z', window: 'weekly' })
assert.strictEqual(resets.each[1].id, 'card-2')
assert.strictEqual(resets.each[1].label.length, 120) // capped
assert.strictEqual(resets.each[1].until, '2031-01-01T00:00:00.000Z') // epoch seconds read as ms
assert.strictEqual(resets.each[1].window, '')
assert.deepEqual(resets.each[2], { id: '', label: '', until: '', window: '' })
assert.deepEqual(resets.each[3], { id: '', label: '', until: '', window: '' })

// only pending and review are rewards magpie shows, in the order the plugin
// listed them, and a due date that doesn't read is no date
assert.strictEqual(resets.rewards.length, 2)
assert.deepEqual(resets.rewards[0], { status: 'pending', dueAt: '2026-12-08T10:44:44.000Z', label: 'qian_jia' })
assert.deepEqual(resets.rewards[1], { status: 'review', dueAt: '2031-01-01T00:00:00.000Z', label: '' })

// a reading that said nothing of rewards leaves them out, never as none
// owed; a list the plugin did send is passed on, empty or not
assert.strictEqual('rewards' in context.cardResets({ count: 0 }), false)
assert.strictEqual('rewards' in context.cardResets({ rewards: 'x' }), false)
assert.deepEqual(context.cardResets({ rewards: [] }).rewards, [])

// a fractional count is truncated, and a date that cannot be read (a Symbol
// or BigInt is not JSON, but a host must not throw if one is passed in) is
// dropped as no date
const odd = context.cardResets({
  count: 2.7,
  fiveHour: 1.9,
  each: [{ until: Symbol('x') }, { until: 10n }],
})
assert.strictEqual(odd.count, 2)
assert.strictEqual(odd.fiveHour, 1)
assert.strictEqual(odd.each[0].until, '')
assert.strictEqual(odd.each[1].until, '')

// the lists are bounded at the boundary, so a plugin cannot hand the card
// thousands of rows
const capped = context.cardResets({
  each: Array.from({ length: 60 }, (_, i) => ({ id: 'c' + i })),
  rewards: Array.from({ length: 60 }, (_, i) => ({ status: 'pending', label: 'r' + i })),
})
assert.strictEqual(capped.each.length, 50)
assert.strictEqual(capped.rewards.length, 50)

// the buttons: kind reset and settle are read, and any other kind is
// dropped (the button stays, as one magpie acts on by its label alone);
// the first four buttons are the card's, as before
const actions = context.cardActions('prov', 'acct', { action: () => {} }, [
  { id: 'use', label: '  Use one  ', kind: 'reset', confirm: '  spends one  ' },
  { id: 'settle', label: 'Settle', kind: 'settle' },
  { id: 'help', label: 'Help', kind: 'url' },
  { id: 'odd', label: 'Odd', kind: { reset: true } },
  { id: 'plain', label: 'Plain' },
])
assert.deepEqual(actions.map((a) => a.kind), ['reset', 'settle', '', ''])
assert.strictEqual(actions[0].label, 'Use one')
assert.strictEqual(actions[0].confirm, 'spends one')
assert.deepEqual(Object.keys(actions[3]).sort(), ['confirm', 'id', 'kind', 'label'])
// a plugin with no auth.action names no buttons, whatever its usage said
assert.deepEqual(context.cardActions('prov', 'acct', {}, [{ id: 'use', label: 'Use', kind: 'reset' }]), [])
`
