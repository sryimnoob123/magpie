// The two sheets a plugin's reset card opens (cardactions.js, resetsFill).
//
// The first is the question a reset is asked in, the shape resetask.js has
// for Codex's: the account, how many are left, the one that runs out first,
// what it clears, and that it can't be undone. A plugin writes its confirm
// as one paragraph, which is a wall on a card; here magpie asks it in the
// window's words, and the plugin's own words are the button's label alone.
//
// The second is read-only: the cards that can be spent now and the invite
// rewards the vendor still owes, which the reset-card endpoint never returns
// (pending or in review, with when each is due). Nothing is spent from it,
// and the vendor's own page has the rest.

// askResetUseSheet asks before a plugin's own reset card is spent: q is the
// card, a the plugin's action (kind reset or settle).
window.askResetUseSheet = function (q, a) {
  const settle = a.kind === "settle";
  const r = q.resets || {};
  const ed = el("div", "editor reset-ask reset-use");
  const head = el("div", "ehead");
  head.append(icon(q.icon || q.provider), el("b", "", t(settle ? "Settle the last reset?" : "Use a reset card?")));
  ed.append(head);
  const who = q.alias || q.user || q.name;
  ed.append(el("p", "lib-confirm rb-who", who));
  // the count is the sheet's one strong number
  const big = el("div", "rb-big");
  big.append(el("b", "", String(r.count || 0)), el("span", "", t(r.count === 1 ? "reset card ready" : r.count ? "reset cards ready" : "reset cards")));
  ed.append(big);
  // which one is spent: the one that runs out first
  if (r.until && !r.byWindow) ed.append(el("p", "lib-confirm", t("The first runs out {when}", { when: resetClock(new Date(r.until)) })));
  if (settle) {
    // a settle checks the card the account already started: no new one
    ed.append(el("p", "lib-confirm", t("It checks the card this account already started, and only re-asks that same card if the control plane never got it. No new card is spent.")));
  } else {
    // the windows it starts again, named as the card names them
    const names = [...new Set((q.windows || []).map((w) => winName(w)))];
    const list = names.length ? new Intl.ListFormat(intlLang(), { type: "conjunction" }).format(names) : t("its windows");
    ed.append(el("p", "lib-confirm", t("Clears {windows}, as if none had been used.", { windows: list })));
    ed.append(el("p", "lib-confirm", t("It can't be undone.")));
  }
  const said = rewardsSaid(r.rewards || []);
  if (said) ed.append(el("p", "lib-confirm rb-warn", "◷ " + said));
  // nothing used yet: a reset would start nothing again
  if (!settle && !q.windows?.some((w) => w.used > 0)) ed.append(el("p", "lib-confirm rb-warn", t("None of its windows has been used yet, so there is nothing to start again.")));
  const bar = el("div", "bar");
  const short = t(settle ? "Settle the last reset" : "Use a reset");
  let stopped = false; // a failed ask may have spent; it never re-enables this sheet
  const go = el("button", "text primary", short);
  go.onclick = async (e) => {
    e.stopPropagation();
    if (go.disabled) return;
    ed.dataset.spending = "1";
    ed.setAttribute("aria-busy", "true");
    if (ed.cancel) ed.cancel.disabled = true;
    go.disabled = true;
    saving(go, t(settle ? "Settling…" : "Using a reset…"));
    try {
      const out = await api("usage/plugin-action", { provider: q.provider, user: q.user || "", id: a.id });
      delete ed.dataset.spending;
      ed.removeAttribute("aria-busy");
      doneSaving(go);
      closeConfirmAsk(ed);
      status(who + " · " + short + ": " + (out.message || t("Done")), "ok");
      if (out.url) api("open", { url: out.url }).catch(() => {});
      loadQuotas();
    } catch (err) {
      stopped = true;
      delete ed.dataset.spending;
      ed.removeAttribute("aria-busy");
      if (ed.cancel) ed.cancel.disabled = false;
      doneSaving(go);
      // asking again from this sheet could spend a second card: a failed
      // answer may have landed, so only a fresh card may offer another
      go.disabled = true;
      status(who + " · " + short + ": " + err.message + " " + t("The last try may have gone through. Check the account before trying again."), "err");
      // the card under the sheet shows what is actually left
      loadQuotas();
    }
  };
  const cancel = el("button", "text", t("Cancel"));
  cancel.onclick = cancelAsk;
  bar.append(el("span", "grow"), cancel, go);
  ed.append(bar);
  ed.go = go;
  ed.cancel = cancel;
  // asked from a provider's editor: Cancel goes back to it
  if (editing && view === "providers") ed.back = renderProviders;
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  // the sheet morphs out of the pressed button; the main button stays disabled
  // until that ends, and Cancel takes the focus, so an early Enter cancels.
  // With reduced motion there is no morph, so it arms at once.
  go.disabled = true;
  cancel.focus();
  setTimeout(() => { if (!stopped && !ed.dataset.spending) go.disabled = false; }, calm() ? 0 : 440);
};

// resetRewardsSheet is the read-only list: the cards that can be spent now,
// and the invite rewards still owed, each with when it is due. Nothing here
// spends one; its one page is the vendor's own (the plugin's help action),
// so no vendor's address is written down here.
window.resetRewardsSheet = function (q) {
  const r = q.resets || {};
  const ed = el("div", "editor reset-ask reset-rewards");
  const head = el("div", "ehead");
  head.append(icon(q.icon || q.provider), el("b", "", t("Reset cards & rewards")));
  ed.append(head);
  ed.append(el("p", "lib-confirm rb-who", q.alias || q.user || q.name));
  const row = (kind, cls, value, when) => {
    const line = el("div", "rr-row");
    line.append(el("span", "rr-k " + cls, kind), el("span", "rr-v", value));
    if (when) line.append(el("span", "rr-when", when));
    ed.append(line);
  };
  const count = r.count || 0;
  row(t("Ready"), "ready", t(count === 1 ? "1 reset card ready" : count ? "{n} reset cards ready" : "0 reset cards", { n: count }),
    r.until && !r.byWindow && t("expires {when}", { when: atText(new Date(r.until)) }));
  // each reward on its own line: which state it is in, who it is from, its due
  for (const w of r.rewards || []) {
    if (!w || typeof w !== "object") continue;
    row(t(w.status === "review" ? "Review" : "Pending"), w.status, w.label || t("Invite reward"),
      w.dueAt && t("due {when}", { when: atText(new Date(w.dueAt)) }));
  }
  ed.append(el("p", "lib-confirm rr-note", t("Invite rewards arrive 48 hours after the friend subscribes.")));
  const bar = el("div", "bar");
  const help = (q.actions || []).find((x) => !x.kind && x.id);
  if (help) {
    const open = el("button", "text", t("Open Open Design"));
    open.type = "button";
    open.onclick = async (e) => {
      e.stopPropagation();
      open.disabled = true;
      saving(open, t("Opening…"));
      try {
        const out = await api("usage/plugin-action", { provider: q.provider, user: q.user || "", id: help.id });
        if (out.url) api("open", { url: out.url }).catch(() => {});
        else status(help.label + ": " + (out.message || t("Done")), "ok");
      } catch (err) {
        status(t("Open Open Design") + ": " + err.message, "err");
      } finally {
        doneSaving(open);
        open.disabled = false;
      }
    };
    bar.append(open);
  }
  bar.append(el("span", "grow"));
  const done = el("button", "text primary", t("Done"));
  done.onclick = cancelAsk;
  bar.append(done);
  ed.append(bar);
  confirmAsk = ed;
  openModal(ed);
  $("#modal").classList.add("lib");
  done.focus();
};
