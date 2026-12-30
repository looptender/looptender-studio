import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { setImmediate as settle } from "node:timers/promises";
import { runInNewContext } from "node:vm";

const source = readFileSync(new URL("../studio/assets/studio.js", import.meta.url), "utf8");
const preview = (form) => ({ preview: { form, title: form, confirm: "Add route", action: "add" } });
const done = { outcome: "done", text: "Saved" };
const refused = { outcome: "refused", text: "Unavailable" };
const drift = { outcome: "review_again", text: "Changed" };
const session = { ok: true, json: async () => ({ form: "session" }) };

function pending() {
  let resolve, reject;
  const promise = new Promise((yes, no) => {
    resolve = yes;
    reject = no;
  });
  return { promise, resolve, reject };
}

function fixture() {
  const calls = [], effects = [], replies = [], sessions = [], elements = new Map();
  const noop = () => {};
  function element(id) {
    const events = new Map();
    return {
      append(...children) { this.children = children; },
      dataset: {}, classList: { toggle: noop, remove: noop }, removeAttribute: noop,
      replaceChildren(...children) { this.children = children; },
      focus() { effects.push(id); },
      addEventListener(type, fn) { events.set(type, [...(events.get(type) || []), fn]); },
      fire(type, event) { return events.get(type)?.map((fn) => fn(event)).at(-1); },
      showModal() { this.open = true; },
      close() { this.open = false; },
    };
  }
  function get(id) {
    if (!elements.has(id)) elements.set(id, element(id));
    return elements.get(id);
  }
  let init;
  const ui = {
    URL, TextEncoder, setTimeout: noop, clearTimeout: noop, setInterval: noop, location: new URL("https://example.com/studio/"),
    window: { addEventListener: noop },
    document: {
      baseURI: "https://example.com/studio/", body: { dataset: {} },
      querySelectorAll: () => [], querySelector: () => null,
      getElementById: get, createElement: element,
      addEventListener(type, fn) { if (type === "DOMContentLoaded") init ??= fn; },
    },
    fetch: async () => sessions.shift() ?? session,
  };
  const { review, workChat, awayUI, validateRouteAddInput } = runInNewContext(source + "\n({ review, workChat, awayUI, validateRouteAddInput })", ui);
  for (const name of [
    "applyTheme", "detectMode", "setupNavMore", "setupScrollCues", "setupSheetModal",
    "setupReviewCue", "connect", "workChatSync", "workDiffSync", "workCheckpointSync",
    "revealInReview", "clipHoldName",
  ]) ui[name] = noop;
  ui.post = ui.postWorkAction = async (path, body, form) => {
    calls.push([path, body, form]);
    return replies.shift();
  };
  ui.showMessage = (text) => effects.push(text);
  ui.refreshBoard = () => effects.push("refresh");
  ui.workChatFetchOnce = () => effects.push("chat");
  init();
  const { dialog } = review;
  const { confirm, result, title, remedy } = ui.reviewParts();
  const cancel = () => get("review-cancel").fire("click");
  const escape = () => {
    dialog.fire("cancel");
    dialog.close();
    dialog.fire("close");
  };
  const save = () => confirm.fire("click");
  async function open(model, reply, scope = "route") {
    replies.push(reply);
    if (scope === "work") ui.openWorkActionReview("demo", "lane", { action: "interrupt" });
    else if (scope === "loop") ui.openReview({ dataset: { key: "demo", action: "pause" } });
    else ui.openStudioActionReview({
      key: "routes", action: "add", title: "Add route",
      preparePath: "routes/prepare", confirmPath: "routes/confirm",
      prepareBody: { action: "add", model }, confirmBody: { action: "add" },
      onConfirmed: () => effects.push(model),
    });
    await settle();
  }
  function snapshot(...settled) {
    return [dialog.open, review.preview?.form, review.workReply?.preview?.form, review.mode,
      review.reauthOwner?.form, title.textContent, result.textContent, result.dataset.outcome,
      confirm.textContent, confirm.disabled, confirm.hidden, ...effects, ...settled, calls.length];
  }
  return { review, workChat, awayUI, validateRouteAddInput, get, ui, open, save, cancel, escape, dialog, confirm, remedy, result, calls, effects, replies, sessions, snapshot };
}

test("cancel then reopen the same standard add keeps the second ticket", async () => {
  const f = fixture(), first = pending();
  await f.open("first", first.promise);
  f.cancel();
  await f.open("second", preview("ticket2"));
  const before = f.snapshot();
  first.resolve(preview("ticket1"));
  await settle();
  assert.deepEqual(f.snapshot(), before);
  f.replies.push(done);
  await f.save();
  assert.equal(f.calls.length, 3);
  assert.equal(f.calls[2][0], "routes/confirm");
  assert.equal(f.calls[2][2], "ticket2");
  assert.equal(f.dialog.open, false);
  assert.deepEqual(f.effects, ["review-confirm", "second", "Saved", "refresh"]);
});

for (const scope of ["route", "work"]) {
  for (const step of ["prepare", "confirm"]) {
    for (const outcome of ["success", "refused", "error"]) {
      test(`${scope} late ${step} ${outcome} leaves the next scope alone`, async () => {
        const f = fixture(), old = pending();
        await f.open("first", step === "prepare" ? old.promise : preview("first"), scope);
        if (step === "confirm") {
          f.replies.push(old.promise);
          f.save();
          assert.match(f.calls.at(-1)[0], /\/confirm$/);
        }
        f.escape();
        await f.open("second", preview("second"), scope === "route" ? "work" : "route");
        assert.equal(f.confirm.disabled, false);
        const settled = step === "confirm" && outcome === "success";
        const effects = scope === "route" ? ["first", "refresh"] : ["chat"];
        const before = f.snapshot(...(settled ? effects : []));
        if (outcome === "error") old.reject(new Error("offline"));
        else old.resolve(outcome === "refused" ? refused : step === "prepare" ? preview("first") : done);
        await settle();
        assert.deepEqual(f.snapshot(), before);
      });
    }
  }
}

test("a dismissed preview cannot enable Confirm while closed", async () => {
  const f = fixture(), old = pending();
  await f.open("first", old.promise);
  f.escape();
  const closed = f.snapshot();
  old.resolve(preview("first"));
  await settle();
  assert.deepEqual(f.snapshot(), closed);
});

test("queued close from the previous opening leaves the new remedy intact", async () => {
  const f = fixture();
  await f.open("first", preview("first"));
  f.cancel();
  await f.open("second", preview("second"));
  f.remedy.hidden = false;
  f.dialog.fire("close");
  assert.equal(f.remedy.hidden, false);
});

for (const stage of ["fetch", "json", "error body"]) {
  test(`superseded ${stage} cannot post or render against a new loop`, async () => {
    const f = fixture(), old = pending();
    f.sessions.push(stage === "fetch" ? old.promise : stage === "json"
      ? { ok: true, json: () => old.promise } : { ok: false, text: () => old.promise });
    await f.open("first", preview("unused"));
    f.replies.length = 0;
    f.cancel();
    await f.open("second", preview("second"), "loop");
    assert.equal(f.calls[0][0], "loops/demo/prepare");
    const before = f.snapshot();
    old.resolve(stage === "fetch" ? session : stage === "json" ? { form: "old" } : JSON.stringify(refused));
    await settle();
    assert.deepEqual(f.snapshot(), before);
  });
}

test("a newer prepare wins within one opening even over a submitted confirm", async () => {
  const f = fixture(), save = pending(), retry = pending();
  await f.open("first", preview("first"));
  f.replies.push(save.promise, retry.promise, preview("latest"));
  const first = f.save();
  const second = f.ui.prepare();
  await settle();
  await f.ui.prepare();
  const before = f.snapshot("first", "refresh");
  save.resolve(done);
  retry.resolve(preview("older"));
  await Promise.all([first, second]);
  assert.deepEqual(f.snapshot(), before);
  assert.equal(f.snapshot()[1], "latest");
});

test("current drift needs explicit review and confirmation, refusal hides Confirm", async () => {
  const f = fixture();
  await f.open("first", preview("first"));
  f.replies.push(drift, preview("fresh"), refused);
  await f.save();
  assert.equal(f.confirm.textContent, "Review again");
  assert.equal(f.confirm.disabled, false);
  await f.save();
  assert.equal(f.calls.length, 3);
  assert.equal(f.calls[2][0], "routes/prepare");
  assert.equal(f.confirm.textContent, "Add route");
  await f.save();
  assert.equal(f.calls[3][2], "fresh");
  assert.equal(f.result.textContent, "Unavailable");
  assert.equal(f.confirm.hidden, true);
});

test("current transport failures retain their separate messages", async () => {
  const f = fixture(), prepare = pending(), confirm = pending();
  await f.open("first", prepare.promise);
  prepare.reject(new Error("offline"));
  await settle();
  assert.equal(f.result.textContent, "Looptender did not answer.");
  f.cancel();
  await f.open("second", preview("second"));
  f.replies.push(confirm.promise);
  const submitted = f.save();
  confirm.reject(new Error("offline"));
  await submitted;
  assert.equal(f.result.textContent, "Looptender did not answer; check before trying again.");
  assert.equal(f.confirm.hidden, true);
});

