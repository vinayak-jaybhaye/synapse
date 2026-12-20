import axios from "axios";

type LogSeverity = "error" | "warn";

// Axios/SDK errors can contain headers, request bodies, response payloads,
// and signed URLs. Only allow diagnostic categories and numeric HTTP status
// through this boundary, even in development.
export function logError(operation: string, error: unknown, severity: LogSeverity = "error"): void {
  let category = "unknown";
  let status: number | undefined;
  if (axios.isCancel(error)) {
    category = "canceled";
  } else if (axios.isAxiosError(error)) {
    category =
      error.code === "ECONNABORTED" || error.code === "ETIMEDOUT" ? "timeout" : "http_request";
    const responseStatus = error.response?.status;
    if (
      typeof responseStatus === "number" &&
      Number.isInteger(responseStatus) &&
      responseStatus >= 100 &&
      responseStatus <= 599
    ) {
      status = responseStatus;
    }
  } else if (typeof DOMException !== "undefined" && error instanceof DOMException) {
    switch (error.name) {
      case "AbortError":
      case "NotAllowedError":
      case "NotFoundError":
      case "NotReadableError":
      case "OverconstrainedError":
      case "SecurityError":
        category = error.name;
        break;
      default:
        category = "browser_error";
    }
  } else if (error instanceof TypeError) {
    category = "type_error";
  } else if (error instanceof SyntaxError) {
    category = "syntax_error";
  } else if (error instanceof Error) {
    category = "error";
  }
  console[severity](operation, { category, ...(status !== undefined && { status }) });
}
