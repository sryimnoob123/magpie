package provider

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/plugin"
)

// Open Design's resets reach magpie through its plugin: spendable cards
// that each carry their own id and label, invite rewards the vendor owes
// but hasn't made cards of yet (pending or in review), and the kind of the
// button that acts on them. quotaOfPlugin is where the plugin's RFC 3339
// strings become times, so a string that doesn't parse is no date, and a
// reward status magpie doesn't show is no reward. The field names below
// are what the GUI reads, so they are pinned here too.
func TestPluginResetsRewardsAndActionKind(t *testing.T) {
	const (
		due    = "2026-12-08T10:44:44Z"
		first  = "2027-01-01T00:00:00Z"
		second = "2027-01-03T08:02:00Z"
	)
	u := plugin.Usage{
		Resets: &plugin.UsageResets{
			Count: 2,
			Each: []plugin.UsageReset{
				{ID: "card-2", Label: "expires Jan 3", Until: second},
				{ID: "card-1", Until: first},
				// a card the vendor says never runs out
				{ID: "card-never"},
			},
			Rewards: []plugin.UsageReward{
				{Status: "pending", DueAt: due, Label: "qian_jia"},
				{Status: "review", DueAt: "2026-12-09T00:00:00Z"},
				// a state magpie doesn't show: not a reward it would offer
				{Status: "paid", DueAt: due},
				// a due date that doesn't read is no date, not a reward dropped
				{Status: "pending", DueAt: "next tuesday", Label: "u***r"},
			},
		},
		Actions: []plugin.UsageAction{
			{ID: "use-reset", Label: "Use a reset", Kind: "reset"},
			{ID: "settle", Label: "Settle it", Kind: "settle"},
			{ID: "help", Label: "Get reset cards"},
		},
	}
	q := quotaOfPlugin(SubscriptionQuota{Provider: "opendesign", User: "a@example.com"}, u)
	r := q.Resets
	if r == nil || r.Count != 2 {
		t.Fatalf("resets: %+v", r)
	}
	// soonest first, the one that never runs out last (sortResetCards)
	if len(r.Each) != 3 || r.Each[0].ID != "card-1" || r.Each[1].ID != "card-2" || r.Each[2].ID != "card-never" {
		t.Fatalf("each: %+v", r.Each)
	}
	if r.Each[1].Label != "expires Jan 3" {
		t.Fatalf("the card's label didn't come through: %+v", r.Each[1])
	}
	at := time.Date(2027, 1, 3, 8, 2, 0, 0, time.UTC)
	if r.Each[1].Until == nil || !r.Each[1].Until.Equal(at) {
		t.Fatalf("card-2 runs out %v, want %v", r.Each[1].Until, at)
	}
	if r.Each[2].Until != nil {
		t.Fatalf("a card that never runs out has an end: %v", r.Each[2].Until)
	}
	// the two states magpie shows, in the order the plugin listed them
	if len(r.Rewards) != 3 || r.Rewards[0].Status != "pending" || r.Rewards[1].Status != "review" || r.Rewards[2].Status != "pending" {
		t.Fatalf("rewards: %+v", r.Rewards)
	}
	dueAt := time.Date(2026, 12, 8, 10, 44, 44, 0, time.UTC)
	if r.Rewards[0].DueAt == nil || !r.Rewards[0].DueAt.Equal(dueAt) || r.Rewards[0].Label != "qian_jia" {
		t.Fatalf("the pending reward: %+v", r.Rewards[0])
	}
	if r.Rewards[1].Label != "" {
		t.Fatalf("a reward with no label says %q", r.Rewards[1].Label)
	}
	if r.Rewards[2].DueAt != nil || r.Rewards[2].Label != "u***r" {
		t.Fatalf("an unreadable due date dropped the reward: %+v", r.Rewards[2])
	}
	// the button kind is the plugin's, and a button that names none has none
	if len(q.Actions) != 3 || q.Actions[0].Kind != "reset" || q.Actions[1].Kind != "settle" || q.Actions[2].Kind != "" {
		t.Fatalf("actions: %+v", q.Actions)
	}

	// the reading a plugin could not make leaves rewards absent, not empty:
	// the card says nothing is owed only when the vendor said so
	none := quotaOfPlugin(SubscriptionQuota{}, plugin.Usage{Resets: &plugin.UsageResets{Count: 1}})
	b, err := json.Marshal(none.Resets)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"rewards"`) {
		t.Fatalf("a reading with no rewards carries the field: %s", b)
	}
	b, err = json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var said struct {
		Each []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
			Until string `json:"until"`
		} `json:"each"`
		Rewards []struct {
			Status string `json:"status"`
			DueAt  string `json:"dueAt"`
			Label  string `json:"label"`
		} `json:"rewards"`
	}
	if err := json.Unmarshal(b, &said); err != nil {
		t.Fatal(err)
	}
	if len(said.Each) != 3 || said.Each[0].ID != "card-1" || said.Each[0].Until != first {
		t.Fatalf("each as the GUI reads it: %+v (%s)", said.Each, b)
	}
	if len(said.Rewards) != 3 || said.Rewards[0].Status != "pending" || said.Rewards[0].DueAt != due ||
		said.Rewards[0].Label != "qian_jia" || said.Rewards[2].DueAt != "" {
		t.Fatalf("rewards as the GUI reads them: %+v (%s)", said.Rewards, b)
	}
}
