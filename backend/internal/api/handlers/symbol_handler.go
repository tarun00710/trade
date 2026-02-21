package handlers

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/tarun/trading-alert-backend/internal/market"
	"github.com/tarun/trading-alert-backend/internal/storage"
)

// SymbolHandler handles symbol/watchlist-related HTTP requests
type SymbolHandler struct {
	repo     storage.Repository
	provider market.Provider
}

// NewSymbolHandler creates a new symbol handler
func NewSymbolHandler(repo storage.Repository, provider market.Provider) *SymbolHandler {
	return &SymbolHandler{
		repo:     repo,
		provider: provider,
	}
}

// GetWatchlist returns all symbols in the watchlist
func (h *SymbolHandler) GetWatchlist(c *gin.Context) {
	items, err := h.repo.GetWatchlist(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"symbols": items,
		"count":   len(items),
	})
}

// AddSymbolRequest represents the request body for adding a symbol
type AddSymbolRequest struct {
	Symbol      string `json:"symbol" binding:"required"`
	Exchange    string `json:"exchange"` // NSE or BSE, auto-detected if not provided
	CompanyName string `json:"company_name,omitempty"`
}

// AddSymbol adds a symbol to the watchlist
func (h *SymbolHandler) AddSymbol(c *gin.Context) {
	var req AddSymbolRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "symbol is required"})
		return
	}

	// Normalize symbol (uppercase)
	symbol := strings.ToUpper(req.Symbol)

	// Check if this is an index symbol (NIFTY, BANKNIFTY, etc.)
	symbol = market.NormalizeIndexSymbol(symbol)

	// Only add exchange suffix for stocks (not indices)
	if !market.IsIndexSymbol(symbol) {
		if !strings.HasSuffix(symbol, ".NS") && !strings.HasSuffix(symbol, ".BO") {
			// Default to NSE for stocks
			symbol = symbol + ".NS"
		}
	}

	// Validate symbol exists
	symbolInfo, err := h.provider.ValidateSymbol(c.Request.Context(), symbol)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":   "symbol not found or invalid",
			"details": err.Error(),
		})
		return
	}

	// Determine exchange
	exchange := req.Exchange
	if exchange == "" {
		exchange = symbolInfo.Exchange
	}

	// Check if already in watchlist
	exists, err := h.repo.IsInWatchlist(c.Request.Context(), symbol)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if exists {
		c.JSON(http.StatusConflict, gin.H{"error": "symbol already in watchlist"})
		return
	}

	// Add to watchlist
	item := &storage.WatchlistItem{
		Symbol:      symbol,
		Exchange:    exchange,
		CompanyName: req.CompanyName,
		IsActive:    true,
	}

	if err := h.repo.AddToWatchlist(c.Request.Context(), item); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "symbol added to watchlist",
		"symbol":  item,
	})
}

// RemoveSymbol removes a symbol from the watchlist
func (h *SymbolHandler) RemoveSymbol(c *gin.Context) {
	symbol := c.Param("symbol")

	// URL decode the symbol (in case of special characters)
	symbol = strings.ToUpper(symbol)

	// Check if this is an index symbol
	symbol = market.NormalizeIndexSymbol(symbol)

	// Only add exchange suffix for stocks (not indices)
	if !market.IsIndexSymbol(symbol) {
		if !strings.HasSuffix(symbol, ".NS") && !strings.HasSuffix(symbol, ".BO") {
			symbol = symbol + ".NS"
		}
	}

	// Check if in watchlist
	exists, err := h.repo.IsInWatchlist(c.Request.Context(), symbol)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "symbol not in watchlist"})
		return
	}

	// Remove from watchlist
	if err := h.repo.RemoveFromWatchlist(c.Request.Context(), symbol); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "symbol removed from watchlist",
		"symbol":  symbol,
	})
}

// ValidateSymbol checks if a symbol is valid
func (h *SymbolHandler) ValidateSymbol(c *gin.Context) {
	symbol := c.Param("symbol")

	// URL decode and normalize
	symbol = strings.ToUpper(symbol)

	// Check if this is an index symbol
	symbol = market.NormalizeIndexSymbol(symbol)

	// Only add exchange suffix for stocks (not indices)
	if !market.IsIndexSymbol(symbol) {
		if !strings.HasSuffix(symbol, ".NS") && !strings.HasSuffix(symbol, ".BO") {
			symbol = symbol + ".NS"
		}
	}

	// Validate symbol
	symbolInfo, err := h.provider.ValidateSymbol(c.Request.Context(), symbol)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"valid":   false,
			"symbol":  symbol,
			"error":   err.Error(),
		})
		return
	}

	// Get current quote
	quote, _ := h.provider.GetQuote(c.Request.Context(), symbol)

	c.JSON(http.StatusOK, gin.H{
		"valid":  true,
		"symbol": symbolInfo,
		"quote":  quote,
	})
}
