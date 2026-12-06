// Shows a message and prevents double submits while a slow form is processed.
// The pages work without this script.
document.addEventListener("submit", (event) => {
  const form = event.target;
  const message = form.dataset.busy;
  if (!message || form.dataset.submitting) return;
  form.dataset.submitting = "true";
  const status = document.createElement("p");
  status.setAttribute("role", "status");
  status.className = "alert";
  status.textContent = message;
  form.append(status);
  for (const button of form.querySelectorAll("button[type=submit]")) {
    // Disabled after the browser has collected the form data.
    setTimeout(() => { button.disabled = true; }, 0);
  }
});

// Coming back with the browser's back button must not leave buttons disabled.
window.addEventListener("pageshow", (event) => {
  if (!event.persisted) return;
  for (const form of document.querySelectorAll("form[data-submitting]")) {
    delete form.dataset.submitting;
    form.querySelector("[role=status]")?.remove();
    for (const button of form.querySelectorAll("button[type=submit]")) button.disabled = false;
  }
});
