# Auth & Middleware

The API intercepts incoming requests using standard Gin middleware to handle security, logging, and session validation.

## Middleware Stack

The global middleware stack is applied to the Gin router in `cmd/server/main.go` before any routes are registered:

1. **Logging Middleware (`middleware.LoggingMiddleware`)** records the HTTP method, matched route template, status and latency, including recovered errors.
2. **Recovery Middleware (`middleware.RecoveryMiddleware`)** catches request panics, records their type and call frames, and returns a safe `500 Internal Server Error`.
3. **CORS Middleware (`middleware.CORSMiddleware`)**: Validates the `Origin` header against the allowed origins specified in the configuration, handling pre-flight `OPTIONS` requests and attaching necessary access-control headers.

## Logging

The API, gateway and relay share a structured logger in `packages/safelog`. Errors are recorded using their type, standard SQLSTATE or HTTP status when available, and operation-specific metadata. Raw error messages, request URLs, query strings, credentials, request and response bodies and event payloads are excluded from application logs. Browser error logging follows the same policy.

The gateway load balancer records a route label, status, upstream status and latency. Its request-level error log is suppressed because Nginx includes the full request line in error messages. The development PostgreSQL service disables parameter logging, ordinary error statement logging and verbose error details. Production infrastructure and any additional reverse proxies should also omit credential-bearing URLs, headers, SQL parameter values and request bodies from their own logs.

## Authentication & Session Validation

Unlike the public endpoints (like `/auth/login`), most API routes require a valid user session. This is enforced by applying the `middleware.SessionMiddleware` to protected route groups.

```mermaid
sequenceDiagram
    actor Client
    participant Router as Gin Router
    participant Middleware as SessionMiddleware
    participant Auth as SessionService
    participant PG as PostgreSQL
    participant Handler as Route Handler

    Client->>Router: GET /api/v1/users/@me
    Router->>Middleware: Intercept Request
    
    Middleware->>Middleware: Extract Token (Cookie or Header)
    
    alt Token Missing
        Middleware-->>Client: 401 Unauthorized
    else Token Present
        Middleware->>Auth: ValidateSession(token)
        Auth->>Auth: SHA256(token)
        Auth->>PG: SELECT * FROM sessions WHERE token_hash = $1
        
        alt Valid & Active
            PG-->>Auth: Session Data
            Auth-->>Middleware: Session Object
            Middleware->>Middleware: Context.Set("user_id", ID)
            Middleware->>Handler: Next()
            Handler-->>Client: 200 OK (Response)
        else Revoked or Expired
            PG-->>Auth: Error or Expired Data
            Auth-->>Middleware: Invalid Session Error
            Middleware-->>Client: 401 Unauthorized
        end
    end
```
### Token Extraction
When a request hits a protected route, the `SessionMiddleware` attempts to extract the authentication token:
1. It first checks for an `HttpOnly` cookie matching the `SESSION_COOKIE_NAME` configuration.
2. It accepts a standard `Authorization: Bearer <token>` header. If both credentials are present, they must match for ordinary protected routes. Conflicting credentials receive `409 Conflict`, which prevents requests from an older browser tab from operating against a different account's cookie.

### Session Validation (`internal/auth/session_service.go`)
Once the token string is extracted, it is passed to the `auth.SessionService`. Note that Synapse uses **Opaque Tokens**, not JWTs.
1. **Hash Verification**: The API applies a `SHA256` hash to the provided opaque token and queries the `sessions` PostgreSQL table for a match.
2. **Expiration Check**: It checks if the session `expires_at` is in the past or if `revoked_at` is set.
3. **Context Injection**: If valid, the middleware attaches the `userID` and `sessionID` to the `*gin.Context`.
   ```go
   c.Set("user_id", session.UserID)
   c.Set("session_id", session.ID)
   ```

Invalid or expired sessions receive `401 Unauthorized`. Failure to read a session or device from PostgreSQL receives `500 Internal Server Error` so clients can distinguish a storage failure from an invalid credential.

### Downstream Usage
Handlers downstream can safely extract the `user_id` knowing it has been cryptographically validated:
```go
userID := c.GetInt64("user_id")
```
This ID is then passed directly into the Service layer (e.g., `service.SendMessage(ctx, channelID, userID, req)`), preventing users from spoofing actions on behalf of others.

## Session Lifecycle
- **Creation**: The `auth.Handler.Login` method generates a 32-byte cryptographically secure random token (`crypto/rand`), stores its `SHA256` hash in PostgreSQL, and attaches the raw token as an `HttpOnly` cookie.
- **Revocation**: `POST /auth/logout` revokes the session ID validated by its logout middleware. An explicit bearer token selects the session even if another tab has since replaced the cookie. A matching cookie is expired after successful revocation. A different account's cookie is preserved, and database failures are reported to the client.
- **Cleanup**: A background goroutine in `main.go` periodically sweeps the `sessions` table, permanently deleting records that have been expired for over 30 days.

### Browser logout

The browser immediately closes its account request scope, disconnects the gateway and LiveKit room, and clears account-specific state. React Query uses a separate client for each authentication lifecycle and clears the previous cache when that lifecycle ends. The logout request uses the captured session token. Browsers supporting Web Locks serialize login, registration and logout across tabs so cookie-changing responses cannot overlap. After the server response, the browser navigates to a fresh document. If revocation fails, the browser remains signed out locally and displays that the server session revocation could not be confirmed. Other tabs observe changes to the shared session markers and clear their account state before reloading.
