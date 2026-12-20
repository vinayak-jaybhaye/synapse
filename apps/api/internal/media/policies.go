package media

import (
	"fmt"
	"regexp"
)

type CategoryPolicy struct {
	Prefix       string
	MaxSize      int64 // in bytes
	AllowedMimes []string
}

const (
	CategoryAvatar     = "avatar"
	CategoryBanner     = "banner"
	CategoryGuildIcon  = "guild-icon"
	CategoryAttachment = "attachment"

	MB = 1024 * 1024
)

var defaultImageMimes = []string{
	"image/png",
	"image/jpeg",
	"image/webp",
	"image/gif",
}

var allMediaMimes = []string{
	// Images
	"image/png",
	"image/jpeg",
	"image/webp",
	"image/gif",
	// Video
	"video/mp4",
	"video/webm",
	"video/quicktime",
	// Audio
	"audio/mpeg",
	"audio/ogg",
	"audio/wav",
	// Documents
	"application/pdf",
	"text/plain",
}

var Policies = map[string]CategoryPolicy{
	CategoryAvatar: {
		Prefix:       "avatars/%d/",
		MaxSize:      10 * MB,
		AllowedMimes: defaultImageMimes,
	},
	CategoryBanner: {
		Prefix:       "banners/%d/",
		MaxSize:      20 * MB,
		AllowedMimes: defaultImageMimes,
	},
	CategoryGuildIcon: {
		Prefix:       "guild-icons/%d/",
		MaxSize:      10 * MB,
		AllowedMimes: defaultImageMimes,
	},
	CategoryAttachment: {
		Prefix:       "attachments/%d/",
		MaxSize:      25 * MB,
		AllowedMimes: allMediaMimes,
	},
}

// ObjectKeyPattern matches the server-generated key for a category and entity.
// Older uploads may have unusual extensions. The UUID and single path component
// keep those keys readable while excluding path separators and control characters.
func ObjectKeyPattern(category string, entityID int64) string {
	policy, ok := Policies[category]
	if !ok || entityID <= 0 {
		return ""
	}
	return "^" + regexp.QuoteMeta(fmt.Sprintf(policy.Prefix, entityID)) +
		`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}[^/\\[:cntrl:]]*$`
}

func ObjectKeyMatchesScope(category string, entityID int64, key string) bool {
	pattern := ObjectKeyPattern(category, entityID)
	if pattern == "" {
		return false
	}
	matched, err := regexp.MatchString(pattern, key)
	return err == nil && matched
}

var safeExtension = regexp.MustCompile(`^([.][A-Za-z0-9]{1,16})?$`)
