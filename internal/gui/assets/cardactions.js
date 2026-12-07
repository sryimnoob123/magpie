// A plugin's card names buttons of its own (auth.usage's actions: its
// vendor's banked resets used, its top-up page opened), which the plugin
// runs on the user's click (auth.action), never on its own. app.js
// imports this when a card has them (cardActs), so it weighs nothing on
// the core. The labels and questions are the plugin's own words, in the
// window's language when the plugin gives them in it (inLang).
window.cardActsFill = function (row, q) {
  const panel = row.classList.contains("pq-acts");
  for (const a of q.actions) {
    if (a.kind === "reset" || a.kind === "settle") continue;
    const b = el("button", panel ? "pq-use" : "text", inLang(a.labels, a.label));
    b.type = "button";
    b.onclick = (e) => {
      e.stopPropagation();
      if (a.confirm) cardActAsk(q, a);
      else cardActRun(q, a, b);
    };
    row.append(b);
  }
  // nothing of its own left: the row takes no room
  if (!row.children.length) row.hidden = true;
};

// resetsFill draws a plugin's own resets and the invite rewards still owed as
// one block: the count it has, when the first runs out, an amber line for the
// rewards in pending or in review, and its buttons. Its use action (kind
// reset or settle) says magpie's own short words here and asks in
// resetsheet.js: the plugin's confirm is a paragraph, and what a reset is
// asked in is one count, one line, one button (resetask.js). Codex's own
// resets keep the line they had, built by app.js itself.
window.resetsFill = function (row, q) {
  const r = q.resets || {};
  const act = (q.actions || []).find((a) => a.kind === "reset" || a.kind === "settle");
  const panel = row.classList.contains("pq-resets");
  row.classList.add("rb");
  const top = el("div", "rb-top");
  const count = r.count || 0;
  top.append(el("span", "rb-count", t(count === 1 ? "1 reset card ready" : count ? "{n} reset cards ready" : "0 reset cards", { n: count })));
  if (act) {
    const use = el("button", panel ? "pq-use" : "text primary", t(act.kind === "settle" ? "Settle the last reset" : "Use a reset"));
    use.type = "button";
    use.title = act.kind === "settle" ? t("Settles the reset this account already started; it spends no new card.") : resetUseTitle(q);
    use.onclick = (e) => {
      e.stopPropagation();
      import("./resetsheet.js").then(() => askResetUseSheet(q, act), statusErr);
    };
    top.append(use);
  }
  if (r.rewards?.length) {
    const rewards = el("button", panel ? "pq-use" : "text", t("Rewards"));
    rewards.type = "button";
    rewards.title = t("The reset cards this account has, and the invite rewards still to come");
    rewards.onclick = (e) => {
      e.stopPropagation();
      import("./resetsheet.js").then(() => resetRewardsSheet(q), statusErr);
    };
    top.append(rewards);
  }
  row.append(top);
  if (r.until && !r.byWindow) row.append(el("div", "rb-sub", t("expires {when}", { when: atText(new Date(r.until)) })));
  const said = rewardsSaid(r.rewards || []);
  if (said) row.append(el("div", "rb-pending", "◷ " + said));
  return row;
};

// atText is a date and time as a card writes one, in the window's language
// and hour cycle: "Jan 3, 16:02".
const atText = (at) => {
  const d = at instanceof Date ? at : new Date(at);
  return isNaN(d) ? "" : dateFmt({ month: "short", day: "numeric", hour: "2-digit", minute: "2-digit", ...hourClock() }).format(d);
};
window.atText = atText;