for (const fail of [false, true]) {
  test(`stale passkey ${fail ? "failure" : "success"} cannot submit or change the next review`, async () => {
    const f = fixture(), check = pending();
    f.ui.webauthnAssert = () => check.promise;
    await f.open("first", { ...preview("first"), passkey: true }, "work");
    const pendingSave = f.save();
    assert.equal(f.result.textContent, "Waiting for your passkey…");
    f.cancel();
    await f.open("second", preview("second"));
    const before = f.snapshot();
    if (fail) check.reject(new Error("dismissed"));
    else check.resolve({});
    await pendingSave;
    assert.deepEqual(f.snapshot(), before);
  });
}

test("closing a submitted add leaves its one request in flight without settling the next add", async () => {
  const f = fixture(), submitted = pending();
  await f.open("first", preview("first"));
  f.replies.push(submitted.promise);
  const first = f.save();
  assert.equal(f.confirm.disabled, true);
  f.cancel();
  await f.open("second", preview("second"));
  const before = f.snapshot("first", "refresh");
  submitted.resolve(done);
  await first;
  assert.deepEqual(f.snapshot(), before);
  f.replies.push(done);
  await f.save();
  assert.deepEqual(f.calls.filter(([path]) => path === "routes/confirm").map((call) => call[2]), ["first", "second"]);
  assert.deepEqual(f.effects, ["review-confirm", "review-confirm", "first", "refresh", "second", "Saved", "refresh"]);
});

test("current Work confirmation uses the reviewed form and refreshes the lane", async () => {
  const f = fixture();
  await f.open("first", { ...preview("first"), form: "work-form" }, "work");
  f.replies.push(done);
  await f.save();
  assert.equal(f.calls[1][0], "work/demo/lanes/lane/confirm");
  assert.equal(f.calls[1][1].form, "work-form");
  assert.equal(f.dialog.open, false);
  assert.deepEqual(f.effects, ["review-confirm", "Saved", "chat"]);
});

test("a late refresh failure cannot mark an automatically opened follow-up uncertain", async () => {
  const f = fixture(), refresh = pending();
  f.ui.refreshBoard = () => refresh.promise;
  f.replies.push(preview("first"), done, preview("follow-up"));
  f.ui.openStudioActionReview({
    action: "add", preparePath: "routes/prepare", confirmPath: "routes/confirm",
    onConfirmed: () => f.ui.openReview({ dataset: { key: "demo", action: "pause" } }),
  });
  await settle();
  const first = f.save();
  await settle();
  const before = f.snapshot();
  assert.equal(before[1], "follow-up");
  refresh.reject(new Error("offline"));
  await first;
  assert.deepEqual(f.snapshot(), before);
});

const handle = "0123456789abcdef0123456789abcdef";
const catalogID = "abcdef0123456789abcdef0123456789";
const attemptA = "11111111111111111111111111111111";
const attemptB = "22222222222222222222222222222222";
const waiting = {
  connect: { id: attemptA, accountId: catalogID, state: "waiting" },
  result: { outcome: "done", text: "Started" },
};

async function signIn(f, account = handle, form = "session-a", attemptId = attemptA) {
  f.sessions.push({ ok: true, json: async () => ({ form }) });
  f.replies.push({ preview: { form: "review-a", key: account, action: "reauth", title: "Sign in", attemptId } });
  f.ui.openAccountReview("reauth", { account }, "Sign in");
  await settle();
}

function cancellations(f) {
  return f.calls.filter(([path]) => path === "accounts/reauth/cancel")
    .map(([, body, form]) => [body.account, body.attemptId, form]);
}

for (const order of ["before close event", "after Escape", "new sign-in"]) {
  test(`dismissed sign-in cancels only its returned attempt once, ${order}`, async () => {
    const f = fixture(), first = pending();
    await signIn(f);
    f.replies.push(first.promise);
    const submitted = f.save();
    if (order === "before close event") f.cancel();
    else f.escape();
    if (order === "new sign-in") {
      await signIn(f, "other", "session-b", attemptB);
      f.replies.push({ connect: { id: attemptB, accountId: "other", state: "waiting" } });
      await f.save();
    }
    f.replies.push({ connect: { id: attemptA, state: "cancelled" } });
    first.resolve(waiting);
    await submitted;
    f.dialog.fire("close");
    assert.deepEqual(cancellations(f), [[handle, attemptA, "session-a"]]);
    if (order === "new sign-in") {
      assert.equal(f.review.reauthPending, true);
      assert.equal(f.effects.at(-1), "review-confirm");
      f.replies.push({ connect: { id: attemptB, state: "cancelled" } });
      f.escape();
      assert.deepEqual(cancellations(f).at(-1), ["other", attemptB, "session-b"]);
    }
    assert.equal(f.review.reauthPending, false);
    assert.equal(f.calls.length, order === "new sign-in" ? 6 : 3);
  });
}

for (const connect of [
  { id: attemptA, state: "connected" },
  { id: attemptA, state: "failed" },
  { id: attemptB, state: "waiting", accountId: handle },
  { state: "waiting" },
]) {
  test(`dismissed sign-in ignores ${JSON.stringify(connect)}`, async () => {
    const f = fixture(), first = pending();
    await signIn(f);
    f.replies.push(first.promise);
    const submitted = f.save();
    f.escape();
    first.resolve({ connect });
    await submitted;
    assert.equal(f.calls.length, 2);
    assert.equal(f.review.reauthPending, false);
  });
}

for (const manual of [true, false]) {
  for (const fail of [true, false]) {
    test(`late cancellation cannot change a new review, manual=${manual}, failure=${fail}`, async () => {
      const f = fixture(), cancellation = pending();
      await signIn(f);
      f.replies.push(waiting, cancellation.promise);
      await f.save();
      if (manual) f.ui.reviewParts().reauth.children.at(-1).children.at(-1).fire("click");
      f.escape();
      await f.open("second", preview("ticket2"));
      const before = f.snapshot();
      if (fail) cancellation.reject(new Error("offline"));
      else cancellation.resolve({ connect: { id: attemptA, state: "cancelled" } });
      await settle();
      assert.deepEqual(f.snapshot(), before);
      assert.deepEqual(cancellations(f), [[handle, attemptA, "session-a"]]);
      assert.equal(f.confirm.hidden, false);
    });
  }
}

test("current sign-in cancellation shows the result without a second request on close", async () => {
  const f = fixture();
  await signIn(f);
  f.replies.push(waiting, { connect: { id: attemptA, state: "cancelled" } });
  await f.save();
  f.ui.reviewParts().reauth.children.at(-1).children.at(-1).fire("click");
  await settle();
  assert.equal(f.result.textContent, "Sign-in cancelled.");
  f.escape();
  assert.equal(cancellations(f).length, 1);
});

test("dismissed add completes once and refreshes without another confirmation", async () => {
  const f = fixture(), first = pending();
  await f.open("first", preview("first"));
  f.replies.push(first.promise);
  const submitted = f.save();
  f.escape();
  first.resolve(done);
  await submitted;
  assert.deepEqual(f.effects, ["review-confirm", "first", "Saved", "refresh"]);
  assert.equal(f.calls.length, 2);
  assert.equal(f.dialog.open, false);
});

for (const action of ["reply", "queue"]) {
  for (const edit of ["none", "changed", "retyped", "another lane"]) {
    test(`dismissed Work ${action} settles only its original draft, edit=${edit}`, async () => {
      const f = fixture(), first = pending(), input = { value: " draft " };
      f.ui.document.querySelector = (q) => q.includes("data-wt-input") ? input : null;
      f.workChat.draftText = input.value;
      const reads = [];
      f.ui.workChatFetchOnce = (...args) => reads.push(args);
      f.replies.push({ preview: { action, form: "work", lane: "lane" } }, first.promise);
      f.ui.openWorkActionReview("demo", "lane", { action, text: "draft" });
      await settle();
      const submitted = f.save();
      f.escape();
      if (edit === "another lane") f.workChat.gen++;
      if (edit === "changed") input.value = f.workChat.draftText = "changed";
      if (edit === "retyped") {
        for (const value of ["edited", " draft "]) {
          input.value = value;
          f.get("board").fire("input", { target: { closest: (q) => q === "[data-wt-input]" ? input : null } });
        }
      }
      const expected = edit === "none" ? "" : input.value;
      await f.open("second", preview("ticket2"));
      const before = f.snapshot();
      first.resolve(done);
      await submitted;
      assert.deepEqual(f.snapshot(), before);
      assert.equal(input.value, expected);
      assert.equal(f.workChat.draftText, expected);
      assert.deepEqual(reads, edit === "another lane" ? [] : [["demo", "lane", f.workChat.gen]]);
    });
  }
}

test("Work clears summary, details and presence before its preview arrives", async () => {
  const f = fixture(), work = pending(), parts = f.ui.reviewParts();
  await f.open("first", { preview: { ...preview("first").preview, summary: "old", details: ["old"] } });
  assert.equal(parts.summary.hidden, false);
  assert.equal(parts.details.hidden, false);
  parts.details.open = true;
  parts.presence.hidden = false;
  parts.presence.textContent = "old";
  f.cancel();
  await f.open("second", work.promise, "work");
  assert.equal(parts.summary.textContent, "");
  assert.equal(parts.summary.hidden, true);
  assert.equal(parts.details.hidden, true);
  assert.equal(parts.details.open, false);
  assert.equal(parts.detailsLines.children.length, 0);
  assert.equal(parts.presence.hidden, true);
  work.resolve(preview("work"));
  await settle();
  assert.equal(parts.summary.hidden, true);
  assert.equal(parts.details.hidden, true);
});

