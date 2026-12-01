// Confab's Web Push glue: one button on the security page subscribes this
// browser, so the organiser is told when a talk is submitted. The three
// routes answer JSON; the worker (sw.js) only shows what the server sends.
//
//   <button data-push-toggle data-key="<key url>" data-subscribe="<url>"
//           data-unsubscribe="<url>" data-worker="<sw.js url>">
(() => {
  const b64 = (s) => Uint8Array.from(atob(s.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
  const post = (url, body) =>
    fetch(url, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

  document.addEventListener("click", async (e) => {
    const btn = e.target.closest("[data-push-toggle]");
    if (!btn) return;
    e.preventDefault();
    const out = btn.closest("[data-push]")?.querySelector("[data-push-status]");
    const say = (m) => { if (out) out.textContent = m; };
    try {
      if (!("serviceWorker" in navigator) || !("PushManager" in window)) throw new Error("This browser can't receive push notifications.");
      const reg = await navigator.serviceWorker.register(btn.dataset.worker);
      await navigator.serviceWorker.ready;
      const existing = await reg.pushManager.getSubscription();
      if (existing) {
        await post(btn.dataset.unsubscribe, { endpoint: existing.endpoint });
        await existing.unsubscribe();
        say(btn.dataset.off);
        return;
      }
      if ((await Notification.requestPermission()) !== "granted") throw new Error(btn.dataset.denied);
      const { key } = await (await fetch(btn.dataset.key, { credentials: "same-origin" })).json();
      const sub = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: b64(key) });
      const res = await post(btn.dataset.subscribe, sub.toJSON());
      if (!res.ok) throw new Error("HTTP " + res.status);
      say(btn.dataset.on);
    } catch (err) {
      say(err.message);
    }
  });
})();
