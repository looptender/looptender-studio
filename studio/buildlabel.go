package studio

import "regexp"

var releasePattern = regexp.MustCompile(`^v?(\d+\.\d+\.\d+)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.+-]*)?$`)

func shortBuild(full string) (string, bool) {
	if full == "" {
		return "", false
	}
	m := releasePattern.FindStringSubmatch(full)
	if m == nil {
		return "development build", true
	}
	return "v" + m[1] + m[2], m[2] != "" || m[3] != ""
}