test("late pending reply after reopening uses the original session even for the same account", async () => {
  const f = fixture(), first = pending(), cancel = pending();
  await signIn(f);
  f.replies.push(first.promise);
  const submitted = f.save();
  f.cancel();
  await signIn(f, handle, "session-b", attemptB);
  f.replies.push(cancel.promise);
  first.resolve({ connect: { id: attemptA, accountId: catalogID, state: "waiting" } });
  await settle();
  assert.deepEqual(cancellations(f), [[handle, attemptA, "session-a"]]);
  const before = f.snapshot();
  cancel.reject(new Error("offline"));
  await submitted;
  f.dialog.fire("close");
  assert.deepEqual(f.snapshot(), before);
  assert.equal(f.calls.length, 4);
  assert.equal(f.confirm.hidden, false);
});

test("reopening before queued close cancels the previous sign-in once", async () => {
  const f = fixture(), cancel = pending();
  await signIn(f);
  f.replies.push(waiting, cancel.promise);
  await f.save();
  f.cancel();
  await f.open("next", preview("next"));
  f.dialog.fire("close");
  assert.deepEqual(cancellations(f), [[handle, attemptA, "session-a"]]);
  assert.equal(f.review.preview.form, "next");
  f.escape();
  const before = f.snapshot();
  cancel.resolve(done);
  await settle();
  assert.deepEqual(f.snapshot(), before);
});

for (const attemptId of [undefined, null, "", "   ", 7]) {
  test(`invalid preview attempt ${JSON.stringify(attemptId)} cannot start sign-in`, async () => {
    const f = fixture();
    f.replies.push({ preview: { form: "ticket", action: "reauth", key: handle, attemptId } });
    f.ui.openAccountReview("reauth", { account: handle }, "Sign in");
    await settle();
    assert.equal(f.review.preview, null);
    assert.equal(f.confirm.hidden, true);
    f.escape();
    assert.equal(f.calls.length, 1);
  });
}

for (const id of [attemptB, "", undefined, attemptA + " "]) {
  for (const dismiss of [true, false]) {
    test(`ignore unreviewed connect ID ${JSON.stringify(id)}, dismissed=${dismiss}`, async () => {
      const f = fixture(), reply = pending();
      await signIn(f);
      f.replies.push(reply.promise);
      const submitted = f.save();
      if (dismiss) f.escape();
      reply.resolve({ connect: { id, accountId: catalogID, state: "waiting" } });
      await submitted;
      assert.equal(f.review.reauthPending, false);
      assert.equal(f.review.reauthTimer, null);
      if (!dismiss) assert.equal(f.result.dataset.outcome, "uncertain");
      f.escape();
      assert.equal(f.calls.length, 2);
    });
  }
}

test("a different status attempt cannot replace the reviewed sign-in", async () => {
  const f = fixture(), timers = [];
  f.ui.setTimeout = (fn) => timers.push(fn);
  await signIn(f);
  f.replies.push(waiting, { connect: { id: attemptB, state: "connected" } });
  await f.save();
  assert.equal(timers.length, 1);
  await timers[0]();
  const [path, body, form] = f.calls.at(-1);
  assert.equal(path, "accounts/reauth/status");
  assert.deepEqual([body.account, body.attemptId, form], [handle, attemptA, "session-a"]);
  assert.equal(f.result.dataset.outcome, "uncertain");
  assert.equal(timers.length, 1);
  assert.equal(f.dialog.open, true);
  f.replies.push({ connect: { id: attemptA, state: "cancelled" } });
  f.escape();
  assert.deepEqual(cancellations(f), [[handle, attemptA, "session-a"]]);
});

const cancelledSignIn = {
  connect: { ...waiting.connect, state: "cancelled", reason: "Cancelled by a person." },
  result: { outcome: "done", text: "Cancelled provider sign-in for codex-a." },
};

for (const how of ["Cancel sign-in", "Close", "Escape"]) {
  test(`${how} shows the appropriate sign-in cancellation message`, async () => {
    const f = fixture();
    await signIn(f);
    f.replies.push(waiting, cancelledSignIn);
    await f.save();
    if (how === "Cancel sign-in") {
      f.ui.reviewParts().reauth.children.at(-1).children.at(-1).fire("click");
      await settle();
      assert.equal(f.result.textContent, cancelledSignIn.result.text);
    } else {
      if (how === "Close") {
        f.cancel();
        f.dialog.fire("close");
      } else f.escape();
      await settle();
      assert.equal(f.dialog.open, false);
      assert.equal(f.effects.at(-1), "Sign-in cancelled.");
    }
    assert.deepEqual(cancellations(f), [[handle, attemptA, "session-a"]]);
  });
}

for (const manual of [false, true]) {
  for (const [name, reply, expected] of [
    ["blank text", { ...cancelledSignIn, result: { outcome: "done", text: "   " } }, "Sign-in cancelled."],
    ["failed result", { ...cancelledSignIn, result: { ...cancelledSignIn.result, outcome: "failed" } }],
    ["failed state", { ...cancelledSignIn, connect: { id: attemptA, state: "failed" } }],
    ["unknown result", { ...cancelledSignIn, result: { ...cancelledSignIn.result, outcome: "unknown" } }],
    ["wrong ticket with text", { ...cancelledSignIn, connect: { id: attemptB, state: "cancelled" } }],
    ["completed with text", { ...cancelledSignIn, connect: { id: attemptA, state: "completed" } },
      "Sign-in already completed."],
    ["refused with text", { ...cancelledSignIn, result: { ...cancelledSignIn.result, outcome: "refused" } },
      "The request to cancel sign-in was refused."],
    ["cancelled", { connect: { id: attemptA, state: "cancelled" } }, "Sign-in cancelled."],
    ["connected", { connect: { id: attemptA, state: "connected" } }, "Sign-in already completed."],
    ["refused", { result: refused }, "The request to cancel sign-in was refused."],
    ["unknown", { connect: { id: attemptA, state: "unknown" } }],
    ["still waiting", waiting],
    ["different attempt", { connect: { id: attemptB, state: "cancelled" } }],
    ["missing attempt", { connect: { state: "cancelled" } }],
    ["no state", { result: done }],
    ["contradictory", { connect: { id: attemptA, state: "cancelled" }, result: refused },
      "The request to cancel sign-in was refused."],
  ]) {
    test(`cancel result ${name}, manual=${manual}`, async () => {
      const f = fixture();
      await signIn(f);
      f.replies.push(waiting, reply);
      await f.save();
      if (manual) f.ui.reviewParts().reauth.children.at(-1).children.at(-1).fire("click");
      else f.escape();
      await settle();
      const message = expected ?? "The sign-in status is unknown. Check the account before trying again.";
      assert.equal(f.effects.at(-1), message);
      if (manual) {
        assert.equal(f.result.textContent, message);
        f.escape();
      }
      assert.equal(f.review.reauthPending, false);
      assert.deepEqual(cancellations(f), [[handle, attemptA, "session-a"]]);
    });
  }
}

for (const kind of ["import", "away"]) {
  for (const order of ["current", "dismissed", "new open", "new closed"]) {
    test(`${kind} completion, ${order}`, async () => {
      const f = fixture(), reply = pending(), writes = [];
      f.ui.location.reload = () => writes.push("reload");
      f.ui.window.location = f.ui.location;
      f.ui.sessionStorage = { setItem: () => writes.push("focus") };
      f.replies.push(preview(kind), reply.promise);
      if (kind === "import") {
        f.ui.memoryImportReview("accept", "demo", { name: "example" }, "Review");
      } else {
        f.ui.awayStartBody = () => ({ body: { level: "routine" } });
        f.ui.localStorage = { removeItem() {} };
        f.awayUI.start = f.get("start");
        f.ui.submitAwayStart({ preventDefault() {} });
      }
      await settle();
      const submitted = f.save();
      assert.equal(f.calls.length, 2);
      if (order !== "current") f.escape();
      if (order.startsWith("new")) await f.open("second", preview("second"));
      if (order === "new closed") f.escape();
      reply.resolve(done);
      await submitted;
      const owned = kind === "import" ? ["focus", "reload"] : ["reload"];
      assert.deepEqual(writes, order.startsWith("new") ? [] : owned);
      assert.equal(f.effects.at(-1), "refresh");
      assert.equal(f.dialog.open, order === "new open");
    });
  }
}

test("a new review of sign-in binds only the replacement attempt", async () => {
  const f = fixture(), submitted = pending();
  await signIn(f);
  f.replies.push(drift);
  await f.save();
  assert.equal(f.confirm.textContent, "Review again");
  f.sessions.push({ ok: true, json: async () => ({ form: "session-b" }) });
  f.replies.push({ preview: { form: "ticket-b", key: handle, action: "reauth", attemptId: attemptB } });
  await f.save();
  f.replies.push(submitted.promise, { connect: { id: attemptB, state: "cancelled" } });
  const confirm = f.save();
  f.escape();
  submitted.resolve({ connect: { id: attemptB, accountId: catalogID, state: "waiting" } });
  await confirm;
  assert.deepEqual(cancellations(f), [[handle, attemptB, "session-b"]]);
});

