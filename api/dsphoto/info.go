package dsphoto

import (
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/photoview/photoview/api/utils"
)

func (h *handler) handleInfo(w http.ResponseWriter, r *http.Request) {
	p, code := requestParams(r, true)
	if code != 0 {
		writeError(w, code)
		return
	}
	method, code := parseCall(p, "SYNO.PhotoStation.Info", []string{"getinfo"})
	if code != 0 {
		writeError(w, code)
		return
	}
	setLogMethod(w, method)
	writeSuccess(w, map[string]any{
		"version":                      "3400",
		"title":                        "Awesome Memories",
		"sort_by":                      "filename",
		"sort_direction":               "asc",
		"folder_sort_direction":        "asc",
		"folder_sort_only_name":        false,
		"use_album_explorer":           false,
		"paging_use_bar":               true,
		"paging_item_count":            100,
		"allow_download_album":         false,
		"allow_download_orig":          true,
		"allow_download_video":         true,
		"hide_search":                  true,
		"hide_rss_feed":                true,
		"enable_blog":                  false,
		"disable_aboutme":              true,
		"show_album_hit":               false,
		"hide_gps_from_normal_user":    false,
		"external_host":                externalHost(r),
		"external_host_quickconnect":   "",
		"use_dsm_account":              false,
		"reg_syno_user":                false,
		"allow_social_share":           false,
		"allow_social_upload":          false,
		"allow_social_upload_guest":    false,
		"social_network_list":          []any{},
		"virtual_tag":                  map[string]any{"desc_tag": false, "geo_tag": false, "people_tag": false},
		"default_geo_location":         map[string]any{"lng": "", "lat": ""},
		"home_category":                nil,
		"default_album_public":         false,
		"collapse_left_panel":          false,
		"show_lightbox_information":    false,
		"use_pop_window_to_edit_desc":  false,
		"def_album_disable_conversion": false,
		"support_large_file":           false,
		"support_moments":              false,
	})
}

func externalHost(r *http.Request) string {
	endpoint := utils.ApiEndpointUrl()
	if endpoint != nil && endpoint.IsAbs() && endpoint.Host != "" {
		return endpoint.Scheme + "://" + endpoint.Host
	}
	if !validHost(r.Host) {
		return ""
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func validHost(host string) bool {
	if host == "" {
		return false
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '.' || c == '-' || c == ':' || c == '[' || c == ']'
		if !ok {
			return false
		}
	}
	if strings.HasPrefix(host, "[") {
		end := strings.IndexByte(host, ']')
		if end < 0 {
			return false
		}
		if net.ParseIP(host[1:end]) == nil {
			return false
		}
		rest := host[end+1:]
		if rest == "" {
			return true
		}
		return strings.HasPrefix(rest, ":") && validPort(rest[1:])
	}
	if strings.ContainsAny(host, "[]") {
		return false
	}
	if idx := strings.LastIndexByte(host, ':'); idx >= 0 {
		hostPart := host[:idx]
		if hostPart == "" {
			return false
		}
		if strings.Contains(hostPart, ":") {
			return net.ParseIP(host) != nil
		}
		if !validHostname(hostPart) {
			return false
		}
		return validPort(host[idx+1:])
	}
	return validHostname(host)
}

func validHostname(host string) bool {
	if host == "" {
		return false
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

func validPort(port string) bool {
	if port == "" || len(port) > 5 {
		return false
	}
	for i := 0; i < len(port); i++ {
		if port[i] < '0' || port[i] > '9' {
			return false
		}
	}
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535
}
