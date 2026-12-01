// Confab's passkey glue: the three calls a page makes to WebAuthn, each a
// POST to a route that answers JSON. Buttons opt in with data attributes:
//
//   data-passkey-signin="<options url>|<prove url>"  sign in, first factor
//   data-passkey-prove="<options url>|<prove url>"   a second proof (flow in the cookie)
//   data-passkey-add form: posts to its action, then to data-finish
//
// No framework: the page needs only fetch and navigator.credentials.
(() => {
  const json = async (url, body) => {
    const res = await fetch(url, {
      method: "POST",
      credentials: "same-origin",
      headers: body === undefined ? {} : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const text = await res.text();
    let data = {};
    try { data = text ? JSON.parse(text) : {}; } catch (_) { /* not JSON: an error page */ }
    if (!res.ok) throw new Error(data.error || "HTTP " + res.status);
    return data;
  };
  const show = (el, message) => {
    const out = el.closest("[data-passkey]")?.querySelector("[data-passkey-status]");
    if (out) out.textContent = message;
  };

  // prove asks the server for options, gets a credential and posts it back.
  const prove = async (optionsURL, proveURL) => {
    const { options } = await json(optionsURL);
    const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(options.publicKey || options);
    const cred = await navigator.credentials.get({ publicKey });
    return json(proveURL, cred.toJSON());
  };

  document.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-passkey-signin], [data-passkey-prove]");
    if (!b) return;
    e.preventDefault();
    const [optionsURL, proveURL] = (b.dataset.passkeySignin || b.dataset.passkeyProve).split("|");
    try {
      show(b, "");
      const { next } = await prove(optionsURL, proveURL);
      location.assign(next);
    } catch (err) {
      show(b, err.message);
    }
  });

  document.addEventListener("submit", async (e) => {
    const f = e.target.closest("form[data-passkey-add]");
    if (!f) return;
    e.preventDefault();
    try {
      show(f, "");
      const started = await json(f.action);
      if (started.stale) { location.assign(started.next); return; } // a step-up first
      const { options } = started;
      const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(options.publicKey || options);
      const cred = await navigator.credentials.create({ publicKey });
      const label = new FormData(f).get("label") || "";
      const { recovery_codes: codes, next } = await json(f.dataset.finish + "?label=" + encodeURIComponent(label), cred.toJSON());
      if (codes && codes.length) {
        const pre = document.createElement("pre");
        pre.id = "recovery-codes";
        pre.textContent = codes.join("\n");
        f.after(pre);
        show(f, f.dataset.saveCodes || "");
      } else {
        location.assign(next);
      }
    } catch (err) {
      show(f, err.message);
    }
  });
})();
