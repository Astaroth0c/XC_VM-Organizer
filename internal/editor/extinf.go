package editor

import (
	"regexp"
	"strings"
)

func rewriteEXTINF(raw string, patch StreamPatch) string {
	comma := strings.Index(raw, ",")
	prefix := raw
	if comma >= 0 {
		prefix = raw[:comma]
	}
	prefix = setEXTINFAttribute(prefix, "tvg-id", patch.TVGID)
	prefix = setEXTINFAttribute(prefix, "tvg-name", patch.TVGName)
	prefix = setEXTINFAttribute(prefix, "tvg-logo", patch.TVGLogo)
	prefix = setEXTINFAttribute(prefix, "group-title", patch.Category)
	return prefix + "," + cleanEXTINFValue(patch.Name)
}

func rewriteCategoryEXTINF(raw, category string) string {
	comma := strings.Index(raw, ",")
	if comma < 0 {
		return setEXTINFAttribute(raw, "group-title", category)
	}
	return setEXTINFAttribute(raw[:comma], "group-title", category) + raw[comma:]
}

func setEXTINFAttribute(prefix, key, value string) string {
	safe := cleanEXTINFValue(value)
	pattern := regexp.MustCompile("(?i)(" + regexp.QuoteMeta(key) + "=\")[^\"]*(\")")
	if pattern.MatchString(prefix) {
		return pattern.ReplaceAllString(prefix, "${1}"+safe+"${2}")
	}
	if safe == "" {
		return prefix
	}
	return prefix + " " + key + "=\"" + safe + "\""
}

func cleanEXTINFValue(value string) string {
	value = strings.ReplaceAll(value, "\"", "'")
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	return strings.TrimSpace(value)
}

func rewriteNameEXTINF(raw,name string)string{
	comma:=strings.Index(raw,",")
	if comma<0{return raw}
	return raw[:comma+1]+cleanEXTINFValue(name)
}
