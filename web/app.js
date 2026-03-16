(function () {
  const $ = (id) => document.getElementById(id);
  const state = {
    baseUrl: localStorage.getItem("base_url") || "",
    token: localStorage.getItem("token") || "",
    username: localStorage.getItem("username") || "",
  };

  const logEl = $("log");

  function log(msg, data) {
    const line = `[${new Date().toLocaleTimeString()}] ${msg}`;
    logEl.textContent = `${line}${data ? `\n${JSON.stringify(data, null, 2)}` : ""}\n` + logEl.textContent;
  }

  function authHeaders(extra) {
    const headers = Object.assign({}, extra || {});
    if (state.token) headers.Authorization = `Bearer ${state.token}`;
    return headers;
  }

  async function api(path, options) {
    const url = `${state.baseUrl}${path}`;
    const resp = await fetch(url, options || {});
    const ct = resp.headers.get("content-type") || "";
    if (ct.includes("application/json")) return resp.json();
    return { code: resp.status, message: await resp.text() };
  }

  function setAuthState() {
    $("authState").textContent = state.token
      ? `已登录: ${state.username || "unknown"}`
      : "未登录";
  }

  function saveBaseUrl() {
    state.baseUrl = $("baseUrl").value.trim();
    localStorage.setItem("base_url", state.baseUrl);
    log("base url saved", { baseUrl: state.baseUrl || "(same-origin)" });
  }

  async function login() {
    const username = $("username").value.trim();
    const password = $("password").value;
    const body = new URLSearchParams({ username, password });
    const r = await api("/user/login", {
      method: "POST",
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body,
    });
    if (r.code !== 0) return log("login failed", r);
    state.token = r.data.token;
    state.username = username;
    localStorage.setItem("token", state.token);
    localStorage.setItem("username", state.username);
    setAuthState();
    log("login success");
  }

  function logout() {
    state.token = "";
    state.username = "";
    localStorage.removeItem("token");
    localStorage.removeItem("username");
    setAuthState();
    log("logout");
  }

  async function sendCode() {
    const email = $("regEmail").value.trim();
    const body = new URLSearchParams({ email });
    const r = await api("/user/send-code", {
      method: "POST",
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body,
    });
    log(r.code === 0 ? "send code success" : "send code failed", r);
  }

  async function register() {
    const username = $("username").value.trim();
    const password = $("password").value;
    const email = $("regEmail").value.trim();
    const code = $("regCode").value.trim();
    const phone = $("regPhone").value.trim();
    const body = new URLSearchParams({ username, password, email, code, phone });
    const r = await api("/user/register", {
      method: "POST",
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body,
    });
    log(r.code === 0 ? "register success" : "register failed", r);
  }

  async function loadProblems() {
    const keyword = encodeURIComponent($("problemKeyword").value.trim());
    const r = await api(`/problem/list?page=1&size=20&keyword=${keyword}`);
    if (r.code !== 0) return log("load problems failed", r);
    const list = r.data.list || [];
    const el = $("problemList");
    el.innerHTML = "";
    list.forEach((p) => {
      const div = document.createElement("div");
      div.className = "item";
      div.innerHTML = `<strong>${p.title}</strong><br/><small>${p.identity}</small>`;
      div.onclick = () => {
        $("problemIdentity").value = p.identity;
        $("submitProblemId").value = p.identity;
      };
      el.appendChild(div);
    });
    log("problems loaded", { count: list.length });
  }

  async function loadProblemDetail() {
    const id = $("problemIdentity").value.trim();
    const r = await api(`/problem/details?identity=${encodeURIComponent(id)}`);
    $("problemDetail").textContent = JSON.stringify(r, null, 2);
  }

  async function submitCode() {
    const problemId = $("submitProblemId").value.trim();
    const submitType = $("submitType").value;
    const code = $("code").value;
    const idem = $("idempotencyKey").value.trim();
    const headers = authHeaders({ "Content-Type": "text/plain; charset=utf-8" });
    if (idem) headers["Idempotency-Key"] = idem;
    const r = await api(`/submit?problem_identity=${encodeURIComponent(problemId)}&type=${encodeURIComponent(submitType)}`, {
      method: "POST",
      headers,
      body: code,
    });
    $("submitResult").textContent = JSON.stringify(r, null, 2);
    log(r.code === 0 ? "submit ok" : "submit failed", r);
  }

  async function loadSubmitDetail() {
    const id = $("submitIdentity").value.trim();
    const r = await api(`/submit/details?identity=${encodeURIComponent(id)}`, {
      headers: authHeaders(),
    });
    $("submitView").textContent = JSON.stringify(r, null, 2);
  }

  async function loadSubmitList() {
    const r = await api("/submit/list?page=1&size=20");
    $("submitView").textContent = JSON.stringify(r, null, 2);
  }

  async function loadQueueMetrics() {
    const r = await api("/metrics/queue", { headers: authHeaders() });
    $("metricsView").textContent = JSON.stringify(r, null, 2);
  }

  async function loadAppMetrics() {
    const r = await fetch(`${state.baseUrl}/metrics/app`, { headers: authHeaders() });
    $("metricsView").textContent = await r.text();
  }

  function bind() {
    $("baseUrl").value = state.baseUrl;
    $("saveBaseUrlBtn").onclick = saveBaseUrl;

    $("loginBtn").onclick = login;
    $("logoutBtn").onclick = logout;
    $("sendCodeBtn").onclick = sendCode;
    $("registerBtn").onclick = register;

    $("loadProblemsBtn").onclick = loadProblems;
    $("loadProblemDetailBtn").onclick = loadProblemDetail;

    $("submitBtn").onclick = submitCode;
    $("loadSubmitDetailBtn").onclick = loadSubmitDetail;
    $("loadSubmitListBtn").onclick = loadSubmitList;

    $("loadQueueMetricsBtn").onclick = loadQueueMetrics;
    $("loadAppMetricsBtn").onclick = loadAppMetrics;
  }

  bind();
  setAuthState();
})();
