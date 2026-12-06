package filestorage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

const OpenListDriver = "openlist"

var (
	ErrOpenListLogin  = errors.New("openlist login failed")
	ErrOpenListSize   = errors.New("openlist size mismatch")
	ErrOpenListPut    = errors.New("openlist put failed")
	ErrOpenListNoURL  = errors.New("openlist raw url missing")
	ErrOpenListDelete = errors.New("openlist delete failed")
)

// openListClient 是包级共享的 HTTP 客户端，连接池针对慢网络和并发上传调优。
// 默认 http.DefaultClient 的 MaxIdleConnsPerHost 只有 2，并发上传时连接复用不足。
var openListClient = &http.Client{
	Transport: &http.Transport{
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   20,
		MaxConnsPerHost:       50,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 5 * time.Minute,
		ExpectContinueTimeout: 1 * time.Second,
	},
}

type openListStore struct {
	baseURL string
	user    string
	pass    string
	dir     string
	token   string
	mu      sync.Mutex
}

func NewOpenListStore(baseURL, user, pass, dir string) Store {
	return &openListStore{baseURL: baseURL, user: user, pass: pass, dir: dir}
}

func (s *openListStore) Driver() string {
	return OpenListDriver
}

func (s *openListStore) getToken() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token != "" {
		return s.token, nil
	}
	body, _ := json.Marshal(map[string]string{"username": s.user, "password": s.pass})
	req, err := http.NewRequest("POST", s.baseURL+"/api/auth/login", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := openListClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		Data  struct{ Token string `json:"token"` } `json:"data"`
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if result.Data.Token != "" {
		s.token = result.Data.Token
	} else {
		s.token = result.Token
	}
	if s.token == "" {
		return "", ErrOpenListLogin
	}
	return s.token, nil
}

func (s *openListStore) Put(ctx context.Context, request WriteRequest) error {
	token, err := s.getToken()
	if err != nil {
		return err
	}

	data := request.Data
	if data == nil {
		data, err = io.ReadAll(io.LimitReader(request.Body, request.Size+1))
		if err != nil {
			return err
		}
	}
	if int64(len(data)) != request.Size {
		return ErrOpenListSize
	}

	filePath := s.dir + "/" + request.Name
	httpReq, err := http.NewRequestWithContext(ctx, "PUT", s.baseURL+"/api/fs/put", bytes.NewReader(data))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Authorization", token)
	httpReq.Header.Set("File-Path", url.PathEscape(filePath))
	httpReq.Header.Set("Content-Type", "application/octet-stream")

	resp, err := openListClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		// 排空响应体，让底层连接可以归还连接池复用
		_, _ = io.Copy(io.Discard, resp.Body)
		return ErrOpenListPut
	}
	// 成功时也排空，避免连接因未读完 body 而无法复用
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

func (s *openListStore) Open(ctx context.Context, name string) (*StoredObject, error) {
	token, err := s.getToken()
	if err != nil {
		return nil, err
	}
	filePath := s.dir + "/" + name
	payload, _ := json.Marshal(map[string]string{"path": filePath})
	req, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/api/fs/get", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := openListClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result struct {
		Data struct {
			RawURL string `json:"raw_url"`
			Size   int64  `json:"size"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	if result.Data.RawURL == "" {
		return nil, ErrOpenListNoURL
	}

	// 下载直链也走同一个调优后的 client，避免 http.Get 回退到 DefaultClient
	fileResp, err := openListClient.Get(result.Data.RawURL)
	if err != nil {
		return nil, err
	}
	return &StoredObject{
		Size: result.Data.Size,
		Body: fileResp.Body,
	}, nil
}

func (s *openListStore) Delete(ctx context.Context, name string) error {
	token, err := s.getToken()
	if err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]interface{}{
		"dir":   s.dir,
		"names": []string{name},
	})
	req, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/api/fs/remove", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := openListClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return ErrOpenListDelete
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}