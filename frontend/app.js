/* Feuillet — interface graphique (hors ligne : aucune ressource réseau). */
(function () {
  "use strict";
  const C = window.Casse, el = C.el, t = C.t;
  let files = [];      // FileInfo renvoyés par files.inspect
  let selected = 0;    // index du fichier actif (opérations sur un seul PDF)
  let password = "";
  let listNode = null;

  const PDF = [{ name: "PDF", pattern: "*.pdf" }];
  const ANY = [{ name: "PDF, images, Office", pattern: "*.pdf;*.jpg;*.jpeg;*.png;*.docx;*.xlsx;*.pptx" }, { name: "*", pattern: "*.*" }];

  async function addPaths(paths) {
    if (!paths || !paths.length) return;
    const known = new Set(files.map((f) => f.path));
    const fresh = paths.filter((p) => !known.has(p));
    const infos = await C.call("files.inspect", { paths: fresh, password });
    files = files.concat(infos);
    renderList();
  }

  async function reinspect() {
    if (!files.length) return;
    files = await C.call("files.inspect", { paths: files.map((f) => f.path), password });
    renderList();
  }

  function meta(f) {
    if (f.error) return "⚠ " + f.error;
    const parts = [f.kind.toUpperCase()];
    if (f.pages) parts.push(t("feuillet.pages", f.pages));
    if (f.locked) parts.push("🔒 " + t("feuillet.ui.locked"));
    else if (f.encrypted) parts.push("🔓");
    if (f.size) parts.push((f.size / 1024 < 1024 ? Math.round(f.size / 1024) + " Ko" : (f.size / 1048576).toFixed(1) + " Mo"));
    return parts.join(" · ");
  }

  function renderList() {
    if (selected >= files.length) selected = Math.max(0, files.length - 1);
    listNode.replaceChildren(...files.map((f, i) => el("li", { class: i === selected ? "sel" : "" },
      el("div", { class: "nm", title: f.path, onclick: () => { selected = i; renderList(); } },
        el("div", null, f.name), el("div", { class: "meta" }, meta(f))),
      el("button", { class: "cx-btn", title: t("feuillet.ui.up"), disabled: i === 0, onclick: () => { [files[i - 1], files[i]] = [files[i], files[i - 1]]; renderList(); } }, "↑"),
      el("button", { class: "cx-btn", title: t("feuillet.ui.down"), disabled: i === files.length - 1, onclick: () => { [files[i + 1], files[i]] = [files[i], files[i + 1]]; renderList(); } }, "↓"),
      el("button", { class: "cx-btn", title: t("feuillet.ui.remove"), onclick: () => { files.splice(i, 1); renderList(); } }, "✕"))));
    if (!files.length) listNode.append(el("li", { class: "cx-mut" }, t("feuillet.ui.nofiles")));
  }

  function renderFiles(box) {
    listNode = el("ul", { class: "fe-list" });
    const drop = el("div", { class: "fe-drop" }, t("feuillet.ui.drop"));
    C.dropZone(drop, () => C.toast(t("feuillet.ui.drop.window"), 3000));
    const pw = el("input", { class: "cx-in", type: "password", autocomplete: "off", placeholder: t("feuillet.ui.password"),
      onchange: (e) => { password = e.target.value; reinspect().catch((er) => C.toast(er.message, 4000)); } });
    box.replaceChildren(el("h2", null, t("feuillet.ui.files")),
      el("div", { class: "cx-row" },
        el("button", { class: "cx-btn pri", onclick: async () => addPaths(await C.call("dialog.open", { title: t("feuillet.ui.add"), filters: ANY, multiple: true })) }, t("feuillet.ui.add")),
        el("button", { class: "cx-btn", onclick: () => { files = []; renderList(); } }, t("feuillet.ui.clear"))),
      drop, listNode, el("label", { class: "cx-lbl" }, t("feuillet.ui.password.label"), pw),
      el("p", { class: "cx-mut" }, t("feuillet.ui.never")));
    renderList();
  }

  function current(pdfOnly) {
    const f = files[selected];
    if (!f) throw new Error(t("feuillet.err.noinput"));
    if (pdfOnly && f.kind !== "pdf") throw new Error(t("feuillet.err.notpdf"));
    return f;
  }

  function paths(kinds) {
    const p = files.filter((f) => !kinds || kinds.includes(f.kind)).map((f) => f.path);
    if (!p.length) throw new Error(t("feuillet.err.noinput"));
    return p;
  }

  // Résultat d'une tâche ou d'une analyse : fichiers produits + rapport.
  function showResult(out, res) {
    const v = el("div");
    C.reportView(v, res.report);
    const outs = (res.outputs || []);
    const list = outs.length ? el("div", { class: "cx-panel" }, el("h2", null, t("feuillet.s.outputs")),
      el("ul", { class: "fe-out" }, outs.map((p) => el("li", null, el("span", { class: "cx-mono" }, p), " ",
        el("button", { class: "cx-btn", onclick: () => C.call("shell.open", { path: p }) }, t("feuillet.ui.open")),
        el("button", { class: "cx-btn", onclick: () => addPaths([p]) }, t("feuillet.ui.addlist")))))) : null;
    out.replaceChildren(...[list, v].filter(Boolean));
  }

  async function runJob(out, job) {
    let res;
    try {
      job.password = password;
      res = await C.busy(out, C.call("job.run", job));
    } catch (e) { out.replaceChildren(C.errorBox(e)); return; }
    showResult(out, res);
  }

  function guard(out, fn) {
    return () => { try { fn(); } catch (e) { out.replaceChildren(C.errorBox(e)); } };
  }

  function input(attrs) { return el("input", Object.assign({ class: "cx-in" }, attrs)); }
  function field(label, node) { return el("label", { class: "cx-lbl" }, label, node); }
  function check(label, attrs) {
    const c = el("input", Object.assign({ type: "checkbox" }, attrs || {}));
    return [c, el("label", { class: "cx-lbl", style: { flexDirection: "row", gap: "6px", alignItems: "center" } }, c, label)];
  }
  function card(title, help, ...body) {
    return el("div", { class: "cx-panel" }, el("h2", null, title), help ? el("p", { class: "cx-mut" }, help) : null, ...body);
  }

  function renderAssemble(sec) {
    const out = el("div");
    const every = input({ type: "number", min: 1, value: 1, style: { width: "6em" } });
    const splitRanges = input({ placeholder: "1-3;4-9;10-z" });
    const extract = input({ placeholder: "1-3,7" });
    const angle = el("select", { class: "cx-in" }, [90, 180, 270].map((a) => el("option", { value: a }, a + "°")));
    const rotPages = input({ placeholder: t("feuillet.ui.allpages") });
    const size = el("select", { class: "cx-in" }, ["A4", "Letter", "A3", "A5", "auto"].map((s) => el("option", { value: s }, s === "auto" ? t("feuillet.ui.imagesize") : s)));
    sec.append(el("div", { class: "fe-grid" },
      card(t("feuillet.op.merge"), t("feuillet.ui.merge.help"),
        el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "merge", inputs: paths(["pdf"]) })) }, t("feuillet.ui.merge"))),
      card(t("feuillet.op.split"), t("feuillet.ui.split.help"),
        field(t("feuillet.ui.every"), every), field(t("feuillet.ui.orranges"), splitRanges),
        el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "split", inputs: [current(true).path],
          every: splitRanges.value.trim() ? 0 : parseInt(every.value, 10) || 1, ranges: splitRanges.value.trim() ? splitRanges.value.split(";") : [] })) }, t("feuillet.ui.split"))),
      card(t("feuillet.op.extract"), t("feuillet.ui.extract.help"), field(t("feuillet.ui.pages"), extract),
        el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "extract", inputs: [current(true).path], pages: extract.value })) }, t("feuillet.ui.extract"))),
      card(t("feuillet.op.rotate"), null, field(t("feuillet.ui.angle"), angle), field(t("feuillet.ui.pages"), rotPages),
        el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "rotate", inputs: [current(true).path], angle: parseInt(angle.value, 10), pages: rotPages.value })) }, t("feuillet.ui.rotate"))),
      card(t("feuillet.op.images"), t("feuillet.ui.images.help"), field(t("feuillet.ui.pagesize"), size),
        el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "images", inputs: paths(["jpeg", "png"]), page_size: size.value })) }, t("feuillet.ui.images")))),
      out);
  }

  function renderProtect(sec) {
    const out = el("div");
    const user = input({ type: "password", autocomplete: "new-password" });
    const owner = input({ type: "password", autocomplete: "new-password" });
    const [np, npL] = check(t("feuillet.ui.noprint"));
    const [nc, ncL] = check(t("feuillet.ui.nocopy"));
    const [nm, nmL] = check(t("feuillet.ui.nomodify"));
    const wm = input({ value: t("feuillet.ui.wm.default") });
    const op = input({ type: "number", min: 0.05, max: 1, step: 0.05, value: 0.25, style: { width: "6em" } });
    const [under, underL] = check(t("feuillet.ui.under"));
    sec.append(el("div", { class: "fe-grid" },
      card(t("feuillet.op.encrypt"), t("feuillet.ui.encrypt.help"), field(t("feuillet.ui.userpw"), user), field(t("feuillet.ui.ownerpw"), owner), npL, ncL, nmL,
        el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "encrypt", inputs: [current(true).path], user_password: user.value,
          owner_password: owner.value, no_print: np.checked, no_copy: nc.checked, no_modify: nm.checked })) }, t("feuillet.ui.encrypt"))),
      card(t("feuillet.op.decrypt"), t("feuillet.ui.decrypt.help"),
        el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "decrypt", inputs: [current(true).path] })) }, t("feuillet.ui.decrypt"))),
      card(t("feuillet.op.watermark"), null, field(t("feuillet.ui.wmtext"), wm), field(t("feuillet.ui.opacity"), op), underL,
        el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "watermark", inputs: [current(true).path], text: wm.value,
          opacity: parseFloat(op.value) || 0.25, under: under.checked })) }, t("feuillet.ui.watermark")))),
      out);
  }

  function renderCheck(sec) {
    const out = el("div");
    const [rec, recL] = check(t("feuillet.ui.recursive"), { checked: true });
    const [kc, kcL] = check(t("feuillet.ui.keepcomments"));
    const [ka, kaL] = check(t("feuillet.ui.keepattach"));
    const [kf, kfL] = check(t("feuillet.ui.keepforms"));
    const analyse = async (p) => {
      try { showResult(out, await C.busy(out, C.call("check", { paths: p, recursive: rec.checked }))); } catch (e) { out.replaceChildren(C.errorBox(e)); }
    };
    sec.append(el("div", { class: "fe-grid" },
      card(t("feuillet.cmd.check"), t("feuillet.ui.check.help"), recL,
        el("div", { class: "cx-row" },
          el("button", { class: "cx-btn pri", onclick: guard(out, () => analyse(paths())) }, t("feuillet.ui.check.files")),
          el("button", { class: "cx-btn", onclick: async () => { const d = await C.call("dialog.folder", { title: t("feuillet.ui.check.folder") }); if (d) analyse([d]); } }, t("feuillet.ui.check.folder")))),
      card(t("feuillet.op.clean"), t("feuillet.ui.clean.help"), kcL, kaL, kfL,
        el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "clean", inputs: paths(["pdf", "jpeg", "png", "docx", "xlsx", "pptx"]),
          keep_comments: kc.checked, keep_attachments: ka.checked, keep_forms: kf.checked })) }, t("feuillet.ui.clean")))),
      out);
  }

  function renderCompress(sec) {
    const out = el("div");
    const dpi = el("select", { class: "cx-in" }, [[96, "feuillet.ui.dpi.screen"], [150, "feuillet.ui.dpi.mail"], [200, "feuillet.ui.dpi.print"]].map(([v, k]) =>
      el("option", { value: v, selected: v === 150 }, v + " dpi — " + t(k))));
    const q = input({ type: "number", min: 30, max: 95, value: 75, style: { width: "6em" } });
    sec.append(card(t("feuillet.op.compress"), t("feuillet.ui.compress.help"), field(t("feuillet.ui.dpi"), dpi), field(t("feuillet.ui.quality"), q),
      el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "compress", inputs: paths(["pdf", "jpeg", "png"]),
        dpi: parseFloat(dpi.value), quality: parseInt(q.value, 10) || 75 })) }, t("feuillet.ui.compress"))), out);
  }

  function renderRedact(sec) {
    const out = el("div");
    const terms = el("textarea", { class: "cx-in", rows: 4, style: { width: "100%" }, placeholder: t("feuillet.ui.terms.ph") });
    const presets = ["rrn", "iban", "email", "phone"].map((p) => check(t("feuillet.ui.preset." + p)));
    const re = input({ placeholder: "\\bDOS-\\d{6}\\b", style: { width: "100%" } });
    sec.append(card(t("feuillet.op.redact"), t("feuillet.ui.redact.help"), field(t("feuillet.ui.terms"), terms),
      el("div", { class: "cx-row" }, presets.map((p) => p[1])), field(t("feuillet.ui.regex"), re),
      el("p", { class: "cx-mut" }, t("feuillet.limit.redact")),
      el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "redact", inputs: [current(true).path],
        terms: terms.value.split("\n").map((s) => s.trim()).filter(Boolean),
        presets: ["rrn", "iban", "email", "phone"].filter((_, i) => presets[i][0].checked),
        patterns: re.value.trim() ? [re.value.trim()] : [] })) }, t("feuillet.ui.redact"))), out);
  }

  // Formulaires : lire les champs du PDF actif, les remplir, écrire une copie.
  function renderForms(sec) {
    const out = el("div");
    const box = el("div");
    const load = async () => {
      const r = await C.busy(out, C.call("form.fields", { path: current(true).path, password }));
      const inputs = {};
      const rows = r.fields.filter((f) => !f.read_only && f.type !== "signature" && f.type !== "button").map((f) => {
        let node;
        if (f.type === "checkbox") node = el("input", { type: "checkbox", checked: !!f.value && f.value !== "Off" });
        else if (f.options && f.options.length) node = el("select", { class: "cx-in" }, [""].concat(f.options).map((o) => el("option", { value: o, selected: o === f.value }, o)));
        else node = input({ value: f.value || "", maxLength: f.max_len || undefined });
        inputs[f.name] = { f, node };
        return field(f.name + (f.required ? " *" : ""), node);
      });
      if (!rows.length) { showResult(out, r); box.replaceChildren(); return; }
      box.replaceChildren(card(t("feuillet.op.fill"), null, ...rows,
        el("button", { class: "cx-btn pri", onclick: guard(out, () => {
          const values = {};
          for (const [name, x] of Object.entries(inputs)) {
            const v = x.f.type === "checkbox" ? String(x.node.checked) : x.node.value;
            if (v !== (x.f.type === "checkbox" ? String(!!x.f.value && x.f.value !== "Off") : (x.f.value || ""))) values[name] = v;
          }
          runJob(out, { op: "fill", inputs: [current(true).path], values });
        }) }, t("feuillet.ui.fill"))));
      out.replaceChildren();
    };
    const certSel = el("select", { class: "cx-in" });
    const reason = input({ placeholder: t("feuillet.ui.reason") });
    const place = input({ placeholder: t("feuillet.ui.location") });
    C.call("sign.list", {}).then((r) => {
      certSel.replaceChildren(...r.certs.map((x) => el("option", { value: x.sha256 }, x.subject + " — " + x.not_after.slice(0, 10))));
      if (!r.certs.length) certSel.append(el("option", { value: "" }, r.report.findings[0] ? r.report.findings[0].title : "—"));
    }).catch(() => {});
    sec.append(card(t("feuillet.ui.sign"), t("feuillet.ui.sign.help"), field(t("feuillet.sign.cert"), certSel), reason, place,
      el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "sign", inputs: [current(true).path],
        cert: certSel.value, reason: reason.value, location: place.value })) }, t("feuillet.ui.sign"))));
    sec.append(card(t("feuillet.cmd.form"), t("feuillet.ui.form.help"),
      el("button", { class: "cx-btn", onclick: () => load().catch((e) => out.replaceChildren(C.errorBox(e))) }, t("feuillet.ui.form.load"))), box, out);
  }

  function renderVerify(sec) {
    const out = el("div");
    sec.append(card(t("feuillet.cmd.verify"), t("feuillet.ui.verify.help"),
      el("button", { class: "cx-btn pri", onclick: guard(out, async () => {
        try { showResult(out, await C.busy(out, C.call("verify", { path: current(true).path, password }))); } catch (e) { out.replaceChildren(C.errorBox(e)); }
      }) }, t("feuillet.ui.verify"))), out);
  }

  function renderText(sec) {
    const out = el("div");
    const term = input({ placeholder: t("feuillet.ui.search.ph") });
    const doText = async () => {
      const r = await C.busy(out, C.call("text", { path: current(true).path, password }));
      const all = r.pages.map((p, i) => "— " + t("feuillet.pages.n", i + 1) + " —\n" + p).join("\n");
      out.replaceChildren(el("div", { class: "cx-panel fe-pages" },
        el("div", { class: "cx-row" }, el("button", { class: "cx-btn", onclick: () => C.copy(all) }, t("feuillet.ui.copy"))),
        el("pre", { class: "cx-mono" }, all)));
    };
    const doSearch = async () => {
      const r = await C.busy(out, C.call("search", { paths: paths(["pdf"]), password, term: term.value }));
      showResult(out, r);
    };
    const wrap = (fn) => () => fn().catch((e) => out.replaceChildren(C.errorBox(e)));
    sec.append(el("div", { class: "fe-grid" },
      card(t("feuillet.cmd.text"), t("feuillet.ui.text.help"), el("button", { class: "cx-btn pri", onclick: wrap(doText) }, t("feuillet.ui.text"))),
      card(t("feuillet.cmd.search"), t("feuillet.ui.search.help"), term,
        el("button", { class: "cx-btn pri", onclick: wrap(doSearch) }, t("feuillet.ui.search"))),
      card(t("feuillet.cmd.compare"), t("feuillet.ui.compare.help"), el("button", { class: "cx-btn", onclick: wrap(async () =>
        showResult(out, await C.busy(out, C.call("compare", { paths: paths(["pdf"]).slice(0, 2), password })))) }, t("feuillet.ui.compare"))),
      card(t("feuillet.cmd.info"), null, el("button", { class: "cx-btn", onclick: wrap(async () =>
        showResult(out, await C.busy(out, C.call("info", { path: current(true).path, password })))) }, t("feuillet.ui.info")))),
      out);
  }

  function renderArchive(sec) {
    const out = el("div");
    const status = el("p", { class: "cx-mut" }, t("app.loading"));
    const langs = ["fra", "nld", "deu", "eng"].map((l) => check(l, { checked: l !== "deu" }));
    const tpath = input({ placeholder: "C:\\Program Files\\Tesseract-OCR\\tesseract.exe", style: { width: "100%" } });
    const refresh = async () => {
      const s = await C.call("ocr.status", { path: tpath.value });
      status.textContent = s.found ? t("feuillet.ui.ocr.found", s.version || s.path, (s.languages || []).join(", ")) : s.message;
    };
    refresh().catch(() => {});
    const cstatus = el("p", { class: "cx-mut" }, t("app.loading"));
    C.call("convert.status", {}).then((s) => { cstatus.textContent = s.found ? s.path : s.message; }).catch(() => {});
    sec.append(el("div", { class: "fe-grid" },
      card(t("feuillet.op.convert"), t("feuillet.ui.convert.help"), cstatus,
        el("button", { class: "cx-btn pri", onclick: guard(out, () => {
          const office = files.map((f) => f.path).filter((p) => /\.(docx?|odt|rtf|txt|xlsx?|ods|pptx?|odp)$/i.test(p));
          if (!office.length) throw new Error(t("feuillet.err.notoffice"));
          runJob(out, { op: "convert", inputs: office });
        }) }, t("feuillet.ui.convert"))),
      card(t("feuillet.op.pdfa"), t("feuillet.ui.pdfa.help"), el("p", { class: "cx-mut" }, t("feuillet.limit.pdfa")),
        el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "pdfa", inputs: [current(true).path] })) }, t("feuillet.ui.pdfa"))),
      card(t("feuillet.op.ocr"), t("feuillet.ui.ocr.help"), status, field(t("feuillet.ui.ocr.path"), tpath),
        el("div", { class: "cx-row" }, langs.map((l) => l[1])),
        el("div", { class: "cx-row" },
          el("button", { class: "cx-btn", onclick: () => refresh().catch((e) => C.toast(e.message, 4000)) }, t("app.refresh")),
          el("button", { class: "cx-btn pri", onclick: guard(out, () => runJob(out, { op: "ocr", inputs: [current(true).path], tesseract: tpath.value,
            langs: ["fra", "nld", "deu", "eng"].filter((_, i) => langs[i][0].checked) })) }, t("feuillet.ui.ocr"))))),
      out);
    C.on("feuillet:progress", (p) => { const b = out.querySelector(".cx-busy"); if (b) b.textContent = t("feuillet.ui.progress", p.done + 1, p.total); });
  }

  function build() {
    renderFiles(document.getElementById("files"));
    C.tabs(document.getElementById("tabs"), document.getElementById("main"), [
      { id: "assemble", label: t("feuillet.ui.tab.assemble"), render: renderAssemble },
      { id: "protect", label: t("feuillet.ui.tab.protect"), render: renderProtect },
      { id: "check", label: t("feuillet.ui.tab.check"), render: renderCheck },
      { id: "compress", label: t("feuillet.ui.tab.compress"), render: renderCompress },
      { id: "redact", label: t("feuillet.ui.tab.redact"), render: renderRedact },
      { id: "forms", label: t("feuillet.ui.tab.forms"), render: renderForms },
      { id: "verify", label: t("feuillet.ui.tab.verify"), render: renderVerify },
      { id: "text", label: t("feuillet.ui.tab.text"), render: renderText },
      { id: "archive", label: t("feuillet.ui.tab.archive"), render: renderArchive },
    ]);
  }
  C.on("feuillet:drop", (p) => addPaths(p).catch((e) => C.toast(e.message, 4000)));
  C.init({ letter: "F", onLang: build }).then(build).catch((e) => document.body.append(C.errorBox(e)));
})();
