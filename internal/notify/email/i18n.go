package email

import (
	"fmt"
	"strings"
)

// DefaultLocale is used when a message key isn't translated for the requested
// locale, or when no locale is given.
const DefaultLocale = "en"

// messages is the server-side email string catalog, keyed by locale then by a
// snake_case message key. It mirrors the frontend's en/vi set. Unknown locales
// or keys fall back to English, then to the raw key. Values with %s/%d are used
// via Tf (fmt.Sprintf).
var messages = map[string]map[string]string{
	"en": {
		// Shared chrome.
		"email_footer_tagline": "self-hosted error & performance tracking.",
		// Alert email.
		"email_exception":   "Exception",
		"email_tags":        "Tags",
		"verb_new_issue":    "New issue",
		"verb_regression":   "Regression",
		"verb_escalating":   "Escalating",
		"verb_unmuted":      "Unmuted",
		"verb_volume_spike": "Volume spike",
		"verb_monitor":      "Monitor",
		"verb_alert":        "Alert",
		"fmt_in":            "%s in %s", // verb, project
		"meta_environment":  "Environment",
		"meta_culprit":      "Culprit",
		"meta_level":        "Level",
		"meta_user":         "User",
		"meta_when":         "When",
		"meta_detail":       "Detail",
		"meta_events":       "Events",
		"btn_view_issue":    "View issue",
		"btn_view_monitor":  "View monitor",
		"btn_view_project":  "View project",
		// Monitor + volume alerts.
		"mon_missed":          "Cron missed",
		"mon_timeout":         "Cron timed out",
		"mon_uptime_down":     "Uptime down",
		"mon_uptime_up":       "Uptime recovered",
		"mon_alert":           "Monitor alert",
		"fmt_monitor_in":      "Monitor alert in %s",
		"fmt_volume_spike_in": "Volume spike in %s",
		// Weekly report.
		"report_title":             "Weekly report",
		"report_errors":            "Errors",
		"report_transactions":      "Transactions",
		"report_new_issues":        "New issues",
		"report_unresolved_issues": "Unresolved issues",
		"report_crash_free":        "Crash-free sessions",
		"report_issues_breakdown":  "Issues breakdown",
		"report_daily_events":      "Daily events",
		"report_errors_by_project": "Errors by project",
		"report_top_issues":        "Issues with the most errors",
		"report_slowest_txns":      "Slowest transactions (p95)",
		"report_legend_errors":     "errors",
		"report_legend_unresolved": "unresolved",
		"report_legend_crash_free": "crash-free",
		"btn_open_dashboard":       "Open dashboard",
		"seg_new":                  "New",
		"seg_ongoing":              "Ongoing",
		"seg_resolved":             "Resolved",
		"seg_ignored":              "Ignored",
		"subj_weekly":              "Weekly report — %s (%d errors)", // period, events
		// Password reset.
		"pwreset_subject":    "Reset your password",
		"pwreset_heading":    "Reset your password",
		"pwreset_preheader":  "Reset your password — the link expires in 1 hour.",
		"pwreset_body":       "We received a request to reset the password for your account. Choose a new password using the button below.",
		"pwreset_footnote":   "This link expires in 1 hour and can be used once. If you didn't request a password reset, you can safely ignore this email.",
		"btn_reset_password": "Reset password",
		// Mentions.
		"mention_someone":     "Someone",
		"fmt_mention_heading": "%s mentioned you",       // by
		"fmt_mention_pre":     "%s mentioned you in %s", // by, project
		"fmt_mention_subject": "%s mentioned you: %s",   // by, title
		"meta_project":        "Project",
	},
	"vi": {
		"email_footer_tagline":     "hệ thống tự lưu trữ, theo dõi lỗi & hiệu năng.",
		"email_exception":          "Ngoại lệ",
		"email_tags":               "Thẻ",
		"verb_new_issue":           "Sự cố mới",
		"verb_regression":          "Tái phát",
		"verb_escalating":          "Bùng phát trở lại",
		"verb_unmuted":             "Kích hoạt lại",
		"verb_volume_spike":        "Tăng đột biến lưu lượng",
		"verb_monitor":             "Giám sát",
		"verb_alert":               "Cảnh báo",
		"fmt_in":                   "%s trong %s",
		"meta_environment":         "Môi trường",
		"meta_culprit":             "Nguồn gốc",
		"meta_level":               "Mức độ",
		"meta_user":                "Người dùng",
		"meta_when":                "Thời điểm",
		"meta_detail":              "Chi tiết",
		"meta_events":              "Sự kiện",
		"btn_view_issue":           "Xem sự cố",
		"btn_view_monitor":         "Xem giám sát",
		"btn_view_project":         "Xem dự án",
		"mon_missed":               "Cron bị lỡ",
		"mon_timeout":              "Cron hết thời gian",
		"mon_uptime_down":          "Uptime gián đoạn",
		"mon_uptime_up":            "Uptime khôi phục",
		"mon_alert":                "Cảnh báo giám sát",
		"fmt_monitor_in":           "Cảnh báo giám sát trong %s",
		"fmt_volume_spike_in":      "Tăng đột biến lưu lượng trong %s",
		"report_title":             "Báo cáo hàng tuần",
		"report_errors":            "Lỗi",
		"report_transactions":      "Giao dịch",
		"report_new_issues":        "Sự cố mới",
		"report_unresolved_issues": "Sự cố chưa xử lý",
		"report_crash_free":        "Phiên không lỗi",
		"report_issues_breakdown":  "Phân loại sự cố",
		"report_daily_events":      "Sự kiện theo ngày",
		"report_errors_by_project": "Lỗi theo dự án",
		"report_top_issues":        "Sự cố nhiều lỗi nhất",
		"report_slowest_txns":      "Giao dịch chậm nhất (p95)",
		"report_legend_errors":     "lỗi",
		"report_legend_unresolved": "chưa xử lý",
		"report_legend_crash_free": "không lỗi",
		"btn_open_dashboard":       "Mở bảng điều khiển",
		"seg_new":                  "Mới",
		"seg_ongoing":              "Đang diễn ra",
		"seg_resolved":             "Đã xử lý",
		"seg_ignored":              "Đã bỏ qua",
		"subj_weekly":              "Báo cáo hàng tuần — %s (%d lỗi)",
		"pwreset_subject":          "Đặt lại mật khẩu",
		"pwreset_heading":          "Đặt lại mật khẩu",
		"pwreset_preheader":        "Đặt lại mật khẩu — liên kết hết hạn sau 1 giờ.",
		"pwreset_body":             "Chúng tôi nhận được yêu cầu đặt lại mật khẩu cho tài khoản của bạn. Chọn mật khẩu mới bằng nút bên dưới.",
		"pwreset_footnote":         "Liên kết này hết hạn sau 1 giờ và chỉ dùng được một lần. Nếu bạn không yêu cầu đặt lại mật khẩu, có thể bỏ qua email này.",
		"btn_reset_password":       "Đặt lại mật khẩu",
		"mention_someone":          "Ai đó",
		"fmt_mention_heading":      "%s đã nhắc đến bạn",
		"fmt_mention_pre":          "%s đã nhắc đến bạn trong %s",
		"fmt_mention_subject":      "%s đã nhắc đến bạn: %s",
		"meta_project":             "Dự án",
	},
}

// T returns the translated string for key in locale, falling back to English
// and then to the key itself.
func T(locale, key string) string {
	if m, ok := messages[locale]; ok {
		if v, ok := m[key]; ok {
			return v
		}
	}
	if v, ok := messages[DefaultLocale][key]; ok {
		return v
	}
	return key
}

// Tf is T followed by fmt.Sprintf with the given args.
func Tf(locale, key string, a ...any) string {
	return fmt.Sprintf(T(locale, key), a...)
}

// LocaleOr returns locale when non-empty and supported, else the default.
func LocaleOr(locale string) string {
	if _, ok := messages[locale]; ok {
		return locale
	}
	return DefaultLocale
}

// GroupByLocale partitions recipient emails by their (supported) locale, using
// the email→locale map (case-insensitive keys); unknown/missing addresses fall
// to the default locale. Returns locale→emails so a caller can render each email
// once per language.
func GroupByLocale(to []string, localeByEmail map[string]string) map[string][]string {
	out := make(map[string][]string)
	for _, e := range to {
		loc := LocaleOr(localeByEmail[strings.ToLower(strings.TrimSpace(e))])
		out[loc] = append(out[loc], e)
	}
	return out
}