// rewardsSaid is what the rewards still owed say in one line, each state
// named when both are: "1 invite reward pending · due Dec 8, 18:44". Its due
// date is the earliest of them; one the vendor gave no date for is owed all
// the same.
const rewardsSaid = (list) => {
  const parts = [];
  const open = (list || []).filter((w) => w && typeof w === "object");
  for (const [status, one, many] of [["pending", "1 invite reward pending", "{n} invite rewards pending"], ["review", "1 invite reward in review", "{n} invite rewards in review"]]) {
    const n = open.filter((w) => w.status === status).length;
    if (n) parts.push(t(n === 1 ? one : many, { n }));
  }
  const due = open.map((w) => w.dueAt).filter(Boolean).map((d) => new Date(d)).filter((d) => !isNaN(d)).sort((a, b) => a - b)[0];
  return parts.join(" · ") + (due ? (parts.length ? " · " : "") + t("due {when}", { when: atText(due) }) : "");
};
window.rewardsSaid = rewardsSaid;

// cardActAsk asks the plugin's question before its action runs. A card action
// with a question can spend something that cannot be given back, so the
// question is a gate, not a decoration: the button that runs it is disabled
// while the sheet morphs in, the focus starts on Cancel, and once the request
// is sent the sheet can no longer be dismissed (app.js's closeConfirmAsk).
function cardActAsk(q, a) {
  const ed = el("div", "editor card-act-ask");
  const head = el("div", "ehead");
  head.append(icon(q.icon || q.provider), el("b", "", inLang(a.labels, a.label)));
  ed.append(head);
  ed.append(el("p", "lib-confirm", inLang(a.confirms, a.confirm)));
  ed.append(shownEl("p", "lib-confirm card-act-who", quotaShown(q)));
  const bar = el("div", "bar");
  const go = el("button", "text primary", inLang(a.labels, a.label));
  go.onclick = (e) => {
    e.stopPropagation();
    if (!go.disabled) cardActRun(q, a, go, true, ed);
  };
  const cancel = el("button", "text", t("Cancel"));
  cancel.onclick = cancelAsk;
  bar.append(el("span", "grow"), cancel, go);
  ed.append(bar);
  ed.go = go;
  ed.cancel = cancel;
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  // The modal morphs out of the button that was pressed (#9239), so the main
  // button sits under the pointer that just clicked for a moment. It stays
  // disabled until the morph ends; Cancel takes the focus, so an Enter in that
  // window cancels instead of spending. With reduced motion the sheet does not
  // morph, so there is no travel to wait out and the button arms at once.
  go.disabled = true;
  cancel.focus();
  setTimeout(() => { go.disabled = false; }, calm() ? 0 : 440);
}

// cardActRun has the plugin run a; what came of it is said, the page it
// gives opened, and the cards read again. A press already running isn't
// sent again.
async function cardActRun(q, a, b, asked, ed) {
  b.disabled = true;
  b.classList.add("busy");
  if (ed) {
    ed.dataset.spending = "1";
    ed.setAttribute("aria-busy", "true");
    if (ed.cancel) ed.cancel.disabled = true;
  }
  saving(b, t("Using it…"));
  const who = quotaShown(q).text + " · " + inLang(a.labels, a.label);
  try {
    const out = await api("usage/plugin-action", { provider: q.provider, user: q.user || "", id: a.id });
    if (asked) {
      if (ed) delete ed.dataset.spending;
      closeConfirmAsk(ed);
    }
    status(who + ": " + (inLang(out.messages, out.message) || t("Done")), "ok");
    if (out.url) api("open", { url: out.url }).catch(() => {});
    loadQuotas();
  } catch (err) {
    if (ed) {
      delete ed.dataset.spending;
      ed.removeAttribute("aria-busy");
      if (ed.cancel) ed.cancel.disabled = false;
    }
    // the question stays, to try again or cancel. A confirmed action that has
    // not declared itself undoable gets the "may already have gone through"
    // warning: an action that cannot say it is reversible is treated as if it
    // is not, rather than leaving a possible spend unmentioned.
    const warning = asked && a.undoable !== true ? t("The last try may have gone through. Check the card before trying again.") + " " : "";
    status(who + ": " + warning + err.message, "err");
  } finally {
    b.disabled = false;
    doneSaving(b);
  }
}
