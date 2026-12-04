package translator

import (
	"regexp"
	"strings"
	"sync"
)

var (
	gmailOnce   sync.Once
	gmailIndex  map[string]int
	gmailSMTPRe = regexp.MustCompile(`\b([45]\d{2})["'\s,-]+([45]\.\d+\.\d+)\b`)
)

func ensureGmailIndex() {
	gmailOnce.Do(func() {
		gmailIndex = make(map[string]int, len(gmailSMTPRules)+3)
		for i, r := range gmailSMTPRules {
			codePair, _, _ := strings.Cut(r.Title, ":")
			gmailIndex[codePair] = i
		}
		// Match Google Help Center CMS trailing-zero variants as well as wire RFC 3463 codes.
		if idx, ok := gmailIndex["504 5.7.4"]; ok {
			gmailIndex["504 5.7.40"] = idx
		}
		if idx, ok := gmailIndex["535 5.7.8"]; ok {
			gmailIndex["535 5.7.80"] = idx
		}
		if idx, ok := gmailIndex["534 5.7.9"]; ok {
			gmailIndex["534 5.7.90"] = idx
		}
	})
}

func matchGmailSMTP(clean string) []Rule {
	var subs [][]string
	if len(clean) <= 4096 {
		subs = gmailSMTPRe.FindAllStringSubmatch(clean, -1)
	} else {
		// Fast SIMD scan for '4.' or '5.' followed by digit + '.', running RE2 only on candidate lines.
		off := 0
		for off < len(clean) {
			rel := strings.IndexByte(clean[off:], '.')
			if rel < 0 {
				break
			}
			idx := off + rel
			if idx >= 1 && idx+2 < len(clean) &&
				(clean[idx-1] == '4' || clean[idx-1] == '5') &&
				clean[idx+1] >= '0' && clean[idx+1] <= '9' &&
				clean[idx+2] == '.' {
				lineStart, lineEnd := lineBoundsAt(clean, idx)
				if lineSubs := gmailSMTPRe.FindAllStringSubmatch(clean[lineStart:lineEnd], -1); len(lineSubs) > 0 {
					subs = append(subs, lineSubs...)
				}
				off = lineEnd + 1
				continue
			}
			off = idx + 1
		}
	}
	if len(subs) == 0 {
		return nil
	}
	ensureGmailIndex()

	var matches []Rule
	var seen map[int]bool
	for _, sub := range subs {
		idx, ok := gmailIndex[sub[1]+" "+sub[2]]
		if !ok {
			continue
		}
		if len(subs) > 1 {
			if seen == nil {
				seen = make(map[int]bool, len(subs))
			}
			if seen[idx] {
				continue
			}
			seen[idx] = true
		}
		matches = append(matches, gmailSMTPRules[idx])
	}
	return matches
}

