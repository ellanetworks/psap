export class ApiError extends Error {
  readonly status?: number;

  constructor(message: string, status?: number) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

interface ApiFetchOptions {
  method?: string;
  body?: unknown;
}

export async function apiFetch<T>(
  url: string,
  options: ApiFetchOptions = {},
): Promise<T> {
  const { method = "GET", body } = options;

  const init: RequestInit = { method };
  if (body !== undefined) {
    init.headers = { "Content-Type": "application/json" };
    init.body = JSON.stringify(body);
  }

  let response: Response;
  try {
    response = await fetch(url, init);
  } catch {
    throw new ApiError("Cannot reach the server.");
  }

  if (response.status === 204) return undefined as T;

  let data: { result?: T; error?: string } | undefined;
  try {
    data = await response.json();
  } catch {
    data = undefined;
  }

  if (!response.ok) {
    throw new ApiError(
      data?.error || response.statusText || `HTTP ${response.status}`,
      response.status,
    );
  }

  if (data === undefined) {
    throw new ApiError(
      "The server returned an invalid response.",
      response.status,
    );
  }

  return data.result as T;
}
