// Upload modal: file picking, a 24MB guard, one upload in flight at a time.
// app.js owns profiles, rendering and modal scroll locking; this module talks
// to the upload API and reports back through the handlers passed to bind().
(() => {
  "use strict";

  const $ = (id) => document.getElementById(id);
  const core = window.LVCore;
  const { ROLE_ORDER, t, el, localizeUploadError } = core;
  const MAX_BYTES = 24 * 1024 * 1024;

  let inFlight = false;
  let status = null;
  let handlers = {};
  let bound = false;

  function paintStatus() {
    const node = $("uploadStatus");
    if (!node) return;
    if (!status) {
      node.hidden = true;
      node.textContent = "";
      node.classList.remove("is-error");
      return;
    }
    node.hidden = false;
    node.textContent = t(status.key, status.vars);
    node.classList.toggle("is-error", !!status.isError);
  }

  function setStatus(key, vars, isError) {
    status = key ? { key, vars, isError } : null;
    paintStatus();
  }

  function clearStatus(key) {
    if (!key || (status && status.key === key)) setStatus(null);
  }

  // While a upload runs, every control that could start another one (or hide
  // the modal mid-flight) is disabled; Escape is filtered by app.js via
  // isBusy().
  function setBusy(busy) {
    inFlight = busy;
    for (const id of ["uploadBtn", "uploadPick", "uploadCancel", "uploadClose"]) {
      const node = $(id);
      if (node) node.disabled = busy;
    }
  }

  function open() {
    if (inFlight) return;
    $("uploadError").textContent = "";
    $("uploadModal").hidden = false;
    $("uploadRole").focus();
    if (handlers.onOpen) handlers.onOpen();
    renderRoleChips();
  }

  function close() {
    if (inFlight) return;
    $("uploadModal").hidden = true;
    $("uploadError").textContent = "";
    if (status && status.key === "upload.uploading") setStatus(null);
    if (handlers.onClose) handlers.onClose();
    $("uploadBtn").focus();
  }

  function renderRoleChips() {
    const box = $("uploadRoleChips");
    const input = $("uploadRole");
    if (!box || !input) return;
    const active = document.activeElement;
    const focused = active && active.classList.contains("role-chip") && box.contains(active)
      ? active.dataset.role
      : "";
    box.textContent = "";
    for (const key of ROLE_ORDER) {
      const chip = el("button", "role-chip");
      chip.type = "button";
      chip.dataset.role = key;
      const icon = core.roleIconNode(key);
      if (icon) chip.append(icon);
      chip.append(document.createTextNode(t(`roles.${key}`)));
      chip.addEventListener("click", () => {
        input.value = t(`roles.${key}`);
        input.focus();
      });
      box.append(chip);
    }
    if (!focused) return;
    const next = [...box.querySelectorAll(".role-chip")].find((node) => node.dataset.role === focused);
    if (next) next.focus();
  }

  function pick() {
    if (inFlight) return;
    const input = document.createElement("input");
    input.type = "file";
    input.accept = ".lvs";
    input.onchange = () => {
      if (input.files && input.files[0]) upload(input.files[0], $("uploadRole").value.trim());
    };
    input.click();
  }

  async function upload(file, role) {
    if (inFlight) return;
    const fail = (key, vars) => {
      if ($("uploadModal").hidden) {
        setStatus(key, vars, true);
      } else {
        $("uploadError").textContent = t(key, vars);
        setStatus(null);
      }
    };
    if (!file.name.toLowerCase().endsWith(".lvs")) {
      fail("upload.invalid");
      return;
    }
    if (file.size > MAX_BYTES) {
      fail("upload.tooLarge");
      return;
    }
    $("uploadError").textContent = "";
    setBusy(true);
    setStatus("upload.uploading", { name: file.name }, false);
    try {
      const form = new FormData();
      form.append("file", file);
      if (role) form.append("role", role);
      const response = await fetch("api/upload", { method: "POST", body: form });
      const data = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(data.error || `HTTP ${response.status}`);
      const title = (data.profile && data.profile.title) || t("detail.unknown");
      setBusy(false);
      close();
      // The server trims metadata (and may drop optional fields), so re-read
      // the list instead of keeping the optimistic profile in memory.
      if (handlers.onUploaded) await handlers.onUploaded();
      setStatus("upload.success", { title }, false);
    } catch (err) {
      const text = err && err.message ? err.message : String(err);
      fail("upload.failed", { error: localizeUploadError(text) });
    } finally {
      setBusy(false);
    }
  }

  function bind(options) {
    handlers = options || {};
    if (bound) return;
    bound = true;
    renderRoleChips();
    $("uploadBtn").addEventListener("click", open);
    $("uploadClose").addEventListener("click", close);
    $("uploadCancel").addEventListener("click", close);
    $("uploadModal").addEventListener("click", (event) => {
      if (event.target === $("uploadModal")) close();
    });
    $("uploadPick").addEventListener("click", pick);
  }

  window.LVUpload = {
    bind,
    close,
    clearStatus,
    setStatus,
    isBusy: () => inFlight,
    localize() {
      renderRoleChips();
      paintStatus();
    },
  };
})();