test("add route validation matches core prepare rules and rejects legacy-admitted invalid inputs", () => {
  const { validateRouteAddInput } = fixture();
  const claude = { account: "acct-1", provider: "claude-code", enter: ["headless"] };
  const codex = { account: "acct-3", provider: "codex", enter: ["headless"] };
  const base = (over = {}) => ({
    account: claude,
    model: "claude-sonnet-5-5",
    effort: "",
    limit: "claude-pro-a",
    at: "",
    atBadInput: false,
    loopKey: "",
    maxAt: 5,
    ...over,
  });

  const legacyPlain = /^[A-Za-z0-9._:-]+$/;
  assert.equal(legacyPlain.test("-model"), true);
  assert.equal(legacyPlain.test("m".repeat(129)), true);
  assert.equal(legacyPlain.test("claude-sonnet-4-5@20250929"), false);

  const rejected = [
    ["missing account", { account: null }, "account"],
    ["non-headless account", { account: { account: "acct-9", provider: "claude-code", enter: ["same_conversation"] } }, "account"],
    ["account > 64 bytes", { account: { account: "a".repeat(65), provider: "claude-code", enter: ["headless"] } }, "account"],
    ["empty model", { model: "   " }, "model"],
    ["leading hyphen model", { model: "-model" }, "model"],
    ["bare hyphen model", { model: "-" }, "model"],
    ["model > 128 ASCII bytes", { model: "m".repeat(129) }, "model"],
    ["model > 128 UTF-8 bytes", { model: "é".repeat(65) }, "model"],
    ["model with slash over 128 bytes", { model: "org/" + "m".repeat(125) }, "model"],
    ["model with slash and space", { model: "org/my model" }, "model"],
    ["model with space", { model: "claude sonnet" }, "model"],
    ["model with tab", { model: "claude\tsonnet" }, "model"],
    ["model with nbsp", { model: "claude\u00a0sonnet" }, "model"],
    ["model with bell control", { model: "\x07model" }, "model"],
    ["model with escape control", { model: "\x1bmodel" }, "model"],
    ["model with zero-width space", { model: "claude\u200bsonnet" }, "model"],
    ["model with bom", { model: "\ufeffclaude" }, "model"],
    ["model with line separator", { model: "claude\u2028sonnet" }, "model"],
    ["model with paragraph separator", { model: "claude\u2029sonnet" }, "model"],
    ["codex with effort", { account: codex, effort: "high" }, "effort"],
    ["loop own list with effort", { loopKey: "k-batch", effort: "high" }, "effort"],
    ["leading hyphen effort", { effort: "-high" }, "effort"],
    ["effort > 64 ASCII bytes", { effort: "e".repeat(65) }, "effort"],
    ["effort > 64 UTF-8 bytes", { effort: "é".repeat(33) }, "effort"],
    ["effort with slash", { effort: "high/max" }, "effort"],
    ["effort with space", { effort: "very high" }, "effort"],
    ["effort with zero-width space", { effort: "high\u200b" }, "effort"],
    ["empty limit", { limit: "" }, "limit"],
    ["limit > 128 bytes", { limit: "l".repeat(129) }, "limit"],
    ["limit with slash", { limit: "pool/a" }, "limit"],
    ["limit with space", { limit: "pool a" }, "limit"],
    ["limit with at sign", { limit: "pool@a" }, "limit"],
    ["limit with colon", { limit: "pool:a" }, "limit"],
    ["limit with bom", { limit: "\ufeffpool-a" }, "limit"],
    ["at zero", { at: "0" }, "at"],
    ["at negative", { at: "-1" }, "at"],
    ["at decimal", { at: "1.5" }, "at"],
    ["at scientific notation", { at: "1e2" }, "at"],
    ["at badInput", { at: "", atBadInput: true }, "at"],
    ["at above maxAt", { at: "6", maxAt: 5 }, "at"],
    ["at 2 on empty list", { at: "2", maxAt: 1 }, "at"],
  ];

  for (const [label, over, wantField] of rejected) {
    const res = validateRouteAddInput(base(over));
    assert.equal(res.field, wantField, `${label}: expected field ${wantField}, got ${JSON.stringify(res)}`);
    assert.ok(res.problem.length > 0, `${label}: expected non-empty problem`);
  }

  const accepted = [
    ["standard valid", {}],
    ["model 128 ASCII bytes", { model: "m".repeat(128) }],
    ["model 128 UTF-8 bytes", { model: "é".repeat(64) }],
    ["model with @ and +", { model: "claude-sonnet-4-5@20250929+v1" }],
    ["model with colon", { model: "provider:model-1" }],
    ["standard model with slash", { model: "example-org/example-model" }],
    ["loop model with slash at 128 bytes", { loopKey: "k-batch", model: "org/" + "é".repeat(62) }],
    ["effort 64 ASCII bytes", { effort: "e".repeat(64) }],
    ["limit 128 bytes", { limit: "l".repeat(128) }],
    ["limit starting with hyphen", { limit: "-pool_a.1" }],
    ["codex empty effort", { account: codex, effort: "" }],
    ["loop empty effort", { loopKey: "k-batch", effort: "", maxAt: 1, at: "1" }],
    ["at maxAt boundary", { at: "5", maxAt: 5 }],
    ["account 64 bytes", { account: { account: "a".repeat(64), provider: "claude-code", enter: ["headless"] } }],
  ];

  for (const [label, over] of accepted) {
    const res = validateRouteAddInput(base(over));
    assert.equal(res.problem, "", `${label}: expected valid, got ${JSON.stringify(res)}`);
    assert.equal(res.values.model, base(over).model, label);
  }
});

test("with offered efforts, add route takes only those, on either list and provider", () => {
  const { validateRouteAddInput } = fixture();
  const claude = { account: "acct-1", provider: "claude-code", enter: ["headless"] };
  const codex = { account: "acct-3", provider: "codex", enter: ["headless"] };
  const check = (over) => validateRouteAddInput({ account: codex, model: "example-model", effort: "", limit: "pool-a", at: "", loopKey: "", maxAt: 1, efforts: ["low", "high"], ...over });
  for (const account of [claude, codex]) {
    for (const loopKey of ["", "k-batch"]) {
      const taken = check({ account, loopKey, effort: "high" });
      assert.equal(taken.problem, "", JSON.stringify(taken));
      assert.equal(taken.values.effort, "high");
      assert.equal(check({ account, loopKey }).values.effort, "");
      assert.equal(check({ account, loopKey, effort: "medium" }).field, "effort");
      assert.equal(check({ account, loopKey, effort: "low", efforts: [] }).field, "effort");
    }
  }
});

test("account remove renders summary, lines and caveats, handles retry and confirms with refresh", async () => {
  const f = fixture();
  const removePreview = {
    preview: {
      form: "remove-ticket-1",
      key: "acct-1",
      action: "remove",
      title: "Remove claude-a from the catalog?",
      summary: "Remove claude-a (Claude Code) from accounts.json on this device.",
      lines: [
        [{ t: "Removes only the catalog entry for claude-a from accounts.json." }],
        [{ t: "Referenced by registered loops: example-api, example-docs." }],
      ],
      caveats: [1],
      confirm: "Remove account",
    },
  };
  f.replies.push(removePreview);
  f.ui.openAccountReview("remove", { account: "acct-1" }, "Remove claude-a from catalog");
  await settle();

  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0][0], "accounts/prepare");
  assert.equal(f.calls[0][1].action, "remove");
  assert.equal(f.calls[0][1].account, "acct-1");
  assert.equal(f.calls[0][2], "session");
  const parts = f.ui.reviewParts();
  assert.equal(parts.summary.textContent, removePreview.preview.summary);
  assert.equal(parts.summary.hidden, false);
  assert.equal(parts.lines.children.length, 2);
  assert.equal(parts.lines.children[0].dataset.caveat, undefined);
  assert.equal(parts.lines.children[1].dataset.caveat, "true");
  assert.equal(f.confirm.textContent, "Remove account");
  assert.equal(f.confirm.disabled, false);

  f.replies.push({ outcome: "refused", text: "Account check in progress.", retry: true });
  await f.save();
  assert.equal(f.calls.length, 2);
  assert.equal(f.calls[1][0], "accounts/confirm");
  assert.equal(f.calls[1][1].action, "remove");
  assert.equal(f.calls[1][1].account, undefined);
  assert.equal(f.calls[1][2], "remove-ticket-1");
  assert.equal(f.result.dataset.outcome, "refused");
  assert.equal(f.confirm.textContent, "Review again");
  assert.equal(f.confirm.hidden, false);
  assert.equal(f.confirm.disabled, false);

  f.replies.push({ preview: { ...removePreview.preview, form: "remove-ticket-2" } });
  await f.save();
  assert.equal(f.calls.length, 3);
  assert.equal(f.calls[2][0], "accounts/prepare");
  assert.equal(f.confirm.textContent, "Remove account");

  f.replies.push({ outcome: "done", text: "Removed claude-a from the account catalog." });
  await f.save();
  assert.equal(f.calls.length, 4);
  assert.equal(f.calls[3][0], "accounts/confirm");
  assert.equal(f.calls[3][1].action, "remove");
  assert.equal(f.calls[3][1].account, undefined);
  assert.equal(f.calls[3][2], "remove-ticket-2");
  assert.equal(f.dialog.open, false);
  assert.deepEqual(f.effects.slice(-2), ["Removed claude-a from the account catalog.", "refresh"]);
});

