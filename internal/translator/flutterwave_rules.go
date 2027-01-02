package translator

// Verified Flutterwave API HTTP/JSON error rules from https://developer.flutterwave.com/docs/errors
// and timeout guidance from https://developer.flutterwave.com/docs/error-timeouts.
var flutterwaveRules = []Rule{
	{
		ID:          "flutterwave_http_400_validation",
		Provider:    "Flutterwave",
		PatternRaw:  `(?i)(?:flutterwave[^\n]{0,120}\b400\b|cardno\s+is\s+required)`,
		Title:       "HTTP 400 Validation Error: Missing or Invalid Request Field",
		Explanation: "Flutterwave rejected the API request because one or more required fields failed validation (for example, 'Cardno is required').",
		Action:      "Inspect the response 'message' field and supply the missing or malformed parameter before retrying.",
	},
	{
		ID:          "flutterwave_http_401_auth",
		Provider:    "Flutterwave",
		PatternRaw:  `(?i)(?:"status"\s*:\s*"error"[^\n]{0,200}authorization required|merchant\s+secret\s+key\s+required|flutterwave[^\n]{0,120}\b401\b)`,
		Title:       "HTTP 401 (Authorization required): Missing or Invalid Flutterwave Secret Key",
		Explanation: "Flutterwave rejected the request because the Authorization header is missing, malformed, or uses an invalid merchant secret key.",
		Action:      "Send 'Authorization: Bearer <FLW_SECRET_KEY>' using your live or test secret key and confirm it matches the environment.",
	},
	{
		ID:          "flutterwave_http_500_app_error",
		Provider:    "Flutterwave",
		PatternRaw:  `(?i)(?:flutterwave[^\n]{0,120}\b500\b|\bapp_error\b|application\s+error\.\s*please\s+contact\s+support)`,
		Title:       "HTTP 500 (app_error): Flutterwave Application Error",
		Explanation: "Flutterwave returned an internal application error (code 'app_error') with an error_id for support investigation.",
		Action:      "Log the error_id, retry cautiously with idempotent references, and contact Flutterwave support with the error_id if it persists.",
	},
	{
		ID:          "flutterwave_http_503_timeout",
		Provider:    "Flutterwave",
		PatternRaw:  `(?i)(?:flutterwave[^\n]{0,140}(?:\b503\b|timed?\s*out|timeout|28\s*s(?:econds)?\b)|flutterwave[^\n]{0,140}query[^\n]{0,40}status[^\n]{0,40}before\s+retry)`,
		Title:       "HTTP 503 / Timeout: Flutterwave Request Timed Out After ~28 Seconds",
		Explanation: "Flutterwave may time out around 28 seconds (HTTP 503) while the transaction outcome is still unknown; blindly retrying can duplicate charges or transfers.",
		Action:      "Query the transaction status endpoint first to determine the final outcome before deciding whether to retry.",
	},
}
