// Thin wrapper over fetch for the backend API. Errors carry the server's
// message; a 401 sends the app back to the login screen.

let onUnauthorized = () => {};
export function setUnauthorizedHandler(fn) {
  onUnauthorized = fn;
}

// limit: ms to wait for the answer. A router that was switched off leaves the
// request hanging, and a browser keeps only a few of them open at a time.
async function request(method, path, body, limit) {
  const opts = { method, headers: {}, credentials: 'same-origin', signal: limit ? AbortSignal.timeout?.(limit) : undefined };
  if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(body);
  }
  const res = await fetch(path, opts);
  let data = null;
  const text = await res.text();
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = text;
    }
  }
  if (res.status === 401 && path !== '/api/login') {
    onUnauthorized();
  }
  if (!res.ok) {
    const msg = (data && data.error) || `HTTP ${res.status}`;
    throw new Error(msg);
  }
  return data;
}

export const api = {
  get: (p, limit = 0) => request('GET', p, undefined, limit),
  post: (p, b = {}, limit = 0) => request('POST', p, b, limit),
  put: (p, b, limit = 0) => request('PUT', p, b, limit),
  del: (p) => request('DELETE', p),
};
