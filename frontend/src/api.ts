import { language } from "./i18n";

export type LetterView = {
  title: string;
  avatar: string;
  content: string;
  sign: string;
  music: string;
};

type ErrorPayload = {
  code?: string;
  detail?: string;
};

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly detail: string;

  constructor(status: number, code: string, detail: string) {
    super(detail);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.detail = detail;
  }
}

const requestTimeoutMs = 10000;

async function readError(response: Response): Promise<ApiError> {
  let code = "";
  let detail = "";

  try {
    const body = (await response.json()) as ErrorPayload;
    code = typeof body.code === "string" ? body.code : "";
    detail = typeof body.detail === "string" ? body.detail : "";
  } catch {
    // 响应体不是 JSON 时只保留状态码。
  }

  return new ApiError(response.status, code, detail);
}

async function send(path: string, init: RequestInit): Promise<Response> {
  const headers = new Headers(init.headers);
  headers.set("Accept-Language", language);

  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), requestTimeoutMs);

  try {
    const response = await fetch(path, {
      ...init,
      headers,
      signal: controller.signal,
    });
    if (!response.ok) {
      throw await readError(response);
    }

    return response;
  } finally {
    window.clearTimeout(timer);
  }
}

export async function requestSession(passCode: string): Promise<string> {
  const response = await send("/api/auth", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ passCode }),
  });

  const body = (await response.json()) as { token?: string };
  if (!body.token) {
    throw new ApiError(response.status, "TOKEN_MISSING", "");
  }

  return body.token;
}

export async function requestLetter(token: string): Promise<LetterView> {
  const response = await send("/api/letter", {
    headers: { Authorization: "Bearer " + token },
  });

  return (await response.json()) as LetterView;
}
