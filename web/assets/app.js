/* TenderClock interface. Talks only to /api on this same origin. No inline
   styles are ever written (the strict CSP blocks them): sizes come from classes.
   Money is shown from integer paise the server sends; it is never parsed here —
   the one money parser lives in Go, and amounts are sent as the strings the user
   typed so that parser alone decides what they mean. */
(function () {
  "use strict";

  var STATE = null;
  var formChecklist = []; // the checklist being built for the tender in the edit form

  // ---------- small helpers ----------
  function $(sel, root) { return (root || document).querySelector(sel); }
  function $all(sel, root) { return Array.prototype.slice.call((root || document).querySelectorAll(sel)); }

  function esc(s) {
    return String(s == null ? "" : s).replace(/[&<>"]/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c];
    });
  }

  function api(path, opts) {
    return fetch(path, opts).then(function (r) {
      return r.json().then(function (body) {
        if (!r.ok) throw new Error(body && body.error ? body.error : "request failed (" + r.status + ")");
        return body;
      });
    });
  }

  function flash(msg, level) {
    var f = $("#flash");
    f.textContent = msg;
    if (level) f.setAttribute("data-level", level); else f.removeAttribute("data-level");
    f.hidden = false;
  }
  function clearFlash() { $("#flash").hidden = true; }

  function formatPaise(p) {
    p = Number(p) || 0;
    var neg = p < 0; p = Math.abs(p);
    var rupees = Math.floor(p / 100);
    var frac = String(p % 100).padStart(2, "0");
    var s = String(rupees), out;
    if (s.length <= 3) { out = s; }
    else {
      var head = s.slice(0, -3), tail = s.slice(-3), parts = [];
      while (head.length > 2) { parts.unshift(head.slice(-2)); head = head.slice(0, -2); }
      parts.unshift(head);
      out = parts.join(",") + "," + tail;
    }
    return "\u20b9" + (neg ? "-" : "") + out + "." + frac;
  }

  function widthClass(pct) {
    var w = Math.round((Number(pct) || 0) / 10) * 10;
    if (w < 0) w = 0; if (w > 100) w = 100;
    return "w" + w;
  }

  function title(t) { return (t.ref && t.ref.trim()) || (t.work && t.work.trim()) || "(untitled tender)"; }

  // ---------- tabs ----------
  function showTab(name) {
    $all("[data-tab]").forEach(function (b) {
      var on = b.getAttribute("data-tab") === name;
      b.setAttribute("aria-pressed", on ? "true" : "false");
    });
    $all(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
  }

  // ---------- options ----------
  function fillSelect(sel, items, codeKey, labelKey) {
    sel.innerHTML = items.map(function (i) {
      return '<option value="' + esc(i[codeKey]) + '">' + esc(i[labelKey]) + "</option>";
    }).join("");
  }

  // ---------- load ----------
  function load() {
    return api("/api/state").then(function (s) {
      STATE = s;
      $("#data-file").textContent = s.dataFile;
      $("#data-file-full").textContent = s.dataFile;
      renderAll();
    }).catch(function (e) { flash(e.message, "bad"); });
  }

  function byId(id) {
    for (var i = 0; i < STATE.board.length; i++) if (STATE.board[i].tender.id === id) return STATE.board[i];
    return null;
  }

  function renderAll() {
    renderWeek();
    renderTenders();
    renderEMD();
    renderChecklistPicker();
    if ($("#checklist-pick").value) renderChecklistBody($("#checklist-pick").value);
    renderSettingsForm();
  }

  // ---------- this week ----------
  function recItem(row, lineText, lineHot, extraActions) {
    var t = row.tender;
    var colour = row.submission.colour || "";
    var acts = '<button type="button" data-open="' + esc(t.id) + '">Open</button>' + (extraActions || "");
    return '<div class="rec ' + colour + '">' +
      '<div class="top"><span class="name">' + esc(title(t)) + '</span>' +
      '<span class="meta2">' + esc(row.portalLabel) + (t.department ? " \u00b7 " + esc(t.department) : "") + "</span></div>" +
      '<p class="line' + (lineHot ? " hot" : "") + '">' + esc(lineText) + "</p>" +
      '<div class="acts">' + acts + "</div></div>";
  }

  function group(cls, n, heading, rows, lineFn, hotFn, actFn) {
    if (!rows.length) return "";
    var body = rows.map(function (r) {
      return recItem(r, lineFn(r), hotFn ? hotFn(r) : false, actFn ? actFn(r) : "");
    }).join("");
    return '<div class="weekgroup ' + cls + '"><h3><span class="n">' + n + "</span> " + esc(heading) + "</h3>" + body + "</div>";
  }

  function renderWeek() {
    var w = STATE.week;
    $("#week-asof").textContent = "As of " + w.asOf + ", looking " + w.windowDays + " days ahead. Times use this machine's clock.";
    if (w.quiet) {
      $("#week-body").innerHTML = '<div class="wquiet"><strong>All quiet.</strong> Nothing closes in the next ' +
        w.windowDays + " days, no result is waiting to be recorded, and no EMD is due to be chased. " +
        "Add tenders under <strong>Add or edit a tender</strong>.</div>";
      return;
    }
    var html = "";
    html += group("alert", w.closingThisWeek.length, "Closing in the next 7 days", w.closingThisWeek,
      function (r) { return r.submission.label + (r.submittable ? " \u2014 ready to submit" : " \u2014 " + readyPhrase(r)); },
      function (r) { return r.submission.colour === "red"; });
    html += group("", w.preBidThisWeek.length, "Pre-bid meetings this week", w.preBidThisWeek,
      function (r) { return "pre-bid " + r.preBid.label; });
    html += group("alert", w.missingDeadline.length, "No closing date recorded \u2014 add one", w.missingDeadline,
      function () { return "this tender has no submission closing date, so it cannot be tracked"; }, function () { return true; });
    html += group("alert", w.awaitingResult.length, "Bids closed \u2014 record the result", w.awaitingResult,
      function (r) { return "bids closed (" + r.submission.label + "); record won / lost to start the refund clock"; }, function () { return true; });
    html += group("alert", w.refundsToChase.length, "EMD to chase", w.refundsToChase,
      function (r) { return r.refund.label + " \u2014 " + formatPaise(r.refund.amountPaise); }, function () { return true; });
    html += group("", w.refundsDueSoon.length, "EMD refunds due soon", w.refundsDueSoon,
      function (r) { return r.refund.label + " \u2014 " + formatPaise(r.refund.amountPaise); });
    $("#week-body").innerHTML = html;
  }

  function readyPhrase(r) {
    var rd = r.readiness;
    if (!rd.hasChecklist) return "no checklist yet";
    if (!rd.emdReady) return "EMD not in place";
    if (rd.done < rd.total) return (rd.total - rd.done) + " document(s) outstanding";
    return "ready";
  }

  // ---------- all tenders ----------
  function chip(colour, label) { return '<span class="chip ' + esc(colour || "grey") + '">' + esc(label) + "</span>"; }

  function readinessCell(rd, submittable) {
    if (!rd.hasChecklist) return '<span class="ready">no list</span>';
    var bar = '<span class="bar"><i class="' + widthClass(rd.percent) + '"></i></span>';
    var txt = rd.done + "/" + rd.total;
    var mark = submittable ? ' \u2713' : "";
    return '<span class="ready' + (submittable ? " done" : "") + '">' + bar + " " + txt + mark + "</span>";
  }

  function emdCell(row) {
    var t = row.tender;
    if (!t.emd.required) return '<span class="meta2">not required</span>';
    if (t.emd.exempt) return '<span class="chip green">exempt</span>';
    var out = t.emd.amountPaise > 0 ? formatPaise(t.emd.amountPaise) : "\u2014";
    if (row.band && row.band.applicable && !row.band.inBand) {
      out += ' <span class="chip amber">' + esc(row.band.percent) + " \u2014 check band</span>";
    } else if (row.band && row.band.applicable) {
      out += ' <span class="meta2">' + esc(row.band.percent) + "</span>";
    }
    return out;
  }

  function renderTenders() {
    var rows = STATE.board;
    $("#tender-empty").hidden = rows.length > 0;
    var counts = { closing: 0, closed: 0, nodate: 0, chase: 0 };
    rows.forEach(function (r) {
      if (r.submission.level === "none") counts.nodate++;
      else if (r.submission.level === "closed") counts.closed++;
      else if (r.submission.daysLeft <= STATE.week.windowDays) counts.closing++;
      if (r.refund.level === "overdue") counts.chase++;
    });
    $("#tender-counts").innerHTML =
      countCard("red", counts.closing, "closing \u22647d") +
      countCard("amber", counts.nodate, "no date") +
      countCard("grey", counts.closed, "closed") +
      countCard(counts.chase ? "red" : "grey", counts.chase, "refunds overdue");

    var tb = $("#tender-table tbody");
    tb.innerHTML = rows.map(function (r) {
      var t = r.tender;
      var gone = r.submission.level === "closed";
      return '<tr' + (gone ? ' class="gone"' : "") + ">" +
        td("Closing", chip(r.submission.colour, r.submission.label)) +
        td("Tender", esc(title(t)) + (t.work && t.ref ? '<span class="sub2">' + esc(t.work) + "</span>" : "")) +
        td("Portal", esc(r.portalLabel)) +
        td("ABC", t.abcPaise > 0 ? formatPaise(t.abcPaise) : "\u2014", "amt") +
        td("EMD", emdCell(r), "amt") +
        td("Ready", readinessCell(r.readiness, r.submittable)) +
        td("Stage", esc(r.stageLabel)) +
        td("Refund", chip(r.refund.colour, shortRefund(r.refund))) +
        td("", '<button type="button" data-open="' + esc(t.id) + '">Edit</button> ' +
          '<button type="button" class="danger" data-del="' + esc(t.id) + '">Delete</button>', "acts") +
        "</tr>";
    }).join("");
  }

  function shortRefund(rf) {
    switch (rf.level) {
      case "none": return "\u2014";
      case "awaiting": return "awaiting result";
      case "due": return "due " + (rf.dueBy || "");
      case "overdue": return "OVERDUE";
      case "needsDate": return "needs result date";
      case "unpaid": return "payment not recorded";
      case "released": return "released";
      default: return rf.level;
    }
  }

  function countCard(cls, n, label) {
    return '<div class="c ' + cls + '"><div class="n">' + n + '</div><div class="l">' + esc(label) + "</div></div>";
  }
  function td(label, html, cls) {
    return "<td" + (cls ? ' class="' + cls + '"' : "") + ' data-label="' + esc(label) + '">' + html + "</td>";
  }

  // ---------- EMD vault ----------
  function renderEMD() {
    var rows = STATE.board.filter(function (r) { return r.tender.emd.required || r.tender.emd.amountPaise > 0; });
    $("#emd-empty").hidden = rows.length > 0;
    var c = { overdue: 0, due: 0, released: 0 };
    rows.forEach(function (r) {
      if (r.refund.level === "overdue") c.overdue++;
      else if (r.refund.level === "due") c.due++;
      else if (r.refund.level === "released") c.released++;
    });
    $("#emd-counts").innerHTML =
      countCard(c.overdue ? "red" : "grey", c.overdue, "overdue") +
      countCard("amber", c.due, "due") +
      countCard("green", c.released, "released");

    var tb = $("#emd-table tbody");
    tb.innerHTML = rows.map(function (r) {
      var t = r.tender, e = t.emd;
      var relBtn = (e.required && !e.exempt && !e.releasedOn && e.paidOn && t.stage !== "live" && t.stage !== "submitted")
        ? ' <button type="button" data-release="' + esc(t.id) + '">Mark released today</button>' : "";
      return "<tr>" +
        td("Tender", esc(title(t))) +
        td("Amount", e.exempt ? "exempt" : (e.amountPaise > 0 ? formatPaise(e.amountPaise) : "\u2014"), "amt") +
        td("Instrument", esc(instrumentLabel(e.instrument))) +
        td("Paid", esc(e.paidOn || "\u2014")) +
        td("Stage", esc(r.stageLabel)) +
        td("Refund", chip(r.refund.colour, r.refund.label) + relBtn) +
        "</tr>";
    }).join("");
  }

  function instrumentLabel(code) {
    var m = STATE.instruments.filter(function (i) { return i.code === code; })[0];
    return m ? m.label : (code || "not recorded");
  }

  // ---------- checklist ----------
  function renderChecklistPicker() {
    var sel = $("#checklist-pick");
    var cur = sel.value;
    sel.innerHTML = STATE.board.map(function (r) {
      return '<option value="' + esc(r.tender.id) + '">' + esc(title(r.tender)) + "</option>";
    }).join("");
    if (cur && byId(cur)) sel.value = cur;
  }

  function renderChecklistBody(id) {
    var row = byId(id);
    if (!row) { $("#checklist-body").innerHTML = ""; return; }
    var t = row.tender, rd = row.readiness;
    var ticks = t.checklist.map(function (item, i) {
      return '<li' + (item.done ? ' class="done"' : "") + '><label><input type="checkbox" data-tick="' + i +
        '" data-tid="' + esc(t.id) + '"' + (item.done ? " checked" : "") + "> " + esc(item.text) + "</label></li>";
    }).join("");
    var head = "<h3>" + esc(title(t)) + "</h3><p class=\"where2\">" + esc(row.portalLabel) +
      " \u00b7 " + readyPhrase(row) + " \u00b7 EMD: " + esc(rd.emdNote) + "</p>";
    if (!t.checklist.length) {
      $("#checklist-body").innerHTML = '<div class="sheet">' + head +
        '<p class="empty">No documents listed yet. Use \u201cAdd the starter document list\u201d above, then edit for this tender.</p></div>';
      return;
    }
    $("#checklist-body").innerHTML = '<div class="sheet">' + head + '<ul class="ticks">' + ticks + "</ul></div>";
  }

  // ---------- settings form ----------
  function renderSettingsForm() {
    var s = STATE.settings, b = STATE.business;
    $("#b-name").value = b.name || "";
    $("#b-mse").checked = !!b.mse;
    $("#s-notice").value = s.tiers.noticeDays;
    $("#s-warn").value = s.tiers.warnDays;
    $("#s-urgent").value = s.tiers.urgentDays;
    $("#s-refund").value = s.refundDays;
    $("#s-emd-min").value = Math.round(s.emdMinBasisPoints / 100);
    $("#s-emd-max").value = Math.round(s.emdMaxBasisPoints / 100);
  }

  // ---------- edit form ----------
  function fillEditSelects() {
    fillSelect($("#t-portal"), STATE.portals, "code", "label");
    fillSelect($("#t-emd-inst"), [{ code: "", label: "not recorded" }].concat(STATE.instruments), "code", "label");
    fillSelect($("#t-stage"), STATE.stages, "code", "label");
  }

  function resetForm() {
    $("#tender-form").reset();
    $("#t-id").value = "";
    formChecklist = [];
    $("#edit-title").textContent = "Add a tender";
    $("#band-note").hidden = true;
    if (STATE) {
      $("#t-emd-exempt").checked = !!STATE.business.mse;
      $("#t-stage").value = "live";
    }
  }

  function openEdit(id) {
    var row = byId(id);
    if (!row) return;
    var t = row.tender;
    showTab("edit");
    $("#edit-title").textContent = "Edit: " + title(t);
    $("#t-id").value = t.id;
    $("#t-ref").value = t.ref || "";
    $("#t-portal").value = t.portal;
    $("#t-work").value = t.work || "";
    $("#t-dept").value = t.department || "";
    $("#t-abc").value = t.abcPaise > 0 ? plain(t.abcPaise) : "";
    $("#t-sub-date").value = t.submission.date || "";
    $("#t-sub-time").value = minuteToTime(t.submission.minute);
    $("#t-pre-date").value = t.preBid.date || "";
    $("#t-pre-time").value = minuteToTime(t.preBid.minute);
    $("#t-emd-req").checked = !!t.emd.required;
    $("#t-emd-exempt").checked = !!t.emd.exempt;
    $("#t-emd-basis").value = t.emd.exemptBasis || "";
    $("#t-emd-amt").value = t.emd.amountPaise > 0 ? plain(t.emd.amountPaise) : "";
    $("#t-emd-inst").value = t.emd.instrument || "";
    $("#t-emd-ref").value = t.emd.instrumentRef || "";
    $("#t-emd-paid").value = t.emd.paidOn || "";
    $("#t-stage").value = t.stage;
    $("#t-decided").value = t.decidedOn || "";
    $("#t-emd-released").value = t.emd.releasedOn || "";
    $("#t-emd-relref").value = t.emd.releaseRef || "";
    $("#t-notes").value = t.notes || "";
    formChecklist = (t.checklist || []).map(function (i) { return { text: i.text, done: i.done }; });
    showBand(row.band);
  }

  // plain(paise) formats for a form pre-fill the way Go's FormatPlain does, so it
  // reads back through the server's parser unchanged (no grouping commas).
  function plain(paise) {
    paise = Number(paise) || 0;
    return Math.floor(paise / 100) + "." + String(paise % 100).padStart(2, "0");
  }
  function minuteToTime(m) {
    if (m == null || m < 0 || m > 1439) return "";
    return String(Math.floor(m / 60)).padStart(2, "0") + ":" + String(m % 60).padStart(2, "0");
  }

  function showBand(band) {
    var el = $("#band-note");
    if (band && band.applicable && !band.inBand) { el.textContent = band.note; el.classList.remove("ok"); el.hidden = false; }
    else if (band && band.applicable) { el.textContent = "EMD is " + band.percent + " of the estimated cost \u2014 within the " + band.minPercent + "\u2013" + band.maxPercent + " band."; el.classList.add("ok"); el.hidden = false; }
    else el.hidden = true;
  }

  function submitTender(ev) {
    ev.preventDefault();
    clearFlash();
    var payload = {
      id: $("#t-id").value,
      ref: $("#t-ref").value,
      portal: $("#t-portal").value,
      department: $("#t-dept").value,
      work: $("#t-work").value,
      abc: $("#t-abc").value,
      emd: {
        required: $("#t-emd-req").checked,
        exempt: $("#t-emd-exempt").checked,
        exemptBasis: $("#t-emd-basis").value,
        amount: $("#t-emd-amt").value,
        instrument: $("#t-emd-inst").value,
        instrumentRef: $("#t-emd-ref").value,
        paidOn: $("#t-emd-paid").value,
        releasedOn: $("#t-emd-released").value,
        releaseRef: $("#t-emd-relref").value
      },
      preBidDate: $("#t-pre-date").value,
      preBidTime: $("#t-pre-time").value,
      submissionDate: $("#t-sub-date").value,
      submissionTime: $("#t-sub-time").value,
      stage: $("#t-stage").value,
      decidedOn: $("#t-decided").value,
      notes: $("#t-notes").value,
      checklist: formChecklist
    };
    api("/api/tender", { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) })
      .then(function (saved) {
        return load().then(function () {
          flash("Saved: " + title(saved), "ok");
          resetForm();
          showTab("tenders");
        });
      })
      .catch(function (e) { flash(e.message, "bad"); });
  }

  // ---------- events ----------
  function wire() {
    $all("[data-tab]").forEach(function (b) {
      b.addEventListener("click", function () { showTab(b.getAttribute("data-tab")); });
    });

    $("#week-body").addEventListener("click", onOpenClick);
    $("#tender-table").addEventListener("click", function (ev) {
      var o = ev.target.closest("[data-open]"); if (o) { openEdit(o.getAttribute("data-open")); return; }
      var d = ev.target.closest("[data-del]");
      if (d) {
        var id = d.getAttribute("data-del");
        var row = byId(id);
        if (!window.confirm("Delete " + (row ? title(row.tender) : "this tender") + "? This cannot be undone.")) return;
        api("/api/tender?id=" + encodeURIComponent(id), { method: "DELETE" })
          .then(function () { return load(); }).then(function () { flash("Deleted.", "ok"); })
          .catch(function (e) { flash(e.message, "bad"); });
      }
    });

    $("#emd-table").addEventListener("click", function (ev) {
      var r = ev.target.closest("[data-release]"); if (!r) return;
      var id = r.getAttribute("data-release"); var row = byId(id); if (!row) return;
      var t = JSON.parse(JSON.stringify(row.tender));
      var payload = tenderToInput(t);
      payload.emd.releasedOn = STATE.today;
      api("/api/tender", { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) })
        .then(function () { return load(); }).then(function () { flash("Marked released today.", "ok"); })
        .catch(function (e) { flash(e.message, "bad"); });
    });

    $("#checklist-pick").addEventListener("change", function () { renderChecklistBody(this.value); });
    $("#checklist-body").addEventListener("change", function (ev) {
      var cb = ev.target.closest("[data-tick]"); if (!cb) return;
      api("/api/checklist", {
        method: "PUT", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id: cb.getAttribute("data-tid"), index: Number(cb.getAttribute("data-tick")), done: cb.checked })
      }).then(function () { return load(); }).then(function () {
        $("#checklist-pick").value = cb.getAttribute("data-tid");
        renderChecklistBody(cb.getAttribute("data-tid"));
      }).catch(function (e) { flash(e.message, "bad"); load(); });
    });
    $("#checklist-add-starter").addEventListener("click", function () { addStarterTo($("#checklist-pick").value); });
    $("#checklist-print").addEventListener("click", function () { window.print(); });

    $("#tender-form").addEventListener("submit", submitTender);
    $("#edit-clear").addEventListener("click", function () { setTimeout(resetForm, 0); });
    $("#edit-starter").addEventListener("click", function () {
      formChecklist = STATE.starterChecklist.map(function (text) { return { text: text, done: false }; });
      flash(formChecklist.length + " starter document lines added to this tender \u2014 save, then edit under Bid checklist.", "ok");
    });

    $("#settings-save").addEventListener("click", saveSettings);
    $("#settings-reset").addEventListener("click", function () {
      var d = STATE.defaults;
      saveSettingsPayload({
        tiers: d.tiers, refundDays: d.refundDays,
        emdMinBasisPoints: d.emdMinBasisPoints, emdMaxBasisPoints: d.emdMaxBasisPoints,
        business: { name: $("#b-name").value, mse: $("#b-mse").checked, note: STATE.business.note || "" }
      });
    });

    $("#import-run").addEventListener("click", runImport);
  }

  function onOpenClick(ev) {
    var o = ev.target.closest("[data-open]"); if (o) openEdit(o.getAttribute("data-open"));
  }

  function addStarterTo(id) {
    var row = byId(id); if (!row) { flash("Pick a tender first.", "bad"); return; }
    if (row.tender.checklist && row.tender.checklist.length) { flash("This tender already has a checklist.", null); return; }
    var payload = tenderToInput(JSON.parse(JSON.stringify(row.tender)));
    payload.checklist = STATE.starterChecklist.map(function (text) { return { text: text, done: false }; });
    api("/api/tender", { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) })
      .then(function () { return load(); }).then(function () {
        $("#checklist-pick").value = id; renderChecklistBody(id); flash("Starter list added.", "ok");
      }).catch(function (e) { flash(e.message, "bad"); });
  }

  // tenderToInput converts a server Tender back into the input shape (money as
  // plain strings, deadlines split into date + time) for a round-trip save.
  function tenderToInput(t) {
    return {
      id: t.id, ref: t.ref, portal: t.portal, department: t.department, work: t.work,
      abc: t.abcPaise > 0 ? plain(t.abcPaise) : "",
      emd: {
        required: t.emd.required, exempt: t.emd.exempt, exemptBasis: t.emd.exemptBasis,
        amount: t.emd.amountPaise > 0 ? plain(t.emd.amountPaise) : "",
        instrument: t.emd.instrument, instrumentRef: t.emd.instrumentRef,
        paidOn: t.emd.paidOn, releasedOn: t.emd.releasedOn, releaseRef: t.emd.releaseRef
      },
      preBidDate: t.preBid.date, preBidTime: minuteToTime(t.preBid.minute),
      submissionDate: t.submission.date, submissionTime: minuteToTime(t.submission.minute),
      stage: t.stage, decidedOn: t.decidedOn, notes: t.notes,
      checklist: (t.checklist || []).map(function (i) { return { text: i.text, done: i.done }; })
    };
  }

  function saveSettings() {
    saveSettingsPayload({
      tiers: { noticeDays: num("#s-notice"), warnDays: num("#s-warn"), urgentDays: num("#s-urgent") },
      refundDays: num("#s-refund"),
      emdMinBasisPoints: num("#s-emd-min") * 100,
      emdMaxBasisPoints: num("#s-emd-max") * 100,
      business: { name: $("#b-name").value, mse: $("#b-mse").checked, note: STATE.business.note || "" }
    });
  }
  function saveSettingsPayload(p) {
    api("/api/settings", { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(p) })
      .then(function (s) { STATE = s; renderAll(); flash("Settings saved.", "ok"); })
      .catch(function (e) { flash(e.message, "bad"); });
  }
  function num(sel) { return Number($(sel).value) || 0; }

  function runImport() {
    var f = $("#import-file").files[0];
    if (!f) { flash("Choose a CSV file first.", "bad"); return; }
    var mode = $("#import-mode").value;
    f.text().then(function (text) {
      return api("/api/register.csv?mode=" + encodeURIComponent(mode), {
        method: "POST", headers: { "Content-Type": "text/csv" }, body: text
      });
    }).then(function (rep) {
      var html = '<p class="ok2">Imported. The register now holds ' + rep.tenders + " tender(s).</p>";
      if (rep.warnings && rep.warnings.length) {
        html += '<ul class="warn-list">' + rep.warnings.map(function (w) { return "<li>" + esc(w) + "</li>"; }).join("") + "</ul>";
      }
      $("#import-report").innerHTML = html;
      return load();
    }).catch(function (e) { $("#import-report").innerHTML = '<p class="line hot">' + esc(e.message) + "</p>"; });
  }

  // ---------- go ----------
  document.addEventListener("DOMContentLoaded", function () {
    load().then(function () { fillEditSelects(); resetForm(); wire(); });
  });
})();
