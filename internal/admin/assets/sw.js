// Shows the notification a push carries: {title, body, data: {path}}.
self.addEventListener("push", (event) => {
  const m = event.data ? event.data.json() : {};
  event.waitUntil(self.registration.showNotification(m.title || "Confab", { body: m.body || "", data: m.data || {} }));
});
self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const path = (event.notification.data && event.notification.data.path) || "/admin/";
  event.waitUntil(self.clients.openWindow(path));
});
