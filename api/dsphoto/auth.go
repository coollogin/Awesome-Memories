package dsphoto

import (
	"errors"
	"net/http"
	"strings"

	"github.com/photoview/photoview/api/graphql/models"
)

type authPermission struct {
	Browse bool `json:"browse"`
	Upload bool `json:"upload"`
	Manage bool `json:"manage"`
}

type authData struct {
	SID              string         `json:"sid"`
	Username         string         `json:"username"`
	RegSynoUser      bool           `json:"reg_syno_user"`
	IsAdmin          bool           `json:"is_admin"`
	AllowComment     bool           `json:"allow_comment"`
	Permission       authPermission `json:"permission"`
	EnableFaceRecog  bool           `json:"enable_face_recog"`
	AllowPublicShare bool           `json:"allow_public_share"`
	AllowDownload    bool           `json:"allow_download"`
	ShowDetail       bool           `json:"show_detail"`
}

func authDataFor(user *models.User, sid string) authData {
	return authData{
		SID:         sid,
		Username:    user.Username,
		RegSynoUser: false,
		IsAdmin:     user.Admin,
		Permission: authPermission{
			Browse: true,
			Upload: false,
			Manage: false,
		},
		AllowDownload: true,
		ShowDetail:    true,
	}
}

func (h *handler) handleAuth(w http.ResponseWriter, r *http.Request) {
	p, code := requestParams(r, true)
	if code != 0 {
		writeError(w, code)
		return
	}
	method, code := parseCall(p, "SYNO.PhotoStation.Auth", []string{"login", "photo_login", "checkauth", "logout"})
	if code != 0 {
		writeError(w, code)
		return
	}
	setLogMethod(w, method)

	switch method {
	case "login", "photo_login":
		h.handleLogin(w, r, p)
	case "checkauth":
		sid := h.sidFromRequest(r, p)
		user, _, err := h.lookupSession(sid)
		if err != nil {
			h.log.Error("dsphoto session lookup failed", "error", err)
			writeError(w, codeUnknown)
			return
		}
		if user == nil {
			writeError(w, codeSessionTimeout)
			return
		}
		setLogUser(w, user.Username)
		writeSuccess(w, authDataFor(user, sid))
	case "logout":
		sid := h.sidFromRequest(r, p)
		if err := h.deleteSession(sid); err != nil {
			h.log.Error("dsphoto session delete failed", "error", err)
		}
		h.setSessionCookie(w, r, "", 0)
		writeSuccess(w, nil)
	}
}

func (h *handler) handleLogin(w http.ResponseWriter, r *http.Request, p params) {
	username := p.merged.Get("username")
	password := p.merged.Get("password")
	if username == "" || password == "" {
		writeError(w, codeBadRequest)
		return
	}
	ip := clientIP(r)
	if !h.limiter.Allow(ip, username) {
		writeError(w, 410)
		return
	}
	user, err := models.AuthorizeUser(h.db, username, password)
	if err != nil {
		if errors.Is(err, models.ErrorInvalidUserCredentials) {
			h.limiter.Fail(ip, username)
			writeError(w, 407)
			return
		}
		h.log.Error("dsphoto login failed", "error", err)
		writeError(w, codeUnknown)
		return
	}
	h.limiter.Succeed(ip, username)
	setLogUser(w, user.Username)
	rememberVal := p.merged.Get("remember_me")
	remember := rememberVal == "1" || strings.EqualFold(rememberVal, "true")
	sid, _, err := h.createSession(user, remember)
	if err != nil {
		h.log.Error("dsphoto session create failed", "error", err)
		writeError(w, codeUnknown)
		return
	}
	h.setSessionCookie(w, r, sid, int(sessionTTL(remember).Seconds()))
	writeSuccess(w, authDataFor(user, sid))
}
