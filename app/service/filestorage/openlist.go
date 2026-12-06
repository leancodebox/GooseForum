package filestorage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"

	"time"

	p "github.com/leancodebox/GooseForum/app/models/filemodel/storageprofile"
)

type openList struct {
	base, dir, user, password, token string
	authGate                         chan struct{}
	client                           *http.Client
}

func newOpenList(l p.Location, s Credentials) (*openList, error) {
	u, err := url.Parse(l.BaseURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !strings.HasPrefix(l.Dir, "/") || s.Username == "" || s.Password == "" {
		return nil, errors.New("invalid OpenList connection")
	}
	return &openList{authGate: make(chan struct{}, 1), base: strings.TrimRight(l.BaseURL, "/"), dir: path.Clean(l.Dir), user: s.Username, password: s.Password, client: &http.Client{Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (*openList) Driver() string { return "openlist" }

type olReply struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Token  string `json:"token"`
		RawURL string `json:"raw_url"`
		Size   int64  `json:"size"`
	} `json:"data"`
}

func (o *openList) call(ctx context.Context, method, endpoint, token, key string, data []byte) (olReply, error) {
	var result olReply
	req, err := http.NewRequestWithContext(ctx, method, o.base+endpoint, bytes.NewReader(data))
	if err != nil {
		return result, errors.New("invalid OpenList request")
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Content-Type", "application/octet-stream")
		req.Header.Set("File-Path", url.PathEscape(path.Join(o.dir, key)))
	}
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	res, err := o.client.Do(req)
	if err != nil {
		return result, errors.New("OpenList request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		result.Code = res.StatusCode
		return result, errors.New("OpenList HTTP error")
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result) != nil {
		return result, errors.New("invalid OpenList response")
	}
	if result.Code != 200 {
		return result, errors.New("OpenList operation failed")
	}
	return result, nil
}

func (o *openList) auth(ctx context.Context, expired string) (string, error) {
	select {
	case o.authGate <- struct{}{}:
		defer func() { <-o.authGate }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if o.token != "" && o.token != expired {
		return o.token, nil
	}
	data, _ := json.Marshal(map[string]string{"username": o.user, "password": o.password})
	r, err := o.call(ctx, "POST", "/api/auth/login", "", "", data)
	if err != nil || r.Data.Token == "" {
		return "", errors.New("OpenList login failed")
	}
	o.token = r.Data.Token
	return o.token, nil
}

func (o *openList) request(ctx context.Context, method, endpoint, key string, data []byte) (olReply, error) {
	token, err := o.auth(ctx, "")
	if err != nil {
		return olReply{}, err
	}
	r, err := o.call(ctx, method, endpoint, token, key, data)
	if err != nil && r.Code == 401 {
		token, err = o.auth(ctx, token)
		if err == nil {
			return o.call(ctx, method, endpoint, token, key, data)
		}
	}
	return r, err
}

func (o *openList) Put(ctx context.Context, w WriteRequest) error {
	if int64(len(w.Data)) != w.Size || w.Data == nil {
		return errors.New("OpenList upload requires buffered attachment")
	}
	_, err := o.request(ctx, "PUT", "/api/fs/put", w.Name, w.Data)
	return err
}

func (o *openList) Open(ctx context.Context, name string) (*StoredObject, error) {
	data, _ := json.Marshal(map[string]string{"path": path.Join(o.dir, name)})
	r, err := o.request(ctx, "POST", "/api/fs/get", "", data)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", r.Data.RawURL, nil)
	if err != nil || req.URL.User != nil || req.URL.Host == "" || (req.URL.Scheme != "http" && req.URL.Scheme != "https") {
		return nil, errors.New("invalid OpenList download URL")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, errors.New("OpenList download failed")
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		return nil, errors.New("OpenList download unavailable")
	}
	return &StoredObject{Size: res.ContentLength, Body: res.Body}, nil
}

func (o *openList) Delete(ctx context.Context, name string) error {
	data, _ := json.Marshal(map[string]any{"dir": o.dir, "names": []string{name}})
	r, err := o.request(ctx, "POST", "/api/fs/remove", "", data)
	if err != nil && r.Code == 500 && strings.EqualFold(r.Message, "object not found") {
		return nil
	}
	return err
}
