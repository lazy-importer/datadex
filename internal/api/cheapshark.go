package api

// CheapShark adapter. Verified shapes (descriptive User-Agent required):
// GET /api/1.0/deals → [{"internalName","title","storeID","gameID",
//   "salePrice","normalPrice","isOnSale","savings","steamAppID",
//   "releaseDate"(unix),"thumb",...}]
// GET /api/1.0/stores → [{"storeID","storeName","isActive",...}]

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"datadex/internal/models"
)

const csBase = "https://www.cheapshark.com/api/1.0"

type CSDeal struct {
	InternalName string `json:"internalName"`
	Title        string `json:"title"`
	StoreID      string `json:"storeID"`
	GameID       string `json:"gameID"`
	SalePrice    string `json:"salePrice"`
	NormalPrice  string `json:"normalPrice"`
	IsOnSale     string `json:"isOnSale"`
	Savings      string `json:"savings"`
	DealID       string `json:"dealID"`
	SteamAppID   string `json:"steamAppID"`
	ReleaseDate  int64  `json:"releaseDate"` // unix seconds, 0 when unknown
	Thumb        string `json:"thumb"`
}

type CSStore struct {
	StoreID   string `json:"storeID"`
	StoreName string `json:"storeName"`
	IsActive  int    `json:"isActive"`
}

// FetchCheapSharkDeals retrieves the first deals page (pageSize capped
// server-side at 60).
func (c *Client) FetchCheapSharkDeals(ctx context.Context, pageSize int) ([]CSDeal, error) {
	return c.FetchCheapSharkPage(ctx, pageSize, 0)
}

// FetchCheapSharkPage retrieves one deals page; pageNumber is 0-based.
func (c *Client) FetchCheapSharkPage(ctx context.Context, pageSize, pageNumber int) ([]CSDeal, error) {
	if pageSize <= 0 || pageSize > 60 {
		pageSize = 60
	}
	if pageNumber < 0 {
		pageNumber = 0
	}
	var deals []CSDeal
	url := csBase + "/deals?pageSize=" + strconv.Itoa(pageSize) + "&pageNumber=" + strconv.Itoa(pageNumber)
	if err := c.GetJSON(ctx, "cheapshark", url, &deals); err != nil {
		return nil, err
	}
	return deals, nil
}

// FetchCheapSharkTitle searches deals by title substring.
func (c *Client) FetchCheapSharkTitle(ctx context.Context, title string, limit int) ([]CSDeal, error) {
	if title == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 60 {
		limit = 20
	}
	var deals []CSDeal
	url := csBase + "/deals?title=" + url.QueryEscape(title) + "&pageSize=" + strconv.Itoa(limit)
	if err := c.GetJSON(ctx, "cheapshark", url, &deals); err != nil {
		return nil, err
	}
	return deals, nil
}

// FetchCheapSharkStores retrieves the store id → name table.
func (c *Client) FetchCheapSharkStores(ctx context.Context) ([]CSStore, error) {
	var stores []CSStore
	if err := c.GetJSON(ctx, "cheapshark", csBase+"/stores", &stores); err != nil {
		return nil, err
	}
	return stores, nil
}

// ConvertCheapShark normalizes a deal. Prices are strings in the API;
// parse failures leave the price at 0 (unknown), never a fabricated value.
func ConvertCheapShark(d CSDeal, storeName string) models.Game {
	sale := parseFloat(d.SalePrice)
	normal := parseFloat(d.NormalPrice)
	isFree := sale == 0 && normal == 0 // genuinely free listing
	g := models.Game{
		ID:        "cs-" + d.GameID + "-" + d.StoreID,
		Title:     d.Title,
		ImageURL:  d.Thumb,
		Platform:  "PC",
		Store:     storeName,
		Price:     sale,
		IsFree:    isFree,
		Source:    "cheapshark",
		SourceURL: "https://www.cheapshark.com/redirect?dealID=" + d.DealID,
	}
	if normal > 0 && sale < normal {
		g.OriginalPrice = normal
		g.Discount = parseFloat(d.Savings)
	}
	if d.ReleaseDate > 0 {
		g.ReleaseDate = time.Unix(d.ReleaseDate, 0).UTC().Format(time.DateOnly)
	}
	g.NormalizedTitle = models.NormalizeTitle(g.Title)
	return g
}

// parseFloat returns 0 on any parse failure: an unparseable price is unknown.
func parseFloat(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}