for (const step of ["prepare", "confirm"]) {
  for (const outcome of ["success", "refused", "error"]) {
    test(`account remove late ${step} ${outcome} leaves the next review untouched`, async () => {
      const f = fixture(), old = pending();
      const firstPreview = {
        preview: {
          form: "remove-first",
          key: "acct-1",
          action: "remove",
          title: "Remove claude-a?",
          confirm: "Remove account",
          lines: [[{ t: "Removes claude-a." }]],
        },
      };
      f.replies.push(step === "prepare" ? old.promise : firstPreview);
      f.ui.openAccountReview("remove", { account: "acct-1" }, "Remove claude-a from catalog");
      await settle();
      if (step === "confirm") {
        f.replies.push(old.promise);
        f.save();
        assert.equal(f.calls.at(-1)[0], "accounts/confirm");
      }
      f.escape();
      f.replies.push({
        preview: {
          form: "remove-second",
          key: "acct-2",
          action: "remove",
          title: "Remove claude-b?",
          confirm: "Remove account",
          lines: [[{ t: "Removes claude-b." }]],
        },
      });
      f.ui.openAccountReview("remove", { account: "acct-2" }, "Remove claude-b from catalog");
      await settle();
      const settled = step === "confirm" && outcome === "success";
      const before = f.snapshot(...(settled ? ["refresh"] : []));
      if (outcome === "error") old.reject(new Error("offline"));
      else if (outcome === "refused") old.resolve(refused);
      else old.resolve(step === "prepare" ? firstPreview : { outcome: "done", text: "Removed claude-a." });
      await settle();
      assert.deepEqual(f.snapshot(), before);
    });
  }
}

for (const [label, bodyDataset, sessionInfo] of [
  ["remote body", { mode: "remote" }, null],
  ["non-person body", { person: "false" }, null],
  ["controls-only body", { changes: "controls" }, null],
  ["read-only body", { changes: "off" }, null],
  ["remote info", {}, { form: "session", changes: "remote", person: true }],
  ["controls-only info", {}, { form: "session", changes: "controls", person: true }],
  ["non-person info", {}, { form: "session", changes: "all", person: false }],
  ["read-only info", {}, { form: "session", changes: "off", person: true }],
]) {
  test(`account remove is blocked in ${label}`, async () => {
    const f = fixture();
    Object.assign(f.ui.document.body.dataset, bodyDataset);
    if (sessionInfo) f.sessions.push({ ok: true, json: async () => sessionInfo });
    f.ui.openAccountReview("remove", { account: "acct-1" }, "Remove claude-a from catalog");
    await settle();
    assert.equal(f.calls.length, 0);
    if (sessionInfo) {
      assert.equal(f.result.dataset.outcome, "refused");
      assert.equal(f.confirm.hidden, true);
    } else {
      assert.equal(f.dialog.open, undefined);
    }
  });
}

test("account connect checks UTF-8 bytes after trimming and keeps rejected labels editable", async () => {
  const f = fixture();
  f.ui.openConnectAccountReview([{ id: "codex", name: "Codex" }]);
  const input = f.get("review-connect-label");
  const label = "ก".repeat(40);
  for (const value of [label + "a", "a".repeat(121), "🌱".repeat(31)]) {
    input.value = value;
    f.effects.length = 0;
    await f.save();
    await settle();
    assert.equal(f.calls.length, 0);
    assert.equal(f.result.dataset.outcome, "refused");
    assert.match(f.result.textContent, /120 UTF-8 bytes/);
    assert.equal(input.value, value);
    assert.equal(f.effects.at(-1), "review-connect-label");
    assert.equal(f.confirm.hidden, false);
  }

  input.value = `  ${label}  `;
  f.replies.push({
    preview: {
      form: "ticket",
      key: "codex",
      attemptId: "a".repeat(32),
      title: "Connect account?",
      confirm: "Start sign-in",
      action: "connect_another_account",
    },
  });
  await f.save();
  await settle();
  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0][0], "accounts/prepare");
  assert.deepEqual({ ...f.calls[0][1] }, { action: "connect_another_account", provider: "codex", label });
  assert.equal(f.confirm.textContent, "Start sign-in");
});

test("account connect validates input, prepares, confirms, polls connect/status and refreshes on connected", async () => {
  let pollFn = null;
  const f = fixture();
  f.ui.setTimeout = (fn) => {
    pollFn = fn;
    return 1;
  };
  const attemptId = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa";
  f.ui.openConnectAccountReview([
    { id: "claude-code", name: "Claude Code" },
    { id: "codex", name: "Codex" },
  ]);
  assert.equal(f.dialog.open, true);
  assert.equal(f.review.mode, "connect_input");
  assert.equal(f.confirm.textContent, "Review…");
  assert.equal(f.get("review-connect").hidden, false);

  await f.save();
  assert.equal(f.calls.length, 0);
  assert.equal(f.result.dataset.outcome, "refused");
  assert.equal(f.get("review-connect").hidden, false);

  f.get("review-connect-provider").value = "codex";
  f.get("review-connect-label").value = "  work-codex  ";
  f.replies.push({
    preview: {
      form: "connect-ticket-1",
      key: "codex",
      action: "connect_another_account",
      attemptId,
      title: "Connect work-codex?",
      summary: "Start isolated sign-in for work-codex.",
      lines: [
        [{ t: "Adds work-codex (Codex) to accounts.json." }],
        [{ t: "You already have a Codex account in this catalog." }],
      ],
      caveats: [1],
      confirm: "Start sign-in",
    },
  });
  await f.save();
  await settle();
  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0][0], "accounts/prepare");
  assert.deepEqual({ ...f.calls[0][1] }, {
    action: "connect_another_account",
    provider: "codex",
    label: "work-codex",
  });
  assert.equal(f.calls[0][2], "session");
  assert.equal(f.get("review-connect").hidden, true);
  assert.equal(f.confirm.textContent, "Start sign-in");
  assert.equal(f.confirm.disabled, false);

  f.replies.push({
    result: { outcome: "done", text: "Provider sign-in started for work-codex." },
    connect: {
      id: attemptId,
      accountId: "",
      provider: "codex",
      state: "waiting",
      authorizationUrl: "https://auth.example.com/connect/aaaaaaaa",
    },
  });
  await f.save();
  assert.equal(f.calls.length, 2);
  assert.equal(f.calls[1][0], "accounts/confirm");
  assert.deepEqual({ ...f.calls[1][1] }, { action: "connect_another_account" });
  assert.equal(f.calls[1][2], "connect-ticket-1");
  assert.equal(f.review.reauthPending, true);
  assert.equal(typeof pollFn, "function");

  f.replies.push({
    connect: {
      id: attemptId,
      accountId: "acct-9",
      connectedAccountId: "acct-9",
      provider: "codex",
      state: "connected",
    },
  });
  await pollFn();
  assert.equal(f.calls.length, 3);
  assert.equal(f.calls[2][0], "accounts/connect/status");
  assert.deepEqual({ ...f.calls[2][1] }, { provider: "codex", attemptId });
  assert.equal(f.calls[2][2], "session");
  assert.equal(f.dialog.open, false);
  assert.equal(f.effects.at(-1), "refresh");
});

for (const how of ["escape", "close"]) {
  test(`account connect dismissal via ${how} cancels via accounts/connect/cancel`, async () => {
    const f = fixture();
    const attemptId = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb";
    f.ui.openConnectAccountReview([{ id: "codex", name: "Codex" }]);
    f.get("review-connect-provider").value = "codex";
    f.get("review-connect-label").value = "work-codex";
    f.replies.push({
      preview: {
        form: "connect-ticket-2",
        key: "codex",
        action: "connect_another_account",
        attemptId,
        title: "Connect work-codex?",
        confirm: "Start sign-in",
      },
    });
    await f.save();
    await settle();
    f.replies.push({
      result: { outcome: "done", text: "Started." },
      connect: { id: attemptId, accountId: "", provider: "codex", state: "waiting" },
    });
    await f.save();
    assert.equal(f.review.reauthPending, true);

    f.replies.push({
      connect: { id: attemptId, accountId: "", provider: "codex", state: "cancelled" },
    });
    if (how === "escape") {
      f.escape();
    } else {
      f.cancel();
      f.dialog.fire("close");
    }
    await settle();
    const cancelCalls = f.calls.filter(([path]) => path === "accounts/connect/cancel");
    assert.equal(cancelCalls.length, 1);
    assert.deepEqual({ ...cancelCalls[0][1] }, { provider: "codex", attemptId });
    assert.equal(cancelCalls[0][2], "session");
    assert.equal(f.review.reauthPending, false);
  });
}

