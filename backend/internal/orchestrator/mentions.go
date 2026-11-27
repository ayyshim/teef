package orchestrator

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/ayyshim/teef/backend/internal/domain"
)

var reDevicePathMention = regexp.MustCompile(`@([A-Za-z0-9._-]+)>([^\s,;()\[\]{}"']+)`)

// DevicePathMention represents a parsed `@<device>>/path/to/file` reference from operator chat.
type DevicePathMention struct {
	Raw          string
	DeviceHandle string
	Device       *domain.ClientDevice
	Path         string
	WorkingDir   string
}

func deviceHandleSlug(name string) string {
	return strings.Trim(reSlugClean.ReplaceAllString(strings.ToLower(name), "-"), "-")
}

func matchDeviceByHandle(handle string, devices []domain.ClientDevice) *domain.ClientDevice {
	h := strings.ToLower(strings.TrimSpace(handle))
	if h == "" {
		return nil
	}
	for i := range devices {
		d := devices[i]
		if strings.ToLower(d.Name) == h ||
			strings.ToLower(d.Hostname) == h ||
			strings.ToLower(d.ID) == h ||
			deviceHandleSlug(d.Name) == h {
			copyDev := d
			return &copyDev
		}
	}
	return nil
}

func trimMentionPathPunctuation(raw string) string {
	p := strings.TrimRight(raw, "?!:")
	for strings.HasSuffix(p, ".") && !strings.HasSuffix(p, "/.") && !strings.HasSuffix(p, "..") {
		p = strings.TrimSuffix(p, ".")
	}
	return p
}

// ExtractDevicePathMentions extracts all `@device>/path` mentions and resolves them against paired devices.
func ExtractDevicePathMentions(text string, devices []domain.ClientDevice) []DevicePathMention {
	matches := reDevicePathMention.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]DevicePathMention, 0, len(matches))
	seen := make(map[string]bool)
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		handle := m[1]
		cleanPath := trimMentionPathPunctuation(m[2])
		if cleanPath == "" {
			continue
		}
		key := strings.ToLower(handle) + ">" + cleanPath
		if seen[key] {
			continue
		}
		seen[key] = true

		dev := matchDeviceByHandle(handle, devices)
		workDir := ""
		resolvedPath := cleanPath
		if dev != nil {
			bestLen := -1
			trimmedSlash := strings.TrimRight(cleanPath, "/")
			for _, dir := range dev.Directories {
				dPath := strings.TrimRight(dir.Path, "/")
				if dPath == "" {
					continue
				}
				if trimmedSlash == dPath || strings.HasPrefix(trimmedSlash, dPath+"/") {
					if len(dPath) > bestLen {
						bestLen = len(dPath)
						workDir = dir.Path
					}
					continue
				}
				// Support relative repo prefix like @device>/teef/Makefile or @device>teef/Makefile
				rel := strings.TrimLeft(cleanPath, "/")
				if dir.RepoName != "" && (rel == dir.RepoName || strings.HasPrefix(rel, dir.RepoName+"/")) {
					if len(dPath) > bestLen {
						bestLen = len(dPath)
						workDir = dir.Path
						suffix := strings.TrimPrefix(rel, dir.RepoName)
						resolvedPath = path.Clean(dPath + suffix)
					}
				}
			}
			if workDir == "" && len(dev.Directories) > 0 {
				workDir = dev.Directories[0].Path
			}
		}
		out = append(out, DevicePathMention{
			Raw:          "@" + handle + ">" + cleanPath,
			DeviceHandle: handle,
			Device:       dev,
			Path:         resolvedPath,
			WorkingDir:   workDir,
		})
	}
	return out
}

// FormatPromptWithMentions appends resolved local device paths so CLI agents know the exact files referenced.
func FormatPromptWithMentions(text string, mentions []DevicePathMention) string {
	if len(mentions) == 0 {
		return text
	}
	var lines []string
	for _, m := range mentions {
		devLabel := m.DeviceHandle
		if m.Device != nil {
			devLabel = m.Device.Name
		}
		lines = append(lines, fmt.Sprintf("- %s (device: %s)", m.Path, devLabel))
	}
	return strings.TrimSpace(text) + "\n\nReferenced files/folders:\n" + strings.Join(lines, "\n")
}
