package translator

import (
	"regexp"
)

// Rule represents a pre-compiled error pattern and its human-readable solution.
type Rule struct {
	ID          string         `json:"id"`
	Provider    string         `json:"provider"`
	PatternRaw  string         `json:"pattern"`
	Pattern     *regexp.Regexp `json:"-"`
	Title       string         `json:"title"`
	Explanation string         `json:"explanation"`
	Action      string         `json:"action"`
}

// Built-in rule catalog
var builtInRules = []Rule{
	// M-Pesa Daraja
	{
		ID:          "daraja_1037",
		Provider:    "M-Pesa Daraja (STK Push)",
		PatternRaw:  `(?i)ResultCode[:"\s]+1037`,
		Title:       "DS Timeout (User Phone Unreachable)",
		Explanation: "The customer's phone was offline, outside network coverage, or the SIM toolkit took longer than 25 seconds to respond.",
		Action:      "Verify the customer's phone is switched on and unlocked on Safaricom network before retrying.",
	},
	{
		ID:          "daraja_2001",
		Provider:    "M-Pesa Daraja (STK Push)",
		PatternRaw:  `(?i)ResultCode[:"\s]+2001`,
		Title:       "Invalid M-Pesa PIN Entered",
		Explanation: "The customer entered an incorrect PIN on their M-Pesa prompt.",
		Action:      "Do not retry automatically in code. Advise the user to enter their correct PIN.",
	},
	{
		ID:          "daraja_1032",
		Provider:    "M-Pesa Daraja (STK Push)",
		PatternRaw:  `(?i)ResultCode[:"\s]+1032`,
		Title:       "Request Cancelled by Customer",
		Explanation: "The customer explicitly pressed 'Cancel' on the M-Pesa prompt popup.",
		Action:      "Display a polite retry button in your app allowing the user to initiate payment again.",
	},
	{
		ID:          "daraja_1",
		Provider:    "M-Pesa Daraja (STK Push)",
		PatternRaw:  `(?i)ResultCode[:"\s]+1\b`,
		Title:       "Insufficient Funds in Customer M-Pesa Wallet",
		Explanation: "The customer does not have enough money in their M-Pesa account to cover this transaction amount plus Safaricom fees.",
		Action:      "Prompt customer to top up their M-Pesa wallet or choose an alternate payment method.",
	},
	{
		ID:          "daraja_0",
		Provider:    "M-Pesa Daraja",
		PatternRaw:  `(?i)ResultCode[:"\s]+0\b`,
		Title:       "Transaction Successful",
		Explanation: "The STK push transaction was processed and confirmed successfully by Safaricom.",
		Action:      "Complete fulfillment and update order status.",
	},

	// Africa's Talking
	{
		ID:          "at_user_in_blacklist",
		Provider:    "Africa's Talking (SMS)",
		PatternRaw:  `(?i)UserInBlacklist`,
		Title:       "Recipient on DND (Do Not Disturb) List",
		Explanation: "The recipient's phone number has registered with their mobile carrier's promotional SMS blacklist.",
		Action:      "Switch your Sender ID in code from Promotional to a registered Transactional Sender ID for OTPs.",
	},
	{
		ID:          "at_insufficient_balance",
		Provider:    "Africa's Talking (SMS)",
		PatternRaw:  `(?i)(InsufficientBalance|NotEnoughBalance)`,
		Title:       "Prepaid SMS Wallet Empty",
		Explanation: "Your Africa's Talking account has run out of credits or funds.",
		Action:      "Top up your account on africastalking.com dashboard or via M-Pesa Paybill 525900.",
	},
	{
		ID:          "at_invalid_sender_id",
		Provider:    "Africa's Talking (SMS)",
		PatternRaw:  `(?i)InvalidSenderId`,
		Title:       "Unapproved or Missing Sender ID",
		Explanation: "The 'from' alphanumeric Sender ID specified is not yet approved by telcos or not assigned to your AT account.",
		Action:      "Verify your Sender ID status in the Africa's Talking portal, or use default shortcodes in sandbox.",
	},

	// Wasiliana
	{
		ID:          "wasiliana_insufficient_balance",
		Provider:    "Wasiliana",
		PatternRaw:  `(?i)(insufficient.*balance|wallet.*empty)`,
		Title:       "Wasiliana Shared Wallet Depleted",
		Explanation: "Your Wasiliana main wallet balance has insufficient funds to send this message batch.",
		Action:      "Top up your wallet on the Wasiliana dashboard (v3.wasiliana.com) via M-Pesa.",
	},
	{
		ID:          "wasiliana_sender_id",
		Provider:    "Wasiliana",
		PatternRaw:  `(?i)(sender_id.*not.*found|invalid.*sender)`,
		Title:       "Wasiliana Sender ID Mismatch",
		Explanation: "The sender ID passed in the payload does not match any approved sender ID registered on your Wasiliana account.",
		Action:      "Check 'Sender IDs' under your Wasiliana dashboard settings and copy the exact registered spelling.",
	},

	// Paystack
	{
		ID:          "paystack_insufficient_funds",
		Provider:    "Paystack",
		PatternRaw:  `(?i)(insufficient_funds|balance_insufficient)`,
		Title:       "Paystack Merchant Transfer Balance Depleted",
		Explanation: "You are attempting an automated payout or transfer, but your Paystack available balance for this currency is insufficient.",
		Action:      "Top up your Paystack balance from your linked bank account or wait for customer collections to settle.",
	},
	{
		ID:          "paystack_declined",
		Provider:    "Paystack",
		PatternRaw:  `(?i)(bank_declined|card_declined)`,
		Title:       "Payment Card Declined by Issuer",
		Explanation: "The customer's bank declined the charge (often 3D Secure failure or international transactions disabled).",
		Action:      "Ask the customer to contact their bank or try an alternate card or mobile money.",
	},

	// Twilio
	{
		ID:          "twilio_21211",
		Provider:    "Twilio",
		PatternRaw:  `(?i)\b21211\b`,
		Title:       "Invalid 'To' Phone Number",
		Explanation: "The destination phone number is not formatted as a valid E.164 phone number.",
		Action:      "Ensure phone numbers include the country code (e.g. +254712345678 or +14155552671).",
	},
	{
		ID:          "twilio_21608",
		Provider:    "Twilio",
		PatternRaw:  `(?i)\b21608\b`,
		Title:       "Trial Account Number Restriction",
		Explanation: "Twilio trial accounts can only send SMS to pre-verified caller IDs in your Twilio console.",
		Action:      "Verify the recipient's number in Twilio console, or upgrade to a paid Twilio account.",
	},

	// AI Platforms (OpenAI & Gemini)
	{
		ID:          "openai_insufficient_quota",
		Provider:    "OpenAI",
		PatternRaw:  `(?i)insufficient_quota`,
		Title:       "Prepaid Credits Depleted ($0.00 Balance)",
		Explanation: "Your OpenAI API account has run out of prepaid credits or your card payment failed.",
		Action:      "Go to platform.openai.com/account/billing and add prepaid balance.",
	},
	{
		ID:          "openai_rate_limit",
		Provider:    "OpenAI / Gemini",
		PatternRaw:  `(?i)(rate_limit_exceeded|RESOURCE_EXHAUSTED)`,
		Title:       "Per-Minute Rate Limit Exceeded (TPM/RPM)",
		Explanation: "You sent too many requests or tokens within a 60-second window for your current usage tier.",
		Action:      "Implement exponential backoff in code, or request a tier limit upgrade.",
	},

	// Email (Gmail SMTP & Resend)
	{
		ID:          "gmail_smtp_535",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)535[- ]5\.7\.8`,
		Title:       "Google Account Password Blocked",
		Explanation: "Google does not permit standard account passwords for third-party SMTP clients.",
		Action:      "Turn on 2-Step Verification on the Google account and generate a 16-character App Password.",
	},
	{
		ID:          "resend_test_domain",
		Provider:    "Resend",
		PatternRaw:  `(?i)validation_error.*testing domain restriction`,
		Title:       "Sending to Non-Verified Email from Sandbox",
		Explanation: "When using 'onboarding@resend.dev', you can only send emails to the email address registered with your Resend account.",
		Action:      "Verify a custom domain in Resend DNS settings to deliver to external recipients.",
	},
}