for (const step of ["prepare", "confirm"]) {
  for (const outcome of ["success", "refused", "error"]) {
    test(`account connect late ${step} ${outcome} leaves the next review untouched`, async () => {
      const f = fixture(), old = pending();
      const attemptA = "cccccccccccccccccccccccccccccccc";
      const firstPreview = {
        preview: {
          form: "connect-first",
          key: "codex",
          action: "connect_another_account",
          attemptId: attemptA,
          title: "Connect first?",
          confirm: "Start sign-in",
        },
      };
      f.ui.openConnectAccountReview([{ id: "codex", name: "Codex" }]);
      f.get("review-connect-provider").value = "codex";
      f.get("review-connect-label").value = "first-codex";
      f.replies.push(step === "prepare" ? old.promise : firstPreview);
      f.save();
      await settle();
      if (step === "confirm") {
        f.replies.push(old.promise);
        f.save();
        assert.equal(f.calls.at(-1)[0], "accounts/confirm");
      }
      f.escape();
      await f.open("second", preview("second"));
      const before = f.snapshot();
      if (outcome === "error") old.reject(new Error("offline"));
      else if (outcome === "refused") old.resolve(refused);
      else if (step === "prepare") old.resolve(firstPreview);
      else {
        f.replies.push({
          connect: { id: attemptA, accountId: "", provider: "codex", state: "cancelled" },
        });
        old.resolve({
          result: { outcome: "done", text: "Started." },
          connect: { id: attemptA, accountId: "", provider: "codex", state: "waiting" },
        });
      }
      await settle();
      if (step === "confirm" && outcome === "success") {
        const cancels = f.calls.filter(([path]) => path === "accounts/connect/cancel");
        assert.equal(cancels.length, 1);
        assert.deepEqual({ ...cancels[0][1] }, { provider: "codex", attemptId: attemptA });
        assert.deepEqual(f.snapshot().slice(0, -1), before.slice(0, -1));
      } else {
        assert.deepEqual(f.snapshot(), before);
      }
    });
  }
}

test("late connect status poll cannot overwrite a newer review", async () => {
  let pollFn = null;
  const f = fixture();
  f.ui.setTimeout = (fn) => {
    pollFn = fn;
    return 1;
  };
  const attemptId = "dddddddddddddddddddddddddddddddd";
  f.ui.openConnectAccountReview([{ id: "codex", name: "Codex" }]);
  f.get("review-connect-provider").value = "codex";
  f.get("review-connect-label").value = "work-codex";
  f.replies.push({
    preview: {
      form: "connect-poll-ticket",
      key: "codex",
      action: "connect_another_account",
      attemptId,
      title: "Connect work-codex?",
      confirm: "Start sign-in",
    },
  });
  await f.save();
  await settle();
  f.replies.push({
    result: { outcome: "done", text: "Started." },
    connect: { id: attemptId, accountId: "", provider: "codex", state: "waiting" },
  });
  await f.save();

  const latePoll = pending();
  f.replies.push(latePoll.promise);
  const polling = pollFn();
  f.replies.push({
    connect: { id: attemptId, accountId: "", provider: "codex", state: "cancelled" },
  });
  f.escape();
  await f.open("next-route", preview("next-route"));
  const before = f.snapshot();
  latePoll.resolve({
    connect: { id: attemptId, accountId: "acct-9", provider: "codex", state: "connected" },
  });
  await polling;
  await settle();
  assert.deepEqual(f.snapshot(), before);
});

for (const [label, bodyDataset, sessionInfo] of [
  ["remote body", { mode: "remote" }, null],
  ["non-person body", { person: "false" }, null],
  ["controls-only body", { changes: "controls" }, null],
  ["read-only body", { changes: "off" }, null],
  ["remote info", {}, { form: "session", changes: "remote", person: true }],
  ["controls-only info", {}, { form: "session", changes: "controls", person: true }],
  ["non-person info", {}, { form: "session", changes: "all", person: false }],
  ["read-only info", {}, { form: "session", changes: "off", person: true }],
]) {
  test(`account connect is blocked in ${label}`, async () => {
    const f = fixture();
    Object.assign(f.ui.document.body.dataset, bodyDataset);
    if (sessionInfo) f.sessions.push({ ok: true, json: async () => sessionInfo });
    f.ui.openConnectAccountReview([{ id: "codex", name: "Codex" }]);
    if (sessionInfo) {
      f.get("review-connect-provider").value = "codex";
      f.get("review-connect-label").value = "work-codex";
      await f.save();
      await settle();
      assert.equal(f.calls.length, 0);
      assert.equal(f.result.dataset.outcome, "refused");
      assert.equal(f.confirm.hidden, true);
    } else {
      await settle();
      assert.equal(f.calls.length, 0);
      assert.equal(f.dialog.open, undefined);
    }
  });
}

test("account pause_usage_updates renders preview, handles retry and confirms with refresh", async () => {
  const f = fixture();
  const pausePreview = {
    preview: {
      form: "pause-ticket-1",
      key: "acct-1",
      action: "pause_usage_updates",
      title: "Pause automatic usage updates?",
      summary: "Pause automatic usage updates for claude-a.",
      lines: [
        [{ t: "Automatic usage updates turn off for claude-a, including default-on updates." }],
        [{ t: "Updates stay off across selection changes and updates until you turn them back on." }],
        [{ t: "Saved usage evidence keeps its original timestamps." }],
      ],
      confirm: "Pause usage updates",
    },
  };
  f.replies.push(pausePreview);
  f.ui.openAccountReview("pause_usage_updates", { account: "acct-1" }, "Pause usage updates for claude-a");
  await settle();

  assert.equal(f.calls.length, 1);
  assert.equal(f.calls[0][0], "accounts/prepare");
  assert.equal(f.calls[0][1].action, "pause_usage_updates");
  assert.equal(f.calls[0][1].account, "acct-1");
  assert.equal(f.calls[0][2], "session");
  const parts = f.ui.reviewParts();
  assert.equal(parts.title.textContent, "Pause automatic usage updates?");
  assert.equal(parts.summary.textContent, pausePreview.preview.summary);
  assert.equal(parts.lines.children.length, 3);
  assert.equal(f.confirm.textContent, "Pause usage updates");
  assert.equal(f.confirm.disabled, false);

  f.replies.push({ outcome: "review_again", text: "Accounts changed since this review.", retry: true });
  await f.save();
  assert.equal(f.calls.length, 2);
  assert.equal(f.calls[1][0], "accounts/confirm");
  assert.equal(f.calls[1][1].action, "pause_usage_updates");
  assert.equal(f.calls[1][1].account, undefined);
  assert.equal(f.calls[1][2], "pause-ticket-1");
  assert.equal(f.result.dataset.outcome, "review_again");
  assert.equal(f.confirm.textContent, "Review again");
  assert.equal(f.confirm.hidden, false);

  f.replies.push({ preview: { ...pausePreview.preview, form: "pause-ticket-2" } });
  await f.save();
  assert.equal(f.calls.length, 3);
  assert.equal(f.calls[2][0], "accounts/prepare");

  f.replies.push({ outcome: "done", text: "Automatic usage updates paused. Saved evidence retains its time." });
  await f.save();
  assert.equal(f.calls.length, 4);
  assert.equal(f.calls[3][0], "accounts/confirm");
  assert.equal(f.calls[3][1].action, "pause_usage_updates");
  assert.equal(f.calls[3][1].account, undefined);
  assert.equal(f.calls[3][2], "pause-ticket-2");
  assert.equal(f.dialog.open, false);
  assert.deepEqual(f.effects.slice(-2), ["Automatic usage updates paused. Saved evidence retains its time.", "refresh"]);
});

for (const step of ["prepare", "confirm"]) {
  for (const outcome of ["success", "refused", "error"]) {
    test(`account pause_usage_updates late ${step} ${outcome} leaves the next review untouched`, async () => {
      const f = fixture(), old = pending();
      const firstPreview = {
        preview: {
          form: "pause-first",
          key: "acct-1",
          action: "pause_usage_updates",
          title: "Pause automatic usage updates?",
          confirm: "Pause usage updates",
          lines: [[{ t: "Automatic usage updates turn off for claude-a." }]],
        },
      };
      f.replies.push(step === "prepare" ? old.promise : firstPreview);
      f.ui.openAccountReview("pause_usage_updates", { account: "acct-1" }, "Pause usage updates for claude-a");
      await settle();
      if (step === "confirm") {
        f.replies.push(old.promise);
        f.save();
        assert.equal(f.calls.at(-1)[0], "accounts/confirm");
      }
      f.escape();
      f.replies.push({
        preview: {
          form: "pause-second",
          key: "acct-2",
          action: "pause_usage_updates",
          title: "Pause automatic usage updates?",
          confirm: "Pause usage updates",
          lines: [[{ t: "Automatic usage updates turn off for claude-b." }]],
        },
      });
      f.ui.openAccountReview("pause_usage_updates", { account: "acct-2" }, "Pause usage updates for claude-b");
      await settle();
      const settled = step === "confirm" && outcome === "success";
      const before = f.snapshot(...(settled ? ["refresh"] : []));
      if (outcome === "error") old.reject(new Error("offline"));
      else if (outcome === "refused") old.resolve(refused);
      else old.resolve(step === "prepare" ? firstPreview : { outcome: "done", text: "Automatic usage updates paused. Saved evidence retains its time." });
      await settle();
      assert.deepEqual(f.snapshot(), before);
    });
  }
}

for (const [label, bodyDataset, sessionInfo] of [
  ["remote body", { mode: "remote" }, null],
  ["non-person body", { person: "false" }, null],
  ["controls-only body", { changes: "controls" }, null],
  ["read-only body", { changes: "off" }, null],
  ["remote info", {}, { form: "session", changes: "remote", person: true }],
  ["controls-only info", {}, { form: "session", changes: "controls", person: true }],
  ["non-person info", {}, { form: "session", changes: "all", person: false }],
  ["read-only info", {}, { form: "session", changes: "off", person: true }],
]) {
  test(`account pause_usage_updates is blocked in ${label}`, async () => {
    const f = fixture();
    Object.assign(f.ui.document.body.dataset, bodyDataset);
    if (sessionInfo) f.sessions.push({ ok: true, json: async () => sessionInfo });
    f.ui.openAccountReview("pause_usage_updates", { account: "acct-1" }, "Pause usage updates for claude-a");
    await settle();
    assert.equal(f.calls.length, 0);
    if (sessionInfo) {
      assert.equal(f.result.dataset.outcome, "refused");
      assert.equal(f.confirm.hidden, true);
    } else {
      assert.equal(f.dialog.open, undefined);
    }
  });
}

