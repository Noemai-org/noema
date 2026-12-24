package noticerelay

import (
	"context"

	"errors"

	"net/http"
	"net/url"

	"time"
)

var (
	ErrConfig = errors.New("noticerelay: an address with a host, a token, a timeout, a page size and a size bound are required")

	ErrUnavailable = errors.New("noticerelay: the relay gave no answer")

	ErrRefused = errors.New("noticerelay: the relay refused the credential")

	ErrTooLarge = errors.New("noticerelay: the relay's answer is over the size bound")

	ErrAnswer = errors.New("noticerelay: the relay's answer is not in its form")
)

type Config struct {
	URL      string
	Token    string
	Timeout  time.Duration
	Page     int
	MaxBytes int64
}

type Delivery struct {
	Seq  int64
	ID   string
	Body []byte
	Hash string
}

type Client struct {
	cfg  Config
	base *url.URL
	http *http.Client
}

func New(cfg Config) (_ *Client, _ error) { return }

func (c *Client) Page() (_ int) { return }

type wireDelivery struct {
	Seq  int64  `json:"seq"`
	ID   string `json:"id"`
	Hash string `json:"body_sha256"`
	Body string `json:"body"`
}

func (c *Client) Pull(ctx context.Context, after int64, limit int) (_ []Delivery, _ error) { return }

func deliveries(raw []byte, after int64, limit int) (_ []Delivery, _ error) { return }
