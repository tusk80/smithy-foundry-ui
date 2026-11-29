package contract

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

// Sources fetches verified ABIs. Sourcify needs no key; Etherscan is used only with one.
type Sources struct {
	HTTP         *http.Client
	SourcifyURL  string // default https://sourcify.dev/server
	EtherscanURL string // default https://api.etherscan.io/v2/api
}

// NewSources is Sources with the public endpoints.
func NewSources() *Sources {
	return &Sources{
		HTTP:         &http.Client{Timeout: 12 * time.Second},
		SourcifyURL:  "https://sourcify.dev/server",
		EtherscanURL: "https://api.etherscan.io/v2/api",
	}
}

// verified is an ABI and the contract's name from a source.
type verified struct {
	ABI  abi.ABI
	Raw  json.RawMessage
	Name string
	From string // "Sourcify", "Etherscan", "pasted ABI"
}

// errNotVerified means the source answered and has no ABI for the address.
var errNotVerified = errors.New("not verified there")

// sourcify reads the ABI from Sourcify's v2 API (full or partial match).
func (s *Sources) sourcify(ctx context.Context, chainID int64, addr common.Address) (*verified, error) {
	u := fmt.Sprintf("%s/v2/contract/%d/%s?fields=abi,compilation", s.SourcifyURL, chainID, addr.Hex())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errNotVerified
	}
	if resp.StatusCode != http.StatusOK {
		return nil, &httpError{resp.StatusCode}
	}
	var body struct {
		ABI         json.RawMessage `json:"abi"`
		Compilation struct {
			Name string `json:"name"`
		} `json:"compilation"`
	}
	if err := json.NewDecoder(limit(resp)).Decode(&body); err != nil {
		return nil, err
	}
	if len(body.ABI) == 0 || string(body.ABI) == "null" {
		return nil, errNotVerified
	}
	a, err := abi.JSON(strings.NewReader(string(body.ABI)))
	if err != nil {
		return nil, fmt.Errorf("its ABI does not parse: %w", err)
	}
	return &verified{ABI: a, Raw: body.ABI, Name: body.Compilation.Name, From: "Sourcify"}, nil
}

// etherscan reads the ABI from the Etherscan V2 API, which covers every chain Etherscan runs.
func (s *Sources) etherscan(ctx context.Context, chainID int64, addr common.Address, key string) (*verified, error) {
	q := url.Values{
		"chainid": {fmt.Sprint(chainID)}, "module": {"contract"}, "action": {"getsourcecode"},
		"address": {addr.Hex()}, "apikey": {key},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.EtherscanURL+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return nil, errors.New("could not reach Etherscan") // the URL holds the key: never quote the error
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &httpError{resp.StatusCode}
	}
	var body struct {
		Status  string          `json:"status"`
		Message string          `json:"message"`
		Result  json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(limit(resp)).Decode(&body); err != nil {
		return nil, err
	}
	if body.Status != "1" {
		var msg string
		json.Unmarshal(body.Result, &msg)
		return nil, fmt.Errorf("Etherscan said %q", strings.TrimSpace(body.Message+": "+msg))
	}
	var rows []struct {
		ABI          string `json:"ABI"`
		ContractName string `json:"ContractName"`
	}
	if err := json.Unmarshal(body.Result, &rows); err != nil || len(rows) == 0 {
		return nil, errors.New("Etherscan's answer does not read")
	}
	if !strings.HasPrefix(strings.TrimSpace(rows[0].ABI), "[") {
		return nil, errNotVerified
	}
	a, err := abi.JSON(strings.NewReader(rows[0].ABI))
	if err != nil {
		return nil, fmt.Errorf("its ABI does not parse: %w", err)
	}
	return &verified{ABI: a, Raw: json.RawMessage(rows[0].ABI), Name: rows[0].ContractName, From: "Etherscan"}, nil
}

// Pasted reads an ABI the user pasted: a JSON array, a Foundry or Hardhat artifact with an
// "abi" field, or an ABI encoded as a JSON string (as Etherscan serves it).
func Pasted(text string) (*verified, error) {
	text = strings.TrimSpace(text)
	raw := json.RawMessage(text)
	var str string
	if json.Unmarshal(raw, &str) == nil {
		raw = json.RawMessage(str)
	}
	var art struct {
		ABI          json.RawMessage `json:"abi"`
		ContractName string          `json:"contractName"`
	}
	name := ""
	if strings.HasPrefix(strings.TrimSpace(string(raw)), "{") {
		if err := json.Unmarshal(raw, &art); err != nil || len(art.ABI) == 0 {
			return nil, errors.New("the pasted JSON has no \"abi\" field")
		}
		raw, name = art.ABI, art.ContractName
	}
	a, err := abi.JSON(strings.NewReader(string(raw)))
	if err != nil {
		return nil, fmt.Errorf("the pasted ABI does not parse: %w", err)
	}
	return &verified{ABI: a, Raw: raw, Name: name, From: "pasted ABI"}, nil
}

func limit(resp *http.Response) *limitedBody { return &limitedBody{resp, 16 << 20} }

type limitedBody struct {
	resp *http.Response
	left int64
}

func (l *limitedBody) Read(p []byte) (int, error) {
	if l.left <= 0 {
		return 0, errors.New("answer too large")
	}
	if int64(len(p)) > l.left {
		p = p[:l.left]
	}
	n, err := l.resp.Body.Read(p)
	l.left -= int64(n)
	return n, err
}
