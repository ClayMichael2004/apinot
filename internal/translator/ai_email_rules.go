package translator

import (
	"strings"
	"sync"
)

// Verified OpenAI API HTTP/type/code error rules (ordered specific -> general).
var openaiRules = []Rule{
	{
		ID:          "openai_context_length_exceeded",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\bcontext_length_exceeded\b`,
		Title:       "HTTP 400 (context_length_exceeded): Prompt + Max Tokens Too Long",
		Explanation: "Input messages plus requested completion max_tokens exceeded the selected OpenAI model's maximum context window.",
		Action:      "Trim conversation history, summarize earlier turns, lower max_tokens, or switch to a larger-context model.",
	},
	{
		ID:          "openai_invalid_value",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\binvalid_value\b`,
		Title:       "HTTP 400 (invalid_value): Out-of-Range Parameter Value",
		Explanation: "A field in your OpenAI request JSON had an unsupported enum or out-of-range value (e.g. negative temperature or bad role).",
		Action:      "Check the 'param' field in the error JSON and clamp the parameter to its documented OpenAI range.",
	},
	{
		ID:          "openai_missing_required_parameter",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\bmissing_required_parameter\b`,
		Title:       "HTTP 400 (missing_required_parameter): Omitted Mandatory Field",
		Explanation: "The request omitted a mandatory JSON property required by that OpenAI endpoint (such as model or input/messages).",
		Action:      "Check the 'param' field in the JSON error response and supply the required property.",
	},
	{
		ID:          "openai_unknown_parameter",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\bunknown_parameter\b`,
		Title:       "HTTP 400 (unknown_parameter): Unrecognized JSON Field",
		Explanation: "The request included a parameter name not supported by the target endpoint or model (e.g. max_tokens vs max_completion_tokens).",
		Action:      "Remove or rename the unsupported field reported in the error JSON to match the current OpenAI API schema.",
	},
	{
		ID:          "openai_content_policy_violation",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\bcontent_policy_violation\b`,
		Title:       "HTTP 400 (content_policy_violation): Rejected by Safety Filters",
		Explanation: "The prompt, uploaded image, or requested generation triggered OpenAI's safety moderation policies.",
		Action:      "Do not blindly retry; sanitize or reframe user input and handle safety refusals gracefully in UX.",
	},
	{
		ID:          "openai_invalid_request_error",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\binvalid_request_error\b`,
		Title:       "HTTP 400 (invalid_request_error): Malformed OpenAI Request Payload",
		Explanation: "The OpenAI API rejected the request due to invalid JSON structure, wrong types, or unsupported model options.",
		Action:      "Inspect the error 'message' and 'param' fields and validate request fields against the OpenAI API reference.",
	},
	{
		ID:          "openai_invalid_api_key",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\binvalid_api_key\b`,
		Title:       "HTTP 401 (invalid_api_key): Wrong, Revoked, or Malformed API Key",
		Explanation: "OpenAI rejected the Bearer token because it was typed incorrectly, revoked, or copied with extra whitespace.",
		Action:      "Rotate or copy a fresh key from platform.openai.com/api-keys and update OPENAI_API_KEY.",
	},
	{
		ID:          "openai_missing_scope",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\bmissing_scope\b`,
		Title:       "HTTP 401 (missing_scope): Restricted API Key Lacks Permission",
		Explanation: "You used a Project/Restricted OpenAI API key that does not have the required read/write scope for this endpoint.",
		Action:      "Grant the needed scope in OpenAI Project Settings -> API keys, or switch to a key with full permissions.",
	},
	{
		ID:          "openai_authentication_error",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\bauthentication_error\b`,
		Title:       "HTTP 401 (authentication_error): OpenAI Authentication Failed",
		Explanation: "Authorization Bearer credentials were missing, invalid, or mismatched with your organization/project header.",
		Action:      "Verify OPENAI_API_KEY (and optional OpenAI-Organization / OpenAI-Project headers) are valid and active.",
	},
	{
		ID:          "openai_unsupported_country",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\bunsupported_country_region_territory\b`,
		Title:       "HTTP 403 (unsupported_country_region_territory): Blocked Region",
		Explanation: "OpenAI rejected the API request because its source IP resolved to a country, region, or territory where OpenAI API access is restricted.",
		Action:      "Run requests from a supported cloud region or verify your egress NAT gateway IP geolocation.",
	},
	{
		ID:          "openai_model_not_found",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\bmodel_not_found\b`,
		Title:       "HTTP 404 (model_not_found): Unknown or Unentitled Model ID",
		Explanation: "The requested model ID has a typo, was deprecated, or your OpenAI organization/tier has not unlocked access to it.",
		Action:      "Verify the exact model slug via GET /v1/models and check org verification / tier entitlements.",
	},
	{
		ID:          "openai_insufficient_quota",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\binsufficient_quota\b`,
		Title:       "HTTP 429 (insufficient_quota): Prepaid Credits Depleted ($0.00 Balance)",
		Explanation: "Your OpenAI API account has run out of prepaid credits, hit its monthly budget, or had a billing payment fail.",
		Action:      "Do not retry automatically. Go to platform.openai.com/account/billing and add prepaid credits or raise your budget.",
	},
	{
		ID:          "openai_credit_balance_exhausted",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\bcredit_balance_exhausted\b`,
		Title:       "HTTP 429 (credit_balance_exhausted): OpenAI Credit Balance Zero",
		Explanation: "Your organization's prepaid OpenAI credit grant or wallet balance reached zero.",
		Action:      "Do not retry. Add funds or enable auto-recharge under platform.openai.com/settings/organization/billing.",
	},
	{
		ID:          "openai_org_spend_limit",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\borganization_spend_limit_exceeded\b`,
		Title:       "HTTP 429 (organization_spend_limit_exceeded): Monthly Hard Cap Reached",
		Explanation: "OpenAI blocked further requests because your organization hit its configured hard monthly spend limit.",
		Action:      "Increase the monthly spend limit in OpenAI Organization Billing Limits or wait for the billing cycle reset.",
	},
	{
		ID:          "openai_rate_limit",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)(?:\brate_limit_error\b|openai[^\n]{0,80}\brate_limit_exceeded\b|\brate_limit_exceeded\b[^\n]{0,80}openai)`,
		Title:       "HTTP 429 (rate_limit_error): Per-Minute RPM/TPM Limit Exceeded",
		Explanation: "You exceeded OpenAI's Requests Per Minute (RPM) or Tokens Per Minute (TPM) ceiling for your usage tier.",
		Action:      "Safe to retry using jittered exponential backoff; respect Retry-After / x-ratelimit-reset-* headers or raise your tier.",
	},
	{
		ID:          "openai_server_overloaded",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)(?:\bserver_is_overloaded\b|\bslow_down\b|\bservice_unavailable_error\b)`,
		Title:       "HTTP 502 / 503 (server_is_overloaded / slow_down): OpenAI Capacity Load",
		Explanation: "OpenAI's inference engines are temporarily overloaded or shed load under high traffic.",
		Action:      "Retry with exponential backoff + jitter; consider reducing burst concurrency.",
	},
	{
		ID:          "openai_server_error",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)\bserver_error\b`,
		Title:       "HTTP 500 (server_error): Transient OpenAI Server Fault",
		Explanation: "An unexpected internal error occurred on OpenAI's servers while executing your request.",
		Action:      "Safe to retry briefly with exponential backoff and check status.openai.com.",
	},
}

var (
	geminiOnce   sync.Once
	geminiIndex  map[string]int
	geminiTokens = []string{
		"INVALID_ARGUMENT",
		"FAILED_PRECONDITION",
		"UNAUTHENTICATED",
		"PERMISSION_DENIED",
		"NOT_FOUND",
		"ABORTED",
		"RESOURCE_EXHAUSTED",
		"CANCELLED",
		"INTERNAL",
		"UNIMPLEMENTED",
		"UNAVAILABLE",
		"DEADLINE_EXCEEDED",
	}
)

func ensureGeminiIndex() {
	geminiOnce.Do(func() {
		geminiIndex = make(map[string]int, len(geminiRules))
		for i, r := range geminiRules {
			tok := strings.TrimSuffix(strings.TrimPrefix(r.PatternRaw, `\b`), `\b`)
			geminiIndex[tok] = i
		}
	})
}

func isASCIIWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func matchGeminiCodes(clean string) []Rule {
	ensureGeminiIndex()

	var matches []Rule
	var seen map[int]bool
	for _, tok := range geminiTokens {
		off := 0
		for off < len(clean) {
			rel := strings.Index(clean[off:], tok)
			if rel < 0 {
				break
			}
			pos := off + rel
			end := pos + len(tok)
			leftOK := pos == 0 || !isASCIIWordByte(clean[pos-1])
			rightOK := end == len(clean) || !isASCIIWordByte(clean[end])
			if leftOK && rightOK {
				if idx, ok := geminiIndex[tok]; ok {
					if seen == nil {
						seen = make(map[int]bool, 2)
					}
					if !seen[idx] {
						seen[idx] = true
						matches = append(matches, geminiRules[idx])
					}
				}
				break
			}
			off = end
		}
	}
	return matches
}

// All 12 canonical gRPC status codes documented for Google Gemini API.
// Case-sensitive exact tokens prevent ordinary lowercase words ("internal", "cancelled") from false-matching.
var geminiRules = []Rule{
	{
		ID:          "gemini_invalid_argument",
		Provider:    "Google Gemini",
		PatternRaw:  `\bINVALID_ARGUMENT\b`,
		Title:       "HTTP 400 (INVALID_ARGUMENT): Malformed Request or Token Limit Exceeded",
		Explanation: "Gemini rejected the request due to invalid JSON syntax, bad parameter types/values, or exceeding input context limits.",
		Action:      "Inspect the response error details, validate schema fields, or trim prompt tokens before resending.",
	},
	{
		ID:          "gemini_failed_precondition",
		Provider:    "Google Gemini",
		PatternRaw:  `\bFAILED_PRECONDITION\b`,
		Title:       "HTTP 400 (FAILED_PRECONDITION): Region Free-Tier Limit or Billing Required",
		Explanation: "Gemini cannot execute this request in the current state — commonly because the free tier isn't offered in your region or Cloud Billing isn't linked.",
		Action:      "Link a paid Google Cloud Billing account to your AI Studio / Vertex project, or serve from a supported region.",
	},
	{
		ID:          "gemini_unauthenticated",
		Provider:    "Google Gemini",
		PatternRaw:  `\bUNAUTHENTICATED\b`,
		Title:       "HTTP 401 (UNAUTHENTICATED): Missing or Expired Auth Credentials",
		Explanation: "The request lacks valid authentication credentials (missing API key or expired OAuth2 bearer token).",
		Action:      "Supply a valid x-goog-api-key header / key parameter or refresh your Google Cloud OAuth access token.",
	},
	{
		ID:          "gemini_permission_denied",
		Provider:    "Google Gemini",
		PatternRaw:  `\bPERMISSION_DENIED\b`,
		Title:       "HTTP 403 (PERMISSION_DENIED): Invalid Key or Missing API Access",
		Explanation: "Your Gemini API key or service account lacks permission for this model/resource, or the Generative Language API is disabled.",
		Action:      "Verify GEMINI_API_KEY, API key restrictions, and enable the Generative Language API in Google Cloud Console.",
	},
	{
		ID:          "gemini_not_found",
		Provider:    "Google Gemini",
		PatternRaw:  `\bNOT_FOUND\b`,
		Title:       "HTTP 404 (NOT_FOUND): Unknown Gemini Model or File URI",
		Explanation: "The specified Gemini model name, tuned model, cached content, or uploaded File API URI does not exist or has expired.",
		Action:      "Verify the model identifier (e.g. gemini-2.5-flash) and ensure uploaded Files API URIs haven't expired (48h TTL).",
	},
	{
		ID:          "gemini_aborted",
		Provider:    "Google Gemini",
		PatternRaw:  `\bABORTED\b`,
		Title:       "HTTP 409 (ABORTED): Concurrent Operation Conflict",
		Explanation: "A Gemini operation (such as creating a cached context, corpus, or batch resource) hit a concurrency or duplicate conflict.",
		Action:      "Retry with exponential backoff using a clean unique resource ID.",
	},
	{
		ID:          "gemini_resource_exhausted",
		Provider:    "Google Gemini",
		PatternRaw:  `\bRESOURCE_EXHAUSTED\b`,
		Title:       "HTTP 429 (RESOURCE_EXHAUSTED): RPM / TPM / RPD Quota Exceeded",
		Explanation: "You exceeded Gemini's Requests Per Minute (RPM), Tokens Per Minute (TPM), Requests Per Day (RPD), or billing spend cap.",
		Action:      "Apply jittered exponential backoff; if daily quota or free tier is exhausted, enable paid billing or request a quota increase.",
	},
	{
		ID:          "gemini_cancelled",
		Provider:    "Google Gemini",
		PatternRaw:  `\bCANCELLED\b`,
		Title:       "HTTP 499 (CANCELLED): Client Closed Connection Early",
		Explanation: "Your HTTP client aborted or timed out the socket before Gemini finished streaming or generating the response.",
		Action:      "Increase your client HTTP timeout for long generations/reasoning models or switch to streamGenerateContent (SSE).",
	},
	{
		ID:          "gemini_internal",
		Provider:    "Google Gemini",
		PatternRaw:  `\bINTERNAL\b`,
		Title:       "HTTP 500 (INTERNAL): Unexpected Google Internal Error",
		Explanation: "Google encountered an internal backend error (often triggered by overly complex contexts or transient model server issues).",
		Action:      "Retry with backoff; if it recurs, shorten the input context or switch briefly to another model checkpoint.",
	},
	{
		ID:          "gemini_unimplemented",
		Provider:    "Google Gemini",
		PatternRaw:  `\bUNIMPLEMENTED\b`,
		Title:       "HTTP 501 (UNIMPLEMENTED): Unsupported Method or Feature",
		Explanation: "The requested API method or configuration option is not implemented for that Gemini model or API version.",
		Action:      "Check model feature compatibility (e.g. v1 vs v1beta endpoint and supported tool/schema modes).",
	},
	{
		ID:          "gemini_unavailable",
		Provider:    "Google Gemini",
		PatternRaw:  `\bUNAVAILABLE\b`,
		Title:       "HTTP 503 (UNAVAILABLE): Gemini Service Temporarily Overloaded",
		Explanation: "Google's Gemini capacity is temporarily saturated or undergoing transient backend disruption.",
		Action:      "Safe to retry with exponential backoff + jitter; consider failing over to a secondary Gemini model.",
	},
	{
		ID:          "gemini_deadline_exceeded",
		Provider:    "Google Gemini",
		PatternRaw:  `\bDEADLINE_EXCEEDED\b`,
		Title:       "HTTP 504 (DEADLINE_EXCEEDED): Generation Timed Out",
		Explanation: "Gemini exceeded the server processing deadline before completing the prompt response.",
		Action:      "Retry with a larger timeout, break up huge prompts, or enable SSE streaming so tokens flow immediately.",
	},
}

// Verified Resend Email API HTTP/name error rules.
var resendRules = []Rule{
	{
		ID:          "resend_test_domain",
		Provider:    "Resend",
		PatternRaw:  `(?i)(?:validation_error[^\n]{0,80}testing domain restriction|onboarding@resend\.dev)`,
		Title:       "HTTP 403 (validation_error): Sandbox Testing Domain Restriction",
		Explanation: "When sending from 'onboarding@resend.dev', Resend only delivers emails to the email address registered on your own Resend account.",
		Action:      "Verify your custom sending domain in Resend DNS settings before emailing external recipients.",
	},
	{
		ID:          "resend_invalid_idempotency_key",
		Provider:    "Resend",
		PatternRaw:  `(?i)\binvalid_idempotency_key\b`,
		Title:       "HTTP 400 (invalid_idempotency_key): Malformed Idempotency-Key Header",
		Explanation: "The duplicate-protection header (Idempotency-Key) exceeded length rules (must be 1-256 characters) or used invalid characters.",
		Action:      "Generate a clean UUID or deterministic request key <= 256 ASCII characters per logical email send.",
	},
	{
		ID:          "resend_missing_api_key",
		Provider:    "Resend",
		PatternRaw:  `(?i)\bmissing_api_key\b`,
		Title:       "HTTP 401 (missing_api_key): Missing Resend Authorization Header",
		Explanation: "No Bearer API key was included in the Authorization header of the Resend HTTP request.",
		Action:      "Pass 'Authorization: Bearer re_...' using your RESEND_API_KEY environment variable.",
	},
	{
		ID:          "resend_restricted_api_key",
		Provider:    "Resend",
		PatternRaw:  `(?i)\brestricted_api_key\b`,
		Title:       "HTTP 401 (restricted_api_key): Key Scoped to Sending-Access Only",
		Explanation: "This Resend API key only has 'Sending access' and cannot call domain, audience, or read/management endpoints.",
		Action:      "Use a Full-Access Resend API key for management routes, or keep management calls out of restricted workers.",
	},
	{
		ID:          "resend_unverified_domain",
		Provider:    "Resend",
		PatternRaw:  `(?i)(?:resend[^\n]{0,80}(?:status[^\d\n]{0,6}\b403\b|http[^\d\n]{0,6}\b403\b|unverified\s+domain|domain\s+is\s+not\s+verified)|(?:"statusCode"\s*:\s*403|"name"\s*:\s*"validation_error")[^\n]{0,120}(?:domain\s+is\s+not\s+verified|unverified\s+domain))`,
		Title:       "HTTP 403 (validation_error): Sender Domain Not Verified",
		Explanation: "You tried sending from a domain that has not completed DNS verification (SPF/DKIM MX/TXT) in Resend.",
		Action:      "Open Resend Dashboard -> Domains, add the required DNS records, and wait for Verified status.",
	},
	{
		ID:          "resend_not_found",
		Provider:    "Resend",
		PatternRaw:  `(?i)(?:resend[^\n]{0,60}\bnot_found\b|\bnot_found\b[^\n]{0,60}(?:resend|audience|domain|email))`,
		Title:       "HTTP 404 (not_found): Resend Resource Not Found",
		Explanation: "The requested email ID, domain ID, contact, or audience ID does not exist under this Resend account.",
		Action:      "Confirm the UUID belongs to the active workspace/API key before fetching or updating.",
	},
	{
		ID:          "resend_invalid_idempotent_request",
		Provider:    "Resend",
		PatternRaw:  `(?i)\binvalid_idempotent_request\b`,
		Title:       "HTTP 409 (invalid_idempotent_request): Idempotency-Key Reused With Different Payload",
		Explanation: "You reused the same duplicate-protection header (Idempotency-Key) with a different recipient, subject, or body payload.",
		Action:      "Generate a fresh Idempotency-Key whenever email details change; only reuse a key when retrying the exact same email.",
	},
	{
		ID:          "resend_concurrent_idempotent_requests",
		Provider:    "Resend",
		PatternRaw:  `(?i)\bconcurrent_idempotent_requests\b`,
		Title:       "HTTP 409 (concurrent_idempotent_requests): Duplicate In-Flight Request",
		Explanation: "Another request with the exact same duplicate-protection key (Idempotency-Key) is currently being processed by Resend.",
		Action:      "Wait briefly and retry, or ensure concurrent workers do not fire identical idempotent requests simultaneously.",
	},
	{
		ID:          "resend_invalid_attachment",
		Provider:    "Resend",
		PatternRaw:  `(?i)\binvalid_attachment\b`,
		Title:       "HTTP 422 (invalid_attachment): Corrupt or Invalid Attachment Payload",
		Explanation: "An email attachment failed validation (missing filename/content, bad base64 encoding, or blocked type/size).",
		Action:      "Ensure each attachment provides valid base64 content (or remote path) plus filename and stays under size limits.",
	},
	{
		ID:          "resend_missing_required_field",
		Provider:    "Resend",
		PatternRaw:  `(?i)\bmissing_required_field\b`,
		Title:       "HTTP 422 (missing_required_field): Mandatory Email Field Missing",
		Explanation: "The Resend payload omitted a mandatory field (such as 'from', 'to', 'subject', or 'html'/'text'/'react').",
		Action:      "Inspect the JSON error message and include all required email fields.",
	},
	{
		ID:          "resend_unprocessable_entity",
		Provider:    "Resend",
		PatternRaw:  `(?i)\bunprocessable_entity\b`,
		Title:       "HTTP 422 (unprocessable_entity): Unprocessable Email Request",
		Explanation: "Resend parsed your JSON request but could not process its semantics (e.g. malformed addresses or conflicting fields).",
		Action:      "Validate email headers, recipient arrays, and attachment schemas before resending.",
	},
	{
		ID:          "resend_daily_quota_exceeded",
		Provider:    "Resend",
		PatternRaw:  `(?i)\bdaily_quota_exceeded\b`,
		Title:       "HTTP 429 (daily_quota_exceeded): Daily Plan Email Quota Reached",
		Explanation: "Your account hit Resend's 24-hour sending limit (e.g. free plan 100 emails/day cap).",
		Action:      "Do not immediately retry; wait for the daily window reset or upgrade your Resend plan.",
	},
	{
		ID:          "resend_monthly_quota_exceeded",
		Provider:    "Resend",
		PatternRaw:  `(?i)\bmonthly_quota_exceeded\b`,
		Title:       "HTTP 429 (monthly_quota_exceeded): Monthly Plan Email Quota Reached",
		Explanation: "Your organization exhausted its monthly Resend email volume quota.",
		Action:      "Do not retry; upgrade your Resend plan or wait for the monthly billing reset.",
	},
	{
		ID:          "resend_rate_limit_exceeded",
		Provider:    "Resend",
		PatternRaw:  `(?i)(?:resend[^\n]{0,80}\brate_limit_exceeded\b|\brate_limit_exceeded\b[^\n]{0,80}resend)`,
		Title:       "HTTP 429 (rate_limit_exceeded): Resend Per-Second Rate Limit Hit",
		Explanation: "You exceeded Resend's per-second API rate ceiling (default 2-10 req/s depending on plan/batching).",
		Action:      "Safe to retry after respecting Retry-After / x-ratelimit-reset headers, or use POST /emails/batch.",
	},
	{
		ID:          "resend_application_error",
		Provider:    "Resend",
		PatternRaw:  `(?i)(?:\bapplication_error\b|\binternal_server_error\b)`,
		Title:       "HTTP 500 (application_error / internal_server_error): Resend Internal Failure",
		Explanation: "An unexpected internal failure occurred on Resend's backend while processing the API call.",
		Action:      "Safe to retry with backoff using a duplicate-protection header (Idempotency-Key) so you do not send duplicate emails.",
	},
}

// Generic tokens shared verbatim across multiple APIs; evaluated last after provider-specific rules.
var sharedFallbackRules = []Rule{
	{
		ID:          "rate_limit_exceeded_shared",
		Provider:    "OpenAI / Resend",
		PatternRaw:  `(?i)\brate_limit_exceeded\b`,
		Title:       "HTTP 429 (rate_limit_exceeded): API Rate Limit Exceeded",
		Explanation: "You exceeded the provider's short-window request or token rate limit (OpenAI RPM/TPM or Resend per-second ceiling).",
		Action:      "Retry using jittered exponential backoff and honor the HTTP Retry-After header.",
	},
	{
		ID:          "validation_error_shared",
		Provider:    "Resend / Paystack",
		PatternRaw:  `(?i)\bvalidation_error\b`,
		Title:       "HTTP 400 / 403 (validation_error): Request Parameters Failed Validation",
		Explanation: "One or more request parameters failed API validation (Resend bad address/unverified domain or Paystack invalid payload).",
		Action:      "Inspect the accompanying error 'message' field for the exact failing parameter or unverified domain.",
	},
}
