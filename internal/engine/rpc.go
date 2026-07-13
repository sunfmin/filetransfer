package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Client is a minimal aria2 JSON-RPC client.
type Client struct {
	endpoint string
	secret   string
	http     *http.Client
}

// NewClient builds a client bound to the local Engine, loading (or creating)
// the RPC secret.
func NewClient() (*Client, error) {
	s, err := Secret()
	if err != nil {
		return nil, err
	}
	return &Client{
		endpoint: fmt.Sprintf("http://%s:%d%s", RPCHost, RPCPort, RPCPath),
		secret:   s,
		http:     &http.Client{Timeout: 15 * time.Second},
	}, nil
}

type rpcRequest struct {
	JSONRPC string        `json:"jsonrpc"`
	ID      string        `json:"id"`
	Method  string        `json:"method"`
	Params  []interface{} `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

// Call invokes an aria2 RPC method. The secret token is prepended to params
// automatically.
func (c *Client) Call(method string, params ...interface{}) (json.RawMessage, error) {
	full := make([]interface{}, 0, len(params)+1)
	full = append(full, "token:"+c.secret)
	full = append(full, params...)

	body, err := json.Marshal(rpcRequest{JSONRPC: "2.0", ID: "ft", Method: method, Params: full})
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Post(c.endpoint, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var r rpcResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, err
	}
	if r.Error != nil {
		return nil, fmt.Errorf("aria2: %s (code %d)", r.Error.Message, r.Error.Code)
	}
	return r.Result, nil
}

// Ping reports whether the Engine is reachable.
func (c *Client) Ping() error {
	_, err := c.Call("aria2.getVersion")
	return err
}

// Status is a subset of aria2's tellStatus response. All numeric fields are
// strings, as aria2 returns them.
type Status struct {
	GID             string `json:"gid"`
	Status          string `json:"status"`
	TotalLength     string `json:"totalLength"`
	CompletedLength string `json:"completedLength"`
	DownloadSpeed   string `json:"downloadSpeed"`
	Connections     string `json:"connections"`
	Dir             string `json:"dir"`
	ErrorMessage    string `json:"errorMessage"`
	Files           []struct {
		Path string `json:"path"`
		Uris []struct {
			Uri string `json:"uri"`
		} `json:"uris"`
	} `json:"files"`
}

var statusKeys = []string{
	"gid", "status", "totalLength", "completedLength",
	"downloadSpeed", "connections", "dir", "errorMessage", "files",
}

// AddUri queues a download and returns its gid. dir and out may be empty.
func (c *Client) AddUri(uri, dir, out string) (string, error) {
	opts := map[string]string{}
	if dir != "" {
		opts["dir"] = dir
	}
	if out != "" {
		opts["out"] = out
	}
	res, err := c.Call("aria2.addUri", []string{uri}, opts)
	if err != nil {
		return "", err
	}
	var gid string
	if err := json.Unmarshal(res, &gid); err != nil {
		return "", err
	}
	return gid, nil
}

// TellStatus returns one download's status. With no keys it fetches the default
// set.
func (c *Client) TellStatus(gid string, keys ...string) (*Status, error) {
	if len(keys) == 0 {
		keys = statusKeys
	}
	res, err := c.Call("aria2.tellStatus", gid, keys)
	if err != nil {
		return nil, err
	}
	var s Status
	if err := json.Unmarshal(res, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (c *Client) statusList(res json.RawMessage, err error) ([]Status, error) {
	if err != nil {
		return nil, err
	}
	var arr []Status
	if err := json.Unmarshal(res, &arr); err != nil {
		return nil, err
	}
	return arr, nil
}

func (c *Client) TellActive() ([]Status, error) {
	return c.statusList(c.Call("aria2.tellActive", statusKeys))
}

// AllTransfers returns active, waiting, and stopped transfers together.
func (c *Client) AllTransfers() ([]Status, error) {
	active, err := c.TellActive()
	if err != nil {
		return nil, err
	}
	waiting, err := c.TellWaiting()
	if err != nil {
		return nil, err
	}
	stopped, err := c.TellStopped()
	if err != nil {
		return nil, err
	}
	return append(append(active, waiting...), stopped...), nil
}

// Remove cancels an in-progress or waiting download (keeping its .aria2 control
// file for a later resume). RemoveResult forgets a stopped/errored record.
func (c *Client) Remove(gid string) error {
	_, err := c.Call("aria2.remove", gid)
	return err
}

func (c *Client) RemoveResult(gid string) error {
	_, err := c.Call("aria2.removeDownloadResult", gid)
	return err
}

func (c *Client) TellWaiting() ([]Status, error) {
	return c.statusList(c.Call("aria2.tellWaiting", 0, 1000, statusKeys))
}

func (c *Client) TellStopped() ([]Status, error) {
	return c.statusList(c.Call("aria2.tellStopped", 0, 1000, statusKeys))
}

// GlobalStat is aria2's aggregate counters.
type GlobalStat struct {
	DownloadSpeed string `json:"downloadSpeed"`
	UploadSpeed   string `json:"uploadSpeed"`
	NumActive     string `json:"numActive"`
	NumWaiting    string `json:"numWaiting"`
	NumStopped    string `json:"numStopped"`
}

func (c *Client) GlobalStat() (*GlobalStat, error) {
	res, err := c.Call("aria2.getGlobalStat")
	if err != nil {
		return nil, err
	}
	var g GlobalStat
	if err := json.Unmarshal(res, &g); err != nil {
		return nil, err
	}
	return &g, nil
}
