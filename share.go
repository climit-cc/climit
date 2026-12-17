// Copyright 2026 The go-yaml Project Contributors
// SPDX-License-Identifier: Apache-2.0

package climit

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"errors"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ShareURL compresses session bytes into a versioned URL fragment.
func ShareURL(data []byte, base string) (string, error) {
	if len(data) > 8<<20 {
		return "", errors.New("session exceeds 8 MiB; export a file instead")
	}
	var b bytes.Buffer
	zw := zlib.NewWriter(&b)
	_, _ = zw.Write(data)
	_ = zw.Close()
	if b.Len() > 1<<20 {
		return "", errors.New("compressed session exceeds 1 MiB; export a file instead")
	}
	u, err := url.Parse(base)
	if err != nil || u == nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", errors.New("invalid share base URL")
	}
	u.RawQuery = url.Values{"refresh": {strconv.FormatInt(time.Now().Unix(), 10)}}.Encode()
	u.Fragment = "session=v1." + base64.RawURLEncoding.EncodeToString(b.Bytes())
	return u.String(), nil
}

// DecodeShareURL reads a versioned, bounded session payload.
func DecodeShareURL(link string) ([]byte, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("invalid share URL")
	}
	if !strings.HasPrefix(u.Fragment, "session=v1.") {
		return nil, errors.New("unsupported share URL version")
	}
	payload := strings.TrimPrefix(u.Fragment, "session=v1.")
	if len(payload) > base64.RawURLEncoding.EncodedLen(1<<20) {
		return nil, errors.New("share URL exceeds size limit")
	}
	compressed, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return nil, err
	}
	zr, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	data, err := io.ReadAll(io.LimitReader(zr, (8<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 8<<20 {
		return nil, errors.New("session exceeds size limit")
	}
	return data, nil
}

func (w *Workspace) SessionURL() (string, error) {
	if w.Bindings.EncodeSession == nil || w.Bindings.ShareSession == nil {
		return "", errors.New("session sharing is unavailable")
	}
	data, err := w.Bindings.EncodeSession()
	base := w.ShareBaseURL
	if w.Host != nil && w.Host.ShareBase != nil {
		base = w.Host.ShareBase()
	}
	var link string
	if err == nil {
		link, err = w.Bindings.ShareSession(data, base)
	}
	return link, err
}

func (w *Workspace) Share() Command {
	link, err := w.SessionURL()
	if err != nil {
		w.Status = err.Error()
		return nil
	}
	return w.CopyText(CopyLink, link, w.ClipboardWriter())
}

func (w *Workspace) ClipboardWriter() func(string) error {
	if w.Host != nil {
		return w.Host.Copy
	}
	return WriteClipboard
}

func (w *Workspace) ImportShare(text string) (bool, Command) {
	if w.Bindings.UnshareSession == nil || w.Bindings.LoadSession == nil {
		return false, nil
	}
	text = strings.TrimSpace(text)
	if strings.ContainsAny(text, "\n\r\t ") || !strings.Contains(text, "#session=") || (!strings.HasPrefix(text, "https://") && !strings.HasPrefix(text, "http://")) {
		return false, nil
	}
	data, err := w.Bindings.UnshareSession(text)
	if err != nil {
		w.Status = err.Error()
		return true, nil
	}
	w.Modal = ""
	w.Menu = ""
	w.Status = "Ready"
	cmd, err := w.restoreSession(data, false)
	if err != nil {
		w.Status = err.Error()
		return true, nil
	}
	w.SetFocus(Focus{Kind: "input"})
	w.Input.GotoTop()
	if w.Host != nil && w.Host.ShareLoaded != nil {
		w.Host.ShareLoaded(text)
	}
	return true, Batch(cmd, w.Notice.Show("Share URL imported"))
}

func (w *Workspace) OpenWeb() Command {
	if w.Browser {
		return nil
	}
	link, err := w.SessionURL()
	if err != nil {
		w.Status = err.Error()
		return nil
	}
	return w.OpenURL(link, OpenBrowser)
}

// ShareCodec adapts the application's session format to versioned links.
// Compact omits derived output and Document emits the editable session.
type ShareCodec[S any] struct {
	Read      func([]byte) (S, error)
	Compact   func(S) ([]byte, error)
	Document  func(S) ([]byte, error)
	Input     func(string) S
	IsSession func([]byte) bool
}

func (c ShareCodec[S]) ShareSession(data []byte, base string) (string, error) {
	if len(data) > 8<<20 {
		return "", errors.New("session exceeds 8 MiB; export a file instead")
	}
	state, err := c.Read(data)
	if err != nil {
		return "", err
	}
	return c.share(state, base)
}

func (c ShareCodec[S]) share(state S, base string) (string, error) {
	data, err := c.Compact(state)
	if err != nil {
		return "", err
	}
	return ShareURL(data, base)
}

func (c ShareCodec[S]) UnshareSession(link string) ([]byte, error) {
	data, err := DecodeShareURL(link)
	if err != nil {
		return nil, err
	}
	state, err := c.Read(data)
	if err != nil {
		return nil, err
	}
	return c.Document(state)
}

func (c ShareCodec[S]) ShareInput(data []byte, fresh bool, example, base string) (string, error) {
	if len(data) > 8<<20 {
		return "", errors.New("input exceeds 8 MiB")
	}
	if !fresh && c.IsSession(data) {
		return c.ShareSession(data, base)
	}
	input := string(data)
	if fresh {
		input = example
	}
	return c.share(c.Input(input), base)
}
