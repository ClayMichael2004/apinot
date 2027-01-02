package translator

func mobileSasaResponseCodePattern(code string) string {
	return `(?i)responseCode["'\s:=]+["']?` + code + `\b`
}

// Verified Mobile Sasa v1/v2 responseCode values and /api/v1 HTTP status rules from https://docs.mobilesasa.com/responses.
var mobileSasaRules = []Rule{
	{
		ID:          "mobilesasa_0401_auth",
		Provider:    "Mobile Sasa",
		PatternRaw:  mobileSasaResponseCodePattern("0401"),
		Title:       "responseCode 0401: Authentication Failed",
		Explanation: "Mobile Sasa rejected the request because authentication failed (missing, invalid, or expired credentials).",
		Action:      "Verify your Mobile Sasa API key/token and confirm it matches the active credential for this environment.",
	},
	{
		ID:          "mobilesasa_0402_insufficient_balance",
		Provider:    "Mobile Sasa",
		PatternRaw:  mobileSasaResponseCodePattern("0402"),
		Title:       "responseCode 0402: Billing / Insufficient Balance",
		Explanation: "Mobile Sasa rejected the request because your account has insufficient balance for billing.",
		Action:      "Top up your Mobile Sasa account balance before retrying.",
	},
	{
		ID:          "mobilesasa_0403_permission_scope",
		Provider:    "Mobile Sasa",
		PatternRaw:  mobileSasaResponseCodePattern("0403"),
		Title:       "responseCode 0403: Permission Denied / Missing Scope",
		Explanation: "Mobile Sasa rejected the request because the credential lacks permission or the required scope.",
		Action:      "Verify the API key/token permissions and enable the required scope for this endpoint.",
	},
	{
		ID:          "mobilesasa_0404_not_found",
		Provider:    "Mobile Sasa",
		PatternRaw:  mobileSasaResponseCodePattern("0404"),
		Title:       "responseCode 0404: Resource Not Found",
		Explanation: "Mobile Sasa could not find the requested resource.",
		Action:      "Verify the endpoint path and resource identifier before retrying.",
	},
	{
		ID:          "mobilesasa_0409_duplicate_send",
		Provider:    "Mobile Sasa",
		PatternRaw:  mobileSasaResponseCodePattern("0409"),
		Title:       "responseCode 0409: Duplicate Send Blocked",
		Explanation: "Mobile Sasa blocked the request because it was detected as a duplicate send.",
		Action:      "Avoid resending the same message with an identical request; confirm the original send status before retrying.",
	},
	{
		ID:          "mobilesasa_0422_validation_opted_out",
		Provider:    "Mobile Sasa",
		PatternRaw:  mobileSasaResponseCodePattern("0422"),
		Title:       "responseCode 0422: Validation Error or Recipient Opted Out",
		Explanation: "Mobile Sasa rejected the request due to validation failure or because the recipient opted out.",
		Action:      "Validate the request parameters and check whether the recipient has opted out before retrying.",
	},
	{
		ID:          "mobilesasa_http_400_422",
		Provider:    "Mobile Sasa",
		PatternRaw:  `(?i)mobile\s*sasa[^\n]{0,100}\b(?:400|422)\b`,
		Title:       "HTTP 400 / 422: Mobile Sasa Validation Error",
		Explanation: "Mobile Sasa /api/v1 rejected the request due to invalid or missing parameters.",
		Action:      "Inspect the response body and correct the request parameters before retrying.",
	},
	{
		ID:          "mobilesasa_http_401",
		Provider:    "Mobile Sasa",
		PatternRaw:  `(?i)mobile\s*sasa[^\n]{0,100}\b401\b`,
		Title:       "HTTP 401: Mobile Sasa Authentication Failed",
		Explanation: "Mobile Sasa /api/v1 rejected the request because authentication failed.",
		Action:      "Verify your Mobile Sasa API key/token and confirm it is active.",
	},
	{
		ID:          "mobilesasa_http_403",
		Provider:    "Mobile Sasa",
		PatternRaw:  `(?i)mobile\s*sasa[^\n]{0,100}\b403\b`,
		Title:       "HTTP 403: Mobile Sasa Permission Denied",
		Explanation: "Mobile Sasa /api/v1 rejected the request because the credential lacks permission for this action.",
		Action:      "Check the API key/token permissions and scope for the requested endpoint.",
	},
	{
		ID:          "mobilesasa_http_404",
		Provider:    "Mobile Sasa",
		PatternRaw:  `(?i)mobile\s*sasa[^\n]{0,100}\b404\b`,
		Title:       "HTTP 404: Mobile Sasa Resource Not Found",
		Explanation: "Mobile Sasa /api/v1 returned 404 for the requested endpoint or resource.",
		Action:      "Verify the endpoint URL and resource identifier before retrying.",
	},
	{
		ID:          "mobilesasa_http_409",
		Provider:    "Mobile Sasa",
		PatternRaw:  `(?i)mobile\s*sasa[^\n]{0,100}\b409\b`,
		Title:       "HTTP 409: Mobile Sasa Conflict",
		Explanation: "Mobile Sasa /api/v1 returned HTTP 409 because the request conflicts with the current state.",
		Action:      "Check whether the request was already processed before retrying with a new request.",
	},
	{
		ID:          "mobilesasa_http_429",
		Provider:    "Mobile Sasa",
		PatternRaw:  `(?i)mobile\s*sasa[^\n]{0,100}\b429\b`,
		Title:       "HTTP 429: Mobile Sasa Rate Limit Exceeded",
		Explanation: "Too many requests were sent to Mobile Sasa in a short window.",
		Action:      "Retry with exponential backoff and respect Mobile Sasa rate limits.",
	},
	{
		ID:          "mobilesasa_http_500",
		Provider:    "Mobile Sasa",
		PatternRaw:  `(?i)mobile\s*sasa[^\n]{0,100}\b500\b`,
		Title:       "HTTP 500: Mobile Sasa Server Error",
		Explanation: "Mobile Sasa /api/v1 encountered an internal server error.",
		Action:      "Retry with exponential backoff and check Mobile Sasa service status if failures persist.",
	},
}
