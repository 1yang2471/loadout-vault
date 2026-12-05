// Upload modal: file picking, a 24MB guard, one upload in flight at a time,
// and the one-time revoke code that makes a public upload retractable.
// app.js owns profiles, rendering and modal scroll locking; this module talks
// to the upload/revoke APIs and reports back through the handlers passed to bind().
(() => {
  "use strict";

  const $ = (id) => document.getElementById(id);
  const core = window.LVCore;
  const { ROLE_ORDER, t, el, localizeUploadError, copyText } = core;
  const MAX_BYTES = 24 * 1024 * 1024;

  // Errors returned by the DELETE endpoint, mapped here so English users do
  // not see Chinese after a failed revoke.
  const REVOKE_ERROR_MAP = [
    ["缺少撤回码", "The revoke code is missing"],
    ["撤回码不正确", "The revoke code is incorrect"],
    ["快照不存在", "This upload does not exist"],
    ["这份上传没有撤回码（旧版本上传）", "This upload has no revoke code (uploaded by an older version)"],
    ["这份上传没有撤回码", "This upload has no revoke code (uploaded by an older version)"],
    ["无效的快照 ID", "Invalid snapshot ID"],
    ["服务端未配置存储", "The gallery has no storage configured"],
    ["快照读取失败，请稍后重试", "Could not read this upload; try again later"],
    ["快照读取失败", "Could not read this upload; try again later"],
    ["撤回失败，请稍后重试", "Delete failed; try again later"],
    ["撤回失败", "Delete failed"],
  ];

  function localizeRevokeError(text) {
    const value = String(text || "");
    if (core.lang !== "en") return value;
    for (const [zh, en] of REVOKE_ERROR_MAP) {
      if (value.startsWith(zh)) return en + value.slice(zh.length);
    }
    return localizeUploadError(value);
  }

  let inFlight = false;
  let status = null;
  let handlers = {};
  let bound = false;
  let lastShare = null;
  let revoked = false;
  let revokeStatus = null;

  function paintStatus() {
    // The page-level status line sits behind the modal while an upload runs;
    // mirror the "uploading" state inside the dialog so it is visible.
    const progress = $("uploadProgress");
    if (progress) {
      const uploading = !!status && status.key === "upload.uploading";
      progress.hidden = !uploading;
      progress.textContent = uploading ? t(status.key, status.vars) : "";
    }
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

  function paintRevokeStatus() {
    const node = $("revokeExistingStatus");
    if (!node) return;
    node.hidden = !revokeStatus;
    node.classList.toggle("is-error", !!revokeStatus && !!revokeStatus.isError);
    node.textContent = revokeStatus ? t(revokeStatus.key, revokeStatus.vars) : "";
  }

  function setRevokeStatus(key, vars, isError) {
    revokeStatus = key ? { key, vars, isError } : null;
    paintRevokeStatus();
  }

  function clearStatus(key) {
    if (!key || (status && status.key === key)) setStatus(null);
  }

  // While an upload/revoke runs, every control that could start another one or
  // hide the modal mid-flight is disabled; Escape is filtered by app.js.
  function setBusy(busy) {
    inFlight = busy;
    for (const id of [
      "uploadBtn", "uploadPick", "uploadCancel", "uploadClose", "uploadFile",
      "uploadDone", "uploadRevoke", "uploadCopyLink", "uploadCopyToken",
      "revokeExistingBtn", "revokeExistingLink", "revokeExistingToken",
    ]) {
      const node = $(id);
      if (node) node.disabled = busy;
    }
  }

  function paintSuccess() {
    if (revoked) {
      $("uploadSuccessText").textContent = t("upload.revoked");
      $("uploadRevoke").disabled = true;
      return;
    }
    if (!lastShare) return;
    $("uploadSuccessText").textContent = t("upload.success", {
      title: lastShare.title || t("detail.unknown"),
    });
    $("uploadLink").value = lastShare.link;
    $("uploadToken").value = lastShare.token;
    $("uploadRevoke").disabled = false;
  }

  function showSuccess(data) {
    lastShare = {
      id: data.id,
      token: data.revokeToken,
      link: new URL("/?snap=" + encodeURIComponent(data.id), location.origin).href,
      title: (data.profile && data.profile.title) || "",
    };
    revoked = false;
    $("uploadForm").hidden = true;
    $("uploadSuccess").hidden = false;
    paintSuccess();
    $("uploadDone").focus();
  }

  function resetSuccess() {
    lastShare = null;
    revoked = false;
    $("uploadForm").hidden = false;
    $("uploadSuccess").hidden = true;
    $("uploadLink").value = "";
    $("uploadToken").value = "";
    $("uploadRevoke").disabled = false;
    if ($("uploadFile")) $("uploadFile").value = "";
  }

  function open() {
    if (inFlight) return;
    $("uploadError").textContent = "";
    setRevokeStatus(null);
    resetSuccess();
    $("uploadModal").hidden = false;
    $("uploadRole").focus();
    if (handlers.onOpen) handlers.onOpen();
    renderRoleChips();
  }

  function close() {
    if (inFlight) return;
    $("uploadModal").hidden = true;
    $("uploadError").textContent = "";
    resetSuccess();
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
    $("uploadFile").click();
  }

  function fileChosen() {
    const input = $("uploadFile");
    if (input.files && input.files[0]) upload(input.files[0], $("uploadRole").value.trim());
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
    const controller = typeof AbortController !== "undefined" ? new AbortController() : null;
    const timer = controller ? setTimeout(() => controller.abort(), 30000) : null;
    try {
      const form = new FormData();
      form.append("file", file);
      if (role) form.append("role", role);
      const response = await fetch("api/upload", {
        method: "POST",
        body: form,
        signal: controller ? controller.signal : undefined,
      });
      const data = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(data.error || `HTTP ${response.status}`);
      if (!data.revokeToken || !data.id) throw new Error("设置库没有返回撤回码");
      setBusy(false);
      showSuccess(data);
      // Report success before the list refresh: the bytes are already stored,
      // and a slow or failed refresh must not turn into "upload failed".
      setStatus("upload.success", { title: lastShare.title }, false);
      if (handlers.onUploaded) {
        try {
          await handlers.onUploaded(data);
        } catch {
          // The success panel stays; the next open retries the list.
        }
      }
    } catch (err) {
      if (err && err.name === "AbortError") {
        fail("upload.timeout");
        return;
      }
      const text = err && err.message ? err.message : String(err);
      fail("upload.failed", { error: localizeUploadError(text) });
    } finally {
      if (timer) clearTimeout(timer);
      setBusy(false);
      if ($("uploadFile")) $("uploadFile").value = "";
    }
  }

  // Accept a detail link (`?snap=<id>`), a download URL, or a bare ID. The
  // bearer token comes from the upload screen; the link only names the entry.
  function parseShareID(raw) {
    const value = String(raw || "").trim();
    if (!value) return "";
    if (/^[a-z0-9-]{1,64}$/i.test(value)) return value.toLowerCase();
    try {
      const url = new URL(value, location.origin);
      const fromQuery = (url.searchParams.get("snap") || "").trim();
      const fromPath = (String(url.pathname).match(/\/api\/download\/([a-z0-9-]{1,64})$/i) || [])[1] || "";
      const id = fromQuery || fromPath;
      return /^[a-z0-9-]{1,64}$/i.test(id) ? id.toLowerCase() : "";
    } catch {
      return "";
    }
  }

  // One DELETE helper for both revoke paths. A hung request must not leave the
// modal busy forever and block closing it.
  async function deleteUpload(id, token) {
    const controller = typeof AbortController !== "undefined" ? new AbortController() : null;
    const timer = controller ? setTimeout(() => controller.abort(), 30000) : null;
    try {
      const response = await fetch(`api/snapshots/${encodeURIComponent(id)}`, {
        method: "DELETE",
        headers: { "X-Revoke-Token": token },
        signal: controller ? controller.signal : undefined,
      });
      const data = await response.json().catch(() => ({}));
      if (!response.ok) throw new Error(data.error || `HTTP ${response.status}`);
      return data;
    } finally {
      if (timer) clearTimeout(timer);
    }
  }

  // A code saved outside this tab can still delete the upload. Without this
  // form a browser-only uploader who closes the success panel has no way to
  // use the one-time revoke code.
  async function revokeExisting() {
    if (inFlight) return;
    const token = $("revokeExistingToken").value.trim();
    if (!token) {
      setRevokeStatus("upload.revokeExistingMissingToken", null, true);
      $("revokeExistingToken").focus();
      return;
    }
    const id = parseShareID($("revokeExistingLink").value);
    if (!id) {
      setRevokeStatus("upload.revokeExistingMissingLink", null, true);
      $("revokeExistingLink").focus();
      return;
    }
    setBusy(true);
    try {
      await deleteUpload(id, token);
      setRevokeStatus("upload.revokeExistingSuccess", null, false);
      $("revokeExistingLink").value = "";
      $("revokeExistingToken").value = "";
      if (lastShare && lastShare.id === id) {
        revoked = true;
        lastShare = null;
        $("uploadLink").value = "";
        $("uploadToken").value = "";
        paintSuccess();
      }
      // The upload is already deleted; a failing list refresh must not turn
      // this into "delete failed".
      try {
        if (handlers.onRevoked) await handlers.onRevoked(id);
      } catch {
        // Keep the success state.
      }
    } catch (err) {
      if (err && err.name === "AbortError") {
        setRevokeStatus("upload.revokeTimeout", null, true);
        return;
      }
      const text = err && err.message ? err.message : String(err);
      setRevokeStatus("upload.revokeFailed", { error: localizeRevokeError(text) }, true);
    } finally {
      setBusy(false);
      if (revoked) $("uploadRevoke").disabled = true;
    }
  }

  async function revoke() {
    if (!lastShare || inFlight) return;
    const share = lastShare;
    setBusy(true);
    try {
      await deleteUpload(share.id, share.token);
      revoked = true;
      lastShare = null;
      $("uploadLink").value = "";
      $("uploadToken").value = "";
      $("uploadRevoke").disabled = true;
      paintSuccess();
      setStatus("upload.revoked", null, false);
      try {
        if (handlers.onRevoked) await handlers.onRevoked(share.id);
      } catch {
        // The server already deleted it; keep the success state.
      }
    } catch (err) {
      if (err && err.name === "AbortError") {
        $("uploadSuccessText").textContent = t("upload.revokeTimeout");
        return;
      }
      const text = err && err.message ? err.message : String(err);
      $("uploadSuccessText").textContent = t("upload.revokeFailed", { error: localizeRevokeError(text) });
    } finally {
      setBusy(false);
      if (revoked) $("uploadRevoke").disabled = true;
    }
  }

  async function copyValue(input, button) {
    if (!input.value) return;
    const ok = await copyText(input.value);
    const original = button.textContent;
    button.textContent = ok ? t("upload.copied") : t("upload.copyFailed");
    setTimeout(() => {
      if (button.textContent !== original) button.textContent = original;
    }, 1500);
  }

  function bind(options) {
    handlers = options || {};
    if (bound) return;
    bound = true;
    renderRoleChips();
    $("uploadBtn").addEventListener("click", open);
    $("uploadClose").addEventListener("click", close);
    $("uploadCancel").addEventListener("click", close);
    $("uploadDone").addEventListener("click", close);
    $("uploadPick").addEventListener("click", pick);
    $("uploadFile").addEventListener("change", fileChosen);
    $("uploadRevoke").addEventListener("click", revoke);
    $("revokeExistingBtn").addEventListener("click", revokeExisting);
    $("uploadCopyLink").addEventListener("click", () => copyValue($("uploadLink"), $("uploadCopyLink")));
    $("uploadCopyToken").addEventListener("click", () => copyValue($("uploadToken"), $("uploadCopyToken")));
    $("uploadModal").addEventListener("click", (event) => {
      if (event.target === $("uploadModal")) close();
    });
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
      paintSuccess();
      paintRevokeStatus();
    },
  };
})();