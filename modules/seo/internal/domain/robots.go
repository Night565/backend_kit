package domain

import (
	"strconv"
	"strings"
	"unicode"
)

type RobotsConfig struct {
	DisallowAll bool
	UserAgent   string
	Allow       []string
	Disallow    []string
	CrawlDelay  int
	Host        string
}

type Robots struct {
	body []byte
}

func NormalizeRobots(cfg RobotsConfig, sitemapURL string) (Robots, error) {
	userAgent := strings.TrimSpace(cfg.UserAgent)
	if userAgent == "" {
		userAgent = "*"
	}
	if len([]rune(userAgent)) > MaxUserAgentLength {
		return Robots{}, &FieldError{Field: "robots.user_agent", Code: "max"}
	}
	if err := checkRobotsValue(userAgent, "robots.user_agent"); err != nil {
		return Robots{}, err
	}

	allow, err := normalizeRobotsPaths(cfg.Allow, "robots.allow")
	if err != nil {
		return Robots{}, err
	}
	disallow, err := normalizeRobotsPaths(cfg.Disallow, "robots.disallow")
	if err != nil {
		return Robots{}, err
	}

	if cfg.CrawlDelay < 0 || cfg.CrawlDelay > MaxCrawlDelay {
		return Robots{}, &FieldError{Field: "robots.crawl_delay", Code: "range"}
	}

	host := strings.TrimSpace(cfg.Host)
	if host != "" {
		if len([]rune(host)) > MaxHostLength {
			return Robots{}, &FieldError{Field: "robots.host", Code: "max"}
		}
		if err := checkRobotsValue(host, "robots.host"); err != nil {
			return Robots{}, err
		}
		if strings.ContainsAny(host, "/?# ") || strings.Contains(host, "://") {
			return Robots{}, &FieldError{Field: "robots.host", Code: "invalid"}
		}
	}

	var builder strings.Builder
	builder.WriteString("User-agent: ")
	builder.WriteString(userAgent)
	builder.WriteString("\n")

	if cfg.DisallowAll {
		builder.WriteString("Disallow: /\n")
		return Robots{body: []byte(builder.String())}, nil
	}

	for _, path := range allow {
		builder.WriteString("Allow: ")
		builder.WriteString(path)
		builder.WriteString("\n")
	}
	for _, path := range disallow {
		builder.WriteString("Disallow: ")
		builder.WriteString(path)
		builder.WriteString("\n")
	}
	if cfg.CrawlDelay > 0 {
		builder.WriteString("Crawl-delay: ")
		builder.WriteString(strconv.Itoa(cfg.CrawlDelay))
		builder.WriteString("\n")
	}
	if host != "" {
		builder.WriteString("Host: ")
		builder.WriteString(host)
		builder.WriteString("\n")
	}
	if sitemapURL != "" {
		builder.WriteString("Sitemap: ")
		builder.WriteString(sitemapURL)
		builder.WriteString("\n")
	}
	return Robots{body: []byte(builder.String())}, nil
}

func (r Robots) Body() []byte {
	return r.body
}

func normalizeRobotsPaths(values []string, field string) ([]string, error) {
	if len(values) > 200 {
		return nil, &FieldError{Field: field, Code: "max"}
	}

	paths := make([]string, 0, len(values))
	for _, raw := range values {
		path, err := normalizeRobotsPath(raw, field)
		if err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func normalizeRobotsPath(raw, field string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", &FieldError{Field: field, Code: "required"}
	}
	if len([]rune(value)) > MaxPathLength {
		return "", &FieldError{Field: field, Code: "max"}
	}
	if !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") || strings.Contains(value, `\`) {
		return "", &FieldError{Field: field, Code: "invalid"}
	}
	for _, current := range value {
		if unicode.IsControl(current) || current == '#' {
			return "", &FieldError{Field: field, Code: "invalid"}
		}
	}
	return value, nil
}

func checkRobotsValue(value, field string) error {
	for _, current := range value {
		if unicode.IsControl(current) {
			return &FieldError{Field: field, Code: "invalid"}
		}
	}
	return nil
}