// Official Gmail SMTP 4xx (temporary) and 5xx (permanent) error catalog
// aligned with https://support.google.com/a/answer/3726730?hl=en (plus 552 5.2.3).
var gmailSMTPRules = []Rule{
	// ── Temporary Failures (4xx) ──
	{
		ID:          "gmail_smtp_450_4_2_1",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b450["'\s,-]+4\.2\.1\b`,
		Title:       "450 4.2.1: Recipient Rate Limit or Peak Relay Limit Exceeded",
		Explanation: "The recipient mailbox is receiving mail faster than Gmail permits, or your Workspace peak SMTP relay limit was reached.",
		Action:      "Requeue and retry with exponential backoff; reduce burst concurrency to the same recipient or relay account.",
	},
	{
		ID:          "gmail_smtp_452_4_2_2",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b452["'\s,-]+4\.2\.2\b`,
		Title:       "452 4.2.2: Recipient Inbox Storage Full (Temporary)",
		Explanation: "The recipient's Google account has run out of storage space (Gmail/Drive/Photos shared quota).",
		Action:      "Queue for limited retry, or notify the recipient via an alternate channel to free up Google storage.",
	},
	{
		ID:          "gmail_smtp_451_4_3_0",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b451["'\s,-]+4\.3\.0\b`,
		Title:       "451 4.3.0: Temporary Rejection or Mixed Recipient Domains",
		Explanation: "Gmail temporarily rejected the message, or a single SMTP transaction mixed recipients across multiple domains.",
		Action:      "Retry with backoff; if batching RCPT TO across domains, send separate SMTP transactions per domain.",
	},
	{
		ID:          "gmail_smtp_421_4_3_0",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b421["'\s,-]+4\.3\.0\b`,
		Title:       "421 4.3.0: Temporary Gmail System Problem",
		Explanation: "Google's mail transfer server encountered a transient internal error while processing your SMTP session.",
		Action:      "Close and retry the connection later using exponential backoff.",
	},
	{
		ID:          "gmail_smtp_451_4_4_2",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b451["'\s,-]+4\.4\.2\b`,
		Title:       "451 4.4.2: SMTP Connection Timeout",
		Explanation: "Your mail client took too long to send the next SMTP command or message data chunk, so Gmail closed the socket.",
		Action:      "Check network latency, reduce idle time between SMTP commands, and retry sending.",
	},
	{
		ID:          "gmail_smtp_421_4_4_5",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b421["'\s,-]+4\.4\.5\b`,
		Title:       "421 4.4.5: Gmail SMTP Server Busy",
		Explanation: "Gmail's receiving MTA is experiencing high concurrent load and asked your client to try again later.",
		Action:      "Retry after a short randomized delay with exponential backoff.",
	},
	{
		ID:          "gmail_smtp_451_4_5_0",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b451["'\s,-]+4\.5\.0\b`,
		Title:       "451 4.5.0: Temporary SMTP Protocol Violation",
		Explanation: "Your mail client broke the email formatting/sequencing standard (RFC 5321) during the SMTP handshake.",
		Action:      "Inspect your mailer's SMTP transcript (EHLO -> MAIL FROM -> RCPT TO -> DATA ordering) and fix out-of-order commands.",
	},
	{
		ID:          "gmail_smtp_452_4_5_3",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b452["'\s,-]+4\.5\.3\b`,
		Title:       "452 4.5.3: Too Many Recipients or Policy Size Exceeded",
		Explanation: "The message specified too many recipients in one SMTP transaction or exceeded a domain policy size limit.",
		Action:      "Split recipients into smaller batches across separate SMTP transactions and retry.",
	},
	{
		ID:          "gmail_smtp_421_4_7_0",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b421["'\s,-]+4\.7\.0\b`,
		Title:       "421 4.7.0: Connection Closed — TLS, Allowlist, PTR, or Reputation",
		Explanation: "Gmail closed the connection temporarily due to missing TLS encryption, missing reverse DNS (PTR/forward DNS), expired session, IP not on recipient allowlist (RCPT allowlist), or suspicious sender reputation.",
		Action:      "Ensure STARTTLS is enabled, configure matching reverse DNS (PTR/FCrDNS) records on your sending IP, check domain reputation in Google Postmaster Tools, and slow send rates.",
	},
	{
		ID:          "gmail_smtp_454_4_7_0",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b454["'\s,-]+4\.7\.0\b`,
		Title:       "454 4.7.0: Temporary Sign-In Failure or Too Many Attempts",
		Explanation: "SMTP authentication temporarily failed due to too many login attempts or a transient Google auth outage.",
		Action:      "Pause SMTP logins briefly to let rate locks clear, verify credentials aren't hammering bad passwords, and retry.",
	},
	{
		ID:          "gmail_smtp_451_4_7_23",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b451["'\s,-]+4\.7\.23\b`,
		Title:       "451 4.7.23: Sending IP Missing Valid PTR Record",
		Explanation: "Your sending IPv4/IPv6 address has no reverse DNS (PTR) record or its forward DNS does not match the sending IP, triggering temporary rate limits.",
		Action:      "Configure a matching reverse DNS (PTR) and A/AAAA forward DNS record with your hosting provider.",
	},
	{
		ID:          "gmail_smtp_451_4_7_24",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b451["'\s,-]+4\.7\.24\b`,
		Title:       "451 4.7.24: Suspicious Entries in Sender SPF Record",
		Explanation: "Gmail flagged suspicious or overly broad mechanisms (such as +all or malformed includes) in your domain's SPF TXT record.",
		Action:      "Audit your DNS SPF record so it authorizes only your legitimate mail servers and ends in ~all or -all.",
	},
	{
		ID:          "gmail_smtp_451_4_7_26",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b451["'\s,-]+4\.7\.26\b`,
		Title:       "451 4.7.26: Temporary DNS Failure Evaluating DMARC",
		Explanation: "The message is unauthenticated and DMARC DNS lookups suffered a temporary failure while verifying the sender domain.",
		Action:      "Ensure SPF and DKIM pass on outbound mail and verify your authoritative DNS servers respond reliably.",
	},
	{
		ID:          "gmail_smtp_421_4_7_26",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b421["'\s,-]+4\.7\.26\b`,
		Title:       "421 4.7.26: Rate Limited — Unauthenticated Sender (No SPF/DKIM)",
		Explanation: "Gmail rate-limited this message because neither SPF nor DKIM passed authentication.",
		Action:      "Configure valid SPF and DKIM signing on your sending domain and MTA before retrying.",
	},
	{
		ID:          "gmail_smtp_421_4_7_27",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b421["'\s,-]+4\.7\.27\b`,
		Title:       "421 4.7.27: Rate Limited — Bulk Sender Failed SPF",
		Explanation: "Gmail requires bulk senders to pass SPF authentication; the Return-Path domain failed SPF from your sending IP.",
		Action:      "Add your sending IP/relay to your domain's SPF TXT record and confirm DNS propagation.",
	},
	{
		ID:          "gmail_smtp_421_4_7_28",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b421["'\s,-]+4\.7\.28\b`,
		Title:       "421 4.7.28: Unusual Traffic Spike or Unsolicited Rate Limit",
		Explanation: "Gmail detected an unusual mail burst, unsolicited traffic from your IP/netblock/DKIM/SPF/URL domain, or excessive duplicate Message-ID headers.",
		Action:      "Throttle send volume, avoid reusing Message-IDs, monitor spam complaint rates in Google Postmaster Tools, and retry gradually.",
	},
	{
		ID:          "gmail_smtp_421_4_7_29",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b421["'\s,-]+4\.7\.29\b`,
		Title:       "421 4.7.29: Rate Limited — Non-TLS Connection",
		Explanation: "Gmail temporarily rate-limited this message because your SMTP client did not negotiate TLS/SSL encryption.",
		Action:      "Enable mandatory STARTTLS (port 587) or SMTPS (port 465) in your mail transport configuration.",
	},
	{
		ID:          "gmail_smtp_421_4_7_30",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b421["'\s,-]+4\.7\.30\b`,
		Title:       "421 4.7.30: Rate Limited — Bulk Sender Failed DKIM",
		Explanation: "Gmail requires bulk senders to sign outbound mail with DKIM, and DKIM verification failed.",
		Action:      "Verify your DKIM private key matches the public key in DNS (_domainkey) and headers aren't modified in transit.",
	},
	{
		ID:          "gmail_smtp_421_4_7_32",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b421["'\s,-]+4\.7\.32\b`,
		Title:       "421 4.7.32: Rate Limited — RFC5322.From DMARC Misalignment",
		Explanation: "The visible From: header domain does not align with the authenticated SPF or DKIM organizational domain.",
		Action:      "Send using a From: domain that matches your DKIM d= signing domain or MAIL FROM domain.",
	},
	{
		ID:          "gmail_smtp_421_4_7_40",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b421["'\s,-]+4\.7\.40\b`,
		Title:       "421 4.7.40: Rate Limited — Missing DMARC Policy",
		Explanation: "Gmail requires bulk senders to publish a DMARC DNS record (_dmarc.yourdomain) with at least p=none.",
		Action:      "Publish a valid _dmarc TXT record (e.g., v=DMARC1; p=none; rua=mailto:dmarc@yourdomain) in DNS.",
	},
	{
		ID:          "gmail_smtp_421_5_7_32",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b421["'\s,-]+5\.7\.32\b`,
		Title:       "421 5.7.32: Blocked — RFC5322.From DMARC Misalignment",
		Explanation: "Gmail blocked the message because the From: header domain is not aligned with either the authenticated SPF or DKIM domain.",
		Action:      "Align your RFC 5322 From: header domain with your DKIM d= domain (or custom Return-Path for SPF alignment).",
	},

	// ── Permanent Failures (5xx) ──
	{
		ID:          "gmail_smtp_550_5_1_1",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.1\.1\b`,
		Title:       "550 5.1.1: Recipient Email Account Does Not Exist",
		Explanation: "The destination mailbox could not be found (typo, deleted account, or trailing whitespace).",
		Action:      "Do not retry. Validate the email address, trim spaces, and suppress future sends to this address.",
	},
	{
		ID:          "gmail_smtp_553_5_1_2",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b553["'\s,-]+5\.1\.2\b`,
		Title:       "553 5.1.2: Recipient Domain Not Found",
		Explanation: "Gmail could not resolve the recipient's domain name (typo or stray punctuation after the domain).",
		Action:      "Do not retry. Fix typos in the recipient domain (e.g. .con -> .com) and remove trailing dots or spaces.",
	},
	{
		ID:          "gmail_smtp_553_5_1_3",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b553["'\s,-]+5\.1\.3\b`,
		Title:       "553 5.1.3: Invalid RFC 5321 Recipient Address Syntax",
		Explanation: "The recipient address (RCPT TO) violates the standard email syntax (RFC 5321).",
		Action:      "Validate email format strictly before calling SMTP (no spaces, brackets, or invalid local-part characters).",
	},
	{
		ID:          "gmail_smtp_553_5_1_7",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b553["'\s,-]+5\.1\.7\b`,
		Title:       "553 5.1.7: Invalid RFC 5321 Sender Address Syntax",
		Explanation: "The sender address (MAIL FROM) violates the standard email syntax (RFC 5321).",
		Action:      "Fix the sender address (MAIL FROM / Return-Path) in your application before resending.",
	},
	{
		ID:          "gmail_smtp_550_5_2_1",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.2\.1\b`,
		Title:       "550 5.2.1: Recipient Account Disabled or Flooded",
		Explanation: "The recipient Google account is disabled/inactive, or receiving mail at an extreme rate causing hard rejection.",
		Action:      "Stop sending to disabled addresses; if it is an active inbox hit by a flood, pause and contact the recipient.",
	},
	{
		ID:          "gmail_smtp_552_5_2_2",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b552["'\s,-]+5\.2\.2\b`,
		Title:       "552 5.2.2: Recipient Inbox Over Storage Quota & Inactive",
		Explanation: "The recipient's Google storage is full and Gmail is permanently rejecting new incoming messages.",
		Action:      "Do not retry until the recipient frees space in Google Drive/Gmail/Photos.",
	},
	{
		ID:          "gmail_smtp_552_5_2_3",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b552["'\s,-]+5\.2\.3\b`,
		Title:       "552 5.2.3: Message Exceeds Gmail Maximum Size Limit (25 MB)",
		Explanation: "Total encoded MIME size (including base64 attachment expansion of ~33%) exceeds Gmail's 25 MB limit.",
		Action:      "Compress attachments, split files, or upload them to cloud storage and send a download link instead.",
	},
	{
		ID:          "gmail_smtp_552_5_3_4",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b552["'\s,-]+5\.3\.4\b`,
		Title:       "552 5.3.4: Message, Attachment, or Header Size Limit Exceeded",
		Explanation: "The email exceeded Gmail's byte limit, maximum attachment count, total header size/count limit, or individual header/Subject byte limit.",
		Action:      "Shrink attachments under 25 MB (remember MIME base64 adds ~33%) and trim oversized custom headers or Subject lines.",
	},
	{
		ID:          "gmail_smtp_550_5_4_5",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.4\.5\b`,
		Title:       "550 5.4.5: Daily Gmail User or SMTP Relay Sending Limit Exceeded",
		Explanation: "You exhausted Gmail's 24-hour sending cap (500/day for @gmail.com, 2,000/day for Google Workspace, or daily SMTP relay user quota).",
		Action:      "Pause sending for up to 24 hours, or switch transactional mail to a dedicated ESP (Resend/Brevo) or pooled Workspace relay.",
	},
	{
		ID:          "gmail_smtp_554_5_4_6",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b554["'\s,-]+5\.4\.6\b`,
		Title:       "554 5.4.6: Mail Routing Loop Detected (> 50 Hops)",
		Explanation: "The message passed through more than 50 Received headers, indicating an email forwarding/routing loop.",
		Action:      "Inspect Workspace routing rules, aliases, and external mail forwarders to break the loop.",
	},
	{
		ID:          "gmail_smtp_503_5_5_1",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b503["'\s,-]+5\.5\.1\b`,
		Title:       "503 5.5.1: Bad Sequence of SMTP Commands",
		Explanation: "An SMTP command was sent out of order (for example, sender MAIL FROM before greeting EHLO/HELO, message DATA before recipient RCPT TO, or missing DATA after BDAT).",
		Action:      "Fix the SMTP client order to follow standard email sequencing (RFC 5321): EHLO -> STARTTLS -> AUTH -> MAIL FROM -> RCPT TO -> DATA.",
	},
	{
		ID:          "gmail_smtp_502_5_5_1",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b502["'\s,-]+5\.5\.1\b`,
		Title:       "502 5.5.1: Unrecognized or Unimplemented SMTP Command",
		Explanation: "The SMTP server rejected an unsupported command (or disconnected after too many invalid commands).",
		Action:      "Check EHLO capabilities before sending extensions like CHUNKING or SMTPUTF8.",
	},
	{
		ID:          "gmail_smtp_501_5_5_2",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b501["'\s,-]+5\.5\.2\b`,
		Title:       "501 5.5.2: Syntax Error — Cannot Decode Response",
		Explanation: "Gmail could not decode the base64-encoded SMTP login (SASL AUTH) payload or command parameter.",
		Action:      "Verify your SMTP login (SASL PLAIN/XOAUTH2) base64 encoding has no extra whitespace or corrupt bytes.",
	},
	{
		ID:          "gmail_smtp_555_5_5_2",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b555["'\s,-]+5\.5\.2\b`,
		Title:       "555 5.5.2: SMTP MAIL/RCPT Parameter Syntax Error",
		Explanation: "The sender (MAIL FROM) or recipient (RCPT TO) parameters violated standard email formatting rules (RFC 5321).",
		Action:      "Wrap envelope addresses in angle brackets (<user@example.com>) and fix malformed ESMTP parameters.",
	},
	{
		ID:          "gmail_smtp_550_5_5_3",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.5\.3\b`,
		Title:       "550 5.5.3: Too Many Recipients for This Sender",
		Explanation: "Total recipients on this message or rolling period exceeded Gmail's per-sender recipient limit.",
		Action:      "Reduce recipients per email and wait before resuming bulk sends from this sender.",
	},
	{
		ID:          "gmail_smtp_501_5_5_4",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b501["'\s,-]+5\.5\.4\b`,
		Title:       "501 5.5.4: Empty or Invalid HELO/EHLO Argument",
		Explanation: "The SMTP client sent an empty or invalid hostname/IP literal in the HELO/EHLO command.",
		Action:      "Configure your mail library with a valid FQDN (e.g., mail.yourdomain.com) as the EHLO/HELO local hostname.",
	},
	{
		ID:          "gmail_smtp_554_5_6_0",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b554["'\s,-]+5\.6\.0\b`,
		Title:       "554 5.6.0: Malformed RFC 5322 Email Message",
		Explanation: "The message headers or MIME structure violate RFC 5322 formatting standards.",
		Action:      "Ensure valid Date, From, Message-ID headers, CRLF line endings, and well-formed MIME boundaries.",
	},
	{
		ID:          "gmail_smtp_552_5_7_0",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b552["'\s,-]+5\.7\.0\b`,
		Title:       "552 5.7.0: Blocked Attachment or Content Security Policy",
		Explanation: "Gmail blocked the message because an attachment extension (e.g., .exe, .js, .bat, encrypted archive with scripts) or content poses a security risk.",
		Action:      "Remove executable/script attachments and share files via a secure download link instead.",
	},
	{
		ID:          "gmail_smtp_503_5_7_0",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b503["'\s,-]+5\.7\.0\b`,
		Title:       "503 5.7.0: No Identity Changes Permitted",
		Explanation: "Your SMTP session attempted to re-authenticate or switch identity within an already authenticated connection.",
		Action:      "Open a fresh SMTP connection when switching sending accounts instead of issuing AUTH twice.",
	},
	{
		ID:          "gmail_smtp_550_5_7_0",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.7\.0\b`,
		Title:       "550 5.7.0: Email Relay Denied or Account Suspended",
		Explanation: "SMTP relay was denied because your IP/domain is not registered in Google Workspace SMTP Relay settings, or the account is temporarily suspended for abuse.",
		Action:      "Whitelist the server's public IP in Google Admin > Apps > Gmail > Routing > SMTP relay service, or check account status in Admin console.",
	},
	{
		ID:          "gmail_smtp_554_5_7_0",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b554["'\s,-]+5\.7\.0\b`,
		Title:       "554 5.7.0: Too Many Unauthenticated Commands",
		Explanation: "Your client sent too many commands before authenticating or enabling TLS, causing Gmail to drop the session.",
		Action:      "Start with EHLO -> STARTTLS -> AUTH promptly before issuing mail commands.",
	},
	{
		ID:          "gmail_smtp_530_5_7_0",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b530["'\s,-]+5\.7\.0\b`,
		Title:       "530 5.7.0: Authentication or STARTTLS Required",
		Explanation: "Gmail requires STARTTLS encryption and SMTP authentication before accepting MAIL FROM on submission ports.",
		Action:      "Issue STARTTLS and authenticate using SMTP AUTH with an App Password or OAuth2 token.",
	},
	{
		ID:          "gmail_smtp_550_5_7_1",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.7\.1\b`,
		Title:       "550 5.7.1: Blocked by Spam Filter, Workspace Policy, RFC 5322, or Relay Limit",
		Explanation: "Gmail permanently rejected the email: policy/spam block, low sender reputation, missing reverse DNS (IPv6 PTR), unauthorized IP, daily relay cap, or non-standard email headers (RFC 5322 From/Message-ID).",
		Action:      "Include a single valid From: + Message-ID header, use TLS + SMTP AUTH, verify reverse DNS (IPv4/IPv6 PTR) + SPF + DKIM, and review Workspace SMTP relay IP/policy rules.",
	},
	{
		ID:          "gmail_smtp_523_5_7_10",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b523["'\s,-]+5\.7\.10\b`,
		Title:       "523 5.7.10: Pipelining Not Allowed After STARTTLS",
		Explanation: "The client pipelined commands immediately after STARTTLS before reading the 220 TLS-ready response (RFC 3207 violation).",
		Action:      "Upgrade or patch your SMTP client so it waits for the STARTTLS handshake to complete before sending EHLO.",
	},
	{
		ID:          "gmail_smtp_501_5_7_11",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b501["'\s,-]+5\.7\.11\b`,
		Title:       "501 5.7.11: STARTTLS Syntax Error (No Parameters Allowed)",
		Explanation: "The client passed unexpected arguments to the STARTTLS command (RFC 3207).",
		Action:      "Ensure your mailer sends bare 'STARTTLS' with no trailing parameters.",
	},
	{
		ID:          "gmail_smtp_534_5_7_14",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b534["'\s,-]+5\.7\.14\b`,
		Title:       "534 5.7.14: Web Browser Login Verification Required",
		Explanation: "Google flagged the SMTP sign-in as coming from an unrecognized location/app and requires interactive verification.",
		Action:      "Switch to OAuth2 or a 16-character App Password with 2-Step Verification (DisplayUnlockCaptcha is deprecated for Workspace).",
	},
	{
		ID:          "gmail_smtp_550_5_7_24",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.7\.24\b`,
		Title:       "550 5.7.24: Blocked — Suspicious Entries in SPF Record",
		Explanation: "Gmail permanently blocked the message because the sending domain's SPF TXT record contains suspicious or unsafe mechanisms.",
		Action:      "Clean up your DNS SPF record (remove +all / excess lookups) and retest authentication.",
	},
	{
		ID:          "gmail_smtp_550_5_7_25",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.7\.25\b`,
		Title:       "550 5.7.25: Blocked — Sending IP Missing Valid PTR Record",
		Explanation: "Gmail permanently blocked the message because the sending IP has no reverse DNS (PTR) record or forward DNS does not match.",
		Action:      "Set up matching reverse DNS (PTR) and A/AAAA forward DNS records on your sending server IP.",
	},
	{
		ID:          "gmail_smtp_550_5_7_26",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.7\.26\b`,
		Title:       "550 5.7.26: Blocked — Unauthenticated Sender or Failed SPF/DMARC",
		Explanation: "Sender failed both SPF and DKIM, hit an SPF -all hard fail, or was rejected by the sender domain's DMARC p=reject policy.",
		Action:      "Publish a valid SPF record including your sending IP and enable aligned DKIM signing.",
	},
	{
		ID:          "gmail_smtp_550_5_7_27",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.7\.27\b`,
		Title:       "550 5.7.27: Blocked — Bulk Sender Failed SPF Authentication",
		Explanation: "Gmail permanently rejected bulk mail because the Return-Path domain failed SPF checks for the sending IP.",
		Action:      "Authorize the sending server IP in your domain's SPF record.",
	},
	{
		ID:          "gmail_smtp_550_5_7_28",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.7\.28\b`,
		Title:       "550 5.7.28: Blocked — Unusual Rate of Unsolicited Email From IP",
		Explanation: "Gmail permanently blocked traffic from your sending IP due to sustained unsolicited or spam-like send volume.",
		Action:      "Stop automated blasts, audit compromised accounts or mailing lists, and monitor Postmaster Tools reputation before resuming.",
	},
	{
		ID:          "gmail_smtp_550_5_7_29",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.7\.29\b`,
		Title:       "550 5.7.29: Blocked — Bulk Sender Must Use TLS",
		Explanation: "Gmail blocked the message permanently because your mail server connected in plaintext without TLS/SSL.",
		Action:      "Enable STARTTLS/TLS on your outbound SMTP relay or client.",
	},
	{
		ID:          "gmail_smtp_550_5_7_30",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.7\.30\b`,
		Title:       "550 5.7.30: Blocked — Bulk Sender Failed DKIM Authentication",
		Explanation: "Gmail permanently rejected bulk mail because DKIM authentication failed or was missing.",
		Action:      "Enable 1024-bit+ (recommended 2048-bit) DKIM signing and verify your selector DNS TXT record.",
	},
	{
		ID:          "gmail_smtp_550_5_7_40",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b550["'\s,-]+5\.7\.40\b`,
		Title:       "550 5.7.40: Blocked — Missing DMARC Record or Policy",
		Explanation: "Gmail permanently blocked bulk email because the sending domain has no DMARC record or lacks a p= policy tag.",
		Action:      "Add a _dmarc TXT record (e.g., v=DMARC1; p=none;) for the organizational domain.",
	},
	{
		ID:          "gmail_smtp_504_5_7_4",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b504["'\s,-]+5\.7\.40?\b`,
		Title:       "504 5.7.4: Unrecognized Authentication Type or Deprecated XOAUTH",
		Explanation: "The SMTP login mechanism (SASL AUTH) sent is unsupported (or legacy XOAUTH v1 is used, which Google discontinued).",
		Action:      "Upgrade to XOAUTH2 (OAuth 2.0) or standard SMTP AUTH LOGIN/PLAIN over TLS with an App Password.",
	},
	{
		ID:          "gmail_smtp_535",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b535["'\s,-]+5\.7\.80?\b`,
		Title:       "535 5.7.8: Username and Password Not Accepted",
		Explanation: "Google does not permit regular account passwords for third-party SMTP clients, or the supplied username/App Password is incorrect.",
		Action:      "Turn on 2-Step Verification on the Google account and generate a 16-character App Password (or use OAuth2).",
	},
	{
		ID:          "gmail_smtp_534_5_7_9",
		Provider:    "Gmail SMTP",
		PatternRaw:  `(?i)\b534["'\s,-]+5\.7\.90?\b`,
		Title:       "534 5.7.9: Application-Specific Password or Web Verification Required",
		Explanation: "Gmail blocked password login because 2-Step Verification requires an App Password (or OAuth2 / browser challenge clearance).",
		Action:      "Generate a 16-character App Password under Google Account > Security > App passwords, or switch to OAuth2.",
	},
}