const workKey = (n) => n.toString(16).padStart(32, "0");

function workTableFixture(storage = new Map()) {
  const controls = {};
  let table, focus, filtered;
  function node() {
    const classes = new Set();
    return {
      dataset: {}, classList: {
        contains: (name) => classes.has(name),
        add: (name) => classes.add(name),
        remove: (...names) => names.forEach((name) => classes.delete(name)),
        toggle: (name, value) => value ? classes.add(name) : classes.delete(name),
      },
      setAttribute(name, value) { this[name] = value; },
      focus() { focus = this; },
    };
  }
  const count = node();
  const tools = { querySelector: () => true };
  const ui = {
    URL, TextEncoder, setInterval() {}, window: { addEventListener() {} },
    localStorage: {
      getItem: (k) => storage.get(k),
      setItem: (k, v) => storage.set(k, v),
    },
    document: {
      baseURI: "https://example.com/", addEventListener() {}, createElement: node,
      getElementById: (id) => controls[id.slice(5)] ??= node(),
      querySelector: (s) => s === "#board .work-table" ? table : s === "[data-work-tools]" ? filtered ? null : tools : count,
    },
  };
  const api = runInNewContext(source + "\n({ mountWorkTable, readWorkPreferences, saveWorkPreferences })", ui);
  function mount({ state = workKey(91), filter = false, selected = false } = {}) {
    filtered = filter;
    const events = {};
    const rows = {};
    const group = (...ids) => {
      const body = {
        rows: [],
        append(...items) { this.rows = this.rows.filter((r) => !items.includes(r)).concat(items); },
      };
      for (const id of ids) {
        const row = rows[id] = node();
        row.id = id;
        row.parentElement = body;
        row.rowIndex = Object.keys(rows).length;
        body.rows.push(row);
        if (id === 9) {
          row.querySelector = () => null;
          continue;
        }
        if ([1, 4, 7].includes(id)) row.classList.add("coord");
        if (selected && id === 2) row.classList.add("selected");
        const link = row.link = node();
        link.dataset.workOrder = id === 6 ? "" : workKey(id);
        if ([2, 5, 6].includes(id)) {
          link.dataset.cleanup = id === 5 ? "settled" : "failed";
          link.dataset.workState = id === 2 ? state : workKey(92);
        }
        link.textContent = "Example lane " + id;
        link.before = (...buttons) => {
          for (const button of buttons) {
            row[button.dataset.workAction] = button;
            button.closest = () => row;
          }
        };
        row.closest = () => row;
        row.querySelector = (s) => s === ".state" ? { append(button) { row.hide = button; } } : s === ".coord-sub" ? null : link;
      }
      return body;
    };
    table = {
      tBodies: [group(1, 2, 3, 9, 4, 5, 6), group(7, 8)],
      addEventListener(type, fn) { events[type] = fn; },
      querySelector: () => rows[1].link,
    };
    api.mountWorkTable();
    const fire = (type, target, key) => events[type]({
      target, key, preventDefault() {}, stopPropagation() {}, dataTransfer: { setData() {} },
    });
    const order = () => table.tBodies[0].rows.map((r) => r.id);
    return { rows, fire, order };
  }
  return { ...api, mount, controls, count, focus: () => focus, storage };
}

test("cleanup is reversible, protects details and filters, and expires on state changes", () => {
  const f = workTableFixture();
  const { controls, count } = f;
  const { rows } = f.mount();
  controls["hide-failed"].onclick();
  assert.equal(rows[2].hidden, true);
  assert.equal(rows[6].hidden, true);
  assert.equal(count.textContent, "6");
  assert.equal(f.focus(), controls["show-hidden"]);
  assert.deepEqual(JSON.parse([...f.storage.values()][0]).hidden, [[workKey(2), workKey(91)]]);
  assert.equal(f.mount().rows[6].hidden, false);
  assert.equal(f.mount({ selected: true }).rows[2].hidden, false);
  assert.ok(!f.mount({ filter: true }).rows[2].hidden);
  const again = f.mount().rows;
  assert.equal(again[2].hidden, true);
  controls["show-hidden"].onclick();
  assert.equal(again[2].hidden, false);
  again[2].hide.onclick();
  assert.equal(f.focus(), again[2].link);
  assert.equal(controls["show-hidden"].hidden, true);
  again[2].hide.onclick();
  controls["hide-settled"].onclick();
  const changed = f.mount({ state: workKey(93) }).rows;
  assert.equal(changed[2].hidden, false);
  assert.equal(changed[5].hidden, true);
  controls.restore.onclick();
  assert.equal(changed[5].hidden, false);
  assert.equal(f.mount().rows[2].hidden, false);
});

test("grips keep coordinator blocks together, limit drops, and reset to snapshot order", () => {
  const f = workTableFixture();
  const { rows, order, fire } = f.mount();
  const original = order();
  fire("dragstart", rows[1].grip);
  fire("drop", rows[7]);
  fire("dragstart", rows[2].grip);
  fire("drop", rows[5]);
  assert.deepEqual(order(), original);
  fire("dragstart", rows[1].grip);
  fire("dragover", rows[4]);
  fire("drop", rows[4]);
  assert.deepEqual(order(), [4, 5, 6, 1, 2, 3, 9]);
  assert.ok(!rows[6].classList.contains("work-after"));
  fire("keydown", rows[2].grip, "ArrowDown");
  assert.deepEqual(order(), [4, 5, 6, 1, 3, 2, 9]);
  assert.equal(f.focus(), rows[2].grip);
  const refreshed = workTableFixture(f.storage);
  const next = refreshed.mount();
  assert.deepEqual(next.order(), order());
  next.rows[2].grip.onclick();
  assert.equal(next.rows[2].up.hidden, false);
  next.rows[2].up.onclick();
  assert.deepEqual(next.order(), [4, 5, 6, 1, 2, 3, 9]);
  next.fire("dragstart", next.rows[1].grip);
  next.fire("keydown", next.rows[1].grip, "Escape");
  next.fire("drop", next.rows[4]);
  assert.deepEqual(next.order(), [4, 5, 6, 1, 2, 3, 9]);
  refreshed.controls.reset.onclick();
  assert.deepEqual(next.order(), original);
});

test("preferences reject malformed data, stay bounded and survive unavailable storage in memory", () => {
  for (const value of ["{", "null", '{"order":["bb-1"],"hidden":[["title","state"]]}']) {
    const f = workTableFixture({ get: () => value });
    const prefs = f.readWorkPreferences();
    assert.equal(prefs.hidden.size + prefs.order.length, 0);
  }
  const f = workTableFixture();
  const prefs = f.readWorkPreferences();
  for (let i = 0; i < 700; i++) {
    prefs.hidden.set(workKey(i), workKey(999));
    prefs.order.push(workKey(i));
  }
  f.saveWorkPreferences(prefs);
  const read = f.readWorkPreferences();
  assert.equal(read.order.length, 512);
  assert.equal(read.hidden.size, 512);
  assert.equal(read.hidden.get(workKey(699)), workKey(999));
  for (const storage of [{ get() { throw Error(); } }, { get() {}, set() { throw Error(); } }]) {
    const tab = workTableFixture(storage);
    tab.mount().rows[2].hide.onclick();
    assert.equal(tab.mount().rows[2].hidden, true);
    assert.equal(tab.controls.local.textContent, "Only in this tab");
  }
});

test("a diagnostic capture must match the selected loop and its saved state", () => {
  const { ui } = fixture();
  const loop = "l0123456789ab";
  const readAt = "2026-04-05T10:00:00Z";
  const usage = { period: "7 days", silent: "0", withheld: "0", sent: "0", context: "Unavailable", history: "" };
  const latest = { finishedAt: readAt, freshness: "fresh", head: "0123456789ab", checks: "No head checks observed", reviews: "Reviews unavailable" };
  const cached = { state: "cached", repo: "example-org/example", number: "9007199254740993", latest, historical: [] };
  const valid = (pr, key = loop) => ui.validLoopDiagnostics({ schemaVersion: 2, loop, readAt, usage, pr }, key);
  const unbound = { state: "not_recorded", repo: "", number: "", historical: [] };
  assert.ok(valid(unbound));
  assert.ok(valid(cached));
  assert.ok(valid({ ...cached, state: "historical", latest: undefined, historical: [latest, latest] }));
  assert.equal(valid(cached, "l111111111111"), false);
  for (const invalid of [
    { ...cached, number: 42 },
    { ...cached, state: "historical" },
    { ...cached, latest: { ...latest, freshness: "stale" } },
    { ...cached, latest: { ...latest, checks: "x".repeat(257) } },
    { ...cached, historical: [latest, latest] },
    { ...unbound, historical: [latest] },
    { ...unbound, repo: "example-org/example" },
  ]) assert.equal(valid(invalid), false);
});

test("device activity requires a seven-day UTC period and consistent coverage", () => {
  const { ui } = fixture();
  const period = { schemaVersion: 2, from: "2028-02-24T00:00:00Z", readAt: "2028-03-01T10:00:00.123456789Z", registered: 128 };
  const counts = { silent: 3, withheld: 2, sent: 0, resets: Number.MAX_SAFE_INTEGER, activityPartial: true, resetsPartial: false };
  const doc = { ...period, counted: 3, counts };
  const valid = ui.validDeviceActivity;
  assert.ok(valid(doc));
  assert.ok(valid({ ...period, counted: 0 }));
  assert.ok(valid({ ...period, registered: 0, counted: 0 }));
  for (const change of [
    { schemaVersion: 1 }, { readAt: "2028-03-01T10:00:00+00:00" }, { readAt: "2028-02-30T00:00:00Z" },
    { from: "2028-02-24T00:00:01Z" }, { from: "2028-02-25T00:00:00Z" },
    { counted: 0 }, { counted: -1 }, { counted: 1.5 }, { registered: 2 }, { registered: 129 },
    { counts: null }, { counts: undefined }, { name: "example" },
  ]) assert.equal(valid({ ...doc, ...change }), false);
  for (const change of [
    { silent: 1 }, { withheld: -1 }, { sent: "1" }, { resets: 0.1 }, { sent: 2 ** 53 },
    { activityPartial: 0 }, { resetsPartial: undefined }, { detail: "example" },
  ]) assert.equal(valid({ ...doc, counts: { ...counts, ...change } }), false);
});

test("device activity accepts 512 bytes and cancels an overflowing stream before EOF", async () => {
  const { ui } = fixture();
  ui.TextDecoder = TextDecoder;
  const doc = { schemaVersion: 2, from: "2028-02-24T00:00:00Z", readAt: "2028-03-01T10:00:00Z", registered: 0, counted: 0 };
  for (const size of [512, 513]) {
    const bytes = new TextEncoder().encode(JSON.stringify(doc).padEnd(size));
    const chunks = [bytes.subarray(0, 256), bytes.subarray(256)];
    const events = [];
    const reader = {
      async read() {
        events.push("read");
        return chunks.length ? { done: false, value: chunks.shift() } : { done: true };
      },
      async cancel() { events.push("cancel"); },
    };
    const result = ui.boundedReport({ body: { getReader: () => reader } }, 512);
    if (size === 512) {
      assert.deepEqual({ ...await result }, doc);
      assert.deepEqual(events, ["read", "read", "read"]);
    } else {
      await assert.rejects(result);
      assert.deepEqual(events, ["read", "read", "cancel"]);
    }
  }
});

test("daily context must belong to the week and preserve exact token counts", () => {
  const { ui } = fixture();
  const loop = "l0123456789ab";
  const readAt = "2028-03-01T00:00:00Z";
  const usage = { period: "2028-02-24 – 2028-03-01 UTC", silent: "0", withheld: "0", sent: "0", context: "0 of 200,000 tokens", history: "" };
  const pr = { state: "not_recorded", repo: "", number: "", historical: [] };
  const valid = (days, changes) => ui.validLoopDiagnostics({ schemaVersion: 2, loop, readAt, usage: { ...usage, days, ...changes }, pr }, loop);
  const day = { day: "Thu 24 Feb", lowest: "0", highest: "150,000", last: "0", window: "100,000", estimated: true };
  const later = { day: "Tue 29 Feb", lowest: "0", highest: "9,223,372,036,854,775,807", last: "0", window: "200,000" };
  const today = { ...later, day: "Wed 1 Mar", estimated: false };
  assert.ok(valid(undefined));
  assert.ok(valid([]));
  assert.ok(valid([day, later, today]));
  assert.ok(valid(["Thu 24 Feb", "Fri 25 Feb", "Sat 26 Feb", "Sun 27 Feb", "Mon 28 Feb", "Tue 29 Feb", "Wed 1 Mar"].map((label) => ({ ...day, day: label }))));
  assert.equal(valid([day], { context: "Unavailable" }), false);
  for (const days of [null, {}, [null], [day, day], [later, day], Array(8).fill(day)]) assert.equal(valid(days), false);
  for (const change of [
    { day: "Wed 23 Feb" }, { day: "Thu 2 Mar" }, { day: "Mon 29 Feb" }, { day: "Thu 24 Feb\n" },
    { window: "0" }, { window: null }, { lowest: "-1" }, { highest: "150000" }, { last: "00" },
    { last: 0 }, { last: "1,00" }, { lowest: "1" }, { last: "150,001" }, { highest: "9,223,372,036,854,775,808" },
    { highest: "9,007,199,254,740,992", last: "9,007,199,254,740,993" },
    { estimated: "true" }, { estimated: null }, { source: "extra" },
  ]) assert.equal(valid([{ ...day, ...change }]), false, JSON.stringify(change));
});

test("activity breakdown requires ordered, unique rows and exact totals", () => {
  const { ui } = fixture();
  const loop = "l0123456789ab";
  const pr = { state: "not_recorded", repo: "", number: "", historical: [] };
  const usage = { period: "7 days", silent: "10", withheld: "9", sent: "6", context: "Unavailable", history: "" };
  const valid = (changes) => ui.validLoopDiagnostics({
    schemaVersion: 2, loop, readAt: "2028-03-01T00:00:00Z", usage: { ...usage, ...changes }, pr,
  }, loop);
  const row = (kind, count = "1") => ({ kind, count });
  const named = ["child_busy", "child_error", "child_input", "idle", "idle_unchanged", "input"].map((kind) => row(kind));
  const withheld = [...named, row("other", "3")];
  const sent = ["wake", "nudge", "reprompt", "turn_retry", "handoff", "switch_back"].map((kind) => row(kind));
  const breakdown = { withheld, sent };
  assert.ok(valid({}));
  assert.ok(valid({ breakdown, history: "Some records are missing." }));
  assert.ok(valid({ breakdown, silent: "At least 10", withheld: "At least 9", sent: "At least 6" }));
  assert.ok(valid({ withheld: "0", breakdown: { withheld: [], sent } }));
  assert.ok(valid({ sent: "0", breakdown: { withheld: [row("other", "9")], sent: [] } }));
  for (const bad of [
    null, [], {}, { withheld }, { sent }, { ...breakdown, extra: [] }, { withheld: null, sent }, { withheld, sent: {} },
    { withheld: [null], sent }, { withheld: [row("__proto__", "9")], sent }, { withheld: [row(["idle"], "9")], sent },
    { withheld: [row("network_down", "3"), ...named], sent }, { withheld: [row("other", "3"), ...named], sent },
    { withheld: [row("idle", "5"), row("input", "3"), row("idle")], sent }, { withheld: [row("idle"), row("input", "8")], sent },
    { withheld: [row("input", "4"), row("idle", "4"), row("other")], sent },
    { withheld, sent: sent.toReversed() }, { withheld, sent: [row("wake", "5"), row("wake")] },
    { withheld, sent: [row("wake", "6"), row("nudge", "0")] }, { withheld, sent: [row("idle", "6")] },
    { withheld, sent: [{ ...row("wake", "6"), extra: "" }] },
    ...[6, null, "06", "6 ", "At least 6", "5", "7"].map((count) => ({ withheld, sent: [row("wake", count)] })),
  ]) assert.equal(valid({ breakdown: bad }), false, JSON.stringify(bad));
  for (const changes of [
    { silent: "8" }, { silent: "Unavailable" }, { silent: "1000" }, { sent: "At least 6" },
    { silent: "At least 10", withheld: "At least 9" }, { withheld: "8" },
    { sent: "0", withheld: "0", breakdown: { withheld: [], sent: [] } },
  ]) assert.equal(valid({ breakdown, ...changes }), false);
  const large = (total, count) => valid({ sent: total, breakdown: { withheld, sent: [row("wake", count), row("handoff")] } });
  assert.ok(large("9,223,372,036,854,775,807", "9,223,372,036,854,775,806"));
  assert.equal(large("9,223,372,036,854,775,808", "9,223,372,036,854,775,807"), false);
  assert.equal(large("9,007,199,254,740,992", "9,007,199,254,740,992"), false);
});

for (const [action, payload] of [
  ["clear_account_hold", { account: "acct-1" }],
  ["clear_provider_restriction", { provider: "claude-code" }],
  ["narrow_provider_restriction", { provider: "claude-code", account: "acct-1" }],
]) {
  test(`${action} sends only its own target`, async () => {
    const f = fixture();
    f.replies.push({ preview: { form: "hold-1", key: "acct-1", action, title: "Example?", lines: [], confirm: "Confirm" } });
    f.ui.openAccountReview(action, payload, "Example");
    await settle();
    assert.equal(f.calls[0][0], "accounts/prepare");
    assert.deepEqual({ ...f.calls[0][1] }, { action, ...payload });
  });

  test(`${action} is blocked outside a person's local session`, async () => {
    for (const session of [{ changes: "remote", person: true }, { changes: "controls", person: true }, { changes: "all", person: false }]) {
      const f = fixture();
      f.sessions.push({ ok: true, json: async () => ({ form: "session", ...session }) });
      f.ui.openAccountReview(action, payload, "Example");
      await settle();
      assert.equal(f.calls.length, 0);
      assert.equal(f.result.dataset.outcome, "refused");
    }
  });
}
